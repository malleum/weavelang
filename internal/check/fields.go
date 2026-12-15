package check

import (
	"fmt"
	"sort"

	"github.com/malleum/weave/internal/ast"
)

// Named fields.
//
// A type with one constructor may name its fields — `State is State (me Earth)
// (mana Earth) (shield Earth)` — and a name then does three things, all of them
// ordinary definitions written here before anything is checked, so that no
// phase after this one knows fields exist:
//
//   - `shield s` reads the field;
//   - `mend shield 6 s` is s with the field replaced, which is what `mend`
//     already means for a position in a Thread;
//   - `twist shield (add 1) s` is s with the field put through a function,
//     which is what `twist` already means.
//
// A state of six numbers used to be taken apart and put back whole to change
// one of them: Advent of Code 2015 day 22 wrote `Fight me mana boss _ p r` on
// the left and all six again on the right, in twelve clauses.
//
// Only a type with one constructor may name its fields, so that every one of
// these is total: there is no other constructor for `shield` to be missing
// from. The generated names are written with a space, `mend shield`, which no
// program can write, so they cannot collide with anything.

// fieldVerbs are the two verbs that take a field name where they would take a
// position.
var fieldVerbs = []string{"mend", "twist"}

type fieldInfo struct {
	ctor  *ast.CtorDecl
	index int
}

// expandFields writes the definitions a program's named fields stand for, and
// rewrites every `mend field` and `twist field` to call them.
func (c *checker) expandFields(f *ast.File) {
	fields := map[string]fieldInfo{}
	own := map[string]bool{}
	for _, d := range f.Decls {
		own[d.Name] = true
	}
	for _, td := range f.Types {
		for _, ct := range td.Ctors {
			for i, name := range ct.FieldNames {
				if name == "" {
					continue
				}
				at := ct.FieldPos[i]
				if len(td.Ctors) != 1 {
					c.bag.AddHint(at,
						"give the fields names in a type of their own, and carry that in one of these constructors",
						"a named field needs a type with one constructor, and `%s` has %d", td.Name, len(td.Ctors))
					continue
				}
				if _, twice := fields[name]; twice {
					c.bag.Add(at, "there is already a field called `%s`", name)
					continue
				}
				if own[name] {
					c.bag.Add(at, "`%s` is both a field and a definition", name)
					continue
				}
				fields[name] = fieldInfo{ctor: ct, index: i}
			}
		}
	}
	if len(fields) == 0 {
		return
	}

	// In the order the fields were declared, not the map's: a map's order
	// changes from run to run, and with it the generated program.
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := fields[names[i]], fields[names[j]]
		pa, pb := a.ctor.FieldPos[a.index], b.ctor.FieldPos[b.index]
		if pa.Line != pb.Line {
			return pa.Line < pb.Line
		}
		return pa.Col < pb.Col
	})
	for _, name := range names {
		f.Decls = append(f.Decls, fieldDecls(name, fields[name])...)
	}
	for _, d := range f.Decls {
		for _, cl := range d.Clauses {
			bound := map[string]bool{}
			for _, p := range cl.Params {
				ast.BindPatternVars(p, bound)
			}
			if cl.Guard != nil {
				cl.Guard = c.rewriteFieldVerbs(cl.Guard, fields, own, bound)
			}
			cl.Body = c.rewriteFieldVerbs(cl.Body, fields, own, bound)
		}
	}
	for i, out := range f.Outputs {
		f.Outputs[i] = c.rewriteFieldVerbs(out, fields, own, map[string]bool{})
	}
}

// fieldDecls writes the three definitions one field stands for.
func fieldDecls(name string, fi fieldInfo) []*ast.Decl {
	ct, at := fi.ctor, fi.ctor.FieldPos[fi.index]
	n := len(ct.Fields)
	// The constructor taken apart into v0 … vn, and put back together with
	// field i replaced by whatever `with` is.
	whole := func() *ast.PCtor {
		p := &ast.PCtor{Name: ct.Name, P: at}
		for j := 0; j < n; j++ {
			p.Args = append(p.Args, &ast.PVar{Name: fieldVar(j), P: at})
		}
		return p
	}
	rebuilt := func(with ast.Expr) ast.Expr {
		app := &ast.App{Fn: &ast.Ctor{Name: ct.Name, P: at}, P: at}
		for j := 0; j < n; j++ {
			if j == fi.index {
				app.Args = append(app.Args, with)
				continue
			}
			app.Args = append(app.Args, &ast.Var{Name: fieldVar(j), P: at})
		}
		return app
	}
	one := func(declName string, params []ast.Pattern, body ast.Expr) *ast.Decl {
		return &ast.Decl{
			Name:    declName,
			NamePos: at,
			Clauses: []*ast.Clause{{Params: params, Body: body, ClauseP: at}},
		}
	}
	get := one(name, []ast.Pattern{whole()}, &ast.Var{Name: fieldVar(fi.index), P: at})
	mend := one("mend "+name,
		[]ast.Pattern{&ast.PVar{Name: "new", P: at}, whole()},
		rebuilt(&ast.Var{Name: "new", P: at}))
	twist := one("twist "+name,
		[]ast.Pattern{&ast.PVar{Name: "change", P: at}, whole()},
		rebuilt(&ast.App{
			Fn:   &ast.Var{Name: "change", P: at},
			Args: []ast.Expr{&ast.Var{Name: fieldVar(fi.index), P: at}},
			P:    at,
		}))
	return []*ast.Decl{get, mend, twist}
}

