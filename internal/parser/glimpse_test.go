package parser

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/diag"
)

// `glimpse` is written in two places — before a subject, where it is a ward
// that answers a Hold, and before a name, where it marks a set of clauses that
// answers one. The parser is the only thing that has to tell them apart, so
// this is where that is pinned down.

func parseFails(t *testing.T, src, want string) {
	t.Helper()
	bag := diag.New("test.weave", src)
	Parse(src, bag)
	if bag.Empty() {
		t.Fatalf("expected a diagnostic for:\n%s", src)
	}
	if got := bag.String(); !strings.Contains(got, want) {
		t.Errorf("expected a diagnostic mentioning %q, got:\n%s", want, got)
	}
}

// The line has an `is` outside brackets, so it is a definition — the same
// question that tells `f x is …` from an output line beginning with `f`.
func TestGlimpseBeforeANameIsADefinition(t *testing.T) {
	f := parseOK(t, "glimpse f 0 is \"zero\"\n")
	if len(f.Decls) != 1 {
		t.Fatalf("got %d declarations, want 1", len(f.Decls))
	}
	if !f.Decls[0].Glimpse {
		t.Error("the definition is not marked as a glimpse")
	}
	if len(f.Outputs) != 0 {
		t.Errorf("got %d outputs, want none", len(f.Outputs))
	}
}

// And without one it is the expression it has always been, whether its arms are
// bracketed or laid out under it.
func TestGlimpseWithoutAnIsIsStillAnExpression(t *testing.T) {
	for _, src := range []string{
		"glimpse n (0 gives \"zero\")\n",
		"glimpse n\n  0 gives \"zero\"\n  1 gives \"one\"\n",
	} {
		f := parseOK(t, src)
		if len(f.Decls) != 0 {
			t.Errorf("%q became a declaration", src)
		}
		if len(f.Outputs) != 1 {
			t.Fatalf("%q gave %d outputs, want 1", src, len(f.Outputs))
		}
		w, isWard := f.Outputs[0].(*ast.Ward)
		if !isWard || !w.Glimpse {
			t.Errorf("%q did not parse as a glimpse ward", src)
		}
	}
}

// The marker is a property of the definition, so it may be written on any
// clause, and the formatter prints it back on the first.
func TestGlimpseOnAnyClauseMarksTheDefinition(t *testing.T) {
	f := parseOK(t, "f 0 is \"zero\"\nglimpse f 1 is \"one\"\n")
	if !f.Decls[0].Glimpse {
		t.Error("a glimpse on the second clause did not mark the definition")
	}
}

// Both markers, in either order.
func TestBothMarkersInEitherOrder(t *testing.T) {
	for _, src := range []string{"remember glimpse f 0 is 1\n", "glimpse remember f 0 is 1\n"} {
		f := parseOK(t, src)
		if !f.Decls[0].Glimpse || !f.Decls[0].Memo {
			t.Errorf("%q lost a marker: glimpse=%v remember=%v",
				src, f.Decls[0].Glimpse, f.Decls[0].Memo)
		}
	}
}

// A definition that takes no arguments has nothing to fail to match, so the
// Hold it would answer is always Held and the word is a longer way of writing
// that.
func TestGlimpseNeedsSomethingToMatchOn(t *testing.T) {
	parseFails(t, "glimpse answer is 3\n", "takes none")
}

// Each marker still has to be followed by a name.
func TestAMarkerNeedsAName(t *testing.T) {
	parseFails(t, "remember glimpse 3 is 4\n", "a name must follow it")
}
