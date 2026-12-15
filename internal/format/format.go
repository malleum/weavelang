// Package format renders a Weave program in canonical form.
//
// The formatter is deliberately opinionated: every program with the same
// meaning comes out looking the same. Rather than tidying the text it was
// given, it throws the layout away and prints the syntax tree, so redundant
// parentheses, stray blank lines and inconsistent indentation all disappear by
// construction — there is no code path that could reproduce them.
//
// It has one setting, and it is about spelling rather than layout. Weave gives
// its punctuation words — `is` for `=`, `gives` for `:`, `through` for `|`,
// `this` for `_` — and the words are the language while the symbols are the
// shorthand, so the words are what it prints. `weave fmt -terse` prints the
// symbols instead. The two are the same tokens to the lexer, so either can be
// read back.
//
// The setting reaches further than spelling one token as another. The
// formatter *chooses* between forms rather than keeping the one that was
// written, wherever the choice is not a matter of meaning:
//
//   - `sift p` prints as `where p` and `bend f` as `as f` in the wordy style,
//     and back into verbs in the terse one. A particle desugars to its verb by
//     name, so the two resolve to the same thing even where the name has been
//     shadowed — see stage() below.
//   - A lambda prints as a hole group wherever that reads back as the same
//     function, so `(x : add x 1)` becomes `(add this 1)`. See holes.go, and
//     in particular why the check is done by doing it.
//   - A ward keeps whichever of its two forms was written, for as long as it
//     fits, because there the choice *is* a matter of taste.
//
// Two things survive that a tree alone would lose. Comments are collected by
// the lexer and reattached by line, and the parser records whether a call was
// written as a pipeline, so `xs | sift even` does not come back as
// `sift even xs`.
package format

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/lexer"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/token"
)

// Width is the column the formatter tries to stay inside. A pipeline longer
// than this is broken one stage per line.
const Width = 80

// Indent is one level of indentation.
const Indent = "  "

// Source formats a Weave program. It reports an error if the program does not
// parse, since formatting something the compiler cannot read would be
// guesswork.
func Source(src string, file string) (string, error) {
	return SourceStyle(src, file, Wordy)
}

// Style is how the punctuation is spelled.
type Style int

const (
	// Wordy prints `is`, `gives` and `through`.
	Wordy Style = iota
	// Terse prints `=`, `:` and `|`.
	Terse
)

// SourceStyle formats a program with the punctuation spelled one way or the
// other. The syntax tree is the same either way; only the words change.
func SourceStyle(src string, file string, style Style) (string, error) {
	bag := diag.New(file, src)
	toks, comments := lexer.LexAll(src, bag)
	// The parser reports into the same bag, so a program it could not read is
	// refused rather than printed. It recovers by leaving the unreadable part
	// out of the tree, and printing that tree would quietly delete the line
	// the mistake was on — the one thing a formatter must never do.
	tree := parser.Parse(src, bag)
	if err := bag.Err(); err != nil {
		return "", err
	}

	p := &printer{toks: toks, comments: comments, style: style}
	p.file(tree)
	return p.finish(), nil
}

type printer struct {
	sb       strings.Builder
	toks     []token.Token
	comments []token.Comment
	used     int // comments before this index have been emitted
	// leave is a line whose trailing comment belongs to a unit not yet
	// printed, and ends is the line the closing brackets the current unit
	// ends with were written on. commented records that the last line printed
	// already ends in a comment. See comments.go.
	leave, ends int
	commented   bool
	depth       int
	style       Style
	// holeText remembers whether each lambda could be written with the hole
	// words, since a pipeline is rendered more than once. See holes.go.
	holeText map[*ast.Lambda]string
}

// A ward arm's separator is the same `:` a lambda's is — `gives` spells both —
// so it follows the same style rather than staying a symbol while everything
// around it becomes a word.
//
// binder is `is` or `=`, gives is `gives` or `:`, and pipe is what a `|` in the
// source is printed as. The other particles — `where`, `as`, `into` — have no
// symbol, so they are the same in both.
func (p *printer) binder() string {
	if p.style == Terse {
		return "="
	}
	return "is"
}

func (p *printer) gives() string {
	if p.style == Terse {
		return ":"
	}
	return "gives"
}

// guard prints the ` where cond` a clause or an arm may carry, and nothing at
// all when it carries none. `where` has no symbol, so it is the same word in
// both styles.
func (p *printer) guard(g ast.Expr) string {
	if g == nil {
		return ""
	}
	// The guard is *one application*, so that the `is` or the `gives` after it
	// is still findable — a pipeline there would go looking for another stage
	// and swallow it. Brackets are what buy the rest, and since they are what
	// the reader wrote they have to come back: printing at pipe level alone
	// would drop them and the line would not read back.
	if isPipeline(g) {
		return " where (" + p.expr(g, precPipe) + ")"
	}
	return " where " + p.expr(g, precPipe)
}

// isPipeline reports whether an expression was written as a chain rather than
// as a call. The parser records it, which is the same thing the printer reads
// to put a chain back the way it was.
func isPipeline(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.App:
		return e.Via != "" && len(e.Args) > 0
	case *ast.Ward:
		_, _, ok := openedPipe(e)
		return ok
	case *ast.Let:
		_, _, ok := holePipe(e)
		return ok
	}
	return false
}

// hole is `this` or `_`. Its partner `that` has no symbol, so it prints as
// itself in both styles.
func (p *printer) hole() string {
	if p.style == Terse {
		return "_"
	}
	return "this"
}

// wardWord is the keyword a ward prints with: `glimpse` for one written that
// way, `ward` for the rest. Printing the wrong one would change what the
// program means — a glimpse answers a Hold and a ward does not — so this is
// not a spelling choice like `is`/`=`, and there is no style that flips it.
func wardWord(e *ast.Ward) string {
	if e.Glimpse {
		return "glimpse"
	}
	return "ward"
}

// via prints a pipeline particle. Only `|` and `through` are the same thing
// spelled two ways; anything else is passed through as it was written.
func (p *printer) via(written string) string {
	switch written {
	case "|", "through":
		if p.style == Terse {
			return "|"
		}
		return "through"
	}
	return written
}

// ------------------------------------------------------------------- output

func (p *printer) line(text string) {
	p.commented = false
	if text == "" {
		p.sb.WriteByte('\n')
		return
	}
	p.sb.WriteString(strings.Repeat(Indent, p.depth))
	p.sb.WriteString(text)
	p.sb.WriteByte('\n')
}

func (p *printer) blank() {
	s := p.sb.String()
	if s == "" || strings.HasSuffix(s, "\n\n") {
		return
	}
	p.sb.WriteByte('\n')
	p.commented = true // nothing may be attached to a blank line
}

// neverFits is appended to the one-line text of a lambda written as a block,
// to make it longer than any line. See the Lambda case of expr.
var neverFits = strings.Repeat("\x00", Width+1)

func (p *printer) finish() string {
	// Anything left is a trailing comment at the end of the file.
	p.flushBefore(1 << 30)
	out := strings.TrimRight(strings.ReplaceAll(p.sb.String(), "\x00", ""), "\n")
	if out == "" {
		return ""
	}
	return out + "\n"
}

// flushBefore emits every comment that starts above the given line.
func (p *printer) flushBefore(line int) {
	for p.used < len(p.comments) && p.comments[p.used].Pos.Line < line {
		c := p.comments[p.used]
		p.used++
		if c.Text == "" {
			p.line("#")
		} else {
			p.line("# " + strings.TrimSpace(c.Text))
		}
		p.commented = true
	}
}

