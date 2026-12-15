package lsp

// Going from a name to where it was bound, and from a binding to every place
// that uses it: definition, references, highlights and rename, plus the
// outline and the types shown inline beside definitions that do not write one.
//
// All of it reads one map, built per program: every occurrence of a name the
// program binds, to the position it was bound at. The checker supplies the
// hard part — which binder a use resolved to, through every shadowing scope —
// and this fills in what it does not record because nothing in the compiler
// needs it: the second and later clauses of a definition, its signature line,
// and type names, which are not expressions and are never looked up.

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/lexer"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// names is what one program binds, and where each name is used.
type names struct {
	src  string
	file *ast.File
	info *check.Info
	// occ maps the start of every occurrence of a bound name to the start of
	// its binder. A binder maps to itself.
	occ map[token.Pos]token.Pos
	// fields are the record fields, which are definitions the checker wrote
	// and the program did not.
	fields map[string]bool
}

func analyze(uri, src string) *names {
	bag := diag.New(uri, src)
	file := parser.Parse(src, bag)
	info := check.File(file, diag.New(uri, src))
	n := &names{src: src, file: file, info: info, occ: map[token.Pos]token.Pos{}, fields: map[string]bool{}}
	toks := lexer.Lex(src, diag.New(uri, src))

	for _, td := range file.Types {
		for _, ct := range td.Ctors {
			for _, f := range ct.FieldNames {
				if f != "" {
					n.fields[f] = true
				}
			}
		}
	}

	// Uses first, then binders, so that a binder always maps to itself: the
	// definitions a field stands for are written at the field's position, and
	// the constructor they take apart is "used" there too.
	for use, at := range info.Uses {
		word, start := wordAt(src, use)
		// `twist pc f` and `mend pc v` are rewritten into calls of a definition
		// the field stands for, and the call sits where the verb was written.
		// The name being used is the field after it.
		if (word == "twist" || word == "mend") && start == use {
			if next, ok := nextWord(src, use, len(word)); ok {
				use = next
			}
		}
		n.occ[use] = at
	}
	for at := range info.Binds {
		n.occ[at] = at
	}
	for _, d := range file.Decls {
		if strings.Contains(d.Name, " ") {
			continue
		}
		n.occ[d.NamePos] = d.NamePos
		for _, c := range d.Clauses {
			if w, start := wordAt(src, c.ClauseP); w == d.Name && start == c.ClauseP {
				n.occ[c.ClauseP] = d.NamePos
			}
		}
		if d.Sig != nil {
			// The signature line is where NamePos points when there is one;
			// the clauses below it are covered above.
			n.occ[d.NamePos] = d.NamePos
		}
	}
	for _, td := range file.Types {
		n.occ[td.NamePos] = td.NamePos
		for _, ct := range td.Ctors {
			n.occ[ct.NamePos] = ct.NamePos
		}
	}
	// Type names appear only in signatures and declarations, which the checker
	// reads without recording anything. A capitalised word that is not a
	// constructor someone used is the type of that name.
	types := map[string]token.Pos{}
	for _, td := range file.Types {
		types[td.Name] = td.NamePos
	}
	for _, t := range toks {
		if t.Kind != token.Upper {
			continue
		}
		at, isType := types[t.Lit]
		if !isType {
			continue
		}
		if _, known := n.occ[t.Pos]; !known {
			n.occ[t.Pos] = at
		}
	}
	return n
}

// nextWord finds the identifier after the word of length skip at pos.
func nextWord(src string, pos token.Pos, skip int) (token.Pos, bool) {
	line := lineOf(src, pos.Line)
	i := byteAt(line, pos.Col) + skip
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return pos, false
	}
	r, _ := utf8.DecodeRuneInString(line[i:])
	if !isIdentRune(r) {
		return pos, false
	}
	return token.Pos{Line: pos.Line, Col: utf8.RuneCountInString(line[:i]) + 1}, true
}

