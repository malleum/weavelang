package check

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/types"
)

// A constructor whose fields have names can be given them by name, in any
// order, and a pattern can take apart only the fields it names.
func TestFieldsGivenByName(t *testing.T) {
	ok(t, `Cpu is Cpu (pc Earth) (regs Web Fire Earth) (sent Earth)

start is Cpu (sent is 0) (pc is 3) (regs is web [])

pcOf (Cpu (pc is p)) is p

bump (Cpu (pc is p) (sent is s)) is Cpu (regs is web []) (pc is add p 1) (sent is add s 2)

weave (Cpu (sent is s)) is bump start into add s (pcOf start)
`)
	// The positional forms are what the names turn into, so the two agree on
	// which field is which: `pc` here is the first field however it was given.
	info := ok(t, `Pair is Pair (left Earth) (right Air)

a is Pair (right is "x") (left is 1)
b (Pair (right is r)) is r
b a
`)
	if got := types.String(info.Output); got != "Air" {
		t.Errorf("the named pattern took the wrong field: answered %s", got)
	}
}

func TestFieldsGivenByNameMistakes(t *testing.T) {
	const decl = "Cpu is Cpu (pc Earth) (sent Earth)\nPt is Pt Earth Earth\n"
	for _, tc := range []struct{ src, want string }{
		{"a is Cpu (pc is 1)\na\n", "`Cpu` is missing the field `sent`"},
		{"a is Cpu (pc is 1) (pc is 2) (sent is 0)\na\n", "is given the field `pc` twice"},
		{"a is Cpu (pc is 1) (sant is 0)\na\n", "`Cpu` has no field `sant`"},
		{"a is Cpu (pc is 1) 0\na\n", "some fields by name and some by position"},
		{"a is Pt (x is 1) (y is 2)\na\n", "`Pt`'s fields have no names"},
		{"f (Cpu (pcc is p)) is 0\nf (Cpu 1 2)\n", "`Cpu` has no field `pcc`"},
		{"f (Cpu (pc is p) _) is p\nf (Cpu 1 2)\n", "names some fields and takes others by position"},
		{"a is add (pc is 1) 2\na\n", "belongs inside a constructor"},
		{"a is Held (pc is 1)\na\n", "not declared in this file"},
	} {
		fails(t, decl+tc.src, tc.want)
	}
}

// A misspelt field is one mistake, not two: it is not also reported as the
// field that was meant and so went missing.
func TestAMisspeltFieldIsReportedOnce(t *testing.T) {
	_, errs := run(t, "Cpu is Cpu (pc Earth) (sent Earth)\na is Cpu (pc is 1) (sant is 0)\na\n")
	if strings.Contains(errs, "missing") {
		t.Errorf("a misspelt field was also reported missing:\n%s", errs)
	}
}
