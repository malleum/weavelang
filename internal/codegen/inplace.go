package codegen

import (
	"fmt"
	"strings"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// In-place collection updates (SPEC.md section 13).
//
// `place g k v` returns a new grid, and the runtime honours that by copying the
// whole cell array. In a loop that is quadratic: twenty thousand single-cell
// updates to a 200x200 grid copy eight hundred million cells. `put w k v` and
// `insert c x` have the same shape: they path-copy the trie, and a map built
// over a million steps keeps a million paths, since the arena never frees.
//
// The copy is only needed when someone else can still see the old collection.
// This pass finds the case where nobody can — a grid, Web or Circle threaded
// through a tail-recursive loop, updated on each turn — and lets the update
// write through instead.
//
// Proving it takes two halves, because neither alone is enough:
//
//   - Statically, that the loop never duplicates the grid. Every mention of the
//     parameter must be either the grid being updated in the tail call, or an
//     argument to a verb that reads without keeping a reference. If the grid is
//     bound to another name, stored in a structure, captured by a lambda, or
//     passed anywhere else, the analysis gives up.
//
//   - Dynamically, that the grid did not arrive already shared. The first call
//     usually passes a grid the caller still holds — `step sheet 2000` hands
//     over the memoised `sheet` — so the runtime marks a grid shared when it is
//     built and owned only when it is the copy that `place` itself just made. The
//     first update in the loop copies; every later one writes through.
//
// The result is that a loop of updates costs one copy rather than one per turn,
// without the compiler having to reason about anything outside the function.

// ownable describes a collection type that can be updated in place: the verb
// that updates it, and the verbs that read it without keeping a reference.
//
// A verb that hands back something sharing the collection's storage is
// deliberately absent — `cells`, `keys`, `vals`, `items`, `members` — since the
// Thread it returns outlives the call.
type ownable struct {
	// update is the verb whose result may write through, and owned is the C
	// function that does it.
	update, owned string
	// arity is how many arguments the update verb takes.
	arity int
	// dataLast marks a collection whose verbs take it as their *last*
	// argument rather than their first. That is the sequence convention, and
	// what lets `mend i x xs` sit in a pipeline: `place g k v` names the grid
	// first, `mend` names the Thread last.
	dataLast bool
	// also are further verbs that update the collection the same way, each
	// with its own owned form. `twist` is `mend` with the new value worked
	// out from the old one, and is as safe to write through.
	also []ownableVerb
}

// sharesStorage names the prelude verbs whose result can still reach the
// collection they were given, so that naming an owned collection there would
// leave a second way to see it.
//
// There are two ways for that to happen and both are here. Nine verbs hand back
// a *window* on the argument's array — `w_thread(t->items + k, …)` — so writing
// through the original would be seen through the window. Three more hand the
// argument itself straight back when there is nothing to do: `mend` and `twist`
// at a position that is not there, `place` at a knot off the grid.
//
// This replaced a per-type whitelist of about seventeen verbs. The whitelist
// was the wrong shape: every verb it did not mention was refused, which is
// nearly the whole prelude, and adding a verb silently narrowed the analysis
// further. A blacklist plus the type rule below turns that round — a verb has
// to *earn* its way out, and a test fails if a new prelude verb is not
// classified either way.
var sharesStorage = map[string]bool{
	// A window on the argument's own array.
	"take": true, "drop": true, "sever": true, "strands": true,
	"takewhile": true, "dropwhile": true, "chunk": true, "windows": true,
	"cells": true,
	// The argument itself, when the update had nowhere to go.
	"mend": true, "twist": true, "place": true, "wind": true,
}

// ownableVerb is one more way to update a collection: the verb, the C function
// that writes through, and how many arguments it takes.
type ownableVerb struct {
	verb, owned string
	arity       int
}

// updates lists every verb that may write through this collection, the main
// one first.
func (o ownable) updates() []ownableVerb {
	out := []ownableVerb{{o.update, o.owned, o.arity}}
	return append(out, o.also...)
}

// at reports which argument of an n-argument call holds the collection.
func (o ownable) at(n int) int {
	if o.dataLast {
		return n - 1
	}
	return 0
}

var ownables = map[string]ownable{
	types.PatternCon: {
		update: "place", owned: "wp_place_owned", arity: 3,
	},
	types.WebCon: {
		update: "put", owned: "wp_put_owned", arity: 3,
		also: []ownableVerb{
			{"forget", "wp_forget_owned", 2},
			{"tend", "wp_tend_owned", 4},
		},
	},
	// A Link's `slots` and `nodes` never change, so binding copies only the two
	// int32 arrays — eight bytes a node. That makes the shared path cheap
	// enough that failing to thread a Link single-threadedly is slow rather
	// than hopeless, which is not true of the others here.
	types.LinkCon: {
		update: "bind", owned: "wp_bind_owned", arity: 3,
	},
	types.CircleCon: {
		update: "insert", owned: "wp_insert_owned", arity: 2,
		also: []ownableVerb{{"remove", "wp_remove_owned", 2}},
	},
	// A Thread's buffer is one block, like a Pattern's, so it takes the same
	// one bit and the same proof. What is different is that a Thread's storage
	// can be shared without a second buffer: `take`, `drop`, `sever`,
	// `strands` and the Thread patterns all hand back a window on it,
	// so none of them appears here. Every verb that does returns an element or
	// a number, never a view.
	types.ThreadCon: {
		update: "mend", owned: "wp_mend_owned", arity: 3, dataLast: true,
		also: []ownableVerb{
			{"twist", "wp_twist_owned", 3},
			{"wind", "wp_wind_owned", 3},
		},
	},
}

// ownedParams reports, for each parameter of a self-tail-recursive definition,
// whether an update to it in the tail call may write through.
func (g *gen) ownedParams(d *ast.Decl) []bool {
	kinds := g.ownableParams(d)
	out := make([]bool, d.Arity())
	for i, kind := range kinds {
		out[i] = kind != "" && g.paramIsSingleThreaded(d, i, kind)
	}
	return out
}

// groupOwnedSlots reports which shared slots of a merged group of mutually tail
// recursive definitions may be updated in place.
//
// This used to answer nothing at all — "proving a grid is threaded without
// duplication would have to hold for every path through every member, not one
// loop". It does have to, and that is the whole of it: the members are one loop
// over one slot array, so slot i is the same C variable in every member, and a
// jump between them rebinds it exactly as a self-call rebinds a parameter. The
// proof is the same proof run once per member, and it holds for the group only
// if it holds for all of them.
//
// What it was worth: a Web threaded through two mutually recursive functions
// went 630 ms and 1102 MB to 9 ms and 10 MB, because without this every one of
// the 400,000 turns path-copied the whole map.
func (g *gen) groupOwnedSlots(members []*ast.Decl, width int) []bool {
	out := make([]bool, width)
	if g.opts.DisableInPlace || len(members) == 0 {
		return out
	}
	byName := map[string]int{}
	for _, d := range members {
		byName[d.Name] = d.Arity()
	}
	for i := 0; i < width; i++ {
		// Every member must hold the same kind of collection in this slot.
		// A member that does not reach the slot at all cannot be trusted with
		// it: it may be jumped to with the slot live and leave it alone.
		kind := ""
		fits := true
		for _, d := range members {
			kinds := g.ownableParams(d)
			if i >= len(kinds) || kinds[i] == "" || (kind != "" && kinds[i] != kind) {
				fits = false
				break
			}
			kind = kinds[i]
		}
		if !fits {
			continue
		}
		out[i] = g.slotIsSingleThreaded(members, byName, i, kind)
	}
	return out
}

// slotIsSingleThreaded runs the single-threading proof over one slot, in every
// clause of every member of the group.
func (g *gen) slotIsSingleThreaded(members []*ast.Decl, byName map[string]int, i int, con string) bool {
	kind := ownables[con]
	updated := false
	for _, d := range members {
		for _, cl := range d.Clauses {
			if i >= len(cl.Params) {
				return false
			}
			p, isVar := cl.Params[i].(*ast.PVar)
			if !isVar {
				// Destructured or ignored: no name to thread through, and
				// nothing this clause could duplicate either.
				continue
			}
			v := &visitor{g: g, con: con, name: p.Name, self: d.Name, group: byName,
				index: i, arity: d.Arity(), kind: kind, twineAt: -1}
			// A guard is read before the body and is not the answer, so it is
			// walked out of tail position: naming the collection there is a
			// read like any other, and handing it to something that keeps it
			// fails the proof exactly as it would in the body.
			if cl.Guard != nil && !v.walk(cl.Guard, false) {
				g.whyCopied(v, "`%s` copies `%s` on every turn instead of writing through it", shown(d), p.Name)
				return false
			}
			if !v.walk(cl.Body, true) {
				g.whyCopied(v, "`%s` copies `%s` on every turn instead of writing through it", shown(d), p.Name)
				return false
			}
			updated = updated || v.updated
		}
	}
	// Worth nothing unless some clause writes: without an update the owned form
	// is never emitted and the mark only costs a disown on the way out.
	return updated
}

// ownableParams names, for each parameter, the collection type it holds, or the
// empty string when it is not one that can be updated in place. w_disown must
// never be applied to anything else.
func (g *gen) ownableParams(d *ast.Decl) []string {
	out := make([]string, d.Arity())
	sch, ok := g.info.Decls[d.Name]
	if !ok {
		return out
	}
	t := sch.Body
	for i := 0; i < d.Arity(); i++ {
		fn, ok := types.Resolve(t).(*types.Fn)
		if !ok {
			return out
		}
		if con, ok := types.Resolve(fn.From).(*types.Con); ok {
			if _, isOwnable := ownables[con.Name]; isOwnable {
				out[i] = con.Name
			}
		}
		t = fn.To
	}
	return out
}

// isLoopCall reports whether a call goes back round the loop this parameter is
// threaded through: the definition itself, or — for a group of mutually tail
// recursive definitions compiled as one loop — any member of it.
//
// The group case is the same fact about one loop. The members share a slot
// array, so parameter i of every member is the same C variable, and a jump
// between them rebinds it exactly as a self-call does.
func (v *visitor) isLoopCall(name string, argc int) bool {
	if v.group != nil {
		arity, member := v.group[name]
		return member && argc == arity
	}
	return name == v.self && argc == v.arity
}

// paramIsSingleThreaded checks every clause for a use of parameter i that could
// leave a second reference behind.
//
// When it refuses, it also says why, into g.opts.Why if anyone is listening.
// The answer the compiler acts on is the bool; the explanation is for the
// reader, who otherwise has to read the generated C to find out that a whole
// buffer is being copied every turn. See `weave build -why`.
func (g *gen) paramIsSingleThreaded(d *ast.Decl, i int, con string) bool {
	kind := ownables[con]
	updated := false

	for _, cl := range d.Clauses {
		if i >= len(cl.Params) {
			return false
		}
		p, ok := cl.Params[i].(*ast.PVar)
		if !ok {
			// The parameter is destructured or ignored, so there is no name to
			// thread through.
			continue
		}
		v := &visitor{g: g, con: con, name: p.Name, self: d.Name, index: i, arity: d.Arity(), kind: kind, twineAt: -1}
		if cl.Guard != nil && !v.walk(cl.Guard, false) {
			g.whyCopied(v, "`%s` copies `%s` on every turn instead of writing through it", shown(d), p.Name)
			return false
		}
		if !v.walk(cl.Body, true) {
			g.whyCopied(v, "`%s` copies `%s` on every turn instead of writing through it", shown(d), p.Name)
			return false
		}
		updated = updated || v.updated
	}

	// Only worth anything if some clause actually updates the collection in its
	// tail call; otherwise nothing would use the owned form. That is not a
	// refusal and is not reported: there was nothing to gain.
	return updated
}

// whyCopied records, for `weave build -why`, that a collection has to be copied
// rather than written through, and where the mention that lost it is.
//
// A visitor with no blame refused nothing — the walk succeeded and the answer
// was no for some other reason, most often that nothing updated the collection
// at all, which costs nothing and is not worth a line.
func (g *gen) whyCopied(v *visitor, format string, args ...any) {
	if g.opts.Why == nil || v.blame == "" {
		return
	}
	// One mention, one line. Several analyses walk the same body — a parameter
	// is asked whether it can be written through and whether it can be taken
	// over from the caller, and a fold's accumulator is asked twice more — so
	// one lambda that captures the collection can lose it four times over.
	// They are all the same sentence to the reader, and the same caret.
	for _, seen := range g.opts.Why.All() {
		if seen.Pos == v.blameP {
			return
		}
	}
	g.opts.Why.AddHint(v.blameP, v.blame, format, args...)
}

// visitor walks a clause body checking that `name` is used only in ways that
// cannot leave another reference to it.
type visitor struct {
	g    *gen   // for the recorded types, and for which definitions are memoised
	con  string // the collection's type constructor, e.g. types.ThreadCon
	name string // the parameter being traced
	self string // the enclosing definition
	// group is every member of a mutually tail-recursive set and its arity,
	// when this parameter is threaded through the loop they were merged into.
	// A call to any of them is the loop going round again. Nil for a plain
	// self-recursive definition, where `self` and `arity` say the same thing.
	group   map[string]int
	index   int // which parameter it is
	arity   int
	kind    ownable // what sort of collection it is
	updated bool    // a tail call updates it in place
	// fold marks the accumulator of a braid rather than a parameter of a tail
	// recursion. The difference is only where the update may appear: a loop
	// updates it in the tail call's argument, a fold in the lambda's result.
	fold bool
	// twineAt is the slot the collection occupies when the accumulator is a
	// Twine of state, or -1 when the accumulator is the collection itself.
	twineAt int
	// gentledEscapes records that a `Gentled` answer handed the collection out,
	// which obliges the loop to disown it at the end even when it was lent the
	// collection by an enclosing loop rather than given it.
	gentledEscapes bool
	// unchangedOnly asks tailArgStaysPut a narrower question: whether every
	// tail call hands the parameter back as it is, not merely updated.
	unchangedOnly bool
	// blame is the first mention that lost the collection, and where it is.
	// Only `weave build -why` reads it: the analysis answers a bool, and this
	// is what it would say if asked to explain the answer. The *first* refusal
	// is kept because the walk goes outside-in and the innermost refusal is the
	// one that names an expression the reader wrote.
	blame  string
	blameP token.Pos
}

// refuse records why the collection cannot be held, and answers false so that
// it reads as the `return false` it replaces.
func (v *visitor) refuse(pos token.Pos, format string, args ...any) bool {
	if v.blame == "" {
		v.blame, v.blameP = fmt.Sprintf(format, args...), pos
	}
	return false
}

// walk reports whether every use of the parameter in e is safe. tail says
// whether e is in tail position.
func (v *visitor) walk(e ast.Expr, tail bool) bool {
	switch e := e.(type) {
	case *ast.Var:
		if e.Name != v.name {
			return true
		}
		// Returning the grid is allowed: it escapes to the caller, and codegen
		// marks it shared on the way out. Anywhere else a bare mention copies
		// the reference, which is what must not happen.
		if !tail {
			return v.refuse(e.P, "`%s` is named here, where a second reference to it could outlive the call", v.name)
		}
		return true

	case *ast.IntLit, *ast.FloatLit, *ast.CharLit, *ast.TextLit, *ast.Ctor, *ast.Bad:
		return true

	case *ast.App:
		return v.walkApp(e, tail)

	case *ast.Lambda:
		// A lambda that mentions the collection captures it, and a closure can
		// outlive the turn that made it — unless it was handed straight to a
		// prelude verb, which cannot keep it past the call. `span a b as (j : …
		// nth j xs …)` reads the Thread through a lambda that is gone before
		// the next statement, and refusing that cost the whole loop.
		free := map[string]bool{}
		bound := map[string]bool{}
		for _, p := range e.Params {
			ast.BindPatternVars(p, bound)
		}
		ast.FreeVars(e.Body, bound, free)
		if free[v.name] {
			return v.refuse(e.P, "this lambda captures `%s`, and a closure can outlive the turn that made it", v.name)
		}
		return true

	case *ast.Let:
		// A binding may *move* the collection rather than take a second
		// reference to it. `weave rows2 is mend r c x rows` is the same
		// single-threaded update as writing that call in the tail call's own
		// argument, and it was refused only because the walk below sees `rows`
		// named outside tail position — which is the right rule for a mention
		// and the wrong one for a handover.
		//
		// What makes it a handover rather than a copy is that the old name is
		// never read again. So the move is allowed exactly when nothing after
		// this binding mentions it, and from there the collection *is* the new
		// name: everything below traces that instead, on the same terms, so a
		// second reference to `rows2` fails where a second reference to `rows`
		// would have.
		//
		// The name is put back on the way out. A `weave` inside one arm of a
		// ward must not rename the collection for the other arms.
		saved := v.name
		defer func() { v.name = saved }()

		for i, b := range e.Binds {
			if v.movesInto(b, e.Binds[i+1:], e.Body) {
				v.updated = true
				v.name = b.Name
				continue
			}
			// Binding the grid to another name gives it a second owner.
			if !v.walk(b.Value, false) {
				return false
			}
			if b.Pat != nil {
				// A binding that takes its value apart may shadow the traced
				// name; it can never *be* it, since its value has just been
				// walked and a bare mention there would already have failed.
				shadowed := map[string]bool{}
				ast.BindPatternVars(b.Pat, shadowed)
				if shadowed[v.name] {
					return true
				}
				continue
			}
			if b.Name == v.name {
				// The parameter is shadowed from here on, so later code cannot
				// reach it.
				return true
			}
		}
		return v.walk(e.Body, tail)

	case *ast.Ward:
		if !v.walk(e.Subject, false) {
			return false
		}
		for _, arm := range e.Arms {
			bound := map[string]bool{}
			ast.BindPatternVars(arm.Pat, bound)
			if bound[v.name] {
				continue // shadowed in this arm
			}
			if arm.Guard != nil && !v.walk(arm.Guard, false) {
				return false
			}
			if !v.walk(arm.Body, tail) {
				return false
			}
		}
		return true

	case *ast.ThreadLit:
		return v.allSafe(e.Elems)
	case *ast.TwineLit:
		// The step of a fold whose accumulator is a Twine of state rebuilds it
		// here, and the slot the collection lives in is where its update has to
		// be. The other slots are evaluated after that one, so they may not
		// mention it: they would see a write that has not happened.
		if v.fold && tail && v.twineAt >= 0 && v.twineAt < len(e.Elems) {
			// The collection handed back as it came, `(acc, add r 1)` in the
			// arm that found nothing to change, is as safe as a bare
			// accumulator returned from its own step: it is the one reference,
			// leaving by the door it came in.
			passed := false
			if pv, isVar := e.Elems[v.twineAt].(*ast.Var); isVar && pv.Name == v.name {
				passed = true
			}
			if passed || v.isUpdateOf(e.Elems[v.twineAt]) {
				for i, el := range e.Elems {
					if i == v.twineAt {
						continue
					}
					free := map[string]bool{}
					ast.FreeVars(el, map[string]bool{}, free)
					if free[v.name] {
						return v.refuse(el.Pos(), "`%s` is read here, after its own slot of the state has been written", v.name)
					}
				}
				if !passed {
					v.updated = true
				}
				return true
			}
		}
		return v.allSafe(e.Elems)
	case *ast.WebLit:
		for _, p := range e.Pairs {
			if !v.walk(p.Key, false) || !v.walk(p.Val, false) {
				return false
			}
		}
		return true
	}
	return true
}

// walkEscaping walks one argument of a constructor the loop is answering with.
//
// What may name the collection here is exactly what codegen marks shared
// there, and no more: the name itself, or another constructor holding it,
// however deep they nest. See ctorEscape in tailcall.go — the two rules are
// one rule, and they were not.
//
// The old rule was `walk(arg, true)`, which let tail position carry on down
// through anything: `Held (pick c xs ys)` and `Held (Box xs)` both named the
// collection in a place the walk called tail and codegen never reached, so the
// Thread left the loop still owned and the next loop over it wrote through
// what the caller was still holding. Both are now reads, which refuses the
// bare mention. `Held xs` — the shape the permission was written for — is
// unaffected, and `Held (Box xs)` is now allowed rather than wrong.
func (v *visitor) walkEscaping(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Var:
		return v.walk(e, true)
	case *ast.App:
		if c, isCtor := e.Fn.(*ast.Ctor); isCtor && c.Name != "Source" {
			for _, arg := range e.Args {
				if !v.walkEscaping(arg) {
					return false
				}
			}
			return true
		}
	}
	return v.walk(e, false)
}

