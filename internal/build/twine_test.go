package build_test

import (
	"strings"
	"testing"
)

// A Twine keeps its elements after its header rather than behind a pointer,
// and packs them when both are Earths. See the layout note in weave.h.
//
// It was a header and an array: two allocations and 64 bytes for a pair. Inline
// it is one allocation of 48, and packed it is 32. These are what say the two
// forms are the same value — every case is run against a Twine that packs and
// the same shape that cannot, because a verb that reads the wrong layout gives
// a different answer here or reads past the object.
func TestTwinesAnswerTheSameEitherWay(t *testing.T) {
	// `p` is a pair that packs (two Earths) and `q` one that cannot.
	packings := []struct{ name, p, q string }{
		{"packed", `(1, 2)`, `(3, 4)`},
		{"boxed", `(1, "b")`, `(3, "d")`},
	}
	cases := []struct{ name, expr, want, wantBoxed string }{
		{"rendered", `air p`, `(1, 2)`, `(1, "b")`},
		{"first half", `[p] | bend (former) | air`, `[1]`, `[1]`},
		{"second half", `[p] | bend (latter) | air`, `[2]`, `["b"]`},
		{"destructured", `ward p ((a, _) gives air a)`, `1`, `1`},
		{"equality with itself", `eq p p`, "Light", "Light"},
		{"equality with a twin", `eq p p`, "Light", "Light"},
		{"difference", `neq p q`, "Light", "Light"},
		{"ordering", `lt q p`, "Light", "Light"},
		{"as a Web key", `get (web [(p, 7)]) p | otherwise 0`, "7", "7"},
		{"a Web key that misses", `get (web [(p, 7)]) q | otherwise 0`, "0", "0"},
		{"as a Circle member", `member (circle [p, q]) q`, "Light", "Light"},
		{"in a Thread, rendered", `air [p, q]`, `[(1, 2) (3, 4)]`, `[(1, "b") (3, "d")]`},
		{"sorted", `air (sort [q, p])`, `[(1, 2) (3, 4)]`, `[(1, "b") (3, "d")]`},
		{"uniq", `len (uniq [p, p, q])`, "2", "2"},
		{"idx", `air (idx q [p, q])`, "Held 1", "Held 1"},
	}
	for _, tc := range cases {
		for _, pk := range packings {
			t.Run(tc.name+"/"+pk.name, func(t *testing.T) {
				want := tc.want
				if pk.name == "boxed" {
					want = tc.wantBoxed
				}
				src := "p is " + pk.p + "\nq is " + pk.q + "\n" + tc.expr + "\n"
				got := strings.TrimRight(compileAndRun(t, "twine.weave", src, ""), "\n")
				if got != want {
					t.Errorf("got %q, want %q", got, want)
				}
			})
		}
	}
}

// Widths other than two, and the verbs that build them. A pair is nearly every
// Twine there is, so the wider ones are where a layout change goes unnoticed.
func TestTwinesAtEveryWidth(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a three that packs", `air (1, 2, 3)`, "(1, 2, 3)"},
		{"a three that cannot", `air (1, "b", 3)`, `(1, "b", 3)`},
		{"a four that packs", `air (1, 2, 3, 4)`, "(1, 2, 3, 4)"},
		{"a mixed three, second half", `ward (1, "b", 3) ((_, x, _) gives x)`, "b"},
		// `add fore (mul mid aft)` is refused — the inner brackets claim the
		// inner words — so a three is taken apart with a pattern instead.
		{"the hole words on a three", `[(1, 2, 3)] | bend ((a, b, c) : add a (add b c)) | sum`, "6"},
		{"one hole word on a three", `[(1, 2, 3)] | bend (fore) | sum`, "1"},
		{"a three sorted", `air (sort [(2, 1, 1), (1, 1, 1)])`, "[(1, 1, 1) (2, 1, 1)]"},
		{"a three as a Web key", `get (web [((1, 2, 3), 9)]) (1, 2, 3) | otherwise 0`, "9"},

		// `dupe` answers a Twine of three, built by the fused loop rather than
		// by the Twine constructor.
		{"dupe's answer", `air ([1, 2, 1] | dupe)`, "Held (2, 0, 1)"},
		// `sever` and `pop` answer pairs whose halves are not Earths.
		{"sever's answer", `air (sever 1 [1, 2, 3])`, "([1], [2 3])"},
		{"pop's answer", `air (pop (taveren [3, 1]) | otherwise (0, taveren []) | former)`, "1"},

		// Nested, which is where an inline layout could confuse one object for
		// the one after it.
		{"a Twine of Twines", `air ((1, 2), (3, 4))`, "((1, 2), (3, 4))"},
		{"a Twine holding a Thread", `air ([1, 2], 3)`, "([1 2], 3)"},
		{"a packed Twine inside a boxed one", `air (("x", (1, 2)))`, `("x", (1, 2))`},
		{"read back out of a nest",
			`ward ((1, 2), (3, 4)) (((_, b), (c, _)) gives air (add b c))`, "5"},

		// Many of them at once, which is what catches an object sized wrongly:
		// the next allocation lands on top of the last one's elements.
		{"a thousand pairs", `span 1 1000 | bend (n : (n, mul n 2)) | bend ((a, b) : sub b a) | sum`, "500500"},
		{"a thousand mixed pairs", `span 1 1000 | bend (n : (n, air n)) | bend ((a, _) : a) | sum`, "500500"},
		{"a thousand threes", `span 1 1000 | bend (n : (n, n, n)) | bend ((a, b, c) : add a (add b c)) | sum`, "1501500"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "widths.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
