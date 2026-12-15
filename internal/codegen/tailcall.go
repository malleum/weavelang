package codegen

import (
	"fmt"
	"strings"

	"github.com/malleum/weave/internal/ast"
)

// Tail calls.
//
// Weave has no loops, so every repetition is recursion, and SPEC.md promises
// that a tail call costs what a loop costs. Nothing else provides that: clang
// does not reliably turn these into jumps even at -O3, and at -O0 it certainly
// does not, so a five-million-step count would exhaust the C stack.
//
// A definition that calls itself in tail position is compiled as
//
//	static Value f(Value *env, Value *args) {
//	  Value p0 = args[0], p1 = args[1];
//	  for (;;) {
//	    ...
//	    Value t0 = ..., t1 = ...;   // the new arguments, computed first
//	    p0 = t0; p1 = t1;
//	    continue;                   // instead of calling f again
//	  }
//	}
//
// The arguments are evaluated into temporaries before any parameter is
// reassigned, since they usually read the parameters they are about to
// replace: `count (sub n 1) (add acc n)` must see the old `n` in both.
//
// Mutual tail recursion gets the same treatment. A set of definitions that
// tail-call each other is one strongly connected component of the tail-call
// graph, and is compiled into a single C function whose loop switches on which
// member is running:
//
//	static Value loop(int which, Value *args) {
//	  Value s[2] = {args[0], args[1]};
//	  for (;;) switch (which) {
//	    case 0: ... which = 1; s[0] = ...; continue;   // f tail-calls g
//	    case 1: ... which = 0; s[0] = ...; continue;   // g tail-calls f
//	  }
//	}
//
// Each member keeps its own entry point, which calls the loop with its own
// index, so an ordinary call is unchanged. The alternative — a trampoline —
// would cost every call an allocation whether or not it was ever needed.

// tailInfo describes the function currently being compiled, so a tail call
// within its group can jump instead.
type tailInfo struct {
	name   string   // the Weave name of the enclosing definition
	params []string // the C variables holding its parameters
	// owned marks parameters the loop threads without ever duplicating, so an
	// update to one may write through. See inplace.go.
	owned []bool
	// ownedVars holds the C variables of those parameters, so that returning
	// one can be recognised however the clause happens to name it.
	ownedVars map[string]bool

	// region names the WMark taken at the top of each turn, when every
	// parameter is immediate and so nothing this turn builds can cross into the
	// next one. Empty when the loop keeps its storage. See regions.go.
	region string
	// checked names the parameters whose type is a variable, so that only the
	// value itself can say whether it is a Power carried in the Value. The
	// release at a jump happens only when each of them, as passed, is one.
	checked []string
	// evac names the parameters that carry a collection across a turn, and
	// evacState the C variable holding what copying them out needs. A jump
	// copies them out of the region before releasing it. See regions.go.
	evac      []string
	evacState string
	// kept pairs each parameter the loop writes through with the C variable
	// holding the object it was when the loop began. The release at a jump
	// rests on that buffer being the one the parameter still names — it is
	// older than the region, so nothing the region takes back is in it — and
	// that is the generator's promise rather than a fact about the value: an
	// update compiled as a copy for any reason hands the slot a Thread the
	// turn built. So the jump looks, and a turn that changed the object keeps
	// its storage. With fusion off a helper's fold is a runtime call that
	// copies, and the loop it was called from released the copy.
	kept [][2]string
	// lent names the C variables holding what each parameter the loop writes
	// through was marked as when it arrived: the object, if it came in owned by
	// somebody else, or NULL. The mark is taken off on the way in and put back
	// on the way out. See w_lend in the runtime.
	lent []string

	// The three fields below are set only for a merged group of mutually
	// tail-recursive definitions. `which` names the C variable selecting the
	// member, `member` maps a name to its index, and `slots` are the parameter
	// slots every member shares.
	which  string
	member map[string]int
	arity  map[string]int
	slots  []string
}

// jumpTarget reports the group member a tail call names, if any.
func (ti *tailInfo) jumpTarget(name string, argc int) (int, bool) {
	if ti.member == nil {
		if name == ti.name && argc == len(ti.params) {
			return 0, true
		}
		return 0, false
	}
	idx, ok := ti.member[name]
	return idx, ok && argc == ti.arity[name]
}

