package codegen

import (
	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/types"
)

// Releasing the Threads a call leaves behind.
//
// The arena's free lists (weave.c) take back blocks whose death is obvious to
// the runtime: the array a buffer has outgrown, the node an owned insert has
// replaced. What they cannot see is the far larger case — a function that
// builds half a dozen intermediate Threads, uses them, and returns something
// that has nothing to do with any of them. Advent of Code 2024 day 22 does that
// two thousand times over, and it was 694 MB of Thread arrays that nothing ever
// asked for again.
//
// Deciding that is an escape question, and the answer here comes mostly from
// the types. If a function's result cannot *contain* a Thread — `Web Earth
// Earth` cannot, `Thread Air` obviously can, a type variable might — then no
// Thread the function built can be reached through what it returns. Weave has
// no assignment and no mutable globals, so being returned is the only way a
// value outlives the call that made it; the one exception is a `remember`ed
// function, whose table keeps its arguments, and that is checked separately.
//
// What is released, then, is a `weave` binding that
//
//   - is a Thread,
//   - was bound to a verb that allocates a fresh array nobody else can see —
//     never a slicing verb like `drop`, whose result shares its source's
//     storage,
//   - is only ever handed to prelude verbs, which cannot retain it, and
//   - sits in a function whose result type cannot carry a Thread.
//
// The frees go in just before the return, after the result is in hand. `weave
// build -no-release` turns the whole thing off, and the differential tests
// compile every program both ways and require the answers to agree.

// carriesThread reports whether a value of this type could hold a Thread
// anywhere inside it. It answers yes whenever it cannot be sure: an unresolved
// variable could be instantiated with anything, a function could have captured
// anything, and a declared sum type's field types are not recorded here.
func carriesThread(t types.Type) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return true // a type variable, or a function that captured who knows what
	}
	switch con.Name {
	case types.ThreadCon:
		return true
	case types.Earth, types.Water, types.Fire, types.Spirit, types.Air, types.KnotCon:
		return false
	case types.HoldCon, types.WeavingCon, types.TwineCon,
		types.WebCon, types.CircleCon, types.PatternCon, types.TaverenCon:
		for _, a := range con.Args {
			if carriesThread(a) {
				return true
			}
		}
		return false
	}
	return true // a sum type the program declared: assume the worst
}

// freshThread names the verbs whose result is a Thread over an array they have
// just allocated, with no other owner. The slicing verbs — `drop`, `take`,
// `dropwhile`, `takewhile`, `sever`, `strands` — are deliberately absent: their
// result shares the source's storage, so freeing one would free the other. So
// is `mend`, which hands back the Thread it was given when the position is not
// there. And so is `cells`: the Thread it answers with *is* the grid's cell
// array, so handing that back took the grid's storage with it — the next thing
// built landed on top of the grid, and `g through cells through count (eq '#')`
// in the middle of a loop is about as common as a line of Weave gets.
var freshThread = map[string]bool{
	"bend": true, "sift": true, "cull": true, "bond": true, "meld": true,
	"unwind": true, "weld": true, "plait": true,
	"sort": true, "sortby": true, "unravel": true, "uniq": true,
	"lines": true, "words": true, "fires": true, "split": true, "splitOn": true,
	"earths": true, "spans": true, "waters": true, "sparks": true, "digits": true,
	"keys": true, "vals": true, "items": true, "members": true,
	"chunks": true, "windows": true, "perms": true, "pairs": true,
	"clumps": true, "couples": true, "squeeze": true, "mesh": true,
	"carve": true, "clumped": true, "sites": true,
	"under": true, "copies": true,
	"knots": true,
	"nb4":   true, "nb8": true, "around4": true, "around8": true,
	"top": true, "bot": true, "cellwise": true, "mapvals": true,
}

