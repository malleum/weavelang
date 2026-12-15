package build_test

import (
	"strings"
	"testing"
)

// `tend` hashes its key once now, for the lookup and the store both, and the
// trie compares and hashes numbers, characters and knots without a call. This
// is every kind of key through both: maps shared between branches, so every
// tend is persistent; maps grown in a loop past the flat table; a map kept
// from before a loop and read after it. The answer is the one the compiler
// gave before the change.
func TestTendHashesItsKeyOnce(t *testing.T) {
	const src = `# tend over every kind of key, in maps that stay small, grow past the flat
# table, are shared between branches, and are updated in place in a loop.

digest w is items w | air | md5

# 1. Branching: the map is shared, so every tend is persistent.
walk d bag where eq d 0 is [bag]
walk d bag is
  weld (walk (dec d) (tend bag (mod d 7) 0 inc)) (walk (dec d) (tend bag (add 100 (mod d 5)) 0 (add 2)))

# 2. A loop: the map is owned, and grows into the thousands.
grow i w where eq i 5000 is w
grow i w is grow (inc i) (tend w (mod (mul i 7919) 1237) 0 (add i))

spots i w where eq i 3000 is w
spots i w is spots (inc i) (tend w (knot (mod i 31) (mod (mul i 3) 17)) 1 (v gives mod (mul v 3) 1000003))

duos i w where eq i 3000 is w
duos i w is duos (inc i) (tend w (mod i 37, mod i 11) 0 inc)

names i w where eq i 2000 is w
names i w is names (inc i) (tend w (air (mod i 97)) "" (s gives take 9 (weld "x" s)))

kinds i w where eq i 2000 is w
kinds i w is kinds (inc i) (tend w (spark (add 97 (mod i 26))) 0 inc)

# 3. A map kept from before a loop, read after it went on.
before is grow 0 (web [])
after is tend before 5 0 (add 1000000)

leaves is walk 9 (web [(0, 0)])

[ air (len leaves)
, air (sum (leaves as (digest this | len)))
, digest (first leaves else web [])
, digest (last leaves else web [])
, digest (grow 0 (web []))
, digest (spots 0 (web []))
, digest (duos 0 (web []))
, digest (names 0 (web []))
, digest (kinds 0 (web []))
, air (get before 5 else 0)
, air (get after 5 else 0)
] | join " "
`
	got := strings.TrimSpace(compileAndRun(t, "tend.weave", src, ""))
	const want = "512 16384 65c83e3387c09e50ff80a59e8cdc4325 0ac46a4edfa265f5ae1a5154e5e0f219 30406e5177aa5742e371cc269ac87df2 4cadce41868542c5a80ee19c1a5eb02d 23a8acf826a89e5a14a55d18f9a65d2c 64cc20f1e07ab4fef02700c7212ebc69 9017bb8331bb67155dd7da4ea3fcfec5 10130 1010130"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