// flushTop is flushBefore for a comment between top-level items, and keeps one
// blank line wherever the source had any: after a comment that is not about
// what follows it, and between two paragraphs of comment. A comment right above
// a definition is that definition's, which the language server shows as its
// documentation — so a file's header comment, written above the first
// definition with a blank line between, used to lose the blank line and
// become the first definition's documentation.
func (p *printer) flushTop(line int) {
	last := -1
	for p.used < len(p.comments) && p.comments[p.used].Pos.Line < line {
		c := p.comments[p.used]
		if last >= 0 && c.Pos.Line > last+1 {
			p.blank()
		}
		p.flushBefore(c.Pos.Line + 1)
		last = c.Pos.Line
	}
	if last >= 0 && line > last+1 {
		p.blank()
	}
}

// trailingOn returns the comment written at the end of a given line, if any.
func (p *printer) trailingOn(line int) string {
	for i := p.used; i < len(p.comments); i++ {
		if p.comments[i].Pos.Line == line {
			c := p.comments[i]
			// Consume it along with anything before it.
			p.comments = append(p.comments[:i], p.comments[i+1:]...)
			if t := strings.TrimSpace(c.Text); t != "" {
				return "  # " + t
			}
			return "  #"
		}
		if p.comments[i].Pos.Line > line {
			break
		}
	}
	return ""
}

// ---------------------------------------------------------------- top level

func (p *printer) file(f *ast.File) {
	sort.SliceStable(p.comments, func(i, j int) bool {
		return p.comments[i].Pos.Line < p.comments[j].Pos.Line
	})

	// Type declarations and definitions keep the order they were written in,
	// so the formatter never rearranges a file's narrative.
	tops := make([]ast.Node, 0, len(f.Uses)+len(f.Types)+len(f.Decls))
	// A `daes` line is a top-level item like any other and keeps the place it
	// was written in, which is nearly always the first line — but the formatter
	// does not move it there, for the same reason it does not rearrange
	// anything else.
	for _, u := range f.Uses {
		tops = append(tops, u)
	}
	for _, t := range f.Types {
		tops = append(tops, t)
	}
	for _, d := range f.Decls {
		tops = append(tops, d)
	}
	sort.SliceStable(tops, func(i, j int) bool {
		return tops[i].Pos().Line < tops[j].Pos().Line
	})

	for i, n := range tops {
		// The separating blank line comes before the comments, not after: a
		// comment on its own line introduces what follows it, so it has to
		// stay with the declaration and not drift up to the one above.
		if i > 0 {
			p.blank()
		}
		p.flushTop(n.Pos().Line)
		switch n := n.(type) {
		case *ast.Use:
			p.line("daes " + n.Name)
		case *ast.TypeDecl:
			p.typeDecl(n)
		case *ast.Decl:
			p.decl(n)
		}
	}

	for _, out := range f.Outputs {
		p.blank()
		p.flushBefore(p.spanOfExpr(out).from)
		p.body(out, "", 0)
	}
}

// typeDecl prints a sum type on one line, or one alternative per line when
// that would run past the margin.
func (p *printer) typeDecl(d *ast.TypeDecl) {
	head := d.Name
	for _, param := range d.Params {
		head += " " + param
	}
	head += " " + p.binder()

	alts := make([]string, len(d.Ctors))
	for i, ct := range d.Ctors {
		alt := ct.Name
		for i, f := range ct.Fields {
			s := typeString(f)
			if name := ct.FieldName(i); name != "" {
				s = "(" + name + " " + s + ")"
			} else if len(f.Args) > 0 || f.Name == ast.FuncTypeName {
				s = "(" + s + ")"
			}
			alt += " " + s
		}
		alts[i] = alt
	}

	spans := make([]lineSpan, len(d.Ctors))
	whole := lineSpan{d.NamePos.Line, d.NamePos.Line}
	for i, ct := range d.Ctors {
		spans[i] = ctorSpan(ct)
		whole.to = max(whole.to, spans[i].to)
	}
	one := head + " " + strings.Join(alts, " | ")
	forced := p.settle(p.between(d.NamePos.Line, whole.to), whole)
	if len(strings.Repeat(Indent, p.depth))+len(one) <= Width && !forced {
		p.unitLine(one, whole)
		return
	}
	p.line(head)
	p.attachHead(d.NamePos.Line, spans[0].from)
	p.depth++
	for i, alt := range alts {
		if i > 0 {
			alt = "| " + alt
		}
		next := 0
		if i+1 < len(alts) {
			next = spans[i+1].from
		}
		p.leaving(next, func() { p.unitLine(alt, spans[i]) })
	}
	p.depth--
}

// ctorSpan is the lines one alternative of a type was written over.
func ctorSpan(ct *ast.CtorDecl) lineSpan {
	s := lineSpan{ct.NamePos.Line, ct.NamePos.Line}
	var see func(t *ast.TypeExpr)
	see = func(t *ast.TypeExpr) {
		if t == nil {
			return
		}
		if t.P.Line > 0 {
			s.from, s.to = min(s.from, t.P.Line), max(s.to, t.P.Line)
		}
		for _, a := range t.Args {
			see(a)
		}
	}
	for _, f := range ct.Fields {
		see(f)
	}
	for _, pos := range ct.FieldPos {
		if pos.Line > 0 {
			s.to = max(s.to, pos.Line)
		}
	}
	return s
}

func (p *printer) decl(d *ast.Decl) {
	// A definition that takes its value apart has a name no source can spell,
	// so what goes before the `is` is the pattern.
	if d.Pat != nil {
		for _, cl := range d.Clauses {
			p.body(cl.Body, patternString(d.Pat, true)+" "+p.binder(), d.Pat.Pos().Line)
		}
		return
	}
	if d.Sig != nil {
		p.line(d.Name + " :: " + typeString(d.Sig))
		if len(d.Clauses) > 0 {
			p.attachHead(d.Sig.P.Line, d.Clauses[0].ClauseP.Line)
		}
	}
	for i, cl := range d.Clauses {
		head := d.Name
		// `remember` and `glimpse` mark the definition, not one equation, so
		// each goes once on the first clause however many clauses said it.
		if i == 0 {
			if d.InPlace {
				head = "inplace " + head
			}
			if d.Glimpse {
				head = "glimpse " + head
			}
			if d.Memo {
				head = "remember " + head
			}
		}
		for _, param := range cl.Params {
			head += " " + patternString(param, true)
		}
		head += p.guard(cl.Guard)
		p.flushBefore(cl.ClauseP.Line)
		p.body(cl.Body, head+" "+p.binder(), cl.ClauseP.Line)
	}
}

// ------------------------------------------------------------------- bodies

