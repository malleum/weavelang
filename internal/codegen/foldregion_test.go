package codegen

import (
	"strings"
	"testing"
)

// A fused fold at the top level lives in `main`, which functionBody cannot
// find — it looks for the shape a lifted Weave function has.
func mainReleases(t *testing.T, src string) bool {
	t.Helper()
	c := generate(t, src)
	i := strings.Index(c, "static int w_program(void) {")
	if i < 0 {
		t.Fatalf("no main in:\n%s", c)
	}
	body := c[i:]
	mark := strings.Contains(body, "w_mark()")
	release := strings.Contains(body, "w_release(")
	if mark != release {
		t.Fatalf("a mark without a release, or the other way about:\n%s", body)
	}
	return mark
}

// A fused fold releases each turn's storage when its accumulator is a Power
// that lives in the Value itself, because then nothing a turn allocates can
// reach the turn after it. What the producer is does not enter into that — an
// element cannot cross the boundary either, except through the accumulator —
// with one exception, which is a producer that carries state of its own from
// one turn to the next. See regions.go.

func TestAFoldOverASpanReleasesItsTurns(t *testing.T) {
	src := `under 100 | braid (acc n : add acc (len [n, n])) 0
`
	if !mainReleases(t, src) {
		t.Error("expected the fold to release its turns")
	}
}

// The case this was widened for: a Thread somebody already built. Its elements
// are pointers into storage older than the mark, which is exactly why a release
// does not touch them — the reasoning that used to rule this out had the sign
// the wrong way round.
func TestAFoldOverAThreadReleasesItsTurns(t *testing.T) {
	src := `xs is under 100 as air

xs | braid (acc w : add acc (len [w, w])) 0
`
	if !mainReleases(t, src) {
		t.Error("expected the fold over a Thread to release its turns")
	}
}

// And the element type does not enter into it either, which is the other half
// of the same widening: a Thread of Threads folded to an Earth is as safe as a
// Thread of Earths.
func TestAFoldOverAThreadOfThreadsReleasesItsTurns(t *testing.T) {
	src := `xs is under 100 as (n : [n, n])

xs | braid (acc row : add acc (len (bond row row))) 0
`
	if !mainReleases(t, src) {
		t.Error("expected the fold over a Thread of Threads to release its turns")
	}
}

// A stage between the producer and the fold is allowed, and this is where most
// of the storage a turn allocates comes from: `xs | bend f | braid …` builds
// whatever `f` makes, once a turn, and nothing else can reach it afterwards.
func TestAFoldWithAStatelessStageReleasesItsTurns(t *testing.T) {
	for _, stage := range []string{
		"bend (n : [n, n])",
		"bend (n : [n, n]) | sift (r : gt 0 (len r))",
		"bend (n : [n, n]) | take 5",
		"bend (n : [n, n]) | drop 5",
		"bend (n : [n, n]) | takewhile (r : gt 0 (len r))",
		"bend (n : [n, n]) | dropwhile (r : gt 0 (len r))",
	} {
		t.Run(stage, func(t *testing.T) {
			src := "under 100 | " + stage + " | braid (acc r : add acc (len r)) 0\n"
			if !mainReleases(t, src) {
				t.Error("expected the fold to release its turns")
			}
		})
	}
}

// `scan` is the one stage that does keep something across a turn — its
// accumulator is a Value, built one turn and read the next, which is precisely
// what a release would take back.
func TestAFoldWithAScanDoesNotRelease(t *testing.T) {
	src := `under 100 | scan (acc n : [n, n]) [] | braid (acc r : add acc (len r)) 0
`
	if mainReleases(t, src) {
		t.Error("a scan carries its accumulator across a turn; the fold must not release")
	}
}

// A stage that skips its element, or stops the loop, has to hand the turn's
// storage back on the way out — otherwise a `sift` that declines jumps straight
// past the release at the bottom and that turn is kept for ever.
func TestEveryEarlyExitHandsTheTurnBack(t *testing.T) {
	src := `under 100 | bend (n : [n, n]) | sift (r : gt 0 (len r)) | take 5 | braid (acc r : add acc (len r)) 0
`
	c := generate(t, src)
	marks := strings.Count(c, "w_mark()")
	releases := strings.Count(c, "w_release(")
	if marks != 1 {
		t.Fatalf("expected one mark, got %d", marks)
	}
	// One at the bottom of the turn, one for the `sift` that declines, one for
	// the `take` that stops.
	if releases != 3 {
		t.Errorf("expected three releases — the turn's end and two early exits — got %d:\n%s", releases, c)
	}
}

