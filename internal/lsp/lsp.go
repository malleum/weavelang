// Package lsp serves the Language Server Protocol for Weave over stdio.
//
// Everything it reports comes from the compiler's own front end, so the editor
// and `weave check` can never disagree. A full parse and type-check takes about
// four milliseconds, which is fast enough to redo on every keystroke rather
// than debouncing or maintaining an incremental model.
package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/codegen"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/docs"
	"github.com/malleum/weave/internal/format"
	"github.com/malleum/weave/internal/lexer"
	"github.com/malleum/weave/internal/mdblock"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// Serve runs the language server until its input closes.
func Serve(in io.Reader, out io.Writer) error {
	s := &server{
		r:    bufio.NewReader(in),
		w:    out,
		docs: map[string]string{},
	}
	if path := os.Getenv("WEAVE_LSP_LOG"); path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		s.logf = f
		s.log("weave lsp started, pid %d", os.Getpid())
	}
	return s.run()
}

type server struct {
	r    *bufio.Reader
	w    io.Writer
	mu   sync.Mutex
	logf io.Writer

	docs map[string]string // uri -> text

	// panicOn makes handle panic on one method, so that the recovery around it
	// can be checked. Nothing sets it outside a test.
	panicOn string
}

// ------------------------------------------------------------- JSON-RPC

// message is one JSON-RPC frame, in either direction.
//
// Result is raw rather than `any` on purpose. A response to a request must
// carry `result` or `error`, and `result: null` is the answer for "there is
// nothing here" — a hover over a word with no documentation, or signature help
// where no verb is being applied. With `any` those answers marshalled to a
// frame holding neither field, which is not a valid response and which Neovim
// rejects outright with INVALID_SERVER_MESSAGE. Marshalling the result before
// it reaches this struct means nil becomes the four bytes `null`, which
// omitempty keeps.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// The server outlives whatever any one message does to it.
//
// It is a compiler front end wired to an editor, which means it is handed a
// half-typed program several times a second — and the one thing it must not do
// is stop. A process that dies takes the client with it, and a client that has
// gone needs the editor restarted, not the server: `:LspRestart` cannot revive
// a buffer whose client was reaped. So a panic in the front end is caught and
// answered, and a message that cannot be read is stepped over.
//
// Only the framing is fatal. Once the stream is out of step there is no honest
// way to find the next message, and pretending otherwise would answer the wrong
// request.
func (s *server) run() error {
	for {
		msg, err := s.read()
		if err == io.EOF {
			return nil
		}
		if errors.Is(err, errBadMessage) {
			s.log("skipped an unreadable message: %v", err)
			continue
		}
		if err != nil {
			s.log("stopping: %v", err)
			return err
		}
		if err := s.serve(msg); err != nil {
			s.log("stopping: %v", err)
			return err
		}
	}
}

// serve handles one message and survives it.
//
// A panic is the front end meeting something it was not written for, which is
// what a program being typed into is made of. The request is answered with an
// error so the editor is not left waiting, the panic is logged with its stack,
// and the next keystroke gets a working server.
func (s *server) serve(msg *message) (err error) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		s.log("panic handling %s: %v\n%s", msg.Method, r, debug.Stack())
		if msg.ID != nil {
			err = s.write(&message{ID: msg.ID, Error: &rpcError{
				Code: -32603, Message: fmt.Sprintf("weave: %v", r),
			}})
		}
	}()
	start := time.Now()
	err = s.handle(msg)
	s.log("%s in %s", msg.Method, time.Since(start).Round(time.Microsecond))
	return err
}

// log writes a line to the file WEAVE_LSP_LOG names, and nowhere if it names
// nothing. Standard output is the protocol and standard error is the editor's
// to show, so a server that wants to say something to a person needs somewhere
// else to say it.
func (s *server) log(format string, args ...any) {
	if s.logf == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Fprintf(s.logf, "%s %s\n",
		time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}

// read pulls one Content-Length framed message.
func (s *server) read() (*message, error) {
	length := 0
	for {
		line, err := s.r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if name, value, ok := strings.Cut(line, ":"); ok &&
			strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			length, err = strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, err
			}
		}
	}
	if length == 0 {
		// A header block with no Content-Length in it. There is no body to
		// step over, so the next read starts where this one left off.
		return nil, fmt.Errorf("%w: no Content-Length", errBadMessage)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(s.r, body); err != nil {
		return nil, err
	}
	var msg message
	if err := json.Unmarshal(body, &msg); err != nil {
		// The body was read whole, so the stream is still in step and the
		// message can simply be dropped.
		return nil, fmt.Errorf("%w: %v", errBadMessage, err)
	}
	return &msg, nil
}

// errBadMessage marks a message that could not be read but that left the stream
// where the next one begins.
var errBadMessage = errors.New("unreadable message")

