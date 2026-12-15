package build_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// compileAndRun builds src and runs it with the given standard input.
func compileAndRun(t *testing.T, name, src, input string) string {
	t.Helper()
	requireCC(t)

	dir := t.TempDir()
	bag := diag.New(name, src)
	res, err := build.Compile(name, src, build.Options{
		Output: filepath.Join(dir, "program"),
	}, bag)
	if err != nil {
		if !bag.Empty() {
			t.Fatalf("compiling %s failed:\n%s", name, bag)
		}
		t.Fatalf("compiling %s failed: %v", name, err)
	}

	cmd := exec.Command(res.Executable)
	cmd.Stdin = strings.NewReader(input)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("running %s failed: %v\nstderr: %s", name, err, errOut.String())
	}
	return out.String()
}

// requireCC skips the test when no C compiler is available, so the rest of the
// suite still runs in a bare environment.
func requireCC(t *testing.T) {
	t.Helper()
	for _, cc := range []string{"clang", "cc", "gcc"} {
		if _, err := exec.LookPath(cc); err == nil {
			return
		}
	}
	t.Skip("no C compiler available")
}

// TestExamplesProduceExpectedOutput compiles every program in examples/ and
// checks it against the fixtures in testdata/. These are the end-to-end tests:
// they exercise the lexer, parser, checker, code generator, C compiler and
// runtime in one go.
func TestExamplesProduceExpectedOutput(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.weave"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no examples found")
	}

	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".weave")
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			base := filepath.Join("..", "..", "testdata", name)
			input, err := os.ReadFile(base + ".in")
			if err != nil {
				t.Skipf("no input fixture for %s", name)
			}
			want, err := os.ReadFile(base + ".out")
			if err != nil {
				t.Skipf("no output fixture for %s", name)
			}

			// From a file, not a pipe: a ticking game reads whatever has
			// arrived each frame, so input still on its way down a pipe is a
			// frame with no key, and the snake ran one turn longer whenever
			// the machine was busy.
			got := compileAndRunFromFile(t, path, string(src), string(input))
			if strings.TrimRight(got, "\n") != strings.TrimRight(string(want), "\n") {
				t.Errorf("output mismatch\ngot:  %q\nwant: %q", got, string(want))
			}
		})
	}
}

