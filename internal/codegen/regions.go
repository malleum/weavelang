package codegen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/types"
)

// A backtracking search is the one shape no ownership analysis will ever help
// with. It uses the collection it was handed once *per option*, not once — the
// old value has to survive for the next branch — so every branch it tries
// copies, and every copy is dead the moment that branch is abandoned. Advent of
// Code 2025 day 10 held 296 MB at exit and had freed none of it: 1.1 million
// copied rows, one per node of a search whose answer is a single number.
//
// What a search wants is not to free those one at a time but to forget them all
// at once, and the arena can do exactly that: mark where the bump pointer has
// got to, let a turn of the loop allocate whatever it likes, put the pointer
// back. See w_mark and w_release.
//
// The whole difficulty is the one condition that makes it sound:
//
//	nothing allocated during a turn may be reachable after that turn
//
// which is a question about the loop, not about the arena. What follows is how
// that question is answered, and it is answered conservatively: a loop that
// cannot be shown to satisfy it is compiled exactly as it was.

// turnReleasable reports whether each turn of this fused loop may hand its storage
// back at the end of it.
//
// Four things have to hold, and each of them is one way for something allocated
// inside a turn to still be reachable outside it.
//
//   - The accumulator is what a turn is *for*, and it is the one value that
//     deliberately outlives the turn. So it has to be a Power that lives in the
//     Value itself — an Earth, a Water, a Fire, a Spirit — carrying no pointer
//     into the region at all.
//   - The producer has to be one whose elements the release cannot reach: a
//     span, which makes them out of nothing, or a Thread somebody already built,
//     whose elements are pointers into storage *older* than the mark — which is
//     exactly why the release does not touch them. The element type does not
//     enter into it, because an element cannot reach the turn after it except
//     through the accumulator, and the accumulator carries no pointer. An
//     earlier version of this reasoned the other way about a Thread and had the
//     sign backwards. A walk over a Pattern is the same: its cells are older
//     than the mark, and its knots are made fresh each turn. The producers left
//     out are left out for two different reasons: `flow`, `wheel` and `primes`
//     carry state of their own from one turn to the next, which is the one
//     thing a release would take back; the pair producers are safe by the
//     argument above and are simply not reached yet, because the mark is
//     emitted in each producer's own branch of the fused loop.
//   - **No stage may hold state across turns.** `scan` is the one that does: its
//     accumulator is a Value, built one turn and read the next, which is
//     precisely what a release would take away. The others keep nothing, or keep
//     a count in a C variable that no arena ever sees — so a `bend`, a `sift`, a
//     `take`, a `drop` or a `takewhile` between the producer and the fold is
//     allowed, and the Web or the Thread such a stage builds per turn goes back
//     at the end of that turn. A stage that skips its element, or stops the
//     loop, hands the turn's storage back on the way out; see leaveTurn.
//   - Nothing the step calls may store into a global, because a global outlives
//     every region. There are two of those in a Weave program: a `remember`
//     table, and the memoised accessor a top-level value is compiled into. The
//     first rules the loop out; the second is dealt with by forcing those values
//     before the loop starts, where the storage is outside every region.
func (g *gen) turnReleasable(p pipeline, braidPlan callPlan, sc *scope) bool {
	// Only the folds — `braid`, and the ones with their step written in —
	// because only they have an accumulator whose type says what survives a
	// turn. A `collect` builds its Thread out of the very storage a release
	// would take back, and a `seek` answers with an element the turn made.
	if g.opts.DisableRegions {
		return false
	}
	for _, st := range p.stages {
		if st.kind == stageScan {
			return false
		}
	}
	if !p.producer.isSpan() && !p.producer.walksThread() && !p.producer.isGrid() {
		return false
	}
	switch p.consumer {
	case conBraid:
		// The element type does not enter into it. An element cannot reach the
		// turn after it except through the accumulator, and the accumulator is
		// a Power that lives in the Value itself — so what a turn makes of an
		// element is unreachable the moment the step has run, whatever shape
		// it was.
		if g.primitiveType(p.braidSeed) == "" {
			return false
		}
		// The step has to be one the compiler can see into. A closure reached
		// through a pointer could be anything.
		if braidPlan.lambda == nil {
			return false
		}
		if !g.seesThrough(braidPlan.lambda, sc) {
			return false
		}
	case conSum, conProduct, conHigh, conLow:
		// The same fold with the step written in: the total, or the best so
		// far, is the accumulator, and it is a Power exactly when the elements
		// are.
		if p.elem == "" {
			return false
		}
	case conSize:
	case conCount, conAny, conAll, conNone:
		// What survives a turn is a count or a Spirit, and the predicate runs
		// inside the turn like any stage. Advent of Code 2015 day 6 asked, for
		// each of a million lights, which of three hundred rectangles held it —
		// `knots | bend (lit rule) | sum` — and kept all 13 GB of the answer.
		if !g.seesThrough(p.pred, sc) {
			return false
		}
	default:
		return false
	}
	// And so does every stage: a `bend` that calls a remembered function
	// fills its table inside the turn just as surely as the step would.
	// Checking only the step let `span 1 n | bend (n : big n | sum) | braid …`
	// put the table's entries in storage the turn then gave back, and the next
	// lookup read freed memory.
	return g.stagesSeeThrough(p, sc)
}