// binderAt is the binder of the name under pos, and the name.
func (n *names) binderAt(pos token.Pos) (token.Pos, string, bool) {
	word, start := wordAt(n.src, pos)
	if word == "" {
		return pos, "", false
	}
	at, ok := n.occ[start]
	if !ok {
		return pos, "", false
	}
	return at, word, true
}

// occurrences are every place the binder at is named, sorted, binder included.
// An occurrence whose text is not the name — a rewritten call sitting on some
// other word — is left out, so a rename can never touch the wrong word.
func (n *names) occurrences(at token.Pos, name string) []token.Pos {
	var out []token.Pos
	for use, b := range n.occ {
		if b != at {
			continue
		}
		if w, start := wordAt(n.src, use); w != name || start != use {
			continue
		}
		out = append(out, use)
	}
	sort.Slice(out, func(i, j int) bool { return before(out[i], out[j]) })
	return out
}

func before(a, b token.Pos) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

// ------------------------------------------------------------- requests

// location is a position in a document, as the protocol writes one.
func (s *server) location(uri string, v view, at token.Pos, name string) map[string]any {
	return map[string]any{
		"uri":   uri,
		"range": rangeAt(s.docs[uri], v.document(at), utf8.RuneCountInString(name)),
	}
}

func (s *server) definition(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil
	}
	n := analyze(uri, v.src)
	at, name, ok := n.binderAt(local)
	if !ok {
		return nil
	}
	return s.location(uri, v, at, name)
}

func (s *server) references(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	var p struct {
		Context struct {
			IncludeDeclaration bool `json:"includeDeclaration"`
		} `json:"context"`
	}
	json.Unmarshal(params, &p)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil
	}
	n := analyze(uri, v.src)
	at, name, ok := n.binderAt(local)
	if !ok {
		return nil
	}
	out := []any{}
	for _, o := range n.occurrences(at, name) {
		if o == at && !p.Context.IncludeDeclaration {
			continue
		}
		out = append(out, s.location(uri, v, o, name))
	}
	return out
}

func (s *server) highlights(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil
	}
	n := analyze(uri, v.src)
	at, name, ok := n.binderAt(local)
	if !ok {
		return nil
	}
	out := []any{}
	for _, o := range n.occurrences(at, name) {
		kind := 2 // read
		if n.occ[o] == o || o == at {
			kind = 3 // write: where it is bound
		}
		out = append(out, map[string]any{
			"range": rangeAt(s.docs[uri], v.document(o), utf8.RuneCountInString(name)),
			"kind":  kind,
		})
	}
	return out
}

func (s *server) prepareRename(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil
	}
	n := analyze(uri, v.src)
	_, name, ok := n.binderAt(local)
	if !ok {
		return nil
	}
	_, start := wordAt(v.src, local)
	return map[string]any{
		"range":       rangeAt(s.docs[uri], v.document(start), utf8.RuneCountInString(name)),
		"placeholder": name,
	}
}

// renameError is a rename refused, with the reason the editor shows.
type renameError string

func (e renameError) Error() string { return string(e) }

func (s *server) rename(params json.RawMessage) (any, error) {
	uri, pos := s.documentPosition(params)
	var p struct {
		NewName string `json:"newName"`
	}
	json.Unmarshal(params, &p)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil, renameError("there is no Weave here to rename")
	}
	n := analyze(uri, v.src)
	at, name, ok := n.binderAt(local)
	if !ok {
		return nil, renameError("only a name this file binds can be renamed; built-in verbs and keywords cannot")
	}
	if err := validName(name, p.NewName); err != nil {
		return nil, err
	}
	edits := []any{}
	for _, o := range n.occurrences(at, name) {
		edits = append(edits, map[string]any{
			"range":   rangeAt(s.docs[uri], v.document(o), utf8.RuneCountInString(name)),
			"newText": p.NewName,
		})
	}
	return map[string]any{"changes": map[string]any{uri: edits}}, nil
}

