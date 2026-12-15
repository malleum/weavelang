package build_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// A loop that allocates every turn used to grow for as long as it ran, because
// nothing gave a turn's storage back and the arena does not collect. A
// self-tail-recursive loop whose parameters are all immediate Powers now hands
// its turns back — see regions.go — and this is the test that says so out loud,
// because the mechanism is invisible from the answer.
//
// The check is a memory ceiling rather than a measurement. WEAVE_MEM_CAP stops
// a program that takes more than it is allowed from the operating system, so a
// loop run under a ceiling far below what it would allocate either finishes,
// which is the claim, or exits over the ceiling, which is the regression. That
// makes it a real test rather than a number that drifts with the machine.

// runCapped compiles src and runs it with a ceiling on what it may take from
// the operating system, reporting stdout and whether it finished.
func runCapped(t *testing.T, name, src, input string, megabytes int) (string, bool) {
	t.Helper()
	requireCC(t)

	dir := t.TempDir()
	bag := diag.New(name, src)
	res, err := build.Compile(name, src, build.Options{
		Output: filepath.Join(dir, "program"),
	}, bag)
	if err != nil {
		if !bag.Empty() {
			t.Fatalf("compiling %s failed:\n%s", name, bag)
		}
		t.Fatalf("compiling %s failed: %v", name, err)
	}

	cmd := exec.Command(res.Executable)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("WEAVE_MEM_CAP=%d", megabytes*1024*1024))
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return errOut.String(), false
	}
	return strings.TrimRight(out.String(), "\n"), true
}

// A million turns, one two-element Thread apiece. Without the release that is
// 64 bytes a turn and 61 MB by the end; with it the loop reuses one chunk and
// never asks for a second. The ceiling is 16 MB, which is comfortably above
// what it should need and far below what it would take.
func TestALoopThatAllocatesEveryTurnRunsUnbounded(t *testing.T) {
	const src = `turns is earths Source through first else 0

step 0 acc is acc
step n acc is
  weave p is [n, mul n 2]
  step (sub n 1) (add acc (nth 1 p else 0))

step turns 0
`
	got, done := runCapped(t, "loop.weave", src, "1000000\n", 16)
	if !done {
		t.Fatalf("a loop that should hold one turn's storage ran out of memory:\n%s", got)
	}
	if got != "1000001000000" {
		t.Errorf("got %q, want %q", got, "1000001000000")
	}
}

// The same, with a turn heavy enough that keeping even a few of them would
// break the ceiling: a 256-element Thread built and reversed every turn is
// about 4 KB, so a hundred thousand turns is 400 MB unreleased.
func TestALoopWithAHeavyTurnRunsUnbounded(t *testing.T) {
	const src = `turns is earths Source through first else 0

step 0 acc is acc
step n acc is
  weave board is under 256 as (i gives mul i n) through unwind
  step (sub n 1) (add acc (nth 0 board else 0))

step turns 0
`
	got, done := runCapped(t, "heavy.weave", src, "100000\n", 32)
	if !done {
		t.Fatalf("a loop that should hold one turn's storage ran out of memory:\n%s", got)
	}
	if got != "1275012750000" {
		t.Errorf("got %q, want %q", got, "1275012750000")
	}
}

// A board carried across turns, updated in place, and read every turn to render
// it — which is what a game is. The board's buffer is owned before the mark, so
// the region never touches it, and everything the render builds goes back at the
// end of the turn.
//
// 200 thousand turns at 40 columns is 3.1 GB unreleased; the ceiling here is
// 32 MB.
func TestALoopKeepingABoardRunsUnbounded(t *testing.T) {
	const src = `turns is earths Source through first else 0

step 0 rows px score is score
step n rows px score is
  weave frame is rows as air through join ""
  step (sub n 1) (mend (mod px 20) px rows) (add px 1) (add score (len frame))

step turns (under 20 as (i gives 0)) 0 0
`
	got, done := runCapped(t, "board.weave", src, "200000\n", 32)
	if !done {
		t.Fatalf("a loop keeping one board ran out of memory:\n%s", got)
	}
	if got != "21776750" {
		t.Errorf("got %q, want %q", got, "21776750")
	}
}

