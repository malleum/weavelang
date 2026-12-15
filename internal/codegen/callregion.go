package codegen

import (
	"github.com/malleum/weave/internal/ast"
)

// A recursive call that answers a number hands back everything it built.
//
// A backtracking search tries an option by calling itself, and the option's
// board, its copied rows, its Twines of state are all garbage the moment the
// call returns — but a recursion that is not a fused fold had no region to put
// them in, so it kept every branch it ever tried. N-queens on twelve written as
// two functions that call each other held 107 MB at exit, a copy of the board
// for every node of the search.
//
// The condition that makes it sound is the one every region rests on: nothing
// the call allocates may be reachable after it. When the call answers a Power
// carried in the Value itself — a count, a cost, whether a solution exists —
// the answer points at nothing, so the only ways out are the globals, which is
// what seesThrough rules out: no `remember` table the call can reach, no
// function handed in that might reach one. Top-level values it reaches are
// built first, outside, as a loop builds them. The arguments are worked out
// before the mark, so they are older than it and the release leaves them be.
//
// What a call can change in place that is older than the mark is nothing: a
// callee writes through only what it was handed outright (consume.go), and a
// definition that takes its argument that way answers that argument, never a
// Power; anything merely lent is copied before it is written (w_lend).
//
// It is only done for a call back into the caller's own recursion, and never
// in tail position. A call to a function that cannot come back is a call
// whose cost is what it always was, and a mark and a release on every call to
// a small predicate would be all cost; a tail call stays a tail call.

// callRegion reports whether a direct call should run in a region of its own,
// building first whatever top-level values it reaches.
func (g *gen) callRegion(b *body, e *ast.App, callee string, sc *scope) bool {
	if g.opts.DisableRegions || g.opts.Trace || g.opts.Watch != "" || g.emitting == "" {
		return false
	}
	if d := g.byName[callee]; d == nil || d.Memo {
		return false
	}
	// A call that builds nothing has nothing to give back.
	if g.allocFree(callee) {
		return false
	}
	t, known := g.info.Types[e]
	if !known || !immediateType(t) {
		return false
	}
	if !g.calls(callee, g.emitting) {
		return false
	}
	g.regionForce = nil
	if !g.seesThrough(e, sc) {
		return false
	}
	// Built already, nearly always — a top-level value is built once — so the
	// flag is tested where the call is rather than the accessor called: this
	// runs on every call of a hot recursion, and the call was most of what
	// the region cost.
	seen := map[string]bool{}
	for _, n := range append(g.topValuesReached(e, sc), g.regionForce...) {
		if !seen[n] {
			seen[n] = true
			b.line("if (!%s_ready) (void)%s();", g.cnames[n], g.cnames[n])
		}
	}
	return true
}

// calls reports whether definition from can call definition to, directly or
// through others.
func (g *gen) calls(from, to string) bool {
	if g.reaches == nil {
		g.reaches = map[string]map[string]bool{}
	}
	got, done := g.reaches[from]
	if !done {
		got = map[string]bool{}
		var walk func(name string)
		walk = func(name string) {
			d := g.byName[name]
			if d == nil {
				return
			}
			free := map[string]bool{}
			for _, cl := range d.Clauses {
				bound := map[string]bool{}
				for _, p := range cl.Params {
					ast.BindPatternVars(p, bound)
				}
				if cl.Guard != nil {
					ast.FreeVars(cl.Guard, bound, free)
				}
				ast.FreeVars(cl.Body, bound, free)
			}
			for n := range free {
				if g.byName[n] != nil && !got[n] {
					got[n] = true
					walk(n)
				}
			}
		}
		walk(from)
		g.reaches[from] = got
	}
	return got[to]
}
