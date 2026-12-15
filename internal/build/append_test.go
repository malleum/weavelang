package build_test

import "testing"

// Putting an element on the end of a list is the commonest thing a loop does
// to one, and `weld` used to copy the list to do it. It adds to the end of the
// storage now where it can — see W_THR_ROOMY in the runtime — and these are
// the tests that it is still `weld`.

// What a copy would have answered, for every way two Threads can come to share
// storage: lists of numbers, characters, knots, text, pairs and Threads grown
// one element a turn; two things welded onto one list, where only the first may
// take the room; windows on a list that goes on growing, read back afterwards
// and carried across turns; a list the loop never changes, welded onto every
// turn; a welded list then written through; folds that weld, inside folds that
// weld; a list welded onto itself; a welded list as a map's key and under a
// sort; lists inside a list; and a list built before a loop, with room left on
// it, that has to read the same once the loop has gone on from it.
//
// The answers are the ones the compiler gave when every `weld` copied. Both
// builds here share the runtime, so it is the written-down answer that holds
// the new path to the old one; the harsh run of the differential suite
// (`make stress`) reads the same program with released storage poisoned.
func TestWeldingOntoTheEndAnswersAsACopyWould(t *testing.T) {
	const src = `n is 3000

digest t is md5 t through fires as ord through sum

# 1. Numbers, characters and knots put on the end one at a time.
nums i acc where eq i n is acc
nums i acc is nums (inc i) (weld [(mul i i)] acc)

chars i acc where eq i n is acc
chars i acc is chars (inc i) (weld [(spark (add 97 (mod i 26)))] acc)

spots i acc where eq i n is acc
spots i acc is spots (inc i) (weld [(knot i (mod i 7))] acc)

# 2. Things on the heap: text, pairs and Threads, built in the turn.
names i acc where eq i n is acc
names i acc is names (inc i) (weld [(join "-" [air i, air (mul i 3)])] acc)

pairs2 i acc where eq i n is acc
pairs2 i acc is pairs2 (inc i) (weld [(i, air i)] acc)

rows2 i acc where eq i n is acc
rows2 i acc is rows2 (inc i) (weld [(span i (add i (mod i 5)))] acc)

# 3. Two things welded onto one list: the first goes on the tip, the second
#    must not see it.
fork i acc keep where eq i 200 is keep
fork i acc keep is
  weave a is weld [i] acc
  weave b is weld [(neg i)] acc
  fork (inc i) a (weld [add (sum a) (sum b), last b else 0, len acc] keep)

# 4. Windows on a list that goes on growing.
slide i acc keep where eq i 300 is keep
slide i acc keep is
  weave grown is weld [(air i)] acc
  weave tail is drop (div (len grown) 2) grown
  weave head is take 3 grown
  slide (inc i) grown (weld [join "" tail, join "" head] keep)

# 5. Onto a list the loop never changes, every turn, and onto a top-level one.
tenner is span 1 10

onto i acc where eq i 500 is acc
onto i acc is onto (inc i) (add acc (weld [i] tenner through sum))

still xs i acc where eq i 500 is acc
still xs i acc is still xs (inc i) (add acc (weld [(join "" [air i, "!"])] xs as len through sum))

# 6. A list that was welded, then written through.
patch i xs where eq i 400 is xs
patch i xs is patch (inc i) (mend (mod (mul i 7) (len xs)) i xs)

# 7. A fold that welds, and a fold of folds.
folded is under n through braid (acc i gives weld [(mod (mul i 31) 1009)] acc) []

inner i is under i through braid (row j gives weld [(j, i)] row) []

nested is under 60 through braid (acc i gives weld [(inner i)] acc) []

# 8. Onto itself, and two long lists joined.
double is span 1 6 through (xs gives weld xs xs) through (xs gives weld xs xs)

joined is weld (span 1 2000) (span 5000 7000)

# 9. A welded list as a key, a member, and something sorted.
keyed is
  under 50
    through braid (w i gives put w (weld [i] (span 0 (mod i 5))) i) (web [])

sorted is nums 0 [] through take 50 through unwind through sort

# 10. A list inside a list, each grown in place of the old one.
grow i rows where eq i 900 is rows
grow i rows is grow (inc i) (twist (mod i 5) (weld [i]) rows)

# 11. Onto the empty list, more than one at a time.
by3 i acc where gte 600 i is acc
by3 i acc is by3 (add i 3) (weld [i, inc i, add i 2] acc)

# 12. A window on the growing list, carried from one turn to the next.
carry i grown view keep where eq i 300 is weld [(len (join "" view))] keep
carry i grown view keep is
  weave longer is weld [(air i)] grown
  carry (inc i) longer (drop (div (len longer) 3) longer) (weld [(len view)] keep)

# 13. A list built before the loop, with room left on it, that the loop goes
#     on from — and that has to read the same afterwards.
seeded is under 5 through braid (acc i gives weld [(air i)] acc) []

after is
  weave more is names 0 seeded
  [len more, len seeded, more through join "" through digest, seeded through join "" through digest]

[ nums 0 [] through sum
, chars 0 [] through spell through digest
, spots 0 [] as (k gives add (row k) (col k)) through sum
, names 0 [] through join "," through digest
, pairs2 0 [] as ((a, b) gives add a (len b)) through sum
, rows2 0 [] as sum through sum
, fork 0 [] [] through sum
, slide 0 [] [] through join "|" through digest
, onto 0 0
, still ["a", "bc"] 0 0
, patch 0 (nums 0 []) through sum
, folded through sum
, nested as len through sum
, double through sum
, joined through sum
, keyed through items as ((k, v) gives add (sum k) v) through sum
, sorted through first else 0
, grow 0 (copies 5 []) as sum through sum
, by3 0 [] through sum
, carry 0 [] [] [] through sum
, after through sum
]
  as air
  through join "\n"
`
	const want = `8995500500
2523
4507494
2237
4509390
13513500
2626800
2288
152250
3390
7954163700
1510083
1770
84
14007000
2650
0
404550
179700
30600
7248`
	stagedAnswers(t, src, want)
}

