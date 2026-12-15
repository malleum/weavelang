package prelude

import "testing"

// Every built-in says what it is called elsewhere, so that `weave verbs map`
// finds `bend` and nobody has to know Weave's word to look for it. A verb added
// without one fails here rather than being quietly unsearchable.
func TestEveryBuiltInSaysWhatItIsCalledElsewhere(t *testing.T) {
	names := map[string]bool{}
	for _, e := range AllValues() {
		names[e.Name] = true
		if Elsewhere[e.Name] == "" {
			t.Errorf("%s has no entry in Elsewhere", e.Name)
		}
	}
	for _, c := range AllCtors() {
		names[c.Name] = true
		if Elsewhere[c.Name] == "" {
			t.Errorf("constructor %s has no entry in Elsewhere", c.Name)
		}
	}
	for name := range Elsewhere {
		if !names[name] {
			t.Errorf("Elsewhere names %s, which is not a built-in", name)
		}
	}
}

// And the search reads it: the everyday word finds the Weave one.
func TestSearchingByTheEverydayNameFindsTheVerb(t *testing.T) {
	for query, want := range map[string]string{
		"filter": "sift", "reduce": "braid", "zip": "bond", "Counter": "freq",
		"transpose": "pivot", "union-find": "link", "topological": "unsnarl",
		"strip": "scour", "enumerate": "enum", "permutations": "perms",
	} {
		if !Matches(entryNamed(t, want), query) {
			t.Errorf("searching %q does not find %s", query, want)
		}
	}
}

func entryNamed(t *testing.T, name string) Entry {
	t.Helper()
	for _, e := range AllValues() {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no built-in %s", name)
	return Entry{}
}
