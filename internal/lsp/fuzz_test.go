package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// An editor hands the server whatever is in the buffer, several times a
// second, and asks about wherever the cursor is. So it is given every program
// in the repository — and every Markdown file, whose blocks it reads as
// programs — cut short, spliced, salted with stray brackets, quotes, tabs,
// carriage returns and characters outside ASCII, and asked everything it
// answers, at positions in the text, past the end of a line, past the end of
// the file and before the start of it, with parameters of the wrong shape.
//
// Whatever it is sent, it must answer every request exactly once and never
// with a panic, keep every range it reports inside the document, and finish.

func corpus(t *testing.T) []string {
	t.Helper()
	var docs []string
	root := filepath.Join("..", "..")
	for _, dir := range []string{"examples", "aoc", "testdata", "bench", "docs"} {
		_ = filepath.Walk(filepath.Join(root, dir), func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && (strings.HasSuffix(p, ".weave") || strings.HasSuffix(p, ".md")) {
				b, _ := os.ReadFile(p)
				docs = append(docs, p+"\x00"+string(b))
			}
			return nil
		})
	}
	top, _ := filepath.Glob(filepath.Join(root, "*.md"))
	for _, p := range top {
		b, _ := os.ReadFile(p)
		docs = append(docs, p+"\x00"+string(b))
	}
	sort.Strings(docs)
	if len(docs) < 60 {
		t.Fatalf("only %d documents found", len(docs))
	}
	return docs
}

var junk = []string{"(", ")", "[", "]", "{", "}", "\"", "'", "#", "\n", "  ", "\t", "ward ", "weave ",
	"is ", ": ", "|", "..", "_", "gives", "Held", "\r\n", "é", "→", "█", "😀", "\x00", "daes daemar\n"}

func mangle(r *rand.Rand, src, other string) string {
	switch r.Intn(6) {
	case 0:
		return src[:r.Intn(len(src)+1)]
	case 1:
		at := r.Intn(len(src) + 1)
		return src[:at] + junk[r.Intn(len(junk))] + src[at:]
	case 2:
		if len(src) > 2 {
			a := r.Intn(len(src))
			b := a + r.Intn(len(src)-a)
			return src[:a] + src[b:]
		}
	case 3:
		return src[:r.Intn(len(src)+1)] + other[r.Intn(len(other)+1):]
	case 4:
		ls := strings.Split(src, "\n")
		j := r.Intn(len(ls))
		ls = append(ls[:j], append([]string{strings.Repeat(" ", r.Intn(6)) + ls[r.Intn(len(ls))]}, ls[j:]...)...)
		return strings.Join(ls, "\n")
	}
	return src
}

// position picks somewhere to ask about: mostly in the text, sometimes not.
func position(r *rand.Rand, src string) (int, int) {
	lines := strings.Split(src, "\n")
	switch r.Intn(10) {
	case 0:
		return -1 - r.Intn(3), r.Intn(5) - 2
	case 1:
		return len(lines) + r.Intn(3), r.Intn(10)
	case 2:
		l := r.Intn(len(lines))
		return l, len(utf16.Encode([]rune(lines[l]))) + r.Intn(5)
	}
	l := r.Intn(len(lines))
	return l, r.Intn(len(utf16.Encode([]rune(lines[l]))) + 1)
}