// movesInto reports whether this binding hands the traced collection over
// rather than taking a second reference to it: its value is an update of the
// collection, and nothing after it mentions the old name.
//
// "Nothing after it" is asked of the remaining bindings and the body together,
// and asked bluntly — a mention anywhere in them refuses the move, even one the
// scoping rules would have shadowed. A handover is worth having when it is
// obvious and not worth being clever about.
func (v *visitor) movesInto(b *ast.Bind, rest []*ast.Bind, body ast.Expr) bool {
	if b.Pat != nil || b.Name == "" || len(b.Params) > 0 || b.Name == v.name {
		return false
	}
	if !v.isUpdateOf(b.Value) {
		return false
	}
	for _, later := range rest {
		if mentions(later.Value, v.name) {
			return false
		}
	}
	return !mentions(body, v.name)
}

// mentions reports whether a name occurs free anywhere in an expression.
func mentions(e ast.Expr, name string) bool {
	free := map[string]bool{}
	ast.FreeVars(e, map[string]bool{}, free)
	return free[name]
}

func (v *visitor) allSafe(es []ast.Expr) bool {
	return v.allSafeExcept(es, -1)
}

// readsAreSafe walks the arguments of a call that has already been cleared as a
// read, skipping the one holding the collection.
//
// A lambda written out *here* is different from a lambda anywhere else. It is
// handed straight to a verb that cannot keep it, so the closure dies with the
// call and a mention of the collection inside it is a read like any other —
// `span a b as (j : nth j xs)` reads the Thread through a closure that is gone
// before the next statement. Everywhere else a lambda may be stored, and a
// capture is refused.
//
// The body is then walked with that permission spent: a bare mention still
// fails, since the lambda would be handing the collection out.
func (v *visitor) readsAreSafe(args []ast.Expr, skip int) bool {
	for i, a := range args {
		if i == skip {
			continue
		}
		if lam, isLambda := a.(*ast.Lambda); isLambda {
			if !v.walk(lam.Body, false) {
				return false
			}
			continue
		}
		if !v.walk(a, false) {
			return false
		}
	}
	return true
}

