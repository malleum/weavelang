package codegen

import (
	"fmt"

	"github.com/malleum/weave/internal/ast"
)

// A function handed to an inlined definition, applied where it is used.
//
// `twist to (twist items (weld [fresh])) acc` inlines the field update, whose
// body applies its `change` parameter to the old field. Bound as a value, the
// partly applied `weld [fresh]` was a closure built for every item thrown and
// called through w_apply: an eighth of 2022 day 11. When the argument is a
// verb short of its last arguments, the body can say the verb instead: every
// `change x` becomes `weld [fresh] x`, a direct call, with `[fresh]` worked
// out once, here, as the closure's slot would have been.
//
// partialVerbArg reports whether an argument is such a partial application,
// and if so hoists its supplied arguments and answers what to put in place of
// the parameter: the verb applied to those, under names no program can write.
func (g *gen) partialVerbArg(b *body, a ast.Expr, sc *scope, fixed map[string]string) (*ast.App, bool) {
	app, isApp := a.(*ast.App)
	if !isApp {
		return nil, false
	}
	v, isVar := app.Fn.(*ast.Var)
	if !isVar {
		return nil, false
	}
	if _, shadowed := sc.lookup(v.Name); shadowed || g.defined(v.Name) {
		return nil, false
	}
	bi, isBuiltin := builtins[v.Name]
	if !isBuiltin || len(app.Args) >= bi.arity {
		return nil, false
	}
	if _, _, lazy := lazyArgs(v.Name, bi.arity); lazy {
		return nil, false
	}
	repl := &ast.App{Fn: &ast.Var{Name: v.Name, P: v.P}, P: app.P}
	for _, arg := range app.Args {
		name := fmt.Sprintf(" s%d", g.fresh())
		fixed[name] = g.hoist(b, g.expr(b, arg, sc))
		ref := &ast.Var{Name: name, P: app.P}
		if t, known := g.info.Types[arg]; known {
			g.info.Types[ref] = t
		}
		repl.Args = append(repl.Args, ref)
	}
	if t, known := g.info.Types[a]; known {
		g.info.Types[repl] = t
	}
	return repl, true
}

// substituteFn puts a partial application in place of every mention of name
// in e, stopping where something binds the name again. An application of the
// name becomes one application of the verb to all of the arguments, so that
// it is a direct call rather than a call of a call; its type is the type the
// original application had.
//
// What does not mention the name is handed back as it is, so that nothing
// keyed on a node of the definition loses track of it. What does, and is
// anything but an application or a lambda, answers nil: the caller then binds
// the closure, as it always did.
func (g *gen) substituteFn(e ast.Expr, name string, repl *ast.App) ast.Expr {
	free := map[string]bool{}
	ast.FreeVars(e, map[string]bool{}, free)
	if !free[name] {
		return e
	}
	sub := func(x ast.Expr) ast.Expr { return g.substituteFn(x, name, repl) }
	switch e := e.(type) {
	case *ast.Var:
		if e.Name == name {
			return repl
		}
		return e
	case *ast.App:
		args := make([]ast.Expr, len(e.Args))
		for i, a := range e.Args {
			if args[i] = sub(a); args[i] == nil {
				return nil
			}
		}
		if v, isVar := e.Fn.(*ast.Var); isVar && v.Name == name {
			out := &ast.App{Fn: repl.Fn, Args: append(append([]ast.Expr{}, repl.Args...), args...), P: e.P, Via: e.Via}
			if t, known := g.info.Types[e]; known {
				g.info.Types[out] = t
			}
			return out
		}
		fn := sub(e.Fn)
		if fn == nil {
			return nil
		}
		out := &ast.App{Fn: fn, Args: args, P: e.P, Via: e.Via}
		if t, known := g.info.Types[e]; known {
			g.info.Types[out] = t
		}
		return out
	case *ast.Lambda:
		bound := map[string]bool{}
		for _, p := range e.Params {
			ast.BindPatternVars(p, bound)
		}
		if bound[name] {
			return e
		}
		body := sub(e.Body)
		if body == nil {
			return nil
		}
		out := &ast.Lambda{Params: e.Params, Body: body, P: e.P}
		if t, known := g.info.Types[e]; known {
			g.info.Types[out] = t
		}
		return out
	}
	// Anything with bindings of its own, or that this does not know how to
	// rebuild, keeps the parameter as a value: the caller falls back to
	// binding the closure, which is always right.
	return nil
}