func TestTheServerSurvivesAnything(t *testing.T) {
	docs := corpus(t)
	r := rand.New(rand.NewSource(3 + int64(len(os.Getenv("WEAVE_LSP_ROUNDS")))))
	sessions := 300
	if os.Getenv("WEAVE_LSP_ROUNDS") != "" {
		sessions = 5000
	}
	methods := []string{"textDocument/hover", "textDocument/completion", "textDocument/signatureHelp",
		"textDocument/formatting", "textDocument/definition", "workspace/symbol"}
	for n := 0; n < sessions; n++ {
		name, src, _ := strings.Cut(docs[r.Intn(len(docs))], "\x00")
		_, other, _ := strings.Cut(docs[r.Intn(len(docs))], "\x00")
		uri := "file:///" + filepath.Base(name)
		var texts []string // every version, in the order each is published
		var reqs []string
		id := 0
		ids := map[int]bool{}
		send := func(method string, params any) {
			id++
			ids[id] = true
			reqs = append(reqs, request(id, method, params))
		}
		reqs = append(reqs, request(0, "initialize", map[string]any{}))
		text := mangle(r, src, other)
		texts = append(texts, text)
		reqs = append(reqs, open(uri, text))
		for k := 0; k < 12; k++ {
			switch r.Intn(8) {
			case 0:
				text = mangle(r, text, other)
				texts = append(texts, text)
				p, _ := json.Marshal(map[string]any{
					"textDocument":   map[string]any{"uri": uri, "version": k + 2},
					"contentChanges": []any{map[string]any{"text": text}},
				})
				reqs = append(reqs, fmt.Sprintf(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":%s}`, p))
			case 1:
				// Parameters of the wrong shape, and a document never opened.
				bad := []any{nil, "x", []int{1}, map[string]any{"textDocument": 3},
					at("file:///never.weave", 0, 0)}
				send(methods[r.Intn(len(methods))], bad[r.Intn(len(bad))])
			default:
				line, char := position(r, text)
				send(methods[r.Intn(len(methods))], at(uri, line, char))
			}
		}
		reqs = append(reqs, request(9999, "shutdown", nil))
		ids[9999] = true

		var in, out bytes.Buffer
		for _, q := range reqs {
			fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n%s", len(q), q)
		}
		done := make(chan error, 1)
		go func() { done <- Serve(&in, &out) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("serve: %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("the server did not finish with %s:\n%s", uri, text)
		}
		checkReplies(t, out.String(), ids, texts, text)
		if t.Failed() {
			return
		}
	}
}

// checkReplies reads what the server wrote and holds it to the rules.
func checkReplies(t *testing.T, stream string, ids map[int]bool, texts []string, text string) {
	t.Helper()
	seen := map[int]int{}
	for stream != "" {
		i := strings.Index(stream, "\r\n\r\n")
		if i < 0 {
			t.Fatalf("trailing junk in the output: %q", stream)
		}
		var n int
		fmt.Sscanf(stream[:i], "Content-Length: %d", &n)
		body := stream[i+4 : i+4+n]
		stream = stream[i+4+n:]
		var m struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if err := json.Unmarshal([]byte(body), &m); err != nil {
			t.Fatalf("unreadable reply %q", body)
		}
		if m.ID != nil {
			seen[*m.ID]++
			if m.Error != nil && m.Error.Code == -32603 {
				t.Errorf("a request panicked: %s\ndocument:\n%s", m.Error.Message, text)
			}
			if m.Result == nil && m.Error == nil {
				t.Errorf("a reply with neither result nor error: %s", body)
			}
			continue
		}
		if m.Method == "textDocument/publishDiagnostics" {
			var p struct {
				URI         string `json:"uri"`
				Diagnostics []struct {
					Range struct {
						Start, End struct{ Line, Character int }
					}
				}
			}
			json.Unmarshal(m.Params, &p)
			if len(texts) == 0 {
				t.Fatalf("more diagnostics published than versions sent")
			}
			doc := strings.Split(texts[0], "\n")
			texts = texts[1:]
			for _, d := range p.Diagnostics {
				s, e := d.Range.Start, d.Range.End
				if s.Line < 0 || s.Line >= len(doc) || s.Line != e.Line {
					t.Errorf("a diagnostic on line %d of a %d-line document:\n%s", s.Line, len(doc), text)
					continue
				}
				width := len(utf16.Encode([]rune(strings.TrimSuffix(doc[s.Line], "\r"))))
				if s.Character < 0 || s.Character > width || e.Character <= s.Character || e.Character > width+1 {
					t.Errorf("a diagnostic at %d–%d on a line %d wide: %q", s.Character, e.Character, width, doc[s.Line])
				}
			}
		}
	}
	for id := range ids {
		if seen[id] != 1 {
			t.Errorf("request %d was answered %d times", id, seen[id])
		}
	}
}

// A line holding characters past ASCII: `█` is one rune in three bytes and one
// UTF-16 unit, and an emoji is one rune in two units. The word under the cursor
// and the range of a diagnostic both have to come out where the editor put
// them.
func TestPositionsAfterCharactersPastASCII(t *testing.T) {
	uri := "file:///u.weave"
	src := "grid is [\"█\"] | sum\nface is \"😀\" | nope\ngrid\n"
	msgs := session(t, open(uri, src),
		// "grid is [\"█\"] | " is 16 units, so `sum` starts at 16.
		request(2, "textDocument/hover", at(uri, 0, 17)),
		// "face is \"😀\" | " is 15 units, so `nope` starts at 15.
		request(3, "textDocument/hover", at(uri, 1, 16)))
	if got := fmt.Sprint(seek(t, msgs, "", 2)["result"]); !strings.Contains(got, "sum ::") {
		t.Errorf("hover over `sum` after `█`: %s", got)
	}
	diags := seek(t, msgs, "textDocument/publishDiagnostics", 0)["params"].(map[string]any)["diagnostics"].([]any)
	found := false
	for _, d := range diags {
		r := d.(map[string]any)["range"].(map[string]any)
		start := r["start"].(map[string]any)
		end := r["end"].(map[string]any)
		if start["line"] == 1.0 {
			found = true
			if start["character"] != 15.0 || end["character"] != 19.0 {
				t.Errorf("`nope` after an emoji is underlined at %v–%v, want 15–19", start["character"], end["character"])
			}
		}
	}
	if !found {
		t.Errorf("no diagnostic for `nope`: %v", diags)
	}
}
