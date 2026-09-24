package build_test

import (
	"strings"
	"testing"
)

// `turns` is the sparse half of `spin` and `mirror`: the eight ways a shape of
// Knots can be set down, each anchored, with the repeats dropped.
//
// The counts below are the whole specification. A shape with no symmetry has
// eight orientations, one symmetric under a reflection has four, and the square
// has one — so the test that matters is not what the Knots are but how many
// distinct shapes come back, because that is what says the anchoring and the
// deduplication agree with each other.
func TestTurns(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a square is the same however it is set down",
			`len (turns [knot 0 0, knot 0 1, knot 1 0, knot 1 1])`, "1"},
		{"a bar lies two ways",
			`len (turns [knot 0 0, knot 0 1, knot 0 2])`, "2"},
		{"an L-tromino, four",
			`len (turns [knot 0 0, knot 1 0, knot 1 1])`, "4"},
		{"a T-tetromino is its own mirror, so four",
			`len (turns [knot 0 0, knot 0 1, knot 0 2, knot 1 1])`, "4"},
		{"an L-tetromino is not, so eight",
			`len (turns [knot 0 0, knot 1 0, knot 2 0, knot 2 1])`, "8"},
		{"one cell",
			`len (turns [(knot 3 4)])`, "1"},
		{"no cells is still one shape",
			`len (turns [])`, "1"},

		// Anchored on the first cell in reading order rather than on the
		// bounding box, which is what makes a placement a single offset — and
		// which is why a cell left of the anchor comes back negative.
		{"the anchor is the first cell in reading order",
			`air (first (turns [(knot 5 6)]) else [])`, "[(knot 0 0)]"},
		{"a cell left of the anchor has a negative column",
			`air (first (turns [knot 0 1, knot 1 0, knot 1 1]) else [])`,
			"[(knot 0 0) (knot 1 -1) (knot 1 0)]"},
		{"every orientation is anchored",
			`turns [knot 0 0, knot 1 0, knot 2 0, knot 2 1]
  | all (o : eq (Held (knot 0 0)) (first o))`, "Light"},
		{"every orientation keeps the cell count",
			`turns [knot 0 0, knot 1 0, knot 2 0, knot 2 1] | all (o : eq 4 (len o))`,
			"Light"},

		// Two shapes are the same shape exactly when their `turns` share a
		// member, which is the property a jigsaw or a tiling puzzle asks for.
		{"a shape is one of its own turns",
			`s is [knot 0 0, knot 1 0, knot 1 1]

turns s | has (first (turns s) else [])`, "Light"},
		{"a turned shape has the same turns",
			`eq (turns [knot 0 0, knot 1 0, knot 1 1] | len)
  (turns [knot 0 0, knot 0 1, knot 1 1] | len)`, "Light"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "turns.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// `cleave` cuts a Thread into runs headed by the elements a test accepts, which
// is `blocks` for an input whose sections are announced rather than separated.
//
// The case that decides the design is the last one: what happens to elements
// before the first head. They are a run of their own, because the alternative
// drops them, and a verb that silently drops input is how a program answers
// wrongly with nothing to show for it.
func TestCleave(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"runs headed by what the test accepts",
			`air (cleave (ends ":") ["a:", "1", "2", "b:", "3", "c:"])`,
			`[["a:" "1" "2"] ["b:" "3"] ["c:"]]`},
		{"what comes before the first head is a run of its own",
			`air (cleave (ends ":") ["x", "y", "a:", "1"])`,
			`[["x" "y"] ["a:" "1"]]`},
		{"nothing accepted is one run of everything",
			`air (cleave (ends ":") ["x", "y"])`, `[["x" "y"]]`},
		{"everything accepted is a run apiece",
			`air (cleave (ends ":") ["a:", "b:"])`, `[["a:"] ["b:"]]`},
		{"nothing at all",
			`air (cleave (ends ":") [])`, "[]"},
		{"one element, accepted",
			`air (cleave (ends ":") ["a:"])`, `[["a:"]]`},
		{"one element, not",
			`air (cleave (ends ":") ["a"])`, `[["a"]]`},
		{"over Earths",
			`air (cleave (gt 0) [1, neg 1, neg 2, 3, neg 3])`, "[[1 -1 -2] [3 -3]]"},

		// Nothing is dropped and nothing is added: laying the runs end to end
		// gives back what went in, whatever the test says.
		{"the runs put back together are the Thread",
			`xs is [1, neg 1, neg 2, 3, neg 3, 4]

eq xs (cleave (gt 0) xs | unravel)`, "Light"},
		{"true of a Thread with a leading run too",
			`xs is [neg 9, 1, neg 1, 3]

eq xs (cleave (gt 0) xs | unravel)`, "Light"},

		// `blocks` is this shape for text; `cleave` is it for a Thread, and the
		// count is the thing a program reads off it.
		{"how many sections",
			`len (cleave (ends ":") ["a:", "1", "b:", "2", "3"])`, "2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "cleave.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