func (s *server) write(msg *message) error {
	msg.JSONRPC = "2.0"
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := fmt.Fprintf(s.w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = s.w.Write(body)
	return err
}

func (s *server) reply(id json.RawMessage, result any) error {
	if id == nil {
		return nil // a notification wants no answer
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return s.write(&message{ID: id, Result: raw})
}

func (s *server) notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return s.write(&message{Method: method, Params: raw})
}

// ------------------------------------------------------------- dispatch

func (s *server) handle(msg *message) error {
	if s.panicOn != "" && msg.Method == s.panicOn {
		panic("provoked")
	}
	switch msg.Method {
	case "initialize":
		return s.reply(msg.ID, map[string]any{
			"capabilities": map[string]any{
				// Full sync: re-checking a whole file costs milliseconds, so
				// there is nothing to gain from incremental updates.
				"textDocumentSync":   1,
				"hoverProvider":      true,
				"completionProvider": map[string]any{"triggerCharacters": []string{"|", " "}},
				"signatureHelpProvider": map[string]any{
					"triggerCharacters": []string{" ", "("},
				},
				"documentFormattingProvider": true,
				// One kind of fix: the name that was meant, in place of the one
				// that was typed.
				"codeActionProvider":        map[string]any{"codeActionKinds": []string{"quickfix"}},
				"definitionProvider":        true,
				"referencesProvider":        true,
				"documentHighlightProvider": true,
				"renameProvider":            map[string]any{"prepareProvider": true},
				"documentSymbolProvider":    true,
				"inlayHintProvider":         true,
			},
			"serverInfo": map[string]any{"name": "weave", "version": "dev"},
		})

	case "initialized", "$/cancelRequest", "$/setTrace",
		"workspace/didChangeConfiguration", "workspace/didChangeWatchedFiles",
		"textDocument/didSave":
		return nil

	case "shutdown":
		return s.reply(msg.ID, nil)

	case "exit":
		return io.EOF

	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		json.Unmarshal(msg.Params, &p)
		s.docs[p.TextDocument.URI] = p.TextDocument.Text
		return s.publish(p.TextDocument.URI)

	case "textDocument/didChange":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		json.Unmarshal(msg.Params, &p)
		if len(p.ContentChanges) > 0 {
			s.docs[p.TextDocument.URI] = p.ContentChanges[len(p.ContentChanges)-1].Text
		}
		return s.publish(p.TextDocument.URI)

	case "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		json.Unmarshal(msg.Params, &p)
		delete(s.docs, p.TextDocument.URI)
		return s.notify("textDocument/publishDiagnostics", map[string]any{
			"uri": p.TextDocument.URI, "diagnostics": []any{},
		})

	case "textDocument/hover":
		return s.reply(msg.ID, s.hover(msg.Params))

	case "textDocument/completion":
		return s.reply(msg.ID, s.complete(msg.Params))

	case "textDocument/signatureHelp":
		return s.reply(msg.ID, s.signature(msg.Params))

	case "textDocument/formatting":
		return s.reply(msg.ID, s.format(msg.Params))

	case "textDocument/codeAction":
		return s.reply(msg.ID, s.fixes(msg.Params))

	case "textDocument/definition":
		return s.reply(msg.ID, s.definition(msg.Params))

	case "textDocument/references":
		return s.reply(msg.ID, s.references(msg.Params))

	case "textDocument/documentHighlight":
		return s.reply(msg.ID, s.highlights(msg.Params))

	case "textDocument/prepareRename":
		return s.reply(msg.ID, s.prepareRename(msg.Params))

	case "textDocument/rename":
		edit, err := s.rename(msg.Params)
		if err != nil {
			// RequestFailed: the editor shows the message as the reason.
			return s.write(&message{ID: msg.ID, Error: &rpcError{Code: -32803, Message: err.Error()}})
		}
		return s.reply(msg.ID, edit)

	case "textDocument/documentSymbol":
		return s.reply(msg.ID, s.symbols(msg.Params))

	case "textDocument/inlayHint":
		return s.reply(msg.ID, s.inlays(msg.Params))
	}

	if msg.ID != nil {
		return s.write(&message{ID: msg.ID, Error: &rpcError{
			Code: -32601, Message: "unsupported method " + msg.Method,
		}})
	}
	return nil
}

// ---------------------------------------------------------------- views
//
// A .weave file is one Weave program starting at line zero. A Markdown file is
// several, each starting wherever its fence does. Everything below works on a
// view rather than on a document, so the two cases are the same code.

// view is a Weave program and where it starts in the document that holds it.
type view struct {
	src string
	// line is the zero-based document line the program's first line sits on.
	line int
}

// views returns every Weave program in a document.
func (s *server) views(uri string) []view {
	src, ok := s.docs[uri]
	if !ok {
		return nil
	}
	if !mdblock.IsMarkdown(uri) {
		return []view{{src: src}}
	}
	var out []view
	for _, b := range mdblock.Blocks(src) {
		out = append(out, view{src: b.Src, line: b.Line})
	}
	return out
}

// viewAt returns the program containing a position, with the position
// translated into it. A position outside every block has no program.
func (s *server) viewAt(uri string, pos token.Pos) (view, token.Pos, bool) {
	src, ok := s.docs[uri]
	if !ok {
		return view{}, pos, false
	}
	if !mdblock.IsMarkdown(uri) {
		return view{src: src}, pos, true
	}
	b, found := mdblock.At(mdblock.Blocks(src), pos.Line-1)
	if !found {
		return view{}, pos, false
	}
	return view{src: b.Src, line: b.Line}, token.Pos{Line: pos.Line - b.Line, Col: pos.Col}, true
}

// document maps a position inside a view back to the document.
func (v view) document(pos token.Pos) token.Pos {
	return token.Pos{Line: pos.Line + v.line, Col: pos.Col}
}

// ------------------------------------------------------------ diagnostics

func (s *server) publish(uri string) error {
	out := []any{}
	// Each program is checked on its own — a Markdown file's blocks are
	// separate programs, and a name defined in one is not in scope in the next.
	for _, v := range s.views(uri) {
		bag := diag.New(uri, v.src)
		file := parser.Parse(v.src, bag)
		if bag.Empty() {
			info := check.File(file, bag)
			if bag.Empty() {
				// Some problems only the backend sees — an endless `flow` with
				// nothing to stop it, a verb the runtime has yet to implement —
				// and the editor should show those too. The C is thrown away.
				codegen.Generate(file, info, bag, codegen.Options{})
			}
		}
		for _, d := range bag.All() {
			out = append(out, s.diagnostic(uri, v, d))
		}
	}
	return s.notify("textDocument/publishDiagnostics", map[string]any{
		"uri": uri, "diagnostics": out,
	})
}

// diagnostic is one of the compiler's, as the protocol writes it.
func (s *server) diagnostic(uri string, v view, d diag.Diagnostic) map[string]any {
	message := d.Msg
	if d.Hint != "" {
		message += "\n\nhint: " + d.Hint
	}
	return map[string]any{
		"range":    rangeAt(s.docs[uri], v.document(d.Pos), wordLenAt(v.src, d.Pos)),
		"severity": severity(d),
		"source":   "weave",
		"message":  message,
	}
}

// severity maps a diagnostic onto the protocol's scale. A definition that does
// not cover every case is the one thing the compiler could proceed past, so it
// is a warning rather than an error while you are still writing the clauses.
func severity(d diag.Diagnostic) int {
	if d.Soft || d.Warning {
		return 2 // warning
	}
	return 1 // error
}

// ------------------------------------------------------------------ hover

// prose is the line of description an editor shows beside a name.
//
// It is the gloss `weave docs` carries, not the plain description the compiler
// keeps for diagnostics. The two are written for different readers: a
// diagnostic may be someone's first meeting with a verb, while someone hovering
// it in their own file already writes Weave and is looking a name up, which is
// exactly the reader the reference page is written for. The plain description
// stands in for anything the page has no card for.
// prose is what the editor says about a built-in: what it is called in other
// languages and what it does, plainly — the line `weave verbs` prints — and
// then the reference's gloss, which says it with more character. The plain
// line comes first because it is the one somebody mid-puzzle needs.
func prose(name, plain string) string {
	out := plain
	if aka := prelude.Elsewhere[name]; aka != "" {
		out = "**" + aka + "** — " + plain
	}
	if ex := docs.ExampleCode(name); ex != "" {
		out += "\n\n```weave\n" + ex + "\n```"
	}
	if g := docs.Gloss(name); g != "" && g != plain {
		out += "\n\n" + g
	}
	return out
}

func (s *server) hover(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil
	}
	word, at := wordAt(v.src, local)
	if word == "" {
		return nil
	}

	if doc := s.describe(v.src, uri, word, at); doc != "" {
		return map[string]any{
			"contents": map[string]any{"kind": "markdown", "value": doc},
			"range":    rangeAt(s.docs[uri], v.document(at), utf8.RuneCountInString(word)),
		}
	}
	return nil
}