// flowReleasable reports whether a fused `flow` may copy the value it is on out
// of the region every so often and give the rest of its turns' storage back.
//
// The value is the only thing that should cross a turn, so everything else
// that does has to carry nothing into the region: the consumer's state must be
// a Power, or be set only on the turn the loop ends — a `seek` or an `nth`
// answers and stops — and no stage may keep a value of its own, which `scan`
// does. And nothing that runs may store into a global, which is the question
// every region asks. The value itself has to be something evacuation can
// copy: data, with no function in it.
//
// `flow say start | nth 50` was the natural way to write Advent of Code 2015
// day 10 and kept every generation, 1.6 GB of them.
func (g *gen) flowReleasable(p pipeline, braidPlan callPlan, sc *scope) bool {
	if g.opts.DisableRegions || !p.producer.isFlow() {
		return false
	}
	switch p.consumer {
	case conNth, conSeek, conFirst, conAny, conAll, conNone, conHas, conSeekIdx, conIdx,
		conSize, conCount, conSum, conProduct:
	case conBraid:
		if g.primitiveType(p.braidSeed) == "" || braidPlan.lambda == nil || !g.seesThrough(braidPlan.lambda, sc) {
			return false
		}
	case conDupe:
		// `dupe` keeps every state it has seen, so its table crosses turns as
		// the value does, and is copied out with it (see the flow's evacuation
		// in fuse.go). With no stage between them the table holds exactly the
		// values the flow was on, which evacuable has already said can be
		// copied. `flow spin dish | dupe` is how a cycle is found, and it kept
		// every intermediate grid of every spin: 560 MB for 2023 day 14.
		if len(p.stages) != 0 {
			return false
		}
	default:
		return false
	}
	for _, st := range p.stages {
		if st.kind == stageScan {
			return false
		}
	}
	if !g.seesThrough(p.producer.flowFn, sc) || !g.stagesSeeThrough(p, sc) {
		return false
	}
	// The predicate of a `seek` or a `count` runs inside the turn as well.
	if p.pred != nil && !g.seesThrough(p.pred, sc) {
		return false
	}
	t, known := g.info.Types[p.producer.flowSeed]
	if !known || !g.evacuable(t, map[string]bool{}) {
		return false
	}
	// What the chain answers with leaves through w_evac_leave, as a loop's
	// answer does, so it has to be something that can be copied too. A stage
	// can make it anything: `flow f s | bend g | nth 9` answers what g does.
	if p.whole == nil {
		return false
	}
	out, known := g.info.Types[p.whole]
	return known && g.evacuable(out, map[string]bool{})
}

// stagesSeeThrough reports whether every stage's function stores nothing
// global, on the terms seesThrough sets out.
func (g *gen) stagesSeeThrough(p pipeline, sc *scope) bool {
	for _, st := range p.stages {
		if st.fn != nil && !g.seesThrough(st.fn, sc) {
			return false
		}
	}
	return true
}

// seesThrough reports whether running e inside a turn can leave nothing in a
// global: no `remember` table it can reach, and no function it calls whose body
// cannot be looked at. A name bound outside e that may hold a function is
// exactly such a call — it could be a remembered function passed in — so it
// refuses, where a top-level definition is followed into its body.
func (g *gen) seesThrough(e ast.Expr, sc *scope) bool {
	inner := sc
	if lam, ok := e.(*ast.Lambda); ok {
		inner = g.bodyScope(lam, sc)
	}
	if !g.storesNothingGlobal(e, inner, map[string]bool{}) {
		return false
	}
	ok := true
	g.eachOuterMention(e, map[string]bool{}, func(v *ast.Var) {
		if _, local := inner.lookup(v.Name); !local {
			return
		}
		if t, known := g.info.Types[v]; !known || mayHoldFunction(t) {
			if force, vouched := g.handedInHarmless(v.Name, inner); vouched {
				g.regionForce = append(g.regionForce, force...)
				return
			}
			ok = false
		}
	})
	return ok
}

// handedIn records which parameter of which definition a C name holds, for the
// definition being written.
type handedIn struct {
	decl  *ast.Decl
	index int
}

// handedInHarmless reports whether the local name is a parameter of the
// definition being written that every call hands something harmless — the
// question loopReleasable asks of a function passed down a loop, asked here of
// one passed into a fused loop. `total rule is knots g | bend (lit rule) | sum`,
// with `total switch` and `total dim` its only calls, is the shape.
func (g *gen) handedInHarmless(name string, sc *scope) ([]string, bool) {
	cexpr, ok := sc.lookup(name)
	if !ok {
		return nil, false
	}
	hp, ok := g.handedIn[cexpr]
	if !ok {
		return nil, false
	}
	return g.everyCallHandsInNothingGlobal(hp.decl, hp.index)
}

