package build_test

import (
	"strings"
	"testing"
)

// A Thread of Earths is stored eight bytes to the element rather than sixteen,
// with the tag they all share held once in the header. See the layout note in
// internal/rt/csrc/weave.h.
//
// The layout is meant to be invisible, and these are what say so: every verb
// that reaches past one element at a time, run against a Thread that is packed
// and against the same Thread written out as a literal, which is not. A verb
// that forgets — that indexes the array itself, or hands a window back without
// saying whose storage it is — gives a different answer here, or crashes.

// packing names the two ways of getting the same Thread. `earths` builds a
// packed one; a literal is an array of Values, as everything that is not all
// one immediate Power has to be.
var packings = []struct{ name, three, five string }{
	{"packed", `earths "1 2 3"`, `earths "5 3 1 4 2"`},
	{"boxed", `[1, 2, 3]`, `[5, 3, 1, 4, 2]`},
}

func TestPackedThreadsAnswerLikeOrdinaryOnes(t *testing.T) {
	// Each case is an expression in `xs`, a Thread of three, and `ys`, a Thread
	// of five in no order.
	cases := []struct{ name, expr, want string }{
		{"nth", `nth 1 xs | otherwise 0`, "2"},
		{"len", `len xs`, "3"},
		{"sum", `sum xs`, "6"},
		{"unwind", `air (unwind xs)`, "[3 2 1]"},
		{"unwind of a window", `air (unwind (drop 1 xs))`, "[3 2]"},
		{"sort", `air (sort ys)`, "[1 2 3 4 5]"},
		{"sortby", `air (sortby (x : neg x) ys)`, "[5 4 3 2 1]"},
		{"top", `air (top 2 ys)`, "[5 4]"},
		{"bot", `air (bot 2 ys)`, "[1 2]"},
		{"take", `air (take 2 xs)`, "[1 2]"},
		{"drop", `air (drop 1 xs)`, "[2 3]"},
		{"take past the end", `air (take 99 xs)`, "[1 2 3]"},
		{"sever", `sever 1 xs`, "([1], [2 3])"},
		{"weld", `air (weld xs xs)`, "[1 2 3 1 2 3]"},
		{"weld a window", `air (weld (take 1 xs) (drop 2 xs))`, "[3 1]"},
		{"mend", `air (mend 1 9 xs)`, "[1 9 3]"},
		{"wind", `air (wind (neg 1) 9 xs)`, "[1 2 9]"},
		{"turn", `air (turn 1 xs)`, "[2 3 1]"},
		{"wrap", `wrap (neg 1) xs | otherwise 0`, "3"},
		{"repeat", `air (repeat 2 xs)`, "[1 2 3 1 2 3]"},
		{"chunk", `air (chunk 2 xs)`, "[[1 2] [3]]"},
		{"windows", `air (windows 2 xs)`, "[[1 2] [2 3]]"},
		{"unravel", `air (unravel [xs, xs])`, "[1 2 3 1 2 3]"},
		{"pivot", `air (pivot [xs, xs])`, "[[1 1] [2 2] [3 3]]"},
		{"plait", `air (plait xs xs)`, "[1 1 2 2 3 3]"},
		{"strands", `air (strands (x : gt 1 x) xs)`, "[[1] [2 3]]"},
		{"uniq", `air (uniq (weld xs xs))`, "[1 2 3]"},
		{"takewhile", `air (xs | takewhile (x : lt 3 x))`, "[1 2]"},
		{"dropwhile", `air (xs | dropwhile (x : lt 3 x))`, "[3]"},
		{"bond", `air (bond xs xs | bend ((a, b) : add a b))`, "[2 4 6]"},
		{"equality", `eq xs [1, 2, 3]`, "Light"},
		{"ordering", `lt ys xs`, "Light"},
		{"as a Web key", `get (web [(xs, 7)]) xs | otherwise 0`, "7"},
		{"as a Circle member", `member (circle [xs]) xs`, "Light"},
		{"rendered", `air xs`, "[1 2 3]"},
		{"joined", `xs | bend air | join ","`, "1,2,3"},
		// A packed Thread that is asked for a Text has to stop being packed,
		// and everything above still has to work on it afterwards.
		{"unpacked then read", `sum (mend 1 9 xs)`, "13"},

		// The verbs that now *build* a packed Thread rather than only reading
		// one. Each is chained into something else, because a verb that hands
		// back a packed Thread it has described wrongly does not fail where it
		// is written — it fails in whatever reads it next.
		{"sorted then summed", `sum (sort ys)`, "15"},
		{"sorted then windowed", `air (drop 3 (sort ys))`, "[4 5]"},
		{"sorted twice", `air (sort (sort ys))`, "[1 2 3 4 5]"},
		{"sortby then read", `nth 0 (sortby (x : neg x) ys) | otherwise 0`, "5"},
		{"sortby then welded", `air (weld (sortby (x : x) ys) xs)`, "[1 2 3 1 2 3 4 5]"},
		{"unravelled then sorted", `air (sort (unravel [ys, xs]))`, "[1 1 2 2 3 3 4 5]"},
		{"unravelled then windowed", `air (take 2 (unravel [xs, xs]))`, "[1 2]"},
		{"uniq then summed", `sum (uniq (weld ys ys))`, "15"},
		{"plaited then read", `nth 3 (plait xs xs) | otherwise 0`, "2"},
		{"pivoted then summed", `sum (unravel (pivot [xs, xs]))`, "12"},
		{"a pivoted row welded", `air (weld (nth 0 (pivot [xs, xs]) | otherwise []) xs)`, "[1 2 3 1 1]"},
	}
	for _, tc := range cases {
		for _, p := range packings {
			t.Run(tc.name+"/"+p.name, func(t *testing.T) {
				src := "xs is " + p.three + "\nys is " + p.five + "\n" + tc.expr + "\n"
				got := strings.TrimRight(compileAndRun(t, "packed.weave", src, ""), "\n")
				if got != tc.want {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		}
	}
}

// A fused chain whose result is a Thread of Earths collects payloads rather
// than Values, so this is the other producer of a packed Thread — and the one
// that has to agree with the unfused verbs it replaces.
func TestFusedCollectPacksEarths(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"bend over a span", "span 1 5 | bend (x : mul x x) | air\n", "[1 4 9 16 25]"},
		{"sifted", "span 1 9 | sift (x : eq 0 (mod x 3)) | air\n", "[3 6 9]"},
		{"a window of one", "span 1 5 | bend (x : mul x 2) | drop 3 | air\n", "[8 10]"},
		{"welded to itself", "xs is span 1 3 | bend (x : add x 1)\nweld xs xs | air\n", "[2 3 4 2 3 4]"},
		{"sorted", "span 1 5 | bend (x : mod (mul x 7) 5) | sort | air\n", "[0 1 2 3 4]"},
		{"an empty result", "span 1 5 | sift (x : gt 99 x) | len | air\n", "0"},
		// A `flow` has no length to size against, so its buffer doubles: the
		// packed one has to regrow the same way.
		{"a growing buffer", "flow (x : add x 3) 0 | take 40 | sum | air\n", "2340"},
		// An odd number of elements does not end on the sixteen-byte boundary
		// the allocator rounds to, which is the one thing a buffer of payloads
		// has to get right that a buffer of Values does not.
		{"an odd length", "span 1 7 | bend (x : mul x 2) | sever 3 | air\n", "([2 4 6], [8 10 12 14])"},
		{"an odd length reversed", "span 1 5 | bend (x : mul x 2) | unwind | air\n", "[10 8 6 4 2]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "collect.weave", tc.src, ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The verbs that build a packed Thread, at lengths that straddle the place the
// layout is fragile.
//
// A payload is eight bytes and the allocator rounds to sixteen, so an odd
// number of them does not end on a boundary the allocator knows about. Getting
// that wrong does not fail where the Thread is built: it hands out a block
// sitting on top of the elements, and the program goes wrong somewhere else
// entirely. That is how the first version of the packed layout failed, so the
// lengths here are deliberate — odd, even, one, and none.
func TestPackedBuildersAtAwkwardLengths(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// `sort` allocates its own payload array rather than growing one.
		{"sort of an odd length", `span 1 7 | unwind | sort | sum`, "28"},
		{"sort of an even length", `span 1 8 | unwind | sort | sum`, "36"},
		{"sort of one", `span 1 1 | sort | sum`, "1"},
		{"sort of none", `span 1 0 | sort | len`, "0"},
		// Sorting and then allocating again is what catches a block handed out
		// on top of live elements.
		{"sort then allocate over it",
			`a is span 1 101 | unwind | sort` + "\n" + `b is span 1 101 | bend (x : mul x 3)` + "\n" + `add (sum a) (sum b)`,
			"20604"},

		// `sortby` reserves exactly its length.
		{"sortby of an odd length", `span 1 9 | sortby neg | first | otherwise 0`, "9"},
		{"sortby then allocate over it",
			`a is span 1 51 | sortby neg` + "\n" + `b is span 1 51 | bend (x : mul x 2)` + "\n" + `add (sum a) (sum b)`,
			"3978"},

		// `unravel` reserves the total it works out from the headers.
		{"unravel to an odd length", `air (unravel [[1, 2, 3], [4, 5, 6], [7]])`, "[1 2 3 4 5 6 7]"},
		{"unravel of empties", `air (unravel [[], [1], []])`, "[1]"},
		{"unravel of nothing at all", `len (unravel [])`, "0"},
		{"unravel then allocate over it",
			`a is unravel [span 1 33, span 1 33]` + "\n" + `b is span 1 66 | bend (x : mul x 5)` + "\n" + `add (sum a) (sum b)`,
			"12177"},

		// `uniq` and `plait` grow by doubling, which is always even.
		{"uniq to an odd length", `uniq [1, 2, 3, 1, 2] | len`, "3"},
		{"plait to an odd length", `air (plait [1, 2, 3] [4, 5])`, "[1 4 2 5]"},

		// The buffer starts hoping for Earths and widens on anything else. Over
		// a typed Thread every element carries the same tag, so this fires on
		// the first element or never — but it has to fire correctly.
		{"unravel of texts", `unravel [["a", "b"], ["c"]] | join ","`, "a,b,c"},
		{"unravel of Threads", `air (unravel [[[1]], [[2]]])`, "[[1] [2]]"},
		{"uniq of texts", `uniq ["a", "b", "a"] | join ","`, "a,b"},
		{"plait of texts", `plait ["a", "b"] ["c", "d"] | join ""`, "acbd"},
		{"sortby over texts", `sortby len ["ccc", "a", "bb"] | join ","`, "a,bb,ccc"},
		{"uniq of Waters", `uniq [1.5, 1.5, 2.5] | len`, "2"},
		{"unravel of Holds", `air (unravel [[(Held 1)], [Stilled]])`, "[(Held 1) Stilled]"},
		{"unravel of Twines", `air (unravel [[(1, 2)], [(3, 4)]])`, "[(1, 2) (3, 4)]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "awkward.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// `copies n 0` is how a program makes an array to count into, and `mend` is
// how it writes one: a Thread of Earths made the first way is packed, and the
// copy the second makes of a packed Thread is packed too. Neither may show.
// The answers here were the same when both built an array of Values.
func TestCopiesAndMendKeepEarthsPackedInvisibly(t *testing.T) {
	const src = `xs is copies 3 7

ys is mend 1 9 xs

[ air (len (copies 0 7))
, air (copies 1 7)
, air [xs, ys]
, air (mend 5 9 xs)
, air (mend (neg 1) 9 xs)
, air (mend 0 9 (drop 1 xs))
, air (xs through mend 0 1 through mend 2 3 through sort through unwind)
, air (weld (copies 2 1) (copies 3 2))
, air (copies 4 0 through windows 2)
, copies 3 "a" through join ""
, air (copies 2 1.5 through mend 0 2.5)
, air (copies 2 [1] through mend 1 [2 3])
, air (sum (copies 5 (neg 3)))
]
  through join "\n"
`
	const want = `0
[7]
[[7 7 7] [7 9 7]]
[7 7 7]
[7 7 7]
[9 7]
[7 3 1]
[2 2 2 1 1]
[[0 0] [0 0] [0 0]]
aaa
[2.5 1.5]
[[1] [2 3]]
-15`
	if got := strings.TrimRight(compileAndRun(t, "copies.weave", src, ""), "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Two million Earths made by `copies` and written through by a loop: 16 MB
// packed, and the same again for the copy the loop's first `mend` makes. As
// arrays of Values each was twice that, and the 48 MB ceiling was passed
// before the loop began.
func TestAnArrayMadeByCopiesIsEightBytesAnElement(t *testing.T) {
	const src = `fill i n xs where eq i n is xs
fill i n xs is fill (inc i) n (mend i i xs)

fill 0 2000000 (copies 2000000 0) through sum
`
	got, ok := runCapped(t, "fill.weave", src, "", 48)
	if !ok {
		t.Fatalf("went over 48 MB: %s", got)
	}
	if got != "1999999000000" {
		t.Errorf("got %q", got)
	}
}