// describe renders what is known about a name at a position: its inferred
// type, and its documentation when it is a built-in.
func (s *server) describe(src, uri, word string, at token.Pos) string {
	bag := diag.New(uri, src)
	file := parser.Parse(src, bag)
	found := diag.New(uri, src)
	info := check.File(file, found)

	// A name the checker could not find, which is another language's name for
	// something Weave has: `map`, hovered to see why it is underlined. The
	// answer is the verb that was wanted, described as if it had been typed.
	for _, d := range found.All() {
		if d.Pos == at && unfound(d) == word {
			if card := elsewhereCard(word); card != "" {
				return card
			}
		}
	}

	var b strings.Builder

	// A local or an argument: the checker recorded the type of the very
	// expression sitting at this position.
	if t := typeAtPos(info, at); t != "" {
		fmt.Fprintf(&b, "```weave\n%s :: %s\n```", word, t)
	}

	// Where a name is bound, that name is this one and no other. Every lookup
	// below goes by name rather than by position, so a parameter called `sum`
	// would otherwise be answered with the verb's signature — the one thing it
	// certainly is not.
	if _, bound := info.Binds[at]; bound {
		return b.String()
	}

	if sch, ok := info.Decls[word]; ok {
		b.Reset()
		fmt.Fprintf(&b, "```weave\n%s :: %s\n```", word, types.SchemeString(sch))
	}

	if e, ok := preludeEntry(word); ok {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		sig := e.Sig
		if e.Where != "" {
			sig += "  where " + e.Where
		}
		// A game verb gets its manual page instead of its gloss: the call with
		// its arguments named, a line saying what each argument *is*, and what
		// comes back. `play :: Earth -> …` is a shape, not a description, and
		// nobody should have to remember which Earth is the frame rate.
		if m, hasManual := docs.ManualOf(word); hasManual {
			fmt.Fprintf(&b, "%s\n\n```weave\n%s :: %s\n```", m.Markdown(needs(word)), word, sig)
		} else {
			fmt.Fprintf(&b, "```weave\n%s :: %s\n```\n\n%s%s", word, sig, needs(word), prose(word, e.Doc))
		}
	}
	if c, ok := preludeCtor(word); ok {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "```weave\n%s :: %s\n```\n\n%s%s", word, c.Sig, needs(word), prose(word, c.Doc))
	}
	// A built-in type: what it is for, and how one is built. This is the name a
	// reader is likeliest to be meeting for the first time, and it is the one
	// the editor used to say nothing at all about.
	// A shape's name is a type's name, and a type is never an expression, so
	// whatever the position happened to sit on is not what was asked about.
	if sh, ok := docs.ShapeOf(word); ok {
		b.Reset()
		fmt.Fprintf(&b, "```weave\n%s", sh.Name)
		if sh.Kind != "" && sh.Kind != sh.Name {
			fmt.Fprintf(&b, " :: %s", sh.Kind)
		}
		b.WriteString("\n```\n\n")
		b.WriteString(needs(sh.Name) + sh.Gloss)
		for _, c := range sh.Ctors {
			fmt.Fprintf(&b, "\n\n```weave\n%s :: %s\n```\n%s", c.Name, c.Sig, c.Doc)
		}
	}

	// A keyword, particle or hole: what it does and a line using it. A name
	// the file binds is never one of these, since the lexer reserves them.
	if b.Len() == 0 {
		if card, ok := docs.WordCard(word); ok {
			b.WriteString(card)
		}
	}

	for _, td := range file.Types {
		if td.Name == word {
			b.Reset()
			fmt.Fprintf(&b, "```weave\n%s\n```\n\ndeclared in this file", typeDeclString(td))
		}
		for _, ct := range td.Ctors {
			if ct.Name != word {
				continue
			}
			b.Reset()
			fmt.Fprintf(&b, "```weave\n%s :: %s\n```\n\na %s", word, ctorSig(td, ct), td.Name)
		}
	}
	return b.String()
}

