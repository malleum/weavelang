// Package regex compiles a regular expression into the program the runtime
// runs. It is the whole of the syntax: the C side has no parser at all.
//
// That is deliberate, and it is what makes a regex fit a language with no
// runtime errors. A pattern is written out as a literal — it has to be, because
// the number of capture groups decides the *type* of what a match answers — so
// the compiler already has it in its hand at check time. It parses it there,
// says what is wrong with it there, and hands the runtime a program that cannot
// fail to parse because it was never text by then.
//
// The dialect is the conventional one with the parts that need a second
// implementation left out. There are no flags, no backreferences and no
// lookaround: literals, `.`, `[a-z]` and `[^a-z]`, the escapes `\d \w \s` and
// their negations, `*` `+` `?` and `{n,m}` with a trailing `?` for the lazy
// form, `|`, `(…)` and `(?:…)`, and `^` and `$` for the ends of the text.
package regex

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// The instruction set of the backtracking machine. A program is a flat []int64
// so that it can travel as an ordinary packed Thread of Earths, which is what
// lets a pattern be a value: `bend (snare "(\\d+)") lines` closes over one the
// same way it would close over anything else.
const (
	opChar  = 1 // [op, rune]
	opAny   = 2 // [op]
	opClass = 3 // [op, negated, pairs, lo, hi, lo, hi, …]
	opSplit = 4 // [op, first, second] — try first, then second
	opJmp   = 5 // [op, to]
	opSave  = 6 // [op, slot]
	opMatch = 7 // [op]
	opBol   = 8 // [op] — the start of the text
	opEol   = 9 // [op] — the end of the text

	// The two that stop `(a*)*` spinning. A repetition whose body can match
	// nothing would otherwise re-enter it forever at the same position, so a
	// nullable body records where it started and refuses to go round again
	// without having moved.
	opMark  = 10 // [op, slot]
	opGuard = 11 // [op, slot]

	// A class whose ranges are all ASCII, as a 128-bit set: one test where the
	// ranges took a loop. `\w`, `\d` and `[^,]` are all this kind, and they
	// are what an input-parsing pattern spends its time in.
	opAscii = 12 // [op, negated, bits 0-63, bits 64-127]
)

// Header is how many int64s sit before the first instruction. Slot 0 holds the
// number of capture groups and slot 1 the number of mark slots, both of which
// the runtime needs before it starts.
const Header = 2

// MaxRepeat caps `{n,m}`, which is compiled by writing the body out that many
// times. Without a cap `a{1,1000000}` is a program the compiler builds rather
// than a program it runs.
const MaxRepeat = 1000

// Program is a compiled pattern, and Groups is how many capture groups it has.
type Program struct {
	Code   []int64
	Groups int
}

// Compile parses a pattern and answers the program that matches it.
//
// The error is written for someone reading it beside their pattern: it says
// what was wrong and where, counting in characters from the start of the
// pattern, because a regex is one long token and "somewhere in here" is not
// worth saying.
func Compile(pattern string) (*Program, error) {
	p := &parser{src: []rune(pattern)}
	node, err := p.parseAlt()
	if err != nil {
		return nil, err
	}
	if p.at < len(p.src) {
		// The only way to stop early is a `)` with nothing open.
		return nil, p.errf(p.at, "`)` closes a group that was never opened")
	}

	c := &compiler{}
	c.emit(opSave, 0)
	c.node(node)
	c.emit(opSave, 1)
	c.emit(opMatch)

	code := make([]int64, Header, Header+len(c.code))
	code[0] = int64(p.groups)
	code[1] = int64(c.marks)
	// Every jump target was recorded against the instruction stream, so they
	// all shift by the header together.
	for i, v := range c.code {
		if c.isTarget[i] {
			v += Header
		}
		code = append(code, v)
	}
	return &Program{Code: code, Groups: p.groups}, nil
}

// Groups counts the capture groups in a pattern without compiling it, and
// reports what is wrong with it if anything is. This is what the checker asks,
// because the number of groups is the arity of what a match answers.
func Groups(pattern string) (int, error) {
	prog, err := Compile(pattern)
	if err != nil {
		return 0, err
	}
	return prog.Groups, nil
}

// ------------------------------------------------------------------ syntax

type node interface{ isNode() }

type nLit struct{ r rune }
type nAny struct{}
type nClass struct {
	neg   bool
	pairs []rune // lo, hi, lo, hi, …
}
type nCat struct{ parts []node }
type nAlt struct{ left, right node }
type nRep struct {
	body     node
	min, max int // max < 0 means unbounded
	lazy     bool
}
type nGroup struct {
	body node
	slot int // -1 when it does not capture
}
type nBol struct{}
type nEol struct{}
type nEmpty struct{}