// The answers have to be the same with the release and without it, which is the
// half a ceiling cannot check. `-no-regions` is the same program compiled the
// old way.
func TestReleasingTurnsDoesNotChangeAnswers(t *testing.T) {
	requireCC(t)
	cases := []struct{ name, src, input string }{
		{"a Thread per turn", `turns is earths Source through first else 0

step 0 acc is acc
step n acc is
  weave p is [n, mul n 2]
  step (sub n 1) (add acc (nth 1 p else 0))

step turns 0
`, "2000\n"},
		{"a chain per turn", `turns is earths Source through first else 0

step 0 acc is acc
step n acc is
  weave live is under 64 as (i gives mul i n) through sift (i gives neq 0 (mod i 3))
  step (sub n 1) (add acc (len live))

step turns 0
`, "2000\n"},
		// The loop hands back a Thread it built in its final turn, which is the
		// case the analysis allows on purpose: a turn releases only when it
		// jumps, so the turn that returns keeps what it made.
		{"a result built in the last turn", `turns is earths Source through first else 0

step 0 acc is under acc as (i gives mul i 2)
step n acc is step (sub n 1) (add acc 1)

sum (step turns 5)
`, "100\n"},
		// A board threaded through the loop and written through, with the
		// answer read off it at the end: the region must not have taken back
		// the buffer those writes went to.
		{"a board written through and read at the end", `turns is earths Source through first else 0

step 0 rows px is sum rows
step n rows px is step (sub n 1) (mend (mod px 20) px rows) (add px 1)

step turns (under 20 as (i gives 0)) 0
`, "500\n"},
		// Text, likewise: Air is a pointer, and one built in the turn that
		// returns is as safe as a Thread is.
		{"text out of the last turn", `turns is earths Source through first else 0

step 0 acc is join "," (under acc as air)
step n acc is step (sub n 1) (add acc 1)

len (step turns 3)
`, "10\n"},
		// The folds with their step written in, over a grid, with a rule
		// handed in and a top-level value first reached inside a turn.
		{"sum, count and any over a grid", `turns is earths Source through first else 0

table is under 100 as (n : [n, n])

light k is len (under (add (row k) (col k)))

total :: (Knot -> Earth) -> Earth
total rule is warp (k : 0) turns turns | knots | bend (k : rule k) | sum

[ total light
, warp (k : 0) turns turns | knots | count (k : gt 3 (len (under (row k))))
, under turns | bend (n : sum (nth (mod n 100) table else [])) | sum
, air (under turns | any (n : eq (dec turns) (len (under n)))) | len
]
`, "60\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			with := compileAndRun(t, "with.weave", tc.src, tc.input)
			dir := t.TempDir()
			bag := diag.New("without.weave", tc.src)
			res, err := build.Compile("without.weave", tc.src, build.Options{
				Output:         filepath.Join(dir, "program"),
				DisableRegions: true,
			}, bag)
			if err != nil {
				t.Fatalf("compiling without regions failed: %v\n%s", err, bag)
			}
			cmd := exec.Command(res.Executable)
			cmd.Stdin = strings.NewReader(tc.input)
			var out bytes.Buffer
			cmd.Stdout = &out
			if err := cmd.Run(); err != nil {
				t.Fatalf("running without regions failed: %v", err)
			}
			if without := out.String(); with != without {
				t.Errorf("releasing turns changed the answer: %q with, %q without",
					with, without)
			}
		})
	}
}