// allSafeExcept is allSafe over every argument but one, which the caller has
// already accounted for as the collection itself.
func (v *visitor) allSafeExcept(es []ast.Expr, skip int) bool {
	for i, e := range es {
		if i == skip {
			continue
		}
		if !v.walk(e, false) {
			return false
		}
	}
	return true
}

// walkApp handles the two shapes where mentioning the parameter is allowed: a
// read-only verb, and the update inside the loop's own tail call.
func (v *visitor) walkApp(e *ast.App, tail bool) bool {
	callee, isVar := e.Fn.(*ast.Var)

	// A fold's update is its result: the lambda hands back the collection it
	// just wrote to, and nothing else sees the old one.
	if v.fold && tail && v.isUpdateOf(e) {
		v.updated = true
		return true
	}

	// So is a fold *over* it. `braid (t o : items o | braid (u p : put u …) t)`
	// is two loops writing to one map, and the outer accumulator is as
	// single-threaded as the inner one — without this the inner fold's seed
	// arrives shared on every turn of the outer, and copies the whole map.
	if v.fold && tail && v.isFoldOf(e) {
		v.updated = true
		return true
	}
	if v.fold && tail && v.isProjectedFoldOf(e) {
		v.updated = true
		return true
	}

	// A `gentle` step answers `Woven acc` to carry on and `Gentled x` to stop.
	// The Woven payload is the accumulator the next turn will see, so it is
	// this fold's tail position. The Gentled payload is the *answer* leaving
	// the fold, and a collection handed out there would escape still marked
	// owned, so it is read like any other argument.
	if v.fold && tail && len(e.Args) == 1 {
		if c, isCtor := e.Fn.(*ast.Ctor); isCtor {
			switch c.Name {
			case "Woven":
				return v.walk(e.Args[0], true)
			case "Gentled":
				// The answer may be the collection itself — `Gentled m`, the
				// state as it stands when the loop is done, which is how a
				// `churn` hands back what it built. That is an escape like a
				// bare mention in tail position, and it is made safe the same
				// way: the loop disowns its accumulator when it ends, and the
				// answer is that same object. See gentledEscapes.
				if !v.walkEscaping(e.Args[0]) {
					return false
				}
				free := map[string]bool{}
				ast.FreeVars(e.Args[0], map[string]bool{}, free)
				if free[v.name] {
					v.gentledEscapes = true
				}
				return true
			}
		}
	}

	// A constructor in tail position hands the collection to the caller inside
	// something — `Held xs` is the shape a search answers with. That is the same
	// escape a bare mention in tail position is, and codegen disowns it in the
	// same place, so it is allowed on the same terms. Naming it twice is fine
	// here where it is not in a tail call's arguments: both references are to
	// the one object and disowning it once covers them.
	//
	// Advent of Code 2025 day 10's back-substitution ends `Held xs`, and
	// refusing that cost it a copy of the whole solution vector per row.
	if tail && !v.fold {
		if _, isCtor := e.Fn.(*ast.Ctor); isCtor {
			for _, arg := range e.Args {
				if !v.walkEscaping(arg) {
					return false
				}
			}
			return true
		}
	}

	// `pick` is the one builtin whose arguments are themselves in tail
	// position, since only the taken branch runs — the same rule tailcall.go
	// follows. Without this, a loop written `pick done acc (go (place …) …)`
	// looks to the analysis like an update buried in an ordinary call, and
	// copies on every turn while the `ward` spelling of the same loop does
	// not.
	//
	// The other verbs with a lazy argument leave it in tail position too; see
	// lazyArgs.
	if isVar && !v.g.defined(callee.Name) {
		if first, lazyTail, lazy := lazyArgs(callee.Name, len(e.Args)); lazy {
			for _, i := range first {
				if !v.walk(e.Args[i], false) {
					return false
				}
			}
			for _, i := range lazyTail {
				if !v.walk(e.Args[i], tail) {
					return false
				}
			}
			return true
		}
	}

	// The self tail call may update the parameter in place, so long as this is
	// the only mention of it in the whole call.
	//
	// "The only mention" is not a tidiness rule, it is the whole correctness of
	// the update. The arguments of a tail call are evaluated in order into the
	// loop's slots, so an update at one of them writes through *before* a later
	// one is evaluated — and a later argument that reads the collection would
	// see a write that, in the language, has not happened. That is why a read
	// anywhere else in the body is fine and a read in a sibling argument is
	// not: everything else runs first.
	if tail && isVar && v.isLoopCall(callee.Name, len(e.Args)) {
		updating := v.index < len(e.Args) && v.isUpdateOf(e.Args[v.index])
		for i, arg := range e.Args {
			if i == v.index {
				if v.isUpdateOf(arg) {
					v.updated = true
					continue
				}
				// Handed straight back into its own slot, unchanged. The next
				// turn holds exactly the reference this one did, so this is as
				// single-threaded as updating it — and it is what every loop
				// with a branch that skips the update looks like, which is most
				// of them: "this pair is already joined, go on to the next".
				//
				// Without this the whole loop copies on every turn, including
				// the turns that do update.
				if held, ok := arg.(*ast.Var); ok && held.Name == v.name {
					continue
				}
			}
			if updating {
				// This argument is evaluated after the write, so it may not
				// look at the collection at all.
				free := map[string]bool{}
				ast.FreeVars(arg, map[string]bool{}, free)
				if free[v.name] {
					return v.refuse(arg.Pos(),
						"this argument reads `%s` after the update beside it has already written through, "+
							"so it would see a write that the program has not made yet", v.name)
				}
				continue
			}
			if !v.walk(arg, false) {
				return false
			}
		}
		return true
	}

	// A call that only *reads* the collection may name it, wherever in the
	// argument list it sits.
	//
	// Two things have to hold, and between them they replace the old whitelist
	// of blessed verbs. The callee must not be one of the twelve whose result
	// can still reach the collection's storage (see sharesStorage). And the
	// collection's type must not occur anywhere in the call's *result* type —
	// which is what stops `copies 3 g`, `weld [g] xs` or `put w k g` from
	// quietly keeping it, since a verb that hands the collection back inside
	// something has that something's type say so.
	//
	// A user-defined function is read the same way, unless it is `remember`ed:
	// a memo table keeps its arguments for the rest of the program, and no
	// type can say that.
	//
	// The result-type rule is only about the collection being *handed over*. If
	// it is never an argument — only read inside a lambda the call is holding —
	// then the call cannot have been given it to put anywhere, and the walk of
	// the lambda's body has already refused every way the closure could hand it
	// out. All that is left to rule out is the closure itself surviving the
	// call, which it can only do inside a function the call returns. So that
	// case asks a weaker question: does the result carry a function?
	//
	// That distinction is the whole of `span (add c 1) w as (j : mul (nth j pr)
	// (nth j xs)) | sum` — a read of `xs` through a lambda, inside a `bend`
	// whose result is a Thread. The old rule saw a Thread in the result and gave
	// up, which cost Advent of Code 2025 day 10 a copy of the whole solution
	// vector per back-substitution: 277 MB of `mend`.
	if isVar && len(e.Args) > 0 && v.calleeCannotRetain(callee.Name) {
		at := -1
		for i, a := range e.Args {
			if held, isVar := a.(*ast.Var); isVar && held.Name == v.name {
				if at >= 0 {
					return v.refuse(a.Pos(), "`%s` is named twice in one call", v.name)
				}
				at = i
			}
		}
		var held types.Type
		if at >= 0 {
			held = v.g.info.Types[e.Args[at]]
		}
		if v.resultIsClear(e, at >= 0, held) && v.readsAreSafe(e.Args, at) {
			return true
		}
		// Otherwise this was not a read after all — the collection is in there
		// somewhere the rule cannot account for — so let the branches below
		// have their turn.
	}

	if !v.walk(e.Fn, false) {
		return false
	}
	return v.allSafe(e.Args)
}