func (nLit) isNode()   {}
func (nAny) isNode()   {}
func (nClass) isNode() {}
func (nCat) isNode()   {}
func (nAlt) isNode()   {}
func (nRep) isNode()   {}
func (nGroup) isNode() {}
func (nBol) isNode()   {}
func (nEol) isNode()   {}
func (nEmpty) isNode() {}

type parser struct {
	src    []rune
	at     int
	groups int
}

func (p *parser) errf(at int, format string, args ...any) error {
	return fmt.Errorf("%s (at character %d of the pattern)",
		fmt.Sprintf(format, args...), at+1)
}

func (p *parser) parseAlt() (node, error) {
	left, err := p.parseCat()
	if err != nil {
		return nil, err
	}
	for p.at < len(p.src) && p.src[p.at] == '|' {
		p.at++
		right, err := p.parseCat()
		if err != nil {
			return nil, err
		}
		left = nAlt{left, right}
	}
	return left, nil
}

func (p *parser) parseCat() (node, error) {
	var parts []node
	for p.at < len(p.src) && p.src[p.at] != '|' && p.src[p.at] != ')' {
		part, err := p.parseRepeat()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return nEmpty{}, nil
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return nCat{parts}, nil
}

func (p *parser) parseRepeat() (node, error) {
	atom, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for p.at < len(p.src) {
		var min, max int
		switch p.src[p.at] {
		case '*':
			min, max = 0, -1
		case '+':
			min, max = 1, -1
		case '?':
			min, max = 0, 1
		case '{':
			n, m, ok, err := p.parseCount()
			if err != nil {
				return nil, err
			}
			if !ok {
				return atom, nil // a `{` that is not a count is a literal
			}
			min, max = n, m
			p.at-- // the loop below steps past the closing brace
		default:
			return atom, nil
		}
		p.at++
		if _, isRep := atom.(nRep); isRep {
			return nil, p.errf(p.at-1, "one repetition on top of another says nothing the inner one did not")
		}
		if _, isEmpty := atom.(nEmpty); isEmpty {
			return nil, p.errf(p.at-1, "there is nothing here to repeat")
		}
		lazy := false
		if p.at < len(p.src) && p.src[p.at] == '?' {
			lazy = true
			p.at++
		}
		atom = nRep{body: atom, min: min, max: max, lazy: lazy}
	}
	return atom, nil
}

// parseCount reads `{n}`, `{n,}` or `{n,m}`. It answers ok=false for a `{` that
// is not one of those, which is then an ordinary character — `{` is common
// enough in the text people match that refusing it would be tiresome.
func (p *parser) parseCount() (min, max int, ok bool, err error) {
	start := p.at
	i := p.at + 1
	readNum := func() (int, bool) {
		n, seen := 0, false
		for i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '9' {
			n = n*10 + int(p.src[i]-'0')
			if n > MaxRepeat {
				n = MaxRepeat + 1
			}
			i++
			seen = true
		}
		return n, seen
	}
	lo, seen := readNum()
	if !seen {
		return 0, 0, false, nil
	}
	hi := lo
	if i < len(p.src) && p.src[i] == ',' {
		i++
		n, seenHi := readNum()
		if seenHi {
			hi = n
		} else {
			hi = -1
		}
	}
	if i >= len(p.src) || p.src[i] != '}' {
		return 0, 0, false, nil
	}
	if lo > MaxRepeat || hi > MaxRepeat {
		return 0, 0, false, p.errf(start,
			"a repetition count above %d is written out in full and would not fit", MaxRepeat)
	}
	if hi >= 0 && hi < lo {
		return 0, 0, false, p.errf(start, "the counts are the wrong way round: `{%d,%d}`", lo, hi)
	}
	p.at = i + 1
	return lo, hi, true, nil
}

func (p *parser) parseAtom() (node, error) {
	if p.at >= len(p.src) {
		return nEmpty{}, nil
	}
	switch r := p.src[p.at]; r {
	case '(':
		p.at++
		slot := -1
		if p.at+1 < len(p.src) && p.src[p.at] == '?' && p.src[p.at+1] == ':' {
			p.at += 2
		} else if p.at < len(p.src) && p.src[p.at] == '?' {
			return nil, p.errf(p.at, "`(?` opens a group with a flag, and there are none; `(?:` is the group that does not capture")
		} else {
			p.groups++
			slot = p.groups
		}
		body, err := p.parseAlt()
		if err != nil {
			return nil, err
		}
		if p.at >= len(p.src) || p.src[p.at] != ')' {
			return nil, p.errf(p.at, "this group is never closed")
		}
		p.at++
		return nGroup{body: body, slot: slot}, nil

	case '.':
		p.at++
		return nAny{}, nil

	case '^':
		p.at++
		return nBol{}, nil

	case '$':
		p.at++
		return nEol{}, nil

	case '[':
		return p.parseClass()

	case '*', '+', '?':
		return nil, p.errf(p.at, "there is nothing before this `%c` to repeat", r)

	case ')':
		return nil, p.errf(p.at, "`)` closes a group that was never opened")

	case '\\':
		return p.parseEscape()

	default:
		p.at++
		return nLit{r}, nil
	}
}

// namedClass is the shorthands, as the ranges they stand for.
var namedClass = map[rune][]rune{
	'd': {'0', '9'},
	'w': {'a', 'z', 'A', 'Z', '0', '9', '_', '_'},
	's': {' ', ' ', '\t', '\t', '\n', '\n', '\r', '\r', '\f', '\f', '\v', '\v'},
}

// escapeChar is the characters an escape stands for, beyond the punctuation
// that stands for itself.
var escapeChar = map[rune]rune{
	'n': '\n', 't': '\t', 'r': '\r', 'f': '\f', 'v': '\v', '0': 0,
}

func (p *parser) parseEscape() (node, error) {
	if p.at+1 >= len(p.src) {
		return nil, p.errf(p.at, "a `\\` at the end of the pattern escapes nothing")
	}
	r := p.src[p.at+1]
	p.at += 2

	lower := r | 0x20
	if pairs, isNamed := namedClass[lower]; isNamed && isLetter(r) {
		return nClass{neg: r != lower, pairs: append([]rune{}, pairs...)}, nil
	}
	if c, ok := escapeChar[r]; ok {
		return nLit{c}, nil
	}
	if isWordRune(r) {
		return nil, p.errf(p.at-2, "`\\%c` is not an escape this dialect knows", r)
	}
	return nLit{r}, nil
}

func isLetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func isWordRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

func (p *parser) parseClass() (node, error) {
	start := p.at
	p.at++ // the `[`
	out := nClass{}
	if p.at < len(p.src) && p.src[p.at] == '^' {
		out.neg = true
		p.at++
	}
	// A `]` first is the character itself, which is the usual courtesy.
	if p.at < len(p.src) && p.src[p.at] == ']' {
		out.pairs = append(out.pairs, ']', ']')
		p.at++
	}
	for {
		if p.at >= len(p.src) {
			return nil, p.errf(start, "this `[` is never closed")
		}
		if p.src[p.at] == ']' {
			p.at++
			break
		}
		lo, named, err := p.classItem()
		if err != nil {
			return nil, err
		}
		if named != nil {
			out.pairs = append(out.pairs, named...)
			continue
		}
		// A `-` that is not last opens a range.
		if p.at+1 < len(p.src) && p.src[p.at] == '-' && p.src[p.at+1] != ']' {
			p.at++
			hi, hiNamed, err := p.classItem()
			if err != nil {
				return nil, err
			}
			if hiNamed != nil {
				return nil, p.errf(p.at, "a range cannot end at `\\d`, `\\w` or `\\s`")
			}
			if hi < lo {
				return nil, p.errf(p.at, "this range runs backwards: `%c-%c`", lo, hi)
			}
			out.pairs = append(out.pairs, lo, hi)
			continue
		}
		out.pairs = append(out.pairs, lo, lo)
	}
	if len(out.pairs) == 0 {
		return nil, p.errf(start, "an empty `[]` matches nothing at all")
	}
	return out, nil
}

// classItem reads one member of a class: a character, an escape, or one of the
// named shorthands, which answers its ranges instead.
func (p *parser) classItem() (rune, []rune, error) {
	r := p.src[p.at]
	if r != '\\' {
		p.at++
		return r, nil, nil
	}
	if p.at+1 >= len(p.src) {
		return 0, nil, p.errf(p.at, "a `\\` at the end of the pattern escapes nothing")
	}
	e := p.src[p.at+1]
	p.at += 2
	if pairs, isNamed := namedClass[e|0x20]; isNamed {
		if e != (e | 0x20) {
			return 0, nil, p.errf(p.at-2,
				"`\\%c` inside `[…]` would negate only part of the class; put it outside, or write the range out", e)
		}
		return 0, append([]rune{}, pairs...), nil
	}
	if c, ok := escapeChar[e]; ok {
		return c, nil, nil
	}
	if isWordRune(e) {
		return 0, nil, p.errf(p.at-2, "`\\%c` is not an escape this dialect knows", e)
	}
	return e, nil, nil
}

// --------------------------------------------------------------- compiling

type compiler struct {
	code     []int64
	isTarget []bool // which words hold an instruction index rather than a value
	marks    int
}

func (c *compiler) emit(words ...int64) int {
	at := len(c.code)
	for _, w := range words {
		c.code = append(c.code, w)
		c.isTarget = append(c.isTarget, false)
	}
	return at
}

// hole reserves a word that will hold a jump target once it is known.
func (c *compiler) hole() int {
	at := len(c.code)
	c.code = append(c.code, 0)
	c.isTarget = append(c.isTarget, true)
	return at
}

func (c *compiler) patch(at, to int) { c.code[at] = int64(to) }

func (c *compiler) node(n node) {
	switch n := n.(type) {
	case nEmpty:
	case nBol:
		c.emit(opBol)
	case nEol:
		c.emit(opEol)
	case nLit:
		c.emit(opChar, int64(n.r))
	case nAny:
		c.emit(opAny)
	case nClass:
		if ascii := asciiSet(n.pairs); ascii != nil {
			words := []int64{opAscii, 0, int64(ascii[0]), int64(ascii[1])}
			if n.neg {
				words[1] = 1
			}
			c.emit(words...)
			return
		}
		words := []int64{opClass, 0, int64(len(n.pairs) / 2)}
		if n.neg {
			words[1] = 1
		}
		for _, r := range n.pairs {
			words = append(words, int64(r))
		}
		c.emit(words...)
	case nCat:
		for _, part := range n.parts {
			c.node(part)
		}
	case nGroup:
		if n.slot < 0 {
			c.node(n.body)
			return
		}
		c.emit(opSave, int64(2*n.slot))
		c.node(n.body)
		c.emit(opSave, int64(2*n.slot+1))
	case nAlt:
		c.emit(opSplit)
		first, second := c.hole(), c.hole()
		c.patch(first, len(c.code))
		c.node(n.left)
		c.emit(opJmp)
		out := c.hole()
		c.patch(second, len(c.code))
		c.node(n.right)
		c.patch(out, len(c.code))
	case nRep:
		c.repeat(n)
	}
}

// repeat writes `{min,max}` out as min copies followed by the optional tail,
// which is what keeps the machine's own instruction set down to a split and a
// jump. `*` and `+` are the unbounded cases of it.
func (c *compiler) repeat(n nRep) {
	for i := 0; i < n.min; i++ {
		c.node(n.body)
	}
	switch {
	case n.max < 0:
		c.star(n.body, n.lazy)
	default:
		// `{n,m}` is m-n copies of "this one, or stop here".
		var outs []int
		for i := n.min; i < n.max; i++ {
			c.emit(opSplit)
			first, second := c.hole(), c.hole()
			if n.lazy {
				first, second = second, first
			}
			c.patch(first, len(c.code))
			outs = append(outs, second)
			c.node(n.body)
		}
		for _, at := range outs {
			c.patch(at, len(c.code))
		}
	}
}

// asciiSet answers the ranges as a 128-bit set when every one of them lies in
// ASCII, and nil when any reaches past it.
func asciiSet(pairs []rune) *[2]uint64 {
	var set [2]uint64
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] >= 0x80 {
			return nil
		}
		for r := pairs[i]; r <= pairs[i+1]; r++ {
			set[r/64] |= 1 << (r % 64)
		}
	}
	return &set
}