// fieldVar names the variable field j is bound to in a generated definition.
// The leading space keeps it out of anything a program could write.
func fieldVar(j int) string { return " f" + string(rune('0'+j%10)) + string(rune('a'+j/10)) }

// rewriteFieldVerbs turns `mend shield …` and `twist shield …` into calls of
// the definitions a field stands for, wherever `shield` means the field — not
// a local of the same name — and the verb means the verb.
//
// Where it is a local of the same name, the program means the local, and that
// is the one place a field name changes meaning without a type error to say
// so: `mend pc 3 regs` with a local `pc` is the Thread `mend`, writing
// position pc. So that case is warned about, as a definition that hides a
// verb is.
func (c *checker) rewriteFieldVerbs(e ast.Expr, fields map[string]fieldInfo, own, bound map[string]bool) ast.Expr {
	with := func(names map[string]bool) map[string]bool {
		next := make(map[string]bool, len(bound)+len(names))
		for n := range bound {
			next[n] = true
		}
		for n := range names {
			next[n] = true
		}
		return next
	}
	rw := func(x ast.Expr, b map[string]bool) ast.Expr { return c.rewriteFieldVerbs(x, fields, own, b) }

	switch e := e.(type) {
	case *ast.App:
		if fn, ok := e.Fn.(*ast.Var); ok && isFieldVerb(fn.Name) && !own[fn.Name] && !bound[fn.Name] && len(e.Args) > 0 {
			if field, ok := e.Args[0].(*ast.Var); ok && bound[field.Name] {
				if _, isField := fields[field.Name]; isField {
					c.bag.AddWarning(field.P,
						fmt.Sprintf("rename the local to reach the field: `%s %s` here is %s with `%s` as a position, not the field",
							fn.Name, field.Name, "`"+fn.Name+"`", field.Name),
						"the local `%s` hides the field of the same name", field.Name)
				}
			}
			if field, ok := e.Args[0].(*ast.Var); ok && !bound[field.Name] {
				if _, isField := fields[field.Name]; isField {
					named := &ast.Var{Name: fn.Name + " " + field.Name, P: fn.P}
					if len(e.Args) == 1 {
						return named
					}
					rest := make([]ast.Expr, len(e.Args)-1)
					for i, a := range e.Args[1:] {
						rest[i] = rw(a, bound)
					}
					return &ast.App{Fn: named, Args: rest, P: e.P, Via: e.Via}
				}
			}
		}
		e.Fn = rw(e.Fn, bound)
		for i, a := range e.Args {
			e.Args[i] = rw(a, bound)
		}
		return e

	case *ast.Lambda:
		names := map[string]bool{}
		for _, p := range e.Params {
			ast.BindPatternVars(p, names)
		}
		e.Body = rw(e.Body, with(names))
		return e

	case *ast.Let:
		names := map[string]bool{}
		for _, b := range e.Binds {
			if b.Pat != nil {
				ast.BindPatternVars(b.Pat, names)
			} else {
				names[b.Name] = true
			}
		}
		inner := with(names)
		for _, b := range e.Binds {
			params := map[string]bool{}
			for _, p := range b.Params {
				ast.BindPatternVars(p, params)
			}
			for n := range inner {
				params[n] = true
			}
			b.Value = c.rewriteFieldVerbs(b.Value, fields, own, params)
		}
		e.Body = rw(e.Body, inner)
		return e

	case *ast.Ward:
		e.Subject = rw(e.Subject, bound)
		for _, arm := range e.Arms {
			names := map[string]bool{}
			ast.BindPatternVars(arm.Pat, names)
			inner := with(names)
			if arm.Guard != nil {
				arm.Guard = rw(arm.Guard, inner)
			}
			arm.Body = rw(arm.Body, inner)
		}
		return e

	case *ast.ThreadLit:
		for i, el := range e.Elems {
			e.Elems[i] = rw(el, bound)
		}
		return e

	case *ast.TwineLit:
		for i, el := range e.Elems {
			e.Elems[i] = rw(el, bound)
		}
		return e

	case *ast.WebLit:
		for i := range e.Pairs {
			e.Pairs[i].Key = rw(e.Pairs[i].Key, bound)
			e.Pairs[i].Val = rw(e.Pairs[i].Val, bound)
		}
		return e
	}
	return e
}

func isFieldVerb(name string) bool {
	for _, v := range fieldVerbs {
		if v == name {
			return true
		}
	}
	return false
}
