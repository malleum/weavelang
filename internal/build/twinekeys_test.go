package build_test

import "testing"

// A set or map keyed by a small Twine of immediates — `(position, heading)`,
// the commonest state in Advent of Code — goes in the flat table now, packed
// into one word (TWINE_KEY in the runtime). These hold it to what the trie
// answered.

// A walk keeping (Knot, Earth) states; every shape — two Earths, three, two
// Knots, a Fire and an Earth, a Spirit and a Knot — with negative parts; a
// part too large for its field arriving after the table is packed, which
// sends the map to the trie partway through; taking out, asking, union, inter
// and diff; values that are not immediates; freq, group and dupe on Twines;
// equality; and listing in ascending order, which the packed word gives by
// construction. The answers are the ones the compiler gave when every Twine
// key went through the trie.
func TestTwineKeysAnswerAsTheTrieDid(t *testing.T) {
	const src = `n is 3000

digest xs is xs through air through md5 through fires as ord through sum

# 1. A walk that keeps (position, heading): the shape this is for.
walk i k d seen where eq i n is seen
walk i k d seen is
  weave d2 is mod (add d (mod (mul i 7) 3)) 4
  weave k2 is shift (nth d2 dirs4 else knot 0 0) k
  walk (inc i) k2 d2 (insert seen (k2, d2))

# 2. Every shape: two Earths, three Earths, two Knots, a Fire and an Earth, a
#    Spirit and a Knot, and negative parts.
duos is under n through braid (s i gives insert s (mod (mul i 31) 97, neg (mod i 13))) (circle [])
triples is under n through braid (s i gives insert s (mod i 7, mod (mul i 3) 11, neg (mod i 5))) (circle [])
knots2 is under n through braid (s i gives insert s (knot (mod i 9) (neg (mod i 4)), knot (mod i 3) 2)) (circle [])
letters is under n through braid (w i gives put w (spark (add 97 (mod i 26)), mod i 3) i) (web [])
flags is under n through braid (s i gives insert s (even (div i 7), knot (mod i 5) (mod i 2))) (circle [])

# 3. Parts too large for their field, arriving after the table is packed:
#    the map has to move to the trie and keep everything.
mixed is
  under n
    through braid (s i gives insert s (pick (eq i 2000) (mul 9_000_000_000 i) (mod i 50), mod i 3)) (circle [])

# 4. Taking out, asking, and the set operations.
thinned is under 200 through braid (s i gives remove s (mod i 97, neg (mod i 13))) duos
asked is under 400 through count (i gives member duos (mod i 97, neg (mod i 13)))
ops is (union duos thinned through len, inter duos thinned through len, diff duos thinned through len)

# 5. Values that are not immediates, which no flat table holds.
tabled is under 300 through braid (w i gives put w (mod i 17, mod i 4) [i, inc i]) (web [])

# 6. Counting, grouping, and a repeat found by a Web.
counted is under n through bend (i gives (mod i 6, mod i 4)) through freq
grouped is under 500 through group (i gives (mod i 5, even i))
again is under n through bend (i gives (mod (mul i i) 37, mod i 2)) through dupe

[ air (walk 0 (knot 0 0) 0 (circle []) through len)
, air (walk 0 (knot 0 0) 0 (circle []) through members through digest)
, air (duos through members through digest)
, air (triples through members through digest)
, air (knots2 through members through digest)
, air (letters through items through digest)
, air (flags through members through digest)
, air (mixed through len)
, air (mixed through members through digest)
, air (thinned through len)
, air (asked)
, air ops
, air (tabled through items through digest)
, air (counted through items through digest)
, air (grouped through items through digest)
, air (again through air through len)
, air (eq duos (circle (members duos)))
, air (get letters ('c', 2) else 0)
, air (member knots2 (knot 0 0, knot 0 2))
]
  through join "\n"
`
	const want = `12
2142
2260
2212
2400
2407
2175
151
2262
1061
400
(1261, 1061, 200)
2350
2210
2292
21
Light
2966
Light`
	stagedAnswers(t, src, want)
}

// A flat table's arrays used to be malloc'd, and nothing gave one back when
// its map died — so a loop that built a fresh map every turn kept all of
// them: 190 MB for this one, which ends holding nothing. They come from the
// arena now, and a region's release takes them with the rest of the turn. The
// second is the same with Twine keys, which used to be trie nodes in the arena
// and would have started leaking the moment they went flat.
func TestAMapBuiltEveryTurnIsHandedBack(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"Earth keys", `go i acc where eq i 3000 is acc
go i acc is go (inc i) (add acc (under 2000 through braid (w j gives put w j i) (web []) through len))

go 0 0
`},
		{"Twine keys", `go i acc where eq i 3000 is acc
go i acc is go (inc i) (add acc (under 2000 through braid (w j gives insert w (knot j (mod j 3), mod i 4)) (circle []) through len))

go 0 0
`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, finished := runCapped(t, "maps.weave", c.src, "", 32)
			if !finished {
				t.Fatalf("stopped at the ceiling: a map's table outlives its turn\n%s", got)
			}
			if got != "6000000" {
				t.Errorf("got %s, want 6000000", got)
			}
		})
	}
}