// exprTail emits e, which sits in tail position. The second result reports
// that control jumped, so the caller must not also emit a return.
func (g *gen) exprTail(b *body, e ast.Expr, sc *scope, ti *tailInfo) (string, bool) {
	if ti == nil {
		// Still a tail position, though not a loop's: a call here stays a
		// tail call. See callRegion.
		g.tailExpr = e
		out := g.expr(b, e, sc)
		g.tailExpr = nil
		return out, false
	}

	switch e := e.(type) {
	case *ast.Var:
		// A grid the loop owns is escaping to the caller, who may keep it, so
		// it becomes shared again on the way out.
		if c, found := sc.lookup(e.Name); found && ti.ownedVars[c] {
			return fmt.Sprintf("w_disown(%s)", c), false
		}

	case *ast.Ward:
		return g.wardWith(b, e, sc, ti)

	case *ast.Let:
		inner := newScope(sc)
		for _, bind := range e.Binds {
			if g.handsOverLoopOwned(bind, inner, ti) {
				g.bindHandedOver(b, bind, inner, ti)
				continue
			}
			g.bind(b, bind, inner)
		}
		return g.exprTail(b, e.Body, inner, ti)

	case *ast.App:
		// A collection the loop owns escaping inside a constructor — `Held xs`
		// — is escaping exactly as much as a bare mention is, and the caller
		// may keep what it gets. The analysis allows it on that understanding;
		// this is the other half of the bargain.
		if c, isCtor := e.Fn.(*ast.Ctor); isCtor && c.Name != "Source" {
			return g.ctorEscape(b, e, sc, ti), false
		}
		if v, ok := e.Fn.(*ast.Var); ok {
			if _, shadowed := sc.lookup(v.Name); !shadowed {
				if idx, ok := ti.jumpTarget(v.Name, len(e.Args)); ok {
					g.emitTailJump(b, e, sc, ti, idx)
					return "", true
				}
				// The verbs that evaluate an argument only when they need it
				// leave that argument in tail position.
				if _, tail, lazy := lazyArgs(v.Name, len(e.Args)); lazy && !g.defined(v.Name) {
					if v.Name == "pick" {
						return g.pickTail(b, e, sc, ti)
					}
					return g.lazyTail(b, e, v.Name, tail[0], sc, ti)
				}
			}
		}
	}

	g.tailExpr = e
	out := g.expr(b, e, sc)
	g.tailExpr = nil
	return out, false
}

// handsOverLoopOwned reports whether a binding in the loop's tail position moves
// a collection the loop owns into a new name: `weave seen2 is insert seen k`,
// where `seen` is a parameter the loop threads without duplicating.
//
// The analysis has allowed that since it learned about moves (see movesInto in
// inplace.go), but only the jump held the loop's parameters owned, so the
// binding was compiled as an ordinary update and copied. A consumed parameter
// never had the problem, since it is owned for the whole body; a loop whose
// result is something else — `Held seen2`, `len seen2` — always did. Advent of
// Code 2024 day 6 is that loop, and it path-copied its seen-set on every step.
//
// Writing through here is sound because the proof for an owned parameter
// leaves exactly one way for an update of it to appear in a binding: as a move,
// with the old name never read again after it. Any other binding of an update
// names the collection outside tail position and refuses the whole parameter,
// in which case it is not in ownedVars and this answers no.
func (g *gen) handsOverLoopOwned(bind *ast.Bind, sc *scope, ti *tailInfo) bool {
	if g.opts.DisableInPlace || ti == nil || len(ti.ownedVars) == 0 {
		return false
	}
	if bind.Pat != nil || bind.Name == "" || len(bind.Params) > 0 {
		return false
	}
	_, isApp := bind.Value.(*ast.App)
	return isApp && g.reachesLoopOwned(bind.Value, sc, ti)
}

// reachesLoopOwned reports whether e is one of the loop's owned collections
// handed on: the variable itself, or an update or consuming call applied to
// one, however deeply chained. It mirrors yieldsOwned, asked of ownedVars.
func (g *gen) reachesLoopOwned(e ast.Expr, sc *scope, ti *tailInfo) bool {
	switch e := e.(type) {
	case *ast.Var:
		cname, bound := sc.lookup(e.Name)
		return bound && ti.ownedVars[cname]
	case *ast.App:
		callee, isVar := e.Fn.(*ast.Var)
		if !isVar {
			return false
		}
		if _, shadowed := sc.lookup(callee.Name); shadowed {
			return false
		}
		if site, isUpdate := updateVerbs[callee.Name]; isUpdate && len(e.Args) == site.verb.arity {
			if _, isTop := g.topFns[callee.Name]; isTop {
				return false
			}
			return g.reachesLoopOwned(e.Args[site.kind.at(len(e.Args))], sc, ti)
		}
		if slots, consumes := g.consumed[callee.Name]; consumes && len(e.Args) == len(slots) {
			for i, takes := range slots {
				if takes && g.reachesLoopOwned(e.Args[i], sc, ti) {
					return true
				}
			}
		}
	}
	return false
}

