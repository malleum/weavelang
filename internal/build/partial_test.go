package build_test

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// A lambda whose Thread pattern cannot cover everything it might be handed
// answers a `Hold` rather than crashing: `Held` what the body made, `Stilled`
// when the pattern did not match.
//
// The line is drawn at what the compiler can *name*. A Thread pattern misses
// `[]`, `[_ _ _]` and every width after — an infinite family with nothing
// useful to say about it — and `([a b] gives …)` plainly means "the pairs". A
// constructor pattern misses something with a name, so that stays an error.
// Either way nothing reaches the runtime: one answers, the other is refused.
func TestPartialLambdaAnswersAHold(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a match", `f is ([a b] gives add a b)` + "\n\nf [1, 2]\n", "Held 3"},
		{"too many", `f is ([a b] gives add a b)` + "\n\nf [1, 2, 3]\n", "Stilled"},
		{"too few", `f is ([a b] gives add a b)` + "\n\nf []\n", "Stilled"},
		{"a rest pattern still needs one", `f is ([a ..rest] gives a)` + "\n\nf []\n", "Stilled"},
		{"a rest pattern with one", `f is ([a ..rest] gives a)` + "\n\nf [7]\n", "Held 7"},

		// The verbs that were already waiting for this shape.
		{"glean keeps what matched",
			"[[1, 2], [3], [4, 5], []] | glean ([a b] gives add a b) | air\n", "[3 9]"},
		{"bend hands back the Holds",
			"[[1, 2], [3]] | bend ([a b] gives add a b) | air\n", "[(Held 3) Stilled]"},
		{"heal is the other way to say glean",
			"[[1, 2], [3], [4, 5]] | bend ([a b] gives add a b) | heal | air\n", "[3 9]"},

		// Two parameters: every test has to pass before any of the body runs,
		// which is the thing a loop cannot do by returning early.
		{"two patterns, both matching",
			"meld ([a b] [c d] gives add (add a b) (add c d)) [[1, 2]] [[10, 20]] | air\n",
			"[(Held 33)]"},
		{"two patterns, the second missing",
			"meld ([a b] [c d] gives add (add a b) (add c d)) [[1, 2]] [[10]] | air\n",
			"[Stilled]"},

		// A lambda that cannot miss is untouched: no Hold, no wrapping.
		{"a total lambda is unchanged", "[1 2 3] | bend (x : mul x x) | sum\n", "14"},
		{"a Twine pattern cannot miss", "[(1, 2)] | bend ((a, b) : add a b) | sum\n", "3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "partial.weave", tc.src, ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The other side of the line: a pattern whose miss has a name is still refused
// where it is written, because "`Stay` is unmatched" is worth saying and
// quietly answering Stilled for it is how a wrong answer travels.
func TestPatternsWithANameAreStillRefused(t *testing.T) {
	const decl = "Move is Spin Earth | Stay\n\n"
	cases := []struct{ name, src, want string }{
		{"a constructor pattern", decl + "f is (Spin n gives n)\n\nf Stay\n", "does not handle every case"},
		{"a literal pattern", "f is (0 gives 1)\n\nf 2\n", "does not handle every case"},
		{"a binding is unchanged", "[a b] is [1, 2]\n\nadd a b\n", "this binding does not handle every case"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bag := diag.New("partial.weave", tc.src)
			if _, err := build.Compile("partial.weave", tc.src, build.Options{}, bag); err == nil {
				t.Fatalf("expected a compile error for:\n%s", tc.src)
			}
			if out := bag.String(); !strings.Contains(out, tc.want) {
				t.Errorf("expected an error mentioning %q, got:\n%s", tc.want, out)
			}
		})
	}
}