// validName refuses a new name the program could not have been written with.
func validName(old, name string) error {
	if name == "" {
		return renameError("a name cannot be empty")
	}
	for _, r := range name {
		if !isIdentRune(r) {
			return renameError("`" + name + "` is not a name: names are letters, digits and underscores")
		}
	}
	first, _ := utf8.DecodeRuneInString(name)
	was, _ := utf8.DecodeRuneInString(old)
	if unicode.IsDigit(first) {
		return renameError("a name cannot start with a digit")
	}
	if unicode.IsUpper(first) != unicode.IsUpper(was) {
		if unicode.IsUpper(was) {
			return renameError("types and constructors start with a capital letter")
		}
		return renameError("a capitalised name is a type or constructor; this one has to start in lower case")
	}
	if !unicode.IsUpper(first) && token.LookupIdent(name) != token.Lower {
		return renameError("`" + name + "` is a keyword")
	}
	return nil
}

// ------------------------------------------------------------- outline

// Symbol kinds, as the protocol numbers them.
const (
	symField       = 8
	symEnum        = 10
	symFunction    = 12
	symVariable    = 13
	symStruct      = 23
	symEnumMember  = 22
	symConstructor = 9
)

func (s *server) symbols(params json.RawMessage) any {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	json.Unmarshal(params, &p)
	uri := p.TextDocument.URI
	out := []any{}
	for _, v := range s.views(uri) {
		n := analyze(uri, v.src)
		out = append(out, n.outline(s.docs[uri], v)...)
	}
	return out
}

// outline lists the program's types and definitions, in the order written.
func (n *names) outline(doc string, v view) []any {
	type item struct {
		at, end token.Pos
		sym     map[string]any
	}
	var items []item
	// starts are where every top-level thing begins, so each can be said to
	// end on the line before the next one does.
	var starts []int
	for _, d := range n.file.Decls {
		if strings.Contains(d.Name, " ") || n.fields[d.Name] && d.NamePos.Line == fieldLine(n.file, d.Name) {
			continue
		}
		starts = append(starts, d.NamePos.Line)
		for _, c := range d.Clauses {
			starts = append(starts, c.ClauseP.Line)
		}
	}
	for _, td := range n.file.Types {
		starts = append(starts, td.NamePos.Line)
	}
	for _, o := range n.file.Outputs {
		starts = append(starts, o.Pos().Line)
	}
	sort.Ints(starts)
	lines := strings.Split(n.src, "\n")
	endOf := func(last int) token.Pos {
		end := len(lines)
		for _, s := range starts {
			if s > last {
				end = s - 1
				break
			}
		}
		for end > last && strings.TrimSpace(lineOf(n.src, end)) == "" {
			end--
		}
		return token.Pos{Line: end, Col: utf8.RuneCountInString(lineOf(n.src, end)) + 1}
	}
	span := func(from, to token.Pos) map[string]any {
		a := rangeAt(doc, v.document(from), 1)
		b := rangeAt(doc, v.document(to), 1)
		return map[string]any{"start": a["start"], "end": b["start"]}
	}
	name := func(at token.Pos, word string) map[string]any {
		return rangeAt(doc, v.document(at), utf8.RuneCountInString(word))
	}

	for _, td := range n.file.Types {
		kind := symEnum
		if len(td.Ctors) == 1 {
			kind = symStruct
		}
		end := endOf(td.NamePos.Line)
		var children []any
		for _, ct := range td.Ctors {
			var grand []any
			for i, f := range ct.FieldNames {
				if f == "" {
					continue
				}
				grand = append(grand, map[string]any{
					"name": f, "kind": symField,
					"detail":         typeExprString(ct.Fields[i], false),
					"range":          name(ct.FieldPos[i], f),
					"selectionRange": name(ct.FieldPos[i], f),
				})
			}
			ck := symEnumMember
			if len(td.Ctors) == 1 {
				ck = symConstructor
			}
			child := map[string]any{
				"name": ct.Name, "kind": ck,
				"detail":         ctorSig(td, ct),
				"range":          name(ct.NamePos, ct.Name),
				"selectionRange": name(ct.NamePos, ct.Name),
			}
			if grand != nil {
				child["children"] = grand
			}
			children = append(children, child)
		}
		sym := map[string]any{
			"name": td.Name, "kind": kind,
			"detail":         typeDeclString(td),
			"range":          span(td.NamePos, end),
			"selectionRange": name(td.NamePos, td.Name),
		}
		if children != nil {
			sym["children"] = children
		}
		items = append(items, item{at: td.NamePos, sym: sym})
	}
	for _, d := range n.file.Decls {
		if strings.Contains(d.Name, " ") || n.fields[d.Name] && d.NamePos.Line == fieldLine(n.file, d.Name) {
			continue
		}
		last := d.NamePos.Line
		for _, c := range d.Clauses {
			last = max(last, c.ClauseP.Line)
		}
		kind := symVariable
		if d.Arity() > 0 {
			kind = symFunction
		}
		detail := ""
		if sch, ok := n.info.Decls[d.Name]; ok {
			detail = types.SchemeString(sch)
		}
		items = append(items, item{at: d.NamePos, sym: map[string]any{
			"name": d.Name, "kind": kind, "detail": detail,
			"range":          span(d.NamePos, endOf(last)),
			"selectionRange": name(d.NamePos, d.Name),
		}})
	}
	sort.SliceStable(items, func(i, j int) bool { return before(items[i].at, items[j].at) })
	out := make([]any, len(items))
	for i, it := range items {
		out[i] = it.sym
	}
	return out
}

