package docs

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/prelude"
)

// The manual pages are prose beside a signature, and prose beside a signature
// goes stale. These are the two ways it can, and both are cheap to hold shut:
// a verb the module brings with no page, and a page whose arguments no longer
// match the ones its verb takes.

func TestEveryGameVerbHasAManual(t *testing.T) {
	for _, e := range prelude.Modules["daemar"].Values {
		if _, ok := ManualOf(e.Name); !ok {
			t.Errorf("`%s` is a game verb with no manual page: a reader hovering it "+
				"gets a type and has to work the rest out", e.Name)
		}
	}
}

// A page names one argument per argument the verb takes, in order. Nothing
// makes the two agree, and a page that names three arguments for a verb that
// takes four is worse than no page: it reads as complete.
func TestAManualNamesEveryArgument(t *testing.T) {
	for _, e := range prelude.Modules["daemar"].Values {
		m, ok := ManualOf(e.Name)
		if !ok {
			continue // the test above says so
		}
		if want := topArrows(e.Sig); len(m.Args) != want {
			t.Errorf("`%s` takes %d argument(s) and its manual names %d\n  sig: %s",
				e.Name, want, len(m.Args), e.Sig)
		}
		// The call line is the verb applied to exactly those names, which is
		// the line most worth having in front of you and the easiest to leave
		// behind after a rename.
		want := e.Name
		for _, a := range m.Args {
			want += " " + a.Name
		}
		if m.Call != want {
			t.Errorf("`%s`'s call line is %q, but its arguments spell %q", e.Name, m.Call, want)
		}
	}
}

// Nothing outside the game module has a page, because nothing outside it needs
// one: `add`, `sum` and `nth` are what they look like. A page that crept onto
// one of those would be a second place to keep its documentation.
func TestOnlyGameVerbsHaveManuals(t *testing.T) {
	game := map[string]bool{}
	for _, e := range prelude.Modules["daemar"].Values {
		game[e.Name] = true
	}
	for name := range manuals {
		if !game[name] {
			t.Errorf("`%s` has a manual page but is not a game verb", name)
		}
	}
}

// A page is only worth having if it says the things a signature cannot, so
// every one of them has to.
func TestAManualSaysWhatAndGives(t *testing.T) {
	for name, m := range manuals {
		if m.What == "" {
			t.Errorf("`%s` has no description", name)
		}
		if m.Gives == "" {
			t.Errorf("`%s` does not say what it answers", name)
		}
		if m.Shows == "" {
			t.Errorf("`%s` has no example", name)
		}
		for _, a := range m.Args {
			if a.Type == "" || a.Means == "" {
				t.Errorf("`%s`'s argument `%s` is missing its type or its meaning", name, a.Name)
			}
		}
	}
}

// The rendering has to carry the `daes daemar` line, since that is the one
// thing a reader needs before any of the rest is usable.
func TestAManualCarriesWhatItNeeds(t *testing.T) {
	m, _ := ManualOf("play")
	out := m.Markdown("Needs `daes daemar`.\n\n")
	for _, want := range []string{"play fps step draw world", "Needs `daes daemar`.",
		"`fps`", "`step`", "**Gives**"} {
		if !strings.Contains(out, want) {
			t.Errorf("the rendered page is missing %q:\n%s", want, out)
		}
	}
}

// topArrows counts the arguments a signature takes: the `->` at its own level,
// so that a function argument's own arrows are not mistaken for more of them.
func topArrows(sig string) int {
	depth, n := 0, 0
	for i := 0; i < len(sig); i++ {
		switch sig[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '-':
			if depth == 0 && i+1 < len(sig) && sig[i+1] == '>' {
				n++
			}
		}
	}
	return n
}
