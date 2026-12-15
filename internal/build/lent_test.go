package build_test

import "testing"

// Two ways a collection could change under the function still holding it,
// neither of which any one analysis was wrong about.

// "Nobody else can see this, write through it" is one bit on the collection,
// and it says so to whoever looks. A loop that owned its board and handed it to
// a helper to *read* handed over the bit as well; a helper that was itself a
// loop updating its parameter — or a fold seeded with it — found the bit set
// and wrote through, into the board its caller was still using. The caller's
// proof was sound and so was the helper's; what neither covered was the one
// reading the other's mark.
//
// Every one of the eight below gave a wrong number: the first printed 14 where
// a build that copies prints 32. A loop and a fold now take the mark off what
// they were merely passed, so their first update is the copy it should always
// have been, and put it back as they leave.
func TestALentCollectionIsNotWrittenThroughByWhoeverReadsIt(t *testing.T) {
	const src = `# 1. A loop that reads its board through a helper that is itself a loop
#    updating its own parameter.
probe xs 0 is first xs else 0
probe xs n is probe (mend 0 n xs) (dec n)

one 0 xs acc is acc
one n xs acc is
  weave s is add (probe xs 3) (first xs else 0)
  one (dec n) (mend 1 n xs) (add acc s)

# 2. The helper is a fold seeded with what it was passed.
tally xs is under 3 through braid (acc i gives mend i 0 acc) xs through sum

two 0 xs acc is acc
two n xs acc is
  weave s is add (tally xs) (first xs else 0)
  two (dec n) (mend 1 n xs) (add acc s)

# 3. A set, read through a helper loop that inserts into it.
crowd s 0 is len s
crowd s n is crowd (insert s (mul n 100)) (dec n)

three 0 s acc is acc
three n s acc is
  weave seen is add (crowd s 5) (len s)
  three (dec n) (insert s n) (add acc seen)

# 4. A map, the same way, through a fold.
stock w is under 4 through braid (m i gives put m (add i 50) i) w through len

four 0 w acc is acc
four n w acc is
  weave seen is add (stock w) (len w)
  four (dec n) (put w n n) (add acc seen)

# 5. A grid.
blot g 0 is g through cells through count (eq '#')
blot g n is blot (place g (knot 0 n) '#') (dec n)

five 0 g acc is acc
five n g acc is
  weave seen is add (blot g 2) (g through cells through count (eq '#'))
  five (dec n) (place g (knot 1 n) '#') (add acc seen)

# 6. A helper that hands the collection back, called through its ordinary
#    name by a function that only read what it was lent.
bump xs 0 is xs
bump xs n is bump (mend 0 n xs) (dec n)

peek xs is bump xs 2 through first else 0

six 0 xs acc is acc
six n xs acc is
  weave s is add (peek xs) (first xs else 0)
  six (dec n) (mend 1 n xs) (add acc s)

# 7. Two functions that call each other, updating a Thread between them.
ping xs 0 is first xs else 0
ping xs n is pong (mend 0 n xs) (dec n)
pong xs 0 is first xs else 0
pong xs n is ping (mend 0 (mul n 10) xs) (dec n)

seven 0 xs acc is acc
seven n xs acc is
  weave s is add (ping xs 3) (first xs else 0)
  seven (dec n) (mend 1 n xs) (add acc s)

# 8. The state is a pair, and the fold in the helper takes the pair apart.
walk xs is
  under 3
    through braid ((b, k) i gives (mend i k b, inc k)) (xs, 5)
    through latter

eight 0 xs acc is acc
eight n xs acc is
  weave s is add (walk xs) (first xs else 0)
  eight (dec n) (mend 1 n xs) (add acc s)

[ one 4 [7 8 9] 0
, two 4 [7 8 9] 0
, three 4 (circle [1000]) 0
, four 4 (web [(1000, 1)]) 0
, five 3 (pattern "....\n....") 0
, six 4 [7 8 9] 0
, seven 4 [7 8 9] 0
, eight 4 [7 8 9] 0
]
  as air
  through join " "
`
	const want = `32 28 40 36 12 32 32 60`
	stagedAnswers(t, src, want)
}

// `cells g` answers with a Thread that *is* the grid's cell array, and it was
// on the list of verbs whose answer is freshly built — so where the Thread was
// an argument nothing else held, its storage was handed back after the call,
// and that storage was the grid. The next thing allocated at that size landed
// on top of it: here the `copies`, after which the grid counted no `#` at all.
func TestCountingAGridsCellsDoesNotFreeTheGrid(t *testing.T) {
	const src = `lit g is add 0 (g through cells through count (eq '#'))

check g is
  weave before is lit g
  weave junk is copies (mul (rows g) (cols g)) '!'
  weave after is lit g
  [before, after, len junk]

check (pattern "#..#\n.##.") as air through join " "
`
	const want = `4 4 8`
	stagedAnswers(t, src, want)
}

// Two verbs in the runtime had the same blind spot the loops did. `union` and
// `merge` start from their first argument rather than from nothing, so that
// what comes out shares whatever the second did not touch, and they add to it
// with the insert that writes through anything marked owned — which a set its
// loop owns is, when it reaches them through a helper. These printed 34 where
// a build that copies prints 28: the helper's two extra members had gone into
// the loop's own set. Both borrow their argument now, as a loop does.
func TestUnionAndMergeDoNotAddToTheCollectionTheyWereLent(t *testing.T) {
	const src = `# A set its loop owns, read by a helper that unions something into a copy.
size s is len (union s (circle [777, 778]))

nine 0 s acc is acc
nine n s acc is
  weave k is add (size s) (len s)
  nine (dec n) (insert s n) (add acc k)

# The same for a map and merge.
wide w is len (merge w (web [(777, 1), (778, 2)]))

ten 0 w acc is acc
ten n w acc is
  weave k is add (wide w) (len w)
  ten (dec n) (put w n n) (add acc k)

[nine 4 (circle [1000]) 0, ten 4 (web [(1000, 1)]) 0] as air through join " "
`
	const want = `28 28`
	stagedAnswers(t, src, want)
}

// TestTwineSeedFoldLeavesTheCallerAlone runs the handed-over pair fold, and
// checks both that it writes through where it may and that a caller who keeps
// the original still sees it unchanged.
func TestTwineSeedFoldLeavesTheCallerAlone(t *testing.T) {
	src := `
roll t c is
  channel step (acc, n) i is (mend i n acc, add n c)
  under (len t) | braid step (t, 0) | (former)
again t is [1 2 3] | braid (acc c : roll acc c) t
start is [5 5 5 5]
kept is roll start 10
join " " [air (again start), air kept, air start]
`
	got := compileAndRun(t, "pairseed.weave", src, "")
	want := "[0 3 6 9] [0 10 20 30] [5 5 5 5]\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