// body prints an expression in a position that may span lines. head, when set,
// is written before it — `name args is` — and the body either follows on the
// same line or opens a block. at is the line the head was written on.
func (p *printer) body(e ast.Expr, head string, at int) {
	s := p.spanOfExpr(e)
	whole := s
	if head != "" && at > 0 && at < whole.from {
		whole.from = at
	}
	p.flushBefore(whole.from)
	// A comment on the head's own line, with the body below it, keeps the
	// body there; so does one the body itself has to be broken around.
	opens := false
	if head != "" {
		if s.from > at {
			opens = p.between(at, s.to)
		} else {
			opens = p.forcedBody(e, s)
		}
		p.settle(opens, s)
	}
	switch e := e.(type) {
	case *ast.Ward:
		if _, _, hole := openedPipe(e); hole {
			break // it prints as the pipeline it was written as
		}
		if _, fits := p.inlineWard(e); fits && head != "" && !opens {
			break // it prints on the one line it was written on
		}
		if head != "" {
			p.line(head)
			p.attachHead(at, s.from)
			p.depth++
			defer func() { p.depth-- }()
		}
		p.ward(e)
		return

	case *ast.Let:
		if _, _, hole := holePipe(e); hole {
			break // it prints as the pipeline it was written as
		}
		if _, fits := p.inlineLet(e); fits && head != "" && !opens {
			break // it prints on the one line it was written on
		}
		if head != "" {
			p.line(head)
			p.attachHead(at, s.from)
			p.depth++
			defer func() { p.depth-- }()
		}
		p.let(e)
		return
	}

	one := p.expr(e, precTop)
	if head == "" {
		p.emitWrapped(one, e)
		return
	}
	if len(strings.Repeat(Indent, p.depth))+len(head)+1+len(one) <= Width && !opens {
		p.unitLine(head+" "+one, whole)
		return
	}
	p.line(head)
	p.attachHead(at, s.from)
	p.depth++
	p.emitWrapped(one, e)
	p.depth--
}

// emitWrapped writes an expression, breaking a long pipeline one stage per
// line rather than letting it run past the margin.
func (p *printer) emitWrapped(one string, e ast.Expr) {
	s := p.spanOfExpr(e)
	p.flushBefore(s.from)
	forced := p.settle(p.forced(e, s), s)
	if len(strings.Repeat(Indent, p.depth))+len(one) <= Width && !forced {
		p.unitLine(one, s)
		return
	}
	defer p.attach(s.to)
	if tw, ok := e.(*ast.TwineLit); ok {
		p.passing(s, func() { p.elems(tw.Elems, "(", ")") })
		return
	}
	if w, ok := e.(*ast.Ward); ok && !isPipeline(w) {
		p.passing(s, func() { p.wardBroken(w, "(", ")") })
		return
	}
	if lit, ok := e.(*ast.ThreadLit); ok && len(lit.Elems) > 1 {
		if allAtoms(lit.Elems) {
			p.passing(s, func() { p.fill(lit.Elems, "[", "]") })
		} else {
			p.passing(s, func() { p.thread(lit) })
		}
		return
	}
	stages := p.pipeline(e)
	if len(stages) < 2 {
		if app, ok := e.(*ast.App); ok && app.Via == "" && len(app.Args) > 0 {
			p.emitCall(app, "", "")
			return
		}
		p.unitLine(one, s)
		return
	}
	p.emitPipe(stages, "", "")
}

// emitStage writes one stage of a broken pipeline, breaking inside it when the
// stage alone still runs past the margin.
//
// The arguments go one to a line at a further indent, which is what keeps a
// continuation from being read as the next stage: a stage begins with a
// particle and these do not.
func (p *printer) emitStage(s stageLine, close string) {
	span := p.closing(s.span, close)
	p.flushBefore(span.from)
	seam := false
	if s.app != nil {
		_, args := p.stageParts(s.app)
		_, isLambda := s.app.Fn.(*ast.Lambda)
		seam = len(args) > 0 || isLambda
	}
	forced := p.settle(seam && p.between(span.from, span.to), span)
	if !seam || p.fits(s.text+close) && !forced {
		p.unitLine(s.text+close, span)
		return
	}
	verb, args := p.stageParts(s.app)
	if len(args) == 0 {
		// No named verb — `through (f : ...)` — so the whole stage is its
		// callee, and there is no argument list for the loop below to break
		// at. The seam is inside the lambda itself, the one a lone lambda
		// argument to an ordinary call already breaks at, so this hands off to
		// the same code rather than giving up and running past the margin.
		if _, isLambda := s.app.Fn.(*ast.Lambda); isLambda {
			p.line(p.via(s.app.Via))
			p.attachHead(span.from, p.spanOfExpr(s.app.Fn).from)
			p.depth++
			p.passing(span, func() { p.emitArg(s.app.Fn, p.expr(s.app.Fn, precArg), close) })
			p.depth--
			p.attach(span.to)
			return
		}
		p.unitLine(s.text+close, span)
		return
	}
	p.line(verb)
	p.attachHead(span.from, p.spanOfExpr(s.app.Args[0]).from)
	p.depth++
	p.args(s.app.Args[:len(args)], args, span, close)
	p.depth--
	p.attach(span.to)
}

// args writes the arguments of a broken call or stage one to a line, the last
// with the closing brackets after it.
func (p *printer) args(es []ast.Expr, texts []string, span lineSpan, close string) {
	for i := range es {
		tail, next := "", 0
		if i == len(es)-1 {
			tail = close
		} else {
			next = p.spanOfExpr(es[i+1]).from
		}
		p.leaving(next, func() {
			p.passing(span, func() { p.emitArg(es[i], texts[i], tail) })
		})
	}
}

// emitCall writes an application that will not fit on one line, at the same
// seam a pipeline stage is broken at: its arguments.
//
// As many arguments as the line will hold stay on it, and the rest go one to a
// line at a further indent. A deeper line that opens no block continues the one
// above it, which is exactly what an argument on its own line is, so what comes
// back reads as the call it was — and reparses as it. A call with a comment
// inside it keeps every argument on a line of its own, so that the comment
// stays beside the one it was written after.
//
// `open` and `close` are the brackets an argument being broken inside sits in;
// at the top level they are empty. They are carried rather than printed by the
// caller so that the closing bracket lands on the last line written, however
// deep the breaking went.
func (p *printer) emitCall(app *ast.App, open, close string) {
	span := p.closing(p.spanOfExpr(app), close)
	head := open + p.expr(app.Fn, precArg)
	texts := make([]string, len(app.Args))
	for i, a := range app.Args {
		texts[i] = p.expr(a, precArg)
	}

	line, used := head, 0
	for used < len(texts) && !p.between(p.spanOfExpr(app.Fn).to, span.to) {
		trial := line + " " + texts[used]
		if used == len(texts)-1 {
			trial += close
		}
		if !p.fits(trial) {
			break
		}
		line = line + " " + texts[used]
		used++
	}
	if used == len(texts) {
		p.unitLine(line+close, span)
		return
	}

	first := p.spanOfExprs(append([]ast.Expr{app.Fn}, app.Args[:used]...))
	p.leaving(p.spanOfExpr(app.Args[used]).from, func() { p.unitLine(line, first) })
	p.depth++
	p.args(app.Args[used:], texts[used:], span, close)
	p.depth--
}