// calleeCannotRetain reports whether a call is one that cannot keep what it is
// given past the call itself.
//
// A prelude verb qualifies, bar the twelve whose result can still reach the
// collection's storage (see sharesStorage). So does the program's own function,
// unless it is `remember`ed: a memo table keeps its arguments for the rest of
// the program, and no type can say that.
func (v *visitor) calleeCannotRetain(callee string) bool {
	if sharesStorage[callee] {
		return false
	}
	if v.g == nil {
		return false // no recorded types, so nothing can be proved
	}
	if _, isTop := v.g.topFns[callee]; isTop {
		return !v.g.memoed[callee]
	}
	_, isBuiltin := builtins[callee]
	return isBuiltin
}

// resultIsClear reports whether what a call hands back can be trusted not to
// carry the collection away.
//
// `handedOver` says the collection is an argument of this call. Then the
// question is whether the result could contain it — `copies 3 g`, `weld [g] xs`
// and `put w k g` all have the collection's own type constructor in their
// result, which is what says so.
//
// Otherwise the collection is only mentioned inside a lambda this call is
// holding, and the walk of that lambda's body has already refused every way it
// could hand the collection out. What is left is the closure outliving the
// call, which needs the result to be, or to contain, a function.
func (v *visitor) resultIsClear(e *ast.App, handedOver bool, held types.Type) bool {
	t, known := v.g.info.Types[e]
	if !known {
		return false
	}
	if handedOver {
		// The question is whether the result can *be* the collection, or hold
		// it, and the collection's whole type is what answers that — not its
		// type constructor. `rows as air` hands back a `Thread Air` from a
		// `Thread Earth`: both are Threads, and no `Thread Earth` is anywhere in
		// the answer, so the argument cannot have ended up in it. Asking only
		// after the constructor refused every verb that returns a Thread at all,
		// which is most of the ones a program reads a Thread with.
		//
		// It stays exactly as strict where it was doing work: `copies 3 g`,
		// `weld [g] xs` and `put w k g` all have the collection's own type in
		// their result, because that is what putting it inside something does.
		if held != nil {
			return !mentionsType(t, held)
		}
		return !mentionsCon(t, v.con)
	}
	return !carriesFn(t)
}

