package build_test

import (
	"strings"
	"testing"
)

// A Knot is a pair of numbers and a program already treats it as a vector;
// until now there was no way to say so. Adding a step to a position meant
// taking both Knots apart, adding the halves and building a third — four names
// for one idea, and the most-written boilerplate in any grid program.
func TestKnotVectors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"shift", `air (shift (knot 1 2) (knot 10 20))`, "knot 11 22"},
		{"shift by nothing", `air (shift (knot 0 0) (knot 3 4))`, "knot 3 4"},
		{"shift backwards", `air (shift (knot (neg 1) (neg 2)) (knot 3 4))`, "knot 2 2"},
		{"shift off the grid is still a knot", `air (shift (knot (neg 5) 0) (knot 1 1))`, "knot -4 1"},
		{"kscale", `air (kscale 3 (knot 2 (neg 1)))`, "knot 6 -3"},
		{"kscale by zero", `air (kscale 0 (knot 9 9))`, "knot 0 0"},
		{"a direction becomes a distance",
			`air (kscale 3 (knot 0 1) | shift _ (knot 5 5))`, "knot 5 8"},

		// The bridge back from a sparse set to a Pattern: how big the grid
		// would have to be.
		{"extent", `air (extent [knot 3 1, knot 0 7, knot 5 2])`, "Held (knot 0 1, knot 5 7)"},
		{"extent of one", `air (extent [(knot 2 2)])`, "Held (knot 2 2, knot 2 2)"},
		{"extent of nothing", `air (extent [])`, "Stilled"},
		{"extent takes negatives", `air (extent [knot (neg 3) 0, knot 1 (neg 4)])`, "Held (knot -3 -4, knot 1 0)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "knots.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A ray, and `windows` in two dimensions. Both are otherwise a hand-written
// loop with an `inb` test in it.
func TestRaysAndPatches(t *testing.T) {
	const grid = "g is pattern \"abcde\\nfghij\\nklmno\"\n\n"
	cases := []struct{ name, src, want string }{
		// The starting knot is not one of them: a ray is what you can see from
		// where you are, and you are not in your own line of sight.
		{"east", `air (cast g (knot 1 1) (knot 0 1))`, "[(knot 1 2) (knot 1 3) (knot 1 4)]"},
		{"north", `air (cast g (knot 1 1) (knot (neg 1) 0))`, "[(knot 0 1)]"},
		{"diagonal", `air (cast g (knot 0 0) (knot 1 1))`, "[(knot 1 1) (knot 2 2)]"},
		{"off the edge at once", `air (cast g (knot 0 0) (knot (neg 1) 0))`, "[]"},
		{"from outside the grid", `air (cast g (knot 9 9) (knot 0 1))`, "[]"},
		// A direction of nothing would make the loop run for ever.
		{"no direction at all", `air (cast g (knot 1 1) (knot 0 0))`, "[]"},
		{"a knight's move", `air (cast g (knot 0 0) (knot 1 2))`, "[(knot 1 2) (knot 2 4)]"},

		{"patches has the right shape", `air (shape (patches 2 g))`, "(2, 4)"},
		{"the first patch", `air (cells (patches 2 g) | first | otherwise g | cells)`, "[a b f g]"},
		{"the last patch", `air (cells (patches 2 g) | last | otherwise g | cells)`, "[i j n o]"},
		{"a patch as wide as the grid", `air (shape (patches 3 g))`, "(1, 3)"},
		{"a patch too big", `air (shape (patches 4 g))`, "(0, 0)"},
		{"a patch of one is the grid again", `air (shape (patches 1 g))`, "(3, 5)"},
		{"a patch of nothing", `air (shape (patches 0 g))`, "(0, 0)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "cast.weave", grid+tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The shoelace formula and Pick's theorem: how much ground a closed loop
// covers, and how many whole cells lie strictly inside it. Two verbs because a
// puzzle asks two questions of the same loop.
func TestAreaAndEnclose(t *testing.T) {
	const sq = "sq is [knot 0 0, knot 0 3, knot 3 3, knot 3 0]\n\n"
	cases := []struct{ name, src, want string }{
		{"a square", `air (area sq)`, "9"},
		{"inside a square", `air (enclose sq)`, "4"},
		// Winding the other way must not change either answer.
		{"wound the other way", `air (area (unwind sq))`, "9"},
		{"inside, wound the other way", `air (enclose (unwind sq))`, "4"},
		{"a triangle", `air (area [knot 0 0, knot 0 4, knot 4 0])`, "8"},
		{"inside a triangle", `air (enclose [knot 0 0, knot 0 4, knot 4 0])`, "3"},
		// A boundary that doubles back has no area, and nothing inside it.
		{"a line", `air (area [knot 0 0, knot 0 5, knot 0 0])`, "0"},
		{"nothing inside a line", `air (enclose [knot 0 0, knot 0 5, knot 0 0])`, "0"},
		{"too few knots", `air (area [(knot 1 1)])`, "0"},
		{"nothing at all", `air (enclose [])`, "0"},
		// The whole is the inside plus the boundary itself, which is why the
		// two are separate verbs rather than one with a flag.
		{"inside plus boundary", `air (add (enclose sq) (len sq))`, "8"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "area.weave", sq+tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Everything that needs the extended Euclidean algorithm, which is error-prone
// to write under time pressure and identical every time.
func TestModularArithmetic(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"modpow", `air (modpow 2 10 1000)`, "24"},
		// `pow` would have overflowed an Earth long before this finished.
		{"modpow past what pow could do", `air (modpow 3 200 1000000007)`, "136318165"},
		{"modpow of zero exponent", `air (modpow 7 0 13)`, "1"},
		{"modpow by one", `air (modpow 7 5 1)`, "0"},
		{"modpow by zero", `air (modpow 7 5 0)`, "0"},
		{"modpow of a negative base", `air (modpow (neg 2) 3 5)`, "2"},

		// A modular inverse genuinely may not exist, which is a fact about the
		// numbers rather than a mistake — hence the Hold.
		{"minv", `air (minv 3 11)`, "Held 4"},
		{"minv when they share a factor", `air (minv 4 8)`, "Stilled"},
		{"minv of one", `air (minv 1 7)`, "Held 1"},
		{"minv undoes multiplication",
			`air (minv 3 11 | otherwise 0 | mul 3 | mod _ 11)`, "1"},

		{"crt", `air (crt [(2, 3), (3, 5), (2, 7)])`, "Held (23, 105)"},
		// The moduli are not required to be coprime, because the puzzles that
		// need this do not supply coprime ones.
		{"crt with a common factor", `air (crt [(1, 4), (3, 6)])`, "Held (9, 12)"},
		{"crt with another", `air (crt [(2, 4), (4, 6)])`, "Held (10, 12)"},
		{"crt when they disagree", `air (crt [(0, 4), (1, 6)])`, "Stilled"},
		{"crt of one", `air (crt [(3, 5)])`, "Held (3, 5)"},
		{"crt of nothing", `air (crt [])`, "Held (0, 1)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "mod.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Binary search, both halves the way every other pair here has both: where a
// value is, and where it would go.
func TestBinarySearch(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"bidx", `air (bidx 7 [1, 3, 5, 7, 9])`, "Held 3"},
		{"bidx at the front", `air (bidx 1 [1, 3, 5, 7, 9])`, "Held 0"},
		{"bidx at the back", `air (bidx 9 [1, 3, 5, 7, 9])`, "Held 4"},
		{"bidx of a miss", `air (bidx 4 [1, 3, 5, 7, 9])`, "Stilled"},
		{"bidx of nothing", `air (bidx 1 [])`, "Stilled"},
		{"bidx agrees with idx", `eq (idx 7 [1, 3, 5, 7, 9]) (bidx 7 [1, 3, 5, 7, 9])`, "Light"},
		{"bidx on text", `air (bidx "c" ["a", "b", "c"])`, "Held 2"},

		// There is always an answer, including at either end, so it is an
		// Earth rather than a Hold.
		{"bisect into the middle", `air (bisect 4 [1, 3, 5, 7, 9])`, "2"},
		{"bisect before everything", `air (bisect 0 [1, 3, 5, 7, 9])`, "0"},
		{"bisect after everything", `air (bisect 99 [1, 3, 5, 7, 9])`, "5"},
		{"bisect of nothing", `air (bisect 5 [])`, "0"},
		// Ties go to the left, so it answers the position of the first one.
		{"bisect on a value that is there", `air (bisect 5 [1, 3, 5, 7, 9])`, "2"},
		{"bisect among repeats", `air (bisect 5 [1, 5, 5, 5, 9])`, "1"},
		// What it is for: the count below a bound, in log time.
		{"bisect counts what is below", `air (bisect 50 (span 1 100))`, "49"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "bsearch.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Deciding one number is a test; producing every prime in order is a sieve.
// They are not the same problem done differently, so they are written apart.
//
// `isprime` is trial division by the small primes — which settles most
// composites for the price of sixteen remainders — and then Miller-Rabin in
// Montgomery form over a base set chosen by size. Both base sets are proved, so
// nothing here is probabilistic: three bases decide everything below
// 4,759,123,141 and seven decide every number an Earth can hold.
func TestIsPrimeDecides(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"the small ones", `air ([0, 1, 2, 3, 4, 5] | bend isprime)`,
			"[Shadow Shadow Light Light Shadow Light]"},
		{"a negative", `isprime (neg 7)`, "Shadow"},
		{"a square of a small prime", `isprime 1849`, "Shadow"},

		// Strong pseudoprimes to base 2. A test that used base 2 alone would
		// call every one of these prime.
		{"base-2 liars", `air ([2047, 3277, 4033, 4681, 8321] | bend isprime)`,
			"[Shadow Shadow Shadow Shadow Shadow]"},
		// A Carmichael number passes Fermat's test for every witness coprime
		// to it, which is why this is Miller-Rabin and not Fermat.
		{"a Carmichael number", `isprime 561`, "Shadow"},
		// The smallest composite that fools bases 2, 3, 5 and 7 together —
		// which is why the small base set here is {2, 7, 61} rather than those.
		{"the classic four-base liar", `isprime 3215031751`, "Shadow"},

		// Either side of the boundary where the base set changes.
		{"just below the boundary", `air ([4759123139, 4759123141] | bend isprime)`,
			"[Shadow Shadow]"},
		{"just above it", `air ([4759123151, 4759123153] | bend isprime)`,
			"[Light Light]"},

		{"large primes", `air ([1000000007, 2147483647, 67280421310721] | bend isprime)`,
			"[Light Light Light]"},
		{"a large semiprime", `isprime 1000000016000000063`, "Shadow"},
		// The largest prime an Earth can hold, and the largest Earth — which
		// is 2^63 - 1 and composite.
		{"the largest prime an Earth holds", `isprime 9223372036854775783`, "Light"},
		{"the largest Earth", `isprime 9223372036854775807`, "Shadow"},

		// The two verbs have to agree, since one is a sieve and the other is a
		// test and nothing else forces them to.
		{"the sieve and the test agree",
			`primes | takewhile (lt 5000) | all isprime`, "Light"},
		{"and the other way",
			`span 2 5000 | sift isprime | len | eq (primes | takewhile (lt 5000) | len)`, "Light"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "isprime.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// `primes` is endless, like `flow` and `wheel`: the loop holds one prime at a
// time and something downstream has to stop it. It is a segmented sieve, so a
// walk to the millionth prime costs one block and the base primes rather than a
// million Earths.
func TestPrimesIsAnEndlessSieve(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"take", `air (primes | take 10)`, "[2 3 5 7 11 13 17 19 23 29]"},
		{"takewhile", `air (primes | takewhile (lt 30))`, "[2 3 5 7 11 13 17 19 23 29]"},
		{"how many below a thousand", `air (primes | takewhile (lt 1000) | len)`, "168"},
		{"their sum", `air (primes | takewhile (lt 100) | sum)`, "1060"},
		{"seek", `air (primes | seek (gt 1000))`, "Held 1009"},
		{"nth", `air (primes | nth 999)`, "Held 7919"},
		{"first", `air (primes | first)`, "Held 2"},
		{"idx", `air (primes | idx 13)`, "Held 5"},
		{"has", `primes | has 97`, "Light"},
		{"a stage in between", `air (primes | sift (n : eq 1 (mod n 4)) | take 5)`, "[5 13 17 29 37]"},
		{"bent first", `air (primes | bend (mul 2) | take 5)`, "[4 6 10 14 22]"},
		{"any", `primes | any (gt 100)`, "Light"},
		// It crosses its block boundary without a seam, which is the one thing
		// a segmented sieve can get wrong.
		{"across a block boundary", `air (primes | takewhile (lt 200000) | len)`, "17984"},
		{"the millionth prime", `air (primes | nth 999999)`, "Held 15485863"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "primes.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
