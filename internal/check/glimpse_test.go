package check

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/types"
)

// `glimpse` is `ward` that answers a Hold: what its arms cover comes back
// Held, and everything else Stilled. It exists so that the common partial match
// costs no boilerplate, without making a *ward's* type depend on whether it
// happens to be exhaustive — see ast/glimpse.go for why that mattered enough to
// spend a word on.

func TestGlimpseAnswersAHold(t *testing.T) {
	info := ok(t, "f n is glimpse n (0 gives \"zero\") (1 gives \"one\")\n\nf 3\n")
	sch, found := info.Decls["f"]
	if !found {
		t.Fatal("no type for f")
	}
	if got := types.SchemeString(sch); !strings.Contains(got, "Hold Air") {
		t.Errorf("expected f to answer a Hold of Air, got %s", got)
	}
}

// The point of the word: a glimpse that covers nothing like every case is
// still fine, where the same ward would be told to add an arm.
func TestGlimpseNeedsNoCatchAll(t *testing.T) {
	ok(t, "Colour is Red | Green | Blue\n\nf c is glimpse c (Red gives 1)\n\nf Blue\n")
}

// And a glimpse that *does* cover every case is fine too. The `_ : Stilled` it
// is rewritten with is then unreachable, and reporting that would blame a line
// nobody wrote for being exactly what the word exists to supply.
func TestAnExhaustiveGlimpseIsNotAnUnreachableArm(t *testing.T) {
	ok(t, "Colour is Red | Green\n\nf c is glimpse c (Red gives 1) (Green gives 2)\n\nf Red\n")
}

// `ward` is untouched, which is the whole reason `glimpse` is a separate word:
// adding a constructor to a type still points at the wards that miss it,
// rather than silently changing their type.
func TestWardStillDemandsEveryCase(t *testing.T) {
	fails(t, "Colour is Red | Green | Blue\n\nf c is ward c (Red gives 1) (Green gives 2)\n\nf Red\n",
		"does not handle every case")
}

// A guarded arm covers nothing, exactly as it does in a ward — so a glimpse
// made only of them answers Stilled when every guard declines, rather than
// having nowhere to go. That is the same bargain, and it is why `glimpse` needs
// no rule of its own about guards.
func TestGlimpseWithOnlyGuardedArms(t *testing.T) {
	ok(t, "f n is glimpse n (m where lt 0 m gives \"positive\")\n\nf 1\n")
}

// The arms still have to agree with each other, since they become the one Hold
// the glimpse answers.
func TestGlimpseArmsMustAgree(t *testing.T) {
	fails(t, "f n is glimpse n (0 gives \"zero\") (1 gives 1)\n\nf 0\n", "")
}

// ------------------------------------------------------- a set of clauses

// The same word on a set of clauses, which is the half a ward could not reach:
// a definition that matches in its parameters has no keyword of its own, so the
// marker goes where `remember`'s goes.

func TestAGlimpseDefinitionAnswersAHold(t *testing.T) {
	info := ok(t, "glimpse f 0 is \"zero\"\nf 1 is \"one\"\n\nf 3\n")
	sch, found := info.Decls["f"]
	if !found {
		t.Fatal("no type for f")
	}
	if got := types.SchemeString(sch); !strings.Contains(got, "Hold Air") {
		t.Errorf("expected f to answer a Hold of Air, got %s", got)
	}
}

// The point of it, and the thing that is otherwise impossible: a definition
// that matches on a declared type without naming every constructor.
func TestAGlimpseDefinitionNeedsNoCatchAllClause(t *testing.T) {
	ok(t, "Colour is Red | Green | Blue\n\nglimpse f Red is 1\n\nf Blue\n")
}

// Unmarked, that same definition is still told what it misses. `glimpse` is a
// thing the author says, not something the compiler infers from the clauses.
func TestAnUnmarkedDefinitionStillDemandsEveryCase(t *testing.T) {
	fails(t, "Colour is Red | Green | Blue\n\nf Red is 1\nf Green is 2\n\nf Red\n",
		"does not handle every case")
}

// A glimpse definition whose clauses happen to cover everything is fine, and
// the clause the expansion adds is not reported as one that can never match —
// the same rule as the `_ : Stilled` on a glimpse ward, for the same reason.
func TestAnExhaustiveGlimpseDefinitionIsNotAnUnreachableClause(t *testing.T) {
	ok(t, "Colour is Red | Green\n\nglimpse f Red is 1\nf Green is 2\n\nf Red\n")
}

// A clause the author *did* write that an earlier one covers is still reported,
// so marking a definition `glimpse` does not buy silence about the rest of it.
func TestAGlimpseDefinitionStillReportsADeadClause(t *testing.T) {
	fails(t, "Colour is Red | Green\n\nglimpse f Red is 1\nf Red is 2\n\nf Red\n",
		"can never match")
}

// Guarded clauses cover nothing, so a set made only of them has always needed
// an unguarded one at the end. `glimpse` supplies it, and gives the giving-up a
// type that says so.
func TestAGlimpseDefinitionWithOnlyGuardedClauses(t *testing.T) {
	ok(t, "glimpse f n where gt 0 n is \"positive\"\n\nf 1\n")
}

// The marker may be written on any clause and means the definition, exactly as
// `remember` does.
func TestGlimpseOnALaterClauseMarksThemAll(t *testing.T) {
	info := ok(t, "f 0 is \"zero\"\nglimpse f 1 is \"one\"\n\nf 3\n")
	if got := types.SchemeString(info.Decls["f"]); !strings.Contains(got, "Hold Air") {
		t.Errorf("expected f to answer a Hold of Air, got %s", got)
	}
}

// Nothing about the two markers interacts, so both may be written, either way
// round.
func TestGlimpseAndRememberTogether(t *testing.T) {
	ok(t, "remember glimpse f 0 is \"zero\"\nglimpse remember f 1 is \"one\"\n\nf 3\n")
}
