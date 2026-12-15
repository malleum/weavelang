package codegen

import (
	"fmt"
	"sort"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// Lifting `channel` functions out to the top level.
//
// A `channel` is a local function, and the way it used to be compiled — a
// closure over whatever it named from the body around it — put it outside every
// analysis that makes a loop fast. The in-place proof, the consumed-parameter
// fixpoint, regions and the tail-group merge all look at top-level definitions
// and nothing else, so the same loop that wrote through its collection at the
// top level copied it on every turn once it was moved inside the definition it
// belonged to: 5 ms became 2.5 s and 3 GB, and `-why` had nothing to say,
// because it was never asked.
//
// So before anything else runs, each `channel` becomes a top-level definition
// of its own, taking what it named from around it as leading parameters, and
// every use of it passes those along. That is lambda lifting, and after it a
// channel is a top-level definition in every way the backend can see.
//
// A channel is left where it is — compiled as the closure it always was — when
// lifting it would change what a name means: a use of it where one of the names
// it captures is bound to something else, or a capture whose type the checker
// did not record. Neither is common, and both are only slower, never wrong.

// liftBinding is what one name means at one point: where it was bound, and how
// many channels being lifted enclosed that binder.
type liftBinding struct {
	pos   token.Pos
	depth int
	unit  *liftUnit // set when the name is a channel that might be lifted
}

// liftEnv is a persistent scope: a reference site keeps the one it saw, and
// every later binding is a new link rather than a change to it.
type liftEnv struct {
	name   string
	b      *liftBinding
	parent *liftEnv
}

func (e *liftEnv) bind(name string, b *liftBinding) *liftEnv {
	return &liftEnv{name: name, b: b, parent: e}
}

func (e *liftEnv) lookup(name string) *liftBinding {
	for ; e != nil; e = e.parent {
		if e.name == name {
			return e.b
		}
	}
	return nil
}

// liftUnit is one channel, or one mutually recursive set of them, which lifts
// or stays as a whole.
type liftUnit struct {
	binds []*ast.Bind
	level int // how many lifted channels enclose it
	// direct is every local name the bodies use that is bound outside them.
	direct map[string]*liftBinding
	// calls is every other unit the bodies use.
	calls []*liftUnit
	fvs   map[string]*liftBinding
	order []string
	fail  bool
	names map[*ast.Bind]string
	// why says what kept it where it is, for `-why`, and where.
	why   string
	whyAt token.Pos
}

func (u *liftUnit) refuse(at token.Pos, format string, args ...any) {
	if !u.fail {
		u.fail, u.why, u.whyAt = true, fmt.Sprintf(format, args...), at
	}
}

type liftRef struct {
	v    *ast.Var
	unit *liftUnit
	env  *liftEnv
	// inside is the units whose bodies hold this use, innermost last.
	inside []*liftUnit
}

type lifter struct {
	g      *gen
	units  []*liftUnit
	byBind map[*ast.Bind]*liftUnit
	refs   []liftRef
	refOf  map[*ast.Var]*liftUnit
	stack  []*liftUnit
}

// liftChannels lifts every channel in f that can be, adding the definitions to
// f.Decls and their types to the checker's record.
func (g *gen) liftChannels(f *ast.File) {
	if g.opts.DisableInPlace {
		// The point of lifting is to bring a channel into the in-place proof;
		// with that off there is nothing to gain, and the switch exists to show
		// what the program does without it.
		return
	}
	l := &lifter{g: g, byBind: map[*ast.Bind]*liftUnit{}, refOf: map[*ast.Var]*liftUnit{}}
	for _, d := range f.Decls {
		for _, c := range d.Clauses {
			var env *liftEnv
			for _, p := range c.Params {
				env = l.bindPattern(env, p)
			}
			if c.Guard != nil {
				l.walk(c.Guard, env)
			}
			l.walk(c.Body, env)
		}
	}
	for _, e := range f.Outputs {
		l.walk(e, nil)
	}
	if len(l.units) == 0 {
		return
	}
	l.settle()
	l.explain()

	lifted := false
	for _, u := range l.units {
		if !u.fail {
			lifted = true
		}
	}
	if !lifted {
		return
	}

	// Names first, so that every use can be rewritten, then the bodies.
	for _, u := range l.units {
		if u.fail {
			continue
		}
		u.names = map[*ast.Bind]string{}
		for _, b := range u.binds {
			// A space is something no source can spell, so the name cannot
			// collide with a definition, and the position keeps two channels
			// called `go` apart.
			u.names[b] = fmt.Sprintf("%s %d:%d", b.Name, b.NamePos.Line, b.NamePos.Col)
		}
	}
	for _, d := range f.Decls {
		for _, c := range d.Clauses {
			if c.Guard != nil {
				c.Guard = l.rewrite(c.Guard)
			}
			c.Body = l.rewrite(c.Body)
		}
	}
	for i, e := range f.Outputs {
		f.Outputs[i] = l.rewrite(e)
	}
	for _, u := range l.units {
		if u.fail {
			continue
		}
		for _, b := range u.binds {
			f.Decls = append(f.Decls, l.declFor(u, b))
		}
	}
}

func (l *lifter) declFor(u *liftUnit, b *ast.Bind) *ast.Decl {
	name := u.names[b]
	params := make([]ast.Pattern, 0, len(u.order)+len(b.Params))
	fvTypes := make([]types.Type, 0, len(u.order))
	for _, n := range u.order {
		params = append(params, &ast.PVar{Name: n, P: u.fvs[n].pos})
		fvTypes = append(fvTypes, l.g.info.Binds[u.fvs[n].pos])
	}
	params = append(params, b.Params...)
	l.g.info.Decls[name] = &types.Scheme{
		Body: types.Func(l.g.info.Binds[b.NamePos], fvTypes...),
	}
	return &ast.Decl{
		Name:    name,
		NamePos: b.NamePos,
		Clauses: []*ast.Clause{{
			Params:  params,
			Body:    l.rewrite(b.Value),
			ClauseP: b.NamePos,
		}},
		Hidden:  true,
		Display: b.Name,
	}
}

// ------------------------------------------------------------------ analysis

func (l *lifter) here(pos token.Pos) *liftBinding {
	return &liftBinding{pos: pos, depth: len(l.stack)}
}

func (l *lifter) bindPattern(env *liftEnv, p ast.Pattern) *liftEnv {
	switch p := p.(type) {
	case *ast.PVar:
		env = env.bind(p.Name, l.here(p.P))
	case *ast.PCtor:
		for _, a := range p.Args {
			env = l.bindPattern(env, a)
		}
	case *ast.PTwine:
		for _, a := range p.Elems {
			env = l.bindPattern(env, a)
		}
	case *ast.PThread:
		for _, a := range p.Elems {
			env = l.bindPattern(env, a)
		}
		if p.Rest != nil {
			env = l.bindPattern(env, p.Rest)
		}
	case *ast.PNamed:
		env = l.bindPattern(env, p.Pat)
	}
	return env
}

// use records a name read at this point.
func (l *lifter) use(v *ast.Var, env *liftEnv) {
	b := env.lookup(v.Name)
	if b == nil {
		return // a top-level name or a verb, the same from anywhere
	}
	if b.unit != nil {
		l.refs = append(l.refs, liftRef{v: v, unit: b.unit, env: env, inside: append([]*liftUnit(nil), l.stack...)})
		l.refOf[v] = b.unit
		for _, u := range l.stack[b.depth:] {
			if u != b.unit {
				u.calls = append(u.calls, b.unit)
			}
		}
		// It is also, should it end up staying where it is, an ordinary
		// local: a closure the bodies around it would have to be handed.
	}
	for _, u := range l.stack[b.depth:] {
		if u.direct[v.Name] == nil {
			u.direct[v.Name] = b
		}
	}
}

func (l *lifter) walk(e ast.Expr, env *liftEnv) {
	switch e := e.(type) {
	case *ast.Var:
		l.use(e, env)
	case *ast.App:
		l.walk(e.Fn, env)
		for _, a := range e.Args {
			l.walk(a, env)
		}
	case *ast.Lambda:
		inner := env
		for _, p := range e.Params {
			inner = l.bindPattern(inner, p)
		}
		l.walk(e.Body, inner)
	case *ast.Let:
		groups := ast.ChannelGroups(e.Binds)
		done := map[*ast.Bind]bool{}
		for _, b := range e.Binds {
			if done[b] {
				continue
			}
			switch {
			case b.Pat != nil:
				l.walk(b.Value, env)
				env = l.bindPattern(env, b.Pat)
			case len(b.Params) == 0:
				// A value cannot see itself: inside it, its name still means
				// whatever it meant outside.
				l.walk(b.Value, env)
				env = env.bind(b.Name, l.here(b.NamePos))
			default:
				members := groups[b]
				if members == nil {
					members = []*ast.Bind{b}
				}
				u := &liftUnit{binds: members, level: len(l.stack), direct: map[string]*liftBinding{}}
				l.units = append(l.units, u)
				for _, m := range members {
					done[m] = true
					l.byBind[m] = u
					bb := l.here(m.NamePos)
					bb.unit = u
					env = env.bind(m.Name, bb)
				}
				l.stack = append(l.stack, u)
				for _, m := range members {
					inner := env
					for _, p := range m.Params {
						inner = l.bindPattern(inner, p)
					}
					l.walk(m.Value, inner)
				}
				l.stack = l.stack[:len(l.stack)-1]
			}
		}
		l.walk(e.Body, env)
	case *ast.Ward:
		l.walk(e.Subject, env)
		for _, arm := range e.Arms {
			inner := l.bindPattern(env, arm.Pat)
			if arm.Guard != nil {
				l.walk(arm.Guard, inner)
			}
			l.walk(arm.Body, inner)
		}
	case *ast.ThreadLit:
		for _, el := range e.Elems {
			l.walk(el, env)
		}
	case *ast.TwineLit:
		for _, el := range e.Elems {
			l.walk(el, env)
		}
	case *ast.WebLit:
		for _, p := range e.Pairs {
			l.walk(p.Key, env)
			l.walk(p.Val, env)
		}
	case *ast.NamedArg:
		l.walk(e.Value, env)
	}
}

// settle decides which units lift and what each one captures. Failing one
// changes what the others capture — a channel that stays is a closure, and a
// body that uses it has to be handed it — so it runs until nothing new fails.
func (l *lifter) settle() {
	fails := func() int {
		n := 0
		for _, u := range l.units {
			if u.fail {
				n++
			}
		}
		return n
	}
	for {
		before := fails()
		for _, u := range l.units {
			u.fvs = map[string]*liftBinding{}
		}
		changed := true
		// The captures of each unit: what its bodies name from outside, less
		// any lifted channel, plus what every lifted channel it calls captures
		// from outside it.
		for changed {
			changed = false
			for _, u := range l.units {
				add := func(name string, b *liftBinding) {
					if b.depth > u.level {
						return // bound inside the unit itself
					}
					if b.unit != nil && !b.unit.fail {
						return // lifted, so a top-level name and nothing to pass
					}
					if old := u.fvs[name]; old == nil {
						u.fvs[name] = b
						changed = true
					} else if old.pos != b.pos {
						// Two bindings under one name: one parameter cannot be
						// both.
						if !u.fail {
							u.refuse(b.pos, "it needs two different `%s`s", name)
							changed = true
						}
					}
				}
				for name, b := range u.direct {
					add(name, b)
				}
				for _, w := range u.calls {
					if w.fail || w == u {
						continue
					}
					for name, b := range w.fvs {
						add(name, b)
					}
				}
			}
		}

		failed := fails() != before
		for _, u := range l.units {
			if u.fail {
				continue
			}
			for name, b := range u.fvs {
				if l.g.info.Binds[b.pos] == nil {
					u.refuse(b.pos, "the type of `%s` is not known here", name)
					failed = true
					break
				}
			}
			for _, b := range u.binds {
				if l.g.info.Binds[b.NamePos] == nil {
					u.refuse(b.NamePos, "its type is not known here")
					failed = true
				}
			}
		}
		for _, r := range l.refs {
			if r.unit.fail {
				continue
			}
			for name, b := range r.unit.fvs {
				if got := r.env.lookup(name); got == nil || got.pos != b.pos {
					r.unit.refuse(r.v.P, "`%s` means something else here, where it is used", name)
					failed = true
					break
				}
			}
			if !r.unit.fail && l.g.info.Types[r.v] == nil {
				r.unit.refuse(r.v.P, "the type of this use is not known")
				failed = true
			}
		}
		if !failed {
			break
		}
	}
	for _, u := range l.units {
		if u.fail {
			continue
		}
		u.order = make([]string, 0, len(u.fvs))
		for name := range u.fvs {
			u.order = append(u.order, name)
		}
		// Binding order, so the parameters read as the body around it does.
		sort.Slice(u.order, func(i, j int) bool {
			a, b := u.fvs[u.order[i]].pos, u.fvs[u.order[j]].pos
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			if a.Col != b.Col {
				return a.Col < b.Col
			}
			return u.order[i] < u.order[j]
		})
	}
}

// ----------------------------------------------------------------- rewriting

// ref is a use of a lifted channel, as the call that hands it its captures.
func (l *lifter) ref(v *ast.Var) (fn ast.Expr, captures []ast.Expr) {
	u := l.refOf[v]
	var b *ast.Bind
	for _, m := range u.binds {
		if m.Name == v.Name {
			b = m
		}
	}
	info := l.g.info
	use := info.Types[v]
	fvTypes := make([]types.Type, len(u.order))
	captures = make([]ast.Expr, len(u.order))
	for i, n := range u.order {
		fvTypes[i] = info.Binds[u.fvs[n].pos]
		cv := &ast.Var{Name: n, P: v.P}
		info.Types[cv] = fvTypes[i]
		captures[i] = cv
	}
	nv := &ast.Var{Name: u.names[b], P: v.P}
	info.Types[nv] = types.Func(use, fvTypes...)
	return nv, captures
}

func (l *lifter) lifts(v *ast.Var) bool {
	u := l.refOf[v]
	return u != nil && !u.fail
}

func (l *lifter) rewrite(e ast.Expr) ast.Expr {
	switch e := e.(type) {
	case *ast.Var:
		if !l.lifts(e) {
			return e
		}
		fn, captures := l.ref(e)
		if len(captures) == 0 {
			return fn
		}
		app := &ast.App{Fn: fn, Args: captures, P: e.P}
		l.g.info.Types[app] = l.g.info.Types[e]
		return app
	case *ast.App:
		if v, isVar := e.Fn.(*ast.Var); isVar && l.lifts(v) {
			fn, captures := l.ref(v)
			args := make([]ast.Expr, 0, len(captures)+len(e.Args))
			args = append(args, captures...)
			for _, a := range e.Args {
				args = append(args, l.rewrite(a))
			}
			e.Fn, e.Args = fn, args
			return e
		}
		e.Fn = l.rewrite(e.Fn)
		for i, a := range e.Args {
			e.Args[i] = l.rewrite(a)
		}
		return e
	case *ast.Lambda:
		e.Body = l.rewrite(e.Body)
		return e
	case *ast.Let:
		kept := e.Binds[:0:0]
		for _, b := range e.Binds {
			if u := l.byBind[b]; u != nil && !u.fail {
				continue // its body moves with it
			}
			b.Value = l.rewrite(b.Value)
			kept = append(kept, b)
		}
		e.Binds = kept
		e.Body = l.rewrite(e.Body)
		if len(kept) == 0 {
			if ty, ok := l.g.info.Types[e]; ok {
				if _, has := l.g.info.Types[e.Body]; !has {
					l.g.info.Types[e.Body] = ty
				}
			}
			return e.Body
		}
		return e
	case *ast.Ward:
		e.Subject = l.rewrite(e.Subject)
		for _, arm := range e.Arms {
			if arm.Guard != nil {
				arm.Guard = l.rewrite(arm.Guard)
			}
			arm.Body = l.rewrite(arm.Body)
		}
		return e
	case *ast.ThreadLit:
		for i, el := range e.Elems {
			e.Elems[i] = l.rewrite(el)
		}
		return e
	case *ast.TwineLit:
		for i, el := range e.Elems {
			e.Elems[i] = l.rewrite(el)
		}
		return e
	case *ast.WebLit:
		for i := range e.Pairs {
			e.Pairs[i].Key = l.rewrite(e.Pairs[i].Key)
			e.Pairs[i].Val = l.rewrite(e.Pairs[i].Val)
		}
		return e
	case *ast.NamedArg:
		e.Value = l.rewrite(e.Value)
		return e
	}
	return e
}

// shown is what to call a definition in a message: the name it was written
// under, which for a lifted channel is not the name it is compiled under.
func shown(d *ast.Decl) string {
	if d.Display != "" {
		return d.Display
	}
	return d.Name
}

// explain tells `-why` about a channel that had to stay a closure while taking
// a collection, since every analysis that would have written it in place is
// one that only sees the top level.
func (l *lifter) explain() {
	why := l.g.opts.Why
	if why == nil {
		return
	}
	for _, u := range l.units {
		if !u.fail || u.why == "" {
			continue
		}
		for _, b := range u.binds {
			t := types.Resolve(l.g.info.Binds[b.NamePos])
			takes := false
			for i := 0; i < len(b.Params); i++ {
				fn, ok := t.(*types.Fn)
				if !ok {
					break
				}
				if holdsOwnable(fn.From) {
					takes = true
				}
				t = types.Resolve(fn.To)
			}
			if !takes {
				continue
			}
			why.AddHint(u.whyAt, "rename the local, or pass the value to the channel as a parameter of its own",
				"`%s` stays a local closure, so the collections it is handed are copied on every turn instead of written through: %s",
				b.Name, u.why)
		}
	}
}
