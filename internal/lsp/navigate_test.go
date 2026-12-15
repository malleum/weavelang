package lsp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// navSrc binds a name at every kind of binder the checker has: a definition
// with a signature and two clauses, a record type with fields, a constructor
// taken apart in a pattern, a parameter, a `weave` name, and a parameter that
// shadows a top-level name.
const navSrc = `Cpu is Cpu (pc Earth) (acc Earth)

fact :: Earth -> Earth
fact 0 is 1
fact n is mul n (fact (sub 1 n))

bump c is twist pc (add 1) c

peek (Cpu p a) is add p a

x is
  weave y is 3
  add y (fact 4)

shadow fact is add fact 1

peek (bump (Cpu 1 2))
`

// spots turns the replies' ranges into "line:col" strings, one-based, sorted.
func spots(t *testing.T, result any) []string {
	t.Helper()
	var out []string
	add := func(r any) {
		m := r.(map[string]any)
		if rng, ok := m["range"]; ok {
			m = rng.(map[string]any)
		}
		st := m["start"].(map[string]any)
		out = append(out, fmt.Sprintf("%d:%d", int(st["line"].(float64))+1, int(st["character"].(float64))+1))
	}
	switch r := result.(type) {
	case []any:
		for _, x := range r {
			add(x)
		}
	case map[string]any:
		add(r)
	case nil:
	default:
		t.Fatalf("unexpected result %T", result)
	}
	sort.Strings(out)
	return out
}

func refsParams(uri string, line, col int, decl bool) map[string]any {
	p := at(uri, line, col)
	p["context"] = map[string]any{"includeDeclaration": decl}
	return p
}

func TestDefinitionAndReferencesFollowScope(t *testing.T) {
	const uri = "file:///nav.weave"
	msgs := session(t,
		open(uri, navSrc),
		// `fact` used inside its own second clause: to the signature line.
		request(1, "textDocument/definition", at(uri, 4, 18)),
		// Every `fact` that means the top-level one — not the parameter of
		// `shadow`, which only shares the spelling.
		request(2, "textDocument/references", refsParams(uri, 2, 0, true)),
		// The parameter of `shadow`: its binder and its one use.
		request(3, "textDocument/references", refsParams(uri, 14, 7, true)),
		// `y`, a `weave` name.
		request(4, "textDocument/definition", at(uri, 12, 6)),
		// `p`, taken out of a constructor pattern.
		request(5, "textDocument/definition", at(uri, 8, 22)),
		// A field: the declaration, and the `twist` that changes it.
		request(6, "textDocument/references", refsParams(uri, 0, 12, true)),
		// A constructor: declared, taken apart, and built.
		request(7, "textDocument/references", refsParams(uri, 0, 7, true)),
		// A built-in verb has no binder in the file.
		request(8, "textDocument/definition", at(uri, 4, 11)),
		// The type `Cpu` and the constructor `Cpu` are different things.
		request(9, "textDocument/definition", at(uri, 0, 0)),
	)
	check := func(id float64, want ...string) {
		t.Helper()
		got := spots(t, seek(t, msgs, "", id)["result"])
		sort.Strings(want)
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("request %v: got %v, want %v", id, got, want)
		}
	}
	check(1, "3:1")
	check(2, "3:1", "4:1", "5:1", "5:18", "13:10")
	check(3, "15:8", "15:20")
	check(4, "12:9")
	check(5, "9:11")
	check(6, "1:13", "7:17")
	check(7, "1:8", "9:7", "17:13")
	check(8)
	check(9, "1:1")
}

