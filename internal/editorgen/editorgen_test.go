package editorgen

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/token"
)

var update = flag.Bool("update", false, "rewrite the generated editor files")

// root is the repository root, two directories above this package.
func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// The extension's grammar and vocabulary are generated from the compiler's own
// tables. A verb added to the prelude without regenerating them is a verb the
// editor neither colours nor finds, so this fails until `make editors` runs.
func TestEditorFilesAreCurrent(t *testing.T) {
	for rel, want := range Files() {
		path := filepath.Join(root(t), rel)
		if *update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run `make editors`)", rel, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run `make editors`", rel)
		}
	}
}

// Every reserved word is coloured as something. The grammar lists them by
// role rather than reading them off the table, since the role is the point;
// this holds the lists to the table so a new keyword cannot go uncoloured.
func TestEveryKeywordIsInTheGrammar(t *testing.T) {
	g := string(grammar())
	for word := range token.Keywords() {
		if word == "is" || word == "gives" {
			if !strings.Contains(g, word) {
				t.Errorf("the grammar does not colour %q", word)
			}
			continue
		}
		if !regexp.MustCompile(`[|:]` + regexp.QuoteMeta(word) + `[|)]`).MatchString(g) {
			t.Errorf("the grammar does not colour the keyword %q", word)
		}
	}
}

// A user name that merely starts with a verb is not the verb.
func TestVerbAlternationMatchesWholeWords(t *testing.T) {
	re := regexp.MustCompile(strings.NewReplacer(`(?<!\w)`, `\b`, `(?!\w)`, `\b`).Replace(alternation([]string{"sum", "sums"})))
	for in, want := range map[string]string{"sum": "sum", "sums": "sums", "summit": "", "x sums y": "sums"} {
		if got := re.FindString(in); got != want {
			t.Errorf("%q: matched %q, want %q", in, got, want)
		}
	}
}
