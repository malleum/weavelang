package codegen

import (
	"strings"
	"testing"
)

// A self-tail-recursive loop whose parameters are all immediate Powers may hand
// its storage back, because the parameters are the only thing that crosses a
// turn boundary and none of them is a pointer. See regions.go.
//
// This is what lets a Weave loop run without end. Before it, a loop allocating
// one two-element Thread a turn grew by 64 bytes a turn for as long as it ran —
// 612 MB over ten million turns — and the same loop is now flat at 1.9 MB
// however long it runs.

func hasRegion(t *testing.T, src, fn string) bool {
	t.Helper()
	body := functionBody(t, generate(t, src), fn)
	mark := strings.Contains(body, "w_mark()")
	release := strings.Contains(body, "w_release(")
	if mark != release {
		t.Fatalf("a mark without a release, or the other way about:\n%s", body)
	}
	return mark
}

func TestLoopReleasesItsTurns(t *testing.T) {
	// Two Earth parameters, and a Thread built and dropped every turn: the
	// shape the whole thing is for.
	src := `
step 0 acc is acc
step n acc is
  weave p is [n, mul n 2]
  step (sub n 1) (add acc (nth 1 p else 0))

step 100 0
`
	if !hasRegion(t, src, "wu_step") {
		t.Error("expected the loop to release its turns")
	}
}

func TestLoopRegionMarksOnceOutsideTheLoop(t *testing.T) {
	// One mark for the whole loop rather than one a turn: releasing to where
	// the loop started gives back every turn's storage at once, which is sound
	// for the same reason releasing one turn is, and is less work per turn.
	src := `
step 0 acc is acc
step n acc is step (sub n 1) (add acc (len [n, n]))

step 100 0
`
	body := functionBody(t, generate(t, src), "wu_step")
	mark := strings.Index(body, "w_mark()")
	loop := strings.Index(body, "for (;;)")
	if mark < 0 || loop < 0 {
		t.Fatalf("expected both a mark and a loop:\n%s", body)
	}
	if mark > loop {
		t.Errorf("the mark should be taken before the loop, not inside it:\n%s", body)
	}
	if strings.Count(body, "w_mark()") != 1 {
		t.Errorf("expected exactly one mark:\n%s", body)
	}
}

func TestLoopReleasesAfterTheParametersAreRebound(t *testing.T) {
	// The arguments are computed from what this turn built, so the release has
	// to come after they have been copied into the parameters. Getting this
	// order wrong is a use-after-free rather than a leak.
	src := `
step 0 acc is acc
step n acc is step (sub n 1) (add acc (len [n, n]))

step 100 0
`
	body := functionBody(t, generate(t, src), "wu_step")
	release := strings.Index(body, "w_release(")
	cont := strings.Index(body, "continue;")
	if release < 0 || cont < 0 {
		t.Fatalf("expected a release and a continue:\n%s", body)
	}
	if release > cont {
		t.Errorf("the release should come before the continue:\n%s", body)
	}
	// Every parameter store has to precede it.
	for _, p := range []string{"p1 = ", "p2 = "} {
		if i := strings.LastIndex(body[:release], p); i < 0 {
			t.Errorf("expected %q to be written before the release:\n%s", p, body)
		}
	}
}

// The refusals. Each of these is a way for something built in a turn to still
// be reachable in the next one, and each has to be refused rather than found
// out at run time.
func TestLoopRegionIsRefused(t *testing.T) {
	cases := []struct{ name, src, fn string }{
		// A `remember` table keeps whatever it is given for the rest of the
		// program, so an entry made inside a turn would point at storage the
		// turn is about to forget.
		{"a loop that can reach a memo table", `
remember sizes n is len [n, n]

step 0 acc is acc
step n acc is step (sub n 1) (add acc (sizes n))

step 100 0
`, "wu_step"},

		{"even at one remove", `
remember sizes n is len [n, n]

helper n is add 1 (sizes n)

step 0 acc is acc
step n acc is step (sub n 1) (add acc (helper n))

step 100 0
`, "wu_step"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if hasRegion(t, tc.src, tc.fn) {
				t.Error("expected no region")
			}
		})
	}
}

