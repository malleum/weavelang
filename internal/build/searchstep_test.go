package build_test

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
)

// Each call a search makes to its step function is a region of its own, and
// the states worth keeping are moved out of it before it is released. Every
// call's region starts at the same address, so a Twine one call builds sits
// exactly where a Twine the previous call built did: an evacuation that still
// remembered where the previous call's states went would hand back one of
// those instead of copying the new one. Here the first call answers a
// thousand states — enough to make the forwarding table grow, and rehash, in
// the middle of an evacuation — and each of those then answers one more. The
// three searches must count every state exactly once.
func TestASearchForgetsWhereTheLastStepsStatesWent(t *testing.T) {
	const src = `step (i, j) where eq 0 j is under 1000 as (k gives (k, 1))
step (i, j) where eq 1 j is [(i, 2)]
step _ is []

roads (i, j) is step (i, j) as (n gives (1, n))

seen is reach step (0, 0)

dist is skim roads (0, 0)

far is foretell roads (_ gives 0) (0, 0) (eq (999, 2)) else (0, []) through former

[len seen, members seen as ((i, j) gives add i j) through sum, len dist, get dist (500, 2) else 0, far]
  as air
  through join " "
`
	got := strings.TrimRight(compileAndRun(t, "forget.weave", src, ""), "\n")
	if want := "2001 1002000 2001 2 2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The searches keep one table of every state they have met — its cheapest
// known cost, where that came from, whether it is settled — where they used to
// keep a map for each. What the maps decided has to come out of the table
// unchanged, and the graph here is the cases where they disagree with a
// simpler rule: two roads to one new state in a single step (the cheaper is
// second), a state reached again more cheaply before it is settled (1, through
// 2, at no cost — a tie, which the older road wins), roads back to the start,
// a road onto itself, a negative cost, and a goal nothing reaches. Every
// answer was taken from the three-map searches.
func TestASearchKeepsItsBooksInOneTable(t *testing.T) {
	const src = `edges is
  [ (0, 1, 5), (0, 1, 2), (0, 2, 2), (1, 3, 4), (2, 3, 4), (2, 1, 0), (3, 0, 1), (3, 4, 0)
  , (1, 4, 9), (4, 5, neg 2), (5, 3, 1), (2, 6, 7), (6, 6, 0), (7, 0, 1)
  ]

roads (u, tag) is
  edges
    through sift ((a, _, _) gives eq u a)
    as ((_, b, w) gives (w, (b, mod b 2)))

next s is roads s as latter

cheapest is skim roads (0, 0) through items

way goal is foretell roads (_ gives 0) (0, 0) (eq (goal, mod goal 2))

[ air cheapest
, air (way 4)
, air (way 6)
, air (way 7)
, air (waygate roads (0, 0) (eq (3, 1)))
, air (reach next (0, 0) through members)
, air (clumps next (under 8 as (v gives (v, mod v 2))))
]
  through join "\n"
`
	const want = `[((0, 0), 0) ((1, 1), 2) ((2, 0), 2) ((3, 1), 6) ((4, 0), 6) ((5, 1), 4) ((6, 0), 9)]
Held (6, [(0, 0) (1, 1) (3, 1) (4, 0)])
Held (9, [(0, 0) (2, 0) (6, 0)])
Stilled
Held [(0, 0) (1, 1) (3, 1)]
[(0, 0) (1, 1) (2, 0) (3, 1) (4, 0) (5, 1) (6, 0)]
[[(0, 0) (1, 1) (2, 0) (3, 1) (4, 0) (6, 0) (5, 1)] [(7, 1)]]`
	for _, o := range []build.Options{{}, {DisableRegions: true}} {
		got := strings.TrimRight(runWith(t, "books.weave", src, "", o), "\n")
		if got != want {
			t.Errorf("regions off %v:\ngot\n%s\nwant\n%s", o.DisableRegions, got, want)
		}
	}
}
