package ast

// `glimpse` is `ward` that answers a Hold.
//
//	glimpse n (0 : "zero") (1 : "one")
//
// means
//
//	ward n (0 : Held "zero") (1 : Held "one") (_ : Stilled)
//
// and this is where the second becomes the first. Nothing below this pass knows
// the word exists: the checker, the exhaustiveness algorithm and the code
// generator all see an ordinary total ward, so `glimpse` costs the compiler one
// rewrite and no special cases anywhere else.
//
// Why a second word rather than letting a ward that misses cases quietly answer
// a Hold. Because then a ward's *type* would depend on whether it happened to
// be exhaustive, and two things follow from that, both bad. Completing a ward —
// the ordinary last step of writing one — would change the type of the function
// holding it and break every caller. And adding a constructor to a declared
// type would stop reporting the wards that do not handle it, which is the most
// valuable thing exhaustiveness checking does: instead of "add an arm for
// `Blue`" pointing at the four places to fix, every one of them would silently
// start answering a Hold and the errors would surface as type mismatches at
// call sites, or nowhere at all where a ward was already partial.
//
// So `ward` still means "I have covered everything, hold me to it" and
// `glimpse` means "I have covered what I care about". The boilerplate the
// second saves is real — a `Held` on every arm and a `_ : Stilled` at the end —
// and it saves it without making either word's meaning depend on its contents.
//
// This runs between parsing and checking, for the same reason ExpandPatterns
// does: the formatter reads the parse tree and has to print what was written.

// A set of clauses can be written `glimpse` too, and means the same thing one
// step out:
//
//	glimpse plain (Leaf n) is n
//	glimpse plain (Node _ _) is 0
//
// means
//
//	plain (Leaf n) is Held n
//	plain (Node _ _) is Held 0
//	plain _ is Stilled
//
// which is the clause-set half of the same idea, and it is the same word
// because it is the same idea: "I have covered what I care about". A clause set
// has no keyword of its own to hang it on the way a ward does, so it goes where
// `remember` goes — before the name, marking the definition rather than one
// equation — and like `remember` it may be written on any clause and means all
// of them.
//
// It cannot go on a definition that takes no arguments, because there would be
// nothing for the added clause to fail to match and the word would only be a
// slower way of writing `Held`. The parser says so.
//
// One thing falls out of this that is worth having on purpose. A guarded clause
// covers nothing — the checker cannot know a `where` is ever true — so a set of
// guarded clauses has always needed an unguarded one at the end, written by
// hand and usually giving up. Marking the set `glimpse` supplies exactly that
// clause, and gives the giving-up a type that says so.

// ExpandGlimpses rewrites every `glimpse` in the file into the ward it stands
// for. It is idempotent — a rewritten ward is no longer marked — so running it
// twice is harmless.
func ExpandGlimpses(f *File) {
	for _, d := range f.Decls {
		for _, cl := range d.Clauses {
			if cl.Guard != nil {
				cl.Guard = expandGlimpse(cl.Guard)
			}
			cl.Body = expandGlimpse(cl.Body)
		}
		if d.Glimpse {
			holdClauses(d)
		}
	}
	for i, out := range f.Outputs {
		f.Outputs[i] = expandGlimpse(out)
	}
}

// expandGlimpse rewrites e and everything inside it.
func expandGlimpse(e Expr) Expr {
	switch e := e.(type) {
	case *App:
		e.Fn = expandGlimpse(e.Fn)
		for i, a := range e.Args {
			e.Args[i] = expandGlimpse(a)
		}

	case *Lambda:
		e.Body = expandGlimpse(e.Body)

	case *Let:
		for _, b := range e.Binds {
			b.Value = expandGlimpse(b.Value)
		}
		e.Body = expandGlimpse(e.Body)

	case *Ward:
		e.Subject = expandGlimpse(e.Subject)
		for _, arm := range e.Arms {
			if arm.Guard != nil {
				arm.Guard = expandGlimpse(arm.Guard)
			}
			arm.Body = expandGlimpse(arm.Body)
		}
		if e.Glimpse {
			holdArms(e)
		}

	case *ThreadLit:
		for i, el := range e.Elems {
			e.Elems[i] = expandGlimpse(el)
		}

	case *TwineLit:
		for i, el := range e.Elems {
			e.Elems[i] = expandGlimpse(el)
		}

	case *WebLit:
		for i := range e.Pairs {
			e.Pairs[i].Key = expandGlimpse(e.Pairs[i].Key)
			e.Pairs[i].Val = expandGlimpse(e.Pairs[i].Val)
		}
	}
	return e
}

// holdArms turns a glimpse into the ward it means: every body wrapped in
// `Held`, and a `_ : Stilled` on the end.
//
// The wrapping `Held` is given the body's own position, so that a type error in
// an arm is reported against the expression the reader wrote rather than
// against a constructor they did not.
func holdArms(w *Ward) {
	for _, arm := range w.Arms {
		arm.Body = &App{
			Fn:   &Ctor{Name: "Held", P: arm.Body.Pos()},
			Args: []Expr{arm.Body},
			P:    arm.Body.Pos(),
		}
	}
	w.Arms = append(w.Arms, &Arm{
		Pat:      &PWild{P: w.P},
		Body:     &Ctor{Name: "Stilled", P: w.P},
		P:        w.P,
		Fallback: true,
	})
	// Rewritten, so nothing downstream has to know the word existed — and so
	// that running this pass twice is the same as running it once.
	w.Glimpse = false
}

// holdClauses does for a definition what holdArms does for a ward: every body
// wrapped in `Held`, and a clause of wildcards giving `Stilled` on the end.
//
// The added clause is given the definition's own position rather than a
// position in the file, because there is no line to point at — it is the one
// part of the definition nobody wrote.
func holdClauses(d *Decl) {
	for _, cl := range d.Clauses {
		cl.Body = &App{
			Fn:   &Ctor{Name: "Held", P: cl.Body.Pos()},
			Args: []Expr{cl.Body},
			P:    cl.Body.Pos(),
		}
	}
	params := make([]Pattern, d.Arity())
	for i := range params {
		params[i] = &PWild{P: d.NamePos}
	}
	d.Clauses = append(d.Clauses, &Clause{
		Params:   params,
		Body:     &Ctor{Name: "Stilled", P: d.NamePos},
		ClauseP:  d.NamePos,
		Fallback: true,
	})
	d.Glimpse = false
}
