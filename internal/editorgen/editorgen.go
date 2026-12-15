// Package editorgen writes the parts of the VS Code extension that are facts
// about the language rather than about the editor: the TextMate grammar's
// word lists, and the vocabulary the extension's search and cheat sheet read.
//
// They are generated from the same prelude and keyword table the compiler
// uses, and a test fails when the committed copies are stale, so a verb cannot
// be added without the editor colouring it and finding it. Regenerate with
//
//	make editors
package editorgen

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/malleum/weave/internal/docs"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/token"
)

// Dir is where the extension lives, relative to the repository root.
const Dir = "editors/vscode"

// Files are the generated files, keyed by their path from the repository root.
func Files() map[string][]byte {
	return map[string][]byte{
		Dir + "/syntaxes/weave.tmLanguage.json": grammar(),
		Dir + "/data/words.json":                words(),
	}
}

// ------------------------------------------------------------------ grammar

// rule is one TextMate pattern. Only the fields this grammar uses.
type rule struct {
	Name          string          `json:"name,omitempty"`
	ContentName   string          `json:"contentName,omitempty"`
	Match         string          `json:"match,omitempty"`
	Begin         string          `json:"begin,omitempty"`
	End           string          `json:"end,omitempty"`
	Include       string          `json:"include,omitempty"`
	Captures      map[string]rule `json:"captures,omitempty"`
	BeginCaptures map[string]rule `json:"beginCaptures,omitempty"`
	EndCaptures   map[string]rule `json:"endCaptures,omitempty"`
	Patterns      []rule          `json:"patterns,omitempty"`
}

func inc(name string) rule { return rule{Include: "#" + name} }

