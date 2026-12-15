package format

import (
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/lexer"
	"github.com/malleum/weave/internal/mdblock"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/token"
)

// The formatter is run over every program in the repository — the examples,
// every Advent of Code solution, every block in the documentation — and over
// each of them again after it has been knocked about in ways that do not change
// what it means: spaces added between words, comments added at the ends of
// lines and on lines of their own, blank lines, and each punctuation word
// swapped for its symbol. Whatever went in, what comes out has to be the same
// program, keep every comment, and come out the same if formatted again; and
// nothing anyone types may make it panic.

// repoPrograms is every whole program in the repository that compiles, keyed
// by where it came from. WEAVE_FORMAT_CORPUS adds a directory of more.
func repoPrograms(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..")
	out := map[string]string{}
	add := func(name, src string) {
		bag := diag.New(name, src)
		file := parser.Parse(src, bag)
		if !bag.Empty() {
			return
		}
		check.File(file, bag)
		if bag.Empty() {
			out[name] = src
		}
	}
	dirs := []string{"examples", "aoc", "testdata", "bench"}
	if extra := os.Getenv("WEAVE_FORMAT_CORPUS"); extra != "" {
		dirs = append(dirs, extra)
	}
	for _, dir := range dirs {
		base := dir
		if !filepath.IsAbs(dir) {
			base = filepath.Join(root, dir)
		}
		_ = filepath.Walk(base, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && strings.HasSuffix(p, ".weave") {
				b, _ := os.ReadFile(p)
				add(p, string(b))
			}
			return nil
		})
	}
	docs, _ := filepath.Glob(filepath.Join(root, "*.md"))
	more, _ := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	for _, p := range append(docs, more...) {
		b, _ := os.ReadFile(p)
		for i, blk := range mdblock.Blocks(string(b)) {
			if !blk.Fragment {
				add(p+"#"+string(rune('a'+i%26))+strings.Repeat("'", i/26), blk.Src)
			}
		}
	}
	if len(out) < 100 {
		t.Fatalf("only %d programs found; the corpus is not where it was expected", len(out))
	}
	return out
}

