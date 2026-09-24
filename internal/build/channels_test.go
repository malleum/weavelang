package build_test

import (
	"strings"
	"testing"
)

// A body's `channel` bindings see each other, so a set of local functions that
// call each other can be local. What that is worth is in the last case: four
// mutually recursive functions over a grid, closing over the grid's size once
// rather than taking it as two more parameters apiece.
//
// The code generator makes every closure in a set empty first and fills the
// environments afterwards, which is recursiveBind's trick for one binding done
// once for the whole set — so what these check is that the knot actually ties at
// runtime, not just that the checker allows it.
func TestChannelsSeeEachOther(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a call that reads downwards", `f n is
  channel a m is b m
  channel b m is mul 2 m
  a n

air (f 21)`, "42"},

		{"two that call each other", `parity n is
  channel even m is ward m (0 gives "even") (_ gives odd (sub m 1))
  channel odd m is ward m (0 gives "odd") (_ gives even (sub m 1))
  even n

[0, 1, 2, 3, 7] as parity through join " "`, "even odd even odd odd"},

		{"three in a cycle", `f n is
  channel a m is ward m (0 gives "a") (_ gives b (sub m 1))
  channel b m is ward m (0 gives "b") (_ gives c (sub m 1))
  channel c m is ward m (0 gives "c") (_ gives a (sub m 1))
  a n

[0, 1, 2, 3, 4] as f through join " "`, "a b c a b"},

		// The set closes over the body around it, which is the thing that was
		// impossible: `limit` is bound once and both members see it. The walk
		// steps across by `w` and down by `h` in turn from 0 — 3, 7, 10, 14 —
		// and stops at the first step past `limit`.
		{"closing over the body", `walk w h is
  weave limit is mul w h
  channel down d is ward (lt limit d) (Light gives across (add d w)) (Shadow gives d)
  channel across d is ward (lt limit d) (Light gives down (add d h)) (Shadow gives d)
  down 0

air (walk 3 4)`, "14"},

		// A channel written between two members of a set is not in it, and is
		// still compiled where it stands.
		{"an unrelated channel between two members", `f n is
  channel a m is c m
  channel spare m is mul 10 m
  channel c m is add 1 m
  add (a n) (spare n)

air (f 4)`, "45"},

		// Deep recursion through the knot, to be sure the closures are the real
		// thing and not one call's worth of luck.
		{"a long bounce", `count n is
  channel down m is ward m (0 gives 0) (_ gives add 1 (up (sub m 1)))
  channel up m is ward m (0 gives 0) (_ gives add 1 (down (sub m 1)))
  down n

air (count 2000)`, "2000"},

		// A set whose members take different types, so the closures are not
		// interchangeable and each has to have found its own.
		{"members of different types", `f n is
  channel label m is join "" ["<", size m, ">"]
  channel size m is air (add n m)
  label 5

f 4`, "<9>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "channels.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
