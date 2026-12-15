package codegen

import (
	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/token"
)

// `inplace`: a loop that insists on writing its collections in place.
//
// Whether an update writes through or copies is decided by a proof the
// compiler runs (inplace.go), and when the proof fails the program is still
// right, only slower — a copy of the whole board per turn, which on a big
// simulation is the difference between a second and an afternoon. `weave build
// -why` says when that happens, if anyone asks. A definition marked `inplace`
// asks every time: each collection parameter it updates in its own tail call
// must be written through, and one that would be copied is a compile error
// carrying the reason -why would give.
//
// It is a check and nothing more: the code generated for a marked loop is the
// code generated for the same loop unmarked. Builds that turn in-place updates
// off on purpose (-no-in-place, the differential suite's reference) skip it.

// checkInPlace reports, for a definition marked `inplace`, every collection
// parameter it updates that would be copied rather than written through.
// owned says which parameters the loop writes through, consumed which the
// caller hands over outright; isLoop whether the definition is a loop at all.
func (g *gen) checkInPlace(d *ast.Decl, owned, consumed []bool, isLoop bool) {
	if !d.InPlace || g.opts.DisableInPlace {
		return
	}
	if d.Memo {
		g.bag.AddHint(d.NamePos,
			"a remembered definition's calls go through its table, so it never becomes a loop; drop one of the two",
			"`%s` is marked both `inplace` and `remember`", d.Name)
		return
	}
	if !isLoop {
		g.bag.AddHint(d.NamePos,
			"`inplace` is about the collections a loop carries from one turn to the next; a definition becomes a loop by calling itself last",
			"`%s` is marked `inplace` but never calls itself in tail position", d.Name)
		return
	}
	for i, con := range g.ownableParams(d) {
		if con == "" || (i < len(owned) && owned[i]) || (i < len(consumed) && consumed[i]) {
			continue
		}
		name, updated := updatedParam(d, i, con)
		if !updated {
			continue // read, perhaps, but never written: nothing to write in place
		}
		blame, at := g.whyNotInPlace(d, i, con)
		if blame == "" {
			blame = "the update is not handed straight back into its own place in the loop's own call"
			at = d.NamePos
		}
		g.bag.AddHint(at, blame, "`%s` is marked `inplace`, but it copies `%s` on every turn", d.Name, name)
	}
}

// whyNotInPlace runs the in-place proof for one parameter and answers what
// stopped it and where: the explanation `weave build -why` prints.
func (g *gen) whyNotInPlace(d *ast.Decl, i int, con string) (string, token.Pos) {
	kind := ownables[con]
	for _, cl := range d.Clauses {
		if i >= len(cl.Params) {
			return "", d.NamePos
		}
		p, ok := cl.Params[i].(*ast.PVar)
		if !ok {
			continue
		}
		v := &visitor{g: g, con: con, name: p.Name, self: d.Name, index: i, arity: d.Arity(), kind: kind, twineAt: -1}
		if cl.Guard != nil && !v.walk(cl.Guard, false) {
			return v.blame, v.blameP
		}
		if !v.walk(cl.Body, true) {
			return v.blame, v.blameP
		}
	}
	return "", d.NamePos
}

// updatedParam reports whether parameter i is ever the collection an update
// verb is applied to, and its name, so that a parameter which is only read is
// not held to anything.
func updatedParam(d *ast.Decl, i int, con string) (string, bool) {
	kind := ownables[con]
	verbs := map[string]int{}
	for _, u := range kind.updates() {
		verbs[u.verb] = u.arity
	}
	name, found := "", false
	for _, cl := range d.Clauses {
		if i >= len(cl.Params) {
			continue
		}
		p, ok := cl.Params[i].(*ast.PVar)
		if !ok {
			continue
		}
		if name == "" {
			name = p.Name
		}
		ast.Inspect(cl.Body, func(e ast.Expr) bool {
			app, isApp := e.(*ast.App)
			if !isApp {
				return true
			}
			callee, isVar := app.Fn.(*ast.Var)
			if !isVar {
				return true
			}
			arity, isUpdate := verbs[callee.Name]
			if !isUpdate || len(app.Args) != arity {
				return true
			}
			if target, isVar := app.Args[kind.at(arity)].(*ast.Var); isVar && target.Name == p.Name {
				found = true
			}
			return true
		})
	}
	return name, found
}