// mentionsType reports whether `want` occurs anywhere in t. Like mentionsCon it
// answers yes for anything it cannot see into, since an unresolved variable
// could be instantiated with the collection itself.
func mentionsType(t, want types.Type) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return true
	}
	if sameType(con, want) {
		return true
	}
	for _, a := range con.Args {
		if mentionsType(a, want) {
			return true
		}
	}
	return false
}

// sameType compares two resolved types structurally. Anything not a concrete
// constructor answers yes, so an unresolved variable is read as "it could be".
func sameType(a, b types.Type) bool {
	ca, aok := types.Resolve(a).(*types.Con)
	cb, bok := types.Resolve(b).(*types.Con)
	if !aok || !bok {
		return true
	}
	if ca.Name != cb.Name || len(ca.Args) != len(cb.Args) {
		return false
	}
	for i := range ca.Args {
		if !sameType(ca.Args[i], cb.Args[i]) {
			return false
		}
	}
	return true
}

// carriesFn reports whether a function could be hiding anywhere in a type. It
// answers yes for anything it cannot see into, since an unresolved variable
// could be instantiated with one.
func carriesFn(t types.Type) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return true
	}
	for _, a := range con.Args {
		if carriesFn(a) {
			return true
		}
	}
	return false
}

// mentionsCon reports whether a type constructor occurs anywhere in a type. It
// answers yes for anything it cannot see into — an unresolved variable could be
// instantiated with the collection itself, and a function could hand it back.
func mentionsCon(t types.Type, name string) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return true
	}
	if con.Name == name {
		return true
	}
	for _, a := range con.Args {
		if mentionsCon(a, name) {
			return true
		}
	}
	return false
}

