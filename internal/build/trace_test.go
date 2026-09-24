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

// `weave trace` reports every top-level definition rather than the output
// expression, which is what the editor plugin shows beside each line. The
// format is deliberately dull: LINE<TAB>NAME<TAB>VALUE, one record per line.
func TestTrace(t *testing.T) {
	requireCC(t)

	src := `nums is [1 2 3]

double n is mul n 2

total is nums | bend double | sum

grid2 is "ab\ncd" | pattern

total
`
	dir := t.TempDir()
	bag := diag.New("trace.weave", src)
	res, err := build.Compile("trace.weave", src, build.Options{
		Output: filepath.Join(dir, "program"),
		Trace:  true,
	}, bag)
	if err != nil {
		t.Fatalf("compiling failed: %v\n%s", err, bag)
	}

	cmd := exec.Command(res.Executable)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("running failed: %v", err)
	}

	want := []string{
		"1\tnums\t[1 2 3]",
		"3\tdouble\tEarth -> Earth", // a function has no value, so its type
		"5\ttotal\t12",
		"7\tgrid2\tab\\ncd\\n", // newlines escaped, so a record is one line
		"9\t\t12",              // the output expression, with an empty name
	}
	got := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("got %d records, want %d:\n%s", len(got), len(want), out.String())
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("record %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

// A chain that sits on one line has one place to report, and is compiled whole
// — the way `weave run` compiles it — rather than stage by stage. A chain
// broken across lines still reports at the end of every line it spans, which is
// the whole point of ghost text and is what the staging is for.
//
// The two halves are one test because the risk is trading one for the other:
// the fast path must not eat the per-line records, and the per-line records
// must not come back to the one-line case.
func TestTraceReportsPerLineOnlyWhereThereAreLines(t *testing.T) {
	requireCC(t)

	src := `nums is [1 2 3]

oneline is nums | bend (x gives mul x 10) | sift (gt 15) | sum

spread is
  nums
    | bend (x gives mul x 10)
    | sift (gt 15)
    | sum

[oneline, spread] | sum
`
	dir := t.TempDir()
	bag := diag.New("trace.weave", src)
	res, err := build.Compile("trace.weave", src, build.Options{
		Output: filepath.Join(dir, "program"),
		Trace:  true,
	}, bag)
	if err != nil {
		t.Fatalf("compiling failed: %v\n%s", err, bag)
	}
	cmd := exec.Command(res.Executable)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("running failed: %v", err)
	}

	want := []string{
		"1\tnums\t[1 2 3]",
		// One line, one record — not one per stage.
		"3\toneline\t50",
		// Four lines, four records: the head and each stage as it ends.
		"6\t\t[1 2 3]",
		"7\t\t[10 20 30]",
		"8\t\t[20 30]",
		"9\tspread\t50",
		"11\t\t100",
	}
	got := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("got %d records, want %d:\n%s", len(got), len(want), out.String())
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("record %d: got %q, want %q", i, got[i], want[i])
		}
	}
}
