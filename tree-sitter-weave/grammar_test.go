// Package treesitter holds no Go code. This test exists so that `go test ./...`
// notices when the grammar stops agreeing with the compiler: every program the
// compiler accepts, the grammar must parse without an ERROR node.
//
// It is skipped when the tree-sitter CLI is not installed, so the rest of the
// suite still runs in a bare environment.
package treesitter_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/format"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/token"
)

// Every program the compiler accepts — the examples, every Advent of Code
// solution, the test programs and the benchmarks — the grammar must parse
// without an ERROR node, as written and as `weave fmt` prints it in each style.
// An editor sees all three: what somebody typed, and what saving it made.
func TestGrammarParsesEveryExample(t *testing.T) {
	requireTreeSitter(t)

	var paths []string
	for _, pattern := range []string{"examples/*.weave", "aoc/*/*.weave", "testdata/*.weave",
		"bench/weave/*.weave", "bench/weave/*/*.weave"} {
		found, err := filepath.Glob(filepath.Join("..", pattern))
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, found...)
	}
	if len(paths) < 50 {
		t.Fatalf("only %d programs found", len(paths))
	}

	dir := t.TempDir()
	var files []string
	for i, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		bag := diag.New(path, string(src))
		check.File(parser.Parse(string(src), bag), bag)
		if !bag.Empty() {
			continue // not a program the compiler accepts
		}
		forms := map[string]string{"raw": string(src)}
		forms["wordy"], _ = format.Source(string(src), path)
		forms["terse"], _ = format.SourceStyle(string(src), path, format.Terse)
		for style, text := range forms {
			name := filepath.Join(dir, fmt.Sprintf("%03d-%s-%s", i, style, filepath.Base(path)))
			if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			files = append(files, name)
		}
	}

	for _, name := range files {
		out, _ := exec.Command("tree-sitter", "parse", "--grammar-path", ".", name).CombinedOutput()
		if strings.Contains(string(out), "ERROR") || strings.Contains(string(out), "MISSING") {
			text, _ := os.ReadFile(name)
			t.Errorf("the grammar does not parse %s:\n%s\n%s", filepath.Base(name), text, out)
		}
	}
}

func TestGrammarCorpus(t *testing.T) {
	requireTreeSitter(t)

	cmd := exec.Command("tree-sitter", "test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("tree-sitter test failed: %v\n%s", err, out)
	}
}

// requireTreeSitter skips when the CLI or a generated parser is missing.
func requireTreeSitter(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tree-sitter"); err != nil {
		t.Skip("tree-sitter CLI not installed")
	}
	if _, err := os.Stat("src/parser.c"); err != nil {
		t.Skip("parser not generated: run `tree-sitter generate` in tree-sitter-weave")
	}
}

// The highlighter's built-in list is written by hand, so it drifts: a verb is
// added or renamed and the editor quietly stops colouring it, or colours a name
// that no longer exists. This holds it to the prelude, which is the same table
// the compiler and `weave verbs` read.
func TestHighlightsListEveryBuiltin(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("queries", "highlights.scm"))
	if err != nil {
		t.Fatal(err)
	}
	// Only the verb list, not the keyword or type lists that follow it.
	block := string(src)
	start := strings.Index(block, "(#any-of? @function.builtin")
	if start < 0 {
		t.Fatal("highlights.scm has no @function.builtin list")
	}
	end := strings.Index(block[start:], "))")
	if end < 0 {
		t.Fatal("the @function.builtin list is not closed")
	}
	block = block[start : start+end]

	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([A-Za-z][A-Za-z0-9]*)"`).FindAllStringSubmatch(block, -1) {
		listed[m[1]] = true
	}
	// `knot` is a constructor spelled in lower case, so it reads as a verb and
	// belongs in this list even though it is not a Value.
	for _, extra := range []string{"knot"} {
		if !listed[extra] {
			t.Errorf("highlights.scm does not colour `%s`", extra)
		}
		delete(listed, extra)
	}

	known := map[string]bool{"knot": true}
	for _, e := range prelude.Values {
		// `Source` is a value, but it is capitalised and coloured as a
		// constant rather than as a verb.
		if e.Name == "Source" {
			known[e.Name] = true
			continue
		}
		known[e.Name] = true
		if !listed[e.Name] {
			t.Errorf("highlights.scm does not colour the built-in `%s`", e.Name)
		}
	}
	for name := range listed {
		if !known[name] {
			t.Errorf("highlights.scm colours `%s`, which is not a built-in", name)
		}
	}
}

// Every reserved word is coloured: a word the lexer reserves and the
// highlighter does not know reads as an ordinary name in the editor, which is
// exactly backwards.
func TestHighlightsListEveryKeyword(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("queries", "highlights.scm"))
	if err != nil {
		t.Fatal(err)
	}
	for kw := range token.Keywords() {
		if !strings.Contains(string(src), `"`+kw+`"`) {
			t.Errorf("highlights.scm does not colour the keyword `%s`", kw)
		}
	}
}

// Every reserved word is reserved in the grammar too. A keyword the grammar
// does not reserve is a keyword only where the parser expects one; anywhere
// two readings of a line both fit, it can be read as a name instead — which is
// how a clause with a guard and its body on the next line came out as one long
// application, with `where` and `is` coloured as names.
func TestGrammarReservesEveryKeyword(t *testing.T) {
	src, err := os.ReadFile("grammar.js")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "reserved: {")
	if start < 0 {
		t.Fatal("grammar.js reserves no words")
	}
	block := text[start:]
	block = block[:strings.Index(block, "\n  },")]
	for kw := range token.Keywords() {
		if !strings.Contains(block, "'"+kw+"'") {
			t.Errorf("grammar.js does not reserve the keyword `%s`", kw)
		}
	}
}

// The plugin ships its own copy of the queries, and `make grammar` copies them
// across. If the two differ, an editor installing the plugin gets stale rules.
func TestPluginQueriesMatch(t *testing.T) {
	names, err := filepath.Glob(filepath.Join("queries", "*.scm"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range names {
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		copied := filepath.Join("..", "weave.nvim", "queries", "weave", filepath.Base(path))
		got, err := os.ReadFile(copied)
		if err != nil {
			t.Fatalf("%s: %v (run `make grammar`)", copied, err)
		}
		if string(got) != string(want) {
			t.Errorf("%s is out of date; run `make grammar`", copied)
		}
	}
}
