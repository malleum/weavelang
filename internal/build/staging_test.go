package build_test

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
)

// What a loop, a flow or a search keeps across its turns in staging blocks
// must not outlive it. These are the programs that showed why: each is
// compiled with regions and without, and the two must agree with each other
// and with the answer written down, which is the one both gave once they did.

// A loop that carries a growing collection copies it out of its region now and
// then, and tells what to copy by address: storage taken since the loop's mark
// is the region's, and the rest is older and is left alone. A block sitting on
// a free list when the loop starts breaks that — it was allocated before the
// mark, so what a turn builds in it looks old, is not copied, and loses what it
// points to at the release. The first loop here leaves the trie nodes its
// inserts replaced on the lists; the second used to build its map out of them
// and crash. The lists are emptied as an evacuating region opens.
func TestTwoCarryingLoopsInARowDoNotShareFreedBlocks(t *testing.T) {
	const src = `n is 60000

fill i s where eq i n is len s
fill i s is fill (inc i) (insert s (mod (mul i 7919) 1000003, mod i 5))

heavy i w where eq i n is w through vals through sum
heavy i w is heavy (inc i) (tend w (mod i 50021, mod i 3) 0 (add i))

[air (fill 0 (circle [])), air (heavy 0 (web []))] through join "\n"
`
	const want = `60000
1799970000`
	stagedAnswers(t, src, want)
}

// The inner loop carries a Web and answers with what is in it; the outer loop
// keeps every answer. What the inner loop carried lived in staging blocks
// outside the arena, and its answer pointed into them — and they pointed at
// text the outer turn had built, which the outer loop's evacuation could not
// see through a block it took for old. This printed a wrong total. A loop now
// copies its answer out of its staging blocks as it returns, and frees them.
func TestACarryingLoopInsideAnotherLeavesNothingStaged(t *testing.T) {
	const src = `n is 2

# The inner loop carries a Web that grows, and answers with what is in it.
inner i lim tag w where eq i lim is items w
inner i lim tag w is inner (add i 1) lim tag (put w (i, mod i 7) [tag, air i])

# The outer loop carries a Thread of what the inner loops answered, each of
# which holds text built in the outer turn.
outer round acc where eq round n is acc
outer round acc is
  weave tag is join "-" [air round, air (mul round round)]
  weave got is inner 0 60000 tag (web [])
  outer (inc round) (weld acc [got])

check got is got as (((a, b), v) gives add a (v as len through sum)) through sum

outer 0 [] as check through sum
`
	const want = `3600877780`
	stagedAnswers(t, src, want)
}

// The same for the four searches, each called from a loop that keeps what they
// answer: every state holds a Thread the calling turn built, which a state
// kept in the search's staging blocks went on pointing at after the turn's
// storage was released. This crashed. A search now copies the states in its
// answer out of its staging blocks when it finishes, and frees them.
func TestASearchInsideACarryingLoopLeavesNothingStaged(t *testing.T) {
	const src = `n is 5

# A search whose states carry a Thread built in the turn that called it.
step (i, t) is [(1, (inc i, t)), (1, (add i 2, t))]

hunt round is
  weave tag is span 1 200 as (mul round)
  waygate step (0, tag) ((i, t) gives eq 3000 i) else []

near round is
  weave tag is span 1 50 as (add round)
  reach ((i, t) gives pick (gt 400 i) [] [(inc i, t)]) (0, tag) through members

costs round is
  weave tag is span 1 50 as (add round)
  skim ((i, t) gives pick (gt 400 i) [] [(1, (inc i, t))]) (0, tag) through items

groups round is
  weave tag is span 1 20 as (add round)
  clumps ((i, t) gives pick (gt 300 i) [] [(add i 3, t)]) [(0, tag), (1, tag), (2, tag), (3, tag)]

outer round acc where eq round n is acc
outer round acc is
  outer (inc round) (weld acc [(hunt round, near round, costs round, groups round)])

tally (path, seen, dist, parts) is
  [ path as ((i, t) gives add i (sum t)) through sum
  , seen as ((i, t) gives add i (len t)) through sum
  , dist as (((i, t), c) gives add c (sum t)) through sum
  , parts as (g gives g as ((i, t) gives add i (sum t)) through sum) through sum
  ]
    through sum

outer 0 [] as tally through sum
`
	const want = `317239040`
	stagedAnswers(t, src, want)
}

