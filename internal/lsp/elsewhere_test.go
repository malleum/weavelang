package lsp

import (
	"strings"
	"testing"
)

// The reason this exists: somebody writes `map`, because that is the word, and
// the word is `bend`. Each test below is one place the editor can say so.

func TestADiagnosticForAnotherLanguagesNameSaysTheWeaveWord(t *testing.T) {
	uri := "file:///a.weave"
	msgs := session(t, open(uri, "[1 2 3] | map inc | filter even\n"))
	diags := seek(t, msgs, "textDocument/publishDiagnostics", 0)["params"].(map[string]any)["diagnostics"].([]any)
	if len(diags) != 2 {
		t.Fatalf("want a diagnostic for `map` and one for `filter`, got %v", diags)
	}
	for i, want := range []string{"Weave's `map` is `bend`", "Weave's `filter` is `sift`"} {
		if got := diags[i].(map[string]any)["message"].(string); !strings.Contains(got, want) {
			t.Errorf("diagnostic %d lacks %q:\n%s", i, want, got)
		}
	}
}

func TestCompletionOffersTheWeaveWordUnderTheNameYouRemember(t *testing.T) {
	uri := "file:///a.weave"
	msgs := session(t, open(uri, "[1 2 3] | map\n"),
		request(2, "textDocument/completion", at(uri, 0, 13)))
	items := seek(t, msgs, "", 2)["result"].(map[string]any)["items"].([]any)

	byLabel := map[string]map[string]any{}
	for _, it := range items {
		m := it.(map[string]any)
		if _, twice := byLabel[m["label"].(string)]; twice {
			t.Errorf("%q is offered twice", m["label"])
		}
		byLabel[m["label"].(string)] = m
	}
	for label, word := range map[string]string{
		"map → bend":         "bend",
		"map → meld":         "meld",
		"filter → sift":      "sift",
		"fold → braid":       "braid",
		"reduce → braid":     "braid",
		"find → seek":        "seek",
		"foldl → braid":      "braid",
		"zip → bond":         "bond",
		"memoize → remember": "remember",
	} {
		item, ok := byLabel[label]
		if !ok {
			t.Errorf("completion does not offer %q", label)
			continue
		}
		alias, _, _ := strings.Cut(label, " → ")
		// The editor matches what was typed against filterText and writes
		// insertText: found by the old name, written as the new one.
		if item["filterText"] != alias || item["insertText"] != word {
			t.Errorf("%q: filterText %v, insertText %v", label, item["filterText"], item["insertText"])
		}
		if item["insertTextFormat"] != float64(1) {
			t.Errorf("%q is not marked plain text", label)
		}
	}
	bend := byLabel["map → bend"]
	if detail, _ := bend["detail"].(string); !strings.Contains(detail, "Thread") {
		t.Errorf("`map → bend` should carry bend's type, got %q", detail)
	}
	if doc := bend["documentation"].(map[string]any)["value"].(string); !strings.Contains(doc, "Weave's `map` is **`bend`**") {
		t.Errorf("`map → bend` does not say what it is:\n%s", doc)
	}
	// What was always there still is, and is still itself.
	if byLabel["bend"]["insertText"] != "bend" {
		t.Errorf("`bend` itself is no longer offered as `bend`")
	}
}

// A name the program defines is the program's. Offering `map → bend` beside a
// `map` the author wrote would be the editor arguing with the file.
func TestANameTheFileDefinesIsNotOfferedAsSomethingElse(t *testing.T) {
	uri := "file:///a.weave"
	msgs := session(t, open(uri, "map f xs is bend f xs\nmap inc [1]\n"),
		request(2, "textDocument/completion", at(uri, 1, 3)))
	items := seek(t, msgs, "", 2)["result"].(map[string]any)["items"].([]any)
	sawOwn := false
	for _, it := range items {
		label := it.(map[string]any)["label"].(string)
		if strings.HasPrefix(label, "map → ") {
			t.Errorf("%q is offered though the file defines `map`", label)
		}
		sawOwn = sawOwn || label == "map"
	}
	if !sawOwn {
		t.Errorf("the file's own `map` is not offered")
	}
}

func TestHoverOnAnotherLanguagesNameDescribesTheWeaveWord(t *testing.T) {
	uri := "file:///a.weave"
	msgs := session(t, open(uri, "[1 2 3] | map inc\n"),
		request(2, "textDocument/hover", at(uri, 0, 11)))
	result, _ := seek(t, msgs, "", 2)["result"].(map[string]any)
	if result == nil {
		t.Fatalf("no hover on `map`")
	}
	doc := result["contents"].(map[string]any)["value"].(string)
	for _, want := range []string{"`map` is not a Weave word", "**`bend`**", "bend :: (a -> b) -> Thread a -> Thread b", "See also `meld`"} {
		if !strings.Contains(doc, want) {
			t.Errorf("hover lacks %q:\n%s", want, doc)
		}
	}
}

// Hovering a `map` that is the program's own says what the program's `map`
// is, exactly as before.
func TestHoverOnAFilesOwnNameIsNotAboutAnotherLanguage(t *testing.T) {
	uri := "file:///a.weave"
	msgs := session(t, open(uri, "map f xs is bend f xs\nmap inc [1]\n"),
		request(2, "textDocument/hover", at(uri, 1, 1)))
	doc := seek(t, msgs, "", 2)["result"].(map[string]any)["contents"].(map[string]any)["value"].(string)
	if strings.Contains(doc, "not a Weave word") || !strings.Contains(doc, "map ::") {
		t.Errorf("hover on the file's own `map`:\n%s", doc)
	}
}