// The cases below pin down language behaviour that the examples do not reach.
func TestLanguageBehaviour(t *testing.T) {
	cases := []struct {
		name, src, in, want string
	}{
		{
			// A definition of the program's own hides the verb of the same
			// name everywhere, including a partial application that happens
			// to supply the verb's own number of arguments: `round 10` once
			// compiled to the prelude's `round` and the fold called a number.
			name: "a definition hides the verb it shares a name with",
			src: "round k acc i is add acc (mul k i)\npick a b c is add a (add b c)\nsum xs is len xs\n" +
				"[braid (round 10) 0 [1 2 3], pick 1 2 3, sum [5 5 5], [1 2] | sum]",
			want: "60\n6\n3\n2",
		},
		{
			// `and`, `or` and `else` evaluate their second side only when
			// they need it, and that side is a tail position: this search
			// is a loop, where a strict `or` recursed three million deep.
			name: "and, or and else short-circuit",
			src: "search [] is Shadow\nsearch [x ..rest] is or (eq x 3) (search rest)\n" +
				"n is 3_000_000\n" +
				"[search (under n as add 1), and Shadow (search (under n)), or Light (search []), " +
				"first [Light] else search (under n)]",
			want: "Light\nShadow\nLight\nLight",
		},
		{
			// A named definition inlined as a fold's step is compiled where
			// it was written, at the top level: the caller's `k` is not the
			// top-level `k` the step reads. The fused loop once answered 21.
			name: "an inlined step does not see the caller's locals",
			src:  "k is 100\nstep acc x is add acc (add x k)\ntotal k is [1 2 3] | braid step 0\ntotal 5",
			want: "306",
		},
		{
			// A partly applied step is inlined with its first arguments
			// worked out once; the answer must be the closure's answer.
			name: "a partly applied fold step",
			src: "Order is Order Earth Earth\napply rule grid (Order at v) is mend at (rule v) grid\n" +
				"k is 1\nscale k n is mul k n\nrun k is [Order 0 5, Order 2 7] | braid (apply (scale 10)) [0 0 k]\nrun 3",
			want: "50\n0\n70",
		},
		{
			// A remembered function called from a stage of a fused fold fills
			// its table inside the turn, so that turn's storage must not be
			// given back. Only the step used to be checked, and the second
			// pass read the table out of freed memory.
			name: "a remembered call in a stage keeps its turn",
			src: "remember big n is [n, add n 1, add n 2, air n | len]\n" +
				"pass is span 1 200_000 | bend (n gives big n | sum) | braid (a x gives add a x) 0\n" +
				"again is span 1 200_000 | bend (n gives big n | sum) | braid (a x gives add a x) 0\n" +
				"[pass, again]",
			want: "60001988895\n60001988895",
		},
		{
			// A named field reads with its name and changes with `mend` and
			// `twist`, as a position in a Thread does.
			name: "named fields",
			src: "State is State (me Earth) (mana Earth) (spell Air)\n" +
				"s is State 50 500 \"missile\" | mend mana 250 | twist me (sub _ 8)\n" +
				"[me s, mana s, len (spell s), [s, s] as twist mana inc as mana | sum]",
			want: "42\n250\n7\n502",
		},
		{
			// A name for an endless Thread is read through by every chain
			// that stops it, and so can be used more than once.
			name: "an endless Thread can be named",
			src: "doubling is flow (n : mul 2 n) 1\n" +
				"[doubling | nth 10 else 0, doubling | take 5 | sum, doubling | seek (gt 1000) else 0]",
			want: "1024\n31\n1024",
		},
		{
			// Each turn of these hands its storage back, and nothing read
			// later points into it: a top-level value first reached from a
			// stage is built before the region, and a function handed in is
			// one every caller vouches for.
			name: "folds that release their turns",
			src: "table is under 1000 as (n : [n, n])\n" +
				"stretch k is len (under (add (row k) (col k)))\n" +
				"total :: (Knot -> Earth) -> Earth\n" +
				"total rule is warp (k : 0) 30 30 | knots | bend (k : rule k) | sum\n" +
				"[air (total stretch), air (under 2000 | bend (n : sum (nth (mod n 1000) table else [])) | sum), " +
				"air (under 2000 | count (n : gt 1 (len [n, n, n]))), " +
				"air (under 2000 | any (n : eq 1999 (len (under n)))), " +
				"air (under 2000 | all (n : eq n (len (under n))))]",
			want: "26100\n1998000\n2000\nLight\nLight",
		},
		{
			name: "arithmetic without operators",
			src:  "answer is mul (add 2 3) (sub 10 4)\nanswer",
			want: "30",
		},
		{
			name: "water arithmetic",
			src:  "answer is div 7.0 2.0\nanswer",
			want: "3.5",
		},
		{
			name: "pipeline feeds the last argument",
			src:  "answer is [1 2 3 4] | sift even | sum\nanswer",
			want: "6",
		},
		{
			name: "sift filters a pipeline",
			src:  "answer is [1 2 3 4] | sift even | len\nanswer",
			want: "2",
		},
		{
			name: "ward on Hold",
			src:  "answer is\n  ward (first [7 8])\n    Held n : n\n    Stilled : 0\nanswer",
			want: "7",
		},
		{
			name: "ward on empty Thread takes Stilled",
			src:  "answer is\n  ward (first [])\n    Held n : n\n    Stilled : 0\nanswer",
			want: "0",
		},
		{
			name: "multi-clause dispatch",
			src:  "name 0 is \"none\"\nname 1 is \"one\"\nname _ is \"many\"\nname 5",
			want: "many",
		},
		{
			name: "closures capture locals",
			src:  "answer is\n  weave n is 10\n  [1 2 3] | bend (x : add n x) | sum\nanswer",
			want: "36",
		},
		{
			name: "local channel is callable",
			src:  "answer is\n  channel twice f x is f (f x)\n  twice (add 3) 1\nanswer",
			want: "7",
		},
		{
			name: "partial application of a builtin",
			src:  "answer is [1 5 9] | sift (gt 4) | len\nanswer",
			want: "2",
		},
		{
			name: "pick evaluates one branch",
			src:  "answer is pick (gt 1 2) \"big\" \"small\"\nanswer",
			want: "big",
		},
		{
			name: "tuples destructure",
			src:  "swap (a, b) is (b, a)\nswap (1, 2)",
			want: "(2, 1)",
		},
		{
			name: "recursion",
			src:  "fact 0 is 1\nfact n is mul n (fact (sub n 1))\nfact 10",
			want: "3628800",
		},
		{
			name: "text handling",
			src:  `answer is Source | lines | bend scour | join "-"` + "\nanswer",
			in:   " a \n b \n",
			want: "a-b",
		},
		{
			name: "fires and counting",
			src:  "answer is Source | fires | count isdigit\nanswer",
			in:   "a1b2c3",
			want: "3",
		},
		{
			name: "braid folds",
			src:  "answer is [1 2 3 4] | braid (acc x : add acc x) 0\nanswer",
			want: "10",
		},
		{
			name: "sort and bond",
			src:  "answer is bond (sort [3 1 2]) [\"a\" \"b\" \"c\"] | first\nanswer",
			want: `Held (1, "a")`,
		},
		{
			name: "pattern neighbours",
			src:  "g is Source through pattern\nanswer is nb4 g (knot 1 1) | count (eq '#')\nanswer",
			in:   ".#.\n#.#\n.#.\n",
			want: "4",
		},
		{
			name: "knot destructuring",
			src:  "sumk (knot r c) is add r c\nsumk (knot 3 4)",
			want: "7",
		},
		{
			name: "earth yields Stilled on junk",
			src:  "answer is earth \"abc\"\nanswer",
			want: "Stilled",
		},
		{
			name: "thread output prints one per line",
			src:  "[1 2 3]",
			want: "1\n2\n3",
		},
		{
			name: "span builds a range",
			src:  "answer is span 1 5 | sum\nanswer",
			want: "15",
		},
		{
			name: "inline let with into",
			src:  "answer is weave a is 2, b is 3 into mul a b\nanswer",
			want: "6",
		},
		{
			name: "top level values are order independent",
			src:  "a is add b 1\nb is 41\na",
			want: "42",
		},

		// Collections.
		{
			name: "web literal, get and put",
			// Keyed collections take the collection first, so they are called
			// rather than piped: `get w k`, not `w | get k`.
			src:  `w is {"a" : 1  "b" : 2}` + "\nget (put w \"c\" 3) \"b\" | otherwise 0",
			want: "2",
		},
		{
			name: "web get missing key is Stilled",
			src:  `get {"a" : 1} "zz"` + "\n",
			want: "Stilled",
		},
		{
			name: "web put replaces rather than duplicating",
			src:  `w is put (put (web []) "k" 1) "k" 2` + "\n(len w, get w \"k\" | otherwise 0)",
			want: "(1, 2)",
		},
		{
			name: "forget removes a key",
			src:  `w is forget {"a" : 1  "b" : 2} "a"` + "\n(len w, known w \"a\")",
			want: "(1, Shadow)",
		},
		{
			name: "freq counts occurrences",
			src:  `t is "abracadabra" | fires | freq` + "\nget t 'a' | otherwise 0",
			want: "5",
		},
		{
			name: "most finds the commonest",
			src:  `"abracadabra" | fires | freq | most`,
			want: "Held a",
		},
		{
			name: "circle keeps unique members",
			src:  "len (circle [1 2 3 2 1])",
			want: "3",
		},
		{
			name: "circle membership",
			src:  "c is circle [1 2 3]\n(member c 2, member c 9)",
			want: "(Light, Shadow)",
		},
		{
			name: "circle insert and remove",
			src:  "c is circle [1 2]\n(len (insert c 3), len (remove c 1))",
			want: "(3, 1)",
		},
		{
			name: "taveren yields its smallest",
			src: "h is taveren [5 1 9 3]\n" +
				"answer is\n  ward pop h\n    Stilled : 0\n    Held (v, _) : v\nanswer",
			want: "1",
		},
		{
			name: "web survives being stored and read back",
			// This is the regression test for Thread and tuple literals: a
			// collection keeps values past the frame that built them, so the
			// literal has to own its memory.
			src: "w is put (web []) \"k\" [1 2 3]\n" +
				"answer is\n  ward get w \"k\"\n    Stilled : 0\n    Held xs : sum xs\nanswer",
			want: "6",
		},
		{
			name: "a heap of tuples keeps them intact",
			src: "h is braid push (taveren []) [(2, \"b\") (1, \"a\")]\n" +
				"answer is\n  ward pop h\n    Stilled : \"none\"\n    Held ((_, s), _) : s\nanswer",
			want: "a",
		},

		// Newer sequence and text verbs.
		{
			name: "earths extracts integers, signs included",
			src:  "Source | earths | sum",
			in:   "moves 12 and -5 then 3",
			want: "10",
		},
		{
			name: "chunk and windows",
			src:  "(len (chunk 2 [1 2 3 4 5]), len (windows 2 [1 2 3 4 5]))",
			want: "(3, 4)",
		},
		{
			name: "pivot swaps rows and columns",
			src:  "pivot [[1 2] [3 4]] | bend sum",
			want: "4\n6",
		},
		{
			name: "gcd and lcm",
			src:  "(gcd 12 18, lcm 4 6)",
			want: "(6, 12)",
		},
		{
			name: "sortby orders by a derived key",
			src:  `["ccc" "a" "bb"] | sortby len | join ","`, // size counts runes
			want: "a,bb,ccc",
		},
		{
			name: "group gathers by a derived key",
			src:  "g is [1 2 3 4] | group even\nget g Light | otherwise [] | len",
			want: "2",
		},
		{
			name: "idx finds a position",
			src:  "(idx 3 [1 2 3], idx 9 [1 2 3])",
			want: "(Held 2, Stilled)",
		},
		{
			name: "contains searches text",
			src:  `(contains "ell" "hello", contains "zz" "hello")`,
			want: "(Light, Shadow)",
		},
		{
			// Where the run begins rather than whether it is there. Positions
			// are counted in characters, so they feed `take` and `drop`.
			name: "mark and marks say where a run is",
			src:  `(mark "ab" "xxabxxab", marks "ab" "xxabxxab", mark "zz" "ab")`,
			want: "(Held 2, [2 6], Stilled)",
		},
		{
			// Matches never overlap, which is what makes `marks | len` the
			// count of how many of a run a text holds — and the reason to
			// answer nothing at all for the empty run, which would otherwise
			// be found between every pair of characters.
			name: "marks does not overlap, and finds no empty run",
			src:  `(marks "aa" "aaaa", marks "aa" "aaaa" | len, marks "" "abc")`,
			want: "([0 2], 2, [])",
		},
		{
			// The other half of that choice. `allmarks` steps one character on
			// rather than past the match, so every window that could start one
			// is reported — which is what a repeated run inside a longer one
			// needs, and what `marks` would silently halve.
			name: "allmarks counts the overlaps",
			src:  `(allmarks "aa" "aaaa", allmarks "aba" "abababa", allmarks "" "abc")`,
			want: "([0 1 2], [0 2 4], [])",
		},
		{
			// Characters and not bytes: the position is one a slice can use.
			name: "a mark is a character position",
			src:  `(mark "b" "aéb", take (mark "b" "aéb" else 0) "aéb")`,
			want: `(Held 2, "aé")`,
		},
		{
			name: "len works across collections",
			src:  `(len [1 2], len (circle [1 1]), len {"a" : 1}, len (taveren [1 2 3]), len "héllo")`,
			want: "(2, 1, 1, 3, 5)",
		},

		// Constructors as literals and as values. Nullary constructors used to
		// be miscompiled, and every test that passed anyway got its Spirits
		// back from a runtime function rather than from source.
		{
			name: "spirit literals are distinct",
			src:  "(Light, Shadow, eq Light Shadow, eq Light Light)",
			want: "(Light, Shadow, Shadow, Light)",
		},
		{
			name: "spirit literals work as web keys",
			src:  "w is put (put (web []) Light 1) Shadow 2\n(len w, get w Light | otherwise 0)",
			want: "(2, 1)",
		},
		{
			name: "Stilled is a value",
			src:  "answer is\n  ward Stilled\n    Stilled : \"empty\"\n    Held _ : \"full\"\nanswer",
			want: "empty",
		},
		{
			name: "a constructor can be passed as a function",
			src:  "[1 2] | bend Held",
			want: "Held 1\nHeld 2",
		},
		{
			name: "knot as a value",
			src:  "bond [1 2] [3 4] | bend (p : knot 0 0) | len",
			want: "2",
		},

		// Fused chains. These must produce exactly what the unfused runtime
		// verbs produce, including at the edges.
		{
			name: "fused chain over an empty Thread",
			src:  "([] | bend (x : mul x 2) | sift even | sum, [] | bend (x : x) | sift even)",
			want: "(0, [])",
		},
		{
			name: "fused filter that drops everything",
			src:  "[1 3 5] | bend (x : mul x 2) | sift odd | len",
			want: "0",
		},
		{
			// A Water always prints with a decimal point, so that it cannot
			// be mistaken for the Earth it is not.
			name: "fused sum keeps Water",
			src:  "[1.5 2.5] | bend (x : mul x 2.0) | sift (gt 0.0) | sum",
			want: "8.0",
		},
		{
			name: "fused prod",
			src:  "span 1 5 | bend (x : x) | prod",
			want: "120",
		},
		{
			name: "fused seek finds and stops",
			src:  "span 1 100 | bend (x : mul x 3) | seek (gt 10)",
			want: "Held 12",
		},
		{
			name: "fused seek that finds nothing",
			src:  "span 1 5 | bend (x : mul x 2) | seek (gt 1000)",
			want: "Stilled",
		},
		{
			name: "fused first",
			src:  "span 1 5 | bend (x : mul x 7) | sift even | first",
			want: "Held 14",
		},
		{
			name: "fused any and all",
			src:  "xs is span 1 5\n(xs | bend (x : mul x 2) | any (gt 8), xs | bend (x : mul x 2) | all (gt 1))",
			want: "(Light, Light)",
		},
		{
			name: "fused all that fails",
			src:  "span 1 5 | bend (x : mul x 2) | all (gt 100)",
			want: "Shadow",
		},
		{
			name: "fused count with a predicate",
			src:  "span 1 10 | bend (x : mul x 2) | count (gt 10)",
			want: "5",
		},
		{
			name: "fused braid with a seed",
			src:  "span 1 4 | bend (x : mul x x) | braid (a b : add a b) 100",
			want: "130",
		},
		{
			name: "fused collect keeps order and length",
			src:  `span 1 6 | bend (x : mul x 10) | sift (gt 20) | bend air | join ","`,
			want: "30,40,50,60",
		},
		{
			name: "chains nest through a non-stage verb",
			src:  "[[1 2] [3 4]] | bend (r : r | bend (x : mul x 2) | sum) | sift (gt 5) | sum",
			want: "20",
		},
		{
			name: "a fused chain reads a captured local",
			src:  "answer is\n  weave k is 10\n  span 1 5 | bend (x : mul x k) | sift (gt 20) | sum\nanswer",
			want: "120",
		},
		{
			name: "a fused stage may call a user function",
			src:  "twice n is mul n 2\nspan 1 5 | bend twice | sift (gt 4) | sum",
			want: "24",
		},
		{
			name: "a shadowed verb is not fused",
			src:  "bend f xs is [7]\nanswer is span 1 3 | bend (x : x) | sum\nanswer",
			want: "7",
		},
		{
			name: "destructuring lambda in a fused stage",
			src:  "bond [1 2] [10 20] | bend ((a, b) : add a b) | sift (gt 5) | sum",
			want: "33",
		},
		{
			name: "short-circuiting skips work a strict chain would do",
			// `wheel` never ends, so a strict `bend` over it never returns.
			// The chain answers because `seek` stops it at the first element
			// that passes, which is the behaviour SPEC.md describes. (This
			// used to divide by zero to make the point; division by zero is a
			// value now, so only an endless producer still tells them apart.)
			src:  "[1 2 3] | wheel | bend (x : mul x 10) | seek (gt 15)",
			want: "Held 20",
		},

		// Tail calls. These recurse far deeper than the C stack would allow if
		// the calls were not turned into jumps.
		{
			name: "deep tail recursion with an accumulator",
			src:  "count 0 acc is acc\ncount n acc is count (sub n 1) (add acc n)\ncount 1000000 0",
			want: "500000500000",
		},
		{
			name: "deep tail recursion through ward",
			src:  "walk n is\n  ward n\n    0 : \"done\"\n    _ : walk (sub n 1)\nwalk 1000000",
			want: "done",
		},
		{
			name: "deep tail recursion through pick",
			src:  "down n is pick (eq 0 n) 0 (down (sub n 1))\ndown 1000000",
			want: "0",
		},
		{
			name: "tail recursion carrying a collection",
			src: "fill n acc is\n  ward n\n    0 : len acc\n    _ : fill (sub n 1) (insert acc n)\n" +
				"fill 20000 (circle [])",
			want: "20000",
		},
		{
			name: "tail call after a local binding",
			src: "walk n is\n  ward n\n    0 : 0\n    _ :\n      weave next is sub n 1\n      walk next\n" +
				"walk 500000",
			want: "0",
		},
		{
			name: "non-tail recursion still works",
			src:  "fact 0 is 1\nfact n is mul n (fact (sub n 1))\nfact 12",
			want: "479001600",
		},
		{
			name: "mutual recursion is left alone and still correct",
			src: "isEven n is\n  ward n\n    0 : Light\n    _ : isOdd (sub n 1)\n" +
				"isOdd n is\n  ward n\n    0 : Shadow\n    _ : isEven (sub n 1)\n" +
				"isEven 10000",
			want: "Light",
		},

		// The verbs added in the rask-alignment pass.
		{name: "second", src: "(first [1 2 3], drop 1 [1 2 3] | sum, second [1 2 3])",
			want: "(Held 1, 5, Held 2)"},
		{name: "none", src: "(none (gt 9) [1 2], none (gt 1) [1 2])", want: "(Light, Shadow)"},
		{name: "enum", src: "[\"a\" \"b\"] | enum | bend (p : p)", want: "(0, \"a\")\n(1, \"b\")"},
		{name: "scan", src: "[1 2 3] | scan (a b : add a b) 0", want: "1\n3\n6"},
		{name: "scan is sums", src: "[1 2 3] | scan add 0 | eq (sums [1 2 3])", want: "Light"},
		{name: "scan fuses as a stage", src: "[1 2 3 4] | scan add 0 | sift (gt 2) | sum", want: "19"},
		{name: "dupe", src: "[1 2 3 2 1] | dupe", want: "Held (3, 1, 2)"},
		// The second position is what makes a cycle measurable: the length is
		// the two subtracted, and before it was there the only way to it was a
		// second pass over a Thread `dupe` exists to walk once.
		{name: "dupe measures the wheel", src: "[1 2 3 2 1] | dupe | otherwise (0, 0, 0) | ((at, from, _) : sub at from)", want: "2"},
		{name: "dupe repeats the first element", src: "[7 1 2 7] | dupe", want: "Held (3, 0, 7)"},
		{name: "dupe repeats at once", src: "[4 4] | dupe", want: "Held (1, 0, 4)"},
		{name: "high and low", src: "(high [3 1 4], low [3 1 4])", want: "(Held 4, Held 1)"},
		{name: "highidx and lowidx", src: "(highidx [3 1 4], lowidx [3 1 4])", want: "(Held 2, Held 1)"},
		{name: "high of nothing", src: "high (span 1 0)", want: "Stilled"},
		{name: "seekidx", src: "seekidx (gt 2) [1 2 3 4]", want: "Held 2"},
		{name: "seekidx finds nothing", src: "seekidx (gt 9) [1 2 3]", want: "Stilled"},
		{name: "siftidx", src: "siftidx even [1 2 3 4] | air", want: "[1 3]"},
		{name: "idxs", src: "idxs 1 [3 1 4 1 5] | air", want: "[1 3]"},
		{name: "idxs finds nothing", src: "idxs 9 [1 2 3] | len", want: "0"},
		{name: "twist", src: "[1 2 3] | twist 1 inc", want: "1\n3\n3"},
		{name: "twist out of bounds", src: "[1 2 3] | twist 9 inc | sum", want: "6"},

		{name: "overlaps", src: "(overlaps (2, 8) (3, 7), overlaps (2, 8) (20, 30))", want: "(Light, Shadow)"},
		{name: "overlaps touching at one end", src: "overlaps (2, 8) (8, 30)", want: "Light"},
		{name: "overlapping", src: "(overlapping (2, 8) (3, 9), overlapping (2, 8) (20, 30))", want: "(Held (3, 8), Stilled)"},
		{name: "within", src: "(within (2, 8) (3, 7), within (3, 7) (2, 8))", want: "(Light, Shadow)"},
		{name: "spanning covers the gap", src: "spanning (2, 8) (20, 30)", want: "(2, 30)"},
		{name: "holding", src: "(holding (2, 8) 5, holding (2, 8) 9)", want: "(Light, Shadow)"},
		{name: "width", src: "(width (2, 8), width (8, 2))", want: "(7, 0)"},
		{name: "ranges are not Earth-only", src: "(overlaps (1.5, 2.5) (2.0, 9.0), overlaps ('a', 'm') ('k', 'z'))", want: "(Light, Light)"},
		{name: "snag takes the Gentled side", src: "[1 2 3] | gentle (a b : Gentled b) 0 | snag 9", want: "1"},
		{name: "snag falls back on a Woven", src: "[1 2 3] | gentle (a b : Woven b) 0 | snag 9", want: "9"},
		{name: "else is otherwise", src: "seek even [3 1 4] else 0", want: "4"},
		{name: "else on a Stilled", src: "seek even [3 1] else 0", want: "0"},
		{name: "failing is snag", src: "[1 2 3] | gentle (a b : Gentled b) 0 failing 9", want: "1"},
		{name: "dupe finds nothing", src: "[1 2 3] | dupe", want: "Stilled"},
		{
			name: "an endless wheel stopped by dupe",
			src:  "[1, neg 2, 3, 1] | wheel | scan add 0 | dupe",
			want: "Held (5, 2, 2)",
		},
		{
			name: "gentle stops when the step gentles",
			src:  "[1 2 3 4 5] | gentle (a b : pick (gt 3 b) (Gentled a) (Woven (add a b))) 0",
			want: "Gentled 6",
		},
		{
			name: "gentle runs out",
			src:  "[1 2 3] | gentle (a b : Woven (add a b)) 0",
			want: "Woven 6",
		},
		{name: "top and bot", src: "(top 2 [5 1 9 3] | sum, bot 2 [5 1 9 3] | sum)", want: "(14, 4)"},
		{name: "pairs", src: "[1 2 3] | pairs | len", want: "2"},
		{name: "cross", src: "cross [1 2] [3 4] | len", want: "4"},
		{name: "combos", src: "span 1 4 | combos 2 | len", want: "6"},
		{name: "heal", src: "[(Held 1) Stilled (Held 3)] | heal | sum", want: "4"},
		{name: "takewhile dropwhile", src: "xs is [1 2 9 1]\n(takewhile (lt 5) xs | len, dropwhile (lt 5) xs | len)",
			want: "(2, 2)"},
		{name: "spill", src: "[1 2] | spill (n : [n n]) | sum", want: "6"},
		{name: "nth over rows", src: "[[1 2] [3 4]] | glean (nth 1) | sum", want: "6"},
		{name: "nth and has", src: "([1 2 3] | nth 1, [1 2 3] | has 9)", want: "(Held 2, Shadow)"},
		{name: "wheel bounded by take", src: "wheel [1 2 3] | take 7 | sum", want: "13"},
		{name: "glean drops the Stilled", src: `["1" "x" "3"] | glean earth | sum`, want: "4"},
		{name: "weft builds a Pattern of Earths", src: "[[1 2] [3]] | weft 0 | cells | sum", want: "6"},
		{name: "digit", src: "'7' | digit | otherwise 0", want: "7"},
		{name: "maxby minby", src: `xs is ["a" "ccc" "bb"]` + "\n(maxby len xs, minby len xs)",
			want: `(Held "ccc", Held "a")`},
		{name: "blocks", src: "Source | blocks | len", in: "a\nb\n\nc\n\n\nd\n", want: "3"},
		{name: "upper lower", src: `(upper "aB", lower "aB")`, want: `("AB", "ab")`},
		{name: "pad", src: `(padl 4 '0' "7", padr 4 '.' "7")`, want: `("0007", "7...")`},
		{name: "starts ends cut", src: `(starts "he" "hello", ends "z" "hello", cutstart "he" "hello", cutend "lo" "hello")`,
			want: `(Light, Shadow, "llo", "hel")`},
		{name: "replace", src: `replace "l" "L" "hello"`, want: "heLLo"},
		{name: "ord spark", src: "(ord 'A', spark 66)", want: "(65, B)"},
		{name: "repeat", src: `repeat 3 "ab"`, want: "ababab"},
		// cbrt 27.0 really is 3.0000000000000004 here; `%g` used to round that
		// away, which is exactly the kind of thing a Water should not hide.
		{name: "sign sqrt roots", src: "(sign (neg 4), sqrt 16.0, cbrt 27.0)",
			want: "(-1, 4.0, 3.0)"},
		{name: "rounding", src: "(ceil 2.1, floor 2.9, round 2.5, round 2.4)", want: "(3, 2, 3, 2)"},
		{name: "clamp", src: "(clamp 0 10 42, clamp 0 10 (neg 5), clamp 0 10 7)", want: "(10, 0, 7)"},
		{name: "pow", src: "(pow 2 10, pow 3 0)", want: "(1024, 1)"},
		{name: "bitwise", src: "(bor 12 10, band 12 10, bxor 12 10, shl 3 1, shr 1 8, base 2 10)",
			want: `(14, 8, 6, 8, 4, "1010")`},
		{name: "mdist", src: "mdist (knot 0 0) (knot 3 4)", want: "7"},
		// A hex grid on axial coordinates: every one of the six steps is one
		// away, a step and its opposite cancel, and two steps that are not
		// opposite are two away — except a pair that makes a third step.
		{name: "hexdist", src: "hexdist (knot 0 0) (knot (neg 2) 3)", want: "3"},
		{name: "hexnear is one step each", src: "hexnear (knot 4 (neg 2)) | bend (hexdist (knot 4 (neg 2))) | sum", want: "6"},
		{name: "hexnear is six cells", src: "hexnear (knot 0 0) | circle | len", want: "6"},
		{name: "two hex steps that make a third", src: "hexdist (knot 0 0) (shift (knot (neg 1) 0) (knot 0 1))", want: "1"},
		// Against Python's `a * b % m`, which has the same sign rule.
		{name: "mulmod", src: "(mulmod 4_000_000_000 4_000_000_000 1_000_000_007, mulmod (neg 7) 3 5, mulmod 7 3 (neg 5), mulmod 4611686018427387904 3 1_000_000_000_000_000_009, mulmod 5 5 0)",
			want: "(784, 4, -4, 835058055282163595, 0)"},
		{name: "popcount", src: "(popcount 0, popcount 13, popcount 255, popcount (neg 1))", want: "(0, 3, 8, 64)"},
		// Against Python's bisect over range(lo, hi + 1) with the same key:
		// the first square past a thousand, none in range, the whole span of an
		// Earth, an empty range, a range of one, and a test that holds from lo.
		{name: "brink", src: "(brink (b gives gt 1000 (mul b b)) 0 1_000_000, brink (gt 5) 0 3, brink (gte 0) (neg 9_000_000_000_000_000_000) 9_000_000_000_000_000_000, brink (gt 0) 5 1, brink (gt 0) 7 7, brink (gte 0) 3 10)",
			want: "(Held 32, Stilled, Held 0, Stilled, Held 7, Held 3)"},
		{name: "hex is a hash's spelling", src: "hex [64 7 255 0 16]", want: "4007ff0010"},
		{name: "hex takes the low byte", src: "hex [256, neg 1]", want: "00ff"},
		{name: "hex of nothing", src: "hex [] | len", want: "0"},
		{name: "constants", src: "gt 3.0 pi", want: "Light"},
		{name: "pattern shape and inb", src: "g is Source through pattern\n(shape g, inb g (knot 0 0), inb g (knot 9 9))",
			in: "..\n..\n", want: "((2, 2), Light, Shadow)"},
		{name: "dirs and around", src: "g is Source through pattern\n(len dirs4, len dirs8, around4 g (knot 0 0) | len)",
			in: "..\n..\n", want: "(4, 8, 2)"},
		{name: "place algebra", src: "a is circle [1 2 3]\nb is circle [2 3 4]\n(len (union a b), len (inter a b), len (diff a b))",
			want: "(4, 2, 1)"},
		{name: "mapvals", src: `w is {"a" : 1  "b" : 2}` + "\nmapvals (v : mul v 10) w | vals | sum",
			want: "30"},
		{name: "insert and remove", src: "c is circle [1 2]\n(len (insert c 3), len (remove c 1))", want: "(3, 1)"},
		{name: "renamed verbs still work", src: `(len [1 2], prod [2 3], unwind [1 2] | first, unravel [[1] [2]] | sum, fires "ab" | len, scour "  x  ", earths "a1b22" | sum, idx 2 [1 2 3])`,
			want: `(2, 6, Held 2, 3, 2, "x", 23, Held 1)`},

		// Layout.
		{
			name: "an application may span lines by indenting",
			src:  "answer is\n  add\n    1\n    2\nanswer",
			want: "3",
		},
		{
			name: "pick branches may span lines",
			src:  "answer is\n  pick (gt 1 2)\n    \"big\"\n    \"small\"\nanswer",
			want: "big",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compileAndRun(t, tc.name+".weave", tc.src, tc.in)
			if strings.TrimRight(got, "\n") != tc.want {
				t.Errorf("got %q, want %q", strings.TrimRight(got, "\n"), tc.want)
			}
		})
	}
}

