package build_test

import (
	"strings"
	"testing"
)

// The four verbs that came out of writing programs rather than out of reading
// about puzzles: the other half of `fires`, the two operations on a Thread that
// change its length at a place, and the question `dupe` answers without the
// answer.
func TestVerbsFromPrograms(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// `spell` is `fires` backwards, and the round trip is the whole point:
		// `air` on a Thread of Fires renders `['a' 'b']`, so the old spelling
		// had to `join ""` to undo its own rendering.
		{"spell", `spell (fires "hello")`, "hello"},
		{"spell is the inverse of fires", `"hello" | fires | spell`, "hello"},
		{"spell keeps multi-byte characters whole", `"naïve — ok" | fires | spell`, "naïve — ok"},
		{"spell of nothing", `neq "x" (spell [])`, "Light"},
		{"spell after a change", `"abc" | fires | unwind | spell`, "cba"},

		// `tuck` and `pluck` follow `mend`'s rule for an index nothing is at:
		// leave the Thread alone. `tuck` takes one past the end, because
		// putting something after the last element is the useful half.
		{"tuck at the front", `air (tuck 0 9 [1, 2, 3])`, "[9 1 2 3]"},
		{"tuck in the middle", `air (tuck 1 9 [1, 2, 3])`, "[1 9 2 3]"},
		{"tuck one past the end", `air (tuck 3 9 [1, 2, 3])`, "[1 2 3 9]"},
		{"tuck past that", `air (tuck 9 9 [1, 2, 3])`, "[1 2 3]"},
		{"tuck at a negative position", `air (tuck (neg 1) 9 [1, 2, 3])`, "[1 2 3]"},
		{"tuck into nothing", `air (tuck 0 9 [])`, "[9]"},
		{"pluck the first", `air (pluck 0 [1, 2, 3])`, "[2 3]"},
		{"pluck the middle", `air (pluck 1 [1, 2, 3])`, "[1 3]"},
		{"pluck the last", `air (pluck 2 [1, 2, 3])`, "[1 2]"},
		{"pluck past the end", `air (pluck 9 [1, 2, 3])`, "[1 2 3]"},
		{"pluck the only one", `air (pluck 0 [1])`, "[]"},
		{"pluck from nothing", `air (pluck 0 [])`, "[]"},
		// They undo each other, which is the property worth pinning.
		{"tuck then pluck", `air (pluck 1 (tuck 1 9 [1, 2, 3]))`, "[1 2 3]"},

		{"isuniq of distinct", `isuniq [1, 2, 3]`, "Light"},
		{"isuniq of a repeat", `isuniq [1, 2, 1]`, "Shadow"},
		{"isuniq of nothing", `isuniq []`, "Light"},
		{"isuniq of one", `isuniq [1]`, "Light"},
		{"isuniq agrees with uniq", `eq (len (uniq [3, 1, 3])) (len [3, 1, 3]) | eq (isuniq [3, 1, 3])`, "Light"},
		{"isuniq on text", `isuniq (fires "abc")`, "Light"},
		{"isuniq on repeated text", `isuniq (fires "abca")`, "Shadow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "verbs.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The verbs Advent of Code 2015 wrote for itself before they were verbs. MD5
// is checked at every length its padding treats differently: either side of
// the 56 bytes that fit a length, and of the block boundaries.
func TestVerbsFrom2015(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"md5 of 0 bytes", `md5 (repeat 0 "x")`, "d41d8cd98f00b204e9800998ecf8427e"},
		{"md5 of 1 bytes", `md5 (repeat 1 "x")`, "9dd4e461268c8034f5c8564e155c67a6"},
		{"md5 of 55 bytes", `md5 (repeat 55 "x")`, "04364420e25c512fd958a70738aa8f72"},
		{"md5 of 56 bytes", `md5 (repeat 56 "x")`, "668a72d5ba17f08e62dabcafad6db14b"},
		{"md5 of 57 bytes", `md5 (repeat 57 "x")`, "693037871c4a9d3d8685018905cb530a"},
		{"md5 of 63 bytes", `md5 (repeat 63 "x")`, "7dc2ca208106a2f703567bdff99d8981"},
		{"md5 of 64 bytes", `md5 (repeat 64 "x")`, "c1bb4f81d892b2d57947682aeb252456"},
		{"md5 of 65 bytes", `md5 (repeat 65 "x")`, "1bc932052302d074bdec39795fe00cf6"},
		{"md5 of 119 bytes", `md5 (repeat 119 "x")`, "ab347a5f68c8a443cfcddc633f12c24f"},
		{"md5 of 120 bytes", `md5 (repeat 120 "x")`, "fb98667f98096de92620b64f46e1c5b5"},
		{"md5 of 128 bytes", `md5 (repeat 128 "x")`, "d69cb61a6ee87200676eb0d4b90edbcb"},
		{"md5 of a multi-byte character", `md5 "é"`, "66ddcd97cfdeabb2f6fb8a999b4bc76f"},
		{"md5 of the day 4 example", `md5 "abcdef609043"`, "000001dbbfa3a5c83a2d506429c7b00e"},
		{"factors", `air (factors 360)`, "[2 2 2 3 3 5]"},
		{"factors of a prime", `air (factors 97)`, "[97]"},
		{"factors of a big prime", `air (factors 1_000_000_007)`, "[1000000007]"},
		{"factors of one", `air (factors 1)`, "[]"},
		{"factors below one", `air (factors (neg 12))`, "[]"},
		{"divisors", `air (divisors 36)`, "[1 2 3 4 6 9 12 18 36]"},
		{"divisors of one", `air (divisors 1)`, "[1]"},
		{"divisors of nothing", `air (divisors 0)`, "[]"},
		{"divisors agree with a count", `divisors 786240 | len | air`, "224"},
		{"tend a key that is there", `air (tend (web [("a", 1)]) "a" 0 inc)`, `{"a" : 2}`},
		{"tend a key that is not", `air (tend (web [("a", 1)]) "b" 5 (add 10))`, `{"a" : 1  "b" : 15}`},
		{"tend as a counter", `"abracadabra" | fires | braid (w c : tend w c 0 inc) (web []) | air`, "{a : 5  b : 2  c : 1  d : 1  r : 2}"},
		{"tend handed round", `[(web [(1, 1)])] as tend _ 1 0 (mul 7) | air`, "[{1 : 7}]"},
		{"twist written out", `under 5 | braid (acc i : twist (mod i 3) (add i) acc) (copies 3 0) | air`, "[3 5 2]"},
		{"high fused", `under 10 | bend (n : sub 5 n) | high | air`, "Held 5"},
		{"low fused", `under 10 | bend (n : sub 5 n) | low | air`, "Held -4"},
		{"high of nothing fused", `under 0 | bend inc | high | air`, "Stilled"},
		{"low of text fused", `["pear" "fig" "apple"] | bend upper | low | air`, `Held "APPLE"`},
		{"twist off the end", `air (twist 5 (add 10) [1 2 3])`, "[1 2 3]"},
		{"empty Thread", `air (empty [])`, "Light"},
		{"not empty", `air (empty [0])`, "Shadow"},
		{"empty text", `air (empty "")`, "Light"},
		{"empty Web", `air (empty (web [(1, 2)]))`, "Shadow"},
		{"same", `air (same 7)`, "7"},
		{"same as a key", `air (strands same [1 1 2 1])`, "[[1 1] [2] [1]]"},
		{"choices", `air (choices [[1 2] [3] [4 5]])`, "[[1 3 4] [1 3 5] [2 3 4] [2 3 5]]"},
		{"choices of nothing", `air (choices [])`, "[[]]"},
		{"choices with an empty Thread", `air (choices [[1] []])`, "[]"},
		{"sin", `air (round (mul 1000 (sin (div pi 6.0))))`, "500"},
		// The verbs that read their argument element by element read text as
		// its Fires, as `first` and `nth` always have — fused or not.
		{"freq of text", `air (freq "hello")`, "{e : 1  h : 1  l : 2  o : 1}"},
		{"index of text", `air (index "abca")`, "{a : 0  b : 1  c : 2}"},
		{"enum of text", `air (enum "ab")`, "[(0, a) (1, b)]"},
		{"enum of text in a chain", `"abc" | enum | bend ((i, c) : c) | spell`, "abc"},
		{"bond of two texts in a chain", `bond "xyz" "abc" | bend ((a, b) : spell [a b]) | join ","`, "xa,yb,zc"},
		{"bond of text and a Thread", `air (bond "ab" [1 2 3])`, "[(a, 1) (b, 2)]"},
		{"cos", `air (cos 0)`, "1.0"},
		{"tan", `air (round (tan (div pi 4.0)))`, "1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := strings.TrimRight(compileAndRun(t, "v.weave", tc.src+"\n", ""), "\n"); got != tc.want {
				t.Errorf("%s: got %q, want %q", tc.src, got, tc.want)
			}
		})
	}
}
