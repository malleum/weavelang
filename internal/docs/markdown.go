package docs

// A Markdown renderer for the documents the site is made of: the tutorial,
// the walkthroughs, the specification and the guides.
//
// It reads the Markdown those documents are written in, not all of
// CommonMark: ATX headings, paragraphs, bullet and numbered lists (nested by
// indentation), pipe tables, block quotes, rules, fenced code, and the inline
// forms `code`, **strong**, *emphasis* and [links](url). Everything else is
// text. A dependency would read more, and the compiler has none; a test
// renders every document the site serves and fails on anything left
// unrendered that should not be.
//
// Fenced Weave is where the page differs from a Markdown viewer. A ```weave
// block becomes a live example: the plain fence after it is what it prints,
// an ```input fence before it is what it reads, and the page's script turns
// the three into an editor that runs. A ```weave-part block is an
// illustration — highlighted, never run.

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// Heading is one heading of a rendered document, for a page's outline.
type Heading struct {
	Level int
	Text  string // plain text
	ID    string
}

// Rendered is a document turned into HTML.
type Rendered struct {
	HTML     string
	Headings []Heading
	// Examples counts the live examples in it.
	Examples int
}

// LinkMap turns a link written in a document into one the site serves. A link
// it does not know is left alone.
type LinkMap func(href string) string

// Markdown renders a document.
func Markdown(src string, links LinkMap) Rendered {
	r := &mdRenderer{links: links, ids: map[string]int{}}
	r.blocks(strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n"))
	return Rendered{HTML: r.out.String(), Headings: r.heads, Examples: r.examples}
}

type mdRenderer struct {
	out      strings.Builder
	links    LinkMap
	heads    []Heading
	ids      map[string]int
	examples int
	// input is an ```input fence waiting for the ```weave block it belongs to.
	input    string
	hasInput bool
}

var (
	reHeading = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	reBullet  = regexp.MustCompile(`^(\s*)([-*+])\s+(.*)$`)
	reOrdered = regexp.MustCompile(`^(\s*)(\d+)[.)]\s+(.*)$`)
	reRule    = regexp.MustCompile(`^\s{0,3}([-*_])(\s*[-*_]){2,}\s*$`)
	reFence   = regexp.MustCompile("^(\\s*)(```+|~~~+)\\s*([A-Za-z0-9_-]*)\\s*$")
	reTableSp = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
)

func isBlank(l string) bool { return strings.TrimSpace(l) == "" }

// blocks renders a run of lines at one level.
func (r *mdRenderer) blocks(lines []string) {
	for i := 0; i < len(lines); {
		l := lines[i]
		switch {
		case isBlank(l):
			i++

		case reFence.MatchString(l):
			i = r.fence(lines, i)

		case reHeading.MatchString(l):
			m := reHeading.FindStringSubmatch(l)
			r.heading(len(m[1]), m[2])
			i++

		case reRule.MatchString(l):
			r.out.WriteString("<hr>\n")
			i++

		case strings.HasPrefix(strings.TrimSpace(l), ">"):
			var quoted []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				q := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				quoted = append(quoted, strings.TrimPrefix(q, " "))
				i++
			}
			r.out.WriteString("<blockquote>\n")
			r.blocks(quoted)
			r.out.WriteString("</blockquote>\n")

		case strings.Contains(l, "|") && i+1 < len(lines) && reTableSp.MatchString(lines[i+1]) && strings.Contains(lines[i+1], "-"):
			i = r.table(lines, i)

		case reBullet.MatchString(l) || reOrdered.MatchString(l):
			i = r.list(lines, i)

		default:
			i = r.paragraph(lines, i)
		}
	}
}

func (r *mdRenderer) heading(level int, text string) {
	plain := stripInline(text)
	id := slug(plain)
	if n := r.ids[id]; n > 0 {
		r.ids[id] = n + 1
		id = fmt.Sprintf("%s-%d", id, n)
	} else {
		r.ids[id] = 1
	}
	r.heads = append(r.heads, Heading{Level: level, Text: plain, ID: id})
	fmt.Fprintf(&r.out, "<h%d id=\"%s\"><a class=\"anchor\" href=\"#%s\">#</a>%s</h%d>\n",
		level, id, id, r.inline(text), level)
}

