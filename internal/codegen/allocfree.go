package codegen

import (
	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/types"
)

// Definitions that allocate nothing.
//
// A region is a mark and a release, cheap but not free, and on a recursion
// that builds nothing at all — a search over bitmasks, a walk over numbers — it
// is all cost: Advent of Code 2025 day 12 ran 30% slower with a region round
// each recursive call, because there was never anything to give back. This
// answers whether a definition can allocate, so that the places that would wrap
// it in a region can leave it alone.
//
// It only has to be right in one direction. Saying a definition allocates when
// it does not costs a mark and a release; saying it does not when it does
// would cost only memory, since skipping a region never frees anything — but
// the answer is meant to be "nothing" only when it plainly is nothing: numbers,
// comparisons, reads out of collections that build no Hold, and calls to other
// definitions that are the same.

// allocFreeVerbs are the verbs that answer without allocating, given that what
// they are handed was already built: arithmetic and comparison on Powers, Knot
// arithmetic, and reads that answer an element, a count or a flag. A Held of
// anything but a Hold is built in the Value itself, so `nth … else 0` is free.
var allocFreeVerbs = map[string]bool{
	"add": true, "sub": true, "mul": true, "div": true, "mod": true, "neg": true,
	"abs": true, "min": true, "max": true, "even": true, "odd": true, "divby": true,
	"eq": true, "neq": true, "lt": true, "lte": true, "gt": true, "gte": true,
	"inc": true, "dec": true, "band": true, "bor": true, "bxor": true, "bnot": true,
	"shl": true, "shr": true, "popcount": true, "sign": true, "pow": true,
	"gcd": true, "lcm": true, "modpow": true, "mulmod": true, "clamp": true,
	"sqrt": true, "floor": true, "ceil": true, "round": true,
	"spark": true, "ord": true, "digit": true, "isdigit": true, "isalpha": true,
	"knot": true, "row": true, "col": true, "shift": true, "mdist": true, "hexdist": true,
	"and": true, "or": true, "not": true, "pick": true, "otherwise": true, "holds": true,
	"nth": true, "first": true, "last": true, "len": true, "empty": true,
	"cell": true, "inb": true, "rows": true, "cols": true,
	"get": true, "known": true, "member": true, "has": true,
}

// fusedTests are the verbs that take a test and keep only a flag, a count or
// one element, and that a chain compiles to a loop with the test inlined.
var fusedTests = map[string]bool{"any": true, "all": true, "none": true, "count": true, "seek": true}

// allocFree reports whether the top-level definition name allocates nothing.
// Recursion makes it a fixpoint, and the optimistic one, as computeConsumed
// is: every candidate starts as free and is struck out when its body is not.
func (g *gen) allocFree(name string) bool {
	if g.freeOfAlloc == nil {
		g.computeAllocFree()
	}
	return g.freeOfAlloc[name]
}

func (g *gen) computeAllocFree() {
	g.freeOfAlloc = map[string]bool{}
	for name, d := range g.byName {
		if d.Arity() > 0 && !d.Memo {
			g.freeOfAlloc[name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for name := range g.freeOfAlloc {
			if !g.freeOfAlloc[name] {
				continue
			}
			if !g.declAllocFree(g.byName[name]) {
				g.freeOfAlloc[name] = false
				changed = true
			}
		}
	}
}

func (g *gen) declAllocFree(d *ast.Decl) bool {
	for _, cl := range d.Clauses {
		bound := map[string]bool{}
		for _, p := range cl.Params {
			if !patternAllocFree(p) {
				return false
			}
			ast.BindPatternVars(p, bound)
		}
		if cl.Guard != nil && !g.exprAllocFree(cl.Guard, bound) {
			return false
		}
		if !g.exprAllocFree(cl.Body, bound) {
			return false
		}
	}
	return true
}

// patternAllocFree: taking a Thread apart with a rest pattern makes a window,
// which is a header; everything else a pattern does is reading.
func patternAllocFree(p ast.Pattern) bool {
	switch p := p.(type) {
	case *ast.PThread:
		if p.Rest != nil {
			return false
		}
		for _, el := range p.Elems {
			if !patternAllocFree(el) {
				return false
			}
		}
	case *ast.PTwine:
		for _, el := range p.Elems {
			if !patternAllocFree(el) {
				return false
			}
		}
	case *ast.PCtor:
		for _, a := range p.Args {
			if !patternAllocFree(a) {
				return false
			}
		}
	}
	return true
}

// exprAllocFree: local names are the program's own, so a call through one is
// a call to something unknown, and allocates as far as this can tell.
func (g *gen) exprAllocFree(e ast.Expr, local map[string]bool) bool {
	switch e := e.(type) {
	case *ast.IntLit, *ast.FloatLit, *ast.CharLit:
		return true
	case *ast.Var:
		return true
	case *ast.Ctor:
		return true // a nullary constructor is one object for the whole program
	case *ast.App:
		// A test handed straight to one of these is inlined into the fused
		// loop they compile to, so it is never a closure; the loop keeps a
		// count or a flag. What the test does is what the call does.
		if fn, isVar := e.Fn.(*ast.Var); isVar && !local[fn.Name] && g.byName[fn.Name] == nil &&
			fusedTests[fn.Name] && len(e.Args) == 2 {
			if lam, isLam := e.Args[0].(*ast.Lambda); isLam {
				inner := map[string]bool{}
				for n := range local {
					inner[n] = true
				}
				for _, p := range lam.Params {
					if !patternAllocFree(p) {
						return false
					}
					ast.BindPatternVars(p, inner)
				}
				return g.exprAllocFree(lam.Body, inner) && g.exprAllocFree(e.Args[1], local)
			}
		}
		for _, a := range e.Args {
			if !g.exprAllocFree(a, local) {
				return false
			}
		}
		switch fn := e.Fn.(type) {
		case *ast.Ctor:
			// A Held of anything but a Hold lives in the Value.
			if fn.Name != "Held" || len(e.Args) != 1 {
				return false
			}
			t, known := g.info.Types[e.Args[0]]
			if !known {
				return false
			}
			con, isCon := types.Resolve(t).(*types.Con)
			return isCon && con.Name != types.HoldCon
		case *ast.Var:
			if local[fn.Name] {
				return false
			}
			if d := g.byName[fn.Name]; d != nil {
				return len(e.Args) == d.Arity() && g.freeOfAlloc[fn.Name]
			}
			return allocFreeVerbs[fn.Name]
		}
		return false
	case *ast.Let:
		inner := map[string]bool{}
		for n := range local {
			inner[n] = true
		}
		for _, b := range e.Binds {
			if len(b.Params) > 0 {
				return false // a local function is a closure
			}
			if b.Pat != nil {
				if !patternAllocFree(b.Pat) {
					return false
				}
				ast.BindPatternVars(b.Pat, inner)
			} else {
				inner[b.Name] = true
			}
			if !g.exprAllocFree(b.Value, inner) {
				return false
			}
		}
		return g.exprAllocFree(e.Body, inner)
	case *ast.Ward:
		if !g.exprAllocFree(e.Subject, local) {
			return false
		}
		for _, arm := range e.Arms {
			if !patternAllocFree(arm.Pat) {
				return false
			}
			inner := map[string]bool{}
			for n := range local {
				inner[n] = true
			}
			ast.BindPatternVars(arm.Pat, inner)
			if arm.Guard != nil && !g.exprAllocFree(arm.Guard, inner) {
				return false
			}
			if !g.exprAllocFree(arm.Body, inner) {
				return false
			}
		}
		return true
	}
	return false
}
