package codegen

import (
	"strings"
	"testing"
)

// TestConsumedParameterKeepsOwnership checks the shape the feature exists for:
// a helper that updates a collection and hands it back, called from a loop that
// puts the result straight into the slot the argument came from.
func TestConsumedParameterKeepsOwnership(t *testing.T) {
	src := `
fill t ks is ks | braid (v i : mend i 0 v) t
step 0 t acc is add acc (t | sum)
step n t acc is step (sub n 1) (fill t [0 1 2]) (add acc 1)
step 4 [9 9 9] 0
`
	c := generate(t, src)
	if !strings.Contains(c, "static Value wu_fill_move(") {
		t.Errorf("expected a second entry point for fill:\n%s", c)
	}
	if !strings.Contains(c, "w_disown(wu_fill_move(env, args))") {
		t.Errorf("the ordinary entry point must still disown:\n%s", c)
	}
	// And it must not take the caller's word for who owns the argument: a
	// caller that comes in by this name is lending, and a mark the Thread
	// still carries is the mark of whoever it was borrowed from.
	if !strings.Contains(c, "WObj *lent0 = w_lend(args[0]);") || !strings.Contains(c, "out = w_unlend(lent0, out);") {
		t.Errorf("the ordinary entry point must take the mark off what it is lent, and put it back:\n%s", c)
	}
	// The handed-over entry is the one place the mark is the function's own.
	body := c[strings.Index(c, "static Value wu_fill_move(Value *env, Value *args) {"):]
	body = body[:strings.Index(body, "\n}\n")]
	if strings.Contains(body, "w_lend(") {
		t.Errorf("the handed-over entry must keep the ownership it was given:\n%s", body)
	}
	if !strings.Contains(c, "wu_fill_move(NULL,") {
		t.Errorf("the loop's call should hand the Thread over:\n%s", c)
	}
}

// TestOrdinaryCallerStillCopies is the other half. `a` is bound to a name and
// read after `b` has been built from it, so the ownership must not cross that
// call — a `_move` there would let the second fold write through the first
// one's result.
func TestOrdinaryCallerStillCopies(t *testing.T) {
	src := `
fill t ks is ks | braid (v i : mend i 0 v) t
a is fill [1 2 3] [0 1]
b is fill a [2]
join "  " [air b, air a]
`
	c := generate(t, src)
	if strings.Contains(c, "wu_fill_move(NULL,") {
		t.Errorf("a top-level caller must use the disowning entry point:\n%s", c)
	}
}

// TestOwnershipComposesAlongAChain checks that a helper handed what another
// helper gave back writes through rather than copying once per link.
func TestOwnershipComposesAlongAChain(t *testing.T) {
	src := `
one t is mend 0 1 t
two t is mend 1 2 (one t)
step 0 t is t
step n t is step (sub n 1) (two t)
step 3 [9 9 9]
`
	c := generate(t, src)
	if !strings.Contains(c, "wp_mend_owned(w_earth(1LL), w_earth(2LL), wu_one_move(") {
		t.Errorf("the outer update should write through what `one` handed back:\n%s", c)
	}
}

// TestNotConsumedWhenItCouldBeKept walks the shapes that must not get a `_move`
// entry point at all, since each leaves a way for the caller's reference to
// outlive the call.
func TestNotConsumedWhenItCouldBeKept(t *testing.T) {
	cases := []struct{ name, src string }{
		{
			// The result is not the collection, so there is nothing to hand the
			// ownership on to.
			"the result is a number",
			"fill t ks is len (ks | braid (v i : mend i 0 v) t)\nfill [1 2 3] [0]",
		},
		{
			// A memo table keeps its arguments for the rest of the program.
			"remembered",
			"remember fill t ks is ks | braid (v i : mend i 0 v) t\nair (fill [1 2 3] [0])",
		},
		{
			// Named twice: the collection reaches the result and is also read
			// into it, so one write would be seen through the other.
			"welded to itself",
			"fill t ks is weld (ks | braid (v i : mend i 0 v) t) t\nair (fill [1 2 3] [0])",
		},
		{
			// Nothing is written, so a second entry point would buy nothing.
			"only read",
			"fill t ks is take (len ks) t\nair (fill [1 2 3] [0])",
		},
		{
			// `rest` is a window on the argument's own array.
			"destructured",
			"fill [] ks is []\nfill [x ..rest] ks is mend 0 x rest\nair (fill [1 2 3] [0])",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := generate(t, tc.src)
			if strings.Contains(c, "_move(") {
				t.Errorf("expected no consumed parameter:\n%s", c)
			}
		})
	}
}

