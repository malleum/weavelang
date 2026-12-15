package format

import (
	"sort"
	"strings"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/token"
)

// Comments are not in the tree, so where each one goes is decided by line. The
// rule that keeps that from depending on the margin is about *units*: a stage
// of a pipeline, an argument of a call, an element of a literal, an arm, a
// body. A unit is printed either on one line or broken into smaller units, and
// which of the two the margin chooses — and `|` is shorter than `through`, so
// the two styles can choose differently — must not move a comment.
//
//   - A comment on the last line of a unit goes at the end of the last line
//     printed for it.
//   - A comment on any earlier line of a unit is *inside* it, and keeps the unit
//     broken whatever the margin says, so the comment stays at the end of the
//     smaller unit it was written beside. A unit with nowhere to break — a
//     name, a lambda written in one piece — puts such a comment on the line
//     above it instead.
//   - A comment on a line a later unit also starts on is left for that unit:
//     `xs | sift p  # why` is about the `sift`, not about `xs`.
//
// Every rule is the same whichever way the margin went, which is what makes
// formatting twice, or tersely and back, come out the same.

// lineSpan is the first and last source line of a unit.
type lineSpan struct{ from, to int }

// spanOf is the lines a unit made of these expressions and positions covers.
// The tree records where each piece starts, not where it ends, so the end is
// the last piece's line carried forward over the closing brackets the unit
// itself opened: a literal whose `]` was written on a line of its own ends on
// that line.
func (p *printer) spanOf(nodes []ast.Node, extra ...token.Pos) lineSpan {
	var lo, hi token.Pos
	see := func(pos token.Pos) {
		if pos.Line <= 0 {
			return
		}
		if lo.Line == 0 || before(pos, lo) {
			lo = pos
		}
		if hi.Line == 0 || before(hi, pos) {
			hi = pos
		}
	}
	for _, pos := range extra {
		see(pos)
	}
	for _, n := range nodes {
		switch n := n.(type) {
		case ast.Expr:
			walkPositions(n, see)
		case ast.Pattern:
			walkPatternPositions(n, see)
		}
	}
	if lo.Line == 0 {
		return lineSpan{}
	}
	// The brackets opened between the first and the last piece and not yet
	// closed are closed by the tokens that follow the last piece.
	first := sort.Search(len(p.toks), func(i int) bool { return !before(p.toks[i].Pos, lo) })
	last := sort.Search(len(p.toks), func(i int) bool { return before(hi, p.toks[i].Pos) }) - 1
	open := 0
	for i := first; i <= last && i < len(p.toks); i++ {
		open += bracketDelta(p.toks[i].Kind)
	}
	end := hi.Line
	for i := last + 1; open > 0 && i < len(p.toks); i++ {
		switch k := p.toks[i].Kind; {
		case k == token.Newline || k == token.Indent || k == token.Dedent:
			continue
		case bracketDelta(k) < 0:
			open--
			end = p.toks[i].Pos.Line
			continue
		}
		break
	}
	return lineSpan{lo.Line, end}
}

func (p *printer) spanOfExpr(e ast.Expr) lineSpan { return p.spanOf([]ast.Node{e}) }

func (p *printer) spanOfExprs(es []ast.Expr, extra ...token.Pos) lineSpan {
	nodes := make([]ast.Node, len(es))
	for i, e := range es {
		nodes[i] = e
	}
	return p.spanOf(nodes, extra...)
}

func before(a, b token.Pos) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

func bracketDelta(k token.Kind) int {
	switch k {
	case token.LParen, token.LBracket, token.LBrace:
		return 1
	case token.RParen, token.RBracket, token.RBrace:
		return -1
	}
	return 0
}

// between reports whether a comment not yet printed sits on a line from `from`
// up to, but not including, `to`.
func (p *printer) between(from, to int) bool {
	for _, c := range p.comments[p.used:] {
		if c.Pos.Line >= to {
			break
		}
		if c.Pos.Line >= from {
			return true
		}
	}
	return false
}

// A unit broken for the sake of its comments starts with a first line — the
// head of a pipeline, a call's function, `(ward subject`, `(x gives` — and a
// comment written before that first line ends goes above the whole unit
// whether it is broken or not. Only a comment from there to the end stays
// inside, so only such a comment breaks it: breaking for one that went above
// anyway would come back joined up the next time round.

// firstLine is the source line the first printed line of e ends on when e is
// broken around its comments, or 0 when e has nowhere to break.
func (p *printer) firstLine(e ast.Expr) int {
	if stages := p.pipeline(e); len(stages) >= 2 {
		return stages[0].span.to
	}
	switch e := e.(type) {
	case *ast.App:
		if e.Via == "" && len(e.Args) > 0 {
			return p.spanOfExpr(e.Fn).to
		}
	case *ast.Lambda:
		if isHoleLambda(e) || p.holeSpelling(e) != "" {
			if bracketSeam(e.Body) {
				return p.firstLine(e.Body)
			}
			return 0
		}
		return p.spanOfExpr(e).from
	case *ast.ThreadLit:
		if len(e.Elems) > 1 {
			if allAtoms(e.Elems) {
				// A paragraph of atoms ends a row wherever a comment was
				// written, so every comment from the first element on stays.
				return p.spanOfExpr(e.Elems[0]).from
			}
			return p.elemFirst(e.Elems[0])
		}
	case *ast.TwineLit:
		return p.elemFirst(e.Elems[0])
	case *ast.Ward:
		return max(e.P.Line, p.spanOfExpr(e.Subject).to)
	}
	return 0
}

