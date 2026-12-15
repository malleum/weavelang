// Package check performs name resolution, type inference and exhaustiveness
// checking over a parsed Weave file.
//
// Inference is Hindley–Milner with level-based generalisation. Top-level
// definitions are grouped into strongly connected components and inferred
// dependency-first, so that a definition is generalised before its users are
// checked — that is what lets `bend` be used at two different element types in
// one program while still catching real mistakes.
package check

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/regex"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// Info is what checking produces for later phases.
type Info struct {
	// Types records the inferred type of every expression, for the backend.
	Types map[ast.Expr]types.Type
	// Decls holds the generalised type of each top-level definition.
	Decls map[string]*types.Scheme
	// Binds records the type given to a name where it is bound, keyed by the
	// position of the name itself.
	//
	// Types covers uses, which is what the backend needs, and a name that is
	// bound is not a use of itself — so an editor asked what a parameter is
	// has nothing to answer with until the parameter is used somewhere, which
	// is exactly backwards from when the question gets asked. This is every
	// binder: parameters, `weave` names, and the names a pattern takes apart.
	Binds map[token.Pos]types.Type
	// Uses maps where a name is used to where the program bound it, for every
	// name the program itself binds: definitions, constructors, parameters,
	// `weave` names, pattern variables. A prelude verb has no binder in the
	// file and no entry. This is what an editor's "go to definition" and
	// "find references" read; the backend has no use for it.
	Uses map[token.Pos]token.Pos
	// Output is the type of the program's result expression, if it has one.
	Output types.Type
	// Partial names the lambdas whose Thread patterns cannot cover everything
	// they might be handed, and which therefore answer `Hold b` rather than `b`:
	// `Held` when the pattern matched, `Stilled` when it did not.
	//
	// A `ward` and a set of clauses are refused when they miss a case, because
	// the compiler can name what they missed. A Thread pattern misses an
	// infinite family — `[]`, `[_ _ _]`, `[_ _ _ _]` and on — so there is
	// nothing useful to name, and the honest reading of `([a b] gives …)` is a
	// filter rather than a mistake. Answering with a Hold is what makes that
	// safe: the caller cannot ignore the case that did not match, because the
	// type will not let them.
	Partial map[*ast.Lambda]bool
	// Pats records what each `[…]` pattern was taking apart, so the backend
	// can tell `[a b]` over a Thread from `[a b]` over some text. The type is
	// stored while checking and read after it: a variable resolves in place, so
	// what is undecided here has been settled by the time codegen asks.
	Pats map[*ast.PThread]types.Type
	// Regex records the pattern each regex call was written with, so the
	// backend can put the compiled program in its place rather than the text.
	// A pattern is parsed once, here, where a mistake in it can be pointed at.
	Regex map[*ast.App]string
}

// ctorInfo is a data constructor's arity and type.
type ctorInfo struct {
	prelude.Ctor
	Scheme *types.Scheme
}

// checker carries the state of one compilation.
type checker struct {
	// preludeOf is the scheme each prelude verb was loaded with, so that a
	// lookup can be asked whether it found *the built-in* or something the
	// program bound over it. Prelude names and top-level definitions share one
	// scope, so the name alone does not say.
	preludeOf map[string]*types.Scheme
	// binderOf is where each scheme the program bound was bound, so a lookup
	// can say which binder it found; see Info.Uses.
	binderOf map[*types.Scheme]token.Pos

	bag   *diag.Bag
	alloc *types.Alloc
	level int

	global *scope
	ctors  map[string]*ctorInfo
	info   *Info

	// typeArity is builtinTypeArity extended with the file's own sum types,
	// and typeCtors is prelude.TypeCtors likewise, so exhaustiveness sees
	// declared types on the same footing as Hold and Weaving.
	typeArity map[string]int
	typeCtors map[string][]string
	// derived holds each declared type's inherited Talents, so that every Con
	// built for it — in a signature as much as in a constructor — agrees.
	derived map[string]types.TalentSet
	// numbers are the variables standing in for number literals that have not
	// been decided yet. See settleNumbers.
	numbers []*types.Var
	// strands are the container/element pairs of `nth`, `first` and `last`
	// that are not decided yet. See settleStrands.
	strands []strand
	// Strand pairs are settled when a definition, a local binding or an output
	// is finished, not after each call. Settling at the call read the
	// container as a Thread before anything else could say otherwise: in
	// `lines text as (l : nth 3 l)` the lambda is inferred before the Thread
	// of lines it is mapped over, and in a definition whose clauses read a
	// parameter with `take` in one and `nth` in another, the `nth` clause
	// settled on its own before the clauses were unified. Each pair keeps the
	// position of the call that made it, so an error still lands there.
	// below is the names bound further down each body being inferred, so that
	// a forward reference is reported as one. See pushBelow.
	below []map[string]token.Pos
}

// strand is one undecided container/element pair, and where it was asked for
// so that a mismatch can be reported at the call rather than at the definition.
type strand struct {
	held, elem *types.Var
	pos        token.Pos
	verb       string
}

// File type-checks f, reporting problems into bag.
func File(f *ast.File, bag *diag.Bag) *Info {
	// `Cpu (pc is 0) …` and `Cpu (pc is p)` become the positional forms before
	// anything else reads the file. See named.go.
	resolveNamed(f, bag)
	// A definition that takes its value apart binds several names from one
	// expression, and every phase from here on is built around a definition
	// being one name. See ast/expand.go. The formatter reads the parse tree and
	// so still sees what was written.
	ast.ExpandPatterns(f)
	// `glimpse` is `ward` that answers a Hold, and it becomes one here so that
	// nothing below this line knows the word exists. See ast/glimpse.go.
	ast.ExpandGlimpses(f)

	c := &checker{
		bag:       bag,
		alloc:     &types.Alloc{},
		ctors:     map[string]*ctorInfo{},
		preludeOf: map[string]*types.Scheme{},
		binderOf:  map[*types.Scheme]token.Pos{},
		info: &Info{
			Types:   map[ast.Expr]types.Type{},
			Decls:   map[string]*types.Scheme{},
			Binds:   map[token.Pos]types.Type{},
			Uses:    map[token.Pos]token.Pos{},
			Partial: map[*ast.Lambda]bool{},
			Regex:   map[*ast.App]string{},
			Pats:    map[*ast.PThread]types.Type{},
		},
	}
	c.typeArity = make(map[string]int, len(builtinTypeArity))
	for n, a := range builtinTypeArity {
		c.typeArity[n] = a
	}
	c.typeCtors = make(map[string][]string, len(prelude.TypeCtors))
	for n, cs := range prelude.TypeCtors {
		c.typeCtors[n] = cs
	}
	c.global = newScope(nil)
	c.loadPrelude()
	c.loadModules(f.Uses)
	c.loadTypes(f.Types)
	c.expandFields(f)
	c.inferTopLevel(f)
	return c.info
}

// ------------------------------------------------------------------- scopes

type scope struct {
	parent *scope
	names  map[string]*types.Scheme
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, names: map[string]*types.Scheme{}}
}

func (s *scope) child() *scope { return newScope(s) }

func (s *scope) bind(name string, sch *types.Scheme) { s.names[name] = sch }

// bindAt binds name in sc and remembers that it was bound at pos.
func (c *checker) bindAt(sc *scope, name string, sch *types.Scheme, pos token.Pos) {
	sc.bind(name, sch)
	c.binderOf[sch] = pos
}

// used records that the name at pos found sch, if the program bound sch.
func (c *checker) used(pos token.Pos, sch *types.Scheme) {
	if at, ok := c.binderOf[sch]; ok && at != pos {
		c.info.Uses[pos] = at
	}
}

func (s *scope) lookup(name string) (*types.Scheme, bool) {
	for e := s; e != nil; e = e.parent {
		if sch, ok := e.names[name]; ok {
			return sch, true
		}
	}
	return nil, false
}

