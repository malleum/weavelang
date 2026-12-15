package build_test

import (
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// A Heartstone is the whole number of any size. These hold its arithmetic to
// Go's big integers, which round division down the same way and give the
// remainder the divisor's sign once floored.
func TestHeartstoneArithmeticAgreesWithBigInt(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	pick := func() *big.Int {
		n := new(big.Int)
		switch rng.Intn(4) {
		case 0:
			n.SetInt64(rng.Int63n(1<<40) - 1<<39)
		case 1:
			n.Lsh(big.NewInt(1), uint(rng.Intn(200)))
			n.Sub(n, big.NewInt(int64(rng.Intn(3))))
		default:
			n.Rand(rng, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(1+rng.Intn(60))), nil))
		}
		if rng.Intn(2) == 0 {
			n.Neg(n)
		}
		return n
	}
	lit := func(n *big.Int) string {
		s := new(big.Int).Abs(n).String()
		if n.IsInt64() {
			s = "(hearten " + s + ")"
		}
		if n.Sign() < 0 {
			return "(neg " + s + ")"
		}
		return s
	}
	floorMod := func(a, b *big.Int) *big.Int {
		m := new(big.Int).Rem(a, b)
		if m.Sign() != 0 && m.Sign() != b.Sign() {
			m.Add(m, b)
		}
		return m
	}
	var src, want strings.Builder
	for i := 0; i < 60; i++ {
		a, b := pick(), pick()
		if b.Sign() == 0 {
			b.SetInt64(7)
		}
		q := new(big.Int).Div(new(big.Int).Sub(a, floorMod(a, b)), b)
		for _, c := range []struct {
			verb string
			got  *big.Int
		}{
			{"add", new(big.Int).Add(a, b)}, {"sub", new(big.Int).Sub(a, b)},
			{"mul", new(big.Int).Mul(a, b)}, {"div", q}, {"mod", floorMod(a, b)},
		} {
			fmt.Fprintf(&src, "%s %s %s\n", c.verb, lit(a), lit(b))
			fmt.Fprintf(&want, "%s\n", c.got)
		}
		fmt.Fprintf(&src, "heartstone %q\n", a.String())
		fmt.Fprintf(&want, "Held %s\n", a)
	}
	if got := compileAndRun(t, "heart.weave", src.String(), ""); got != want.String() {
		gl, wl := strings.Split(got, "\n"), strings.Split(want.String(), "\n")
		for i := range wl {
			if i >= len(gl) || gl[i] != wl[i] {
				t.Fatalf("line %d: got %q, want %q", i+1, gl[min(i, len(gl)-1)], wl[i])
			}
		}
	}
}

// The verbs around it, and a Heartstone where the language keeps values: a
// fold's accumulator, a Web's keys, a Circle, a sort, a literal too long for
// an Earth.
func TestHeartstoneGoesWhereAnEarthGoes(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"pow", "hearten 2 | pow _ 200", "1606938044258990275541962092341162602522202993782792835301376"},
		{"a long literal", "add 123456789012345678901234567890 1", "123456789012345678901234567891"},
		{"a fold", "step (a, b) i is (b, add a b)\n\nbraid step (hearten 0, hearten 1) (span 1 300) | former | heartdigits | len", "63"},
		{"a product", "span 1 30 | bend hearten | prod", "265252859812191058636308480000000"},
		{"an empty sum", "[] | bend hearten | sum | add 5", "5"},
		{"gcd and lcm", "gcd (pow (hearten 6) 40) (pow (hearten 4) 30) | air", "1099511627776"},
		{"even and divby", "[even 98765432109876543210, odd 98765432109876543210, divby 3 98765432109876543210] | bend air | join \" \"", "Light Shadow Light"},
		{"a Web key", "w is span 1 50 | braid (m x : put m (mul (hearten x) 100000000000000000000) x) (web [])\n\nget w 4200000000000000000000 else 0", "42"},
		{"a Circle", "c is span 1 100 | bend (x : pow (hearten 2) (hearten x)) | circle\n\nmember c 1267650600228229401496703205376", "Light"},
		{"sorting", "[100000000000000000000, hearten 3, neg 100000000000000000000] | sort | bend air | join \" \"", "-100000000000000000000 3 100000000000000000000"},
		{"earthen", "[earthen (hearten 7), earthen 10000000000000000000] | bend air | join \" \"", "Held 7 Stilled"},
		{"heartbits", "heartbits (hearten 10) | bend air | join \"\"", "1010"},
		{"floor fits", "floor (hearten 12)", "12"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "heart.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Earth and Heartstone stay apart, and the message says how to cross.
func TestEarthAndHeartstoneSayHowToCross(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"span 1 99999999999999999999\n", "too long for an Earth"},
		{"xs is [1 2 3]\n\nadd (hearten 5) (len xs)\n", "`hearten n`"},
		{"span 1 (hearten 3)\n", "`earthen h`"},
	} {
		bag := diag.New("cross.weave", c.src)
		if _, err := build.Compile("cross.weave", c.src, build.Options{Output: t.TempDir() + "/p"}, bag); err == nil ||
			!strings.Contains(bag.String(), c.want) {
			t.Errorf("%q: err %v, diagnostics %q", c.src, err, bag.String())
		}
	}
}