// bindHandedOver compiles a binding handsOverLoopOwned accepted. The loop's
// collections are held owned while its value is compiled, as they are while a
// jump's arguments are, so the update writes through; and the new name joins
// ownedVars, so that it is disowned if it escapes — `Held seen2` hands the
// collection to a caller who may keep it — and so that a later binding moving
// it on is recognised in turn.
func (g *gen) bindHandedOver(b *body, bind *ast.Bind, sc *scope, ti *tailInfo) {
	var held []string
	for v := range ti.ownedVars {
		if !g.owned[v] {
			g.owned[v] = true
			held = append(held, v)
		}
	}
	g.bind(b, bind, sc)
	for _, v := range held {
		delete(g.owned, v)
	}
	if cname, bound := sc.lookup(bind.Name); bound && g.owned[cname] {
		ti.ownedVars[cname] = true
	}
}

// ctorEscape emits a constructor the loop is answering with, marking shared
// every collection the loop owns that leaves inside it.
//
// The recursion is the point. `Held xs` used to be the only shape handled, by
// looking for a bare name among the arguments — so `Held (Box xs)` built the
// Box out of an argument list nobody had disowned, and a Thread left the loop
// still writable. The caller then had a value the *next* loop over it wrote
// through, which is a wrong answer rather than a slow one: the older Thread
// changed underneath whoever was still holding it.
//
// Constructors are the only thing walked into, and that is exactly what the
// analysis in inplace.go allows to name the collection here — see
// walkEscaping. A `pick`, a `ward` or a call in this position is refused
// there, because there is nothing to write here that would mark what leaves
// through one.
func (g *gen) ctorEscape(b *body, e ast.Expr, sc *scope, ti *tailInfo) string {
	switch e := e.(type) {
	case *ast.Var:
		c := g.expr(b, e, sc)
		if cname, found := sc.lookup(e.Name); found && ti.ownedVars[cname] {
			return fmt.Sprintf("w_disown(%s)", c)
		}
		return c

	case *ast.App:
		if c, isCtor := e.Fn.(*ast.Ctor); isCtor && c.Name != "Source" {
			args := make([]string, len(e.Args))
			for i, a := range e.Args {
				args[i] = g.ctorEscape(b, a, sc, ti)
			}
			return g.ctorValue(b, c.Name, args, c.P, sc)
		}
	}
	return g.expr(b, e, sc)
}

// emitTailJump rebinds the parameters and loops, selecting the member being
// jumped to when this is a merged group.
func (g *gen) emitTailJump(b *body, e *ast.App, sc *scope, ti *tailInfo, member int) {
	// A parameter this loop owns is single-threaded across the jump, and the
	// arguments are where that is true of it: whatever they build from it goes
	// into the slot it came from and nothing else can reach the old value. That
	// makes a helper it is handed over to, or a chain of updates, as writable
	// here as a bare `place` — see yieldsOwned.
	for v := range ti.ownedVars {
		if g.owned[v] {
			continue
		}
		g.owned[v] = true
		defer delete(g.owned, v)
	}

	next := make([]string, len(e.Args))
	for i, arg := range e.Args {
		// A grid this loop owns is updated in place rather than copied.
		if update, ok := g.inPlaceUpdate(b, arg, i, sc, ti); ok {
			next[i] = g.hoist(b, update)
			continue
		}
		next[i] = g.hoist(b, g.expr(b, arg, sc))
	}

	// The arguments are all evaluated before any slot is written, since they
	// usually read the parameters they are about to replace.
	dest := ti.params
	if ti.which != "" {
		dest = ti.slots
	}
	for i := range next {
		b.line("%s = %s;", dest[i], next[i])
	}
	if ti.which != "" {
		b.line("%s = %d;", ti.which, member)
	}
	if ti.region != "" {
		// Every parameter is an unboxed Power, or passed on unchanged from
		// before the loop, so the lines above copied bits or an old pointer
		// and nothing now points at what this turn built. See regions.go.
		var tests []string
		for _, p := range ti.checked {
			tests = append(tests, fmt.Sprintf("w_is_immediate(%s)", p))
		}
		for _, k := range ti.kept {
			tests = append(tests, fmt.Sprintf("(%s).obj == %s", k[0], k[1]))
		}
		switch {
		case len(ti.evac) > 0:
			// A collection carried across the turn is copied out of the
			// region before it goes, once the region is big enough to be
			// worth the copy.
			tests = append(tests, fmt.Sprintf("w_evac_due(&%s)", ti.evacState))
			b.open("if (%s) {", strings.Join(tests, " && "))
			b.line("w_evac_begin(&%s, %s);", ti.evacState, ti.region)
			for _, p := range ti.evac {
				b.line("%s = w_evac(&%s, %s);", p, ti.evacState, p)
			}
			b.line("w_release(%s);", ti.region)
			b.line("w_evac_end(&%s);", ti.evacState)
			b.close("}")
		case len(tests) == 0:
			b.line("w_release(%s);", ti.region)
		default:
			b.line("if (%s) w_release(%s);", strings.Join(tests, " && "), ti.region)
		}
	}
	b.line("continue;")
}

