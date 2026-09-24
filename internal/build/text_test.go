package build_test

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// `[a b]` and `[c ..rest]` take text apart the same way they take a Thread
// apart. There is no second syntax for it: what an element is depends on what
// it came out of, which is the rule `nth`, `first` and `last` already follow.
//
// The part worth reading twice is `..rest`. It binds the *subject's* type, not
// a Thread of the element type — so over text the rest is text, and a walk down
// a line does not turn into a Thread of Fires and back again on every step.
func TestTextPatterns(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"one and the rest", "f :: Air -> Air\nf t is\n  ward t\n    [c ..rest] gives weld rest (spell [c])\n    _ gives \"?\"\n\nf \"abc\"", "abc"},
		{"the head is a Fire", "f :: Air -> Fire\nf t is\n  ward t\n    [c ..rest] gives c\n    _ gives '?'\n\nf \"abc\"", "a"},
		{"the rest is text", "f :: Air -> Air\nf t is\n  ward t\n    [_ ..rest] gives rest\n    _ gives \"?\"\n\nf \"abc\"", "bc"},
		{"a fixed width", "f :: Air -> Air\nf t is\n  ward t\n    [a b] gives spell [b, a]\n    _ gives \"?\"\n\nf \"hi\"", "ih"},
		{"a width that does not match", "f :: Air -> Air\nf t is\n  ward t\n    [a b] gives spell [b, a]\n    _ gives \"?\"\n\nf \"hit\"", "?"},
		{"the empty case", "f :: Air -> Air\nf t is\n  ward t\n    [] gives \"empty\"\n    _ gives \"no\"\n\nf \"\"", "empty"},
		{"`[]` and `[x ..rest]` cover text between them",
			"f :: Air -> Earth\nf t is\n  ward t\n    [] gives 0\n    [_ ..rest] gives inc (f rest)\n\nf \"hello\"", "5"},

		// Runes, not bytes — the same rule `take`, `drop` and `len` follow.
		{"multi-byte characters stay whole",
			"f :: Air -> Air\nf t is\n  ward t\n    [c ..rest] gives weld (weld rest \"-\") (spell [c])\n    _ gives \"?\"\n\nf \"naïve\"", "n-aïve"},
		{"a multi-byte character in the middle",
			"f :: Air -> Air\nf t is\n  ward t\n    [_ b ..rest] gives weld rest (spell [b])\n    _ gives \"?\"\n\nf \"aïbc\"", "ïbc"},
		{"width counts runes and not bytes",
			"f :: Air -> Air\nf t is\n  ward t\n    [_ _] gives \"two\"\n    _ gives \"not two\"\n\nf \"日本\"", "two"},

		// A Thread still reads as a Thread. Nothing about this is a special
		// case bolted on: the same pattern serves both.
		{"a Thread is unchanged", "[[1, 2, 3]] | bend ([a ..rest] gives add a (sum rest)) | air", "[(Held 6)]"},
		{"a Thread of texts", "[\"ab\", \"cd\"] | bend ([x y] gives spell [y, x]) | heal | join \",\"", "ba,dc"},

		// A partial lambda over text answers a Hold, exactly as over a Thread.
		{"glean drops what did not match",
			"[\"ab\", \"c\", \"de\"] | glean ([a b] gives spell [a, b]) | join \",\"", "ab,de"},
		{"bend hands back the Holds",
			"[\"ab\", \"c\"] | bend ([a b] gives a) | air", "[(Held a) Stilled]"},

		// A binding takes text apart too, when it cannot miss.
		{"a total binding", "f :: Air -> Air\nf t is\n  weave [..rest] is t\n  rest\n\nf \"abc\"", "abc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "text.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Text is the special case and a Thread is the default, which is what the
// language already did for `first` and `nth`. A definition with nothing in it
// to say which one it meant settles as a Thread — and the message that follows
// says so, because "expects Thread a, found Air" is otherwise a puzzle whose
// answer is a signature rather than a change to either side.
func TestATextWalkWithoutASignatureSaysWhatToWrite(t *testing.T) {
	const src = "f t is\n  ward t\n    [_ ..rest] gives inc (f rest)\n    _ gives 0\n\nf \"hello\"\n"
	bag := diag.New("text.weave", src)
	if _, err := build.Compile("text.weave", src, build.Options{}, bag); err == nil {
		t.Fatal("expected a compile error")
	}
	for _, want := range []string{"expects Thread", "found Air", "give it a signature to say `Air`"} {
		if out := bag.String(); !strings.Contains(out, want) {
			t.Errorf("expected an error mentioning %q, got:\n%s", want, out)
		}
	}
}

// A `[…]` pattern over text is not exhaustive for the same reason it is not
// over a Thread — the widths run on forever — so the same two things happen:
// a `ward` is refused where it is written, and a lambda answers a Hold.
func TestTextPatternsAreCheckedLikeThreadPatterns(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a ward that misses the empty case",
			"f :: Air -> Fire\nf t is\n  ward t\n    [a ..rest] gives a\n\nf \"hi\"\n",
			"does not handle every case"},
		{"a binding that can miss",
			"f :: Air -> Fire\nf t is\n  weave [a b] is t\n  a\n\nf \"hi\"\n",
			"this binding does not handle every case"},
		{"and the hint does not tell a binding to add an arm",
			"f :: Air -> Fire\nf t is\n  weave [a b] is t\n  a\n\nf \"hi\"\n",
			"nowhere to put a second"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bag := diag.New("text.weave", tc.src)
			if _, err := build.Compile("text.weave", tc.src, build.Options{}, bag); err == nil {
				t.Fatalf("expected a compile error for:\n%s", tc.src)
			}
			if out := bag.String(); !strings.Contains(out, tc.want) {
				t.Errorf("expected an error mentioning %q, got:\n%s", tc.want, out)
			}
		})
	}
}