// isUpdateVerb reports whether a name is one of this collection's updating
// verbs, and how many arguments that one takes. They do not all take the same
// number — `put w k v` against `forget w k` — so the arity has to come from
// the verb rather than from the collection.
func (v *visitor) isUpdateVerb(name string) (int, bool) {
	for _, u := range v.kind.updates() {
		if u.verb == name {
			return u.arity, true
		}
	}
	return 0, false
}

// isUpdateOf reports whether e hands the traced collection on: an update verb
// applied to it, or a call to a function that consumes it (see consume.go).
// Either way exactly one reference goes in and one comes out.
func (v *visitor) isUpdateOf(e ast.Expr) bool {
	return v.isUpdateVerbOf(e) || v.isMoveOf(e)
}

func (v *visitor) isUpdateVerbOf(e ast.Expr) bool {
	app, ok := e.(*ast.App)
	if !ok {
		return false
	}
	callee, ok := app.Fn.(*ast.Var)
	if !ok {
		return false
	}
	arity, isUpdate := v.isUpdateVerb(callee.Name)
	if !isUpdate || len(app.Args) != arity {
		return false
	}
	at := v.kind.at(len(app.Args))
	// The target is the traced collection, or another update of it. A chain —
	// `put (put w a 1) b 2` — is as single-threaded as one update: each link
	// hands its result straight to the next and nothing else sees it.
	if target, isVar := app.Args[at].(*ast.Var); !isVar || target.Name != v.name {
		if !v.isUpdateOf(app.Args[at]) {
			return false
		}
	}
	return v.allSafeExcept(app.Args, at)
}

// isFoldOf reports whether e is a fold seeded with the traced collection whose
// own accumulator is single-threaded in turn.
func (v *visitor) isFoldOf(e ast.Expr) bool {
	at, ok := v.foldOf(e)
	return ok && at < 0
}

// isProjectedFoldOf reports whether e takes the traced collection back out of
// a fold whose accumulator is a Twine of state with the collection in one half:
//
//	tiltcol g c is span 0 (rows g | sub 1) | braid step (g, 0) | former
//
// The Twine is built for the seed and taken apart again at the end, so the
// collection inside it has one reference all the way through, exactly as a
// bare accumulator would. Refusing it cost a copy of the whole grid on every
// call: 1.8 s against 0.21 s for the same loop written by hand.
func (v *visitor) isProjectedFoldOf(e *ast.App) bool {
	if len(e.Args) != 1 || v.g == nil {
		return false
	}
	want := v.projection(e.Fn)
	if want < 0 {
		return false
	}
	inner := e.Args[0]
	if in, ok := v.rescuedFold(inner); ok {
		inner = in
	}
	app, isApp := inner.(*ast.App)
	if !isApp || len(app.Args) != 3 {
		return false
	}
	if tw, isTwine := app.Args[1].(*ast.TwineLit); !isTwine || len(tw.Elems) != 2 {
		return false
	}
	at, ok := v.foldOf(e.Args[0])
	return ok && at == want
}

// projection reports which slot of a pair fn hands back: a lambda taking the
// pair apart and answering one of its names, which is what `| (former)` and
// `| ((a, _) gives a)` both are. -1 for anything else.
func (v *visitor) projection(fn ast.Expr) int {
	switch fn := fn.(type) {
	case *ast.Lambda:
		if len(fn.Params) != 1 {
			return -1
		}
		tw, isTwine := fn.Params[0].(*ast.PTwine)
		body, isVar := fn.Body.(*ast.Var)
		if !isTwine || !isVar || len(tw.Elems) != 2 {
			return -1
		}
		for i, el := range tw.Elems {
			if pv, isName := el.(*ast.PVar); isName && pv.Name == body.Name {
				return i
			}
		}
	}
	return -1
}

// foldOf reports whether e is a fold seeded with the traced collection, either
// bare or as one slot of a Twine literal, whose step keeps it single-threaded.
// at is the slot, or -1 for a bare seed.
func (v *visitor) foldOf(e ast.Expr) (int, bool) {
	// A `Weaving` unwrapped back to the accumulator. `gentle` answers
	// `Weaving b c` where `braid` answers `b`, so a gentle can only *be* the
	// tail expression of a fold whose accumulator is itself a Weaving — which
	// means the enclosing fold is a gentle too. Every other way of putting one
	// in tail position goes through `rescue`, and this is that door.
	if inner, ok := v.rescuedFold(e); ok {
		e = inner
	}

	app, ok := e.(*ast.App)
	if !ok || len(app.Args) != 3 {
		return -1, false
	}
	callee, ok := app.Fn.(*ast.Var)
	// `gentle` is `braid` that may stop, and its accumulator is threaded the
	// same way: the step answers `Woven acc` to carry on, which walk already
	// reads as this fold's tail position, and `Gentled x` to leave — where walk
	// reads the payload as escaping, so a collection handed out there fails the
	// proof exactly as it should.
	if !ok || (callee.Name != "braid" && callee.Name != "gentle") {
		return -1, false
	}
	at := -1
	switch seed := app.Args[1].(type) {
	case *ast.Var:
		if seed.Name != v.name {
			return -1, false
		}
	case *ast.TwineLit:
		// The collection in one slot and nothing else mentioning it: the
		// other slots are built beside it, and a read there would be a second
		// reference into the state the loop is about to write through.
		for i, el := range seed.Elems {
			if pv, isVar := el.(*ast.Var); isVar && pv.Name == v.name && at < 0 {
				at = i
				continue
			}
			free := map[string]bool{}
			ast.FreeVars(el, map[string]bool{}, free)
			if free[v.name] {
				return -1, false
			}
		}
		if at < 0 || callee.Name != "braid" {
			return -1, false
		}
	default:
		return -1, false
	}
	// The step function may not mention it again.
	free := map[string]bool{}
	ast.FreeVars(app.Args[0], map[string]bool{}, free)
	if free[v.name] {
		return -1, false
	}
	// Nor may the Thread, unless it only reads it before the loop starts.
	free = map[string]bool{}
	ast.FreeVars(app.Args[2], map[string]bool{}, free)
	if free[v.name] && !v.readBeforeTheLoop(app.Args[2]) {
		return -1, false
	}
	if v.g == nil {
		return -1, false
	}
	step := app.Args[0]
	if lam, ok := v.g.stepLambda(step); ok {
		step = lam
	}
	if at < 0 {
		return -1, foldBodyIsSingleThreaded(v.g, v.con, step, v.kind)
	}
	_, slot, ok := v.g.foldOwned(step, app.Args[1])
	return at, ok && slot == at
}