// paragraph gathers lines until a blank line or the start of another block.
func (r *mdRenderer) paragraph(lines []string, i int) int {
	var text []string
	for i < len(lines) {
		l := lines[i]
		if isBlank(l) || reFence.MatchString(l) || reHeading.MatchString(l) ||
			strings.HasPrefix(strings.TrimSpace(l), ">") ||
			(len(text) > 0 && (reBullet.MatchString(l) || reOrdered.MatchString(l))) {
			break
		}
		if len(text) > 0 && reRule.MatchString(l) {
			break
		}
		text = append(text, strings.TrimSpace(l))
		i++
	}
	r.out.WriteString("<p>")
	r.out.WriteString(r.inline(strings.Join(text, "\n")))
	r.out.WriteString("</p>\n")
	return i
}

// fence renders fenced code. A ```weave block takes the plain fence after it
// as its output and a waiting ```input as what it reads.
func (r *mdRenderer) fence(lines []string, i int) int {
	m := reFence.FindStringSubmatch(lines[i])
	indent, marker, lang := len(m[1]), m[2], m[3]
	body, next := fenceBody(lines, i, indent, marker)

	switch lang {
	case "input":
		// An input file ends with a newline, and a program reading it may
		// count on that; the fence does not show one.
		r.input, r.hasInput = body+"\n", true
		return next

	case "weave":
		want, hasWant := "", false
		j := next
		for j < len(lines) && j <= next+3 && isBlank(lines[j]) {
			j++
		}
		if j < len(lines) {
			if mm := reFence.FindStringSubmatch(lines[j]); mm != nil && mm[3] == "" {
				want, j = fenceBody(lines, j, len(mm[1]), mm[2])
				hasWant = true
				next = j
			}
		}
		r.examples++
		fmt.Fprintf(&r.out, `<div class="live"`)
		if hasWant {
			fmt.Fprintf(&r.out, ` data-expect="%s"`, html.EscapeString(want))
		}
		if r.hasInput {
			fmt.Fprintf(&r.out, ` data-input="%s"`, html.EscapeString(r.input))
		}
		fmt.Fprintf(&r.out, `><pre class="src lang-weave"><code>%s</code></pre>`, html.EscapeString(body))
		if hasWant {
			fmt.Fprintf(&r.out, `<pre class="expect"><code>%s</code></pre>`, html.EscapeString(want))
		}
		r.out.WriteString("</div>\n")
		r.input, r.hasInput = "", false
		return next

	case "weave-part":
		fmt.Fprintf(&r.out, "<pre class=\"src lang-weave part\"><code>%s</code></pre>\n", html.EscapeString(body))
		return next
	}

	class := "plain"
	if lang != "" {
		class = "lang-" + lang
	}
	fmt.Fprintf(&r.out, "<pre class=\"%s\"><code>%s</code></pre>\n", class, html.EscapeString(body))
	return next
}

// fenceBody is the text inside a fence that opens on line i, with the fence's
// own indentation taken off, and the line after the closing fence.
func fenceBody(lines []string, i, indent int, marker string) (string, int) {
	var body []string
	j := i + 1
	for ; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if strings.HasPrefix(t, marker) && strings.Trim(t, marker[:1]) == "" {
			j++
			break
		}
		l := lines[j]
		for k := 0; k < indent && strings.HasPrefix(l, " "); k++ {
			l = l[1:]
		}
		body = append(body, l)
	}
	return strings.Join(body, "\n"), j
}

func (r *mdRenderer) table(lines []string, i int) int {
	head := splitRow(lines[i])
	aligns := splitRow(lines[i+1])
	align := make([]string, len(aligns))
	for k, a := range aligns {
		a = strings.TrimSpace(a)
		switch {
		case strings.HasPrefix(a, ":") && strings.HasSuffix(a, ":"):
			align[k] = "center"
		case strings.HasSuffix(a, ":"):
			align[k] = "right"
		}
	}
	cell := func(tag string, k int, text string) {
		style := ""
		if k < len(align) && align[k] != "" {
			style = fmt.Sprintf(` style="text-align:%s"`, align[k])
		}
		fmt.Fprintf(&r.out, "<%s%s>%s</%s>", tag, style, r.inline(strings.TrimSpace(text)), tag)
	}
	r.out.WriteString("<div class=\"table\"><table>\n<thead><tr>")
	for k, h := range head {
		cell("th", k, h)
	}
	r.out.WriteString("</tr></thead>\n<tbody>\n")
	i += 2
	for i < len(lines) && strings.Contains(lines[i], "|") && !isBlank(lines[i]) {
		r.out.WriteString("<tr>")
		for k, c := range splitRow(lines[i]) {
			cell("td", k, c)
		}
		r.out.WriteString("</tr>\n")
		i++
	}
	r.out.WriteString("</tbody></table></div>\n")
	return i
}