func TestRenameChangesEveryUseAndNothingElse(t *testing.T) {
	const uri = "file:///nav.weave"
	params := func(line, col int, name string) map[string]any {
		p := at(uri, line, col)
		p["newName"] = name
		return p
	}
	msgs := session(t,
		open(uri, navSrc),
		request(1, "textDocument/rename", params(2, 0, "factorial")),
		request(2, "textDocument/rename", params(2, 0, "Factorial")),
		request(3, "textDocument/rename", params(2, 0, "through")),
		request(4, "textDocument/rename", params(4, 10, "times")),
		request(5, "textDocument/prepareRename", at(uri, 4, 10)),
		request(6, "textDocument/prepareRename", at(uri, 4, 0)),
	)
	res := seek(t, msgs, "", 1)["result"].(map[string]any)
	edits := res["changes"].(map[string]any)[uri].([]any)
	lines := strings.Split(navSrc, "\n")
	// Apply the edits back to front, and the program should read as the
	// same program with the new name.
	type edit struct{ line, col, end int }
	var es []edit
	for _, e := range edits {
		m := e.(map[string]any)
		if m["newText"] != "factorial" {
			t.Fatalf("edit %v", m)
		}
		r := m["range"].(map[string]any)
		st, en := r["start"].(map[string]any), r["end"].(map[string]any)
		es = append(es, edit{int(st["line"].(float64)), int(st["character"].(float64)), int(en["character"].(float64))})
	}
	sort.Slice(es, func(i, j int) bool {
		return es[i].line > es[j].line || es[i].line == es[j].line && es[i].col > es[j].col
	})
	for _, e := range es {
		l := lines[e.line]
		lines[e.line] = l[:e.col] + "factorial" + l[e.end:]
	}
	got := strings.Join(lines, "\n")
	want := strings.NewReplacer(
		"fact ::", "factorial ::", "fact 0", "factorial 0", "fact n", "factorial n",
		"(fact (sub", "(factorial (sub", "y (fact 4)", "y (factorial 4)").Replace(navSrc)
	if got != want {
		t.Errorf("renamed:\n%s\nwant:\n%s", got, want)
	}

	for id, why := range map[float64]string{2: "capital", 3: "keyword", 4: "built-in"} {
		if seek(t, msgs, "", id)["error"] == nil {
			t.Errorf("rename %v (%s) should be refused", id, why)
		}
	}
	if seek(t, msgs, "", 5)["result"] != nil {
		t.Errorf("a built-in should not offer to be renamed")
	}
	if r, _ := seek(t, msgs, "", 6)["result"].(map[string]any); r == nil || r["placeholder"] != "fact" {
		t.Errorf("prepareRename on a definition: %v", r)
	}
}

func TestOutlineAndInlayTypes(t *testing.T) {
	const uri = "file:///nav.weave"
	msgs := session(t,
		open(uri, navSrc),
		request(1, "textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": uri}}),
		request(2, "textDocument/inlayHint", map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"range": map[string]any{
				"start": map[string]any{"line": 0, "character": 0},
				"end":   map[string]any{"line": 99, "character": 0},
			},
		}),
	)
	var names []string
	for _, s := range seek(t, msgs, "", 1)["result"].([]any) {
		m := s.(map[string]any)
		names = append(names, m["name"].(string))
	}
	if got := strings.Join(names, " "); got != "Cpu fact bump peek x shadow" {
		t.Errorf("outline: %s", got)
	}
	cpu := seek(t, msgs, "", 1)["result"].([]any)[0].(map[string]any)
	b, _ := json.Marshal(cpu)
	if !strings.Contains(string(b), `"name":"pc"`) || !strings.Contains(string(b), `"name":"acc"`) {
		t.Errorf("the record's fields should be in the outline: %s", b)
	}

	var hints []string
	for _, h := range seek(t, msgs, "", 2)["result"].([]any) {
		m := h.(map[string]any)
		pos := m["position"].(map[string]any)
		hints = append(hints, fmt.Sprintf("%d:%d %s", int(pos["line"].(float64))+1, int(pos["character"].(float64))+1, m["label"]))
	}
	want := []string{
		"7:5 :: Cpu -> Cpu",
		"9:5 :: Cpu -> Earth",
		"11:2 :: Earth",
		"12:10 :: Earth",
		"15:7 :: Earth -> Earth",
	}
	sort.Strings(hints)
	sort.Strings(want)
	if strings.Join(hints, "\n") != strings.Join(want, "\n") {
		t.Errorf("inlay hints:\n%s\nwant:\n%s", strings.Join(hints, "\n"), strings.Join(want, "\n"))
	}
}
