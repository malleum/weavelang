package codegen

import (
	"sort"
	"testing"

	"github.com/malleum/weave/internal/prelude"
)

// specialForms are prelude names the code generator handles itself rather than
// through the builtins table.
var specialForms = map[string]bool{
	"Source": true, // the input, read once and memoised
	"pick":   true, // lazy: only the taken branch is evaluated
}

// notYetImplemented lists verbs that internal/prelude declares but the runtime
// does not provide. Using one is a clean compile error naming the verb. This
// list exists so that adding a signature without an implementation is a
// deliberate act, visible in a diff, rather than a surprise for whoever writes
// the program that first needs it.
var notYetImplemented = map[string]string{
	// `flow` is endless, so it has no runtime function: it exists only as the
	// fused loop that consumes it, which internal/codegen/fuse.go emits.
	"flow": "compiled as a fused loop, not a runtime call",
	// `wheel` is endless for the same reason, and fused the same way.
	"wheel": "compiled as a fused loop, not a runtime call",
	// `primes` is the third: an endless sieve, whose block and base primes the
	// fused loop holds in a local. See WPrimes in weave.h.
	"primes": "compiled as a fused loop, not a runtime call",
}

// declaredNames is every name the prelude gives a type to, the always-on
// vocabulary and the modules alike. A module's verbs are declared behind `daes`
// rather than in the flat table, but the invariant is the same one: a name with
// a type and no implementation, or an implementation with no name, is drift.
func declaredNames() []prelude.Entry { return prelude.AllValues() }

func declaredCtors() []prelude.Ctor { return prelude.AllCtors() }

// TestEveryPreludeVerbIsAccountedFor fails when a verb is declared with a type
// but is neither compiled nor knowingly deferred.
func TestEveryPreludeVerbIsAccountedFor(t *testing.T) {
	var missing []string
	for _, e := range declaredNames() {
		if _, ok := builtins[e.Name]; ok {
			continue
		}
		if specialForms[e.Name] || notYetImplemented[e.Name] != "" {
			continue
		}
		missing = append(missing, e.Name)
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("declared in the prelude but not compiled: %v\n"+
			"add each to the builtins table, or to notYetImplemented with a reason", missing)
	}
}

// A lower-case constructor is applied like a verb — `knot 2 3`, `glyph '#' Red
// Plain` — so it needs a runtime function as well as a place in the constructor
// table. Nothing else notices when it does not have one: the forward test above
// walks the *values*, and a constructor is not one, so `glyph` was declared and
// unimplemented until a program tried to build one.
func TestEveryLowerCaseConstructorIsCompiled(t *testing.T) {
	for _, c := range declaredCtors() {
		if c.Name == "" || c.Name[0] < 'a' || c.Name[0] > 'z' {
			continue
		}
		if _, ok := builtins[c.Name]; !ok {
			t.Errorf("`%s` is applied like a verb but has no runtime function", c.Name)
		}
	}
}

// TestNoStaleBuiltins catches the reverse drift: a C implementation wired up
// for a verb the prelude no longer declares.
func TestNoStaleBuiltins(t *testing.T) {
	declared := map[string]bool{}
	for _, e := range declaredNames() {
		declared[e.Name] = true
	}
	// `knot` is both a constructor and an ordinary function, so it is declared
	// among the constructors rather than the values.
	for _, c := range declaredCtors() {
		declared[c.Name] = true
	}
	var stale []string
	for name := range builtins {
		if !declared[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("compiled but not declared in the prelude: %v", stale)
	}
}

// TestDeferredVerbsAreStillDeclared keeps the deferral list from going stale
// once a verb is implemented or removed.
func TestDeferredVerbsAreStillDeclared(t *testing.T) {
	declared := map[string]bool{}
	for _, e := range prelude.Values {
		declared[e.Name] = true
	}
	for name := range notYetImplemented {
		if !declared[name] {
			t.Errorf("`%s` is listed as deferred but is no longer in the prelude", name)
		}
		if _, ok := builtins[name]; ok {
			t.Errorf("`%s` is listed as deferred but is now compiled; drop it from the list", name)
		}
	}
}

// ctorNotYetImplemented lists constructors with a type but no runtime
// representation, for the same reason as notYetImplemented above.
var ctorNotYetImplemented = map[string]string{}

// TestEveryConstructorCompiles checks the constructor table the same way.
func TestEveryConstructorCompiles(t *testing.T) {
	for _, c := range prelude.Ctors {
		arity, ok := ctorArity[c.Name]
		if !ok {
			if ctorNotYetImplemented[c.Name] == "" {
				t.Errorf("constructor `%s` has no code generation", c.Name)
			}
			continue
		}
		if arity != c.Arity {
			t.Errorf("constructor `%s`: prelude says arity %d, codegen says %d",
				c.Name, c.Arity, arity)
		}
	}
}