// ctorSig renders a declared constructor's type, `Direction -> Earth -> Move`.
func ctorSig(td *ast.TypeDecl, ct *ast.CtorDecl) string {
	out := ""
	for _, f := range ct.Fields {
		out += typeExprString(f, true) + " -> "
	}
	return out + typeExprString(headType(td), false)
}

// typeDeclString renders a declaration the way it was written.
func typeDeclString(td *ast.TypeDecl) string {
	out := typeExprString(headType(td), false) + " is"
	for i, ct := range td.Ctors {
		if i > 0 {
			out += " |"
		}
		out += " " + ct.Name
		for _, f := range ct.Fields {
			out += " " + typeExprString(f, true)
		}
	}
	return out
}

func headType(td *ast.TypeDecl) *ast.TypeExpr {
	head := &ast.TypeExpr{Name: td.Name, P: td.NamePos}
	for _, p := range td.Params {
		head.Args = append(head.Args, &ast.TypeExpr{Name: p, P: td.NamePos})
	}
	return head
}

// typeExprString prints written type syntax; atom brackets an applied type, as
// a constructor field must be.
func typeExprString(t *ast.TypeExpr, atom bool) string {
	switch t.Name {
	case ast.FuncTypeName:
		if len(t.Args) != 2 {
			return "?"
		}
		return "(" + typeExprString(t.Args[0], false) + " -> " + typeExprString(t.Args[1], false) + ")"
	case ast.TwineTypeName:
		parts := make([]string, len(t.Args))
		for i, a := range t.Args {
			parts[i] = typeExprString(a, false)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	out := t.Name
	for _, a := range t.Args {
		out += " " + typeExprString(a, true)
	}
	if atom && len(t.Args) > 0 {
		return "(" + out + ")"
	}
	return out
}

// typeAtPos finds the expression that starts exactly here and returns its type.
func typeAtPos(info *check.Info, at token.Pos) string {
	// Where a name is bound. Asked first, because a name bound in an inner
	// scope shadows the outer one and the binder is the inner one.
	if t, ok := info.Binds[at]; ok {
		return types.String(t)
	}
	for e, t := range info.Types {
		p := e.Pos()
		if p.Line != at.Line || p.Col != at.Col {
			continue
		}
		switch e.(type) {
		case *ast.Var, *ast.Ctor:
			return types.String(t)
		}
	}
	return ""
}

// -------------------------------------------------------------- completion

func (s *server) complete(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	src := s.docs[uri]
	// Inside a Markdown fence the program is the block, so the definitions
	// offered are the block's own.
	if v, _, ok := s.viewAt(uri, pos); ok {
		src = v.src
	}

	items := []any{}
	seen := map[string]bool{}

	// insertText is always the bare name, and insertTextFormat says it is text
	// rather than a snippet. Weave applies by juxtaposition — `bend f xs`, never
	// `bend(f, xs)` — so a client that helpfully adds a pair of parentheses
	// after a completion is adding a syntax error. Saying so explicitly is what
	// a well-behaved client reads; the ones that guess from the item kind are
	// handled in weave.nvim, which turns their guessing off for Weave buffers.
	add := func(label, detail, doc string, kind int) {
		if seen[label] {
			return
		}
		seen[label] = true
		items = append(items, map[string]any{
			"label":            label,
			"kind":             kind,
			"detail":           detail,
			"documentation":    doc,
			"insertText":       label,
			"insertTextFormat": 1, // plain text, not a snippet
		})
	}

	// The program's own definitions first: they are what the author just wrote.
	bag := diag.New(uri, src)
	file := parser.Parse(src, bag)
	info := check.File(file, diag.New(uri, src))
	for _, d := range file.Decls {
		detail := ""
		if sch, ok := info.Decls[d.Name]; ok {
			detail = types.SchemeString(sch)
		}
		kind := 3 // function
		if d.Arity() == 0 {
			kind = 6 // variable
		}
		add(d.Name, detail, "defined in this file", kind)
	}
	for _, td := range file.Types {
		add(td.Name, typeDeclString(td), "declared in this file", 22) // struct
		for _, ct := range td.Ctors {
			add(ct.Name, ctorSig(td, ct), "a "+td.Name, 4) // constructor
		}
	}

	// A module's names are offered whether or not the file has asked for the
	// module, with the asking written into what is shown: an editor that hides
	// `play` until you have typed `daes daemar` cannot tell you that `daes
	// daemar` is the thing to type.
	for _, e := range prelude.AllValues() {
		detail := e.Sig
		if e.Where != "" {
			detail += "  where " + e.Where
		}
		// The same manual page a hover gets, since a completion list is where
		// somebody meets one of these for the first time. `detail` stays the
		// type, which is what an editor puts on the line beside the name.
		if m, hasManual := docs.ManualOf(e.Name); hasManual {
			add(e.Name, detail, m.Markdown(needs(e.Name)), 3)
			continue
		}
		add(e.Name, detail, needs(e.Name)+prose(e.Name, e.Doc), 3)
	}
	for _, c := range prelude.AllCtors() {
		add(c.Name, c.Sig, needs(c.Name)+prose(c.Name, c.Doc), 4) // constructor
	}
	// The names other languages use, each offered as the Weave word it means:
	// typing `map` lists `map → bend`, and accepting it writes `bend`. This is
	// for the moment the right word will not come — the list is searched by
	// the name you do remember, and the one you wanted is what goes in.
	//
	// A name the file defines for itself is that and nothing else, so `map`
	// stops being offered as `bend` the moment the program has a `map`.
	for _, a := range elsewhereItems() {
		if seen[a.alias] {
			continue
		}
		items = append(items, map[string]any{
			"label":            a.alias + " → " + a.word,
			"kind":             a.kind,
			"detail":           a.detail,
			"documentation":    map[string]any{"kind": "markdown", "value": a.doc},
			"filterText":       a.alias,
			"sortText":         a.alias + "~" + a.word,
			"insertText":       a.word,
			"insertTextFormat": 1,
		})
	}

	// Read from the token table rather than written out again, so a word
	// cannot be reserved without the editor knowing it. `it` and `_` are the
	// same token as `this` and are left out: three ways to complete one thing
	// is noise, and `this` is the one the formatter prints.
	for _, kw := range lexer.CompletionKeywords() {
		add(kw, "keyword", "", 14)
	}

	return map[string]any{"isIncomplete": false, "items": items}
}

// ------------------------------------------------- names from elsewhere
//
// Somebody who knows what they want and not what Weave calls it types `map`.
// The compiler answers that with a hint; the editor can do better, since it
// is there while the word is being typed and can change it afterwards.

// unfound is the name a "cannot find" diagnostic is about, or "".
func unfound(d diag.Diagnostic) string {
	name, ok := strings.CutPrefix(d.Msg, "cannot find `")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(name, "`")
}

// wordCard describes a Weave word — a built-in, a constructor, or a keyword
// that another language's name leads to — as its type and what it does.
func wordCard(word string) (kind int, detail, doc string) {
	if e, ok := preludeEntry(word); ok {
		detail = e.Sig
		if e.Where != "" {
			detail += "  where " + e.Where
		}
		return 3, detail, needs(word) + prose(word, e.Doc)
	}
	if c, ok := preludeCtor(word); ok {
		return 4, c.Sig, needs(word) + prose(word, c.Doc)
	}
	return 14, "keyword", prelude.KeywordDoc(word)
}

// elsewhereCard is the hover for a name that is not Weave's: the word that
// was wanted, with its type, and the others it might have been.
func elsewhereCard(alias string) string {
	words := prelude.KnownElsewhere(alias)
	if len(words) == 0 {
		return ""
	}
	_, detail, doc := wordCard(words[0])
	var b strings.Builder
	fmt.Fprintf(&b, "`%s` is not a Weave word. Weave's `%s` is **`%s`**:\n\n", alias, alias, words[0])
	if detail != "keyword" {
		fmt.Fprintf(&b, "```weave\n%s :: %s\n```\n\n", words[0], detail)
	}
	b.WriteString(doc)
	if rest := words[1:]; len(rest) > 0 {
		rest = rest[:min(len(rest), maxElsewhere-1)]
		fmt.Fprintf(&b, "\n\nSee also `%s`.", strings.Join(rest, "`, `"))
	}
	return b.String()
}

// maxElsewhere is how many Weave words one foreign name is offered as. `map`
// is `bend`, and also `meld`; past three the list is not an answer any more.
const maxElsewhere = 3

// elsewhereItem is one foreign name offered as one Weave word.
type elsewhereItem struct {
	alias, word, detail, doc string
	kind                     int
}

var (
	elsewhereOnce sync.Once
	elsewhereAll  []elsewhereItem
)

// elsewhereItems is every foreign name with what it is offered as, worked out
// once: the vocabulary does not change while the server runs.
func elsewhereItems() []elsewhereItem {
	elsewhereOnce.Do(func() {
		all := prelude.EveryAlias()
		aliases := make([]string, 0, len(all))
		for alias := range all {
			aliases = append(aliases, alias)
		}
		sort.Strings(aliases)
		for _, alias := range aliases {
			words := all[alias]
			for _, word := range words[:min(len(words), maxElsewhere)] {
				kind, detail, doc := wordCard(word)
				elsewhereAll = append(elsewhereAll, elsewhereItem{
					alias: alias, word: word, kind: kind, detail: detail,
					doc: fmt.Sprintf("Weave's `%s` is **`%s`**.\n\n%s", alias, word, doc),
				})
			}
		}
	})
	return elsewhereAll
}

// fixes answers a request for quick fixes over a range: for each name there
// that the checker could not find, the name that was meant. That is the Weave
// word for another language's — `map` becomes `bend` — or, for a slip of the
// fingers, the spelling the compiler's own hint proposes.
func (s *server) fixes(params json.RawMessage) any {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Range struct {
			Start, End struct {
				Line      int `json:"line"`
				Character int `json:"character"`
			}
		} `json:"range"`
	}
	json.Unmarshal(params, &p)
	uri := p.TextDocument.URI

	out := []any{}
	for _, v := range s.views(uri) {
		bag := diag.New(uri, v.src)
		file := parser.Parse(v.src, bag)
		if !bag.Empty() {
			continue // nothing is "not found" in a program that does not parse
		}
		check.File(file, bag)
		for _, d := range bag.All() {
			name := unfound(d)
			if name == "" {
				continue
			}
			found := s.diagnostic(uri, v, d)
			span := found["range"].(map[string]any)
			start, end := span["start"].(map[string]any), span["end"].(map[string]any)
			line := start["line"].(int)
			if line < p.Range.Start.Line || line > p.Range.End.Line ||
				(line == p.Range.End.Line && start["character"].(int) > p.Range.End.Character) ||
				(line == p.Range.Start.Line && end["character"].(int) < p.Range.Start.Character) {
				continue
			}
			for i, word := range meant(name, d.Hint) {
				out = append(out, map[string]any{
					"title":       fmt.Sprintf("Replace `%s` with `%s`", name, word),
					"kind":        "quickfix",
					"isPreferred": i == 0,
					"diagnostics": []any{found},
					"edit": map[string]any{"changes": map[string]any{
						uri: []any{map[string]any{"range": span, "newText": word}},
					}},
				})
			}
		}
	}
	return out
}

// meant is what an unfound name could be replaced with, likeliest first.
//
// A keyword is never among them. `memoize` is `remember`, but `remember` goes
// in front of a definition rather than where a function would, and a fix that
// turns one error into another is not one; the hint still says the word.
func meant(name, hint string) []string {
	var out []string
	for _, word := range prelude.KnownElsewhere(name) {
		if prelude.KeywordDoc(word) == "" && len(out) < maxElsewhere {
			out = append(out, word)
		}
	}
	if len(out) > 0 {
		return out
	}
	// "did you mean `bend`?" — the one spelling the compiler settled on.
	if _, rest, ok := strings.Cut(hint, "did you mean `"); ok {
		if word, _, closed := strings.Cut(rest, "`?"); closed && word != "" && !strings.ContainsAny(word, " `") {
			return []string{word}
		}
	}
	return nil
}

// ----------------------------------------------------------- signature help

// signature answers with the type of the verb whose arguments are being
// written, which is the thing worth knowing in a language of curried,
// data-last functions.
func (s *server) signature(params json.RawMessage) any {
	uri, pos := s.documentPosition(params)
	v, local, ok := s.viewAt(uri, pos)
	if !ok {
		return nil
	}
	src, pos := v.src, local

	name := verbBefore(src, pos)
	if name == "" {
		return nil
	}
	label, doc := "", ""
	if e, ok := preludeEntry(name); ok {
		label = name + " :: " + e.Sig
		if e.Where != "" {
			label += "  where " + e.Where
		}
		doc = prose(name, e.Doc)
	} else {
		bag := diag.New(uri, src)
		file := parser.Parse(src, bag)
		info := check.File(file, diag.New(uri, src))
		_ = file
		if sch, found := info.Decls[name]; found {
			label = name + " :: " + types.SchemeString(sch)
		}
	}
	if label == "" {
		return nil
	}
	return map[string]any{
		"signatures": []any{map[string]any{
			"label":         label,
			"documentation": doc,
		}},
		"activeSignature": 0,
	}
}

// ------------------------------------------------------------- formatting

func (s *server) format(params json.RawMessage) any {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	json.Unmarshal(params, &p)
	src, ok := s.docs[p.TextDocument.URI]
	if !ok || mdblock.IsMarkdown(p.TextDocument.URI) {
		// Reformatting a Markdown file is not this server's business; the
		// blocks inside it are, but rewriting only those would fight with
		// whatever else formats the document.
		return nil
	}
	out, err := format.Source(src, p.TextDocument.URI)
	if err != nil {
		return nil // a program that does not parse is left alone
	}
	lines := strings.Count(src, "\n") + 1
	return []any{map[string]any{
		"range": map[string]any{
			"start": map[string]any{"line": 0, "character": 0},
			"end":   map[string]any{"line": lines, "character": 0},
		},
		"newText": out,
	}}
}

// ------------------------------------------------------------------ pieces

// A position in the protocol counts a line's characters in UTF-16 code units,
// and the compiler counts them in runes. The two agree on every line of plain
// ASCII — which is why nothing showed it — and part company on a line holding
// `█` or `→` (one rune, several bytes, which the word under the cursor used to
// be looked up by) or an emoji (one rune, two units). Positions are converted
// where they cross, so nothing inside the server has to know.

// documentPosition reads the document and position a request is about.
func (s *server) documentPosition(params json.RawMessage) (string, token.Pos) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position struct {
			Line      int `json:"line"`
			Character int `json:"character"`
		} `json:"position"`
	}
	json.Unmarshal(params, &p)
	// LSP counts from zero; the compiler counts from one.
	line := p.Position.Line + 1
	text := lineOf(s.docs[p.TextDocument.URI], line)
	return p.TextDocument.URI, token.Pos{Line: line, Col: runeCol(text, p.Position.Character)}
}