// readBeforeTheLoop reports whether a fold's Thread reads the traced collection
// only in what is worked out before the first step: the bounds of a `span` or
// an `under`, which the loop evaluates once, up front. `span 0 (rows g | sub
// 1)` asks the grid its size and is done with it. Anything else — a stage that
// runs per element, a lambda — would read the collection between writes.
func (v *visitor) readBeforeTheLoop(src ast.Expr) bool {
	app, isApp := src.(*ast.App)
	if !isApp {
		return false
	}
	callee, isVar := app.Fn.(*ast.Var)
	if !isVar || v.g == nil || v.g.defined(callee.Name) {
		return false
	}
	if !(callee.Name == "span" && len(app.Args) == 2) && !(callee.Name == "under" && len(app.Args) == 1) {
		return false
	}
	for _, a := range app.Args {
		lambdas := false
		ast.Inspect(a, func(e ast.Expr) bool {
			if _, isLam := e.(*ast.Lambda); isLam {
				lambdas = true
			}
			return !lambdas
		})
		if lambdas || !v.walk(a, false) {
			return false
		}
	}
	return true
}

// stepLambda reads a fold's step, named or given its leading arguments, as the
// lambda the fused loop will inline — the same reading codegen's lambdaForm
// makes, so the proof is run over the body that is actually emitted. A lifted
// `channel` arrives here as `tiltcol_step c`, its captures passed in front.
func (g *gen) stepLambda(fn ast.Expr) (*ast.Lambda, bool) {
	var lead []ast.Expr
	if app, isApp := fn.(*ast.App); isApp {
		lead, fn = app.Args, app.Fn
	}
	v, isVar := fn.(*ast.Var)
	if !isVar {
		return nil, false
	}
	argc := len(lead) + 2
	if arity, isTop := g.topFns[v.Name]; !isTop || arity != argc || g.memoed[v.Name] {
		return nil, false
	}
	d := g.byName[v.Name]
	if d == nil || len(d.Clauses) != 1 || len(d.Clauses[0].Params) != argc || d.Clauses[0].Guard != nil {
		return nil, false
	}
	for i, p := range d.Clauses[0].Params {
		if !g.irrefutable(p) {
			return nil, false
		}
		if _, isName := p.(*ast.PVar); i < len(lead) && !isName {
			return nil, false
		}
	}
	free := map[string]bool{}
	ast.FreeVars(d.Clauses[0].Body, map[string]bool{}, free)
	if free[v.Name] {
		return nil, false
	}
	return &ast.Lambda{Params: d.Clauses[0].Params[len(lead):], Body: d.Clauses[0].Body, P: d.NamePos}, true
}

// rescuedFold unwraps `rescue d w`, however it is spelled, to the `w` inside —
// but only when the default cannot be affected by writing through.
//
// The default is the whole of the condition, and it is not a tidiness rule.
// `rescue d w` answers the fold's accumulator when the fold ran to the end and
// `d` when it stopped early. Writing through means the accumulator's storage
// has already been changed by the time the fold decides to stop — so a default
// that *is* the traced collection, `gentle step t xs | rescue t`, would answer
// a `t` the language says was never touched and the machine says was. That
// reads as the natural way to write "if this item fails, keep what we had",
// and it is exactly the shape that must be refused.
//
// A default that does not mention the collection is safe: whatever it is, the
// collection is dead the moment it is chosen.
func (v *visitor) rescuedFold(e ast.Expr) (ast.Expr, bool) {
	app, ok := e.(*ast.App)
	if !ok || len(app.Args) != 2 {
		return nil, false
	}
	callee, ok := app.Fn.(*ast.Var)
	if !ok || callee.Name != "rescue" {
		return nil, false
	}
	free := map[string]bool{}
	ast.FreeVars(app.Args[0], map[string]bool{}, free)
	if free[v.name] {
		return nil, false
	}
	return app.Args[1], true
}

// foldBodyIsSingleThreaded runs the same proof over a braid's step function.
//
// The step has to be written out on the spot. A named one is proved the same
// way — the code for that is straightforward — but proving it would not help:
// the update then happens inside the callee, where this function's ownership
// bookkeeping does not reach. Marking a parameter of an ordinary function owned
// is the generalisation that would cover it, and is not built. See TODO.md.
func foldBodyIsSingleThreaded(g *gen, con string, fn ast.Expr, kind ownable) bool {
	lam, ok := fn.(*ast.Lambda)
	if !ok || len(lam.Params) != 2 {
		return false
	}
	acc, ok := lam.Params[0].(*ast.PVar)
	if !ok {
		return false
	}
	bound := map[string]bool{}
	ast.BindPatternVars(lam.Params[1], bound)
	if bound[acc.Name] {
		return false
	}
	inner := &visitor{g: g, con: con, name: acc.Name, kind: kind, fold: true, twineAt: -1}
	if !inner.walk(lam.Body, true) {
		g.whyCopied(inner, "this fold copies `%s` on every step instead of writing through it", acc.Name)
		return false
	}
	g.foldEscapes = g.foldEscapes || inner.gentledEscapes
	return inner.updated
}

// inPlaceUpdate returns the C call for an update that may write through, when
// this argument of a tail call is one.
func (g *gen) inPlaceUpdate(b *body, arg ast.Expr, index int, sc *scope, ti *tailInfo) (string, bool) {
	if g.opts.DisableInPlace || ti == nil || index >= len(ti.owned) || !ti.owned[index] {
		return "", false
	}
	// A helper that consumes the collection and hands it back is as good as an
	// update here: it is given the loop's own reference and its result goes
	// straight into the slot that reference came from.
	if out, ok := g.movedCall(b, arg, sc); ok {
		return out, true
	}
	app, ok := arg.(*ast.App)
	if !ok {
		return "", false
	}
	callee, ok := app.Fn.(*ast.Var)
	if !ok {
		return "", false
	}
	site, isUpdate := updateVerbs[callee.Name]
	if !isUpdate || len(app.Args) != site.verb.arity {
		return "", false
	}
	if _, shadowed := sc.lookup(callee.Name); shadowed {
		return "", false
	}
	if _, isTop := g.topFns[callee.Name]; isTop {
		return "", false
	}
	if out, ok := g.updateInline(b, app, callee.Name, true, sc); ok {
		return out, true
	}
	args := g.args(b, app.Args, sc)
	return site.verb.owned + "(" + strings.Join(args, ", ") + ")", true
}

// updateVerbs indexes every updating verb by name, alongside the collection it
// updates and the C function that writes through.
var updateVerbs = func() map[string]updateSite {
	out := map[string]updateSite{}
	for _, o := range ownables {
		for _, u := range o.updates() {
			out[u.verb] = updateSite{kind: o, verb: u}
		}
	}
	return out
}()

// updateSite pairs an updating verb with the collection it updates, since the
// collection decides which argument holds it and the verb decides what to call.
type updateSite struct {
	kind ownable
	verb ownableVerb
}

// ------------------------------------------------- in place inside a fold