// star is the unbounded tail. A body that can match nothing gets a mark and a
// guard around it, so the loop cannot go round again without having moved —
// which is the difference between `(a*)*` finishing and `(a*)*` not.
func (c *compiler) star(body node, lazy bool) {
	needsGuard := nullable(body)
	slot := 0
	if needsGuard {
		slot = c.marks
		c.marks++
	}

	top := len(c.code)
	c.emit(opSplit)
	first, second := c.hole(), c.hole()
	if lazy {
		first, second = second, first
	}
	c.patch(first, len(c.code))
	if needsGuard {
		c.emit(opMark, int64(slot))
	}
	c.node(body)
	if needsGuard {
		c.emit(opGuard, int64(slot))
	}
	c.emit(opJmp)
	c.patch(c.hole(), top)
	c.patch(second, len(c.code))
}

// nullable reports whether a node can match no characters at all.
func nullable(n node) bool {
	switch n := n.(type) {
	case nEmpty, nBol, nEol:
		return true
	case nLit, nAny, nClass:
		return false
	case nCat:
		for _, part := range n.parts {
			if !nullable(part) {
				return false
			}
		}
		return true
	case nAlt:
		return nullable(n.left) || nullable(n.right)
	case nGroup:
		return nullable(n.body)
	case nRep:
		return n.min == 0 || nullable(n.body)
	}
	return true
}

// GoString renders a program as the C initialiser the generated code carries.
func (p *Program) GoString() string {
	var sb strings.Builder
	for i, w := range p.Code {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "%d", w)
	}
	return sb.String()
}

// RuneCount is how long a pattern is in characters, which is what the error
// positions count in.
func RuneCount(s string) int { return utf8.RuneCountInString(s) }
