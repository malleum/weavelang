package build_test

import (
	"strings"
	"testing"
)

// `spread` is breadth first search on a grid itself: a grid of distances, -1
// where the walk cannot go. The walk is asked of each road's two cells, which
// is what a puzzle that says "you may climb at most one" needs.
func TestSpreadMeasuresTheGrid(t *testing.T) {
	const maze = `maze is pattern "S.#\n.##\n..."

`
	cases := []struct{ name, src, want string }{
		{
			"distances round a wall, -1 behind it",
			maze + `spread (a b : neq '#' b) maze (knot 0 0) through cells as air through join " "`,
			"0 1 -1 1 -1 -1 2 3 4",
		},
		{
			"the walk sees both cells",
			`h is weft 0 [[0, 1, 2], [5, 4, 3]]

spread (a b : lte (add a 1) b) h (knot 0 0) through cells as air through join " "`,
			"0 1 2 5 4 3",
		},
		{
			"a start off the grid reaches nothing",
			maze + `spread (a b : Light) maze (knot 9 9) through cells through sift (gte 0) through len`,
			"0",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "spread.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The searches keep a coordinate key — a Knot, a Twine of two or three Earths,
// an Earth — in a dense box instead of a hashed table, and fall back to the
// table when the keys are too far apart for the box. Either way the answer is
// the one the hashed table gives; these walk both sides of the line.
func TestSearchesOverCoordinatesAnswerTheSame(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{
			"three dimensions",
			`step (x, y, z) is [(add x 1, y, z), (x, add y 1, z), (x, y, add z 1)] through sift ((a, b, c) : gte (add a (add b c)) 12)

len (reach step (0, 0, 0))`,
			"455",
		},
		{
			"Earths too far apart for a box",
			`len (reach (n : pick (gt n 5000000000) [(add n 1000003)] []) 1)`,
			"5001",
		},
		{
			"a pair that spreads along one side only",
			`pp is reach ((i, v) : pick (gt i 3000) [(add i 1, mul v 7919 through mod _ 100000007)] []) (0, 1)

len pp`,
			"3001",
		},
		{
			"negative coordinates grow the box down",
			`len (reach (k : [(knot (sub (row k) 1) (sub (col k) 2))] through sift (n : gt (neg 60) (row n))) (knot 0 0))`,
			"60",
		},
		{
			"costs that go down leave the buckets for the heap",
			`skim (n : pick (gt n 5) [(sub 0 3, add n 1), (2, add n 2)] []) 0 through get _ 6 else 0`,
			"-10",
		},
		{
			"unit costs in buckets",
			`d is skim (k : around4 (warp (a : 0) 40 40) k as (n : (pick (eq 0 (mod (row n) 3)) 3 1, n))) (knot 0 0)

get d (knot 39 39) else 0`,
			"104",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "coords.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
