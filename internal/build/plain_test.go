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
	"github.com/malleum/weave/internal/prelude"
)

// docs/plain.md is the reference that says what every verb does in plain
// words, and each of its verb tables has a row per verb: the call, what it
// does, an example, and what the example gives. A table row is not a code
// block, so TestDocumentationExamplesRun never sees it — and a claim about
// what a verb answers is exactly the kind of thing that goes stale without
// anybody noticing. These two tests are what stop that.

const plainHeader = "| Verb | What it does | Example | Gives |"

// plainRow is one row of a verb table.
type plainRow struct {
	line          int
	call, example string
	gives         string
}

// plainRows reads every row of every verb table in the document.
func plainRows(t *testing.T) []plainRow {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "docs", "plain.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	var rows []plainRow
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != plainHeader {
			continue
		}
		// The header, then the separator, then rows until a blank line.
		for j := i + 2; j < len(lines) && strings.HasPrefix(lines[j], "|"); j++ {
			cells := splitRow(lines[j])
			if len(cells) != 4 {
				t.Fatalf("plain.md:%d: a verb row has %d cells, not 4: %s", j+1, len(cells), lines[j])
			}
			rows = append(rows, plainRow{
				line:    j + 1,
				call:    codeSpan(cells[0]),
				example: codeSpan(cells[2]),
				gives:   codeSpan(cells[3]),
			})
		}
	}
	if len(rows) == 0 {
		t.Fatal("plain.md has no verb tables")
	}
	return rows
}

// splitRow cuts a Markdown table row into its cells. A `|` inside a cell is
// written `\|`, which is how Markdown keeps a pipeline in a table, so only an
// unescaped one divides cells.
func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if line[i] == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(line[i])
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

// codeSpan is the text inside a cell's backticks, or "" for an empty cell.
func codeSpan(cell string) string {
	cell = strings.TrimSpace(cell)
	if len(cell) >= 2 && cell[0] == '`' && cell[len(cell)-1] == '`' {
		return cell[1 : len(cell)-1]
	}
	return cell
}

// Every example gives what its row says.
//
// All of them go into one program, a line each, rather than a program each:
// this is a table of well over two hundred rows and compiling one at a time
// would take minutes. What that costs is that one example that does not
// compile stops the rest — so a failed compile is mapped back from the line it
// names to the row it came from.
func TestPlainReferenceExamples(t *testing.T) {
	requireCC(t)

	var run []plainRow
	for _, r := range plainRows(t) {
		if r.example != "" {
			run = append(run, r)
		}
	}

	// The game module's verbs are in the tables too, so the program asks for
	// it. Nothing it brings shadows anything else, which the module's own
	// tests hold.
	const head = "daes daemar\n\n"
	var src strings.Builder
	src.WriteString(head)
	for _, r := range run {
		src.WriteString("air (" + r.example + ")\n")
	}

	dir := t.TempDir()
	bag := diag.New("plain.weave", src.String())
	res, err := build.Compile("plain.weave", src.String(), build.Options{
		Output: filepath.Join(dir, "program"),
		Opt:    "-O0",
	}, bag)
	if err != nil {
		for _, d := range bag.All() {
			// Lines 1 and 2 are the module line and a blank; example k is on
			// line k+3.
			if k := d.Pos.Line - 3; k >= 0 && k < len(run) {
				t.Errorf("plain.md:%d: the example for `%s` does not compile: %s",
					run[k].line, run[k].call, d.Msg)
			}
		}
		t.Fatalf("the examples do not compile: %v\n%s", err, bag)
	}

	cmd := exec.Command(res.Executable)
	cmd.Stdin = strings.NewReader("")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("running the examples failed: %v", err)
	}
	got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(got) != len(run) {
		t.Fatalf("%d examples printed %d lines: one of them gives more than one line, "+
			"which a table cell cannot show", len(run), len(got))
	}
	for i, r := range run {
		if got[i] != r.gives {
			t.Errorf("plain.md:%d: `%s` gives `%s`, but the table says `%s`",
				r.line, r.example, got[i], r.gives)
		}
	}
	t.Logf("checked %d examples", len(run))
}

// Every name the language has — the always-on vocabulary and every module's —
// has a row. A verb added without one fails here, so the plain reference
// cannot quietly fall behind the language it describes.
func TestEveryVerbIsInThePlainReference(t *testing.T) {
	described := map[string]bool{}
	for _, r := range plainRows(t) {
		name, _, _ := strings.Cut(r.call, " ")
		described[name] = true
	}
	for _, e := range prelude.AllValues() {
		if !described[e.Name] {
			t.Errorf("`%s` has no row in docs/plain.md", e.Name)
		}
	}
}