func cap(names ...string) map[string]rule {
	out := map[string]rule{}
	for i, n := range names {
		if n != "" {
			out[itoa(i+1)] = rule{Name: n}
		}
	}
	return out
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// alternation is a regular expression matching any of the words whole.
func alternation(words []string) string {
	sorted := append([]string{}, words...)
	// Longest first, so `sums` is not read as `sum` and an `s`.
	sort.Slice(sorted, func(i, j int) bool {
		if len(sorted[i]) != len(sorted[j]) {
			return len(sorted[i]) > len(sorted[j])
		}
		return sorted[i] < sorted[j]
	})
	quoted := make([]string, len(sorted))
	for i, w := range sorted {
		quoted[i] = regexp.QuoteMeta(w)
	}
	return `(?<!\w)(?:` + strings.Join(quoted, "|") + `)(?!\w)`
}

// Verbs are the always-on vocabulary: what a program may call without saying
// `daes`. A module's verbs are left out on purpose — `down`, `key` and `tick`
// are names a solution uses for its own things, and colouring them as
// built-ins in every file would be wrong in most.
func coreVerbs() []string {
	var out []string
	for _, e := range prelude.Values {
		if e.Name == "Source" || token.LookupIdent(e.Name) != token.Lower {
			continue
		}
		if strings.ToLower(e.Name[:1]) != e.Name[:1] {
			continue
		}
		out = append(out, e.Name)
	}
	return out
}

func coreTypes() []string {
	var out []string
	for _, sh := range docs.Build().Shapes {
		if prelude.ModuleOf(sh.Name) == "" {
			out = append(out, sh.Name)
		}
	}
	return out
}

func coreCtors() []string {
	var out []string
	for _, c := range prelude.Ctors {
		if c.Name == "Light" || c.Name == "Shadow" {
			continue
		}
		out = append(out, c.Name)
	}
	return out
}

func grammar() []byte {
	keywords := []string{"weave", "channel", "ward", "glimpse", "into", "remember", "inplace", "daes", "where"}
	particles := []string{"through", "as", "else", "failing"}
	holes := []string{"this", "that", "former", "latter", "fore", "mid", "aft"}
	// Every reserved word is in exactly one of the lists above, or is `is` or
	// `gives`; the test holds the lists to the keyword table.

	repo := map[string]rule{
		"comment": {Name: "comment.line.number-sign.weave", Match: `#.*$`},
		"string": {
			Name: "string.quoted.double.weave", Begin: `"`, End: `"`,
			BeginCaptures: cap("punctuation.definition.string.begin.weave"),
			EndCaptures:   cap("punctuation.definition.string.end.weave"),
			Patterns:      []rule{{Name: "constant.character.escape.weave", Match: `\\.`}},
		},
		"char": {Name: "string.quoted.single.weave", Match: `'(?:\\.|[^'\\])'`},
		"number": {
			Name:  "constant.numeric.weave",
			Match: `(?<![\w.])[0-9][0-9_]*(?:\.[0-9][0-9_]*)?(?![\w])`,
		},
		"keyword":  {Name: "keyword.control.weave", Match: alternation(keywords)},
		"is":       {Name: "keyword.operator.definition.weave", Match: `(?<!\w)is(?!\w)|=`},
		"particle": {Name: "keyword.operator.word.particle.weave", Match: alternation(particles)},
		"gives":    {Name: "keyword.operator.gives.weave", Match: `(?<!\w)gives(?!\w)|(?<!:):(?!:)`},
		"hole":     {Name: "variable.language.hole.weave", Match: alternation(holes) + `|(?<!\w)_(?!\w)`},
		"operator": {Name: "keyword.operator.weave", Match: `\||::|->|\.\.`},
		"boolean":  {Name: "constant.language.boolean.weave", Match: alternation([]string{"Light", "Shadow"})},
		"source":   {Name: "variable.language.source.weave", Match: alternation([]string{"Source"})},
		"builtin-type": {
			Name: "support.type.builtin.weave", Match: alternation(coreTypes()),
		},
		"builtin-ctor": {
			Name: "support.constant.constructor.weave", Match: alternation(coreCtors()),
		},
		"builtin-verb": {
			Name: "support.function.builtin.weave", Match: alternation(coreVerbs()),
		},
		"upper": {Name: "entity.name.type.weave", Match: `(?<!\w)[A-Z]\w*`},
		"local-binding": {
			Match:    `(?<!\w)(weave|channel)\s+([a-z_]\w*)`,
			Captures: cap("keyword.control.weave", "entity.name.function.local.weave"),
		},
		"punctuation": {Name: "punctuation.separator.weave", Match: `,`},
		"brackets":    {Name: "punctuation.section.brackets.weave", Match: `[()\[\]{}]`},

		// A signature line: `steps :: Thread Earth -> Earth`.
		"signature": {
			Begin:         `^([a-z_]\w*)\s*(::)`,
			BeginCaptures: cap("entity.name.function.weave", "keyword.operator.signature.weave"),
			End:           `$`,
			Patterns: []rule{
				inc("comment"),
				{Name: "keyword.operator.arrow.weave", Match: `->`},
				inc("builtin-type"),
				{Name: "entity.name.type.weave", Match: `(?<!\w)[A-Z]\w*`},
				{Name: "variable.other.type-parameter.weave", Match: `(?<!\w)[a-z]\w*`},
				inc("brackets"),
				inc("punctuation"),
			},
		},
		// A type declaration: `Op is Add Earth | Jmp Earth`.
		"type-declaration": {
			Match:    `^([A-Z]\w*)((?:\s+[a-z]\w*)*)\s+(is|=)(?!\w)`,
			Captures: cap("entity.name.type.declaration.weave", "variable.other.type-parameter.weave", "keyword.operator.definition.weave"),
		},
		// A definition's name, in column zero, on a line that goes on to say
		// `is`. A bare chain in column zero — an answer — has no `is`, and
		// is left to colour as the expression it is.
		"definition": {
			Match:    `^([a-z_]\w*)(?=(?:[^#"\n]|"(?:\\.|[^"\\])*")*?(?<!\w)(?:is|=)(?!\w))`,
			Captures: cap("entity.name.function.weave"),
		},
		"expression": {Patterns: []rule{
			inc("comment"), inc("string"), inc("char"), inc("number"),
			inc("local-binding"), inc("keyword"), inc("is"), inc("particle"), inc("gives"),
			inc("hole"), inc("boolean"), inc("source"), inc("builtin-type"), inc("builtin-ctor"),
			inc("upper"), inc("builtin-verb"), inc("operator"), inc("punctuation"), inc("brackets"),
		}},
	}
	g := map[string]any{
		"$schema":    "https://raw.githubusercontent.com/martinring/tmlanguage/master/tmlanguage.json",
		"name":       "Weave",
		"scopeName":  "source.weave",
		"fileTypes":  []string{"weave"},
		"comment":    "Generated by internal/editorgen from the compiler's own tables; run `make editors` after changing the vocabulary.",
		"patterns":   []rule{inc("comment"), inc("signature"), inc("type-declaration"), inc("definition"), inc("expression")},
		"repository": repo,
	}
	return marshal(g)
}

// ------------------------------------------------------------------ words

type verbOut struct {
	Name    string   `json:"name"`
	Sig     string   `json:"sig"`
	Doc     string   `json:"doc"`
	Aka     string   `json:"aka,omitempty"`
	Group   string   `json:"group"`
	Module  string   `json:"module,omitempty"`
	Example string   `json:"example,omitempty"`
	For     []string `json:"for,omitempty"`
}

type ctorOut struct {
	Name   string `json:"name"`
	Sig    string `json:"sig"`
	Doc    string `json:"doc"`
	Owner  string `json:"owner"`
	Module string `json:"module,omitempty"`
}

type typeOut struct {
	Name   string `json:"name"`
	Common string `json:"common,omitempty"`
	Shape  string `json:"shape"`
	Doc    string `json:"doc"`
	Module string `json:"module,omitempty"`
}

type wordOut struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Means   string `json:"means"`
	Example string `json:"example,omitempty"`
}

