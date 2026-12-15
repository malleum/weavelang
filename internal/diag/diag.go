// Package diag collects and renders compiler diagnostics with source context.
package diag

import (
	"fmt"
	"sort"
	"strings"

	"github.com/malleum/weave/internal/style"
	"github.com/malleum/weave/internal/token"
)

// Diagnostic is a single compiler error, optionally carrying a hint that
// suggests a fix.
type Diagnostic struct {
	Pos  token.Pos
	Msg  string
	Hint string
	// Soft marks a diagnostic the compiler could proceed past. There is
	// exactly one kind: a definition that does not cover every case, which
	// compiles to a runtime trap on the missing one. It is an error in a
	// program, because a program that runs at all should run to the end. In
	// the REPL it is not, because a definition being written a clause at a
	// time is incomplete in between, and refusing it makes the REPL unusable
	// for the thing it is for.
	Soft bool
	// Warning marks something worth saying that is not wrong: the program
	// compiles and runs exactly as written. A warning never makes the bag
	// non-empty, so nothing stops for one; it is rendered as a warning, and
	// the language server shows it as one.
	Warning bool
}

func (d Diagnostic) Error() string { return fmt.Sprintf("%s: %s", d.Pos, d.Msg) }

// Bag accumulates diagnostics for one source file. The zero value is not
// usable; construct one with New.
type Bag struct {
	File  string
	lines []string
	diags []Diagnostic
	// Lenient makes soft diagnostics advisory: they are still recorded and
	// still rendered, but they no longer make the bag non-empty, so the
	// compilation proceeds. The REPL sets it; nothing else does.
	Lenient bool
}

// New returns a Bag that renders diagnostics against src, reported as file.
func New(file, src string) *Bag {
	return &Bag{File: file, lines: strings.Split(src, "\n")}
}

// Line is the text of source line n, counted from one, or "" past the end.
func (b *Bag) Line(n int) string {
	l, _ := b.line(n)
	return l
}

// Add records a diagnostic at pos.
func (b *Bag) Add(pos token.Pos, format string, args ...any) {
	b.add(Diagnostic{Pos: pos, Msg: fmt.Sprintf(format, args...)})
}

// AddHint records a diagnostic at pos along with a suggested fix.
func (b *Bag) AddHint(pos token.Pos, hint, format string, args ...any) {
	b.add(Diagnostic{Pos: pos, Msg: fmt.Sprintf(format, args...), Hint: hint})
}

// AddSoft records a diagnostic the compiler could proceed past. See
// Diagnostic.Soft.
func (b *Bag) AddSoft(pos token.Pos, hint, format string, args ...any) {
	b.add(Diagnostic{
		Pos: pos, Msg: fmt.Sprintf(format, args...), Hint: hint, Soft: true,
	})
}

// AddWarning records something the author probably wants to know that does
// not stop the compilation. See Diagnostic.Warning.
func (b *Bag) AddWarning(pos token.Pos, hint, format string, args ...any) {
	b.add(Diagnostic{
		Pos: pos, Msg: fmt.Sprintf(format, args...), Hint: hint, Warning: true,
	})
}

// add records a diagnostic, unless the same thing has already been said at the
// same place. One mistake reported twice is never more useful than once, and a
// desugaring that expands one line into several — a definition that takes its
// value apart becomes a projection per name — would otherwise say the same
// thing once per name.
func (b *Bag) add(d Diagnostic) {
	for _, seen := range b.diags {
		if seen.Pos == d.Pos && seen.Msg == d.Msg {
			return
		}
	}
	b.diags = append(b.diags, d)
}

// Empty reports whether nothing has been recorded that should stop the
// compilation.
func (b *Bag) Empty() bool { return b.Len() == 0 }

// Len returns the number of recorded diagnostics that should stop the
// compilation.
func (b *Bag) Len() int {
	n := 0
	for _, d := range b.diags {
		if d.Warning {
			continue
		}
		if !d.Soft || !b.Lenient {
			n++
		}
	}
	return n
}

// Mark answers how many diagnostics have been recorded, for Rollback.
func (b *Bag) Mark() int { return len(b.diags) }

// Since is what was added after mark, in the order it was added.
func (b *Bag) Since(mark int) []Diagnostic {
	if mark >= len(b.diags) {
		return nil
	}
	return b.diags[mark:]
}

// Rollback forgets every diagnostic recorded since mark. The parser uses it to
// replace a cascade it has recognised with the one message that explains it.
func (b *Bag) Rollback(mark int) {
	if mark < len(b.diags) {
		b.diags = b.diags[:mark]
	}
}

// Warnings returns the recorded warnings in source order.
func (b *Bag) Warnings() []Diagnostic {
	var out []Diagnostic
	for _, d := range b.All() {
		if d.Warning {
			out = append(out, d)
		}
	}
	return out
}

