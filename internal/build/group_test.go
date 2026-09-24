package build_test

import (
	"strings"
	"testing"
)

// A group of mutually tail-recursive definitions compiles to one loop over one
// slot array, and may now update a collection in place across it — slot i is
// the same C variable in every member, so a jump between them rebinds it
// exactly as a self-call rebinds a parameter.
//
// These are the answers, not the generated code. The failure mode of getting
// ownership wrong is not a crash: it is a collection handed to a caller who
// keeps it, and then written through behind their back. So every case here
// holds on to what the loop gave it and asks whether it still says what it said.
func TestAMergedGroupThreadsACollection(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a Web through two members",
			"ping n w is pick (eq 0 n) w (pong (sub n 1) (put w n n))\n" +
				"pong n w is pick (eq 0 n) w (ping (sub n 1) (put w n n))\n\n" +
				"len (ping 10 (web []))", "10"},
		{"a Circle through two members",
			"ping n c is pick (eq 0 n) c (pong (sub n 1) (insert c n))\n" +
				"pong n c is pick (eq 0 n) c (ping (sub n 1) (insert c n))\n\n" +
				"len (ping 10 (circle []))", "10"},
		{"a Pattern through two members",
			"ping n g is pick (eq 0 n) g (pong (sub n 1) (place g (knot 0 (mod n 3)) '#'))\n" +
				"pong n g is pick (eq 0 n) g (ping (sub n 1) (place g (knot 1 (mod n 3)) '#'))\n\n" +
				"cells (ping 9 (warp (k : '.') 3 3)) | count (eq '#')", "6"},
		{"three members",
			"a n w is pick (eq 0 n) w (b (sub n 1) (put w n n))\n" +
				"b n w is pick (eq 0 n) w (c (sub n 1) (put w n n))\n" +
				"c n w is pick (eq 0 n) w (a (sub n 1) (put w n n))\n\n" +
				"len (a 12 (web []))", "12"},
		// One member writes and the other only hands it on, which is what a
		// loop with a branch that skips the update looks like.
		{"only one member updates",
			"up n w is pick (eq 0 n) w (down (sub n 1) (put w n n))\n" +
				"down n w is pick (eq 0 n) w (up (sub n 1) w)\n\n" +
				"len (up 10 (web []))", "5"},

		// The one that matters. What the loop hands back must be a value the
		// caller keeps: adding to it afterwards must not change what they hold.
		{"what leaves the loop is not written through",
			"ping n w is pick (eq 0 n) w (pong (sub n 1) (put w n n))\n" +
				"pong n w is pick (eq 0 n) w (ping (sub n 1) (put w n n))\n\n" +
				"kept is ping 4 (web [])\n" +
				"more is put kept 99 99\n\n" +
				"[len kept, len more, get kept 99 | otherwise 0] | bend air | join \" \"",
			"4 5 0"},
		{"and the same for a Circle",
			"ping n c is pick (eq 0 n) c (pong (sub n 1) (insert c n))\n" +
				"pong n c is pick (eq 0 n) c (ping (sub n 1) (insert c n))\n\n" +
				"kept is ping 4 (circle [])\n" +
				"more is insert kept 99\n\n" +
				"[air (len kept), air (len more), air (member kept 99)] | join \" \"",
			"4 5 Shadow"},
		{"and for a Pattern",
			"ping n g is pick (eq 0 n) g (pong (sub n 1) (place g (knot 0 0) '#'))\n" +
				"pong n g is pick (eq 0 n) g (ping (sub n 1) (place g (knot 0 1) '#'))\n\n" +
				"kept is ping 4 (warp (k : '.') 2 2)\n" +
				"more is place kept (knot 1 1) 'x'\n\n" +
				"[cells kept | count (eq 'x'), cells more | count (eq 'x')] | bend air | join \" \"",
			"0 1"},

		// The loop is entered twice with the same starting collection, so the
		// first run must not have written through what the second still needs.
		{"entered twice with one collection",
			"ping n w is pick (eq 0 n) w (pong (sub n 1) (put w n n))\n" +
				"pong n w is pick (eq 0 n) w (ping (sub n 1) (put w n n))\n\n" +
				"base is web [(0, 0)]\n" +
				"[len (ping 3 base), len (ping 5 base), len base] | bend air | join \" \"",
			"4 6 1"},

		// A member that reads the collection as an ordinary argument, which is
		// allowed, next to one that updates it.
		{"a read beside an update",
			"ping n w is pick (eq 0 n) (len w) (pong (sub n 1) (put w n n))\n" +
				"pong n w is pick (eq 0 n) (len w) (ping (sub n 1) (put w n n))\n\n" +
				"air (ping 7 (web []))", "7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "group.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The consumed-parameter rule again, as answers rather than as generated code.
// A helper that consumes its Thread writes through storage the caller gave up,
// so what it must never do is also hand back a window on that storage.
func TestConsumingAHelperThatPatternMatches(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// A base case that binds nothing. This is the shape that used to cost
		// the whole function its consumption.
		{"a base case that binds nothing",
			"bump i [] is []\n" +
				"bump i xs is mend i 1 xs\n\n" +
				"walk 0 xs is xs\n" +
				"walk n xs is walk (sub n 1) (bump (mod n 5) xs)\n\n" +
				"sum (walk 20 (copies 5 0))", "5"},
		{"elements rather than a window",
			"bump i [a b] is [b, a]\n" +
				"bump i xs is mend i 1 xs\n\n" +
				"walk 0 xs is xs\n" +
				"walk n xs is walk (sub n 1) (bump (mod n 5) xs)\n\n" +
				"sum (walk 20 (copies 5 0))", "5"},

		// A rest pattern hands back a window, so the caller's Thread must stay
		// intact — the answer is what says whether it did.
		{"a rest pattern still answers correctly",
			"bump i [x ..rest] is rest\n" +
				"bump i xs is mend i 1 xs\n\n" +
				"walk 0 xs is xs\n" +
				"walk n xs is walk (sub n 1) (bump (mod n 5) xs)\n\n" +
				"air (walk 3 [1, 2, 3, 4, 5])", "[4 5]"},

		// What the helper is handed must survive being handed over: the caller
		// keeps its own Thread and reads it after.
		{"the caller's Thread is not written through",
			"bump i [] is []\n" +
				"bump i xs is mend i 9 xs\n\n" +
				"base is [1, 2, 3]\n" +
				"once is bump 0 base\n\n" +
				"[air base, air once] | join \" \"", "[1 2 3] [9 2 3]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "consume.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A `gentle` may stop partway, and `rescue` says what to answer when it does.
// The accumulator may be written through only when the default cannot be
// affected by that — which is the whole of the condition, and these are the
// answers that say whether it holds.
func TestAGentleFoldAnswersTheSame(t *testing.T) {
	// The step for every case below: write `o` hundreds plus `k`, but stop on
	// the second turn once two of them are in. So the fold runs to the end
	// once, and the second time gives up after writing — which is exactly when
	// the two spellings of the default have to disagree.
	const step = "gentle (u k : ward (and (gt 1 o) (gt 2 k))\n" +
		"      (Light : Gentled 0)\n" +
		"      (_ : Woven (put u (add (mul o 100) k) k)))\n" +
		"    w (span 1 3)\n"

	cases := []struct{ name, src, want string }{
		// The default is the collection, so the writes the stopped turn made
		// must be invisible: three keys from the first turn and nothing else.
		{"rescued to the collection keeps what it had",
			"grow n is braid (w o :\n    " + step + "      | rescue w) (web []) (span 1 n)\n\n" +
				"after is grow 2\n" +
				"[len after, get after 101 | otherwise 0, get after 201 | otherwise 0]\n" +
				"  | bend air | join \" \"",
			"3 1 0"},

		// The default is unrelated, so stopping throws the accumulator away
		// and the empty Web is the answer.
		{"rescued to something else takes the default",
			"grow n is braid (w o :\n    " + step + "      | rescue (web [])) (web []) (span 1 n)\n\n" +
				"air (len (grow 2))",
			"0"},

		// Nothing stops, so both spellings agree, and the fold is the plain
		// one written with a `Weaving` in the way.
		{"a gentle that never stops is a braid",
			"grow n is braid (w o :\n" +
				"    gentle (u k : Woven (put u (add (mul o 100) k) k)) w (span 1 3)\n" +
				"      | rescue w) (web []) (span 1 n)\n\n" +
				"air (len (grow 4))",
			"12"},

		// What the fold hands back has to be a value the caller keeps.
		{"what leaves the fold is not written through",
			"grow n is braid (w o :\n" +
				"    gentle (u k : Woven (put u (add (mul o 100) k) k)) w (span 1 3)\n" +
				"      | rescue (web [])) (web []) (span 1 n)\n\n" +
				"kept is grow 2\n" +
				"more is put kept 999 9\n\n" +
				"[len kept, len more, get kept 999 | otherwise 0] | bend air | join \" \"",
			"6 7 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "gentle.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