// emitArg writes one argument of a broken call, breaking inside it when the
// argument is itself too long. `p.expr` has already bracketed whatever needed
// it, so the brackets are handed on rather than printed, and the closing one
// lands on the last line however deep the breaking went.
//
// Five things can be broken into: an ordinary call, a pipeline, a lambda whose
// body is either, and the two bracketed literals — a Twine and a Thread, which
// break one element to a line with the comma leading, so that a line which
// opens no block continues the one above it. Anything else — a ward, a name — is
// printed as it stands and may run past the margin, which is the honest outcome
// when there is no seam.
func (p *printer) emitArg(e ast.Expr, text, close string) {
	span := p.closing(p.spanOfExpr(e), close)
	p.flushBefore(span.from)
	// A lambda whose body was written as a block — bindings, or a ward with
	// its arms on lines of their own — stays one, however short: the block is
	// how it was written, and squeezing it onto a line with `into` and
	// bracketed arms is a different program to read.
	if lam, ok := e.(*ast.Lambda); ok && blockBody(lam.Body) {
		if head, ok := p.lambdaHead(lam); ok {
			p.line(head)
			p.attachHead(span.from, p.spanOfExpr(lam.Body).from)
			p.depth++
			p.body(lam.Body, "", 0)
			p.depth--
			p.closeOnLastLine(")" + close)
			p.attach(span.to)
			return
		}
	}
	if p.fits(text+close) && !p.settle(p.forced(e, span), span) {
		p.unitLine(text+close, span)
		return
	}
	switch e := e.(type) {
	case *ast.Lambda:
		// A lambda a hole word produced — or one the formatter has just
		// rewritten into that spelling, which renames the body in place — has
		// no head of its own. It prints as its body inside brackets, and a
		// Twine literal body brings its own, so the seam is the body's either
		// way.
		if isHoleLambda(e) || p.holeSpelling(e) != "" {
			if p.emitBracketed(e.Body, "(", ")"+close, span) {
				p.attach(span.to)
				return
			}
			break
		}
		if head, ok := p.lambdaHead(e); ok {
			p.line(head)
			p.attachHead(span.from, p.spanOfExpr(e.Body).from)
			p.depth++
			p.passing(span, func() { p.emitArg(e.Body, p.expr(e.Body, precTop), ")"+close) })
			p.depth--
			p.attach(span.to)
			return
		}

	case *ast.ThreadLit:
		if len(e.Elems) > 1 && !allAtoms(e.Elems) {
			p.passing(span, func() { p.elems(e.Elems, "[", "]"+close) })
			p.attach(span.to)
			return
		}
		if len(e.Elems) > 1 {
			p.passing(span, func() { p.fill(e.Elems, "[", "]"+close) })
			p.attach(span.to)
			return
		}

	default:
		if p.emitBracketed(e, "(", ")"+close, span) {
			p.attach(span.to)
			return
		}
	}
	p.unitLine(text+close, span)
}

// emitBracketed writes an expression that will not fit, at whatever seam it
// has, inside the brackets `p.expr` already put round it. It reports whether it
// found one. span is the bracketed unit's.
func (p *printer) emitBracketed(e ast.Expr, open, close string, span lineSpan) bool {
	found := true
	p.passing(span, func() {
		if stages := p.pipeline(e); len(stages) >= 2 {
			p.emitPipe(stages, open, close)
			return
		}
		switch e := e.(type) {
		case *ast.App:
			if e.Via == "" && len(e.Args) > 0 {
				p.emitCall(e, open, close)
				return
			}
		case *ast.TwineLit:
			p.elems(e.Elems, open, close)
			return
		case *ast.Ward:
			p.wardBroken(e, open, close)
			return
		}
		found = false
	})
	return found
}

// wardBroken writes a bracketed ward one arm to a line.
//
// A ward in expression position was written with bracketed arms, since the
// block form cannot go there — an arm on an indented following line closes the
// brackets around it. The choice looked like dropping arms or running past the
// margin, and it is neither: the bracketed form breaks. Every arm is kept, the
// brackets are kept, and `(ward this` on one line with its arms indented under
// it reads back as the ward it was.
//
// An arm too long even on a line of its own opens under its own `gives`, which
// is what the block form already does with one.
func (p *printer) wardBroken(e *ast.Ward, open, close string) {
	span := p.closing(p.spanOfExpr(e), close)
	p.line(open + wardWord(e) + " " + p.expr(e.Subject, precArg))
	p.attachHead(p.spanOfExpr(e.Subject).to, p.armSpan(e.Arms[0]).from)
	p.depth++
	pats := p.armPatterns(e.Arms)
	pads := p.alignPads(pats, p.armBreaks(e.Arms))
	for i, arm := range e.Arms {
		tail, next := "", 0
		if i == len(e.Arms)-1 {
			tail = close
		} else {
			next = p.armSpan(e.Arms[i+1]).from
		}
		p.leaving(next, func() {
			p.passing(span, func() {
				as := p.closing(p.armSpan(arm), tail)
				p.flushBefore(as.from)
				head := "(" + pats[i] + pads[i] + " " + p.gives()
				body := p.expr(arm.Body, precTop)
				if p.fits(head+" "+body+")"+tail) && !p.settle(p.between(as.from, as.to), as) {
					p.unitLine(head+" "+body+")"+tail, as)
					return
				}
				p.line(head)
				p.attachHead(as.from, p.spanOfExpr(arm.Body).from)
				p.depth++
				p.passing(as, func() { p.emitArg(arm.Body, body, ")"+tail) })
				p.depth--
				p.attach(as.to)
			})
		})
	}
	p.depth--
}

// armSpan is the lines an arm was written over, pattern and guard included.
func (p *printer) armSpan(arm *ast.Arm) lineSpan {
	nodes := []ast.Node{arm.Pat, arm.Body}
	if arm.Guard != nil {
		nodes = append(nodes, arm.Guard)
	}
	return p.spanOf(nodes, arm.P)
}

// blockBody reports whether a lambda's body was written as a block on the
// lines below its `:` — a Let of bindings, or a ward with its arms beneath it —
// rather than on the `:`'s own line. Only those can be; see the lexer's
// lambdaBlock.
func blockBody(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Let:
		return !e.Inline && e.Via == ""
	case *ast.Ward:
		return !e.Inline && e.Via == "" && !e.Binding
	}
	return false
}

// closeOnLastLine puts the brackets a block lambda closes with at the end of
// the last line printed, which is where they were written — or on a line of
// their own when that line ends in a comment, which the brackets would land
// inside.
func (p *printer) closeOnLastLine(close string) {
	if p.commented {
		p.line(close)
		return
	}
	s := strings.TrimSuffix(p.sb.String(), "\n")
	p.sb.Reset()
	p.sb.WriteString(s + close + "\n")
}

// lambdaHead is the `(a b gives` a lambda opens with when its body has to go
// on lines of its own, and whether this lambda has one at all: the ones the
// hole words spell have no parameters to write.
func (p *printer) lambdaHead(e *ast.Lambda) (string, bool) {
	if isHoleLambda(e) || p.holeSpelling(e) != "" {
		return "", false
	}
	params := make([]string, len(e.Params))
	for i, param := range e.Params {
		params[i] = patternString(param, true)
	}
	return "(" + strings.Join(params, " ") + " " + p.gives(), true
}

// emitPipe writes a pipeline one stage per line, with the brackets it sits in
// if it sits in any.
func (p *printer) emitPipe(stages []stageLine, open, close string) {
	p.leaving(stages[1].span.from, func() { p.emitStageHead(stages[0], open) })
	p.depth++
	for i, s := range stages[1:] {
		tail, next := "", 0
		if i == len(stages)-2 {
			tail = close
		} else {
			next = stages[i+2].span.from
		}
		p.leaving(next, func() { p.emitStage(s, tail) })
	}
	p.depth--
}

// emitStageHead writes the value a broken pipeline starts from.
func (p *printer) emitStageHead(s stageLine, open string) {
	p.flushBefore(s.span.from)
	p.unitLine(open+s.text, s.span)
}

func (p *printer) fits(text string) bool {
	return p.depth*len(Indent)+len(text) <= Width
}

