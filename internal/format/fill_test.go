package format

import (
	"strings"
	"testing"
)

// A Thread of atoms too long for a line is written as a paragraph lined up
// under its first element, and a picture — rows of text of one width — one row
// to a line. Both read back as the literal they came from.
func TestALongThreadOfAtomsWraps(t *testing.T) {
	src := "tape is\n  web\n    [(\"children\", 3) (\"cats\", 7) (\"samoyeds\", 2) (\"pomeranians\", 3) (\"akitas\", 0) (\"vizslas\", 0) (\"goldfish\", 5)]\n"
	out := fmtOK(t, src)
	for _, line := range strings.Split(out, "\n") {
		if len(line) > Width {
			t.Errorf("a line still runs past the margin:\n%s", out)
		}
	}
	if !strings.Contains(out, "\n     (\"") {
		t.Errorf("continuation lines should sit under the first element:\n%s", out)
	}
	if again := fmtOK(t, out); again != out {
		t.Errorf("not idempotent:\n%s\n---\n%s", out, again)
	}

	picture := "plan is\n  [\"#########\" \"#@..*...#\" \"#.###.#.#\" \"#...*.#.#\" \"#.#####.#\" \"#....*..#\" \"#########\"]\n"
	got := fmtOK(t, picture)
	if !strings.Contains(got, "[\"#########\"\n   \"#@..*...#\"\n") {
		t.Errorf("a picture should be one row to a line:\n%s", got)
	}
}

// A blank line between a comment and what follows it is kept, since it says the
// comment is not about that thing: a file's header is not its first
// definition's documentation.
func TestAHeaderCommentKeepsItsBlankLine(t *testing.T) {
	src := "# A file about things.\n\n# The first thing.\nfirst is 1\n\nfirst\n"
	if got := fmtOK(t, src); !strings.HasPrefix(got, "# A file about things.\n\n# The first thing.\nfirst is 1\n") {
		t.Errorf("the blank line after the header went:\n%s", got)
	}
	joined := "# The first thing.\nfirst is 1\n\nfirst\n"
	if got := fmtOK(t, joined); !strings.HasPrefix(got, joined[:len("# The first thing.\nfirst is 1\n")]) {
		t.Errorf("a comment right above a definition stays right above it:\n%s", got)
	}
}