// The analysis above recognises a collection threaded through a tail
// recursion. A fold is the same loop written differently:
//
//	ks | braid (w k : put w k 1) (web [])
//
// and it used to path-copy on every step, because the accumulator lived inside
// the runtime's `braid` where no analysis could see it. It does not any more:
// a fused chain ending in `braid` emits the loop itself and inlines the
// lambda, so the accumulator is an ordinary C variable and the same proof
// applies to it — the body may read it, and must otherwise only update it and
// hand the result back.
//
// The dynamic half is unchanged and is what makes it safe: the seed arrives
// shared, since the caller may still hold it, so the first update copies and
// marks the copy owned. What comes out of the loop escapes, so it is disowned.

// foldsIntoMap reports whether a fold's seed is a Web or a Circle, which are
// the accumulators that can be given their final size up front.
func (g *gen) foldsIntoMap(seed ast.Expr) bool {
	t, ok := g.info.Types[seed]
	if !ok {
		return false
	}
	con, isCon := types.Resolve(t).(*types.Con)
	return isCon && (con.Name == types.WebCon || con.Name == types.CircleCon)
}

// foldOwned reports the accumulator of a fold whose updates may write through:
// the name to mark owned, and whether it was found.
//
// The accumulator is usually the collection itself. It may also be a *Twine* of
// state with the collection as one half — `(board, position)` threaded through
// a walk — which is the natural way to carry two things and used to be the
// worst shape in the language, since it lost the analysis entirely and copied
// the whole collection once per element. A Twine the step takes apart on entry
// and rebuilds on exit has exactly one reference to each half, so the half that
// is a collection is as single-threaded as a bare accumulator would be.
func (g *gen) foldOwned(fn ast.Expr, seed ast.Expr) (string, int, bool) {
	if g.opts.DisableInPlace {
		return "", -1, false
	}
	lam, ok := fn.(*ast.Lambda)
	if !ok || len(lam.Params) != 2 {
		return "", -1, false
	}
	t, ok := g.info.Types[seed]
	if !ok {
		return "", -1, false
	}
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return "", -1, false
	}

	// The accumulator itself.
	if kind, isOwnable := ownables[con.Name]; isOwnable {
		acc, isVar := lam.Params[0].(*ast.PVar)
		if !isVar {
			return "", -1, false
		}
		if !foldBodyIsSingleThreaded(g, con.Name, lam, kind) {
			return "", -1, false
		}
		return acc.Name, -1, true
	}

	// One half of a Twine of state.
	if con.Name != types.TwineCon {
		return "", -1, false
	}
	tw, isTwine := lam.Params[0].(*ast.PTwine)
	if !isTwine || len(tw.Elems) != len(con.Args) {
		return "", -1, false
	}
	at, name := -1, ""
	for i, arg := range con.Args {
		c, isCon := types.Resolve(arg).(*types.Con)
		if !isCon {
			continue
		}
		k, isOwnable := ownables[c.Name]
		if !isOwnable {
			continue
		}
		if at >= 0 {
			return "", -1, false // two of them: which is threaded is not clear
		}
		pv, isVar := tw.Elems[i].(*ast.PVar)
		if !isVar {
			return "", -1, false
		}
		if !foldComponentIsSingleThreaded(g, c.Name, k, pv.Name, lam, i) {
			return "", -1, false
		}
		at, name = i, pv.Name
	}
	if at < 0 {
		return "", -1, false
	}
	return name, at, true
}

// foldComponentIsSingleThreaded runs the proof over a step whose accumulator is
// a Twine, tracing the half at index `at`.
//
// The one extra rule is where the update has to be: the step's result must be a
// Twine literal whose slot `at` is the update, and no other slot may mention the
// collection. The slots are evaluated in order, so a later one that read it
// would see a write that has not happened — the same hazard a sibling argument
// of a tail call has.
func foldComponentIsSingleThreaded(g *gen, con string, kind ownable, name string, lam *ast.Lambda, at int) bool {
	bound := map[string]bool{}
	ast.BindPatternVars(lam.Params[1], bound)
	if bound[name] {
		return false
	}
	v := &visitor{g: g, con: con, name: name, kind: kind, fold: true, twineAt: at}
	if !v.walk(lam.Body, true) {
		g.whyCopied(v, "this fold copies `%s` on every step instead of writing through it", name)
		return false
	}
	g.foldEscapes = g.foldEscapes || v.gentledEscapes
	return v.updated
}

// ownedUpdate compiles `put w k v` as a write-through when w is a variable the
// generator is currently holding owned.
//
// The tail-recursion case has its own path, because there the update sits in
// the argument of a jump and has to be recognised there. This one is for the
// update wherever it appears in an expression, which is what a fold's lambda
// body needs.
func (g *gen) ownedUpdate(b *body, e ast.Expr, sc *scope) (string, bool) {
	app, site, ok := g.updatesOwned(e, sc)
	if !ok {
		return "", false
	}
	if out, ok := g.updateInline(b, app, site.verb.verb, true, sc); ok {
		return out, true
	}
	args := g.args(b, app.Args, sc)
	return site.verb.owned + "(" + strings.Join(args, ", ") + ")", true
}

// updatesOwned reports whether e is an update applied to a collection this
// function owns, and which verb writes it through.
func (g *gen) updatesOwned(e ast.Expr, sc *scope) (*ast.App, updateSite, bool) {
	var none updateSite
	if g.opts.DisableInPlace {
		return nil, none, false
	}
	app, isApp := e.(*ast.App)
	if !isApp {
		return nil, none, false
	}
	callee, isVar := app.Fn.(*ast.Var)
	if !isVar {
		return nil, none, false
	}
	site, isUpdate := updateVerbs[callee.Name]
	if !isUpdate || len(app.Args) != site.verb.arity {
		return nil, none, false
	}
	if _, shadowed := sc.lookup(callee.Name); shadowed {
		return nil, none, false
	}
	if _, isTop := g.topFns[callee.Name]; isTop {
		return nil, none, false
	}
	if !g.yieldsOwned(app.Args[site.kind.at(len(app.Args))], sc) {
		return nil, none, false
	}
	return app, site, true
}

// yieldsOwned reports whether this expression hands back a collection nothing
// else can see, so an update applied to it may write through.
//
// Three ways to be owned, and they compose: a variable the generator is holding
// — a fold's accumulator, a consumed parameter, a loop's own parameter across a
// tail call — an update that already writes through, and a call to a function
// the collection was handed over to. That composition is what makes a chain
// cost one copy rather than one per link: `mend 1 2 (one t)` writes through the
// Thread `one` gave back rather than copying it again.
func (g *gen) yieldsOwned(e ast.Expr, sc *scope) bool {
	switch e := e.(type) {
	case *ast.Var:
		cname, bound := sc.lookup(e.Name)
		return bound && g.owned[cname]
	case *ast.App:
		if _, _, ok := g.updatesOwned(e, sc); ok {
			return true
		}
		_, ok := g.movesOwned(e, sc)
		return ok
	}
	return false
}
