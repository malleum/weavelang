package docs

import "strings"

// Reading the tutorial and the specification from inside the compiler.
//
// Both are Markdown, and the unit a reader wants out of either is a section: a
// heading and everything under it down to the next heading as high. Fenced
// code is skipped when looking for headings, since a `#` there is a comment.

// Section is one heading of a Markdown document and what it holds, its own
// subsections included.
type Section struct {
	Title string
	Level int
	Text  string
}

// Sections splits a Markdown document at its headings.
func Sections(md string) []Section {
	lines := strings.SplitAfter(md, "\n")
	type head struct{ line, level int }
	var heads []head
	fenced := false
	for i, l := range lines {
		t := strings.TrimRight(l, "\n")
		if strings.HasPrefix(t, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if n := headingLevel(t); n > 0 {
			heads = append(heads, head{i, n})
		}
	}
	out := make([]Section, len(heads))
	for i, h := range heads {
		end := len(lines)
		for _, later := range heads[i+1:] {
			if later.level <= h.level {
				end = later.line
				break
			}
		}
		title := strings.TrimSpace(strings.TrimLeft(strings.TrimRight(lines[h.line], "\n"), "#"))
		out[i] = Section{
			Title: title,
			Level: h.level,
			Text:  strings.TrimRight(strings.Join(lines[h.line:end], ""), "\n") + "\n",
		}
	}
	return out
}

func headingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(line) || line[n] != ' ' {
		return 0
	}
	return n
}

// Lookup answers the sections whose heading holds every word of query, and
// failing any, the headings of the sections whose text does. A section is
// left out when one already answered contains it, so asking for "named
// fields" gives that section once rather than again inside its chapter.
func Lookup(md, query string) (titled, mentioned []Section) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, nil
	}
	has := func(s string) bool {
		s = strings.ToLower(s)
		for _, w := range words {
			if !strings.Contains(s, w) {
				return false
			}
		}
		return true
	}
	secs := Sections(md)
	for _, s := range secs {
		if has(s.Title) && !inside(titled, s) {
			titled = append(titled, s)
		}
	}
	if len(titled) > 0 {
		return titled, nil
	}
	// The deepest section that mentions it is the one worth naming: its
	// chapter mentions it too, but only because it holds that section.
	for i, s := range secs {
		if !has(s.Text) {
			continue
		}
		deeper := false
		for _, t := range secs[i+1:] {
			if t.Level <= s.Level {
				break
			}
			if has(t.Text) {
				deeper = true
				break
			}
		}
		if !deeper {
			mentioned = append(mentioned, s)
		}
	}
	return nil, mentioned
}

func inside(outer []Section, s Section) bool {
	for _, o := range outer {
		if o.Level < s.Level && strings.Contains(o.Text, s.Text) {
			return true
		}
	}
	return false
}