// TestConsumingIsOffWithoutInPlace checks the flag the differential suite
// relies on: with in-place updating disabled there is one entry point and it
// copies, like everything else.
func TestConsumingIsOffWithoutInPlace(t *testing.T) {
	src := `
fill t ks is ks | braid (v i : mend i 0 v) t
step 0 t is t
step n t is step (sub n 1) (fill t [0 1 2])
step 4 [9 9 9]
`
	bag, file, info := parseAndCheck(t, src)
	c := Generate(file, info, bag, Options{DisableInPlace: true})
	if !bag.Empty() {
		t.Fatalf("codegen failed:\n%s", bag)
	}
	if strings.Contains(c, "_move(") {
		t.Errorf("-no-in-place must not emit a consuming entry point:\n%s", c)
	}
}

// A loop that updates its own parameter, and a fold seeded with a parameter,
// may each be handed a collection their caller owns and is still using. Both
// take the mark off before they write; the loop puts it back as it returns.
func TestWhatIsOnlyPassedInIsNotWrittenThrough(t *testing.T) {
	src := `
probe xs 0 is first xs else 0
probe xs n is probe (mend 0 n xs) (dec n)
tally xs is under 3 | braid (acc i : mend i 0 acc) xs | sum
add (probe [7 8 9] 3) (tally [7 8 9])
`
	c := generate(t, src)
	probe := c[strings.Index(c, "static Value wu_probe(Value *env, Value *args) {"):]
	probe = probe[:strings.Index(probe, "\n}\n")]
	lend := strings.Index(probe, "= w_lend(p")
	if lend < 0 || lend > strings.Index(probe, "for (;;)") {
		t.Errorf("the loop must take the mark off its parameter before its first turn:\n%s", probe)
	}
	if !strings.Contains(probe, "return w_unlend(lent") {
		t.Errorf("the loop must put the mark back as it returns:\n%s", probe)
	}
	tally := c[strings.Index(c, "static Value wu_tally(Value *env, Value *args) {"):]
	tally = tally[:strings.Index(tally, "\n}\n")]
	lend = strings.Index(tally, "(void)w_lend(")
	if lend < 0 || lend > strings.Index(tally, "wp_mend_owned(") {
		t.Errorf("the fold must take the mark off its seed before its first step:\n%s", tally)
	}
}

// TestTwineSeedIsHandedOver is a fold whose state is a pair built for the seed
// and taken apart at the end. The collection inside is the one reference all
// the way through, so the function consumes it — the shape a channel step that
// carries a counter beside the grid produces, which used to copy the whole
// grid on every call.
func TestTwineSeedIsHandedOver(t *testing.T) {
	for _, proj := range []string{"(former)", "((a, _) gives a)"} {
		src := `
roll t c is
  channel step (acc, n) i is (mend i n acc, add n c)
  under (len t) | braid step (t, 0) | ` + proj + `
again t is [1 2 3] | braid (acc c : roll acc c) t
again [5 5 5 5] | air
`
		c := generate(t, src)
		if !strings.Contains(c, "static Value wu_roll_move(") {
			t.Errorf("%s: expected roll to take its Thread over:\n%s", proj, c)
		}
	}
}

// TestTwineSeedWithASecondReferenceIsNotHandedOver keeps the proof honest: a
// seed that names the collection in both halves has two references to it.
func TestTwineSeedWithASecondReferenceIsNotHandedOver(t *testing.T) {
	src := `
roll t c is
  channel step (acc, old) i is (mend i c acc, old)
  under (len t) | braid step (t, t) | former
again t is [1 2 3] | braid (acc c : roll acc c) t
again [5 5 5 5] | air
`
	c := generate(t, src)
	if strings.Contains(c, "static Value wu_roll_move(") {
		t.Errorf("roll must not consume a Thread it also keeps in the other half:\n%s", c)
	}
}
