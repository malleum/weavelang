package format

import (
	"strings"
	"testing"
)

// Each of these was found by the corpus tests in corpus_test.go and is pinned
// here as the smallest program that showed it.

// A comment written beside a stage of a broken pipeline stays beside that
// stage: it used to be moved to after the whole definition, and to come back
// joined onto one line the next time round.
func TestACommentStaysOnItsStage(t *testing.T) {
	src := `xs is [1 2 3]

x is
  xs
    through sift (gt 1)  # why the sift
    as inc  # and the bend
    through sum
`
	if got := fmtOK(t, src); got != src {
		t.Errorf("got:\n%s", got)
	}
	terse, _ := SourceStyle(src, "t.weave", Terse)
	if back := fmtOK(t, terse); back != src {
		t.Errorf("tersely and back:\n%s", back)
	}
}

// A comment after the first stage on the line the chain starts on belongs to
// that stage, not to the value it starts from.
func TestACommentIsLeftForTheStageItFollows(t *testing.T) {
	src := "total is xs | sift even  # keep the evens\n  | sum\n\nxs is [1 2]\n"
	want := "total is\n  xs\n    through sift even  # keep the evens\n    through sum\n\nxs is [1 2]\n"
	if got := fmtOK(t, src); got != want {
		t.Errorf("got:\n%s", got)
	}
}

// Two comments on one expression keep their order whichever style prints it.
func TestCommentsKeepTheirOrder(t *testing.T) {
	src := "t is recipes through sift (gt 1) through high #\n  else 0 # k\n\nrecipes is [1]\n"
	once := fmtOK(t, src)
	terse, _ := SourceStyle(src, "t.weave", Terse)
	if back := fmtOK(t, terse); back != once {
		t.Errorf("once:\n%s\ntersely and back:\n%s", once, back)
	}
	if again := fmtOK(t, once); again != once {
		t.Errorf("not idempotent:\n%s\n%s", once, again)
	}
}

// What follows `else` or `as` is one application, so a chain there keeps its
// brackets: without them `sum` would be handed the outer chain.
func TestAChainAfterAParticleKeepsItsBrackets(t *testing.T) {
	src := "h else (xs | sum) | add 1\n"
	want := "h else (xs through sum) through add 1\n"
	if got := fmtOK(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A ward with a stage after it keeps its brackets, since its arms are found
// by running to the end of the line.
func TestAWardBeforeAStageKeepsItsBrackets(t *testing.T) {
	src := "(ward 3 (3 : 1) (_ : 0)) | add 1\n"
	want := "(ward 3 (3 gives 1) (_ gives 0)) through add 1\n"
	if got := fmtOK(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A block ward passed as an argument prints in its bracketed form, and breaks
// at its arms when that is too long, the first time and not only the second.
func TestABlockWardAsAnArgumentBreaksAtOnce(t *testing.T) {
	src := "t ward n\n    x x gives \"big\"\n    x where gt 10 x gives \"middling\"\n    _ gives \"small\"\n"
	once := fmtOK(t, src)
	if again := fmtOK(t, once); again != once {
		t.Errorf("not idempotent:\n%s\n%s", once, again)
	}
}

// An output that is a `weave … into` too long for its line keeps its `into`:
// the block form needs a head to sit under, and an output has none.
func TestALongOutputWeaveKeepsItsInto(t *testing.T) {
	src := "weave a is 1, b is 2 into [a b 3 4 5 6 7 8 9 10] | sift (gt 1) | bend (mul 2) | sum | add 1000000\n"
	got := fmtOK(t, src)
	want := "weave a is 1, weave b is 2 into\n  [a b 3 4 5 6 7 8 9 10]\n    through sift (gt 1)\n    as mul 2\n    through sum\n    through add 1_000_000\n"
	if got != want {
		t.Errorf("got:\n%s", got)
	}
	if again := fmtOK(t, got); again != got {
		t.Errorf("not idempotent:\n%s", again)
	}
}

// A comment on a line of its own inside a literal of atoms ends the row it
// follows, and stays there.
func TestACommentInsideAPictureStays(t *testing.T) {
	src := "grid is\n  [ \"#..\"  # top\n    \"...\"\n    \"..#\"  # bottom\n  ]\n"
	once := fmtOK(t, src)
	if again := fmtOK(t, once); again != once {
		t.Errorf("not idempotent:\n%s\n%s", once, again)
	}
	if a, b := comments(src), comments(once); len(a) != len(b) {
		t.Errorf("comments lost:\n%s", once)
	}
}

// A comment between a literal's last element and its closing bracket stays
// inside the brackets.
func TestACommentBeforeAClosingBracketStaysInside(t *testing.T) {
	src := "x is\n  ( 1\n  , 2\n  # the second\n  )\n"
	once := fmtOK(t, src)
	if again := fmtOK(t, once); again != once {
		t.Errorf("not idempotent:\n%s\n%s", once, again)
	}
	if !strings.Contains(once, "# the second\n  )") {
		t.Errorf("the comment left the brackets:\n%s", once)
	}
}

// A lambda with a block body prints as a block below its `:`, closed on the
// last line of the body, and reads back as the same program.
func TestABlockLambdaPrintsAsABlock(t *testing.T) {
	src := "c is [\"#.\"] | bend (row :\n  weave cells is row | fires\n  cells | count (eq '#'))\n\nc\n"
	got := fmtOK(t, src)
	if strings.Contains(got, "\x00") {
		t.Fatalf("a placeholder leaked into the output:\n%q", got)
	}
	if !strings.Contains(got, "(row gives\n") || !strings.Contains(got, "count (eq '#'))\n") {
		t.Errorf("not printed as a block:\n%s", got)
	}
	if again := fmtOK(t, got); again != got {
		t.Errorf("not idempotent:\n%s\n%s", got, again)
	}
	// A ward's arm takes a block body the same way.
	src = "w is ward 2 (2 :\n  weave a is 3\n  add a 1) (_ : 0)\n\nw\n"
	got = fmtOK(t, src)
	if again := fmtOK(t, got); again != got {
		t.Errorf("an arm with a block is not idempotent:\n%s\n%s", got, again)
	}
}