// A top-level value is a memoised accessor: the first mention builds it and
// keeps it in a global. Built inside a region, that global would point at
// storage the loop is about to forget — and go on pointing there. Forcing them
// before the mark puts them outside it.
//
// The turn builds a Thread, so the loop has a region at all: one that builds
// nothing gets none (allocfree.go), and there is no mark to be before.
func TestLoopRegionForcesTopValuesFirst(t *testing.T) {
	src := `
table is under 16 as (i gives mul i i)

step 0 acc is acc
step n acc is step (sub n 1) (add acc (len (copies (nth (mod n 16) table else 0) 0)))

step 100 0
`
	body := functionBody(t, generate(t, src), "wu_step")
	force := strings.Index(body, "wu_table()")
	mark := strings.Index(body, "w_mark()")
	if force < 0 || mark < 0 {
		t.Fatalf("expected the value forced and a mark taken:\n%s", body)
	}
	if force > mark {
		t.Errorf("the top-level value should be forced before the mark:\n%s", body)
	}
}

// A parameter that shares its name with a top-level value is the parameter.
// Forcing the value instead, from inside the loop that builds it, recursed
// until the stack ran out.
func TestALoopDoesNotForceAValueItsParameterIsNamedAfter(t *testing.T) {
	src := `
walk 0 w is w
walk n w is walk (sub n 1) (put w n (mul n 3))

w is walk 300 (web [])

len w
`
	// With in-place updating on, `w` is updated where it lies and nothing is
	// forced; off, the Web is evacuated and the loop forces what it reaches.
	for _, opts := range []Options{{}, {DisableInPlace: true}} {
		bag, file, info := parseAndCheck(t, src)
		out := Generate(file, info, bag, opts)
		if !bag.Empty() {
			t.Fatalf("codegen failed:\n%s", bag)
		}
		if body := functionBody(t, out, "wu_walk"); strings.Contains(body, "wu_w()") {
			t.Errorf("the loop forces the value it is building (%+v):\n%s", opts, body)
		}
	}
}

// -no-regions turns the whole thing off, so a program can be compared against
// itself with and without.
func TestLoopRegionRespectsTheFlag(t *testing.T) {
	src := `
step 0 acc is acc
step n acc is step (sub n 1) (add acc (len [n, n]))

step 100 0
`
	bag, file, info := parseAndCheck(t, src)
	out := Generate(file, info, bag, Options{DisableRegions: true})
	if !bag.Empty() {
		t.Fatalf("codegen failed:\n%s", bag)
	}
	body := functionBody(t, out, "wu_step")
	if strings.Contains(body, "w_mark()") {
		t.Errorf("-no-regions should leave the loop alone:\n%s", body)
	}
}

// A collection a loop owns and writes through is let across the turn boundary
// although it is a pointer: an owned update goes into the buffer the parameter
// already had, so from the mark onwards it names storage the region never
// touches. This is what lets a game keep a board.
func TestLoopReleasesWithAnOwnedBoard(t *testing.T) {
	src := `
step 0 rows px score is score
step n rows px score is
  weave frame is rows as air through join ""
  step (sub n 1) (mend 0 px rows) (add px 1) (add score (len frame))

step 100 (under 20 as (i gives 0)) 0 0
`
	body := functionBody(t, generate(t, src), "wu_step")
	for _, want := range []string{"wp_mend_owned", "w_own(", "w_mark()", "w_release("} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %s:\n%s", want, body)
		}
	}
	// The copy has to happen before the mark, or the buffer every later turn
	// writes to is inside the region the first turn gives back.
	if strings.Index(body, "w_own(") > strings.Index(body, "w_mark()") {
		t.Errorf("the board must be owned before the mark is taken:\n%s", body)
	}
}

