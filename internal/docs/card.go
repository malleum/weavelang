package docs

// Cards: one name's whole entry as plain text, for `weave doc` and the
// editor's docs window.
//
// The page answers "what is there"; a card answers "what is this word I am
// looking at", which is the question asked from inside a file. So a card
// leads with what the eye wants first — the type, and an example that runs —
// and keeps the paragraphs for after. Keywords, holes and particles get cards
// too: `through` is as much a word to look up as `sift` is, and until now an
// editor asked about one had nothing to say.

import (
	_ "embed"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/malleum/weave"
	"github.com/malleum/weave/internal/prelude"
)

//go:embed examples.txt
var examplesText string

// Example is one short program from examples.txt: the definitions it needs,
// the expression, and what that expression prints through `air`.
type Example struct {
	Names []string
	Setup []string
	Expr  string
	Gives string
	// Line is where the expression sits in examples.txt, for a test that
	// fails to say which one.
	Line int
}

var (
	examplesOnce sync.Once
	allExamples  []Example
	examplesBy   map[string][]Example
)

// ParseExamples reads the examples file's format; see the note at its top.
func ParseExamples(text string) []Example {
	var out []Example
	var names, pending []string
	started, exprLine := false, 0
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], " \t\r")
		switch {
		case strings.HasPrefix(l, "@ "):
			names, pending, started = strings.Fields(l[2:]), nil, true
		case !started:
		case strings.HasPrefix(l, "=>"):
			gives := []string{strings.TrimSpace(strings.TrimPrefix(l, "=>"))}
			for i+1 < len(lines) && strings.HasPrefix(lines[i+1], "=>") {
				i++
				gives = append(gives, strings.TrimSpace(strings.TrimPrefix(strings.TrimRight(lines[i], " \t\r"), "=>")))
			}
			if len(pending) == 0 {
				continue
			}
			out = append(out, Example{
				Names: names,
				Setup: pending[:len(pending)-1],
				Expr:  pending[len(pending)-1],
				Gives: strings.Join(gives, "\n"),
				Line:  exprLine,
			})
			pending = nil
		case l == "":
		default:
			pending, exprLine = append(pending, l), i+1
		}
	}
	return out
}

// Examples is every example in examples.txt.
func Examples() []Example {
	examplesOnce.Do(func() {
		allExamples = ParseExamples(examplesText)
		examplesBy = map[string][]Example{}
		for _, e := range allExamples {
			for _, n := range e.Names {
				examplesBy[n] = append(examplesBy[n], e)
			}
		}
	})
	return allExamples
}

// ExamplesOf is the examples written for one name.
func ExamplesOf(name string) []Example {
	Examples()
	return examplesBy[name]
}

// PuzzleRow is one line of the puzzle index: the shape a puzzle has, and what
// to reach for.
type PuzzleRow struct {
	Section, Says, Reach string
}

// PuzzleRows reads the tables out of docs/puzzles.md.
func PuzzleRows() []PuzzleRow {
	var out []PuzzleRow
	section := ""
	for _, l := range strings.Split(weave.Puzzles, "\n") {
		if strings.HasPrefix(l, "## ") {
			section = strings.TrimSpace(l[3:])
			continue
		}
		if !strings.HasPrefix(l, "| ") || strings.HasPrefix(l, "| :") {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(l), "|"), "|")
		if len(cells) < 2 {
			continue
		}
		says, reach := strings.TrimSpace(cells[0]), strings.TrimSpace(strings.Join(cells[1:], "|"))
		if says == "the puzzle says…" || says == "the input is…" {
			continue
		}
		out = append(out, PuzzleRow{section, says, reach})
	}
	return out
}

// PuzzlesFor is the rows of the puzzle index whose answer uses name in its
// code: what kind of puzzle the word is reached for.
func PuzzlesFor(name string) []PuzzleRow {
	var out []PuzzleRow
	for _, r := range PuzzleRows() {
		if usesWord(r.Reach, name) {
			out = append(out, r)
		}
	}
	return out
}

// usesWord reports whether a word appears as a whole token inside one of the
// text's `code` spans.
func usesWord(text, word string) bool {
	parts := strings.Split(text, "`")
	for i := 1; i < len(parts); i += 2 {
		for _, tok := range strings.FieldsFunc(parts[i], func(r rune) bool {
			return r == ' ' || r == '(' || r == ')' || r == ',' || r == '[' || r == ']'
		}) {
			if tok == word {
				return true
			}
		}
	}
	return false
}