// rangeAt is the range of `runes` characters from a position in doc.
func rangeAt(doc string, pos token.Pos, runes int) map[string]any {
	if runes < 1 {
		runes = 1
	}
	line := lineOf(doc, pos.Line)
	// A position past the end of the line — the newline an error found, on a
	// line that ends in `\r\n` — is put at the end the editor shows.
	width := units(line, utf8.RuneCountInString(line)+1)
	start := min(units(line, pos.Col), width)
	end := max(min(units(line, pos.Col+runes), width+1), start+1)
	return map[string]any{
		"start": map[string]any{"line": pos.Line - 1, "character": start},
		"end":   map[string]any{"line": pos.Line - 1, "character": end},
	}
}

// runeCol is the one-based column, in runes, of a UTF-16 offset into a line.
// An offset past the end lands past the end by as much.
func runeCol(line string, offset int) int {
	col, n := 1, 0
	for _, r := range line {
		if n >= offset {
			return col
		}
		n += utf16.RuneLen(r)
		col++
	}
	return col + max(offset-n, 0)
}

// units is the UTF-16 offset of a one-based rune column in a line.
func units(line string, col int) int {
	n, c := 0, 1
	for _, r := range line {
		if c >= col {
			return n
		}
		n += utf16.RuneLen(r)
		c++
	}
	return n + max(col-c, 0)
}

