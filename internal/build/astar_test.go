package build_test

import (
	"strings"
	"testing"
)

// `foretell` is `waygate` that has been told which way the goal is, so the first
// thing it has to be is *the same answer*. Every case below is checked against
// the verb it is meant to replace rather than against a number somebody wrote
// down: an A* with a subtly wrong frontier still finds a path, just not the
// cheapest one, and only the comparison catches that.
const astarGrid = `g is Source | pattern

goal is knot (sub (rows g) 1) (sub (cols g) 1)

steps k is
  around4 g k
    | cull (n : eq '#' (cell g n else '#'))
    | bend (n : (1, n))

guess k is add (abs (sub (row goal) (row k))) (abs (sub (col goal) (col k)))
`

func TestAstarAgreesWithRoute(t *testing.T) {
	grids := []struct{ name, in string }{
		{"open", ".....\n.....\n.....\n.....\n.....\n"},
		{"a wall to go round", ".....\n.###.\n.....\n.###.\n.....\n"},
		{"a corridor", "....#\n###.#\n....#\n.####\n.....\n"},
		{"one cell", ".\n"},
		{"a long thin world", "..........\n.########.\n..........\n"},
	}
	for _, g := range grids {
		t.Run(g.name, func(t *testing.T) {
			const both = astarGrid + `
[ foretell steps guess (knot 0 0) (eq goal) else (0, []) | (former)
, waygate steps (knot 0 0) (eq goal) else [] | len | dec
, skim steps (knot 0 0) | get _ goal else (neg 1)
] | bend air | join " "
`
			out := strings.Fields(strings.TrimRight(compileAndRun(t, "foretell.weave", both, g.in), "\n"))
			if len(out) != 3 {
				t.Fatalf("expected three answers, got %q", out)
			}
			if out[0] != out[1] || out[0] != out[2] {
				t.Errorf("foretell %s, waygate %s, skim %s — they must agree", out[0], out[1], out[2])
			}
		})
	}
}

// The path it hands back has to be a path: it starts where it was told to,
// ends at the goal, and every step is one the step function offered. The cost
// has to be the length of it, since every edge here costs one.
func TestAstarHandsBackAWalkablePath(t *testing.T) {
	const src = astarGrid + `
answer is foretell steps guess (knot 0 0) (eq goal) else (0, [])

path is answer | (latter)

walkable is
  path
    | pairs
    | all ((a, b) : has b (around4 g a))

[ air walkable
, air (eq (knot 0 0) (first path else goal))
, air (eq goal (last path else (knot 0 0)))
, air (eq (answer | (former)) (dec (len path)))
] | join " "
`
	got := strings.TrimRight(compileAndRun(t, "walk.weave", src, ".....\n.###.\n.....\n.###.\n.....\n"), "\n")
	if got != "Light Light Light Light" {
		t.Errorf("got %q, want four Lights: walkable, starts right, ends right, cost is the length", got)
	}
}

// A goal nothing can reach is Stilled, not a wrong answer, and a goal that is
// already where you stand costs nothing.
func TestAstarEdges(t *testing.T) {
	cases := []struct{ name, src, in, want string }{
		{"no way through", astarGrid + "\nholds (foretell steps guess (knot 0 0) (eq goal))\n",
			"...\n###\n...\n", "Shadow"},
		{"already there", "g is Source | pattern\n" +
			"steps k is around4 g k | bend (n : (1, n))\n" +
			"foretell steps (k : 0) (knot 0 0) (eq (knot 0 0)) else (neg 1, []) | (former)\n",
			"..\n..\n", "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "edge.weave", tc.src, tc.in), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The goal is asked about when a node is settled, not when it is first seen,
// and the way kept to each node is the cheapest one. waygate used to stop at
// first sight: from 0, a road straight to 9 costing 10 and one through 1
// costing 2 answered the straight road. And the goal is a test, so any of
// several places will do.
func TestWaygateFindsTheCheapestPath(t *testing.T) {
	const src = `roads 0 is [(10, 9), (1, 1)]
roads 1 is [(1, 9)]
roads _ is []
[ waygate roads 0 (eq 9) else [] | air
, foretell roads (n : 0) 0 (eq 9) else (0, []) | air
, waygate roads 0 (n : gt 5 n) else [] | air
]
`
	got := strings.TrimRight(compileAndRun(t, "cheap.weave", src, ""), "\n")
	want := "[0 1 9]\n(2, [0 1 9])\n[0 1 9]"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