// Cheatsheet is the puzzle index laid out for a narrow window: each section,
// and under it each shape of puzzle beside what to reach for. The left column
// loses its backticks so that it lines up however the code is shown; a shape
// too long for the column puts its answer on the line below.
func Cheatsheet() string {
	const width = 36
	var b strings.Builder
	b.WriteString("Puzzle shapes: find the one your puzzle has, then read across\n")
	section := ""
	for _, r := range PuzzleRows() {
		if r.Section != section {
			section = r.Section
			fmt.Fprintf(&b, "\n%s\n", section)
		}
		says := strings.ReplaceAll(r.Says, "`", "")
		n := len([]rune(says))
		if n > width {
			fmt.Fprintf(&b, "  %s\n  %s  %s\n", says, strings.Repeat(" ", width), r.Reach)
			continue
		}
		fmt.Fprintf(&b, "  %s%s  %s\n", says, strings.Repeat(" ", width-n), r.Reach)
	}
	return b.String()
}

// Names is every name a card can be drawn for, sorted.
func Names() []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	p := Build()
	for _, g := range p.Groups {
		for _, v := range g.Verbs {
			add(v.Name)
		}
	}
	for _, w := range p.Words {
		add(w.Name)
	}
	for _, w := range p.Talent {
		add(w.Name)
	}
	for _, s := range p.Shapes {
		add(s.Name)
		for _, c := range s.Ctors {
			add(c.Name)
		}
	}
	sort.Strings(out)
	return out
}

// Card is one name's entry, or false when the name is none of Weave's own.
// `gives` and `:` are one token, so asking for either finds the card both
// are on; the same for `|` and `through`, and `_` and `this`.
func Card(name string) (string, bool) {
	p := Build()
	for _, g := range p.Groups {
		for _, v := range g.Verbs {
			if v.Name == name {
				return verbCard(v), true
			}
		}
	}
	for _, w := range p.Words {
		if w.Name == name {
			return wordCard(w, sectionNoun(w.Section)), true
		}
	}
	for _, w := range p.Talent {
		if w.Name == name {
			return wordCard(w, "talent"), true
		}
	}
	for _, s := range p.Shapes {
		if s.Name == name {
			return shapeCard(s), true
		}
		for _, c := range s.Ctors {
			if c.Name == name {
				return ctorCard(s, c), true
			}
		}
	}
	return "", false
}

func sectionNoun(section string) string {
	switch section {
	case "Keywords":
		return "keyword"
	case "Particles":
		return "particle"
	case "Holes":
		return "hole"
	case "Symbols":
		return "symbol"
	}
	return strings.ToLower(section)
}

func verbCard(v Verb) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s :: %s\n", v.Name, v.Sig)
	if v.Where != "" {
		fmt.Fprintf(&b, "  where %s\n", v.Where)
	}
	tag := v.Group
	if v.Aka != "" {
		tag = v.Aka + "  ·  " + v.Group
	}
	if m := prelude.ModuleOf(v.Name); m != "" {
		tag += "  ·  after `daes " + m + "`"
	}
	fmt.Fprintf(&b, "  %s\n", tag)
	writeExamples(&b, v.Name)
	fmt.Fprintf(&b, "\n%s\n", v.Doc)
	if v.Gloss != "" && v.Gloss != v.Doc {
		fmt.Fprintf(&b, "\n%s\n", capital(v.Gloss))
	}
	writePuzzles(&b, v.Name)
	return b.String()
}

func wordCard(w Word, noun string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  ·  %s\n", w.Name, noun)
	fmt.Fprintf(&b, "  %s\n", w.Means)
	writeExamples(&b, w.Name)
	if w.Gloss != "" {
		fmt.Fprintf(&b, "\n%s\n", capital(w.Gloss))
	}
	writePuzzles(&b, w.Name)
	return b.String()
}

func shapeCard(s Shape) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  ·  type", s.Name)
	if s.Kind != "" && s.Kind != s.Name {
		fmt.Fprintf(&b, "  ·  %s", s.Kind)
	}
	b.WriteString("\n")
	if s.Gloss != "" {
		fmt.Fprintf(&b, "\n%s\n", capital(s.Gloss))
	}
	if len(s.Ctors) > 0 {
		b.WriteString("\nBuilt with\n")
		for _, c := range s.Ctors {
			fmt.Fprintf(&b, "  %s :: %s\n", c.Name, c.Sig)
		}
	}
	writeExamples(&b, s.Name)
	return b.String()
}