// byteAt is the byte index of a one-based rune column, at most the line's end.
func byteAt(line string, col int) int {
	c := 1
	for i := range line {
		if c >= col {
			return i
		}
		c++
	}
	return len(line)
}

// lineOf returns a one-based line of the document.
func lineOf(src string, line int) string {
	lines := strings.Split(src, "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return strings.TrimSuffix(lines[line-1], "\r")
}

// wordAt returns the name under a position and where it starts.
func wordAt(src string, pos token.Pos) (string, token.Pos) {
	line := lineOf(src, pos.Line)
	if pos.Col < 1 || pos.Col-1 > utf8.RuneCountInString(line) {
		return "", pos
	}
	i := byteAt(line, pos.Col)
	start := i
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:start])
		if !isIdentRune(r) {
			break
		}
		start -= size
	}
	end := i
	for end < len(line) {
		r, size := utf8.DecodeRuneInString(line[end:])
		if !isIdentRune(r) {
			break
		}
		end += size
	}
	if start == end {
		return "", pos
	}
	return line[start:end], token.Pos{Line: pos.Line, Col: utf8.RuneCountInString(line[:start]) + 1}
}

// wordLenAt is how many runes the name starting at a position runs on for, or
// 1 when none starts there: a diagnostic underlines from where it points, and
// one pointing just past a word is not about that word.
func wordLenAt(src string, pos token.Pos) int {
	line := lineOf(src, pos.Line)
	n := 0
	for _, r := range line[byteAt(line, pos.Col):] {
		if !isIdentRune(r) {
			break
		}
		n++
	}
	return max(n, 1)
}