func fixesAt(t *testing.T, src string, line, from, to int) []any {
	t.Helper()
	uri := "file:///a.weave"
	msgs := session(t, open(uri, src), request(2, "textDocument/codeAction", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"range": map[string]any{
			"start": map[string]any{"line": line, "character": from},
			"end":   map[string]any{"line": line, "character": to},
		},
		"context": map[string]any{"diagnostics": []any{}},
	}))
	fixes, ok := seek(t, msgs, "", 2)["result"].([]any)
	if !ok {
		t.Fatalf("code actions are not a list: %v", seek(t, msgs, "", 2))
	}
	return fixes
}

func TestAQuickFixReplacesTheNameWithTheWeaveWord(t *testing.T) {
	src := "[1 2 3] | map inc | filter even\n"
	fixes := fixesAt(t, src, 0, 11, 11)
	if len(fixes) != 2 {
		t.Fatalf("want `bend` and `meld` for `map`, got %v", fixes)
	}
	first := fixes[0].(map[string]any)
	if first["title"] != "Replace `map` with `bend`" || first["kind"] != "quickfix" || first["isPreferred"] != true {
		t.Errorf("first fix: %v", first)
	}
	if second := fixes[1].(map[string]any); second["title"] != "Replace `map` with `meld`" || second["isPreferred"] != false {
		t.Errorf("second fix: %v", second)
	}
	edits := first["edit"].(map[string]any)["changes"].(map[string]any)["file:///a.weave"].([]any)
	if len(edits) != 1 {
		t.Fatalf("want one edit, got %v", edits)
	}
	edit := edits[0].(map[string]any)
	span := edit["range"].(map[string]any)
	start, end := span["start"].(map[string]any), span["end"].(map[string]any)
	if edit["newText"] != "bend" || start["line"] != float64(0) || start["character"] != float64(10) || end["character"] != float64(13) {
		t.Errorf("the edit does not replace exactly `map`: %v", edit)
	}

	// The cursor on `filter` is asked about `filter` and nothing else.
	fixes = fixesAt(t, src, 0, 22, 22)
	if len(fixes) != 1 || fixes[0].(map[string]any)["title"] != "Replace `filter` with `sift`" {
		t.Errorf("fixes on `filter`: %v", fixes)
	}
	// And on a word that is fine, about nothing.
	if fixes = fixesAt(t, src, 0, 15, 15); len(fixes) != 0 {
		t.Errorf("fixes on `inc`: %v", fixes)
	}
	// A whole line selected is asked about everything on it.
	if fixes = fixesAt(t, src, 0, 0, 31); len(fixes) != 3 {
		t.Errorf("fixes over the line: want 3, got %v", fixes)
	}
}

// A misspelling is the other thing a name that cannot be found is, and the
// compiler has already said which word it takes it for.
func TestAQuickFixCorrectsASpelling(t *testing.T) {
	fixes := fixesAt(t, "total is 5\ntotl\n", 1, 1, 1)
	if len(fixes) != 1 || fixes[0].(map[string]any)["title"] != "Replace `totl` with `total`" {
		t.Errorf("fixes on `totl`: %v", fixes)
	}
}

// `memoize` is `remember`, and `remember` is not something to put where a
// function goes: the hint says the word and no fix pretends to write it.
func TestNoQuickFixWritesAKeywordWhereAFunctionWas(t *testing.T) {
	if fixes := fixesAt(t, "memoize 5\n", 0, 1, 1); len(fixes) != 0 {
		t.Errorf("fixes on `memoize`: %v", fixes)
	}
}

func TestQuickFixesInAFileWithNothingWrongAreAnEmptyList(t *testing.T) {
	if fixes := fixesAt(t, "[1 2 3] | bend inc\n", 0, 0, 5); len(fixes) != 0 {
		t.Errorf("fixes in a clean file: %v", fixes)
	}
	// One that does not parse has no names to be wrong about, and still answers.
	if fixes := fixesAt(t, "x is (\n", 0, 0, 5); len(fixes) != 0 {
		t.Errorf("fixes in a file that does not parse: %v", fixes)
	}
}

// Inside Markdown the program starts wherever its fence does, and the edit has
// to land in the document, not in the block.
func TestAQuickFixInAMarkdownBlockLandsInTheDocument(t *testing.T) {
	uri := "file:///notes.md"
	src := "# Notes\n\n```weave\n[1 2 3] | map inc\n```\n"
	msgs := session(t, open(uri, src), request(2, "textDocument/codeAction", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"range": map[string]any{
			"start": map[string]any{"line": 3, "character": 11},
			"end":   map[string]any{"line": 3, "character": 11},
		},
	}))
	fixes := seek(t, msgs, "", 2)["result"].([]any)
	if len(fixes) == 0 {
		t.Fatalf("no fix for `map` inside a Markdown block")
	}
	edit := fixes[0].(map[string]any)["edit"].(map[string]any)["changes"].(map[string]any)[uri].([]any)[0].(map[string]any)
	if line := edit["range"].(map[string]any)["start"].(map[string]any)["line"]; line != float64(3) {
		t.Errorf("the edit is on line %v of the document, want 3", line)
	}
}

func TestInitializeAdvertisesQuickFixes(t *testing.T) {
	msgs := session(t, request(1, "initialize", map[string]any{}))
	caps := seek(t, msgs, "", 1)["result"].(map[string]any)["capabilities"].(map[string]any)
	if _, ok := caps["codeActionProvider"]; !ok {
		t.Errorf("the server does not say it has code actions: %v", caps)
	}
}