// eachOuterMention calls f for every name e mentions that e does not bind
// itself.
func (g *gen) eachOuterMention(e ast.Expr, bound map[string]bool, f func(*ast.Var)) {
	with := func(names map[string]bool) map[string]bool {
		next := copyNames(bound)
		for n := range names {
			next[n] = true
		}
		return next
	}
	switch e := e.(type) {
	case *ast.Var:
		if !bound[e.Name] {
			f(e)
		}
	case *ast.App:
		g.eachOuterMention(e.Fn, bound, f)
		for _, a := range e.Args {
			g.eachOuterMention(a, bound, f)
		}
	case *ast.Lambda:
		names := map[string]bool{}
		for _, p := range e.Params {
			ast.BindPatternVars(p, names)
		}
		g.eachOuterMention(e.Body, with(names), f)
	case *ast.Let:
		names := map[string]bool{}
		for _, b := range e.Binds {
			if b.Pat != nil {
				ast.BindPatternVars(b.Pat, names)
			} else {
				names[b.Name] = true
			}
			for _, p := range b.Params {
				ast.BindPatternVars(p, names)
			}
		}
		in := with(names)
		for _, b := range e.Binds {
			g.eachOuterMention(b.Value, in, f)
		}
		g.eachOuterMention(e.Body, in, f)
	case *ast.Ward:
		g.eachOuterMention(e.Subject, bound, f)
		for _, arm := range e.Arms {
			names := map[string]bool{}
			ast.BindPatternVars(arm.Pat, names)
			in := with(names)
			if arm.Guard != nil {
				g.eachOuterMention(arm.Guard, in, f)
			}
			g.eachOuterMention(arm.Body, in, f)
		}
	case *ast.ThreadLit:
		for _, el := range e.Elems {
			g.eachOuterMention(el, bound, f)
		}
	case *ast.TwineLit:
		for _, el := range e.Elems {
			g.eachOuterMention(el, bound, f)
		}
	case *ast.WebLit:
		for _, pr := range e.Pairs {
			g.eachOuterMention(pr.Key, bound, f)
			g.eachOuterMention(pr.Val, bound, f)
		}
	}
}

// loopPlan is what a self-tail-recursive definition needs to hand each turn's
// storage back: the top-level values to build before the loop opens, beyond
// the ones its own body reaches, and the parameters only the value can vouch
// for at each jump.
type loopPlan struct {
	force   []string
	dynamic []int
	// inPlace are the collection parameters the loop owns and writes
	// through, whose buffer must be made before the mark: see w_own.
	inPlace []int
	// evac are the parameters that carry a collection from one turn to the
	// next. Their storage is new every turn by construction, so a release is
	// only sound once they have been copied out of the region: see w_evac in
	// the runtime, and evacuable below.
	evac []int
}

// loopReleasable reports whether each turn of a self-tail-recursive definition
// may hand its storage back at the end of it.
//
// This is turnReleasable's question asked of a loop the *user* wrote rather
// than one the fuser built, and the condition that makes it sound is the same
// one: nothing allocated during a turn may be reachable after that turn.
//
// What makes it answerable here is that a tail loop carries exactly one thing
// across a turn — its parameters — so it comes down to what each of them can
// point at. A parameter passes when one of these holds:
//
//   - **Its type is a Power carried in the Value itself**, so crossing the
//     boundary copies bits.
//   - **It is a collection the loop owns and writes through**, into a buffer
//     that existed before the loop began. See staysOutsideTheRegion.
//   - **Every jump passes it on unchanged.** Then it is the value the loop was
//     called with, made before the loop opened, and nothing a turn builds is
//     reachable from it — whatever its type. A search carries its target or
//     its rule this way. The one thing such a value can do that a turn cannot
//     see is *run*: a function handed in may fill a `remember` table or force
//     a top-level value, both globals that would keep a pointer into the
//     turn. So when the type can hold a function, every call of the loop is
//     looked at, and each must hand in something that does neither.
//   - **It carries a collection** — a Thread, a Web, some text, a declared
//     type — built anew each turn. That is the one thing a region cannot
//     forget, so at a jump what it holds is copied out of the region first,
//     and the region and the previous copy are released after. It is
//     amortised: a loop copies only once its region has grown to twice what
//     the last copy cost. Advent of Code 2015 day 10 carried its digits this
//     way and kept every one of fifty generations, 1.6 GB.
//   - **Its type is a variable**, so only the value can say what it is. The
//     release at a jump is then conditional on each such argument being a
//     Power when it is passed. Skipping a release is always sound — the
//     storage just stays — and releasing when every live parameter is a Power
//     or unchanged is sound whatever earlier turns did. Advent of Code 2015
//     day 4's search, `coin zeros n`, is inferred for any number, since only
//     `inc` and `air` touch `n`: it held 10 GB where the same loop with a
//     signature held 10 MB.
//
// The return path needs no release, and it is worth saying why, since it looks
// like the hole. A turn releases only when it jumps, so the turn that returns
// keeps its storage; and because no parameter can point into the arena, a
// returned value cannot point into any turn but its own. So a result may be a
// Thread, a Web, anything — it is built in the turn that hands it back.
//
// A loop that evacuates is the exception, and it does need something on the
// way out. What it carries lives in staging blocks outside the arena, and its
// answer is built from that, so the answer is copied out of them as the loop
// returns and they are freed: see leaveLoop, and w_evac_leave in the runtime.
// That is why such a loop's answer has to be evacuable too.
//
// What is left is the same global question the fused loop asks. A `remember`
// table keeps what it is given for the rest of the program, so a loop that can
// reach one is refused; a top-level value is a memoised accessor, so those are
// forced before the loop starts, where the storage is outside every region.
func (g *gen) loopReleasable(d *ast.Decl, sc *scope) (loopPlan, bool) {
	var plan loopPlan
	if g.opts.DisableRegions || d.Memo {
		return plan, false
	}
	// A consumed parameter is a collection the caller handed over, which is a
	// pointer across the turn boundary by construction.
	for _, takes := range g.consumed[d.Name] {
		if takes {
			return plan, false
		}
	}
	sch, ok := g.info.Decls[d.Name]
	if !ok {
		return plan, false
	}
	owned := g.ownedParams(d)
	t := types.Resolve(sch.Body)
	for i := 0; i < d.Arity(); i++ {
		fn, ok := t.(*types.Fn)
		if !ok {
			return plan, false
		}
		switch {
		case immediateType(fn.From):
		case g.staysOutsideTheRegion(d, i, fn.From, owned):
			plan.inPlace = append(plan.inPlace, i)
		case g.slotIsInvariant(d, i):
			if mayHoldFunction(fn.From) {
				force, ok := g.everyCallHandsInNothingGlobal(d, i)
				if !ok {
					return plan, false
				}
				plan.force = append(plan.force, force...)
			}
		case isTypeVar(fn.From):
			plan.dynamic = append(plan.dynamic, i)
		case g.evacuable(fn.From, map[string]bool{}):
			plan.evac = append(plan.evac, i)
		default:
			return plan, false
		}
		t = types.Resolve(fn.To)
	}
	// A loop that evacuates answers through w_evac_leave, which copies the
	// answer out of the loop's staging blocks before they are freed. So the
	// answer has to be something that can be copied, on the terms the carried
	// value was held to. A loop answering with a function, or with a type only
	// the caller knows, keeps its turns as it did before there were regions.
	if len(plan.evac) > 0 && !g.evacuable(t, map[string]bool{}) {
		return plan, false
	}
	for _, cl := range d.Clauses {
		if cl.Guard != nil && !g.storesNothingGlobal(cl.Guard, sc, map[string]bool{}) {
			return plan, false
		}
		if !g.storesNothingGlobal(cl.Body, sc, map[string]bool{}) {
			return plan, false
		}
	}
	return plan, true
}