func ctorCard(s Shape, c Ctor) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s :: %s\n", c.Name, c.Sig)
	fmt.Fprintf(&b, "  builds a %s\n", s.Name)
	writeExamples(&b, c.Name)
	if c.Doc != "" {
		fmt.Fprintf(&b, "\n%s\n", capital(c.Doc))
	}
	return b.String()
}

// writeExamples sets the examples out the way they would be typed, with the
// answer as a comment after the expression, the comments of one card lined
// up — or the answer under the expression, when the two would not fit on one
// line.
func writeExamples(b *strings.Builder, name string) {
	exs := ExamplesOf(name)
	if len(exs) == 0 {
		return
	}
	const most = 70
	col := 0
	for _, e := range exs {
		n := len([]rune(e.Expr))
		if !strings.Contains(e.Gives, "\n") && n+len([]rune(e.Gives)) <= most-5 && n > col {
			col = n
		}
	}
	b.WriteString("\n")
	for _, e := range exs {
		for _, s := range e.Setup {
			fmt.Fprintf(b, "  %s\n", s)
		}
		n := len([]rune(e.Expr))
		gives := strings.Split(e.Gives, "\n")
		if len(gives) == 1 && n <= col {
			fmt.Fprintf(b, "  %s%s   # %s\n", e.Expr, strings.Repeat(" ", col-n), gives[0])
			continue
		}
		fmt.Fprintf(b, "  %s\n", e.Expr)
		for _, g := range gives {
			fmt.Fprintf(b, "  # %s\n", g)
		}
	}
}

func writePuzzles(b *strings.Builder, name string) {
	rows := PuzzlesFor(name)
	if len(rows) == 0 {
		return
	}
	b.WriteString("\nFor puzzles like\n")
	for _, r := range rows {
		fmt.Fprintf(b, "  %s: %s  →  %s\n", strings.ToLower(r.Section), r.Says, r.Reach)
	}
}

// capital starts a gloss, written to follow a name, as a sentence.
func capital(s string) string {
	if s == "" || s[0] == '`' {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r)
}

// Related answers the names whose entry mentions query, for a word that has
// no card of its own: a word from another language, or half a name.
func Related(query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var exact, rest []string
	p := Build()
	consider := func(name, search string) {
		switch {
		case strings.ToLower(name) == q:
			exact = append(exact, name)
		case strings.Contains(search, q):
			rest = append(rest, name)
		}
	}
	for _, g := range p.Groups {
		for _, v := range g.Verbs {
			consider(v.Name, v.Search)
		}
	}
	for _, w := range p.Words {
		consider(w.Name, w.Search)
	}
	for _, s := range p.Shapes {
		consider(s.Name, s.Search)
	}
	return append(exact, rest...)
}

// Brief is a few words on a name, for a list of names to choose from: what
// it is called elsewhere, or the start of what it does.
func Brief(name string) string {
	p := Build()
	for _, g := range p.Groups {
		for _, v := range g.Verbs {
			if v.Name == name {
				if v.Aka != "" {
					return v.Aka
				}
				return clip(v.Doc, 60)
			}
		}
	}
	for _, w := range p.Words {
		if w.Name == name {
			return clip(w.Means, 60)
		}
	}
	for _, s := range p.Shapes {
		if s.Name == name {
			return "a type: " + clip(s.Gloss, 50)
		}
	}
	return ""
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n]), " ,;:") + "…"
}

// ExampleCode is a name's examples as a block of Weave, answers as comments,
// for an editor's hover; empty when the name has none.
func ExampleCode(name string) string {
	var b strings.Builder
	writeExamples(&b, name)
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		out = append(out, strings.TrimPrefix(l, "  "))
	}
	if len(out) == 1 && out[0] == "" {
		return ""
	}
	return strings.Join(out, "\n")
}

// WordCard is a keyword's, particle's or hole's entry as Markdown, for an
// editor's hover; false for any other name.
func WordCard(name string) (string, bool) {
	for _, w := range Build().Words {
		if w.Name != name {
			continue
		}
		md := fmt.Sprintf("`%s` · %s — %s", w.Name, sectionNoun(w.Section), w.Means)
		if ex := ExampleCode(name); ex != "" {
			md += "\n\n```weave\n" + ex + "\n```"
		}
		if w.Gloss != "" {
			md += "\n\n" + capital(w.Gloss)
		}
		return md, true
	}
	return "", false
}