// The producers that yield pairs read out of something older than the mark and
// carry nothing of their own from one turn to the next, so the fold over them
// hands its turns back too — through the accumulator's evacuation, which copies
// the one value a turn hands on out of the region before it is let go.
func TestPairProducersHandTheirTurnsBack(t *testing.T) {
	cases := []struct{ name, src string }{
		{"enum", `[10, 20, 30] | enum | braid (acc pair : add acc (len [pair, pair])) 0
`},
		{"couples", `[1, 2, 3] | couples | braid (acc pair : add acc (len [pair, pair])) 0
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !mainReleases(t, tc.src) {
				t.Error("a fold over this producer should hand its turns back")
			}
		})
	}
}

// An accumulator that is not immediate is the one value a turn hands on, and
// it would be a pointer into the storage the release takes back. So it is
// evacuated — copied out of the region — before the turns are let go, rather
// than ruling the release out and keeping every turn's garbage.
func TestAFoldWithACollectionAccumulatorEvacuatesIt(t *testing.T) {
	src := `under 100 | braid (acc n : join "" [acc, air n]) ""
`
	c := generate(t, src)
	if !strings.Contains(c, "w_evac(") || !strings.Contains(c, "w_release(") {
		t.Errorf("a fold whose accumulator is a Thread should evacuate it and release:\n%s", c)
	}
}

// The game loops are the one place a Weave function is called from C, so
// nothing that reasons about loops reaches inside them. What can still be said
// is what a turn's *drawing* costs, and the compiler says it: a mark before the
// draw, a release after the render.
func TestAGameLoopReleasesWhatItDrew(t *testing.T) {
	src := `daes daemar

step w k is Woven w

draw w is blank 2 2 (paint '#' Red)

parley step draw 0
`
	if !strings.Contains(generate(t, src), "wg_parley(") {
		t.Fatal("expected the loop to be compiled")
	}
	if !strings.Contains(generate(t, src), "W_LIGHT)") {
		t.Error("expected the loop to be told it may hand back what it drew")
	}
}

// Unless the drawing can reach a `remember` table, which keeps what it is given
// for the rest of the program — the one global a release would be wrong about.
func TestAGameLoopWithARememberedDrawKeepsIt(t *testing.T) {
	src := `daes daemar

remember frame w is blank 2 2 (paint '#' Red)

step w k is Woven w

draw w is frame w

parley step draw 0
`
	if !strings.Contains(generate(t, src), "W_SHADOW)") {
		t.Error("a draw that can reach a memo table must not release")
	}
}

// And `-no-regions` turns it off with everything else.
func TestNoRegionsTurnsOffTheGameRelease(t *testing.T) {
	src := `daes daemar

step w k is Woven w

draw w is blank 2 2 (paint '#' Red)

parley step draw 0
`
	bag, file, info := parseAndCheck(t, src)
	c := Generate(file, info, bag, Options{DisableRegions: true})
	if !strings.Contains(c, "W_SHADOW)") {
		t.Error("-no-regions still released what a turn drew")
	}
}

// A walk over a Pattern reads its cells out of storage older than the mark and
// makes its knots fresh, so it is a producer like a Thread.
func TestAGridWalkReleasesItsTurns(t *testing.T) {
	for _, walk := range []string{"knots", "cells"} {
		t.Run(walk, func(t *testing.T) {
			src := "weft 0 [[1, 2], [3, 4]] | " + walk + " | braid (acc k : add acc (len [k, k])) 0\n"
			if !mainReleases(t, src) {
				t.Error("expected the walk over the grid to release its turns")
			}
		})
	}
}

// The folds with their step written in release as `braid` does: what survives
// a turn is a total, a count or a Spirit, none of which points anywhere.
func TestTheBuiltInFoldsReleaseTheirTurns(t *testing.T) {
	for _, tail := range []string{
		"bend (n : len [n, n]) | sum",
		"bend (n : len [n, n]) | prod",
		"bend (n : [n, n]) | len",
		"count (n : gt 1 (len [n, n]))",
		"any (n : gt 5 (len [n, n]))",
		"all (n : gt 1 (len [n, n]))",
		"none (n : gt 5 (len [n, n]))",
		"bend (n : len [n, n]) | high",
		"bend (n : len [n, n]) | low",
	} {
		t.Run(tail, func(t *testing.T) {
			if !mainReleases(t, "under 100 | "+tail+"\n") {
				t.Error("expected the fold to release its turns")
			}
		})
	}
}

// A total that is not a Power is a pointer, and so is anything collected.
func TestAFoldWhoseAnswerPointsDoesNotRelease(t *testing.T) {
	for _, tail := range []string{
		"bend (n : [n, n])",
		"seek (n : gt 5 n)",
		"bend (n : [n, n]) | high",
	} {
		t.Run(tail, func(t *testing.T) {
			if mainReleases(t, "under 100 | "+tail+"\n") {
				t.Error("this answer points into the turn and must not be released")
			}
		})
	}
}

// A predicate is inside the turn like any stage, so one that fills a
// `remember` table rules the region out.
func TestARememberedPredicateKeepsItsTurns(t *testing.T) {
	src := `remember big n is gt 50 (len [n, n])

under 100 | count big
`
	if mainReleases(t, src) {
		t.Error("a count whose predicate is remembered must not release")
	}
}

// Advent of Code 2015 day 6, asked light by light: the rule is handed in, so
// what it can do is what every caller hands it.
func TestAFunctionHandedInToAFusedFoldReleases(t *testing.T) {
	src := `on _ is 1
off _ is 0

total :: (Knot -> Earth) -> Earth
total rule is weft 0 [[1, 2], [3, 4]] | knots | bend (k : rule k) | sum

[total on, total off]
`
	body := functionBody(t, generate(t, src), "wu_total")
	if !strings.Contains(body, "w_mark()") || !strings.Contains(body, "w_release(") {
		t.Errorf("expected the fold in total to release its turns:\n%s", body)
	}

	remembered := `remember on _ is 1
off _ is 0

total :: (Knot -> Earth) -> Earth
total rule is weft 0 [[1, 2], [3, 4]] | knots | bend (k : rule k) | sum

[total on, total off]
`
	body = functionBody(t, generate(t, remembered), "wu_total")
	if strings.Contains(body, "w_mark()") {
		t.Errorf("a remembered function is handed in, so the fold must keep its turns:\n%s", body)
	}
}

// A top-level value first reached from a stage is built before the region
// opens, not by the first turn that mentions it.
func TestAStageForcesTheValuesItReachesFirst(t *testing.T) {
	src := `table is under 10 as (n : [n, n])

under 100 | bend (n : len table) | sum
`
	c := generate(t, src)
	i := strings.Index(c, "static int w_program(void) {")
	body := c[i:]
	mark := strings.Index(body, "w_mark()")
	if mark < 0 {
		t.Fatalf("expected a region:\n%s", body)
	}
	if !strings.Contains(body[:mark], "wu_table();") {
		t.Errorf("expected table to be built before the mark:\n%s", body)
	}
}

// A search calls the program's step once per state, and each call is a region
// when nothing the step reaches stores into a global. With a `remember` in
// reach it keeps the ordinary call, since the table outlives every region.
func TestASearchCallsItsStepInRegions(t *testing.T) {
	plain := "roads n is [(1, inc n)] | sift ((c, m) : lt 50 m)\n\nskim roads 0 | len\n"
	if c := generate(t, plain); !strings.Contains(c, "wp_skim_r(") {
		t.Errorf("expected the region form of skim:\n%s", c)
	}
	memo := "remember roads n is [(1, inc n)] | sift ((c, m) : lt 50 m)\n\nskim roads 0 | len\n"
	if c := generate(t, memo); strings.Contains(c, "wp_skim_r(") {
		t.Errorf("a remembered step must not run in regions:\n%s", c)
	}
	// And the values it reaches are built before the search, not inside it.
	forced := "limit is 50\n\nroads n is [(1, inc n)] | sift ((c, m) : lt limit m)\n\nskim roads 0 | len\n"
	c := generate(t, forced)
	i, j := strings.Index(c, "(void)wu_limit();"), strings.Index(c, "wp_skim_r(")
	if i < 0 || j < 0 || i > j {
		t.Errorf("expected limit to be built before the search:\n%s", c)
	}
}