// evacuable reports whether a value of this type can be copied out of a region:
// data all the way down, and no function anywhere in it. A function carried
// across a turn could be called on the next one and fill a `remember` table
// with pointers into a region, which nothing here can see; and a type variable
// could be a function.
func (g *gen) evacuable(t types.Type, seen map[string]bool) bool {
	switch t := types.Resolve(t).(type) {
	case *types.Con:
		switch t.Name {
		case types.Earth, types.Water, types.Fire, types.Spirit, types.Air, types.KnotCon:
			return true
		case types.ThreadCon, types.PatternCon, types.HoldCon, types.WeavingCon, types.WebCon,
			types.CircleCon, types.TaverenCon, types.LinkCon, types.TwineCon:
			for _, a := range t.Args {
				if !g.evacuable(a, seen) {
					return false
				}
			}
			return true
		}
		return g.declaredEvacuable(t, seen)
	}
	return false
}

// declaredEvacuable answers evacuable for a type the program or a module
// declares, by its constructors' fields.
func (g *gen) declaredEvacuable(t *types.Con, seen map[string]bool) bool {
	if seen[t.Name] {
		return true // a recursive type is data if the rest of it is
	}
	for _, u := range g.source.Uses {
		if m, ok := prelude.Modules[u.Name]; ok {
			if _, ownType := m.Types[t.Name]; ownType {
				// A module's types are finite data over Powers and each other.
				return true
			}
		}
	}
	var decl *ast.TypeDecl
	for _, td := range g.source.Types {
		if td.Name == t.Name {
			decl = td
		}
	}
	if decl == nil || len(decl.Params) != len(t.Args) {
		return false
	}
	seen[t.Name] = true
	defer delete(seen, t.Name)
	args := map[string]types.Type{}
	for i, p := range decl.Params {
		args[p] = t.Args[i]
	}
	var field func(te *ast.TypeExpr) bool
	field = func(te *ast.TypeExpr) bool {
		if te.Name == ast.FuncTypeName {
			return false
		}
		if a, isParam := args[te.Name]; isParam {
			return g.evacuable(a, seen)
		}
		for _, a := range te.Args {
			if !field(a) {
				return false
			}
		}
		switch te.Name {
		case types.Earth, types.Water, types.Fire, types.Spirit, types.Air, types.KnotCon,
			types.ThreadCon, types.PatternCon, types.HoldCon, types.WeavingCon, types.WebCon,
			types.CircleCon, types.TaverenCon, types.LinkCon, ast.TwineTypeName:
			return true
		}
		// Another declared type, whose own arguments were checked above.
		return g.declaredEvacuable(&types.Con{Name: te.Name}, seen) || seen[te.Name]
	}
	for _, ct := range decl.Ctors {
		for _, f := range ct.Fields {
			if !field(f) {
				return false
			}
		}
	}
	return true
}