// The same claim for a fused fold over a Thread, which is the other half of the
// same mechanism and the commonest loop anyone writes. A fold's accumulator is
// the one value that crosses a turn boundary, so when it is an unboxed Power
// nothing a turn allocates survives it — and a Thread's elements are pointers
// into storage older than the mark, which is why walking one was safe all along
// rather than the reason it was refused.
//
// Half a million elements is 8 MB of Thread, and a two-element Thread a turn is
// 32 MB more without the release. The ceiling is 24 MB: above what the input
// itself needs and well below what the turns would add.
func TestAFoldOverAThreadHandsBackItsTurns(t *testing.T) {
	const src = `turns is earths Source through first else 0

xs is under turns

xs | braid (acc n : add acc (nth 1 [n, mul n 2] else 0)) 0
`
	got, done := runCapped(t, "fold.weave", src, "500000\n", 24)
	if !done {
		t.Fatalf("a fold that should hold one turn's storage ran out of memory:\n%s", got)
	}
	if got != "249999500000" {
		t.Errorf("got %q, want %q", got, "249999500000")
	}
}

// A sum over a grid's knots, the question Advent of Code 2015 day 6 asked of
// each of a million lights: 13 GB before a `sum` could release, 30 MB after.
// Three hundred and sixty thousand cells, each building a Thread of up to
// twelve hundred, is gigabytes kept, and one turn's worth handed back.
func TestASumOverAGridHandsBackItsTurns(t *testing.T) {
	const src = `side is earths Source through first else 0

stretch k is len (under (add (row k) (col k)))

warp (k : 0) side side | knots | bend stretch | sum
`
	got, done := runCapped(t, "gridsum.weave", src, "600\n", 40)
	if !done {
		t.Fatalf("a sum that should hold one turn's storage ran out of memory:\n%s", got)
	}
	if got != "215640000" {
		t.Errorf("got %q, want %q", got, "215640000")
	}
}

// And it is still the right answer when the elements are not immediate, which
// is the case the old condition named and refused: the fold reads a Thread of
// text and folds it to an Earth.
func TestAFoldOverAThreadOfTextHandsBackItsTurns(t *testing.T) {
	const src = `turns is earths Source through first else 0

xs is under turns as air

xs | braid (acc w : add acc (len (join "-" [w, w, w]))) 0
`
	got, done := runCapped(t, "foldtext.weave", src, "200000\n", 40)
	if !done {
		t.Fatalf("a fold over text that should hold one turn's storage ran out of memory:\n%s", got)
	}
	if got != "3666670" {
		t.Errorf("got %q, want %q", got, "3666670")
	}
}

// The same claim end to end, and it is a large one: a binding that hands the
// collection over means a loop updating a Thread through a named intermediate
// costs one write a turn rather than one copy of the whole Thread. Five
// thousand elements over twenty thousand turns is 1.5 GB of copying without it,
// and 1 MB with it — so the ceiling here is what makes it a test.
func TestABindingThatHandsAThreadOverCostsNoCopy(t *testing.T) {
	const src = `turns is earths Source through first else 0

step 0 rows is rows
step n rows is
  weave rows2 is mend (mod n 5000) n rows
  step (sub n 1) rows2

step turns (under 5000) | sum
`
	got, done := runCapped(t, "handover.weave", src, "20000\n", 16)
	if !done {
		t.Fatalf("a loop that should write through its Thread ran out of memory:\n%s", got)
	}
	if got != "12502500" {
		t.Errorf("got %q, want %q", got, "12502500")
	}
}

// The same handover in a loop that answers something other than its set — a
// seen-set of (position, heading) states, which is Advent of Code 2024 day 6.
// Like that puzzle it walks many times, once per candidate, and a walk that
// path-copies outgrows its region and evacuates into staging blocks its answer
// may still point into: a hundred walks of twenty thousand steps took 308 MB.
// Written through, the set stays small enough never to evacuate, and the same
// program fits in 5.6 MB.
func TestABindingThatHandsASetOverInALoopCostsNoCopy(t *testing.T) {
	const src = `rounds is earths Source through first else 0

walk s n seen is
  weave seen2 is insert seen (knot (mod n 60) (div n 60), mod (add n s) 4)
  ward n
    0 gives Held seen2
    _ gives pick (member seen2 (knot 0 0, 9)) Stilled (walk s (dec n) seen2)

under rounds | count (s : walk s 20000 (circle []) | holds)
`
	got, done := runCapped(t, "seenset.weave", src, "100\n", 48)
	if !done {
		t.Fatalf("a loop that should write through its set ran out of memory:\n%s", got)
	}
	if got != "100" {
		t.Errorf("got %q, want %q", got, "100")
	}
}