// comments is every comment's text, sorted.
func comments(src string) []string {
	_, cs := lexer.LexAll(src, diag.New("x", src))
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		if t := strings.TrimSpace(c.Text); t != "" {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// holdsUp checks the properties for one program, and says what broke.
func holdsUp(t *testing.T, name, src, wantShape string) bool {
	t.Helper()
	once, err := Source(src, name)
	if err != nil {
		t.Errorf("%s: does not format: %v\n%s", name, err, src)
		return false
	}
	twice, err := Source(once, name)
	if err != nil || twice != once {
		t.Errorf("%s: not idempotent (err %v)\nonce:\n%s\ntwice:\n%s", name, err, once, twice)
		return false
	}
	if got := shapeQuiet(once); got != wantShape {
		t.Errorf("%s: formatting changed the program\ninput:\n%s\noutput:\n%s", name, src, once)
		return false
	}
	if a, b := comments(src), comments(once); strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Errorf("%s: comments changed\nbefore: %q\nafter:  %q\noutput:\n%s", name, a, b, once)
		return false
	}
	terse, err := SourceStyle(src, name, Terse)
	if err != nil {
		t.Errorf("%s: does not format tersely: %v", name, err)
		return false
	}
	if again, _ := SourceStyle(terse, name, Terse); again != terse {
		t.Errorf("%s: terse style not idempotent\nonce:\n%s\ntwice:\n%s", name, terse, again)
		return false
	}
	if back, _ := Source(terse, name); back != once {
		t.Errorf("%s: terse output does not format back to the same program\nterse:\n%s\nback:\n%s\nonce:\n%s", name, terse, back, once)
		return false
	}
	if got := shapeQuiet(terse); got != wantShape {
		t.Errorf("%s: terse formatting changed the program\noutput:\n%s", name, terse)
		return false
	}
	return true
}

// shapeQuiet is shapeOf for a program known to compile, answering "" if it
// does not.
func shapeQuiet(src string) string {
	bag := diag.New("x.weave", src)
	file := parser.Parse(src, bag)
	if !bag.Empty() {
		return ""
	}
	check.File(file, bag)
	if !bag.Empty() {
		return ""
	}
	walkLambdas(file, func(l *ast.Lambda) {
		if cand, _ := holeCandidate(l); cand != nil {
			l.Params = cand.Params
		}
	})
	return ast.DumpFile(file)
}

func TestTheFormatterOverEveryProgram(t *testing.T) {
	for name, src := range repoPrograms(t) {
		holdsUp(t, name, src, shapeQuiet(src))
	}
}

// perturb changes a program's layout and spelling but not its meaning. Some
// changes produce something that no longer parses — a comment pushed into the
// middle of a construct that cannot hold one — and those are skipped, not
// failed: the property is about what the formatter does with programs.
func perturb(r *rand.Rand, src string) string {
	toks := lexer.Lex(src, diag.New("x", src))
	lines := strings.Split(src, "\n")
	// Positions are 1-based lines and columns; edit from the end of each line
	// backwards so earlier columns stay valid.
	type edit struct {
		line, col int
		insert    string
		replace   int // characters to remove first
	}
	var edits []edit
	for _, tk := range toks {
		if tk.Pos.Line < 1 || tk.Pos.Line > len(lines) {
			continue
		}
		line := lines[tk.Pos.Line-1]
		col := tk.Pos.Col - 1
		if col <= 0 || col > len(line) {
			continue
		}
		switch {
		case r.Intn(6) == 0 && line[col-1] == ' ':
			edits = append(edits, edit{tk.Pos.Line, col, strings.Repeat(" ", 1+r.Intn(3)), 0})
		case tk.Kind == token.Colon && strings.HasPrefix(line[col:], "gives") && r.Intn(2) == 0:
			edits = append(edits, edit{tk.Pos.Line, col, ":", 5})
		case tk.Kind == token.Colon && strings.HasPrefix(line[col:], ":") && r.Intn(2) == 0:
			edits = append(edits, edit{tk.Pos.Line, col, "gives", 1})
		case tk.Kind == token.Pipe && strings.HasPrefix(line[col:], "through") && r.Intn(2) == 0:
			edits = append(edits, edit{tk.Pos.Line, col, "|", 7})
		case tk.Kind == token.Pipe && strings.HasPrefix(line[col:], "|") && r.Intn(2) == 0:
			edits = append(edits, edit{tk.Pos.Line, col, "through", 1})
		}
	}
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].line != edits[j].line {
			return edits[i].line < edits[j].line
		}
		return edits[i].col > edits[j].col
	})
	for _, e := range edits {
		l := lines[e.line-1]
		if e.col+e.replace > len(l) {
			continue
		}
		lines[e.line-1] = l[:e.col] + e.insert + l[e.col+e.replace:]
	}
	// Comments and blank lines.
	var out []string
	for i, l := range lines {
		if strings.TrimSpace(l) != "" && r.Intn(8) == 0 {
			indent := l[:len(l)-len(strings.TrimLeft(l, " "))]
			out = append(out, indent+"# above "+string(rune('a'+i%26)))
		}
		if strings.TrimSpace(l) != "" && !strings.Contains(l, "#") && r.Intn(8) == 0 {
			l += "  # after " + string(rune('a'+i%26))
		}
		out = append(out, l)
		if r.Intn(12) == 0 {
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n")
}

// seed is the random seed a test runs with: its own, unless WEAVE_FORMAT_SEED
// asks for another stream.
func seed(own int64) int64 {
	if s := os.Getenv("WEAVE_FORMAT_SEED"); s != "" {
		n, _ := strconv.ParseInt(s, 10, 64)
		return own + n*1000
	}
	return own
}

func TestTheFormatterUnderPerturbation(t *testing.T) {
	rounds := 3
	if s := os.Getenv("WEAVE_FORMAT_ROUNDS"); s != "" {
		rounds = len(s) * 10
	}
	r := rand.New(rand.NewSource(seed(1)))
	tried, kept := 0, 0
	for name, src := range repoPrograms(t) {
		want := shapeQuiet(src)
		for i := 0; i < rounds; i++ {
			mutated := perturb(r, src)
			tried++
			if shapeQuiet(mutated) != want {
				continue // the change did not survive parsing; not the formatter's business
			}
			kept++
			if !holdsUp(t, name+" (perturbed)", mutated, want) {
				break
			}
		}
	}
	if kept*2 < tried {
		t.Errorf("only %d of %d perturbations still compiled; the perturbation is too rough to test much", kept, tried)
	}
}

// Nothing typed into an editor may make the formatter panic: it is run on
// every save, on a file that is half-written. Cut programs short, splice
// pieces of them together, delete and duplicate characters, and format each.
func TestTheFormatterNeverPanics(t *testing.T) {
	r := rand.New(rand.NewSource(seed(2)))
	var srcs []string
	for _, s := range repoPrograms(t) {
		srcs = append(srcs, s)
	}
	sort.Strings(srcs)
	junk := []string{"(", ")", "[", "]", "{", "}", "\"", "'", "#", "\n", "  ", "\t", "ward ", "weave ", "is ", ": ", "|", "..", "_", "gives", "Held", "\r\n", "é", "→"}
	n := 3000
	if os.Getenv("WEAVE_FORMAT_ROUNDS") != "" {
		n = 100000
	}
	for i := 0; i < n; i++ {
		src := srcs[r.Intn(len(srcs))]
		switch r.Intn(5) {
		case 0:
			src = src[:r.Intn(len(src)+1)]
		case 1:
			at := r.Intn(len(src) + 1)
			src = src[:at] + junk[r.Intn(len(junk))] + src[at:]
		case 2:
			if len(src) > 2 {
				a := r.Intn(len(src))
				b := a + r.Intn(len(src)-a)
				src = src[:a] + src[b:]
			}
		case 3:
			other := srcs[r.Intn(len(srcs))]
			src = src[:r.Intn(len(src)+1)] + other[r.Intn(len(other)+1):]
		case 4:
			ls := strings.Split(src, "\n")
			j := r.Intn(len(ls))
			ls = append(ls[:j], append([]string{strings.Repeat(" ", r.Intn(6)) + ls[r.Intn(len(ls))]}, ls[j:]...)...)
			src = strings.Join(ls, "\n")
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("the formatter panicked: %v\non:\n%s", p, src)
				}
			}()
			if out, err := Source(src, "fuzz.weave"); err == nil {
				// What it accepted, it must accept again unchanged.
				if again, err := Source(out, "fuzz.weave"); err != nil || again != out {
					t.Errorf("accepted input formats differently the second time (err %v)\ninput:\n%s\nonce:\n%s\ntwice:\n%s", err, src, out, again)
				}
			}
			_, _ = SourceStyle(src, "fuzz.weave", Terse)
		}()
	}
}