// splitRow splits a table row on the pipes that are not inside a code span
// and not escaped.
func splitRow(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimPrefix(l, "|")
	if strings.HasSuffix(l, "|") && !strings.HasSuffix(l, "\\|") {
		l = l[:len(l)-1]
	}
	var cells []string
	var cur strings.Builder
	inCode := false
	for k := 0; k < len(l); k++ {
		c := l[k]
		switch {
		case c == '\\' && k+1 < len(l) && l[k+1] == '|':
			cur.WriteByte('|')
			k++
		case c == '`':
			inCode = !inCode
			cur.WriteByte(c)
		case c == '|' && !inCode:
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(cells, cur.String())
}

// list renders a list and everything nested in it. An item runs until a line
// that is indented no further than its marker starts something else.
func (r *mdRenderer) list(lines []string, i int) int {
	first := lines[i]
	ordered := reOrdered.MatchString(first) && !reBullet.MatchString(first)
	base := leading(first)
	tag := "ul"
	if ordered {
		tag = "ol"
		if m := reOrdered.FindStringSubmatch(first); m[2] != "1" {
			fmt.Fprintf(&r.out, "<ol start=\"%s\">\n", m[2])
		} else {
			r.out.WriteString("<ol>\n")
		}
	} else {
		r.out.WriteString("<ul>\n")
	}

	for i < len(lines) {
		l := lines[i]
		var m []string
		if ordered {
			m = reOrdered.FindStringSubmatch(l)
		} else {
			m = reBullet.FindStringSubmatch(l)
		}
		if m == nil || leading(l) != base {
			break
		}
		markerWidth := len(l) - len(m[3])
		item := []string{m[3]}
		i++
		blankRun := 0
		for i < len(lines) {
			n := lines[i]
			if isBlank(n) {
				blankRun++
				item = append(item, "")
				i++
				continue
			}
			ind := leading(n)
			if ind <= base && (reBullet.MatchString(n) || reOrdered.MatchString(n)) {
				break
			}
			if ind <= base && blankRun > 0 {
				break
			}
			if ind <= base && (reHeading.MatchString(n) || reFence.MatchString(n)) {
				break
			}
			blankRun = 0
			// Continuation: strip the item's content indentation.
			cut := markerWidth
			if ind < cut {
				cut = ind
			}
			item = append(item, n[cut:])
			i++
		}
		for len(item) > 0 && isBlank(item[len(item)-1]) {
			item = item[:len(item)-1]
		}
		r.out.WriteString("<li>")
		r.item(item)
		r.out.WriteString("</li>\n")
	}
	fmt.Fprintf(&r.out, "</%s>\n", tag)
	return i
}

// item renders one list item: a tight item's first paragraph is not wrapped
// in <p>, so a list of one-liners reads as a list.
func (r *mdRenderer) item(lines []string) {
	k := 0
	for k < len(lines) && !isBlank(lines[k]) && (k == 0 || !(reBullet.MatchString(lines[k]) || reOrdered.MatchString(lines[k]) || reFence.MatchString(lines[k]))) {
		k++
	}
	text := make([]string, k)
	for j := range text {
		text[j] = strings.TrimSpace(lines[j])
	}
	r.out.WriteString(r.inline(strings.Join(text, "\n")))
	if k < len(lines) {
		r.out.WriteString("\n")
		r.blocks(lines[k:])
	}
}

func leading(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// inline renders the spans inside one block of text.
func (r *mdRenderer) inline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && strings.ContainsRune("\\`*_[]()#+-.!|<>", rune(s[i+1])):
			b.WriteString(html.EscapeString(s[i+1 : i+2]))
			i += 2

		case c == '`':
			// A run of n backticks closes on the next run of exactly n.
			n := 0
			for i+n < len(s) && s[i+n] == '`' {
				n++
			}
			fence := strings.Repeat("`", n)
			end := indexRun(s[i+n:], fence)
			if end < 0 {
				b.WriteString(html.EscapeString(fence))
				i += n
				continue
			}
			code := s[i+n : i+n+end]
			if strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.TrimSpace(code) != "" {
				code = code[1 : len(code)-1]
			}
			code = strings.ReplaceAll(code, "\n", " ")
			fmt.Fprintf(&b, "<code>%s</code>", html.EscapeString(code))
			i += n + end + n

		case c == '*' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "**")
			if end <= 0 {
				b.WriteString("**")
				i += 2
				continue
			}
			fmt.Fprintf(&b, "<strong>%s</strong>", r.inline(s[i+2:i+2+end]))
			i += 4 + end

		case (c == '*' || c == '_') && i+1 < len(s) && s[i+1] != ' ' && opensEmphasis(s, i):
			end := closeEmphasis(s, i+1, c)
			if end < 0 {
				b.WriteByte(c)
				i++
				continue
			}
			fmt.Fprintf(&b, "<em>%s</em>", r.inline(s[i+1:end]))
			i = end + 1

		case c == '[':
			text, href, n, ok := linkAt(s[i:])
			if !ok {
				b.WriteString("[")
				i++
				continue
			}
			if r.links != nil {
				href = r.links(href)
			}
			ext := ""
			if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
				ext = ` target="_blank" rel="noopener"`
			}
			fmt.Fprintf(&b, `<a href="%s"%s>%s</a>`, html.EscapeString(href), ext, r.inline(text))
			i += n

		case c == '\n':
			b.WriteString("\n")
			i++

		default:
			b.WriteString(html.EscapeString(s[i : i+1]))
			i++
		}
	}
	return b.String()
}