// slotIsInvariant reports whether every self tail call passes, at position i,
// the parameter itself: the same value the loop was entered with.
func (g *gen) slotIsInvariant(d *ast.Decl, i int) bool {
	for _, cl := range d.Clauses {
		if i >= len(cl.Params) {
			return false
		}
		p, isVar := cl.Params[i].(*ast.PVar)
		if !isVar {
			return false
		}
		v := &visitor{g: g, name: p.Name, self: d.Name, index: i, arity: d.Arity(), twineAt: -1, unchangedOnly: true}
		if !tailArgStaysPut(cl.Body, d.Name, i, d.Arity(), p.Name, v) {
			return false
		}
	}
	return true
}

// isTypeVar reports whether a parameter's type is still a variable.
func isTypeVar(t types.Type) bool {
	_, ok := types.Resolve(t).(*types.Var)
	return ok
}

// mayHoldFunction reports whether a value of this type could hold a function,
// anywhere inside it. A type variable could be anything, and a declared type is
// not looked into, so both count.
func mayHoldFunction(t types.Type) bool {
	switch t := types.Resolve(t).(type) {
	case *types.Fn, *types.Var:
		return true
	case *types.Con:
		switch t.Name {
		case types.Earth, types.Water, types.Fire, types.Spirit, types.Air, types.KnotCon:
			return false
		case types.ThreadCon, types.PatternCon, types.HoldCon, types.WeavingCon, types.WebCon, types.CircleCon, types.TaverenCon, types.LinkCon, types.TwineCon:
			for _, a := range t.Args {
				if mayHoldFunction(a) {
					return true
				}
			}
			return false
		}
		return true
	}
	return true
}

// everyCallHandsInNothingGlobal looks at every mention of d in the program and
// reports whether each is a call that hands in, at position i, something that
// can neither fill a `remember` table nor build a top-level value for the first
// time — answering the top-level values it may force, so that they can be built
// before the loop opens instead.
//
// Anything it cannot see through is refused: d passed as a value or given too
// few arguments, since then its callers are anyone; and an argument that names
// a local, since a local could hold any function at all.
func (g *gen) everyCallHandsInNothingGlobal(d *ast.Decl, i int) ([]string, bool) {
	var force []string
	vouch := func(app *ast.App, bound map[string]bool, own string) bool {
		arg := app.Args[i]
		// Inside d, handing its own parameter back in is the same value,
		// which the calls from outside vouch for.
		if held, isVar := arg.(*ast.Var); isVar && own != "" && held.Name == own {
			return true
		}
		free := map[string]bool{}
		ast.FreeVars(arg, map[string]bool{}, free)
		for name := range free {
			if bound[name] {
				return false
			}
		}
		if !g.storesNothingGlobal(arg, newScope(nil), map[string]bool{}) {
			return false
		}
		force = append(force, g.topValuesReached(arg, newScope(nil))...)
		return true
	}
	for _, decl := range g.source.Decls {
		for _, cl := range decl.Clauses {
			bound := map[string]bool{}
			for _, p := range cl.Params {
				ast.BindPatternVars(p, bound)
			}
			own := ""
			if decl.Name == d.Name && i < len(cl.Params) {
				if p, isVar := cl.Params[i].(*ast.PVar); isVar {
					own = p.Name
				}
			}
			for _, e := range []ast.Expr{cl.Guard, cl.Body} {
				if e != nil && !callsOnly(e, d.Name, i, bound, own, vouch) {
					return nil, false
				}
			}
		}
	}
	for _, out := range g.source.Outputs {
		if !callsOnly(out, d.Name, i, map[string]bool{}, "", vouch) {
			return nil, false
		}
	}
	return force, true
}

// callsOnly walks e and reports whether every mention of name in it is the
// head of a call with more than i arguments, each of which vouch accepts. A
// mention anywhere else — passed as a value, or given too few arguments — is a
// function whose callers could be anyone. own is the parameter of name's own
// clause that holds the value in question, until something rebinds it.
func callsOnly(e ast.Expr, name string, i int, bound map[string]bool, own string,
	vouch func(*ast.App, map[string]bool, string) bool) bool {
	inner := func(names map[string]bool) (map[string]bool, string) {
		next := copyNames(bound)
		for n := range names {
			next[n] = true
		}
		if names[own] {
			return next, ""
		}
		return next, own
	}
	switch e := e.(type) {
	case *ast.Var:
		return e.Name != name || bound[name]

	case *ast.App:
		if fn, isVar := e.Fn.(*ast.Var); isVar && fn.Name == name && !bound[name] {
			if len(e.Args) <= i || !vouch(e, bound, own) {
				return false
			}
		} else if !callsOnly(e.Fn, name, i, bound, own, vouch) {
			return false
		}
		for _, a := range e.Args {
			if !callsOnly(a, name, i, bound, own, vouch) {
				return false
			}
		}
		return true

	case *ast.Lambda:
		names := map[string]bool{}
		for _, p := range e.Params {
			ast.BindPatternVars(p, names)
		}
		b, o := inner(names)
		return callsOnly(e.Body, name, i, b, o, vouch)

	case *ast.Let:
		names := map[string]bool{}
		for _, bind := range e.Binds {
			if bind.Pat != nil {
				ast.BindPatternVars(bind.Pat, names)
			} else {
				names[bind.Name] = true
			}
		}
		b, o := inner(names)
		for _, bind := range e.Binds {
			params := map[string]bool{}
			for _, p := range bind.Params {
				ast.BindPatternVars(p, params)
			}
			for n := range names {
				params[n] = true
			}
			vb, vo := inner(params)
			if !callsOnly(bind.Value, name, i, vb, vo, vouch) {
				return false
			}
		}
		return callsOnly(e.Body, name, i, b, o, vouch)

	case *ast.Ward:
		if !callsOnly(e.Subject, name, i, bound, own, vouch) {
			return false
		}
		for _, arm := range e.Arms {
			names := map[string]bool{}
			ast.BindPatternVars(arm.Pat, names)
			b, o := inner(names)
			if arm.Guard != nil && !callsOnly(arm.Guard, name, i, b, o, vouch) {
				return false
			}
			if !callsOnly(arm.Body, name, i, b, o, vouch) {
				return false
			}
		}
		return true

	case *ast.ThreadLit:
		for _, el := range e.Elems {
			if !callsOnly(el, name, i, bound, own, vouch) {
				return false
			}
		}
		return true

	case *ast.TwineLit:
		for _, el := range e.Elems {
			if !callsOnly(el, name, i, bound, own, vouch) {
				return false
			}
		}
		return true

	case *ast.WebLit:
		for _, p := range e.Pairs {
			if !callsOnly(p.Key, name, i, bound, own, vouch) || !callsOnly(p.Val, name, i, bound, own, vouch) {
				return false
			}
		}
		return true
	}
	return true
}