// Deferring what a `[…]` pattern is taking apart nearly cost something else:
// exhaustiveness runs long before the deferred pair is settled, so a `ward`
// whose arms take elements apart looked as though it might not cover them.
//
// `[] gives …` and `[(_, i) ..rest] gives …` record two pairs over one subject
// and only the second says anything about the elements, so whichever was asked
// first answered an open variable — which reads as "nothing has said these are
// Twines" and refuses a `ward` that covers everything. Two Advent of Code
// solutions are written in exactly this shape, which is how it was caught; the
// fix is that one container agrees on one element type as the pairs are
// recorded rather than when they are settled.
func TestAWardOverElementsItTakesApart(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a Twine element", "walk es acc is\n  ward es\n    [] gives acc\n    [(_, i) ..rest] gives walk rest (add acc i)\n\nwalk [(1, 2), (3, 4)] 0", "6"},
		{"a wider Twine", "walk es acc is\n  ward es\n    [] gives acc\n    [(_, i, j) ..rest] gives walk rest (add acc (add i j))\n\nwalk [(1, 2, 3), (4, 5, 6)] 0", "16"},
		{"the empty arm written second", "walk es acc is\n  ward es\n    [(_, i) ..rest] gives walk rest (add acc i)\n    [] gives acc\n\nwalk [(1, 2)] 0", "2"},
		{"a Hold element", "walk es acc is\n  ward es\n    [] gives acc\n    [(Held n) ..rest] gives walk rest (add acc n)\n    [Stilled ..rest] gives walk rest acc\n\nwalk [Held 1, Stilled, Held 2] 0", "3"},

		// Clauses rather than arms, which is the harder half: each clause is
		// checked against a *fresh* parameter type that is tied to the
		// definition's only afterwards, so while the patterns are being checked
		// there is no moment when the two are visibly the same container.
		{"clauses over a Twine element",
			"walk [] acc is acc\nwalk [(_, i) ..rest] acc is walk rest (add acc i)\n\nwalk [(1, 2), (3, 4)] 0", "6"},
		{"clauses over a Hold element",
			"walk [] acc is acc\nwalk [(Held n) ..rest] acc is walk rest (add acc n)\nwalk [Stilled ..rest] acc is walk rest acc\n\nwalk [Held 1, Stilled, Held 2] 0", "3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "arms.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The cost that decided how this compiles: a pattern asks a bounded question,
// so the length test stops as soon as it knows. Counting the whole text on each
// step would make a walk down a line quadratic in its length — this walks a
// line of a hundred thousand characters, which a quadratic version would not
// finish inside the test timeout.
func TestATextWalkIsLinear(t *testing.T) {
	const src = `
run :: Air -> Earth
run t is
  ward t
    [] gives 0
    [_ ..rest] gives inc (run rest)

line is repeat 100000 "x"

run line
`
	got := strings.TrimRight(compileAndRun(t, "walk.weave", src, ""), "\n")
	if got != "100000" {
		t.Errorf("got %q, want %q", got, "100000")
	}
}