// A loop that carries a collection builds the next turn's out of this turn's
// storage, so a release alone would take it back. It is copied out of the
// region first — evacuated — and then the region goes. Advent of Code 2015 day
// 10 carried its digits this way and kept all fifty generations, 1.6 GB.
func TestACarriedCollectionIsEvacuated(t *testing.T) {
	cases := []struct{ name, src string }{
		{"a Thread", `
step 0 st is len st
step n st is step (sub n 1) (st through bend (i gives add i 1))

step 100 (under 8)
`},
		{"a Web", `
step 0 st is len st
step n st is step (sub n 1) (put st n n)

step 100 (web [])
`},
		{"some Air", `
step 0 s is len s
step n s is step (sub n 1) (weld "x" s)

step 100 ""
`},
		{"a declared type holding a Thread", `
Box is Box (Thread Earth) Earth
size (Box xs _) is len xs
step 0 b is size b
step n (Box xs k) is step (sub n 1) (Box (weld [k] xs) (add k 1))

step 100 (Box [] 0)
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := functionBody(t, generate(t, tc.src), "wu_step")
			for _, want := range []string{"w_mark()", "w_evac(", "w_evac_due(", "w_release("} {
				if !strings.Contains(body, want) {
					t.Errorf("expected %s:\n%s", want, body)
				}
			}
			// The copy comes before the release, and the old copy goes after.
			if strings.Index(body, "w_evac(") > strings.Index(body, "w_release(") ||
				strings.Index(body, "w_release(") > strings.Index(body, "w_evac_end(") {
				t.Errorf("copy, release, then free the old copy:\n%s", body)
			}
		})
	}
	// A function carried across a turn could fill a memo table on the next
	// one, so nothing that can hold one is evacuated.
	fn := `
step 0 f is f 1
step n f is step (sub n 1) (x gives add n (f x))

step 100 (x gives x)
`
	if hasRegion(t, fn, "wu_step") {
		t.Error("a carried function must not be evacuated")
	}
}

// The three ways an owned collection parameter could still put the loop's state
// inside the region: those are evacuated rather than written in place.
func TestLoopRegionRefusesTheWrongCollections(t *testing.T) {
	cases := []struct{ name, src string }{
		// A Web grows, and the nodes it grows into are inside the region.
		{"a Web is not written in place, it is grown", `
step 0 w px acc is acc
step n w px acc is step (sub n 1) (put w px px) (add px 1) (add acc (len w))

step 100 (web []) 0 0
`},
		// A Circle likewise.
		{"nor is a Circle", `
step 0 c px acc is acc
step n c px acc is step (sub n 1) (insert c px) (add px 1) (add acc (len c))

step 100 (circle []) 0 0
`},
		// A clause that hands the slot something freshly built would put the
		// loop's own state inside the region.
		{"a slot handed a new collection", `
step 0 rows px acc is acc
step n rows px acc is
  pick (eq 0 (mod n 7))
    (step (sub n 1) (under 20 as (i gives 0)) (add px 1) (add acc 1))
    (step (sub n 1) (mend 0 px rows) (add px 1) (add acc 1))

step 100 (under 20 as (i gives 0)) 0 0
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := functionBody(t, generate(t, tc.src), "wu_step")
			if strings.Contains(body, "w_mark()") && !strings.Contains(body, "w_evac(") {
				t.Errorf("a region here must evacuate what it carries:\n%s", body)
			}
		})
	}
}

// A read whose result cannot be the collection is not a way of keeping it, even
// when the result is the same sort of container. `rows as air` hands back a
// Thread of Air from a Thread of Earth, and no Thread of Earth is anywhere in
// the answer — so the argument cannot have ended up in it.
func TestAReadThatChangesTheElementTypeKeepsOwnership(t *testing.T) {
	keeps := []struct{ name, read string }{
		{"bend to another element type", `len (rows as air)`},
		{"and on through a join", `len (join "" (rows as air))`},
		{"a plain fold", `sum rows`},
		{"a length", `len rows`},
	}
	for _, tc := range keeps {
		t.Run(tc.name, func(t *testing.T) {
			src := "\nstep 0 rows n acc is acc\nstep n rows k acc is\n  weave s is " +
				tc.read + "\n  step (sub n 1) (mend 0 n rows) (add k 1) (add acc s)\n\n" +
				"step 100 (under 20 as (i gives 0)) 0 0\n"
			if !strings.Contains(generate(t, src), "wp_mend_owned(") {
				t.Errorf("expected the update to stay in place for %s", tc.read)
			}
		})
	}

	// And the ones that really can hand the collection back still copy: a view
	// on the buffer, or a result the collection's own type occurs in.
	refuses := []struct{ name, read string }{
		{"a window on the buffer", `sum (take 3 rows)`},
		{"the collection inside the result", `len (copies 3 rows)`},
		{"welded into another", `sum (weld rows rows)`},
		{"the same type back", `sum (rows as (mul 2))`},
	}
	for _, tc := range refuses {
		t.Run(tc.name, func(t *testing.T) {
			src := "\nstep 0 rows n acc is acc\nstep n rows k acc is\n  weave s is " +
				tc.read + "\n  step (sub n 1) (mend 0 n rows) (add k 1) (add acc s)\n\n" +
				"step 100 (under 20 as (i gives 0)) 0 0\n"
			if strings.Contains(generate(t, src), "wp_mend_owned(") {
				t.Errorf("%s leaves another way to reach the buffer", tc.read)
			}
		})
	}
}

