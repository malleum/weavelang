package build_test

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// `peek` is the one verb whose point is a side effect, so it is held to two
// things: the answer on standard output is what it would be without the peeks,
// and the peeks arrive on standard error, one value a line, in the order the
// program reached them — each turn of a loop, each element of a chain. Two
// parts of one expression that do not depend on each other are not ordered:
// the language does not say which is worked out first, and the build that
// fuses a chain and the one that does not disagree. So each line peeks once.
// Built with regions on and off, since a peek inside a turn renders into
// storage the turn then hands back.
func TestPeekPrintsToStandardErrorAndChangesNothing(t *testing.T) {
	requireCC(t)
	const src = `go 0 acc is acc
go n acc is go (dec n) (peek (add acc n))

first is go 3 0

# Reading first before the chain is what orders the two loops' peeks.
total is add first ([1 2 3] through bend (x gives peek (mul x 2)) through sum)

[first, total]
  as air
  through join " "
`
	for _, o := range []build.Options{{}, {DisableRegions: true}, {DisableFusion: true}} {
		dir := t.TempDir()
		o.Output = filepath.Join(dir, "program")
		bag := diag.New("peek.weave", src)
		res, err := build.Compile("peek.weave", src, o, bag)
		if err != nil {
			t.Fatalf("compiling: %v\n%s", err, bag)
		}
		cmd := exec.Command(res.Executable)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil {
			t.Fatalf("running: %v\n%s", err, errOut.String())
		}
		if got := strings.TrimSpace(out.String()); got != "6 18" {
			t.Errorf("%+v: standard output %q, want %q", o, got, "6 18")
		}
		if got, want := errOut.String(), "3\n5\n6\n2\n4\n6\n"; got != want {
			t.Errorf("%+v: standard error %q, want %q", o, got, want)
		}
	}
}