// And for a fused `flow` that carries its seed, called from a loop and from a
// fold that keep a window on what it answers.
func TestAFlowInsideACarryingLoopLeavesNothingStaged(t *testing.T) {
	const src = `n is 10

grow xs is xs as inc through weld [(len xs)]

look round is flow grow (span 1 (add 3000 round)) through nth 200 else []

outer round acc where eq round n is acc as sum through sum
outer round acc is outer (inc round) (weld acc [(look round through drop 100 through take 50)])

# The same flow, answering inside a fold that keeps a Thread of what it answered.
kept is under n as (r gives sum (take 3 (look r))) through sum

[outer 0 [], kept] as air through join " "
`
	const want = `162750 6060`
	stagedAnswers(t, src, want)
}

func stagedAnswers(t *testing.T, src, want string) {
	t.Helper()
	for _, o := range []build.Options{{}, {DisableRegions: true}, {DisableInPlace: true}} {
		got := strings.TrimRight(runWith(t, "staged.weave", src, "", o), "\n")
		if got != want {
			t.Errorf("regions off %v, in place off %v:\ngot  %s\nwant %s", o.DisableRegions, o.DisableInPlace, got, want)
		}
	}
}

// A binding that hands a loop's collection on writes through it, and these are
// the eight ways that could show: the old name read again, a caller's set
// handed in twice, two bindings in a row, a Thread read back in a ward arm,
// every turn's set kept, the answer used again by the caller, and a map big
// enough for its loop to be evacuated many times over. The answers are the
// ones a build that copies on every update gives.
func TestABindingThatHandsACollectionOnAnswersAsACopyWould(t *testing.T) {
	const src = `n is 20000

# 1. The plain shape: a binding hands the set on, the answer is something else.
fill i s where eq i n is len s
fill i s is
  weave s2 is insert s (mod (mul i 7919) 1000003, mod i 5)
  fill (inc i) s2

# 2. The old name is read after the binding, so the update must copy.
stale i s acc where eq i 200 is acc
stale i s acc is
  weave s2 is insert s i
  stale (inc i) s2 (add acc (add (len s) (len s2)))

# 3. A caller's set is handed in twice and must not change under it.
grow i lim s where eq i lim is Held s
grow i lim s is
  weave s2 is insert s (i, i)
  pick (member s2 (neg 1, neg 1)) Stilled (grow (inc i) lim s2)

base is circle [(1000, 1000), (2000, 2000)]

twice is
  weave a is grow 0 50 base else circle []
  weave b is grow 100 130 base else circle []
  [len base, len a, len b, len (insert a (5000, 5000)), len a]

# 4. Two bindings in a row, and a read of the middle one.
chain i w where eq i 300 is w through items through len
chain i w is
  weave w2 is put w i (mul i i)
  weave w3 is put w2 (neg i) (get w2 i else 0)
  chain (inc i) w3

# 5. A Thread written through a binding, read back, in a ward arm.
bump i t where eq i 5000 is sum t
bump i t is
  weave t2 is mend (mod i 97) i t
  ward nth (mod i 97) t2
    Held v where even v gives bump (inc i) t2
    Held _ gives
      weave t3 is mend (mod (inc i) 97) 1 t2
      bump (inc i) t3
    Stilled gives 0

# 6. Snapshots: every turn's set is kept, so nothing may write through.
snaps i s acc where eq i 40 is acc as len through sum
snaps i s acc is
  weave s2 is insert s i
  snaps (inc i) s2 (weld acc [s2])

# 7. The answer is the set itself, and the caller goes on using it.
gather i s where eq i 60 is s
gather i s is
  weave s2 is insert s (mod (mul i 31) 17)
  gather (inc i) s2

after is
  weave g is gather 0 (circle [])
  weave h is insert g 999
  [len g, len h, len (gather 0 g)]

# 8. Big enough that the loop's region is evacuated many times.
heavy i w where eq i n is w through vals through sum
heavy i w is
  weave w2 is tend w (mod i 50021, mod i 3) 0 (add i)
  heavy (inc i) w2

[ air (fill 0 (circle []))
, air (stale 0 (circle []) 0)
, air twice
, air (chain 0 (web []))
, air (bump 0 (copies 97 0))
, air (snaps 0 (circle []) [])
, air after
, air (heavy 0 (web []))
]
  through join "\n"
`
	const want = `20000
40000
[2 52 32 53 52]
599
475345
820
[17 18 17]
199990000`
	stagedAnswers(t, src, want)
}