// stageParts splits a stage into what leads it and the arguments that follow,
// which is the seam a too-long stage is broken at.
func (p *printer) stageParts(app *ast.App) (string, []string) {
	if verb, fn, ok := particleStage(app); ok {
		if p.style == Terse {
			return "| " + verb, []string{p.expr(fn, precArg)}
		}
		return particles[verb], []string{p.particleArg(fn)}
	}
	var args []string
	for _, a := range app.Args[:len(app.Args)-1] {
		args = append(args, p.expr(a, precArg))
	}
	return p.via(app.Via) + " " + p.expr(app.Fn, precArg), args
}

// fill writes a Thread of atoms that will not fit on one line as a paragraph:
// as many to a line as fit, and the rest lined up under the first element. A
// Thread of atoms has no comma to break at, so it used to run on however long
// it was — a literal of ten pairs came out at 150 columns, and one wrapped by
// hand was put back on a single line. Inside brackets a line break means
// nothing, so this reads back as exactly the literal it came from.
//
// A picture — rows of text all the same width, which is how a grid is written
// out — goes one row to a line instead, so that it still looks like the grid.
func (p *printer) fill(es []ast.Expr, open, close string) {
	margin := Width - len(strings.Repeat(Indent, p.depth))
	under := strings.Repeat(" ", len(open))
	picture := isPicture(es)
	// The rows are chosen first, so that each can be printed knowing where the
	// next one starts.
	var rows [][]int
	width := len(open) + len(p.expr(es[0], precTop))
	rows = append(rows, []int{0})
	for i, el := range es[1:] {
		n := len(p.expr(el, precTop))
		// A row ends where a comment was written, so the comment ends it too.
		said := p.between(p.spanOfExpr(es[i]).from, p.spanOfExpr(el).from)
		if !picture && !said && width+1+n <= margin {
			rows[len(rows)-1] = append(rows[len(rows)-1], i+1)
			width += 1 + n
			continue
		}
		rows = append(rows, []int{i + 1})
		width = len(under) + n
	}
	for r, row := range rows {
		parts := make([]string, len(row))
		group := make([]ast.Expr, len(row))
		for j, i := range row {
			parts[j] = p.expr(es[i], precTop)
			group[j] = es[i]
		}
		text, next, span := under, 0, p.spanOfExprs(group)
		if r == 0 {
			text = open
		}
		text += strings.Join(parts, " ")
		if r == len(rows)-1 {
			text += close
			span = p.closing(span, close)
		} else {
			next = p.spanOfExpr(es[rows[r+1][0]]).from
		}
		p.leaving(next, func() { p.unitLine(text, span) })
	}
}

// isPicture reports whether a literal is rows of text of one width.
func isPicture(es []ast.Expr) bool {
	width := -1
	for _, el := range es {
		t, ok := el.(*ast.TextLit)
		if !ok {
			return false
		}
		if width >= 0 && len(t.Value) != width {
			return false
		}
		width = len(t.Value)
	}
	return len(es) > 1
}

// thread writes a Thread literal that will not fit on one line. It is `elems`
// with nothing round it, since a literal in this position sits at the top of a
// definition rather than inside a call.
func (p *printer) thread(lit *ast.ThreadLit) {
	p.elems(lit.Elems, "[", "]")
}

// elems writes a bracketed literal one element to a line, the comma leading so
// that every line after the first opens no block and continues the one above.
// `close` carries whatever brackets the literal itself sits inside, so they
// land on the last line written.
//
// An element that will not fit either is broken at the seams a call and a
// pipeline already have, with the comma standing in for the bracket they would
// otherwise open with.
func (p *printer) elems(es []ast.Expr, open, close string) {
	for i, el := range es {
		lead, next := ", ", 0
		if i == 0 {
			lead = open + " "
		}
		if i+1 < len(es) {
			next = p.spanOfExpr(es[i+1]).from
		}
		p.leaving(next, func() {
			span := p.spanOfExpr(el)
			p.flushBefore(span.from)
			text := lead + p.expr(el, precTop)
			stages := p.pipeline(el)
			app, isCall := el.(*ast.App)
			switch {
			case p.fits(text) && !p.settle(p.forced(el, span), span):
				p.unitLine(text, span)
			case len(stages) >= 2:
				p.emitPipe(stages, lead, "")
				p.attach(span.to)
			case isCall && app.Via == "" && len(app.Args) > 0:
				p.emitCall(app, lead, "")
				p.attach(span.to)
			default:
				p.unitLine(text, span)
			}
		})
	}
	// A comment after the last element, before the bracket on its own line,
	// stays inside the brackets: put after them it would no longer be inside
	// the literal, and the next formatting would join the literal up again.
	p.flushBefore(p.ends)
	p.line(close)
}

// stageLine is one line of a broken pipeline: what to print, and the call it
// came from, which is what lets a stage be broken further.
type stageLine struct {
	text string
	app  *ast.App // nil for the value the chain starts from
	span lineSpan
}

// pipeline flattens a chain into the head plus one `| stage` per element.
//
// Two of the stages are not calls at all. A piped hole word desugars in the
// *parser* — `xs | latter` is a match on the pair it opens, `xs | _` is a
// binding — so a chain ending in one is a Ward or a Let with a chain inside it,
// and reading those back as stages is what lets such a chain be broken. Without
// it a single `| latter` at the end of a line stopped the whole pipeline from
// breaking, which is two of the three over-long lines in this repository.
func (p *printer) pipeline(e ast.Expr) []stageLine {
	switch e := e.(type) {
	case *ast.App:
		if e.Via == "" || len(e.Args) == 0 {
			return nil
		}
		own := append([]ast.Expr{e.Fn}, e.Args[:len(e.Args)-1]...)
		return p.chain(e.Args[len(e.Args)-1], stageLine{p.stage(e), e, p.spanOfExprs(own, e.P)})

	case *ast.Ward:
		if via, value, ok := openedPipe(e); ok {
			return p.chain(value, p.holeStage(via, e.Arms[0].Body, e.P))
		}

	case *ast.Let:
		if via, value, ok := holePipe(e); ok {
			return p.chain(value, p.holeStage(via, e.Body, e.P))
		}
	}
	return nil
}

// holeStage renders the stage a piped hole word became, which is the particle
// it was written with and whatever was said with the word.
func (p *printer) holeStage(via string, body ast.Expr, at token.Pos) stageLine {
	return stageLine{text: p.via(via) + " " + p.expr(body, precPipe), span: p.spanOfExprs([]ast.Expr{body}, at)}
}

// chain puts a stage after whatever fed it, flattening that in turn.
func (p *printer) chain(value ast.Expr, stage stageLine) []stageLine {
	if inner := p.pipeline(value); inner != nil {
		return append(inner, stage)
	}
	return []stageLine{{text: p.expr(value, precPipe), span: p.spanOfExpr(value)}, stage}
}

// particles are the verbs that have a D-particle spelling. The first two feed
// a function, the last two a value.
// `sift` had one and lost it: `where` is a clause guard now, and a name cannot
// mean two things. `sift p` prints as the verb it is.
var particles = map[string]string{
	"bend":      "as",
	"otherwise": "else",
	"snag":      "failing",
}

// particleStage recognises a stage that has one: `sift p` is `where p`,
// `bend f` is `as f`, `otherwise d` is `else d` and `snag d` is `failing d`.
//
// Which of the two a program was written with is a matter of spelling, not of
// meaning — the particles desugar to these verbs *by name*, so both forms
// resolve to the same thing even where the name has been shadowed. So the
// style chooses, and not the author.
func particleStage(app *ast.App) (verb string, fn ast.Expr, ok bool) {
	if len(app.Args) != 2 {
		return "", nil, false
	}
	v, isVar := app.Fn.(*ast.Var)
	if !isVar {
		return "", nil, false
	}
	if _, has := particles[v.Name]; !has {
		return "", nil, false
	}
	return v.Name, app.Args[0], true
}