// Text grows the same way: one character at a time, ASCII and multi-byte; two
// things welded onto one text; slices of a text that goes on growing, read
// back afterwards; onto a constant; grown text as a map key, parsed back as a
// number, split and searched; and welds of nothing. The answers are the ones
// the compiler gave when every `weld` of text copied.
func TestWeldingTextAnswersAsACopyWould(t *testing.T) {
	const src = `n is 2000

digest t is md5 t through fires as ord through sum

# 1. One character at a time, ASCII and multi-byte.
plain i acc where eq i n is acc
plain i acc is plain (inc i) (weld (air (mod i 10)) acc)

wide i acc where eq i 500 is acc
wide i acc is wide (inc i) (weld (pick (even i) "é" "日本") acc)

# 2. Two things welded onto one text: only the first may take the room.
fork i acc keep where eq i 200 is keep
fork i acc keep is
  weave a is weld "a" acc
  weave b is weld "bb" acc
  fork (inc i) a (weld [(len a), (len b), (len acc), (digest b)] keep)

# 3. Slices of a text that goes on growing, read back afterwards.
slide i acc keep where eq i 300 is keep
slide i acc keep is
  weave grown is weld (air (mod i 7)) acc
  weave tail is drop (div (len grown) 2) grown
  weave head is take 3 grown
  slide (inc i) grown (weld [tail, head] keep)

# 4. Onto a constant, every turn, and onto text from the input.
onto i acc where eq i 300 is acc
onto i acc is onto (inc i) (add acc (len (weld (air i) "fixed")))

# 5. Grown text as a key, a member, parsed back, split and searched.
keyed is
  under 60
    through braid (w i gives put w (weld (air (mod i 9)) (plain 0 "") through take (add 5 (mod i 13))) i) (web [])

numbers is plain 0 "" through take 18 through earth else 0

pieces is plain 0 "" through split "9" through len

found is plain 0 "" through marks "345" through len

# 6. Welds of nothing, and nothing welded onto.
nothing is weld "" (weld "" "") through len

[ plain 0 "" through digest
, wide 0 "" through digest
, wide 0 "" through len
, fork 0 "" [] through sum
, slide 0 "" [] through join "|" through digest
, onto 0 0
, keyed through items as ((k, v) gives add (len k) v) through sum
, keyed through len
, numbers
, pieces
, found
, nothing
, weld "日本" (plain 0 "" through take 5) through fires through len
, words (weld " a b" (weld " c" "x")) through len
]
  as air
  through join "\n"
`
	const want = `2348
2421
750
511144
2393
2290
832
13
12345678901234567
201
200
0
7
4`
	stagedAnswers(t, src, want)
}

// The point of it, held by a ceiling rather than a clock. A fold that welds
// one element a step has no region to hand its copies back to, so when each
// step copied the list, forty thousand steps took twelve gigabytes — and seven
// seconds — to build a list of forty thousand numbers. Under sixty-four
// megabytes it either finishes, which is the claim, or stops at the ceiling.
func TestAFoldThatWeldsDoesNotCopyTheListEveryStep(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"numbers",
			"under 40000 through braid (acc i gives weld [(mul i 3)] acc) [] through sum\n",
			"2399940000"},
		{"text",
			"under 40000 through braid (acc i gives weld [(air i)] acc) [] through join \"\" through len\n",
			"188890"},
		// Text itself, a character at a time: 1.5 s and 771 MB when every
		// weld copied the text.
		{"text built a character at a time",
			"under 40000 through braid (acc i gives weld (air (mod i 10)) acc) \"\" through len\n",
			"40000"},
		{"a loop, with the list read every turn",
			"go i acc where eq i 40000 is sum acc\n" +
				"go i acc is go (inc i) (weld [(add i (last acc else 0))] acc)\n\ngo 0 []\n",
			"10666666660000"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, finished := runCapped(t, "append.weave", c.src, "", 64)
			if !finished {
				t.Fatalf("stopped at the ceiling: every weld is copying the list again\n%s", got)
			}
			if got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}