// A `where` on a clause or a ward arm: the pattern says what shape the argument
// has and the guard says what has to be true of it, which a pattern cannot ask.
// A clause whose guard declines falls through to the next, exactly as a pattern
// that did not match.
func TestGuardsNarrowAMatch(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"clauses are tried in order",
			"sign n where gt 0 n is \"up\"\n" +
				"sign n where lt 0 n is \"down\"\n" +
				"sign _ is \"flat\"\n\n" +
				"[sign 5, sign (neg 5), sign 0] | join \" \"",
			"up down flat"},

		// The guard reads what the pattern bound, which is the point of it.
		{"a guard names what the pattern took apart",
			"kind (a, b) where gt a b is \"rising\"\n" +
				"kind _ is \"not\"\n\n" +
				"[kind (1, 2), kind (2, 1)] | join \" \"",
			"rising not"},

		// A pattern and a guard together, so the guard is only reached once the
		// pattern has matched — reading a field of the wrong constructor is
		// what it must not do.
		{"a guard under a constructor pattern",
			"pick2 (Held n) where gt 3 n is \"big\"\n" +
				"pick2 (Held _) is \"small\"\n" +
				"pick2 Stilled is \"none\"\n\n" +
				"[pick2 (Held 9), pick2 (Held 1), pick2 Stilled] | join \" \"",
			"big small none"},

		{"a ward arm carries one too",
			"band n is\n" +
				"  ward n\n" +
				"    x where gt 100 x gives \"big\"\n" +
				"    x where gt 10 x gives \"middling\"\n" +
				"    _ gives \"small\"\n\n" +
				"[band 500, band 50, band 5] | join \" \"",
			"big middling small"},

		// A guarded arm that declines has to reach the arms below it, including
		// a literal one further down.
		{"a declined arm falls through to a later literal",
			"band n is\n" +
				"  ward n\n" +
				"    x where gt 100 x gives \"big\"\n" +
				"    7 gives \"seven\"\n" +
				"    _ gives \"small\"\n\n" +
				"[band 500, band 7, band 5] | join \" \"",
			"big seven small"},

		{"a bracketed arm carries one",
			"g n is ward n (x where gt 3 x : \"big\") (_ : \"small\")\n\n" +
				"[g 5, g 1] | join \" \"",
			"big small"},

		// The guard is an ordinary expression, so it may call the program's own
		// definitions — which means the dependency graph has to see it.
		{"a guard calls a definition of its own",
			"tall n is gt 100 n\n\n" +
				"band n where tall n is \"big\"\n" +
				"band _ is \"small\"\n\n" +
				"[band 500, band 5] | join \" \"",
			"big small"},

		// Guards do not stop a loop being a loop: this one is tail recursive
		// and threads a Web through, which is the shape in-place updating is
		// for.
		{"a guarded clause still tail recurses",
			"fill n w where gt 0 n is fill (sub n 1) (put w n n)\n" +
				"fill _ w is w\n\n" +
				"len (fill 2000 (web []))",
			"2000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "guard.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A regular expression. The pattern is parsed by the compiler, so what a match
// answers is decided there too: no groups or one gives the text, two or more a
// Twine that wide — which is what lets `(a, b) gives …` take one apart.
func TestARegexMatches(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"whether it matches at all",
			`[like "mul" "a mul b", like "zz" "a mul b"] | bend air | join " "`,
			"Light Shadow"},
		{"no groups answers the whole match",
			`snare "\\d+" "ab 123 cd" | otherwise ""`, "123"},
		{"one group answers that group",
			`snare "=(\\d+)" "x=42" | otherwise ""`, "42"},
		{"two groups answer a Twine",
			`(k, v) is snare "(\\w+)=(\\d+)" "ab=42" | otherwise ("", "")` + "\n" + `join ":" [k, v]`,
			"ab:42"},
		{"a miss is Stilled",
			`air (snare "\\d+" "no digits")`, "Stilled"},
		{"every match, in order",
			`snares "\\d+" "1 22 333" | join ","`, "1,22,333"},
		{"the Twines of every match",
			`snares "(\\d+)x(\\d+)" "2x3 4x5" | bend ((a, b) gives join "*" [a, b]) | join " "`,
			"2*3 4*5"},

		// The dialect, one shape per case.
		{"alternation", `snares "a|bb" "abba" | join ","`, "a,bb,a"},
		{"anchors", `[like "^he" "hello", like "^el" "hello"] | bend air | join " "`, "Light Shadow"},
		{"a negated class", `snares "[^aeiou ]+" "hello world" | join ","`, "h,ll,w,rld"},
		{"a bounded repeat", `snares "a{2,3}" "aaaaa" | join ","`, "aaa,aa"},
		{"the lazy form", `snare "<.*?>" "<a><b>" | otherwise ""`, "<a>"},
		{"the greedy form", `snare "<.*>" "<a><b>" | otherwise ""`, "<a><b>"},
		{"a group that does not capture",
			`snare "(?:ab)+(c)" "ababc" | otherwise ""`, "c"},

		// Characters and not bytes, the same as everywhere else in the language.
		{"a match steps by character",
			`snares "\\d+" "héllo 12 wörld 34" | join ","`, "12,34"},

		// A repetition that can match nothing must not go round for ever, and
		// an empty match must not be found at the same place twice.
		{"a repetition that matches nothing still finishes",
			`air (like "(a*)*b" "aaac")`, "Shadow"},
		{"empty matches step along",
			`snares "x*" "axb" | len | air`, "4"},

		// The pattern is a value once it is compiled, so it closes over like
		// anything else.
		{"a partly applied regex is a function",
			`["a=1" "b=22"] | glean (snare "=(\\d+)") | join ","`, "1,22"},

		// Written twice, compiled once: the same pattern is one program.
		{"the same pattern twice",
			`[snare "\\d+" "a1" | otherwise "", snare "\\d+" "b2" | otherwise ""] | join ","`,
			"1,2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "regex.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Division rounds down and the remainder takes the sign of the divisor, which
// is Python's rule and not C's. Every case here is one Python answers the same
// way, and the difference from C shows the moment a number goes negative.
func TestDivisionRoundsDown(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"both positive is unchanged", "(div 7 3, mod 7 3)", "(2, 1)"},

		// C gives (-2, -1) here, and the -1 is the one that bites: `mod` is
		// what anything wrapping round a cycle is written with.
		{"a negative dividend", "(div (neg 7) 3, mod (neg 7) 3)", "(-3, 2)"},
		{"a negative divisor", "(div 7 (neg 3), mod 7 (neg 3))", "(-3, -2)"},
		{"both negative", "(div (neg 7) (neg 3), mod (neg 7) (neg 3))", "(2, -1)"},
		{"an exact division is exact either way", "(div (neg 9) 3, mod (neg 9) 3)", "(-3, 0)"},

		// The identity that has to survive: a is div a b times b plus mod a b,
		// for every b but zero.
		{"the identity holds across the signs",
			"check a b is eq a (add (mul (div a b) b) (mod a b))\n" +
				"cross (span (neg 9) 9) (span (neg 4) 4)\n" +
				"  | sift ((_, b) gives neq 0 b)\n" +
				"  | all ((a, b) gives check a b)",
			"Light"},

		// A residue is always in range, which is the property that makes it
		// worth changing: an index stepped backwards round a grid lands inside.
		{"a residue is always in range",
			"span (neg 20) 20 | bend (i gives mod i 7) | all (i gives and (gte 0 i) (lt 7 i)) | air",
			"Light"},
		{"stepping backwards round a cycle",
			"span 0 6 | bend (i gives mod (sub i 9) 5) | bend air | join \" \"",
			"1 2 3 4 0 1 2"},

		// Zero is still zero on both, and the verb that would have said
		// something silly about it still does not.
		{"by zero", "(div 7 0, mod 7 0, div (neg 7) 0, mod (neg 7) 0)", "(0, 0, 0, 0)"},
		{"divisibility is unchanged",
			"[divby 3 (neg 9), divby 3 (neg 7), divby 0 0, divby 0 5] | bend air | join \" \"",
			"Light Shadow Light Shadow"},

		// The one division the hardware traps on, which must answer rather
		// than stop the program.
		{"the smallest Earth divided by minus one",
			"lowest is neg 9_223_372_036_854_775_807\n" +
				"[div lowest (neg 1), mod lowest (neg 1)] | bend air | join \" \"",
			"9223372036854775807 0"},

		// even, odd and the number-theory verbs read a remainder against zero,
		// so they are the same under either rule — but say so.
		{"even and odd are unchanged",
			"[even (neg 4), odd (neg 3), even (neg 3)] | bend air | join \" \"",
			"Light Light Shadow"},
		{"gcd and lcm are unchanged",
			"[gcd (neg 12) 18, lcm (neg 4) 6] | bend air | join \" \"", "6 12"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "divmod.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The Waters that are not ordinary numbers, and the questions about them.
// These arrive from IEEE rather than from a mistake — dividing an Earth by zero
// answers zero, and a Water follows IEEE — so they are values a program meets.
func TestNotANumberAndTheInfinities(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// The reason `isnan` has to exist at all: NaN is the one value that is
		// not equal to itself, so no comparison can ask the question.
		{"nan is not equal to itself",
			"[isnan nan, eq nan nan, neq nan nan] | bend air | join \" \"",
			"Light Shadow Light"},
		{"where a nan comes from",
			"[isnan (div 0.0 0.0), isnan (sqrt (neg 1.0)), isnan (log (neg 1.0)), isnan 1.5]\n" +
				"  | bend air | join \" \"",
			"Light Light Light Shadow"},
		{"the infinities, either sign",
			"[isinf inf, isinf (neg inf), isinf (div 1.0 0.0), isinf 1.5, isinf nan]\n" +
				"  | bend air | join \" \"",
			"Light Light Light Shadow Shadow"},
		// They are distinct questions: an infinity is not a nan.
		{"an infinity is not a nan",
			"[isnan inf, isinf nan] | bend air | join \" \"", "Shadow Shadow"},
		{"they print as words, since there is no literal for them",
			"[air inf, air (neg inf), air nan] | join \" \"",
			"Infinity -Infinity NaN"},

		// The logarithms, including the two edges that answer rather than fail.
		{"the logarithms",
			"[log e, log2 1024, log10 1000, log 1] | bend air | join \" \"",
			"1.0 10.0 3.0 0.0"},
		{"an Earth is fine, since they take a Reckon",
			"[log2 256, log10 100_000] | bend air | join \" \"", "8.0 5.0"},
		{"the edges answer rather than fail",
			"[air (log 0.0), air (isnan (log (neg 2.0)))] | join \" \"",
			"-Infinity Light"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "nan.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The same as a program's answer rather than as a tree. A ward's arms are an
// indented block; the juxtaposition around it used to go on reading arguments
// past the dedent and take the next top-level line as one, so the program lost
// its output expression and printed nothing at all.
func TestAWardOnTheDefinitionLineStillAnswers(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"the output survives the arms",
			"g is ward 1\n  1 gives 7\n  _ gives 0\n\ng", "7"},
		{"and so does an output that is a literal",
			"g is ward 1\n  1 gives 7\n  _ gives 0\n\n5", "5"},
		{"a pipeline in an arm",
			"g is ward 1\n  1 gives [1, 2] | sum\n  _ gives 0\n\ng", "3"},
		{"arms that answer functions",
			"pick2 n is ward n\n  0 gives (x gives add x 1)\n  _ gives (x gives mul x 2)\n\n" +
				"[pick2 0 10, pick2 1 10] | bend air | join \" \"", "11 20"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "wardline.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