// indexRun finds the next run of exactly len(fence) backticks.
func indexRun(s, fence string) int {
	for k := 0; k < len(s); {
		j := strings.Index(s[k:], fence)
		if j < 0 {
			return -1
		}
		j += k
		end := j + len(fence)
		if (j == 0 || s[j-1] != '`') && (end >= len(s) || s[end] != '`') {
			return j
		}
		for end < len(s) && s[end] == '`' {
			end++
		}
		k = end
	}
	return -1
}

// opensEmphasis: an underscore inside a word (`snake_case`) is not emphasis.
func opensEmphasis(s string, i int) bool {
	if s[i] == '_' && i > 0 && isWordByte(s[i-1]) {
		return false
	}
	if i > 0 && s[i-1] == s[i] {
		return false
	}
	return true
}

func closeEmphasis(s string, from int, c byte) int {
	for k := from; k < len(s); k++ {
		if s[k] == '`' {
			// Skip a code span: emphasis does not close inside one.
			n := 0
			for k+n < len(s) && s[k+n] == '`' {
				n++
			}
			if e := indexRun(s[k+n:], strings.Repeat("`", n)); e >= 0 {
				k += n + e + n - 1
				continue
			}
		}
		if s[k] == '\n' && k+1 < len(s) && s[k+1] == '\n' {
			return -1
		}
		if s[k] == c && s[k-1] != ' ' && k > from && (k+1 >= len(s) || s[k+1] != c) {
			if c == '_' && k+1 < len(s) && isWordByte(s[k+1]) {
				continue
			}
			return k
		}
	}
	return -1
}

func isWordByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

// linkAt reads `[text](href)` from the start of s.
func linkAt(s string) (text, href string, n int, ok bool) {
	depth := 0
	for k := 0; k < len(s); k++ {
		switch s[k] {
		case '`':
			if e := strings.IndexByte(s[k+1:], '`'); e >= 0 {
				k += e + 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if k+1 >= len(s) || s[k+1] != '(' {
					return "", "", 0, false
				}
				end := strings.IndexByte(s[k+2:], ')')
				if end < 0 {
					return "", "", 0, false
				}
				return s[1:k], strings.TrimSpace(s[k+2 : k+2+end]), k + 3 + end, true
			}
		}
	}
	return "", "", 0, false
}

// stripInline is a heading's text without its markup, for its id and outline.
func stripInline(s string) string {
	s = strings.NewReplacer("**", "", "`", "").Replace(s)
	if t, _, _, ok := linkAt(s); ok && strings.HasPrefix(s, "[") {
		s = t
	}
	return s
}

// slug is GitHub's heading anchor: lower case, punctuation dropped, spaces as
// hyphens. The documents link to their own sections this way.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == ' ' || r == '-':
			b.WriteRune('-')
		case r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 0x7f && isLetter(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isLetter(r rune) bool {
	return r != '—' && r != '–' && r != '…' && r != '’' && r != '“' && r != '”' && r != '·' && r != '§' && r != '→' && r != '×'
}
