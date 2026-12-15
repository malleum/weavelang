package mdblock_test

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/mdblock"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/prelude"
)

// A ```weave-part block is parsed and never compiled, because it is written
// with names it does not define: `walk`, `step`, `grid` are the placeholders a
// fragment exists to use. That is also how SPEC came to show `bend fst` for
// years, `fst` never having been a verb.
//
// A placeholder and a missing verb look the same to the parser, so this asks
// a narrower question that does tell them apart: is the name one that other
// languages use for something Weave has under another name? A fragment that
// says `fst`, `filter` or `foldl` is reaching for a verb, not inventing a
// helper — and the alias table already knows what that verb is called here.
func TestFragmentsSpellVerbsTheWeaveWay(t *testing.T) {
	docs, err := filepath.Glob(filepath.Join("..", "..", "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	docs = append(docs, filepath.Join("..", "..", "README.md"), filepath.Join("..", "..", "SPEC.md"))

	ours := map[string]bool{}
	for _, e := range prelude.AllValues() {
		ours[e.Name] = true
	}
	checked := 0
	for _, path := range docs {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range mdblock.Blocks(string(src)) {
			if !b.Fragment {
				continue
			}
			checked++
			name := filepath.Base(path) + ":" + itoa(b.Line+1)
			bag := diag.New(name, b.Src)
			f := parser.Parse(b.Src, bag)
			if !bag.Empty() {
				continue // TestDocumentationExamplesRun reports it
			}
			for _, w := range strays(f, ours) {
				t.Errorf("%s uses `%s`, which is not a Weave verb: %s", name, w, prelude.ElsewhereHint(w))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no weave-part blocks found")
	}
}

// strays answers the names a fragment uses and defines nowhere that other
// languages use for one of Weave's verbs.
func strays(f *ast.File, ours map[string]bool) []string {
	defined := map[string]bool{}
	for _, d := range f.Decls {
		defined[d.Name] = true
		if d.Pat != nil {
			ast.BindPatternVars(d.Pat, defined)
		}
	}
	for _, td := range f.Types {
		for _, ct := range td.Ctors {
			for _, n := range ct.FieldNames {
				defined[n] = true
			}
		}
	}
	free := map[string]bool{}
	for _, d := range f.Decls {
		for _, cl := range d.Clauses {
			bound := map[string]bool{}
			for _, p := range cl.Params {
				ast.BindPatternVars(p, bound)
			}
			if cl.Guard != nil {
				ast.FreeVars(cl.Guard, bound, free)
			}
			ast.FreeVars(cl.Body, bound, free)
		}
	}
	for _, out := range f.Outputs {
		ast.FreeVars(out, map[string]bool{}, free)
	}
	var out []string
	for n := range free {
		if defined[n] || ours[n] {
			continue
		}
		if len(prelude.KnownElsewhere(n)) > 0 {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func itoa(n int) string { return strconv.Itoa(n) }

// The bug that started this: SPEC showed `bend fst`. Placeholders a fragment
// defines nowhere — `walk`, `step` — are left alone.
func TestStraysCatchesTheNameThatWasMeantToBeAVerb(t *testing.T) {
	ours := map[string]bool{}
	for _, e := range prelude.AllValues() {
		ours[e.Name] = true
	}
	src := "pairs | bend fst | walk step\n"
	bag := diag.New("frag", src)
	f := parser.Parse(src, bag)
	if !bag.Empty() {
		t.Fatal(bag)
	}
	if got := strings.Join(strays(f, ours), " "); got != "fst" {
		t.Errorf("strays answered %q, want fst", got)
	}
}