// visible collects every name in scope, for "did you mean" suggestions,
// **innermost scope first**.
//
// The order is the whole of it. A misspelt name is far more likely to be one of
// the two the reader has in front of them than one of 264 built-ins, and
// `suggest` keeps the first candidate at the best distance — so `double n is
// mul m 2` used to be answered with "did you mean `e`?", the base of natural
// logarithms, while `n` sat one line away at the same distance. Names within
// one scope are sorted so that the answer does not depend on map order.
func (s *scope) visible() []string {
	seen := map[string]bool{}
	var out []string
	for e := s; e != nil; e = e.parent {
		var level []string
		for n := range e.names {
			if !seen[n] {
				seen[n] = true
				level = append(level, n)
			}
		}
		sort.Strings(level)
		out = append(out, level...)
	}
	return out
}

// ------------------------------------------------------------------ prelude

func (c *checker) loadPrelude() {
	for _, e := range prelude.Values {
		sch, err := c.schemeFromSig(e.Sig, e.Where)
		if err != nil {
			panic(fmt.Sprintf("prelude entry %q: %v", e.Name, err))
		}
		c.global.bind(e.Name, sch)
		c.preludeOf[e.Name] = sch
	}
	for _, ct := range prelude.Ctors {
		sch, err := c.schemeFromSig(ct.Sig, "")
		if err != nil {
			panic(fmt.Sprintf("prelude constructor %q: %v", ct.Name, err))
		}
		c.ctors[ct.Name] = &ctorInfo{Ctor: ct, Scheme: sch}
		// Constructors are also ordinary values: `Held` on its own is a
		// function, and `bend Held xs` must work.
		c.global.bind(ct.Name, sch)
	}
}

// loadModules brings in the vocabularies the file asked for with `daes`.
//
// A module's names go into the same one scope as everything else — Weave has a
// flat vocabulary and this does not change that. What the word buys is that the
// verbs are not there at all until a file says it wants them, which for a set
// that takes the terminal apart is the difference between a program that has
// consented and one that has made a typo.
func (c *checker) loadModules(uses []*ast.Use) {
	seen := map[string]token.Pos{}
	for _, u := range uses {
		m, known := prelude.Modules[u.Name]
		if !known {
			c.bag.AddHint(u.NamePos, suggest(u.Name, prelude.ModuleNames),
				"there is no built-in module called `%s`", u.Name)
			continue
		}
		if at, twice := seen[u.Name]; twice {
			c.bag.AddHint(u.NamePos,
				fmt.Sprintf("it is already asked for on line %d", at.Line),
				"`%s` is asked for twice", u.Name)
			continue
		}
		seen[u.Name] = u.NamePos

		if c.derived == nil {
			c.derived = map[string]types.TalentSet{}
		}
		for n, arity := range m.Types {
			c.typeArity[n] = arity
			// A module's types are finite data over Powers and each other, so
			// they derive what a declared type of the same shape would: they
			// can be compared, ordered, shown and used as a key. A `Key` that
			// could not be compared to `Up` would be useless.
			c.derived[n] = derivable
		}
		for n, cs := range m.TypeCtors {
			c.typeCtors[n] = cs
		}
		for _, ct := range m.Ctors {
			sch, err := c.schemeFromSig(ct.Sig, "")
			if err != nil {
				panic(fmt.Sprintf("module %q constructor %q: %v", m.Name, ct.Name, err))
			}
			c.ctors[ct.Name] = &ctorInfo{Ctor: ct, Scheme: sch}
			c.global.bind(ct.Name, sch)
		}
		for _, e := range m.Values {
			sch, err := c.schemeFromSig(e.Sig, e.Where)
			if err != nil {
				panic(fmt.Sprintf("module %q entry %q: %v", m.Name, e.Name, err))
			}
			c.global.bind(e.Name, sch)
			c.preludeOf[e.Name] = sch
		}
	}
}

// schemeFromSig parses a prelude signature and generalises it.
func (c *checker) schemeFromSig(sig, where string) (*types.Scheme, error) {
	te, err := parser.ParseTypeString(sig)
	if err != nil {
		return nil, err
	}
	vars := map[string]*types.Var{}
	body := c.typeFromAST(te, vars, 1, nil)
	strands, err := applyConstraints(where, vars)
	if err != nil {
		return nil, err
	}
	sch := types.Generalize(0, body)
	sch.Strands = strands
	return sch, nil
}

// applyConstraints attaches Talent constraints such as "Ord a" to the named
// type variables of a signature.
func applyConstraints(where string, vars map[string]*types.Var) ([][2]*types.Var, error) {
	var strands [][2]*types.Var
	for _, clause := range strings.Split(where, ",") {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		fields := strings.Fields(clause)
		// `Strand c e` relates two types rather than describing one, so it is
		// not a Talent and is kept beside them. See settleStrands.
		if len(fields) == 3 && fields[0] == "Strand" {
			held, ok := vars[fields[1]]
			if !ok {
				return nil, fmt.Errorf("Strand names unknown type variable %q", fields[1])
			}
			elem, ok := vars[fields[2]]
			if !ok {
				return nil, fmt.Errorf("Strand names unknown type variable %q", fields[2])
			}
			strands = append(strands, [2]*types.Var{held, elem})
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("malformed constraint %q", clause)
		}
		set, ok := talentByName(fields[0])
		if !ok {
			return nil, fmt.Errorf("unknown Talent %q", fields[0])
		}
		v, ok := vars[fields[1]]
		if !ok {
			return nil, fmt.Errorf("constraint names unknown type variable %q", fields[1])
		}
		v.Talents |= set
	}
	return strands, nil
}

func talentByName(name string) (types.TalentSet, bool) {
	switch name {
	case "Eq":
		return types.Eq, true
	case "Ord":
		// Ordering implies equality.
		return types.Ord | types.Eq, true
	case "Show":
		return types.Show, true
	case "Reckon":
		return types.Reckon, true
	case "Bulk":
		return types.Bulk, true
	case "Ply":
		return types.Ply, true
	case "Whole":
		// Whole arithmetic is arithmetic.
		return types.Whole | types.Reckon, true
	}
	return 0, false
}

// ------------------------------------------------------------- type syntax

// builtinTypeArity records how many arguments each built-in type constructor
// takes. A file's own sum types are added to the checker's copy.
var builtinTypeArity = map[string]int{
	types.Earth: 0, types.Water: 0, types.Fire: 0, types.Air: 0,
	types.Spirit: 0, types.KnotCon: 0, types.Heartstone: 0,
	types.ThreadCon: 1, types.PatternCon: 1, types.CircleCon: 1,
	types.TaverenCon: 1, types.HoldCon: 1, types.LinkCon: 1,
	types.WebCon: 2, types.WeavingCon: 2,
}

// typeFromAST converts written type syntax into a type. Lower-case names
// become type variables, shared through vars. When bag is non-nil, unknown
// constructors and arity mistakes are reported.
func (c *checker) typeFromAST(te *ast.TypeExpr, vars map[string]*types.Var, level int, bag *diag.Bag) types.Type {
	if te == nil {
		return c.alloc.Fresh(level)
	}
	var head types.Type

	switch {
	case te.Name == ast.FuncTypeName:
		if len(te.Args) != 2 {
			return c.alloc.Fresh(level)
		}
		return &types.Fn{
			From: c.typeFromAST(te.Args[0], vars, level, bag),
			To:   c.typeFromAST(te.Args[1], vars, level, bag),
		}

	case te.Name == ast.TwineTypeName:
		args := make([]types.Type, len(te.Args))
		for i, a := range te.Args {
			args[i] = c.typeFromAST(a, vars, level, bag)
		}
		head = &types.Con{Name: types.TwineCon, Args: args}

	case isTypeVarName(te.Name):
		v, ok := vars[te.Name]
		if !ok {
			v = c.alloc.Fresh(level)
			vars[te.Name] = v
		}
		if len(te.Args) > 0 && bag != nil {
			bag.Add(te.P, "type variable `%s` cannot take arguments", te.Name)
		}
		head = v

	default:
		args := make([]types.Type, len(te.Args))
		for i, a := range te.Args {
			args[i] = c.typeFromAST(a, vars, level, bag)
		}
		if want, known := c.typeArity[te.Name]; !known {
			if bag != nil {
				bag.AddHint(te.P, suggest(te.Name, c.knownTypeNames()),
					"unknown type `%s`", te.Name)
			}
			head = c.alloc.Fresh(level)
		} else if len(args) != want {
			if bag != nil {
				bag.Add(te.P, "`%s` takes %d type argument(s), but was given %d",
					te.Name, want, len(args))
			}
			head = c.alloc.Fresh(level)
		} else {
			head = &types.Con{Name: te.Name, Args: args, Derived: c.derived[te.Name]}
		}
	}

	return head
}