// Notes returns the soft diagnostics, which are only separated out when the
// bag is lenient — otherwise they are ordinary errors and appear in All.
func (b *Bag) Notes() []Diagnostic {
	if !b.Lenient {
		return nil
	}
	var out []Diagnostic
	for _, d := range b.All() {
		if d.Soft {
			out = append(out, d)
		}
	}
	return out
}

// All returns the recorded diagnostics in source order.
func (b *Bag) All() []Diagnostic {
	sort.SliceStable(b.diags, func(i, j int) bool {
		a, c := b.diags[i].Pos, b.diags[j].Pos
		if a.Line != c.Line {
			return a.Line < c.Line
		}
		return a.Col < c.Col
	})
	return b.diags
}

// Err returns an error summarising the bag, or nil if it is empty.
func (b *Bag) Err() error {
	if b.Empty() {
		return nil
	}
	return fmt.Errorf("%s", b.String())
}

// String renders every diagnostic with a source excerpt and caret, in the
// shape:
//
//	file.weave:3:5: cannot find `foo`
//	  3 | bar is foo 1
//	    |        ^
//	  hint: did you mean `food`?
//
// It never colours, so a diagnostic embedded in a test or a log stays
// readable. Rendered goes through a style.
func (b *Bag) String() string { return b.Rendered(style.Plain()) }

// Only renders, plainly and in source order, the diagnostics keep accepts.
func (b *Bag) Only(keep func(Diagnostic) bool) string {
	var ds []Diagnostic
	for _, d := range b.All() {
		if keep(d) {
			ds = append(ds, d)
		}
	}
	return b.render(style.Plain(), ds)
}

// Rendered is String with colour: the location bold, the message plain, the
// caret red under the offending column, and the hint dim. Nothing else, since
// a diagnostic is read in a hurry.
func (b *Bag) Rendered(st *style.Style) string { return b.render(st, b.All()) }

// Errors returns the recorded diagnostics that are not warnings, in source
// order.
func (b *Bag) Errors() []Diagnostic {
	var out []Diagnostic
	for _, d := range b.All() {
		if !d.Warning {
			out = append(out, d)
		}
	}
	return out
}

// RenderedErrors renders everything but the warnings.
func (b *Bag) RenderedErrors(st *style.Style) string { return b.render(st, b.Errors()) }

// RenderedWarnings renders only the warnings, for a compilation that went on
// to succeed and so has nothing else to say.
func (b *Bag) RenderedWarnings(st *style.Style) string { return b.render(st, b.Warnings()) }

func (b *Bag) render(st *style.Style, ds []Diagnostic) string {
	var sb strings.Builder
	for i, d := range ds {
		if i > 0 {
			sb.WriteByte('\n')
		}
		msg := d.Msg
		if d.Warning {
			msg = st.Yellow("warning:") + " " + msg
		}
		fmt.Fprintf(&sb, "%s %s\n",
			st.Bold(fmt.Sprintf("%s:%s:", b.File, d.Pos)), msg)
		if line, ok := b.line(d.Pos.Line); ok {
			num := fmt.Sprintf("%d", d.Pos.Line)
			gutter := strings.Repeat(" ", len(num))
			fmt.Fprintf(&sb, " %s %s\n", st.Dim(num+" |"), line)
			caret := st.Red("^")
			if d.Warning {
				caret = st.Yellow("^")
			}
			fmt.Fprintf(&sb, " %s %s%s\n", st.Dim(gutter+" |"),
				caretPad(line, d.Pos.Col), caret)
		}
		if d.Hint != "" {
			fmt.Fprintf(&sb, " %s %s\n", st.Yellow("hint:"), st.Dim(d.Hint))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

func (b *Bag) line(n int) (string, bool) {
	if n < 1 || n > len(b.lines) {
		return "", false
	}
	return strings.TrimRight(b.lines[n-1], "\r"), true
}

// caretPad builds the run of whitespace that places a caret under column col,
// preserving tabs so the caret stays aligned in the reader's terminal.
func caretPad(line string, col int) string {
	var sb strings.Builder
	for i := 0; i < col-1 && i < len(line); i++ {
		if line[i] == '\t' {
			sb.WriteByte('\t')
		} else {
			sb.WriteByte(' ')
		}
	}
	for i := len(line); i < col-1; i++ {
		sb.WriteByte(' ')
	}
	return sb.String()
}

// PerTurn reports whether a `-why` explanation is about a copy made on every
// turn of a loop, rather than once per call. The two kinds are told apart by
// how the code generator words them, which is the one place both are written.
func PerTurn(msg string) bool {
	return strings.Contains(msg, "every turn") || strings.Contains(msg, "every step")
}
