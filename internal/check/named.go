package check

import (
	"fmt"
	"sort"
	"strings"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/token"
)

// Fields given by name.
//
// A record of five fields built positionally — `Cpu (web []) 0 [] [] 0` — is a
// record nobody can change safely: add a field, swap two of the same type, and
// every construction still type-checks while meaning something else. So a
// constructor whose fields have names may be given them by name:
//
//	Cpu (pc is 0) (regs is web []) (queue is []) (sent is 0) (waiting is Shadow)
//
// in any order, every field once. In a pattern, `Cpu (pc is p) (regs is r)`
// takes apart only the fields it names and matches the others whatever they
// are, so a pattern stays right when a field is added.
//
// Both are turned into the positional forms here, before anything else looks,
// so no phase after this one knows they exist. The formatter reads the parse
// tree and prints what was written.

// resolveNamed rewrites every named argument and named pattern in the file.
func resolveNamed(f *ast.File, bag *diag.Bag) {
	ctors := map[string]*ast.CtorDecl{}
	for _, td := range f.Types {
		for _, ct := range td.Ctors {
			ctors[ct.Name] = ct
		}
	}
	r := &namer{ctors: ctors, bag: bag}
	for _, d := range f.Decls {
		if d.Pat != nil {
			d.Pat = r.pattern(d.Pat)
		}
		for _, cl := range d.Clauses {
			for i, p := range cl.Params {
				cl.Params[i] = r.pattern(p)
			}
			if cl.Guard != nil {
				cl.Guard = r.expr(cl.Guard)
			}
			cl.Body = r.expr(cl.Body)
		}
	}
	for i, out := range f.Outputs {
		f.Outputs[i] = r.expr(out)
	}
}

type namer struct {
	ctors map[string]*ast.CtorDecl
	bag   *diag.Bag
}

func (r *namer) expr(e ast.Expr) ast.Expr {
	switch e := e.(type) {
	case *ast.NamedArg:
		r.bag.AddHint(e.P,
			"write it as an argument of the constructor: `Cpu (pc is 0) (regs is …)`",
			"`(%s is …)` gives a field by name, so it belongs inside a constructor whose fields have names", e.Name)
		return r.expr(e.Value)
	case *ast.App:
		if c, isCtor := e.Fn.(*ast.Ctor); isCtor && r.anyNamed(e.Args) {
			e.Args = r.byName(c.Name, c.P, e.Args)
		}
		e.Fn = r.expr(e.Fn)
		for i, a := range e.Args {
			e.Args[i] = r.expr(a)
		}
	case *ast.Lambda:
		for i, p := range e.Params {
			e.Params[i] = r.pattern(p)
		}
		e.Body = r.expr(e.Body)
	case *ast.Let:
		for _, b := range e.Binds {
			if b.Pat != nil {
				b.Pat = r.pattern(b.Pat)
			}
			for i, p := range b.Params {
				b.Params[i] = r.pattern(p)
			}
			b.Value = r.expr(b.Value)
		}
		e.Body = r.expr(e.Body)
	case *ast.Ward:
		e.Subject = r.expr(e.Subject)
		for _, arm := range e.Arms {
			arm.Pat = r.pattern(arm.Pat)
			if arm.Guard != nil {
				arm.Guard = r.expr(arm.Guard)
			}
			arm.Body = r.expr(arm.Body)
		}
	case *ast.ThreadLit:
		for i, el := range e.Elems {
			e.Elems[i] = r.expr(el)
		}
	case *ast.TwineLit:
		for i, el := range e.Elems {
			e.Elems[i] = r.expr(el)
		}
	case *ast.WebLit:
		for i := range e.Pairs {
			e.Pairs[i].Key = r.expr(e.Pairs[i].Key)
			e.Pairs[i].Val = r.expr(e.Pairs[i].Val)
		}
	}
	return e
}

func (r *namer) anyNamed(args []ast.Expr) bool {
	for _, a := range args {
		if _, ok := a.(*ast.NamedArg); ok {
			return true
		}
	}
	return false
}

// byName puts named arguments in the constructor's order. Every field must be
// given, once: a constructor given some fields by name is not a function of
// the rest, because which ones are missing is not something its type says.
func (r *namer) byName(ctor string, at token.Pos, args []ast.Expr) []ast.Expr {
	for _, a := range args {
		if _, ok := a.(*ast.NamedArg); !ok {
			r.bag.AddHint(a.Pos(),
				"give every field by name, or every field in order",
				"`%s` is given some fields by name and some by position", ctor)
			return unnamed(args)
		}
	}
	names, ok := r.fieldsOf(ctor, at)
	if !ok {
		return unnamed(args)
	}
	slot := map[string]int{}
	for i, n := range names {
		slot[n] = i
	}
	out := make([]ast.Expr, len(names))
	before := r.bag.Len()
	for _, a := range args {
		na := a.(*ast.NamedArg)
		i, known := slot[na.Name]
		switch {
		case !known:
			r.bag.AddHint(na.NameP, "its fields are "+fieldList(names),
				"`%s` has no field `%s`", ctor, na.Name)
		case out[i] != nil:
			r.bag.Add(na.NameP, "`%s` is given the field `%s` twice", ctor, na.Name)
		default:
			out[i] = na.Value
		}
	}
	var missing []string
	for i, n := range names {
		if out[i] == nil {
			missing = append(missing, n)
		}
	}
	// A misspelt field is reported once, as the field it is not, rather than
	// again as the field it was meant to be.
	if len(missing) > 0 && r.bag.Len() == before {
		word := "field"
		if len(missing) > 1 {
			word = "fields"
		}
		r.bag.AddHint(at,
			"a constructor given its fields by name is given all of them; to change some fields of a record that exists, use `twist`",
			"`%s` is missing the %s %s", ctor, word, fieldList(missing))
	}
	for i := range out {
		if out[i] == nil {
			out[i] = &ast.Bad{P: at}
		}
	}
	return out
}