// pickTail compiles a conditional whose branches are in tail position.
func (g *gen) pickTail(b *body, e *ast.App, sc *scope, ti *tailInfo) (string, bool) {
	cond := g.expr(b, e.Args[0], sc)
	res := b.tmp()

	b.open("if ((%s).spirit) {", cond)
	whenLight, lightJumped := g.exprTail(b, e.Args[1], sc, ti)
	if !lightJumped {
		b.line("%s = %s;", res, whenLight)
	}
	b.close("} else {")
	b.indent++
	whenShadow, shadowJumped := g.exprTail(b, e.Args[2], sc, ti)
	if !shadowJumped {
		b.line("%s = %s;", res, whenShadow)
	}
	b.close("}")

	return res, lightJumped && shadowJumped
}

// lazyArgs describes the verbs that evaluate an argument only when they need
// it: which arguments are always evaluated, first, and which are evaluated
// only on one outcome of those and so sit in tail position.
//
//   - `pick c a b` runs one branch, so both are in tail position.
//   - `and a b` looks at b only when a is Light, and `or a b` only when a is
//     Shadow, so `or found (search rest)` is a loop rather than a recursion
//     and never searches past the first find.
//   - `otherwise d h` — `h else d` — works out the default only when h is
//     Stilled, and `rescue` and `snag` likewise for a Weaving. A default is
//     usually the expensive half: `get memo k else compute k` must not
//     compute what the table already has.
//
// Every walker that follows tail positions asks this, so that they cannot
// disagree about where a jump may be.
func lazyArgs(name string, argc int) (first, tail []int, lazy bool) {
	switch {
	case name == "pick" && argc == 3:
		return []int{0}, []int{1, 2}, true
	case (name == "and" || name == "or") && argc == 2:
		return []int{0}, []int{1}, true
	case (name == "otherwise" || name == "rescue" || name == "snag") && argc == 2:
		return []int{1}, []int{0}, true
	}
	return nil, nil, false
}

// lazyTail compiles `and`, `or`, `otherwise`, `rescue` or `snag` in tail
// position: the argument that is always needed first, then a test, and the
// lazy argument only on the side of the test that needs it — where it may be a
// jump. See lazyArgs.
func (g *gen) lazyTail(b *body, e *ast.App, name string, tail int, sc *scope, ti *tailInfo) (string, bool) {
	cond, now, _ := g.lazyTest(b, e, name, sc)
	res := b.tmp()
	b.open("if (%s) {", cond)
	b.line("%s = %s;", res, now)
	b.close("} else {")
	b.indent++
	v, jumped := g.exprTail(b, e.Args[tail], sc, ti)
	if !jumped {
		b.line("%s = %s;", res, v)
	}
	b.close("}")
	return res, false
}

// tailCallees collects, for one definition, every name it calls in tail
// position along with how many arguments it passed. This is the edge set of
// the tail-call graph. own holds every name the program defines at the top
// level, since one of those is not the verb it may share a name with.
func tailCallees(d *ast.Decl, own map[string]bool) map[string]int {
	out := map[string]int{}
	for _, cl := range d.Clauses {
		bound := map[string]bool{}
		for _, p := range cl.Params {
			ast.BindPatternVars(p, bound)
		}
		collectTailCalls(cl.Body, bound, own, out)
	}
	return out
}

// collectTailCalls walks the tail positions of e. It mirrors exprTail exactly:
// anywhere that pass would jump, this one records the call.
func collectTailCalls(e ast.Expr, shadowed, own map[string]bool, out map[string]int) {
	switch e := e.(type) {
	case *ast.Ward:
		for _, arm := range e.Arms {
			inner := copyNames(shadowed)
			ast.BindPatternVars(arm.Pat, inner)
			collectTailCalls(arm.Body, inner, own, out)
		}

	case *ast.Let:
		inner := copyNames(shadowed)
		for _, b := range e.Binds {
			inner[b.Name] = true
		}
		collectTailCalls(e.Body, inner, own, out)

	case *ast.App:
		v, ok := e.Fn.(*ast.Var)
		if !ok || shadowed[v.Name] {
			return
		}
		if _, tail, lazy := lazyArgs(v.Name, len(e.Args)); lazy && !own[v.Name] {
			for _, i := range tail {
				collectTailCalls(e.Args[i], shadowed, own, out)
			}
			return
		}
		out[v.Name] = len(e.Args)
	}
}

func copyNames(s map[string]bool) map[string]bool {
	out := make(map[string]bool, len(s))
	for k := range s {
		out[k] = true
	}
	return out
}