// A Held of a Thread, or of text, is that value where it stands with its tag
// moved aside, not a box — and an evacuation that took every unboxed Hold for
// an immediate did not follow the pointer in it. Each loop here carries one
// across five hundred turns at a time while the turns build and drop a good
// deal, so the region is released under it many times. The second total came
// out 27763.
func TestAHeldCollectionCarriedAcrossTurnsIsCopiedWithItsLoop(t *testing.T) {
	const src = `n is 4000

# A Hold of a Thread carried across turns, replaced only now and then, while
# every turn builds and drops plenty.
go i h acc where eq i n is add acc (h else [] through sum)
go i h acc is
  weave junk is span 1 2000 as (mul i) through sum
  weave h2 is pick (eq 0 (mod i 500)) (Held (span i (add i 300))) h
  go (inc i) h2 (add acc (mod (add junk (h2 else [] through len)) 1000))

# The same held text, and a held pair.
talk i h acc where eq i n is add acc (h else "" through len)
talk i h acc is
  weave junk is span 1 2000 as air through join ","
  weave h2 is pick (eq 0 (mod i 500)) (Held (join "-" [air i, air (mul i i)])) h
  talk (inc i) h2 (add acc (add (mod (len junk) 7) (h2 else "" through len)))

[go 0 Stilled 0, talk 0 Stilled 0] as air through join "\n"
`
	const want = `2302650
51013`
	stagedAnswers(t, src, want)
}

// A loop that writes through a board it owns keeps the board's buffer outside
// its region and hands each turn's storage back. That is only sound when a
// slot holds no pointer: here each row is a Thread built in the turn that
// writes it, and each cell some text, so the buffer would be left pointing at
// storage the turn released. The first total came out 315945. Such a board is
// carried by copying instead.
func TestABoardOfRowsWrittenThroughKeepsTheRowsItWasGiven(t *testing.T) {
	const src = `n is 3000

# A board of rows, written through one row a turn; each new row is built in
# the turn that writes it.
step i rows where eq i n is rows as sum through sum
step i rows is step (inc i) (mend (mod i 5) (span i (add i 20)) rows)

# The same with a Pattern of text cells.
paint i g where eq i n is g through cells as len through sum
paint i g is paint (inc i) (place g (knot (mod i 3) (mod i 4)) (join "" (copies (mod i 9) "x")))

[air (step 0 (copies 5 [0])), air (paint 0 (warp (k gives "") 3 4))] through join "\n"
`
	const want = `315735
39`
	stagedAnswers(t, src, want)
}

// Two things used to be done to a value the first time it was asked for
// something, and done to the value itself: a packed Thread was unpacked for a
// verb that wanted an array of Values, and a flat map was given its trie for a
// persistent update. Either way an old object ended up pointing at storage
// taken at the moment of asking — and asked inside a pipeline that hands its
// turns back, that storage went with the turn. Here a parsed Thread is welded
// onto once a turn and a map made at the top is `put` into once a turn; the
// Thread used to sum to 41 afterwards, and the totals were wrong with it.
func TestAValueAskedInsideALoopIsNotRewrittenThere(t *testing.T) {
	const src = `xs is earths "5 3 1 4 2 9 8 7"

# Every turn welds one more onto the same packed Thread and adds it up.
welded is span 1 3000 as (i gives weld xs [i, i] through sum) through sum

base is web [(0, 0), (1, 10), (2, 20)]

# Every turn makes a new map from the same one, the persistent way.
keyed is span 1 3000 as (i gives put base (add 10 (mod i 7)) i through vals through sum) through sum

[welded, sum xs, keyed, base through vals through sum] as air through join " "
`
	const want = `9120000 39 4591500 30`
	stagedAnswers(t, src, want)
}