// releasable picks out the bindings of one clause whose Thread storage may be
// handed back before the function returns.
//
// Only the clause body's own chain of `weave` bindings is considered. A binding
// inside a `ward` arm lives in a C block that has already closed by the time
// the return is written, so there would be nothing left to name.
func (g *gen) releasable(cl *ast.Clause) map[*ast.Bind]bool {
	if g.opts.DisableRelease {
		return nil
	}
	// Whatever the function hands back must not be able to carry a Thread.
	t, ok := g.info.Types[cl.Body]
	if !ok || carriesThread(t) {
		return nil
	}

	binds, body := letSpine(cl.Body)
	if len(binds) == 0 {
		return nil
	}

	out := map[*ast.Bind]bool{}
	for i, bind := range binds {
		if len(bind.Params) > 0 || bind.Pat != nil {
			// A local function, or a binding that takes its value apart and so
			// has several names rather than one to trace.
			continue
		}
		bt, known := g.info.Types[bind.Value]
		if !known {
			continue
		}
		if con, isCon := types.Resolve(bt).(*types.Con); !isCon || con.Name != types.ThreadCon {
			continue
		}
		if !g.freshArray(bind.Value) {
			continue
		}
		// Every later mention of the name has to be somewhere that cannot keep
		// it, which is checked over the rest of the body.
		if !g.usesAreSafe(bind.Name, binds[i+1:], body) {
			continue
		}
		out[bind] = true
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// letSpine unrolls the chain of `weave` bindings a clause body opens with,
// returning them in order along with what follows.
func letSpine(e ast.Expr) ([]*ast.Bind, ast.Expr) {
	var binds []*ast.Bind
	for {
		let, ok := e.(*ast.Let)
		if !ok {
			return binds, e
		}
		binds = append(binds, let.Binds...)
		e = let.Body
	}
}

// freshArray reports whether an expression allocates the Thread it returns.
func (g *gen) freshArray(e ast.Expr) bool {
	app, ok := e.(*ast.App)
	if !ok {
		return false
	}
	v, isVar := app.Fn.(*ast.Var)
	if !isVar || g.defined(v.Name) {
		return false
	}
	// `fires "abc"` is static data rather than a call: see constant.go.
	if g.isConstApp(app) {
		return false
	}
	return freshThread[v.Name]
}

// usesAreSafe reports whether every mention of name in what follows is an
// argument to a prelude verb.
//
// A prelude verb cannot outlive the call, so whatever it does with the Thread —
// read it, slice it, put it in a Web — the result is still something this
// function either drops or returns, and the return has already been ruled out
// by its type. A *user* function is refused because it might be `remember`ed,
// and a memo table keeps its arguments for the rest of the program.
func (g *gen) usesAreSafe(name string, rest []*ast.Bind, body ast.Expr) bool {
	safe := true
	var walk func(e ast.Expr, argOfVerb bool)
	walk = func(e ast.Expr, argOfVerb bool) {
		if !safe || e == nil {
			return
		}
		switch e := e.(type) {
		case *ast.Var:
			if e.Name == name && !argOfVerb {
				safe = false
			}
		case *ast.App:
			verb := false
			if v, ok := e.Fn.(*ast.Var); ok {
				_, isBuiltin := builtins[v.Name]
				verb = isBuiltin && !g.defined(v.Name)
			} else {
				walk(e.Fn, false)
			}
			for _, a := range e.Args {
				walk(a, verb)
			}
		case *ast.Lambda:
			// A lambda may be stored in a closure that outlives the call.
			walk(e.Body, false)
		case *ast.Let:
			for _, bind := range e.Binds {
				walk(bind.Value, false)
			}
			walk(e.Body, false)
		case *ast.Ward:
			walk(e.Subject, false)
			for _, arm := range e.Arms {
				if arm.Guard != nil {
					walk(arm.Guard, false)
				}
				walk(arm.Body, false)
			}
		case *ast.ThreadLit:
			for _, el := range e.Elems {
				walk(el, false)
			}
		case *ast.TwineLit:
			for _, el := range e.Elems {
				walk(el, false)
			}
		case *ast.WebLit:
			for _, pair := range e.Pairs {
				walk(pair.Key, false)
				walk(pair.Val, false)
			}
		}
	}
	for _, bind := range rest {
		walk(bind.Value, false)
	}
	walk(body, false)
	return safe
}

// ---------------------------------------------- a buffer with nobody to name it

// The release above frees `weave` bindings, which means it only ever frees a
// Thread somebody gave a name to. The commonest intermediate in a Weave program
// has no name at all: it is the array a chain builds when the verb it feeds is
// not one the loop can fuse into. `hi | meld f lo | unwind` builds a whole
// Thread for `unwind` to read once and copy, and then nothing can reach it ever
// again — and on Advent of Code 2024 day 22 that one line was 60.9 MB, two
// thousand buffers of a buyer's working set apiece.
//
// So the buffer is bound to a temporary, the call is made, and the temporary is
// handed straight back. Right after the call rather than at the return, because
// the point is a loop: a site inside one has to give this turn's buffer back
// before the next turn asks for storage, and a release at the return would free
// the last of them and leak the rest.
//
// What has to be true is that **the call's result cannot reach the argument's
// array**, and there are two ways to know it. Either the result cannot hold a
// Thread at all, which the type says and needs no list; or the verb is one of
// the few below, each of which was read in prelude.c and allocates its result
// outright.
//
// The list is separate from freshThread above, and reaching for that one here
// would compile a use-after-free. It answers "does this verb allocate the array
// it returns", which is a different question: `chunks` and `windows` are both in
// it and both build their *elements* as `w_thread(t->items + i, len)`, windows
// straight into the argument. Freeing what they were given would leave every
// element of the answer pointing into freed storage.

// allocatesFreshResult names the verbs whose Thread result is a freshly
// allocated array with no window on the argument anywhere inside it. Each one
// was read in prelude.c: they all copy element by element, or memcpy, into
// storage of their own.
var allocatesFreshResult = map[string]bool{
	"unwind": true, // reverses into a new array, packed or boxed
	"sort":   true, // memcpy then sort in place, on a copy
	"sortby": true, // builds its answer in a PBuf
	"uniq":   true, // pushes the ones it keeps into a PBuf
}

// throwawayArgs reports which arguments of a builtin call are Threads that were
// allocated for this call and can be handed back the moment it returns.
func (g *gen) throwawayArgs(e *ast.App, callee string, sc *scope) []int {
	if g.opts.DisableRelease || len(e.Args) == 0 {
		return nil
	}
	// A verb that hands back a window on what it was given keeps the argument's
	// array alive inside its own result, whatever the result's type says. Those
	// are named in one place already.
	if sharesStorage[callee] {
		return nil
	}
	// Either the result cannot carry a Thread, or the verb is known to build
	// its own. Anything else may be handing the argument's array straight back.
	if t, ok := g.info.Types[e]; !ok || carriesThread(t) {
		if !allocatesFreshResult[callee] {
			return nil
		}
	}
	var out []int
	for i, a := range e.Args {
		if !g.freshArray(a) {
			continue
		}
		at, known := g.info.Types[a]
		if !known {
			continue
		}
		if con, isCon := types.Resolve(at).(*types.Con); !isCon || con.Name != types.ThreadCon {
			continue
		}
		out = append(out, i)
	}
	return out
}