// fieldLine is the line a record field of this name is declared on, or 0.
func fieldLine(f *ast.File, name string) int {
	for _, td := range f.Types {
		for _, ct := range td.Ctors {
			for i, fn := range ct.FieldNames {
				if fn == name {
					return ct.FieldPos[i].Line
				}
			}
		}
	}
	return 0
}

// ------------------------------------------------------------ inlay hints

// inlays writes the type the checker gave each definition and `weave` binding
// that does not say its own, just after its name. A definition with a
// signature already says it, and a parameter's type is one hover away; these
// are the names whose type is otherwise nowhere on the screen.
func (s *server) inlays(params json.RawMessage) any {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Range struct {
			Start struct {
				Line int `json:"line"`
			} `json:"start"`
			End struct {
				Line int `json:"line"`
			} `json:"end"`
		} `json:"range"`
	}
	json.Unmarshal(params, &p)
	uri := p.TextDocument.URI
	out := []any{}
	for _, v := range s.views(uri) {
		n := analyze(uri, v.src)
		hint := func(at token.Pos, word, typ string) {
			doc := v.document(at)
			if doc.Line-1 < p.Range.Start.Line || doc.Line-1 > p.Range.End.Line {
				return
			}
			r := rangeAt(s.docs[uri], doc, utf8.RuneCountInString(word))
			out = append(out, map[string]any{
				"position":    r["end"],
				"label":       ":: " + typ,
				"kind":        1, // type
				"paddingLeft": true,
			})
		}
		for _, d := range n.file.Decls {
			if d.Sig != nil || strings.Contains(d.Name, " ") || n.fields[d.Name] {
				continue
			}
			sch, ok := n.info.Decls[d.Name]
			if !ok {
				continue
			}
			if w, start := wordAt(v.src, d.NamePos); w != d.Name || start != d.NamePos {
				continue
			}
			hint(d.NamePos, d.Name, types.SchemeString(sch))
		}
		var bodies []ast.Expr
		for _, d := range n.file.Decls {
			for _, c := range d.Clauses {
				bodies = append(bodies, c.Body)
			}
		}
		bodies = append(bodies, n.file.Outputs...)
		for _, body := range bodies {
			{
				ast.Inspect(body, func(e ast.Expr) bool {
					let, ok := e.(*ast.Let)
					if !ok {
						return true
					}
					for _, b := range let.Binds {
						if b.Pat != nil || b.Name == "" {
							continue
						}
						if t, ok := n.info.Binds[b.NamePos]; ok {
							hint(b.NamePos, b.Name, types.String(t))
						}
					}
					return true
				})
			}
		}
	}
	return out
}
