package build_test

import "testing"

// A call back into the caller's own recursion that answers a Power runs in a
// region of its own (callregion.go): a backtracking search's branches go back
// as each one returns.

// Two functions that call each other building boards; a caller that reads its
// argument again after the call; a top-level value first reached inside the
// recursion; a remembered recursion, which is left alone; a function handed
// in; a Spirit from a search that stops early; text and a Web built inside
// with a number out; a Knot out; and a pair out, which is not a Power and
// gets no region. The answers are the ones the compiler gave before.
func TestARecursiveCallInARegionAnswersAsBefore(t *testing.T) {
	const src = `n is 9

# 1. Two functions that call each other, building boards.
safe board row c is under row through all (r gives (pick (eq c (nth r board else 0)) Shadow (neq (abs (sub c (nth r board else 0))) (sub row r))))
place board row where eq row n is 1
place board row is tryc board row 0
tryc board row c where eq c n is 0
tryc board row c is add (pick (safe board row c) (place (mend row c board) (inc row)) 0) (tryc board row (inc c))

# 2. The caller reads its argument again after the call.
total xs i where eq i 6 is sum xs
total xs i is add (total (mend i 9 xs) (inc i)) (nth i xs else 0)

# 3. A top-level value first reached inside the recursion.
table is under 50 through bend (i gives join "" [air i, "x"])
deep k where eq k 0 is 0
deep k is add (len (nth (mod k 50) table else "")) (deep (dec k))

# 4. Remembered recursion is left alone.
remember paths r c where or (eq r 0) (eq c 0) is 1
paths r c is add (paths (dec r) c) (paths r (dec c))

# 5. A function handed in.
fold2 f k where eq k 0 is 0
fold2 f k is add (f k) (fold2 f (dec k))

# 6. The answer is a Spirit, from a search that returns early.
found board row where eq row 6 is Light
found board row is under 6 through any (c gives and (safe board row c) (found (mend row c board) (inc row)))

# 7. Text built inside, a number out; a Web built inside, its size out.
words k where eq k 0 is 0
words k is add (len (join "-" (copies k "ab"))) (words (dec k))
webs k where eq k 0 is 0
webs k is add (len (under k through braid (w i gives put w (i, k) i) (web []))) (webs (dec k))

# 8. A Knot out, and a pair out (not a Power: no region).
walk k where eq k 0 is knot 0 0
walk k is shift (knot 1 (len (copies k 0))) (walk (dec k))
both k where eq k 0 is (0, [])
both k is
  weave (a, b) is both (dec k)
  (add a k, weld [k] b)

[ air (place (copies n 0) 0)
, air (total [1 2 3 4 5 6] 0)
, air (deep 300)
, air (paths 16 16)
, air (fold2 (k gives mul k k) 200)
, air (found (copies 6 0) 0)
, air (words 200)
, air (webs 60)
, air (walk 100)
, air (both 30)
]
  through join "\n"
`
	const want = `352
75
840
601080390
2686700
Light
60100
1830
knot 100 5050
(465, [1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30])`
	stagedAnswers(t, src, want)
}

// N-queens on twelve written as two functions that call each other — no fold
// for a region to sit in — held a board for every node of the search: 107 MB.
func TestABacktrackingSearchHandsBackItsBranches(t *testing.T) {
	got, finished := runCapped(t, "queens.weave", `# queens: a recursion over the columns by hand, no fold at all
n is 12
safe board row c is under row through all (r gives (pick (eq c (nth r board else 0)) Shadow (neq (abs (sub c (nth r board else 0))) (sub row r))))
place board row where eq row n is 1
place board row is tryc board row 0
tryc board row c where eq c n is 0
tryc board row c is add (pick (safe board row c) (place (mend row c board) (inc row)) 0) (tryc board row (inc c))
place (copies n 0) 0
`, "", 32)
	if !finished {
		t.Fatalf("stopped at the ceiling: the search keeps every branch\n%s", got)
	}
	if got != "14200" {
		t.Errorf("got %s, want 14200", got)
	}
}