func isTypeVarName(name string) bool {
	return name != "" && name[0] >= 'a' && name[0] <= 'z'
}

func (c *checker) knownTypeNames() []string {
	out := make([]string, 0, len(c.typeArity))
	for n := range c.typeArity {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------- top level

func (c *checker) inferTopLevel(f *ast.File) {
	byName := map[string]*ast.Decl{}
	for _, d := range f.Decls {
		if prev, dup := byName[d.Name]; dup && prev != d {
			c.bag.Add(d.NamePos, "`%s` is defined twice", d.Name)
			continue
		}
		byName[d.Name] = d
		c.warnIfHidesAVerb(d)
	}

	for _, group := range sccGroups(f.Decls, byName) {
		c.inferGroup(group, byName)
	}

	// Every bare expression is checked and has to be showable, since `weave
	// trace` renders each of them. Only the last is the program's output.
	for _, out := range f.Outputs {
		mark, strandMark := len(c.numbers), len(c.strands)
		t := c.infer(out, c.global)
		c.settleNumbers(mark)
		c.settleStrands(strandMark)
		c.require(out.Pos(), t, types.Show, "a program's output")
		c.info.Output = t
	}
}

// warnIfHidesAVerb says so when a definition takes a verb's name.
//
// It is allowed, and the program means the definition everywhere in the file.
// But there are hundreds of verbs and most of them are ordinary words, so it is
// far more often an accident than a choice: `round` for a round of a hash and
// `first` for the first house that qualifies were both taken without the author
// noticing, and every other use of the word in the file quietly changed
// meaning with them.
func (c *checker) warnIfHidesAVerb(d *ast.Decl) {
	if _, isVerb := c.preludeOf[d.Name]; !isVerb {
		return
	}
	c.bag.AddWarning(d.NamePos,
		fmt.Sprintf("every `%s` in this file now means this definition; another name keeps the verb", d.Name),
		"`%s` hides the verb of the same name", d.Name)
}

// settleNumbers commits the number literals recorded since mark.
//
// `1` starts life as a variable so that it can be a Water where the rest of
// the definition is Water — `fact n is mul n (fact (sub n 1))` over Waters
// used to fail at the `1`, two lines from anything the reader wrote wrong.
// Anything unification did not decide is an Earth, which is both what a reader
// expects and what the language did before literals moved at all.
//
// It runs per definition rather than at the end so that nothing is generalised
// while still undecided: a value of type `a where Reckon a` has no
// representation to compile.
func (c *checker) settleNumbers(mark int) {
	for _, v := range c.numbers[mark:] {
		if _, stillOpen := types.Resolve(v).(*types.Var); stillOpen {
			_ = types.Unify(v, types.TEarth)
		}
	}
	c.numbers = c.numbers[:mark]
}

// settleStrands commits the container/element pairs recorded since mark.
//
// `nth`, `first` and `last` answer with an *element*, and what an element is
// depends on what it was taken out of: a Thread of `a` holds an `a`, and some
// text holds a Fire. That is a relation between two types rather than a
// property of one, so no Talent can say it — which is why `Ply` carries `take`,
// `drop`, `sever` and `unwind`, whose result is the same shape as their argument,
// and stops short of these three.
//
// So the pair is carried instead, and settled once unification has had its say.
// Text is the special case and everything else reads as a Thread, which is what
// the language did before and what a reader expects: the answer to `first xs`
// where nothing says what `xs` is should be the answer it has always been.
//
// It runs where settleNumbers runs, and for the same reason: nothing may be
// generalised while still undecided.
func (c *checker) settleStrands(mark int) {
	for _, st := range c.strands[mark:] {
		if con, known := types.Resolve(st.held).(*types.Con); known && con.Name == types.Air {
			_ = types.Unify(st.elem, types.TFire)
			continue
		}
		thread := &types.Con{Name: types.ThreadCon, Args: []types.Type{st.elem}}
		if err := types.Unify(st.held, thread); err != nil {
			what, why := st.verb, fmt.Sprintf("`%s`: %s", st.verb, err)
			// What it was handed is known, and is neither: say so plainly
			// rather than as two shapes that did not line up.
			if got, known := types.Resolve(st.held).(*types.Con); known && st.verb != "" {
				why = fmt.Sprintf("`%s` takes a Thread or some text, and this is %s", st.verb, types.String(got))
			}
			if st.verb == "" {
				what, why = "a `[…]` pattern", err.Error()
			} else {
				what = "`" + what + "`"
			}
			c.bag.AddHint(st.pos,
				fmt.Sprintf("%s reads an element out of a Thread or out of some text", what),
				"%s", why)
		}
	}
	c.strands = c.strands[:mark]
}

// strandPattern ties a `[…]` pattern's subject to its element type the same way
// `nth`, `first` and `last` are tied, and for the same reason: what an element
// is depends on what it came out of. `[a b]` over a Thread of Earths binds two
// Earths; over some text it binds two Fires; and `[c ..rest]` over text leaves
// `rest` as text rather than as a Thread of Fires, because the pattern binds
// the subject's own type.
//
// A pattern that already knows its subject decides on the spot. One that does
// not — a lambda parameter nothing has pinned down yet — is recorded and
// settled where the verbs are, so `xs : ward xs [a b] gives …` still reads as a
// Thread when nothing else says otherwise.
func (c *checker) strandPattern(pos token.Pos, want types.Type, elem *types.Var) {
	switch t := types.Resolve(want).(type) {
	case *types.Con:
		if t.Name == types.Air {
			_ = types.Unify(elem, types.TFire)
			return
		}
	case *types.Var:
		c.strands = append(c.strands, strand{held: t, elem: elem, pos: pos})
		return
	}
	c.unify(pos, want, types.Thread(elem), "this Thread pattern")
}

// inferGroup infers one mutually recursive set of definitions together, then
// generalises them as a unit.
func (c *checker) inferGroup(group []*ast.Decl, byName map[string]*ast.Decl) {
	c.level++
	mark, strandMark := len(c.numbers), len(c.strands)

	// Assume a monomorphic type for each member while inferring the group.
	assumed := map[string]types.Type{}
	for _, d := range group {
		var t types.Type
		if d.Sig != nil {
			vars := map[string]*types.Var{}
			t = c.typeFromAST(d.Sig, vars, c.level, c.bag)
		} else {
			t = c.alloc.Fresh(c.level)
		}
		assumed[d.Name] = t
		c.bindAt(c.global, d.Name, types.Mono(t), d.NamePos)
	}

	for _, d := range group {
		c.inferDecl(d, assumed[d.Name])
	}

	// Before generalising: a literal that nothing pinned down is an Earth.
	c.settleNumbers(mark)
	c.settleStrands(strandMark)

	c.level--

	for _, d := range group {
		sch := types.Generalize(c.level, assumed[d.Name])
		c.bindAt(c.global, d.Name, sch, d.NamePos)
		c.info.Decls[d.Name] = sch
		c.checkMemo(d, assumed[d.Name])
	}
}

// checkMemo validates a `remember` marker. A memo table is a Web keyed on the
// arguments, so every argument must have Eq; and a definition without
// arguments is computed once already, which makes the marker a mistake worth
// pointing at rather than ignoring.
func (c *checker) checkMemo(d *ast.Decl, t types.Type) {
	if !d.Memo {
		return
	}
	if d.Arity() == 0 {
		c.bag.AddHint(d.NamePos,
			"a definition with no arguments is already computed once, the first time it is used",
			"`remember` needs something to remember by: `%s` takes no arguments", d.Name)
		return
	}
	for i := 0; i < d.Arity(); i++ {
		fn, ok := types.Resolve(t).(*types.Fn)
		if !ok {
			return
		}
		if err := types.Require(fn.From, types.Eq); err != nil {
			c.bag.AddHint(d.NamePos,
				"a remembered call is looked up by its arguments, so each of them has to be comparable",
				"`%s` cannot be remembered: %s", d.Name, err)
			return
		}
		t = fn.To
	}
}

// inferDecl checks every clause of a definition against its assumed type.
func (c *checker) inferDecl(d *ast.Decl, self types.Type) {
	// What a signature says each parameter is, read off before the body is.
	//
	// A clause is unified with its signature once its body has been inferred,
	// which is the right order for reporting a disagreement and the wrong one
	// for anything the body has to *decide* on the way: `first name` answers a
	// Fire out of text and an element out of a Thread, and where a piece of the
	// body is settled before the clause is finished — a binding, the stage of a
	// chain with a hole in it — it was settled before the signature had said
	// `name` is text. So `reg :: Air -> Earth` over `ord (first name else 'a')
	// through sub _ 97` was told it took a Thread of Fire, and the hint was to
	// give it the signature it already had.
	//
	// Only a parameter that is a plain name is seeded, since a fresh variable
	// unified with anything cannot fail: every disagreement is still found
	// where it always was, in the same words.
	var declared []types.Type
	if d.Sig != nil {
		t := types.Resolve(self)
		for {
			fn, isFn := t.(*types.Fn)
			if !isFn {
				break
			}
			declared = append(declared, fn.From)
			t = types.Resolve(fn.To)
		}
	}
	for _, cl := range d.Clauses {
		inner := c.global.child()
		params := make([]types.Type, len(cl.Params))
		for i, p := range cl.Params {
			params[i] = c.alloc.Fresh(c.level)
			if _, plain := p.(*ast.PVar); plain && i < len(declared) {
				params[i] = declared[i]
			}
			c.checkPattern(p, params[i], inner)
		}
		c.checkGuard(cl.Guard, inner)
		body := c.infer(cl.Body, inner)
		c.unify(cl.Pos(), self, types.Func(body, params...),
			fmt.Sprintf("this clause of `%s`", d.Name))
	}

	if len(d.Clauses) > 0 && d.Arity() > 0 {
		c.checkClauseCoverage(d, self)
	}
}

// --------------------------------------------------------------- expressions

func (c *checker) infer(e ast.Expr, sc *scope) types.Type {
	t := c.inferRaw(e, sc)
	c.info.Types[e] = t
	return t
}

func (c *checker) inferRaw(e ast.Expr, sc *scope) types.Type {
	switch e := e.(type) {
	case *ast.IntLit:
		// A number literal is not committed to a Power yet: `1` in a Water
		// function is a Water. It is a fresh variable with the Reckon Talent —
		// which only Earth and Water have — and it settles on Earth if nothing
		// in the definition decides otherwise. See settleNumbers.
		if e.Big != "" {
			// Too long for an Earth, so it is a Heartstone or a mistake.
			return types.THeart
		}
		v := c.alloc.Fresh(c.level)
		if err := types.Require(v, types.Reckon); err != nil {
			c.bag.Add(e.Pos(), "%s", err)
		}
		c.numbers = append(c.numbers, v)
		return v
	case *ast.FloatLit:
		return types.TWater
	case *ast.CharLit:
		return types.TFire
	case *ast.TextLit:
		return types.TAir

	case *ast.Var:
		sch, ok := sc.lookup(e.Name)
		if !ok {
			// A punctuation word misspelt lexes as an ordinary name, so `total
			// si 5` arrives here as two unknown names rather than as a missing
			// binder. Answering with the word costs nothing: this name is
			// already known not to resolve.
			hint := suggest(e.Name, sc.visible())
			// A word from another language for something Weave has is not a
			// misspelling of whatever is nearest: `map` is two edits from
			// `max`, and what was meant is `bend`.
			aka := prelude.ElsewhereHint(e.Name)
			if aka != "" {
				hint = aka
			}
			for _, word := range []string{"is", "gives", "into"} {
				if token.NearWord(e.Name, word) {
					hint = fmt.Sprintf("did you mean `%s`?", word)
					// `int` is one letter from `into` and `id` one from `is`,
					// and each is far likelier to be what it says.
					if aka != "" {
						hint = aka + "; or did you mean `" + word + "`?"
					}
					break
				}
			}
			// A name bound further down the same body is the likeliest thing
			// this is, and the likeliest thing a spelling suggestion gets
			// wrong. `channel`s are the exception and need no move: a set of
			// them that call each other is one binding, so they already see
			// each other whichever order they are written in.
			if at, isBelow := c.boundBelow(e.Name); isBelow {
				hint = fmt.Sprintf("`%s` is bound on line %d, below this: "+
					"move it above, or — if these are local functions that call "+
					"each other — make them `channel`s, which see each other whatever the order",
					e.Name, at.Line)
			}
			c.bag.AddHint(e.P, hint, "cannot find `%s`", e.Name)
			return c.alloc.Fresh(c.level)
		}
		c.used(e.P, sch)
		t, pairs := c.alloc.InstantiateStrands(sch, c.level)
		for _, pair := range pairs {
			c.strands = append(c.strands, strand{held: pair[0], elem: pair[1], pos: e.P, verb: e.Name})
		}
		return t

	case *ast.Ctor:
		sch, ok := sc.lookup(e.Name)
		if !ok {
			c.bag.AddHint(e.P, suggest(e.Name, c.ctorNames()), "cannot find constructor `%s`", e.Name)
			return c.alloc.Fresh(c.level)
		}
		c.used(e.P, sch)
		return c.alloc.Instantiate(sch, c.level)

	case *ast.App:
		return c.inferApp(e, sc)

	case *ast.Lambda:
		inner := sc.child()
		params := make([]types.Type, len(e.Params))
		for i, p := range e.Params {
			params[i] = c.alloc.Fresh(c.level)
			c.checkPattern(p, params[i], inner)
		}
		// A lambda has one row of patterns and no alternative, so what it does
		// about a value it cannot match depends on what kind of pattern missed.
		//
		// A Thread pattern is a filter: it misses `[]`, `[_ _ _]` and every
		// width after that, which is an infinite family with nothing useful to
		// name, and `([a b] gives …)` plainly means "the pairs". So the lambda
		// answers a `Hold` — `Held` what the body made, or `Stilled` — and the
		// caller cannot quietly ignore the miss, because the type will not let
		// them. `glean` and `heal` are already the verbs for that.
		//
		// Anything else — a constructor, a literal — is a mistake the compiler
		// can name, so it is still refused where it is written. Two rules, and
		// the line between them is whether there is something to say.
		body := c.infer(e.Body, inner)
		if witness, missing := c.missingCase([][]ast.Pattern{e.Params}, params); missing {
			if filtersOnThreads(e.Params) {
				c.info.Partial[e] = true
				return types.Func(types.Hold(body), params...)
			}
			c.reportMissing(e.Pos(), whatLambda, witness)
		}
		return types.Func(body, params...)

	case *ast.Let:
		inner := sc
		done := map[*ast.Bind]bool{}
		groups := ast.ChannelGroups(e.Binds)
		for i, b := range e.Binds {
			if done[b] {
				continue // already inferred, with the rest of its group
			}
			if group, mutual := groups[b]; mutual {
				for _, m := range group {
					done[m] = true
				}
				c.pushBelow(e.Binds, i, done)
				inner = c.inferChannelGroup(group, inner)
				c.popBelow()
				continue
			}
			c.pushBelow(e.Binds, i, nil)
			inner = c.inferBind(b, inner)
			c.popBelow()
		}
		return c.infer(e.Body, inner)

	case *ast.Ward:
		return c.inferWard(e, sc)

	case *ast.ThreadLit:
		elem := c.alloc.Fresh(c.level)
		got := make([]types.Type, len(e.Elems))
		for i, el := range e.Elems {
			got[i] = c.infer(el, sc)
		}
		if c.callWrittenAsAtoms(e, got) {
			return types.Thread(elem)
		}
		for i, el := range e.Elems {
			c.unify(el.Pos(), elem, got[i], "this Thread element")
		}
		return types.Thread(elem)

	case *ast.TwineLit:
		elems := make([]types.Type, len(e.Elems))
		for i, el := range e.Elems {
			elems[i] = c.infer(el, sc)
		}
		return types.Twine(elems...)

	case *ast.WebLit:
		k := c.alloc.Fresh(c.level)
		v := c.alloc.Fresh(c.level)
		for _, pair := range e.Pairs {
			c.unify(pair.Key.Pos(), k, c.infer(pair.Key, sc), "this Web key")
			c.unify(pair.Val.Pos(), v, c.infer(pair.Val, sc), "this Web value")
		}
		c.require(e.P, k, types.Eq, "a Web key")
		return &types.Con{Name: types.WebCon, Args: []types.Type{k, v}}

	case *ast.Bad:
		return c.alloc.Fresh(c.level)
	}

	return c.alloc.Fresh(c.level)
}

// inferBind handles one `weave` or `channel` binding, generalising it so that
// later code can use it at several types.
// filtersOnThreads reports whether every pattern that could turn a value away
// is a Thread pattern — the only shape whose miss is read as a filter rather
// than as a case forgotten. See Info.Partial.
func filtersOnThreads(ps []ast.Pattern) bool {
	for _, p := range ps {
		if !irrefutable(p) && !isThreadPattern(p) {
			return false
		}
	}
	return true
}

func isThreadPattern(p ast.Pattern) bool {
	_, ok := p.(*ast.PThread)
	return ok
}

// irrefutable reports whether a pattern turns nothing away: a name, a `_`, or a
// Twine of those, which is the only container whose shape is fixed by its type.
func irrefutable(p ast.Pattern) bool {
	switch p := p.(type) {
	case *ast.PVar, *ast.PWild:
		return true
	case *ast.PTwine:
		for _, sub := range p.Elems {
			if !irrefutable(sub) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *checker) inferBind(b *ast.Bind, sc *scope) *scope {
	// A binding that takes its value apart binds several names at once and
	// none of them can be recursive, so there is nothing to generalise and
	// nothing to bind ahead of the value. The pattern is checked against the
	// value's type exactly as a parameter's is.
	if b.Pat != nil {
		t := c.infer(b.Value, sc)
		out := sc.child()
		c.checkPattern(b.Pat, t, out)
		// One pattern and no alternative, so it has to cover everything the
		// value could be. A `ward` with one arm is held to the same rule and
		// reports the same way — softly, since the code traps rather than doing
		// something undefined, and the REPL is written a line at a time.
		if witness, missing := c.missingCase([][]ast.Pattern{{b.Pat}}, []types.Type{t}); missing {
			c.reportMissing(b.Pos(), whatBinding, witness)
		}
		return out
	}

	inner := sc.child()
	c.level++
	// Whatever this binding's value left undecided is decided before the
	// binding is generalised, even inside a lambda; see inLambda.
	strandMark := len(c.strands)

	self := c.alloc.Fresh(c.level)
	// Bind the name before inferring the value so a `channel` can recurse. A
	// value cannot refer to itself — there is nothing it could be — so inside
	// one the name still means whatever it meant outside: `weave first is
	// order through first else 0` is the verb's answer under the verb's name,
	// which is how the code generator has always compiled it.
	if len(b.Params) > 0 {
		c.bindAt(inner, b.Name, types.Mono(self), b.NamePos)
	}
	c.info.Binds[b.NamePos] = self

	var t types.Type
	if len(b.Params) > 0 {
		body := inner.child()
		params := make([]types.Type, len(b.Params))
		for i, p := range b.Params {
			params[i] = c.alloc.Fresh(c.level)
			c.checkPattern(p, params[i], body)
		}
		t = types.Func(c.infer(b.Value, body), params...)
	} else {
		t = c.infer(b.Value, inner)
	}
	c.unify(b.Pos(), self, t, fmt.Sprintf("the binding `%s`", b.Name))
	c.settleStrands(strandMark)

	c.level--

	out := sc.child()
	c.bindAt(out, b.Name, types.Generalize(c.level, self), b.NamePos)
	return out
}

// A name that is bound further down the same body is the one mistake
// `cannot find` used to report without saying anything useful. Bindings are
// ordered, so the compiler is right to refuse it — but "did you mean `m`?" is
// the wrong thing to say about a name that is written eight lines below, and it
// was the most likely thing to be said, since a short local name is a short edit
// away from every other short local name.
//
// So while a binding is being inferred, the names bound after it in the same
// body are on this stack, and a lookup that fails asks. Nested bodies push their
// own, and the whole stack is searched: an inner body's binding may just as
// easily mean an outer one that has not been reached yet.
//
// `skip` leaves out the members of a mutually recursive `channel` group, since
// those do resolve — that is the point of the group — so nothing about them
// should ever reach here.
func (c *checker) pushBelow(binds []*ast.Bind, from int, skip map[*ast.Bind]bool) {
	later := map[string]token.Pos{}
	for _, b := range binds[from+1:] {
		if b.Name == "" || skip[b] {
			continue
		}
		if _, seen := later[b.Name]; !seen {
			later[b.Name] = b.NamePos
		}
	}
	c.below = append(c.below, later)
}

func (c *checker) popBelow() { c.below = c.below[:len(c.below)-1] }

// boundBelow answers where a name is bound further down a body being inferred,
// if it is.
func (c *checker) boundBelow(name string) (token.Pos, bool) {
	for i := len(c.below) - 1; i >= 0; i-- {
		if pos, found := c.below[i][name]; found {
			return pos, true
		}
	}
	return token.Pos{}, false
}

// inferChannelGroup infers a set of mutually recursive `channel` bindings
// together and generalises them as a unit, exactly as inferGroup does for the
// top level.
//
// The group is inferred where the *first* of its members is written, and every
// member is checked in that one scope. So a group sees what is in scope where it
// begins, and a `weave` binding written between two of its members is not in it
// — which is the price of the members being one binding rather than several. A
// channel that is not part of a mutual set is not a group and goes through
// inferBind unchanged, so nothing that compiled before is affected: a mutual set
// did not compile at all.
func (c *checker) inferChannelGroup(group []*ast.Bind, sc *scope) *scope {
	inner := sc.child()
	c.level++
	strandMark := len(c.strands)

	assumed := make([]types.Type, len(group))
	for i, b := range group {
		assumed[i] = c.alloc.Fresh(c.level)
		c.bindAt(inner, b.Name, types.Mono(assumed[i]), b.NamePos)
		c.info.Binds[b.NamePos] = assumed[i]
	}

	for i, b := range group {
		body := inner.child()
		params := make([]types.Type, len(b.Params))
		for j, p := range b.Params {
			params[j] = c.alloc.Fresh(c.level)
			c.checkPattern(p, params[j], body)
		}
		c.unify(b.Pos(), assumed[i], types.Func(c.infer(b.Value, body), params...),
			fmt.Sprintf("the binding `%s`", b.Name))
	}
	c.settleStrands(strandMark)

	c.level--

	out := sc.child()
	for i, b := range group {
		c.bindAt(out, b.Name, types.Generalize(c.level, assumed[i]), b.NamePos)
	}
	return out
}

// inferApp types a call: the callee, then one argument at a time. Any Strand
// pair the call brings in is settled with the rest of the definition; see the
// note on checker.strands.
func (c *checker) inferApp(e *ast.App, sc *scope) types.Type {

	fnT := c.regexFn(e, sc)
	for _, arg := range e.Args {
		argT := c.infer(arg, sc)
		res := c.alloc.Fresh(c.level)
		if err := types.Unify(fnT, &types.Fn{From: argT, To: res}); err != nil {
			c.reportApply(e, arg, fnT, argT, err, sc)
			return c.alloc.Fresh(c.level)
		}
		fnT = res
	}
	return fnT
}

// regexVerbs are the verbs whose result is shaped by their pattern, and how
// many arguments each takes when it is applied in full.
var regexVerbs = map[string]int{"snare": 2, "snares": 2, "like": 2}

// regexFn types the callee of an application, and is where a regex gets the
// type its pattern says it has.
//
// A Twine's width is part of its type, and the number of capture groups is
// written in the pattern — so `snare "(\d+)-(\d+)" line` answers
// `Hold (Air, Air)` and `snare "\d+" line` answers `Hold Air`. Nothing else in
// the language reads one argument to type another, and the price of it is that
// the pattern has to be a **literal**: there is nothing to count in a pattern
// that is only known once the program runs.
//
// The pattern is parsed here too, so a mistake in it is a compile error at the
// character it is on, rather than something the runtime finds. That is the same
// bargain the rest of the language makes, and it is what lets the machine in
// the runtime have no parser at all.
func (c *checker) regexFn(e *ast.App, sc *scope) types.Type {
	verb, isVar := e.Fn.(*ast.Var)
	if !isVar {
		return c.infer(e.Fn, sc)
	}
	full, isRegex := regexVerbs[verb.Name]
	if !isRegex {
		return c.infer(e.Fn, sc)
	}
	// Prelude names and the program's own definitions share one scope, so the
	// name alone does not say which was found. A program that binds `snare`
	// over the built-in gets its own, with none of this.
	if sch, bound := sc.lookup(verb.Name); !bound || sch != c.preludeOf[verb.Name] {
		return c.infer(e.Fn, sc)
	}
	if len(e.Args) == 0 || len(e.Args) > full {
		return c.infer(e.Fn, sc)
	}

	lit, isLit := e.Args[0].(*ast.TextLit)
	if !isLit {
		why := "a pattern is read by the compiler, not by the runtime — which is what lets a mistake in one be pointed at rather than found halfway through a run"
		if verb.Name != "like" {
			why = "the number of capture groups decides what a match answers, and that has to be known before the program runs"
		}
		c.bag.AddHint(e.Args[0].Pos(), why+", so write the pattern out where it is used",
			"`%s` needs its pattern written out as text", verb.Name)
		return c.infer(e.Fn, sc)
	}
	groups, err := regex.Groups(lit.Value)
	if err != nil {
		c.bag.Add(lit.Pos(), "this regular expression: %s", err)
		return c.infer(e.Fn, sc)
	}
	c.info.Regex[e] = lit.Value

	var elem types.Type = types.TAir
	if groups > 1 {
		parts := make([]types.Type, groups)
		for i := range parts {
			parts[i] = types.TAir
		}
		elem = types.Twine(parts...)
	}
	switch verb.Name {
	case "snare":
		return types.Func(types.Hold(elem), types.TAir, types.TAir)
	case "snares":
		return types.Func(types.Thread(elem), types.TAir, types.TAir)
	default: // like
		return types.Func(types.TSpirit, types.TAir, types.TAir)
	}
}

// reportApply turns a failed application into a diagnostic that names the
// callee where it can.
func (c *checker) reportApply(app *ast.App, arg ast.Expr, fnT, argT types.Type, err error, sc *scope) {
	callee := calleeName(app.Fn)
	at := blame(app, arg)

	// The collection verbs name their collection *first* — `put w k v` against
	// `bend f xs` — which is what lets a Web thread through a fold, and it is
	// the one place the pipeline style stops. Piping a Web into `put` then
	// fails at the verb's *first* argument, complaining that the type it wanted
	// there has no Reckon Talent, which says nothing at all about what went
	// wrong. Say what went wrong.
	if verb, isVar := app.Fn.(*ast.Var); isVar && app.Via != "" && len(app.Args) > 0 && arg == app.Args[0] {
		if fn, isFn := types.Resolve(fnT).(*types.Fn); isFn {
			if con, isCon := types.Resolve(fn.From).(*types.Con); isCon && dataFirst[con.Name] {
				c.bag.AddHint(at, fmt.Sprintf(
					"the collection verbs take the collection before the rest — `put w k v`, `insert c x` — which is what lets one thread through a fold. Write the call out, or pipe in whatever comes *last*: `v | %s w k`", verb.Name),
					"%s names its %s first, so a pipeline cannot feed it", callee, con.Name)
				return
			}
		}
	}

	// A `_` binds to the brackets nearest it, so a function turning up where a
	// value belongs usually means the brackets were the inner ones. That is a
	// far more precise account than anything below can give, and it has to be
	// asked *first*: what turned up is a function, no function has any Talent,
	// and so the Talent branch would otherwise answer for it.
	if fn, ok := types.Resolve(fnT).(*types.Fn); ok && isHoleLambda(arg) {
		c.bag.AddHint(at,
			"a `_` stands for the argument of the brackets closest to it, so nesting one call inside another splits them up: pipe instead — `(mod _ 3 | eq 0)` — or name the argument with `(x : ...)`",
			"%s expects %s here, but the `_` made these brackets a function",
			callee, types.String(fn.From))
		return
	}

	// A lambda whose pattern is a `[…]` answers a Hold, so that the value its
	// pattern misses has somewhere to go — and a verb that wanted the plain
	// answer then says it found `a -> Hold Spirit`, which is right and says
	// nothing about why. `[d s n] gives …` over the numbers of a line is the
	// commonest way to meet it.
	if lam, isLam := arg.(*ast.Lambda); isLam && c.info.Partial[lam] {
		if fn, ok := types.Resolve(fnT).(*types.Fn); ok {
			c.bag.AddHint(at,
				"a lambda whose pattern is a `[…]` answers a Hold — `Stilled` when the pattern misses — so it is not the plain function this wants. "+
					"Take the rows apart once first, `glean ([a b c] : (a, b, c))`, and use Twines after that; or match inside the lambda with `ward`",
				"%s expects %s here, but this lambda answers a Hold",
				callee, types.String(fn.From))
			return
		}
	}

	// A Talent violation carries its own explanation, which is far more useful
	// than the shapes that failed to line up.
	var mismatch *types.MismatchError
	if asMismatch(err, &mismatch) && mismatch.Detail != "" {
		if !strings.HasPrefix(mismatch.Detail, "a function has no") {
			c.bag.Add(at, "%s: %s", callee, mismatch.Detail)
			return
		}
		// "a function has no X Talent" is two different mistakes wearing one
		// sentence, and this used to report both as the first.
		//
		// One is applying something that is not a function: `add 1 2 3` binds
		// the callee's own type variable to a function on the way to failing,
		// and that variable carries `Reckon` from `add`'s signature. Here
		// "`add` is not a function" is exactly right, and which Talent it lacks
		// is beside the point.
		//
		// The other is handing a function to a verb that needs to compare,
		// print or hash what it was given: `high [f, g]`, `sort [f]`,
		// `web [(f, 1)]`. The callee there is a perfectly good function and the
		// Talent is the whole story, so "`high` is not a function" said nothing
		// true and sent the reader to look at the wrong end of the line.
		//
		// What tells them apart is the *argument*: in the second the function
		// is in what was passed, and in the first it is not.
		if holdsFunction(argT, 0) {
			why := fmt.Sprintf("nothing can look inside a function, so no Talent holds for one: it cannot be compared, ordered, printed, added to, or used as a key in a Web or a Circle. %s was handed %s",
				callee, types.String(argT))
			// A *Thread* of functions is nearly always one mistake rather than
			// a deliberate collection: a lambda handed fewer arguments than it
			// takes is partly applied, and what is left is a function.
			// `bend (x y : add x y)` over a Thread of Earths makes a Thread of
			// `Earth -> Earth`, and nothing complains until something tries to
			// add them up — a long way from the lambda.
			// Not when the Thread was written out on the spot: `high [f, g]`
			// holds functions because somebody put them there, and telling
			// them about partial application is noise.
			_, written := arg.(*ast.ThreadLit)
			if !written && isThreadOfFunctions(argT) {
				why += ". If you did not mean to hold functions: a lambda given fewer arguments than it takes is left partly applied, so `bend (x y : …)` over a Thread makes a Thread of functions"
			}
			c.bag.AddHint(at, why, "%s: %s", callee, mismatch.Detail)
			return
		}
		c.bag.AddHint(at, "only a function can be applied to an argument",
			"%s is not a function", callee)
		return
	}

	if fn, ok := types.Resolve(fnT).(*types.Fn); ok {
		// `Thread Fire` against `Air` is almost always one thing: a definition
		// that takes text apart with `[c ..rest]` or reads it with `first`,
		// with nothing in it to say which of the two it meant. Text is the
		// special case and a Thread is the default, so the definition settled
		// as a Thread of Fires before this call was ever looked at — which is
		// the one mismatch in the language whose fix is a signature rather
		// than a change to either side.
		if settledAsThread(fn.From, argT) && c.isBuiltIn(app.Fn, sc) {
			// A built-in did not settle on anything: it takes Threads, and
			// only Threads. The fix is on the caller's side.
			c.bag.AddHint(at,
				"this verb takes a Thread, not text: `fires text` is the text as a Thread of its characters",
				"%s expects %s here, but found %s",
				callee, types.String(fn.From), types.String(argT))
			return
		}
		if settledAsThread(fn.From, argT) {
			c.bag.AddHint(at,
				fmt.Sprintf("nothing inside %s says whether it is taking a Thread apart or taking text apart, so it settled as a Thread — give it a signature to say `Air`", callee),
				"%s expects %s here, but found %s",
				callee, types.String(fn.From), types.String(argT))
			return
		}
		// A Hold where a Thread was wanted is what `seek`, `first`, `get` and
		// the rest answer meeting a verb that maps or filters — `xs | seek p |
		// as f` — which reads like Python's chaining on a value that may be
		// None, and is the commonest way to meet this message.
		if threadWanted, holdFound := isCon(fn.From, types.ThreadCon), isCon(argT, types.HoldCon); threadWanted && holdFound {
			c.bag.AddHint(at,
				"a Hold is not a Thread, so the Thread verbs do not reach inside one: give it a default first, `… else d`, "+
					"or take it apart with `ward h (Held x : …) (Stilled : …)`",
				"%s expects %s here, but found %s",
				callee, types.String(fn.From), types.String(argT))
			return
		}
		// Earth and Heartstone are kept apart so that an Earth stays sixty-four
		// bits, and the way across is a verb in either direction.
		if wantHeart, wantEarth := isCon(fn.From, types.Heartstone), isCon(fn.From, types.Earth); (wantHeart && isCon(argT, types.Earth)) ||
			(wantEarth && isCon(argT, types.Heartstone)) {
			hint := "`hearten n` is the Earth n as a Heartstone"
			if lit, ok := arg.(*ast.IntLit); ok && lit.Big != "" {
				hint = "this number is too long for an Earth, which holds up to 9223372036854775807, so it can only be a Heartstone"
			} else if wantEarth {
				hint = "`earthen h` is the Heartstone h as an Earth, as a Hold: Stilled when it will not fit in one"
			}
			c.bag.AddHint(at, hint, "%s expects %s here, but found %s",
				callee, types.String(fn.From), types.String(argT))
			return
		}
		c.bag.Add(at, "%s expects %s here, but found %s",
			callee, types.String(fn.From), types.String(argT))
		return
	}
	if _, isVar := types.Resolve(fnT).(*types.Var); !isVar {
		c.bag.AddHint(at, fmt.Sprintf("%s is not a function", callee),
			"cannot apply %s to an argument", types.String(fnT))
		return
	}
	c.bag.Add(at, "%s", err)
}

// holdsFunction reports whether a function type is anywhere inside t.
//
// It is what separates "you applied something that is not a function" from "you
// handed a function to something that has to compare what it is given", which
// arrive as the same sentence out of the Talent check. The depth cap is
// belt-and-braces: types here are trees, and a cycle would be a bug elsewhere
// rather than something to survive silently for ever.
func holdsFunction(t types.Type, depth int) bool {
	if depth > 32 {
		return false
	}
	switch t := types.Resolve(t).(type) {
	case *types.Fn:
		return true
	case *types.Con:
		for _, arg := range t.Args {
			if holdsFunction(arg, depth+1) {
				return true
			}
		}
	}
	return false
}

// isThreadOfFunctions reports the one shape that is nearly always a partly
// applied lambda rather than a collection somebody meant to build.
func isThreadOfFunctions(t types.Type) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok || con.Name != types.ThreadCon || len(con.Args) != 1 {
		return false
	}
	_, isFn := types.Resolve(con.Args[0]).(*types.Fn)
	return isFn
}

// dataFirst names the collections whose verbs take them before their other
// arguments, so that a pipeline cannot feed one. The sequence convention is the
// other way round — `mend i x xs` — which is why a Thread is not here.
var dataFirst = map[string]bool{
	types.WebCon:     true,
	types.CircleCon:  true,
	types.PatternCon: true,
	types.TaverenCon: true,
	types.LinkCon:    true,
}

// blame picks where to point a failed application.
//
// Normally that is the offending argument. In a pipeline it is not: the
// argument is everything to the left, so `Source | fires | pairs | sift p`
// blamed `Source` — a caret under the first stage for a mistake in the last.
// The stage that could not accept what it was handed is the interesting end,
// so a piped call is blamed on its own position, which the parser records as
// the verb when the stage has arguments and as the `|` or `through` before it
// when the stage is a bare name.
func blame(app *ast.App, arg ast.Expr) token.Pos {
	if app.Via != "" && len(app.Args) > 0 && app.Args[len(app.Args)-1] == arg {
		return app.P
	}
	return arg.Pos()
}

// isHoleLambda reports whether an expression is the function a `_` produced,
// rather than one the program wrote out.
func isHoleLambda(e ast.Expr) bool {
	lam, ok := e.(*ast.Lambda)
	if !ok || len(lam.Params) != 1 {
		return false
	}
	v, ok := lam.Params[0].(*ast.PVar)
	return ok && v.Name == ast.HoleName
}

func calleeName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Var:
		return "`" + e.Name + "`"
	case *ast.Ctor:
		return "`" + e.Name + "`"
	default:
		return "this call"
	}
}

// checkGuard types a `where` condition, which answers Spirit and is read in the
// scope the patterns bound — naming what they bound is the point of it.
func (c *checker) checkGuard(g ast.Expr, sc *scope) {
	if g == nil {
		return
	}
	c.unify(g.Pos(), types.TSpirit, c.infer(g, sc), "this `where` condition")
}

// inferWard types a pattern match and checks that it is exhaustive.
func (c *checker) inferWard(e *ast.Ward, sc *scope) types.Type {
	subject := c.infer(e.Subject, sc)
	result := c.alloc.Fresh(c.level)

	for _, arm := range e.Arms {
		inner := sc.child()
		c.checkPattern(arm.Pat, subject, inner)
		c.checkGuard(arm.Guard, inner)
		body := c.infer(arm.Body, inner)
		c.unify(arm.Body.Pos(), result, body, "this ward arm")
	}

	c.checkWardCoverage(e, subject)
	return result
}

// ------------------------------------------------------------------ patterns

// checkPattern checks p against want and binds any variables it introduces.
func (c *checker) checkPattern(p ast.Pattern, want types.Type, sc *scope) {
	switch p := p.(type) {
	case *ast.PWild, *ast.PBad:
		return

	case *ast.PVar:
		if _, exists := sc.names[p.Name]; exists {
			c.bag.Add(p.P, "`%s` is bound twice in the same pattern", p.Name)
		}
		c.bindAt(sc, p.Name, types.Mono(want), p.P)
		c.info.Binds[p.P] = want

	case *ast.PInt:
		c.unify(p.P, want, types.TEarth, "this pattern")
	case *ast.PFloat:
		c.unify(p.P, want, types.TWater, "this pattern")
	case *ast.PChar:
		c.unify(p.P, want, types.TFire, "this pattern")
	case *ast.PText:
		c.unify(p.P, want, types.TAir, "this pattern")

	case *ast.PTwine:
		elems := make([]types.Type, len(p.Elems))
		for i := range p.Elems {
			elems[i] = c.alloc.Fresh(c.level)
		}
		c.unify(p.P, want, types.Twine(elems...), "this Twine pattern")
		for i, sub := range p.Elems {
			c.checkPattern(sub, elems[i], sc)
		}

	case *ast.PThread:
		// Every element has the same type, and `..rest` binds whatever was
		// being taken apart — a Thread of the element type, or, when the
		// subject is text, more text. Writing it as `want` rather than
		// `Thread elem` is what lets one pattern serve both.
		elem := c.alloc.Fresh(c.level)
		c.info.Pats[p] = want
		c.strandPattern(p.P, want, elem)
		for _, sub := range p.Elems {
			c.checkPattern(sub, elem, sc)
		}
		if p.Rest != nil {
			c.checkPattern(p.Rest, want, sc)
		}

	case *ast.PCtor:
		info, ok := c.ctors[p.Name]
		if !ok {
			c.bag.AddHint(p.P, suggest(p.Name, c.ctorNames()),
				"cannot find constructor `%s`", p.Name)
			return
		}
		if info.Scheme != nil {
			c.used(p.P, info.Scheme)
		}
		if len(p.Args) != info.Arity {
			c.bag.Add(p.P, "`%s` carries %d value(s), but this pattern binds %d",
				p.Name, info.Arity, len(p.Args))
			return
		}
		// Peel the constructor's type apart to learn its field types.
		t := c.alloc.Instantiate(info.Scheme, c.level)
		fields := make([]types.Type, 0, info.Arity)
		for range p.Args {
			fn, ok := types.Resolve(t).(*types.Fn)
			if !ok {
				break
			}
			fields = append(fields, fn.From)
			t = fn.To
		}
		c.unify(p.P, want, t, fmt.Sprintf("the pattern `%s`", p.Name))
		for i, sub := range p.Args {
			if i < len(fields) {
				c.checkPattern(sub, fields[i], sc)
			}
		}
	}
}

func (c *checker) ctorNames() []string {
	out := make([]string, 0, len(c.ctors))
	for n := range c.ctors {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// -------------------------------------------------------------- diagnostics

// isBuiltIn reports whether fn names the prelude's verb rather than something
// the program bound over it.
func (c *checker) isBuiltIn(fn ast.Expr, sc *scope) bool {
	v, isVar := fn.(*ast.Var)
	if !isVar || sc == nil {
		return false
	}
	sch, bound := sc.lookup(v.Name)
	return bound && sch == c.preludeOf[v.Name]
}

// settledAsThread reports the one mismatch settleStrands can cause on its own:
// `Thread Fire` wanted where `Air` was handed over.
// isCon reports whether a type is the named constructor.
func isCon(t types.Type, name string) bool {
	con, ok := types.Resolve(t).(*types.Con)
	return ok && con.Name == name
}

func settledAsThread(want, got types.Type) bool {
	con, ok := types.Resolve(want).(*types.Con)
	if !ok || con.Name != types.ThreadCon || len(con.Args) != 1 {
		return false
	}
	// The element is a Fire when something in the definition read it as one,
	// and still open when nothing did — `[c ..rest]` that only ever counts.
	switch el := types.Resolve(con.Args[0]).(type) {
	case *types.Var:
	case *types.Con:
		if el.Name != types.Fire {
			return false
		}
	default:
		return false
	}
	air, ok := types.Resolve(got).(*types.Con)
	return ok && air.Name == types.Air
}

// callWrittenAsAtoms reports, once, a Thread literal written without commas
// that holds a function followed by other elements — `[add n 1]`, which is
// three elements rather than one call. The atom rule is documented, and the
// mistake is still easy to make: a neighbour list is exactly `[add n 1]`. What
// it used to draw was "a function has no Reckon Talent", pointing at the right
// element and never saying why, and a second error at the call site.
func (c *checker) callWrittenAsAtoms(e *ast.ThreadLit, got []types.Type) bool {
	if !e.Atoms || len(e.Elems) < 2 {
		return false
	}
	isFn := func(t types.Type) bool {
		_, fn := types.Resolve(t).(*types.Fn)
		return fn
	}
	for i := 0; i+1 < len(e.Elems); i++ {
		// A function followed by something that is not one. A Thread of
		// functions, `[inc dec]`, is a Thread of functions.
		if !isFn(got[i]) || isFn(got[i+1]) {
			continue
		}
		call := atomsText(e.Elems[i:])
		if call == "" {
			// Something in the rest has no short spelling; the name it is a
			// call of is still the useful part.
			call = atomsText(e.Elems[i:i+1]) + " …"
		}
		c.bag.AddHint(e.Elems[i].Pos(),
			fmt.Sprintf("to make it one element, bracket it: `[(%s)]`; or write a comma anywhere in the brackets, which makes every element a whole expression", call),
			"without commas, every word in a Thread is an element of its own, so this is %d elements, not a call of `%s`",
			len(e.Elems), atomsText(e.Elems[i:i+1]))
		return true
	}
	return false
}

// atomsText writes simple elements back out as they were written, or "" when
// one of them is not simple.
func atomsText(es []ast.Expr) string {
	parts := make([]string, len(es))
	for i, el := range es {
		switch el := el.(type) {
		case *ast.Var:
			parts[i] = el.Name
		case *ast.IntLit:
			parts[i] = strconv.FormatInt(el.Value, 10)
		case *ast.Ctor:
			parts[i] = el.Name
		case *ast.FloatLit:
			parts[i] = strconv.FormatFloat(el.Value, 'f', -1, 64)
		case *ast.TextLit:
			parts[i] = strconv.Quote(el.Value)
		case *ast.CharLit:
			parts[i] = "'" + string(el.Value) + "'"
		case *ast.ThreadLit:
			// Only a Thread of atoms reads back the way it was written.
			inner := atomsText(el.Elems)
			if !el.Atoms || (inner == "" && len(el.Elems) > 0) {
				return ""
			}
			parts[i] = "[" + inner + "]"
		default:
			return ""
		}
	}
	return strings.Join(parts, " ")
}

func (c *checker) unify(pos token.Pos, want, got types.Type, what string) {
	if err := types.Unify(want, got); err != nil {
		var mism *types.MismatchError
		if ok := asMismatch(err, &mism); ok && mism.Detail != "" {
			c.bag.Add(pos, "%s: %s", what, mism.Detail)
			return
		}
		c.bag.Add(pos, "%s is %s, but %s was expected",
			what, types.String(got), types.String(want))
	}
}

func asMismatch(err error, out **types.MismatchError) bool {
	if m, ok := err.(*types.MismatchError); ok {
		*out = m
		return true
	}
	return false
}

func (c *checker) require(pos token.Pos, t types.Type, want types.TalentSet, what string) {
	err := types.Require(t, want)
	if err == nil {
		return
	}
	// "a function has no Show Talent" names the symptom rather than the
	// mistake. Two things are worth saying instead, and both are true wherever
	// a function turns up where a value belongs: that nothing can look inside
	// one, and that the commonest way to end up holding one by accident is a
	// call left short of its arguments — `add 1` as a program's output.
	if fn, isFn := types.Resolve(t).(*types.Fn); isFn {
		c.bag.AddHint(pos,
			fmt.Sprintf("nothing can look inside a function, so it cannot be compared, printed or used as a key. If you meant a value: a call given fewer arguments than it takes is a function, and this one is still waiting for %s",
				types.String(fn.From)),
			"%s is a function", what)
		return
	}
	c.bag.AddHint(pos, fmt.Sprintf("%s needs the %s Talent", what, want), "%s", err)
}

// suggest returns a "did you mean" hint for an unknown name. Candidates are
// tried in order and the first at the best distance wins, so a caller that
// lists the nearest scope first gets the nearest name.
func suggest(name string, candidates []string) string {
	// editCost charges 2 for an ordinary edit, so this is "within two edits".
	best, bestCost := "", 5
	for _, cand := range candidates {
		if d := editCost(name, cand); d < bestCost {
			best, bestCost = cand, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf("did you mean `%s`?", best)
}

// editCost is Damerau-Levenshtein with the weights that matter for typing.
//
// Two neighbouring letters swapped is the commonest slip anyone makes, and
// plain Levenshtein charges two for it — so `sfit` was answered with `shift`,
// one insertion away, while `sift` sat two substitutions off. Charging 1 for a
// transposition and 2 for everything else puts the swap first, which is what
// the reader meant.
func editCost(a, b string) int {
	n, m := len(a), len(b)
	d := make([][]int, n+1)
	for i := range d {
		d[i] = make([]int, m+1)
		d[i][0] = i * 2
	}
	for j := 0; j <= m; j++ {
		d[0][j] = j * 2
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			sub := 2
			if a[i-1] == b[j-1] {
				sub = 0
			}
			d[i][j] = min3(d[i-1][j]+2, d[i][j-1]+2, d[i-1][j-1]+sub)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				if t := d[i-2][j-2] + 1; t < d[i][j] {
					d[i][j] = t
				}
			}
		}
	}
	return d[n][m]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}