// paramType is the declared type of one parameter, or nil when the definition
// has no recorded scheme.
func (g *gen) paramType(d *ast.Decl, i int) types.Type {
	sch, ok := g.info.Decls[d.Name]
	if !ok {
		return nil
	}
	t := types.Resolve(sch.Body)
	for j := 0; j <= i; j++ {
		fn, ok := t.(*types.Fn)
		if !ok {
			return nil
		}
		if j == i {
			return fn.From
		}
		t = types.Resolve(fn.To)
	}
	return nil
}

// staysOutsideTheRegion reports whether a collection parameter can be let
// across a turn boundary although it is a pointer.
//
// It can, when the loop owns it and writes through it: an owned update goes
// into the buffer the parameter already had, so from the mark onwards the
// pointer names storage the region never touches. What makes that true rather
// than nearly true is three things, and each is a way it could stop being.
//
//   - **The updates must never reallocate.** `mend`, `twist` and `wind` on a
//     Thread and `place` on a Pattern write one slot of a buffer whose size
//     they do not change, and the element's type is the Thread's own, so a
//     packed Thread cannot be forced to widen. A `Web`, a `Circle` and a `Link`
//     all grow, and the nodes they grow into would be inside the region.
//   - **The slot must never be handed something new.** A clause that passes a
//     freshly built collection at that position — rather than the update or the
//     parameter itself — would put the loop's own state inside the region.
//     `ownedParams` allows that; this does not.
//   - **The buffer must exist before the mark.** The owned update verbs copy
//     when what they are given is shared, so a loop handed a shared collection
//     copies it on its first turn — inside the region. codegen forces the copy
//     before the mark instead; see w_own.
func (g *gen) staysOutsideTheRegion(d *ast.Decl, i int, t types.Type, owned []bool) bool {
	// `ownedParams` answers whether the parameter *could* be written through;
	// whether it *is* depends on the flag, which is read where the update is
	// emitted rather than where it is proved. This rests on the write actually
	// happening — with it off the update allocates a new collection every turn,
	// inside the region, and the release takes back the one the next turn is
	// using. The differential corpus caught exactly that, and it caught it by
	// the reference build changing rather than the optimised one.
	if g.opts.DisableInPlace {
		return false
	}
	if i >= len(owned) || !owned[i] {
		return false
	}
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return false
	}
	// Only the two whose updates write a slot rather than growing a structure.
	if con.Name != types.ThreadCon && con.Name != types.PatternCon {
		return false
	}
	// And only when what goes in a slot is a Power carried in the Value. The
	// buffer is older than the region, which is the whole point — but a slot
	// that holds a Thread, some text or a Twine holds a pointer, and the value
	// a turn writes there was built in that turn. The release would take it
	// back with the board still pointing at it: a board of rows written
	// through one row a turn summed to the wrong number. Such a board is
	// carried the way any other collection is, copied out when the region is
	// due.
	if len(con.Args) != 1 || !immediateType(con.Args[0]) {
		return false
	}
	return g.slotIsNeverReplaced(d, i, con.Name)
}

// slotIsNeverReplaced reports whether every tail call passes, at this position,
// either an update of the parameter or the parameter itself — never a
// collection built during the turn.
func (g *gen) slotIsNeverReplaced(d *ast.Decl, i int, con string) bool {
	for _, cl := range d.Clauses {
		if i >= len(cl.Params) {
			return false
		}
		p, isVar := cl.Params[i].(*ast.PVar)
		if !isVar {
			return false
		}
		v := &visitor{g: g, con: con, name: p.Name, self: d.Name, index: i,
			arity: d.Arity(), kind: ownables[con], twineAt: -1}
		if !tailArgStaysPut(cl.Body, d.Name, i, d.Arity(), p.Name, v) {
			return false
		}
	}
	return true
}