// elemFirst is firstLine for a literal whose first line is its first element.
func (p *printer) elemFirst(el ast.Expr) int {
	s := p.spanOfExpr(el)
	if p.forced(el, s) {
		return p.firstLine(el)
	}
	return s.to
}

// bracketSeam reports whether emitBracketed can break e.
func bracketSeam(e ast.Expr) bool {
	if isPipeline(e) {
		return true
	}
	switch e := e.(type) {
	case *ast.App:
		return e.Via == "" && len(e.Args) > 0
	case *ast.TwineLit, *ast.Ward:
		return true
	}
	return false
}

// forced reports whether e, written over s, has to be broken to keep a comment
// where it was written.
func (p *printer) forced(e ast.Expr, s lineSpan) bool {
	first := p.firstLine(e)
	return first > 0 && p.between(first, s.to)
}

// settle decides a unit: it reports whether the unit is forced, and when it is
// not, puts every comment inside it above it now, so that whether the margin
// then breaks it cannot move them.
func (p *printer) settle(forced bool, s lineSpan) bool {
	if !forced {
		p.flushBefore(s.to)
	}
	return forced
}

// unitLine prints a unit on one line: whatever comments come before its last
// line go above it, and the one at the end of its last line goes after it.
func (p *printer) unitLine(text string, s lineSpan) {
	p.flushBefore(s.to)
	p.line(text)
	p.attach(s.to)
}

// attach puts the comment written at the end of a source line at the end of
// the last line printed, unless a later unit starting on that line has the
// better claim to it. A line can only hold one comment, so if the last line
// already ends in one this goes on the line below.
func (p *printer) attach(line int) {
	if line <= 0 || line == p.leave {
		return
	}
	text := p.trailingOn(line)
	if text == "" {
		return
	}
	if p.commented {
		p.line(strings.TrimLeft(text, " "))
		p.commented = false
		return
	}
	out := strings.TrimSuffix(p.sb.String(), "\n")
	p.sb.Reset()
	p.sb.WriteString(out + text + "\n")
	p.commented = true
}

// leaving runs emit with comments on line `next` left for the unit that starts
// there, when there is one; the last unit of a run keeps whatever its parent
// left.
func (p *printer) leaving(next int, emit func()) {
	if next <= 0 {
		emit()
		return
	}
	save := p.leave
	p.leave = next
	emit()
	p.leave = save
}

// walkPositions visits where every piece of an expression starts.
func walkPositions(e ast.Expr, see func(token.Pos)) {
	if e == nil {
		return
	}
	see(e.Pos())
	switch e := e.(type) {
	case *ast.App:
		walkPositions(e.Fn, see)
		for _, a := range e.Args {
			walkPositions(a, see)
		}
	case *ast.Lambda:
		for _, pat := range e.Params {
			walkPatternPositions(pat, see)
		}
		walkPositions(e.Body, see)
	case *ast.ThreadLit:
		for _, el := range e.Elems {
			walkPositions(el, see)
		}
	case *ast.TwineLit:
		for _, el := range e.Elems {
			walkPositions(el, see)
		}
	case *ast.NamedArg:
		see(e.NameP)
		walkPositions(e.Value, see)
	case *ast.WebLit:
		for _, pair := range e.Pairs {
			walkPositions(pair.Key, see)
			walkPositions(pair.Val, see)
		}
	case *ast.Let:
		for _, b := range e.Binds {
			see(b.NamePos)
			if b.Pat != nil {
				walkPatternPositions(b.Pat, see)
			}
			for _, pat := range b.Params {
				walkPatternPositions(pat, see)
			}
			walkPositions(b.Value, see)
		}
		walkPositions(e.Body, see)
	case *ast.Ward:
		walkPositions(e.Subject, see)
		for _, arm := range e.Arms {
			see(arm.P)
			walkPatternPositions(arm.Pat, see)
			walkPositions(arm.Guard, see)
			walkPositions(arm.Body, see)
		}
	}
}

func walkPatternPositions(pat ast.Pattern, see func(token.Pos)) {
	if pat == nil {
		return
	}
	see(pat.Pos())
	switch pat := pat.(type) {
	case *ast.PCtor:
		for _, a := range pat.Args {
			walkPatternPositions(a, see)
		}
	case *ast.PTwine:
		for _, el := range pat.Elems {
			walkPatternPositions(el, see)
		}
	case *ast.PNamed:
		walkPatternPositions(pat.Pat, see)
	case *ast.PThread:
		for _, el := range pat.Elems {
			walkPatternPositions(el, see)
		}
		walkPatternPositions(pat.Rest, see)
	}
}

// attachHead gives the line a head was written on — `name is`, `(x gives` —
// its comment, when what follows the head started on a later line.
func (p *printer) attachHead(at, next int) {
	if at > 0 && at < next {
		p.attach(at)
	}
}

// closing widens the span of a unit whose last line also carries the closing
// brackets of the units round it, out to the line those were written on: a
// comment after a `)` on a line of its own ends up after the same `)`, which is
// now at the end of this unit's line.
func (p *printer) closing(s lineSpan, close string) lineSpan {
	if close != "" && p.ends > s.to {
		s.to = p.ends
	}
	return s
}

// passing runs emit for the part of a unit that prints its closing brackets.
func (p *printer) passing(s lineSpan, emit func()) {
	save := p.ends
	p.ends = s.to
	emit()
	p.ends = save
}

// forcedBody is forced for an expression that may print as a block, which a
// ward or a binding does where a body goes.
func (p *printer) forcedBody(e ast.Expr, s lineSpan) bool {
	if l, ok := e.(*ast.Let); ok && !isPipeline(l) && len(l.Binds) > 0 {
		return p.between(l.Binds[0].NamePos.Line, s.to)
	}
	return p.forced(e, s)
}