// What makes that handover safe to leave by is the disown on the way out: the
// set a loop hands back inside `Held` may be kept, and a second loop over it
// must copy rather than write through what the first caller still holds. Here
// `a` is read only after `b` has been built from it, which is the order that
// shows the difference.
func TestASetHandedOverInALoopIsSharedWhenItLeaves(t *testing.T) {
	const src = `collect n seen is
  weave seen2 is insert seen (n, 0)
  ward n
    0 gives Held seen2
    _ gives collect (dec n) seen2

counted n seen is
  weave seen2 is insert seen n
  ward n
    0 gives Held seen2
    _ gives counted (dec n) seen2

a is collect 3 (circle []) else circle []
b is collect 7 a else circle []
c is counted 3 (circle []) else circle []
d is counted 7 c else circle []

[len b, len a, len d, len c] as air through join " "
`
	if got := strings.TrimSpace(compileAndRun(t, "leaves.weave", src, "")); got != "8 4 8 4" {
		t.Errorf("got %q, want %q", got, "8 4 8 4")
	}
}

// The buffer with nobody to name it: a chain built for one call and reachable
// from nothing afterwards. Two thousand turns over a two-thousand element chain
// is 64 MB of arrays that were read once each and then abandoned, and the
// ceiling here is what says they go back instead.
func TestAChainBuiltForOneCallIsHandedBack(t *testing.T) {
	const src = `turns is earths Source through first else 0

step 0 acc is acc
step n acc is
  weave head is under 2000 as (i : mul i n) through unwind through first else 0
  step (sub n 1) (add acc head)

step turns 0
`
	got, done := runCapped(t, "throwaway.weave", src, "2000\n", 24)
	if !done {
		t.Fatalf("a chain built for one call was not handed back:\n%s", got)
	}
	// The chain is 0, n, 2n, … 1999n; unwound, its first element is 1999n. Over
	// n = 1 … 2000 that is 1999 × 2001000.
	if got != "3999999000" {
		t.Errorf("got %q, want %q", got, "3999999000")
	}
}

// A stage between the producer and the fold is where most of a turn's storage
// comes from: `xs | bend f | braid …` builds whatever `f` makes, once a turn,
// and nothing else can reach it afterwards. Two thousand turns of a
// two-hundred-entry Web is 13 MB without the release and one chunk with it.
func TestAWebBuiltPerTurnByAFusedBendIsHandedBack(t *testing.T) {
	const src = `turns is earths Source through first else 0

offers n is under 200 as (i : (add i n, mul i n)) | web

under turns | bend offers | braid (acc w : add acc (get w 5 else 0)) 0
`
	got, done := runCapped(t, "perturn.weave", src, "2000\n", 8)
	if !done {
		t.Fatalf("a Web built once a turn was not handed back:\n%s", got)
	}
	// Key 5 is in the Web only while n <= 5, holding (5-n)*n.
	if got != "20" {
		t.Errorf("got %q, want %q", got, "20")
	}
}

// A cycle found with `flow f s | dupe`: the table of states seen crosses every
// turn, but nothing else a turn builds does. Each turn here builds and reverses
// a 2000-element Thread to get from one state to the next, about 32 KB, so the
// 5000 turns before the cycle closes are 160 MB kept. The ceiling is 32 MB.
// The table itself and the states in it are copied out with the flow's value,
// which is what lets the rest go; 2023 day 14 held 560 MB this way.
func TestAFlowFindingACycleHandsBackItsTurns(t *testing.T) {
	const src = `step s is
  weave n is first s else 0
  weave junk is under 2000 as (i gives add i n) through unwind
  [mod (sub (first junk else 0) 1998) 5000, n]

flow step [0, 0] through dupe else (0, 0, [0]) through air
`
	got, done := runCapped(t, "cycle.weave", src, "", 32)
	if !done {
		t.Fatalf("a flow finding a cycle kept its turns:\n%s", got)
	}
	want := "(5001, 1, [1 0])"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