// tailArgStaysPut walks the tail positions of a clause body, checking the
// argument at slot i of every self call. It mirrors collectTailCalls: anywhere
// that pass would record a call, this one inspects it.
func tailArgStaysPut(e ast.Expr, self string, i, arity int, name string, v *visitor) bool {
	switch e := e.(type) {
	case *ast.Ward:
		for _, arm := range e.Arms {
			bound := map[string]bool{}
			ast.BindPatternVars(arm.Pat, bound)
			if bound[name] {
				return false // shadowed, so what reaches the slot is anyone's guess
			}
			if !tailArgStaysPut(arm.Body, self, i, arity, name, v) {
				return false
			}
		}
		return true

	case *ast.Let:
		for _, b := range e.Binds {
			if b.Name == name {
				return false
			}
			if b.Pat != nil {
				shadowed := map[string]bool{}
				ast.BindPatternVars(b.Pat, shadowed)
				if shadowed[name] {
					return false
				}
			}
		}
		return tailArgStaysPut(e.Body, self, i, arity, name, v)

	case *ast.App:
		fn, isVar := e.Fn.(*ast.Var)
		if !isVar {
			return true
		}
		if _, tail, lazy := lazyArgs(fn.Name, len(e.Args)); lazy && !v.g.defined(fn.Name) {
			for _, t := range tail {
				if !tailArgStaysPut(e.Args[t], self, i, arity, name, v) {
					return false
				}
			}
			return true
		}
		if fn.Name != self || len(e.Args) != arity || i >= len(e.Args) {
			return true
		}
		arg := e.Args[i]
		if held, isVar := arg.(*ast.Var); isVar && held.Name == name {
			return true
		}
		return !v.unchangedOnly && v.isUpdateOf(arg)
	}
	return true
}

// immediateType reports whether a value of this type is carried in the Value
// itself rather than through a pointer, so that copying one across a turn
// boundary copies the whole of it.
//
// A Knot is here and Air is not: a Knot is two int32s in the union, where Air
// is a pointer to bytes that may well have been built this turn.
func immediateType(t types.Type) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok || len(con.Args) != 0 {
		return false
	}
	switch con.Name {
	case types.Earth, types.Water, types.Fire, types.Spirit, types.KnotCon:
		return true
	}
	return false
}

