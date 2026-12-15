package prelude

import (
	"reflect"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/token"
)

// The words somebody types when they know what they want and not what Weave
// calls it. Each of these is a real slip: the name is right in the language
// they came from.
func TestANameFromAnotherLanguageLeadsToTheVerb(t *testing.T) {
	for word, want := range map[string][]string{
		"map":          {"bend", "meld"},
		"filter":       {"sift"},
		"fold":         {"braid"},
		"reduce":       {"braid"},
		"foldl":        {"braid"},
		"find":         {"seek", "mark"},
		"range":        {"span", "under"},
		"zip":          {"bond", "pivot"},
		"length":       {"len"},
		"flatMap":      {"spill"},
		"flatten":      {"unravel"},
		"enumerate":    {"enum"},
		"reverse":      {"unwind"},
		"append":       {"weld"},
		"dict":         {"web"},
		"HashMap":      {"web"},
		"set":          {"circle"},
		"Counter":      {"freq"},
		"chr":          {"spark"},
		"str":          {"air"},
		"transpose":    {"pivot"},
		"head":         {"first"},
		"permutations": {"perms"},
		"forEach":      {"bend"},
		"groupBy":      {"group", "strands"},
		"groupby":      {"strands"},
		"memoize":      {"remember"},
		"dijkstra":     {"skim", "waygate"},
		"some":         {"any"},
		"Some":         {"Held"},
		"startsWith":   {"starts"},
		"starts_with":  {"starts"},
		"takeWhile":    {"takewhile"},
		"FILTER":       {"sift"},
	} {
		if got := KnownElsewhere(word); !reflect.DeepEqual(got, want) {
			t.Errorf("KnownElsewhere(%q) = %v, want %v", word, got, want)
		}
	}
}

// A word that is Weave's own is never somebody else's word for something
// else, and a word that is nobody's has no answer: a made-up suggestion is
// worse than none.
func TestAWordOfWeavesOwnOrOfNobodysLeadsNowhere(t *testing.T) {
	for _, word := range []string{
		"sum", "len", "bend", "sort", "min", "Held", "ward", "is", "this",
		"", "x", "c", "xs", "total", "part1", "frobnicate", "nums", "grid", "rest",
	} {
		if got := KnownElsewhere(word); got != nil {
			t.Errorf("KnownElsewhere(%q) = %v, want nothing", word, got)
		}
		if hint := ElsewhereHint(word); hint != "" {
			t.Errorf("ElsewhereHint(%q) = %q, want nothing", word, hint)
		}
	}
}

// An alias is read out of a line written for people, so what is taken from it
// has to be a name and not a fragment of an example: `len(set(xs)) == len(xs)`
// is not a way of saying `len`.
func TestAliasesAreNamesNotFragmentsOfExamples(t *testing.T) {
	for aka, want := range map[string][]string{
		"map":                                       {"map"},
		"fold, reduce":                              {"fold", "reduce"},
		"find, next(x for x in xs if …)":            {"find", "next"},
		"all distinct, len(set(xs)) == len(xs)":     nil,
		"itertools.groupby, group consecutive runs": {"itertools.groupby", "groupby"},
		"xs[i], nth":                                {"nth"},
		"a + b":                                     nil,
		"sorted(xs, key=…), sortBy":                 {"sorted", "sortBy"},
		"x in xs, contains, elem":                   {"contains", "elem"},
	} {
		if got := Aliases(aka); !reflect.DeepEqual(got, want) {
			t.Errorf("Aliases(%q) = %v, want %v", aka, got, want)
		}
	}
}

// The long tail is typed by hand, so it is held to the two things a typo in it
// would break: every word on the right is something Weave has, and no word on
// the left is.
func TestTheLongTailNamesOnlyWhatWeaveHas(t *testing.T) {
	has := map[string]bool{}
	for _, e := range AllValues() {
		has[e.Name] = true
	}
	for _, c := range AllCtors() {
		has[c.Name] = true
	}
	keywords := token.Keywords()
	for alias, verbs := range AlsoKnown {
		if has[alias] {
			t.Errorf("AlsoKnown[%q]: that is a built-in already", alias)
		}
		if _, reserved := keywords[alias]; reserved {
			t.Errorf("AlsoKnown[%q]: that is a keyword already", alias)
		}
		if len(verbs) == 0 {
			t.Errorf("AlsoKnown[%q] leads nowhere", alias)
		}
		for _, v := range verbs {
			_, isKeyword := keywords[v]
			if !has[v] && !isKeyword {
				t.Errorf("AlsoKnown[%q] leads to %q, which Weave does not have", alias, v)
			}
			if isKeyword && keywordDocs[v] == "" {
				t.Errorf("AlsoKnown[%q] leads to the keyword %q, which keywordDocs does not describe", alias, v)
			}
		}
	}
}

// What the editor offers as you type: every alias, none of them a name Weave
// already uses, each leading somewhere.
func TestEveryAliasLeadsSomewhereAndIsNotABuiltIn(t *testing.T) {
	all := EveryAlias()
	if len(all) < 250 {
		t.Errorf("only %d aliases; the table has shrunk", len(all))
	}
	for alias, verbs := range all {
		if isOurs(alias) {
			t.Errorf("%q is offered as another language's name, and it is Weave's", alias)
		}
		if len(alias) < 2 || strings.ContainsAny(alias, ". ([") {
			t.Errorf("%q is not a word somebody would type", alias)
		}
		if len(verbs) == 0 {
			t.Errorf("%q leads nowhere", alias)
		}
	}
	for _, word := range []string{"map", "filter", "fold", "reduce", "find", "zip", "range"} {
		if len(all[word]) == 0 {
			t.Errorf("%q is not offered", word)
		}
	}
}

// The sentence the compiler and the editor both say.
func TestTheHintNamesTheVerbAndSaysWhatItDoes(t *testing.T) {
	hint := ElsewhereHint("map")
	for _, want := range []string{"Weave's `map` is `bend`", "bend f xs", "see also `meld`"} {
		if !strings.Contains(hint, want) {
			t.Errorf("hint for `map` lacks %q:\n%s", want, hint)
		}
	}
	if hint := ElsewhereHint("memoize"); !strings.Contains(hint, "`remember`") || !strings.Contains(hint, "memoises") {
		t.Errorf("hint for `memoize` does not describe the keyword:\n%s", hint)
	}
}
