package build_test

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/docs"
)

// Every short example on a docs card is compiled and run, and its answer
// checked. They are all one program, each answer followed by a marker line,
// so the whole file costs one compile rather than two hundred.
func TestCardExamplesRun(t *testing.T) {
	requireCC(t)

	exs := docs.Examples()
	if len(exs) < 100 {
		t.Fatalf("only %d examples parsed out of examples.txt", len(exs))
	}
	const marker = "@@example@@"
	var src strings.Builder
	// Each answer is bound to a name first: a particle such as `where` ends a
	// chain, so it cannot sit inside brackets.
	for i, e := range exs {
		for _, s := range e.Setup {
			src.WriteString(s + "\n")
		}
		fmt.Fprintf(&src, "example%d is %s\nexample%d through air\n%q\n\n", i, e.Expr, i, marker)
	}

	dir := t.TempDir()
	bag := diag.New("examples.weave", src.String())
	res, err := build.Compile("examples.weave", src.String(), build.Options{
		Output: filepath.Join(dir, "program"),
		Opt:    "-O0",
	}, bag)
	if err != nil {
		t.Fatalf("the examples do not compile:\n%s\n%v\n\nsource:\n%s", bag, err, numbered(src.String()))
	}
	cmd := exec.Command(res.Executable)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("the examples failed to run: %v\n%s", err, out.String())
	}
	got := strings.Split(out.String(), marker+"\n")
	if len(got) != len(exs)+1 {
		t.Fatalf("expected %d answers, got %d", len(exs), len(got)-1)
	}
	for i, e := range exs {
		answer := strings.TrimRight(got[i], "\n")
		if answer != e.Gives {
			t.Errorf("examples.txt:%d (%s): %s\n  printed: %s\n  but says: %s",
				e.Line, strings.Join(e.Names, " "), e.Expr, answer, e.Gives)
		}
	}
}

func numbered(src string) string {
	var b strings.Builder
	for i, l := range strings.Split(src, "\n") {
		fmt.Fprintf(&b, "%4d  %s\n", i+1, l)
	}
	return b.String()
}