// loopTopValues lists the top-level values a definition's clauses can force, so
// that they can be built before its loop opens.
func (g *gen) loopTopValues(d *ast.Decl, sc *scope) []string {
	seen := map[string]bool{}
	var out []string
	for _, cl := range d.Clauses {
		// A parameter is not the top-level value it shares a name with: `walk
		// 0 w is w` inside `w is walk 300 …` forced `w` from the loop that was
		// building it, and that went round until the stack ran out.
		bound := map[string]bool{}
		for _, param := range cl.Params {
			ast.BindPatternVars(param, bound)
		}
		free := map[string]bool{}
		for _, e := range []ast.Expr{cl.Guard, cl.Body} {
			if e != nil {
				ast.FreeVars(e, bound, free)
			}
		}
		names := make([]string, 0, len(free))
		for name := range free {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, n := range names {
			for _, name := range g.reachable(&ast.Var{Name: n}, sc, seen) {
				if g.topVals[name] {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

// reachable collects every name e can mention, following into the definitions
// it names, so that a question about a loop body is really a question about
// everything that body runs.
func (g *gen) reachable(e ast.Expr, sc *scope, seen map[string]bool) []string {
	free := map[string]bool{}
	ast.FreeVars(e, map[string]bool{}, free)

	var out []string
	for name := range free {
		if seen[name] {
			continue
		}
		if _, shadowed := sc.lookup(name); shadowed {
			continue
		}
		seen[name] = true
		out = append(out, name)
		d := g.byName[name]
		if d == nil {
			continue // a builtin, whose body is the runtime's
		}
		for _, cl := range d.Clauses {
			bound := map[string]bool{}
			for _, param := range cl.Params {
				ast.BindPatternVars(param, bound)
			}
			inner := map[string]bool{}
			if cl.Guard != nil {
				ast.FreeVars(cl.Guard, bound, inner)
			}
			ast.FreeVars(cl.Body, bound, inner)
			for n := range inner {
				if !seen[n] {
					out = append(out, g.reachable(&ast.Var{Name: n}, newScope(nil), seen)...)
				}
			}
		}
	}
	return out
}

// storesNothingGlobal reports whether the loop body, and everything it can
// call, leaves no value anywhere that outlives a turn.
//
// A `remember` table is the one that cannot be worked around: it is a global
// that keeps whatever it is given, and an entry made inside a turn would point
// at storage the turn is about to take back.
func (g *gen) storesNothingGlobal(e ast.Expr, sc *scope, seen map[string]bool) bool {
	for _, name := range g.reachable(e, sc, seen) {
		if g.memoed[name] {
			return false
		}
	}
	return true
}

// topValuesReached lists the top-level values the loop body can force, so that
// they can be built before the region opens.
//
// A top-level value is a memoised accessor: the first mention builds it and
// keeps it in a global. Built inside a region, that global would point at
// storage the turn is about to forget — and would go on pointing there for the
// rest of the program. Forcing them first puts them outside every region, which
// is where they were always going to end up.
func (g *gen) topValuesReached(e ast.Expr, sc *scope) []string {
	var out []string
	for _, name := range g.reachable(e, sc, map[string]bool{}) {
		if g.topVals[name] {
			out = append(out, name)
		}
	}
	return out
}

// searchVerbs are the graph searches that call a function of the program's
// once per state, and which of their arguments are functions and which is the
// state (or the Thread of them) they start from.
var searchVerbs = map[string]struct {
	fns   []int
	start int
	many  bool
	// answer is set when what the verb answers is copied out of its staging
	// too, so it has to be data that can be copied, like the states.
	answer bool
	// arity is how many arguments the verb takes, when that is more than its
	// functions and its start: `leap` takes a count as well.
	arity int
}{
	"skim":     {fns: []int{0}, start: 1},
	"reach":    {fns: []int{0}, start: 1},
	"spread":   {fns: []int{0}, start: 2, arity: 3},
	"clumps":   {fns: []int{0}, start: 1, many: true},
	"waygate":  {fns: []int{0, 2}, start: 1},
	"foretell": {fns: []int{0, 1, 3}, start: 2},
	// Not searches, but the same arrangement: a function of the program's
	// called once per state, and every state but the ones kept thrown away.
	"leap":  {fns: []int{1}, start: 2, arity: 3},
	"churn": {fns: []int{0}, start: 1, answer: true},
}

// searchInRegions compiles a search verb to its region form when every
// function it is handed stores nothing global — the question a fused loop
// asks of its stages — and the states are data that can be copied: then each
// call of the step is a region, and what it answers is all that is kept. See
// WStep in weave.h. The top-level values those functions reach are built
// first, outside every region, for the reason a loop builds them first.
func (g *gen) searchInRegions(b *body, e *ast.App, name string, sc *scope) (string, bool) {
	sv, isSearch := searchVerbs[name]
	arity := sv.arity
	if arity == 0 {
		arity = len(sv.fns) + 1
	}
	if !isSearch || g.opts.DisableRegions || len(e.Args) != arity {
		return "", false
	}
	g.regionForce = nil
	var reached []string
	for _, i := range sv.fns {
		if !g.seesThrough(e.Args[i], sc) {
			return "", false
		}
		reached = append(reached, g.topValuesReached(e.Args[i], sc)...)
	}
	t, known := g.info.Types[e.Args[sv.start]]
	if !known {
		return "", false
	}
	if sv.many {
		con, isCon := types.Resolve(t).(*types.Con)
		if !isCon || con.Name != types.ThreadCon || len(con.Args) != 1 {
			return "", false
		}
		t = con.Args[0]
	}
	if !g.evacuable(t, map[string]bool{}) {
		return "", false
	}
	if sv.answer {
		out, known := g.info.Types[e]
		if !known || !g.evacuable(out, map[string]bool{}) {
			return "", false
		}
	}
	seen := map[string]bool{}
	for _, n := range append(reached, g.regionForce...) {
		if !seen[n] {
			seen[n] = true
			b.line("(void)%s();", g.cnames[n])
		}
	}
	args := g.args(b, e.Args, sc)
	return fmt.Sprintf("wp_%s_r(%s)", name, strings.Join(args, ", ")), true
}

// accReleasable reports whether a fused `braid` or `gentle` whose accumulator
// is not a Power may copy that accumulator out of a region every so often and
// give the rest of its turns' storage back, the way a fused flow carries its
// seed. turnReleasable only allows a region when the accumulator is a Power,
// since then nothing crosses a turn at all; this is the case where one value
// does, and evacuation is how a loop keeps one value and forgets the rest.
//
// `span 1 2_000_000 | braid ((i, xs) _ : (inc i, xs | bend f)) (0, [1 2 3])`
// built a new Thread every turn and kept all of them, past 300 MB, where the
// same loop written as a tail call ran in a few. `churn`, which is compiled as
// a `gentle`, did the same.
//
// The conditions are flowReleasable's: the step and every stage see through,
// no stage keeps a value of its own, and the accumulator and the answer are
// data evacuation can copy. The producer has to be one whose storage was all
// made before the mark — a flow carries a value of its own across turns and a
// sieve grows as it goes.
// accReleasableFresh is accReleasable with what the region has to force
// collected afresh, since turnReleasable may have left its own behind.
func (g *gen) accReleasableFresh(p pipeline, braidPlan callPlan, sc *scope) bool {
	g.regionForce = nil
	return g.accReleasable(p, braidPlan, sc)
}

func (g *gen) accReleasable(p pipeline, braidPlan callPlan, sc *scope) bool {
	if g.opts.DisableRegions {
		return false
	}
	if p.consumer != conBraid && p.consumer != conGentle {
		return false
	}
	if p.producer.isFlow() || p.producer.isSieve() {
		return false
	}
	if braidPlan.lambda == nil || !g.seesThrough(braidPlan.lambda, sc) {
		return false
	}
	for _, st := range p.stages {
		if st.kind == stageScan {
			return false
		}
	}
	if !g.stagesSeeThrough(p, sc) {
		return false
	}
	t, known := g.info.Types[p.braidSeed]
	if !known || !g.evacuable(t, map[string]bool{}) {
		return false
	}
	if p.whole == nil {
		return false
	}
	out, known := g.info.Types[p.whole]
	return known && g.evacuable(out, map[string]bool{})
}