// stage renders a pipeline stage — the particle and what follows it — without
// the value piped in.
func (p *printer) stage(app *ast.App) string {
	if verb, fn, ok := particleStage(app); ok {
		if p.style == Terse {
			return "| " + verb + " " + p.expr(fn, precArg)
		}
		// A particle's stage is a whole application, so `as split ""` needs no
		// brackets: it ends at the next particle.
		return particles[verb] + " " + p.particleArg(fn)
	}
	parts := []string{p.expr(app.Fn, precArg)}
	for _, a := range app.Args[:len(app.Args)-1] {
		parts = append(parts, p.expr(a, precArg))
	}
	return p.via(app.Via) + " " + strings.Join(parts, " ")
}

// particleArg prints what follows `as`, `else` or `failing`. It is one
// application and needs no brackets of its own — `as split ""` ends at the next
// particle — but that is exactly why a chain there needs its brackets back:
// `as (p | sum)` without them would hand `sum` the outer chain instead.
func (p *printer) particleArg(fn ast.Expr) string {
	if isPipeline(fn) {
		return "(" + p.expr(fn, precPipe) + ")"
	}
	return p.expr(fn, precPipe)
}

// bindHead is what a binding is written as before its `is`: a name, or the
// pattern it takes its value apart with.
func bindHead(b *ast.Bind) string {
	if b.Pat != nil {
		return patternString(b.Pat, true)
	}
	return b.Name
}

func (p *printer) let(e *ast.Let) {
	span := p.spanOfExpr(e)
	p.flushBefore(span.from)
	if p.depth == 0 {
		p.topLet(e, span)
		return
	}
	if text, ok := p.inlineLet(e); ok && !p.settle(p.forcedBody(e, span), span) {
		p.unitLine(text, span)
		return
	}
	for _, b := range e.Binds {
		p.flushBefore(b.NamePos.Line)
		head := "weave " + bindHead(b)
		if len(b.Params) > 0 {
			head = "channel " + b.Name
			for _, param := range b.Params {
				head += " " + patternString(param, true)
			}
		}
		p.body(b.Value, head+" "+p.binder(), b.NamePos.Line)
	}
	p.body(e.Body, "", 0)
}

// topLet prints a Let that is an output of the file. A block of bindings can
// only open where a body goes, under the head it is indented beneath, and an
// output has no head: so here the Let keeps its `into`, and what comes after
// the `into` goes on the lines below it when the whole will not fit on one.
func (p *printer) topLet(e *ast.Let, span lineSpan) {
	binds := make([]ast.Expr, len(e.Binds))
	for i, b := range e.Binds {
		if !oneLineBody(b.Value) {
			p.unitLine(p.expr(e, precTop), span) // nowhere to break it
			return
		}
		binds[i] = b.Value
	}
	text := p.letBinds(e) + " into"
	head := p.spanOfExprs(binds, e.Binds[0].NamePos)
	body := p.spanOfExpr(e.Body)
	forced := p.settle(p.between(head.to, span.to), span)
	if one := text + " " + p.expr(e.Body, precTop); p.fits(one) && !forced {
		p.unitLine(one, span)
		return
	}
	p.leaving(body.from, func() { p.unitLine(text, head) })
	p.depth++
	p.body(e.Body, "", 0)
	p.depth--
}

// letBinds is the bindings of a Let written on one line.
func (p *printer) letBinds(e *ast.Let) string {
	text := ""
	for i, b := range e.Binds {
		if i > 0 {
			text += ", "
		}
		head := "weave " + bindHead(b)
		if len(b.Params) > 0 {
			head = "channel " + b.Name
			for _, param := range b.Params {
				head += " " + patternString(param, true)
			}
		}
		text += head + " " + p.binder() + " " + p.expr(b.Value, precTop)
	}
	return text
}

// inlineLet renders `weave a is 1, b is 2 into body` and reports whether it is
// worth using — the same rule a one-line ward gets, and for the same reason.
// The block form is not more canonical than this one; they are the same Let,
// and which reads better is a question of length.
func (p *printer) inlineLet(e *ast.Let) (string, bool) {
	if !e.Inline || !oneLineBody(e.Body) {
		return "", false
	}
	for _, b := range e.Binds {
		if !oneLineBody(b.Value) {
			return "", false
		}
	}
	text := p.letBinds(e) + " into " + p.expr(e.Body, precTop)
	if p.depth*len(Indent)+len(text) > Width {
		return "", false
	}
	return text, true
}

func (p *printer) ward(e *ast.Ward) {
	// A ward written on one line stays on one line for as long as it fits.
	// The block form is not more canonical than the bracketed one; they are
	// the same ward, and which reads better is a question of length.
	span := p.spanOfExpr(e)
	p.flushBefore(span.from)
	if text, ok := p.inlineWard(e); ok && !p.settle(p.forced(e, span), span) {
		p.unitLine(text, span)
		return
	}
	p.line(wardWord(e) + " " + p.expr(e.Subject, precPipe))
	p.attachHead(max(e.P.Line, p.spanOfExpr(e.Subject).to), p.armSpan(e.Arms[0]).from)
	p.depth++
	pats := p.armPatterns(e.Arms)
	pads := p.alignPads(pats, p.armBreaks(e.Arms))
	for i, arm := range e.Arms {
		next := 0
		if i+1 < len(e.Arms) {
			next = p.armSpan(e.Arms[i+1]).from
		}
		p.leaving(next, func() {
			p.flushBefore(p.armSpan(arm).from)
			p.body(arm.Body, pats[i]+pads[i]+" "+p.gives(), p.armSpan(arm).from)
		})
	}
	p.depth--
}

// alignSpread is how far apart the narrowest and widest pattern of a run of
// ward arms may sit and still be lined up.
//
// A ward is read as a table: the patterns are the column you scan and the
// bodies are what you find there, and a ragged separator makes you find the
// separator before you can find either. So the patterns in a run of arms are
// padded to the widest and the `gives` line up.
//
// The limit is what keeps that from backfiring. One long pattern among short
// ones would push every short arm's body out to meet it, and a column of
// bodies eight columns further right than they need to be costs more than the
// ragged separator did. Past the limit the run splits and each part lines up
// among its own.
const alignSpread = 8

// alignPads returns the padding to put after each of pats, lining up whatever
// follows. breaks[i] forces a new run at i.
func (p *printer) alignPads(pats []string, breaks []bool) []string {
	pads := make([]string, len(pats))
	start := 0
	flush := func(end int) {
		w := 0
		for _, s := range pats[start:end] {
			if n := utf8.RuneCountInString(s); n > w {
				w = n
			}
		}
		for i := start; i < end; i++ {
			pads[i] = strings.Repeat(" ", w-utf8.RuneCountInString(pats[i]))
		}
		start = end
	}
	lo, hi := 0, 0
	for i, s := range pats {
		n := utf8.RuneCountInString(s)
		if i == start {
			lo, hi = n, n
			continue
		}
		nlo, nhi := min(lo, n), max(hi, n)
		if breaks[i] || nhi-nlo > alignSpread {
			flush(i)
			lo, hi = n, n
			continue
		}
		lo, hi = nlo, nhi
	}
	flush(len(pats))
	return pads
}

