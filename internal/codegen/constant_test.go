package codegen

import (
	"strings"
	"testing"
)

// A literal made of nothing but literals is static data, and the expression is
// its address: nothing is allocated when it is reached.
func TestALiteralOfConstantsIsBuiltOnce(t *testing.T) {
	cases := []struct{ name, src, want, gone string }{
		{"a Thread of numbers", "f d is nth d [10, 20, 30] else 0\nf 1\n", "w_thread_value(&kt", "w_thread_copy("},
		{"a Thread of knots", "f d is nth d [knot (neg 1) 0, knot 0 1] else knot 0 0\nf 1\n", ".knot = {-1, 0}", "w_thread_copy("},
		{"some text", "f w is eq \"out\" w\nf \"in\"\n", "w_const_obj(W_AIR, &ks", "w_air("},
		{"the characters of some text", "f c is has c (fires \"iol\")\nf 'o'\n", ".fire = 111", "wp_fires("},
		{"a pair", "f n is eq (3, 4) n\nf (1, 2)\n", "W_TWINE | W_TWN_PACKED", "w_twine_copy("},
		{"a Thread of pairs", "f n is len [(0, 1), (1, 0)]\nf 1\n", "w_thread_value(&kt", "w_twine_copy("},
		{"a Thread of texts", "f n is nth n [\"a\", \"b\"] else \"\"\nf 1\n", "w_thread_value(&kt", "w_thread_copy("},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := generate(t, tc.src)
			if !strings.Contains(c, tc.want) {
				t.Errorf("expected %s, got:\n%s", tc.want, c)
			}
			if strings.Contains(c, tc.gone) {
				t.Errorf("expected %s to be gone, got:\n%s", tc.gone, c)
			}
		})
	}
}

// One with a name in it is not a constant, and is built where it stands.
func TestALiteralHoldingAVariableIsStillBuilt(t *testing.T) {
	c := generate(t, "f x is len [x, 1, 2]\nf 1\n")
	if !strings.Contains(c, "w_thread_copy(") {
		t.Errorf("a Thread literal with a variable in it must be built at run time:\n%s", c)
	}
}

// The same constant written twice is one object.
func TestTheSameConstantIsOneObject(t *testing.T) {
	c := generate(t, "f w is and (eq \"out\" w) (neq w \"out\")\nf \"in\"\n")
	if n := strings.Count(c, "\"out\""); n != 1 {
		t.Errorf("the text is emitted %d times, want once:\n%s", n, c)
	}
}

// The name a static is given is not spliced into its definition as text: a
// literal holding whatever the placeholder was had it replaced, and a maze
// with an `@` in it came out with the name of a C variable in the wall.
func TestATextConstantKeepsEveryCharacterItWasWritten(t *testing.T) {
	for _, text := range []string{"#@..*...#", "100%", "a%sb%d", "ks0", "@", "@@_items"} {
		c := generate(t, "f w is eq \""+text+"\" w\nf \"in\"\n")
		if !strings.Contains(c, "\""+text+"\"") {
			t.Errorf("%q is not in the generated C as written:\n%s", text, c)
		}
	}
}

// A Thread that is static data is never handed back to the allocator. `fires`
// answers a fresh array, which the release analysis would free after the call
// it was built for; `fires` of a literal is not a call at all.
func TestAConstantThreadIsNeverReleased(t *testing.T) {
	if n := releases(t, "f c is has c (fires \"iol\")\nf 'o'\n"); n != 0 {
		t.Errorf("got %d releases of a static Thread, want none", n)
	}
	if n := releases(t, "f n is len (fires \"iol\")\nf 1\n"); n != 0 {
		t.Errorf("got %d releases of a static Thread, want none", n)
	}
}

// `-no-specialize` is part of the build the differential suite compares
// everything else with, so it keeps building its literals.
func TestTheReferenceBuildKeepsBuildingItsLiterals(t *testing.T) {
	bag, file, info := parseAndCheck(t, "f d is nth d [10, 20, 30] else 0\nf 1\n")
	c := Generate(file, info, bag, Options{DisableSpecialize: true})
	if strings.Contains(c, "w_thread_value(&kt") || !strings.Contains(c, "w_thread_copy(") {
		t.Errorf("the reference build must build the literal at run time:\n%s", c)
	}
}