type puzzleOut struct {
	Section string `json:"section"`
	Says    string `json:"says"`
	Reach   string `json:"reach"`
}

func words() []byte {
	ref := docs.Build()
	var verbs []verbOut
	for _, g := range ref.Groups {
		for _, v := range g.Verbs {
			sig := v.Sig
			if v.Where != "" {
				sig += "  where " + v.Where
			}
			var reach []string
			for _, row := range docs.PuzzlesFor(v.Name) {
				reach = append(reach, row.Says)
			}
			verbs = append(verbs, verbOut{
				Name: v.Name, Sig: sig, Doc: v.Doc, Aka: v.Aka, Group: v.Group,
				Module: prelude.ModuleOf(v.Name), Example: docs.ExampleCode(v.Name), For: reach,
			})
		}
	}
	var ctors []ctorOut
	for _, c := range prelude.AllCtors() {
		ctors = append(ctors, ctorOut{Name: c.Name, Sig: c.Sig, Doc: c.Doc, Owner: c.Owner, Module: prelude.ModuleOf(c.Name)})
	}
	var shapes []typeOut
	for _, sh := range ref.Shapes {
		shapes = append(shapes, typeOut{
			Name: sh.Name, Common: docs.ShapeCommon(sh.Name), Shape: sh.Kind, Doc: sh.Gloss,
			Module: prelude.ModuleOf(sh.Name),
		})
	}
	var ws []wordOut
	for _, w := range ref.Words {
		ws = append(ws, wordOut{Name: w.Name, Kind: strings.ToLower(strings.TrimSuffix(w.Section, "s")), Means: w.Means, Example: docs.ExampleCode(w.Name)})
	}
	var puzzles []puzzleOut
	for _, r := range docs.PuzzleRows() {
		puzzles = append(puzzles, puzzleOut{Section: r.Section, Says: r.Says, Reach: r.Reach})
	}
	return marshal(map[string]any{
		"comment": "Generated by internal/editorgen; run `make editors` after changing the vocabulary.",
		"verbs":   verbs, "ctors": ctors, "types": shapes, "words": ws, "puzzles": puzzles,
	})
}

func marshal(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return b.Bytes()
}