// unnamed strips the names from arguments that could not be put in order, so
// that what is wrong is reported once and the values are still checked.
func unnamed(args []ast.Expr) []ast.Expr {
	for i, a := range args {
		if na, ok := a.(*ast.NamedArg); ok {
			args[i] = na.Value
		}
	}
	return args
}

// patternByName puts named patterns in the constructor's order, and matches
// every field not named whatever it holds.
func (r *namer) patternByName(p *ast.PCtor) []ast.Pattern {
	for _, a := range p.Args {
		if _, ok := a.(*ast.PNamed); !ok {
			r.bag.AddHint(a.Pos(),
				"name every field the pattern takes apart, or take them all in order",
				"the pattern for `%s` names some fields and takes others by position", p.Name)
			return unnamedPats(p.Args)
		}
	}
	names, ok := r.fieldsOf(p.Name, p.P)
	if !ok {
		return unnamedPats(p.Args)
	}
	slot := map[string]int{}
	for i, n := range names {
		slot[n] = i
	}
	out := make([]ast.Pattern, len(names))
	for _, a := range p.Args {
		pn := a.(*ast.PNamed)
		i, known := slot[pn.Name]
		switch {
		case !known:
			r.bag.AddHint(pn.NameP, "its fields are "+fieldList(names),
				"`%s` has no field `%s`", p.Name, pn.Name)
		case out[i] != nil:
			r.bag.Add(pn.NameP, "the pattern for `%s` names the field `%s` twice", p.Name, pn.Name)
		default:
			out[i] = pn.Pat
		}
	}
	for i := range out {
		if out[i] == nil {
			out[i] = &ast.PWild{P: p.P}
		}
	}
	return out
}

func (r *namer) pattern(p ast.Pattern) ast.Pattern {
	switch p := p.(type) {
	case *ast.PNamed:
		r.bag.AddHint(p.P,
			"write it inside the constructor's pattern: `Cpu (pc is p)`",
			"`(%s is …)` names a field, so it belongs inside a constructor pattern whose fields have names", p.Name)
		return r.pattern(p.Pat)
	case *ast.PCtor:
		named := false
		for _, a := range p.Args {
			if _, ok := a.(*ast.PNamed); ok {
				named = true
			}
		}
		if named {
			p.Args = r.patternByName(p)
		}
		for i, a := range p.Args {
			p.Args[i] = r.pattern(a)
		}
	case *ast.PTwine:
		for i, a := range p.Elems {
			p.Elems[i] = r.pattern(a)
		}
	case *ast.PThread:
		for i, a := range p.Elems {
			p.Elems[i] = r.pattern(a)
		}
		if p.Rest != nil {
			p.Rest = r.pattern(p.Rest)
		}
	}
	return p
}

// fieldsOf answers a constructor's field names, or reports why it has none.
func (r *namer) fieldsOf(ctor string, at token.Pos) ([]string, bool) {
	ct, ok := r.ctors[ctor]
	if !ok {
		r.bag.Add(at, "`%s` has no named fields to give by name: it is not declared in this file", ctor)
		return nil, false
	}
	names := make([]string, len(ct.Fields))
	anyName := false
	for i := range ct.Fields {
		if i < len(ct.FieldNames) && ct.FieldNames[i] != "" {
			names[i] = ct.FieldNames[i]
			anyName = true
		}
	}
	if !anyName || len(ct.FieldNames) < len(ct.Fields) {
		r.bag.AddHint(at,
			fmt.Sprintf("name them where `%s` is declared — `%s (name Type)` — or give its fields in order", ctor, ctor),
			"`%s`'s fields have no names, so they cannot be given by name", ctor)
		return nil, false
	}
	for _, n := range names {
		if n == "" {
			r.bag.Add(at, "`%s` names some of its fields and not others, so they cannot be given by name", ctor)
			return nil, false
		}
	}
	return names, true
}

func fieldList(names []string) string {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	return "`" + strings.Join(sorted, "`, `") + "`"
}

func unnamedPats(args []ast.Pattern) []ast.Pattern {
	for i, a := range args {
		if pn, ok := a.(*ast.PNamed); ok {
			args[i] = pn.Pat
		}
	}
	return args
}
