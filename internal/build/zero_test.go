package build_test

import (
	"strings"
	"testing"
)

// Dividing by zero answers zero, the way Gleam answers it, rather than stopping
// the program. There was no third option that stayed honest: a `Hold` is the
// truthful type but it taxes every division in the language for a divisor that
// is almost never zero, and stopping is a failure nothing can catch and nothing
// can see coming.
//
// The cost is the identity `a = mul (div a b) b | add (mod a b)`, which no
// longer holds at b = 0. It is named here so nobody rediscovers it as a bug.
func TestDividingByZeroAnswersZero(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"div", "div 10 0", "0"},
		{"div of zero", "div 0 0", "0"},
		{"div of a negative", "div (neg 10) 0", "0"},
		{"mod", "mod 10 0", "0"},
		{"mod of zero", "mod 0 0", "0"},

		// The same through a pipeline, where the divisor came from a value the
		// compiler cannot look at.
		{"piped", "[10, 0, 5] | bend (div 100) | air", "[10 0 20]"},
		{"a remainder over a Thread", "[10, 0, 5] | bend (mod 7) | air", "[7 0 2]"},
		{"summed", "[1, 0, 2] | bend (x : div 6 x) | sum", "9"},

		// Divisibility is the one place the rule would say something silly. If
		// `divby 0` asked "is the remainder zero" it would call every number
		// divisible by zero; divisibility has its own answer, and it is that
		// nothing divides into zero except zero.
		{"divby zero of a number", "divby 0 5", "Shadow"},
		{"divby zero of zero", "divby 0 0", "Light"},
		{"divby is unchanged otherwise", "divby 3 9", "Light"},
		{"divby sifting", "[0, 1, 2] | sift (divby _ 4) | air", "[1 2]"},

		// A Water is IEEE's business, not ours: it has values for these.
		{"a Water divided by zero", "gt 1000000000.0 (div 1.0 0.0)", "Light"},
		{"a Water NaN is not equal to itself", "eq (div 0.0 0.0) (div 0.0 0.0)", "Shadow"},

		// The remainder takes the sign of the *divisor*, which is Python's rule
		// and not C's. These two used to assert C's answers — -1 and 1 — and
		// were the only place left saying so after the change; the corpus went
		// on passing because nothing in it takes a remainder of a negative.
		// See TestDivisionRoundsDown for the whole table.
		{"a negative remainder", "mod (neg 7) 3", "2"},
		{"a negative divisor", "mod 7 (neg 3)", "-2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "zero.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
