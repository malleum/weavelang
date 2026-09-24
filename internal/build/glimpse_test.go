package build_test

import (
	"strings"
	"testing"
)

// `glimpse` is `ward` that answers a Hold: the arms you wrote come back Held,
// and anything they miss comes back Stilled. It compiles to exactly the ward it
// stands for — see ast/glimpse.go — so what these check is that the rewrite
// means what it says end to end, and that `else` picks it up the way it picks
// up any other Hold.
func TestGlimpse(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a case it covers", `air (glimpse 0 (0 gives "zero") (1 gives "one"))`, `Held "zero"`},
		{"a case it does not", `air (glimpse 9 (0 gives "zero") (1 gives "one"))`, "Stilled"},

		// The reason the boilerplate was worth removing: this is what the same
		// thing costs written out, and it answers identically.
		{"the same, written out",
			`air (ward 9 (0 gives Held "zero") (1 gives Held "one") (_ gives Stilled))`, "Stilled"},

		// `else` is how a Hold is usually read, and a glimpse is just a Hold.
		// The brackets are not about `glimpse`: an inline ward's arms have to
		// run to the end of the line, so anything after them needs them closed
		// off, and `ward … else …` needs exactly the same brackets.
		{"else takes the fallback", `(glimpse 9 (0 gives "zero")) else "other"`, "other"},
		{"else leaves a hit alone", `(glimpse 0 (0 gives "zero")) else "other"`, "zero"},

		// A block of arms, which is the form a real one is usually written in.
		{"a block of arms", `f n is
  glimpse n
    0 gives "zero"
    1 gives "one"

f 1 else "other"`, "one"},

		// Over a declared type, where a ward would have to name every case.
		{"over a declared type", `Colour is Red | Green | Blue

name c is glimpse c (Red gives "red") (Green gives "green")

[name Red else "?", name Blue else "?"] through join " "`, "red ?"},

		// A guarded arm covers nothing, so a glimpse whose guards all decline
		// answers Stilled rather than having nowhere to go.
		{"every guard declines", `f n is glimpse n (m where gt 0 m gives "positive")

f (neg 1) else "none"`, "none"},
		{"a guard that holds", `f n is glimpse n (m where gt 0 m gives "positive")

f 5 else "none"`, "positive"},

		// A glimpse that happens to cover everything still answers a Hold: the
		// word says what the type is, not the arms.
		{"exhaustive, and still a Hold", `Colour is Red | Green

f c is glimpse c (Red gives 1) (Green gives 2)

air (f Green)`, "Held 2"},

		// Nesting, in both directions.
		{"a ward inside a glimpse", `air (glimpse 0 (0 gives ward 1 (1 gives "a") (_ gives "b")))`, `Held "a"`},
		{"a glimpse inside a ward", `air (ward 0 (0 gives glimpse 1 (1 gives "a")) (_ gives Stilled))`, `Held "a"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "glimpse.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The same word before a name, marking a set of clauses. It is the half a ward
// could not reach: a definition matches in its parameters, across several
// clauses, and there is no keyword there to hang the meaning on — so the marker
// goes where `remember`'s goes.
func TestGlimpseDefinition(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a case it covers", `glimpse f 0 is "zero"
f 1 is "one"

air (f 1)`, `Held "one"`},
		{"a case it does not", `glimpse f 0 is "zero"
f 1 is "one"

air (f 9)`, "Stilled"},

		// What it saves, written out: the marker is worth one `Held` per clause
		// and the clause at the end.
		{"the same, written out", `f 0 is Held "zero"
f 1 is Held "one"
f _ is Stilled

air (f 9)`, "Stilled"},

		// The thing that is otherwise impossible: matching on a declared type
		// without naming every constructor.
		{"over a declared type", `Colour is Red | Green | Blue

glimpse name Red is "red"
name Green is "green"

[name Red else "?", name Blue else "?"] through join " "`, "red ?"},

		// More than one parameter, since a clause set matches on all of them at
		// once and the clause the expansion adds has to be as wide.
		{"two parameters", `glimpse pair 0 0 is "both"
pair 1 _ is "first"

[pair 0 0 else "?", pair 1 9 else "?", pair 9 9 else "?"] through join " "`,
			"both first ?"},

		// A set of guarded clauses has always needed an unguarded one at the
		// end, because a guard covers nothing. This is that clause, with a type
		// that says what it is.
		{"every guard declines", `glimpse f n where gt 0 n is "positive"

f (neg 1) else "none"`, "none"},
		{"a guard that holds", `glimpse f n where gt 0 n is "positive"

f 5 else "none"`, "positive"},

		// Written on a later clause, and still the whole definition.
		{"marked on the second clause", `f 0 is "zero"
glimpse f 1 is "one"

f 9 else "other"`, "other"},

		// Both markers. `remember` keeps the answers of a partial lookup, which
		// is a reasonable thing to want and no business of `glimpse`'s.
		{"remembered as well", `remember glimpse f 0 is "zero"
f 1 is "one"

[f 0 else "?", f 0 else "?", f 2 else "?"] through join " "`, "zero zero ?"},

		// A clause set that happens to cover everything still answers a Hold:
		// the marker says what the type is, not the clauses.
		{"exhaustive, and still a Hold", `Colour is Red | Green

glimpse f Red is 1
f Green is 2

air (f Green)`, "Held 2"},

		// Recursion works the way it does anywhere: the answer is a Hold, so
		// the recursive call is read as one.
		{"recursive", `glimpse countdown 0 is 0
countdown n is add 1 (countdown (sub n 1) else 0)

air (countdown 4)`, "Held 4"},

		// A Thread pattern, where the clause set is open by nature and the
		// marker replaces the `_` that would otherwise end it.
		{"over a Thread", `glimpse head [x ..rest] is x

[[1, 2] through head else 0, [] through head else 0] as air through join " "`,
			"1 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "glimpse.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