// The region for an owned board rests on the update *writing through*. With
// in-place updating turned off it allocates a new collection every turn, inside
// the region, and the release would take back the one the next turn is using.
//
// This is here because the differential corpus caught it, and caught it in the
// way that is hardest to read: the *reference* build changed rather than the
// optimised one, so every configuration disagreed with a baseline that was
// itself wrong.
func TestNoRegionForABoardWhenUpdatesAreOff(t *testing.T) {
	src := `
step 0 rows px score is score
step n rows px score is
  weave frame is rows as air through join ""
  step (sub n 1) (mend 0 px rows) (add px 1) (add score (len frame))

step 100 (under 20 as (i gives 0)) 0 0
`
	bag, file, info := parseAndCheck(t, src)
	out := Generate(file, info, bag, Options{DisableInPlace: true})
	if !bag.Empty() {
		t.Fatalf("codegen failed:\n%s", bag)
	}
	body := functionBody(t, out, "wu_step")
	if strings.Contains(body, "w_own(") {
		t.Errorf("-no-in-place must not take the board over before the loop:\n%s", body)
	}
	if strings.Contains(body, "w_mark()") && !strings.Contains(body, "w_evac(") {
		t.Errorf("-no-in-place may release only what it has evacuated:\n%s", body)
	}
}

// A parameter every jump hands back unchanged is the value the loop was called
// with, made before the loop opened, so it may cross a turn whatever its type:
// a search's target, or its rule. Advent of Code 2015 day 20 passed its rule
// in and held 5.4 GB for it; it now holds 10 MB.
func TestAnUnchangedParameterDoesNotStopTheRegion(t *testing.T) {
	src := `
tens n is mul 10 n
house rule wanted n is pick (gte wanted (rule n)) n (house rule wanted (inc n))
house tens 100 1
`
	if !hasRegion(t, src, "wu_house") {
		t.Error("a rule and a target passed on unchanged should not stop the region")
	}
	text := `
find target n is pick (eq target (air n)) n (find target (inc n))
find "77" 0
`
	if !hasRegion(t, text, "wu_find") {
		t.Error("a Thread passed on unchanged should not stop the region")
	}
}

// What a function handed in does is invisible from inside the loop, and a
// `remember` table it fills would keep a pointer into a turn the release takes
// back. So every call of the loop is looked at: a memoised rule refuses the
// region, and so does a loop whose callers cannot all be seen.
func TestAFunctionHandedInMustStoreNothingGlobal(t *testing.T) {
	memo := `
remember sq n is mul n n
walk f n acc is pick (eq n 0) acc (walk f (dec n) (add acc (f n)))
walk sq 1000 0
`
	if hasRegion(t, memo, "wu_walk") {
		t.Error("a memoised function handed in must refuse the region")
	}
	escapes := `
remember sq n is mul n n
walk f n acc is pick (eq n 0) acc (walk f (dec n) (add acc (f n)))
[sq] as walk as (w : w 10 0)
`
	if hasRegion(t, escapes, "wu_walk") {
		t.Error("a loop passed as a value has callers nobody can see")
	}
	local := `
walk f n acc is pick (eq n 0) acc (walk f (dec n) (add acc (f n)))
run g is walk g 10 0
remember sq n is mul n n
run sq
`
	if hasRegion(t, local, "wu_walk") {
		t.Error("a function arriving through a local could be anything")
	}
}

// A parameter whose type is a variable can only be vouched for by its value, so
// the release at each jump is conditional on it. Day 4's search was inferred
// for any number and held 10 GB; it now holds 10 MB without a signature.
func TestATypeVariableParameterIsCheckedAtTheJump(t *testing.T) {
	src := `
coin n is pick (eq "12" (air n)) n (coin (inc n))
coin 1
`
	body := functionBody(t, generate(t, src), "wu_coin")
	if !strings.Contains(body, "w_is_immediate(") || !strings.Contains(body, "w_release(") {
		t.Errorf("expected a release guarded by the value's own tag:\n%s", body)
	}
}

// A fused `flow` carries one value from turn to turn, so it is evacuated too:
// `flow say start | nth 50` kept all fifty generations of look-and-say.
func TestAFlowEvacuatesTheValueItIsOn(t *testing.T) {
	src := `
grow xs is xs | weld [(len xs)] | drop 1
flow grow [1 2 3] | nth 1000 else [] | sum
`
	c := generate(t, src)
	for _, want := range []string{"w_evac_due(", "w_evac(", "w_release("} {
		if !strings.Contains(c, want) {
			t.Errorf("expected %s:\n%s", want, c)
		}
	}
	// A consumer that keeps what it has built across turns cannot.
	collects := `
grow xs is xs | weld [(len xs)] | drop 1
flow grow [1 2 3] | take 10 | len
flow grow [1 2 3] | take 10
`
	if strings.Count(generate(t, collects), "w_evac(") != 1 {
		t.Error("only the `len` may evacuate; the collected Thread is built across turns")
	}
}
