package build_test

import (
	"strings"
	"testing"
)

// Fields given by name are the positional forms by the time anything is
// compiled, so what is worth pinning is that the names reach the right fields:
// given out of order, taken apart in part, and nested.
func TestFieldsGivenByNameReachTheRightFields(t *testing.T) {
	const src = `Cpu is Cpu (pc Earth) (acc Earth) (log Thread Earth)
Game is Game (cpu Cpu) (round Earth)

g is Game (round is 7) (cpu is Cpu (log is [1 2]) (acc is 5) (pc is 0))

step (Game (cpu is Cpu (pc is p) (acc is a))) is
  twist cpu (twist pc (add a)) g

h is step g

weave (Game (cpu is Cpu (pc is p) (log is l)) (round is r)) is h into
  [p, len l, r, acc (cpu h)]
`
	got := compileAndRun(t, "named.weave", src, "")
	if want := "5\n2\n7\n5\n"; strings.TrimLeft(got, "\n") != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