// armPatterns is what stands before each arm's `gives` — the pattern, and the
// guard when there is one, since that is the whole of what has to line up.
func (p *printer) armPatterns(arms []*ast.Arm) []string {
	pats := make([]string, len(arms))
	for i, arm := range arms {
		pats[i] = patternString(arm.Pat, false) + p.guard(arm.Guard)
	}
	return pats
}

// armBreaks marks each arm that a comment sits above, which ends the run of
// arms before it: a comment between two arms is a divider the author wrote,
// and lining up across it would join what they separated.
func (p *printer) armBreaks(arms []*ast.Arm) []bool {
	breaks := make([]bool, len(arms))
	for i := 1; i < len(arms); i++ {
		prev, cur := arms[i-1].P.Line, arms[i].P.Line
		for _, c := range p.comments {
			if c.Pos.Line > prev && c.Pos.Line < cur {
				breaks[i] = true
				break
			}
		}
	}
	return breaks
}

// inlineWard renders the bracketed one-line form, and reports whether it is
// worth using: the ward has to have been written that way, and it has to fit.
//
// A ward that was written as a block stays one, however short it is. The
// formatter has an opinion about spelling and none about how much of a
// decision deserves its own lines.
func (p *printer) inlineWard(e *ast.Ward) (string, bool) {
	if !e.Inline {
		return "", false
	}
	for _, arm := range e.Arms {
		if !oneLineBody(arm.Body) {
			return "", false
		}
	}
	text := p.wardArms(e)
	if p.depth*len(Indent)+len(text) > Width {
		return "", false
	}
	return text, true
}

// wardArms renders the bracketed form whether or not it fits.
func (p *printer) wardArms(e *ast.Ward) string {
	text := wardWord(e) + " " + p.expr(e.Subject, precArg)
	for _, arm := range e.Arms {
		text += " (" + patternString(arm.Pat, false) + p.guard(arm.Guard) + " " +
			p.gives() + " " + p.expr(arm.Body, precTop) + ")"
	}
	return text
}

// oneLineBody reports whether an arm's body prints without a block of its own.
func oneLineBody(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ward:
		if _, _, ok := openedPipe(e); ok {
			return true
		}
		_, fits := (&printer{}).inlineWard(e)
		return fits
	case *ast.Let:
		_, _, ok := holePipe(e)
		return ok
	}
	return true
}

// -------------------------------------------------------------- expressions

// Parenthesisation levels. An expression is wrapped when it binds looser than
// the position it appears in, and never otherwise — which is what removes
// redundant parentheses without a rule for each case.
const (
	precTop = iota
	precPipe
	precArg
)

func (p *printer) expr(e ast.Expr, prec int) string {
	switch e := e.(type) {
	case *ast.IntLit:
		if e.Big != "" {
			return groupDigits(e.Big)
		}
		return groupDigits(strconv.FormatInt(e.Value, 10))
	case *ast.FloatLit:
		return formatFloat(e.Value)
	case *ast.CharLit:
		return "'" + escapeRune(e.Value) + "'"
	case *ast.TextLit:
		return strconv.Quote(e.Value)
	case *ast.Var:
		if e.Name == ast.HoleName {
			return p.hole()
		}
		return e.Name
	case *ast.Ctor:
		return e.Name

	case *ast.App:
		return p.app(e, prec)

	case *ast.Lambda:
		// A lambda a `_` produced goes back to the brackets it came from,
		// since the body still refers to the parameter as `_`.
		if isHoleLambda(e) {
			if _, tuple := e.Body.(*ast.TwineLit); tuple {
				return p.expr(e.Body, precTop)
			}
			return "(" + p.expr(e.Body, precTop) + ")"
		}
		// A lambda that names its parameters is written more shortly with the
		// hole words, when that reads back as the same function. See holes.go.
		if text := p.holeSpelling(e); text != "" {
			return text
		}
		params := make([]string, len(e.Params))
		for i, param := range e.Params {
			params[i] = patternString(param, true)
		}
		text := "(" + strings.Join(params, " ") + " " + p.gives() + " " +
			p.expr(e.Body, precTop) + ")"
		if blockBody(e.Body) {
			// A lambda written as a block never fits on one line: every
			// measure of width the printer takes fails on this, so whatever
			// holds the lambda breaks until emitArg reaches it and prints the
			// block. finish takes the mark out of anything that printed it
			// anyway, which leaves the one-line form — the same program.
			text += neverFits
		}
		return text

	case *ast.ThreadLit:
		// Elements that are single atoms are separated by spaces, which is what
		// makes `[1 2 3]` and a literal grid readable. Anything larger needs
		// commas, since without them `[Step North 3, Rest]` would be four
		// elements rather than two — and that is exactly how the parser reads
		// it back.
		//
		// One element is the exception, because the comma that does the
		// separating never gets written: `[(inc x)]` under the comma rule
		// would come out `[inc x]`, which reads back as two elements. A Thread
		// of one is always written the space-separated way, so whatever is
		// inside keeps the brackets that make it one thing.
		parts := make([]string, len(e.Elems))
		sep := ", "
		if len(e.Elems) < 2 || allAtoms(e.Elems) {
			sep = " "
		}
		for i, el := range e.Elems {
			if sep == " " {
				parts[i] = p.expr(el, precArg)
			} else {
				parts[i] = p.expr(el, precTop)
			}
		}
		return "[" + strings.Join(parts, sep) + "]"

	case *ast.TwineLit:
		parts := make([]string, len(e.Elems))
		for i, el := range e.Elems {
			parts[i] = p.expr(el, precTop)
		}
		return "(" + strings.Join(parts, ", ") + ")"

	case *ast.NamedArg:
		return "(" + e.Name + " is " + p.expr(e.Value, precTop) + ")"

	case *ast.WebLit:
		parts := make([]string, len(e.Pairs))
		for i, pair := range e.Pairs {
			parts[i] = p.expr(pair.Key, precArg) + " : " + p.expr(pair.Val, precArg)
		}
		return "{" + strings.Join(parts, "  ") + "}"

	case *ast.Let:
		// A binding a piped `_` produced goes back to being that pipeline.
		if via, value, ok := holePipe(e); ok {
			out := p.expr(value, precPipe) + " " + p.via(via) + " " + p.expr(e.Body, precPipe)
			return wrap(out, prec > precPipe)
		}
		// Nested in an expression, a let has to use its inline form.
		binds := make([]string, len(e.Binds))
		for i, b := range e.Binds {
			head := bindHead(b)
			for _, param := range b.Params {
				head += " " + patternString(param, true)
			}
			binds[i] = head + " " + p.binder() + " " + p.expr(b.Value, precPipe)
		}
		out := "weave " + strings.Join(binds, ", ") + " into " + p.expr(e.Body, precTop)
		return wrap(out, prec > precTop)

	case *ast.Ward:
		// A match a piped `that` produced goes back to being that pipeline.
		if via, value, ok := openedPipe(e); ok {
			out := p.expr(value, precPipe) + " " + p.via(via) + " " + p.expr(e.Arms[0].Body, precPipe)
			return wrap(out, prec > precPipe)
		}
		// Every other ward in expression position got there by being written
		// with bracketed arms, since the block form cannot be: an arm on an
		// indented following line would close the brackets around it, and the
		// parser refuses that.
		//
		// So the one-line form is what an expression renders to. When it does
		// not fit, the caller breaks it at its arms rather than printing this
		// — see wardBroken, reached through emitBracketed. What must never
		// happen is a ward shortened by dropping arms, and neither of those
		// does it.
		//
		// Anywhere but the top of a body it keeps its brackets, the way a
		// `weave … into` does: its arms are found by running to the end of the
		// line, so a stage after them — `(ward n (1 : 2) (_ : 0)) | add 1` —
		// would leave it with none.
		return wrap(p.wardArms(e), prec > precTop)
	}
	return "?"
}

