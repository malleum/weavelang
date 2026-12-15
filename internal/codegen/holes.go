package codegen

import "github.com/malleum/weave/internal/ast"

// A pipeline stage with a `_` in it is a binding: `g | place _ k v` reads as
// `weave _ is g into place _ k v`, so that the piped value is evaluated once
// however many holes there are. That is the right meaning and the wrong shape
// for everything that decides whether a collection can be written in place. A
// binding is a second name, and a parameter handed to one is a parameter named
// twice — so `f (g | place _ k v)` copied the grid on every call where `f
// (place g k v)` wrote through it, and a 2023 day 14 tilt took 97 s instead of
// 0.2 s for the choice of spelling.
//
// When the hole is used once, as a direct argument of the stage's call, the
// binding is only a way of writing the argument down, and it is put back where
// it was written before any analysis runs. The language is pure, so evaluating
// the piped value at the argument rather than ahead of the call changes nothing
// a program can see. A stage that uses its hole twice, or inside something,
// keeps its binding: there the value really is shared.
func (g *gen) inlineHoles(f *ast.File) {
	for _, d := range f.Decls {
		for _, c := range d.Clauses {
			if c.Guard != nil {
				c.Guard = g.inlineHolesIn(c.Guard)
			}
			c.Body = g.inlineHolesIn(c.Body)
		}
	}
	for i, e := range f.Outputs {
		f.Outputs[i] = g.inlineHolesIn(e)
	}
}

func (g *gen) inlineHolesIn(e ast.Expr) ast.Expr {
	e = mapChildren(e, g.inlineHolesIn)
	let, isLet := e.(*ast.Let)
	if !isLet || let.Via == "" || len(let.Binds) != 1 {
		return e
	}
	b := let.Binds[0]
	if b.Name != ast.HoleName || b.Pat != nil || len(b.Params) > 0 {
		return e
	}
	app, isApp := let.Body.(*ast.App)
	if !isApp || countHole(let.Body) != 1 {
		return e
	}
	for i, a := range app.Args {
		if v, isVar := a.(*ast.Var); isVar && v.Name == ast.HoleName {
			app.Args[i] = b.Value
			return app
		}
	}
	return e
}

// countHole counts the uses of the hole's binding in e.
func countHole(e ast.Expr) int {
	n := 0
	var walk func(ast.Expr)
	walk = func(e ast.Expr) {
		switch e := e.(type) {
		case *ast.Var:
			if e.Name == ast.HoleName {
				n++
			}
			return
		case *ast.Let:
			for _, b := range e.Binds {
				walk(b.Value)
				if b.Name == ast.HoleName {
					return // rebound: what follows is another stage's
				}
			}
			walk(e.Body)
			return
		case *ast.Lambda:
			bound := map[string]bool{}
			for _, p := range e.Params {
				ast.BindPatternVars(p, bound)
			}
			if bound[ast.HoleName] {
				return
			}
		}
		mapChildren(e, func(c ast.Expr) ast.Expr { walk(c); return c })
	}
	walk(e)
	return n
}

// mapChildren replaces each expression directly inside e with what f answers
// for it, and answers e.
func mapChildren(e ast.Expr, f func(ast.Expr) ast.Expr) ast.Expr {
	switch e := e.(type) {
	case *ast.App:
		e.Fn = f(e.Fn)
		for i, a := range e.Args {
			e.Args[i] = f(a)
		}
	case *ast.Lambda:
		e.Body = f(e.Body)
	case *ast.Let:
		for _, b := range e.Binds {
			b.Value = f(b.Value)
		}
		e.Body = f(e.Body)
	case *ast.Ward:
		e.Subject = f(e.Subject)
		for _, arm := range e.Arms {
			if arm.Guard != nil {
				arm.Guard = f(arm.Guard)
			}
			arm.Body = f(arm.Body)
		}
	case *ast.ThreadLit:
		for i, el := range e.Elems {
			e.Elems[i] = f(el)
		}
	case *ast.TwineLit:
		for i, el := range e.Elems {
			e.Elems[i] = f(el)
		}
	case *ast.WebLit:
		for i := range e.Pairs {
			e.Pairs[i].Key = f(e.Pairs[i].Key)
			e.Pairs[i].Val = f(e.Pairs[i].Val)
		}
	case *ast.NamedArg:
		e.Value = f(e.Value)
	}
	return e
}