// verbBefore finds the name that heads the call being written, skipping back
// over the arguments already typed.
func verbBefore(src string, pos token.Pos) string {
	line := lineOf(src, pos.Line)
	head := line[:byteAt(line, pos.Col)]

	// Cut back to whatever last opened a fresh application: a bracket, a
	// pipeline stage, a binder, or an arrow. Whatever heads the remaining text
	// is the verb whose arguments are being written.
	cut := strings.LastIndexAny(head, "(|[{,")
	for _, word := range []string{" is ", " : ", " where ", " as ", " through "} {
		if i := strings.LastIndex(head, word); i >= 0 && i+len(word)-1 > cut {
			cut = i + len(word) - 1
		}
	}
	if cut >= 0 {
		head = head[cut+1:]
	}
	fields := strings.Fields(head)
	if len(fields) == 0 {
		return ""
	}
	name := fields[0]
	for _, r := range name {
		if !isIdentRune(r) {
			return ""
		}
	}
	return name
}

// isIdentRune is what a name is made of, as the lexer reads one: letters,
// digits and `_`, ASCII or not.
func isIdentRune(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
		r >= utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// needs is the line a hover or a completion carries when the name is a
// module's: what to write at the top of the file to be allowed to use it.
func needs(name string) string {
	if m := prelude.ModuleOf(name); m != "" {
		return "Needs `daes " + m + "` at the top of the file.\n\n"
	}
	return ""
}

func preludeEntry(name string) (prelude.Entry, bool) {
	for _, e := range prelude.AllValues() {
		if e.Name == name {
			return e, true
		}
	}
	return prelude.Entry{}, false
}

func preludeCtor(name string) (prelude.Ctor, bool) {
	for _, c := range prelude.AllCtors() {
		if c.Name == name {
			return c, true
		}
	}
	return prelude.Ctor{}, false
}

// Names lists every built-in, for tooling that wants the vocabulary. It is
// sorted so the output is stable.
func Names() []string {
	var out []string
	for _, e := range prelude.AllValues() {
		out = append(out, e.Name)
	}
	for _, c := range prelude.AllCtors() {
		out = append(out, c.Name)
	}
	sort.Strings(out)
	return out
}

var _ = lexer.Lex // the server re-lexes through the parser only