func (p *printer) app(e *ast.App, prec int) string {
	if e.Via != "" && len(e.Args) > 0 {
		value := e.Args[len(e.Args)-1]
		out := p.expr(value, precPipe) + " " + p.stage(e)
		return wrap(out, prec > precPipe)
	}
	parts := []string{p.expr(e.Fn, precArg)}
	for _, a := range e.Args {
		parts = append(parts, p.expr(a, precArg))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return wrap(strings.Join(parts, " "), prec >= precArg)
}

// isHoleLambda reports whether a lambda is one the hole words produced: a
// first parameter bound whole or taken apart into the components its width's
// words asked for, and a second only when a `that` asked for one.
func isHoleLambda(e *ast.Lambda) bool {
	if len(e.Params) == 0 || len(e.Params) > 2 {
		return false
	}
	if len(e.Params) == 2 {
		v, ok := e.Params[1].(*ast.PVar)
		if !ok || v.Name != ast.PartnerName {
			return false
		}
	}
	if v, ok := e.Params[0].(*ast.PVar); ok {
		return v.Name == ast.HoleName
	}
	return isPartsPattern(e.Params[0])
}

// isPartsPattern recognises the `(former, latter)` or `(fore, mid, aft)` the
// parser writes for a group holding one of those words.
func isPartsPattern(pat ast.Pattern) bool {
	tw, ok := pat.(*ast.PTwine)
	if !ok {
		return false
	}
	want := ast.PartNames(len(tw.Elems))
	if want == nil {
		return false
	}
	for i, el := range tw.Elems {
		v, ok := el.(*ast.PVar)
		if !ok || v.Name != want[i] {
			return false
		}
	}
	return true
}

// openedPipe recognises the match a piped component word produced, and returns
// the particle it was written with and the value it was given.
func openedPipe(e *ast.Ward) (via string, value ast.Expr, ok bool) {
	if e.Via == "" || len(e.Arms) != 1 || !isPartsPattern(e.Arms[0].Pat) {
		return "", nil, false
	}
	return e.Via, e.Subject, true
}

// holePipe recognises the binding a piped `_` produced, and returns the
// particle it was written with and the value it was given.
func holePipe(e *ast.Let) (via string, value ast.Expr, ok bool) {
	if e.Via == "" || len(e.Binds) != 1 || e.Binds[0].Name != ast.HoleName {
		return "", nil, false
	}
	return e.Via, e.Binds[0].Value, true
}

// allAtoms reports whether every element of a Thread literal is a single atom,
// which is what lets it be written space-separated.
func allAtoms(elems []ast.Expr) bool {
	for _, el := range elems {
		if !isAtomExpr(el) {
			return false
		}
	}
	return true
}

// isAtomExpr reports whether an expression prints without needing brackets in
// argument position.
func isAtomExpr(e ast.Expr) bool {
	switch e.(type) {
	case *ast.IntLit, *ast.FloatLit, *ast.CharLit, *ast.TextLit,
		*ast.Var, *ast.Ctor, *ast.Lambda, *ast.ThreadLit, *ast.TwineLit, *ast.WebLit,
		*ast.NamedArg:
		return true
	}
	return false
}

func wrap(s string, need bool) string {
	if need {
		return "(" + s + ")"
	}
	return s
}

// ------------------------------------------------------------------ pieces

func patternString(pat ast.Pattern, atom bool) string {
	switch pat := pat.(type) {
	case *ast.PWild:
		return "_"
	case *ast.PVar:
		return pat.Name
	case *ast.PInt:
		return groupDigits(strconv.FormatInt(pat.Value, 10))
	case *ast.PFloat:
		return formatFloat(pat.Value)
	case *ast.PChar:
		return "'" + escapeRune(pat.Value) + "'"
	case *ast.PText:
		return strconv.Quote(pat.Value)
	case *ast.PCtor:
		if len(pat.Args) == 0 {
			return pat.Name
		}
		parts := []string{pat.Name}
		for _, a := range pat.Args {
			parts = append(parts, patternString(a, true))
		}
		return wrap(strings.Join(parts, " "), atom)
	case *ast.PTwine:
		parts := make([]string, len(pat.Elems))
		for i, el := range pat.Elems {
			parts[i] = patternString(el, false)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case *ast.PNamed:
		return "(" + pat.Name + " is " + patternString(pat.Pat, false) + ")"
	case *ast.PThread:
		parts := make([]string, 0, len(pat.Elems)+1)
		for _, el := range pat.Elems {
			parts = append(parts, patternString(el, true))
		}
		switch rest := pat.Rest.(type) {
		case *ast.PVar:
			parts = append(parts, ".."+rest.Name)
		case *ast.PWild:
			parts = append(parts, "..")
		}
		return "[" + strings.Join(parts, " ") + "]"
	}
	return "_"
}

func typeString(t *ast.TypeExpr) string {
	switch t.Name {
	case ast.FuncTypeName:
		if len(t.Args) != 2 {
			return "?"
		}
		left := typeString(t.Args[0])
		if t.Args[0].Name == ast.FuncTypeName {
			left = "(" + left + ")"
		}
		return left + " -> " + typeString(t.Args[1])
	case ast.TwineTypeName:
		parts := make([]string, len(t.Args))
		for i, a := range t.Args {
			parts[i] = typeString(a)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	out := t.Name
	for _, a := range t.Args {
		s := typeString(a)
		if len(a.Args) > 0 || a.Name == ast.FuncTypeName {
			s = "(" + s + ")"
		}
		out += " " + s
	}
	return out
}

// formatFloat prints a Water the way the lexer reads one.
//
// `'f'` and not `'g'`: there is no exponent in Weave's number syntax, so a `'g'`
// that decided on one wrote a literal the language cannot read back —
// `1000000000.0` formatted to `1e+09`, and `weave fmt` broke the file it was
// asked to tidy. `'f'` with -1 digits is still the shortest form that round
// trips, only never in exponent notation.
func formatFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	whole, frac, split := strings.Cut(s, ".")
	whole = groupDigits(whole)
	if !split {
		return whole
	}
	return whole + "." + frac
}

// groupDigits puts an underscore every three digits from the right, once there
// are more than three of them.
//
// The lexer accepts `1_000_000` and throws the underscores away, so a number's
// spelling was the one thing about a file the formatter could not put back.
// Printing them rather than remembering them is what makes every file agree:
// two people who write the same number get the same line, which is the whole
// job. Four digits is where it starts because `1_000` is the number people
// write the underscore in.
func groupDigits(digits string) string {
	if len(digits) <= 4 {
		if len(digits) <= 3 {
			return digits
		}
	}
	var b strings.Builder
	head := len(digits) % 3
	if head == 0 {
		head = 3
	}
	b.WriteString(digits[:head])
	for i := head; i < len(digits); i += 3 {
		b.WriteByte('_')
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

func escapeRune(r rune) string {
	switch r {
	case '\n':
		return "\\n"
	case '\t':
		return "\\t"
	case '\r':
		return "\\r"
	case '\\':
		return "\\\\"
	case '\'':
		return "\\'"
	}
	if r < 32 {
		return fmt.Sprintf("\\%03o", r)
	}
	return string(r)
}
