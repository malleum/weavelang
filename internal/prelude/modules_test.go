package prelude

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A module is a vocabulary the compiler holds behind a word. What can go wrong
// with one is not what goes wrong with a verb: a module has its own types and
// constructors, and they are compiled *by position* — a constructor's index is
// the place it occupies in TypeCtors, and the runtime builds and reads the same
// values by the same numbers. So the tests worth having are about the table
// agreeing with itself and with the C.

// Every constructor belongs to a type the module declares, and every name that
// type lists has a constructor. Either half missing is a value that can be
// built and not matched, or matched and not built.
func TestEveryModuleTypeAndConstructorAgree(t *testing.T) {
	for _, name := range ModuleNames {
		m := Modules[name]
		t.Run(name, func(t *testing.T) {
			byName := map[string]Ctor{}
			for _, c := range m.Ctors {
				byName[c.Name] = c
				if _, declared := m.TypeCtors[c.Owner]; !declared {
					t.Errorf("`%s` belongs to `%s`, which the module does not list",
						c.Name, c.Owner)
				}
				if _, sized := m.Types[c.Owner]; !sized {
					t.Errorf("`%s` belongs to `%s`, which has no arity", c.Name, c.Owner)
				}
			}
			for owner, names := range m.TypeCtors {
				for _, n := range names {
					c, found := byName[n]
					if !found {
						t.Errorf("`%s` lists `%s`, which has no constructor", owner, n)
						continue
					}
					if c.Owner != owner {
						t.Errorf("`%s` is listed under `%s` but belongs to `%s`",
							n, owner, c.Owner)
					}
				}
			}
		})
	}
}

// A module's names go into the same one scope as everything else, so a name it
// brings cannot be a name the language already has. There is no shadowing to
// fall back on and no qualifying to disambiguate.
func TestNoModuleNameCollidesWithTheVocabulary(t *testing.T) {
	taken := map[string]string{}
	for _, e := range Values {
		taken[e.Name] = "a verb"
	}
	for _, c := range Ctors {
		taken[c.Name] = "a constructor"
	}
	for _, name := range ModuleNames {
		m := Modules[name]
		for _, e := range m.Values {
			if was, clash := taken[e.Name]; clash {
				t.Errorf("module `%s` brings `%s`, which is already %s", name, e.Name, was)
			}
			taken[e.Name] = "in module " + name
		}
		for _, c := range m.Ctors {
			if was, clash := taken[c.Name]; clash {
				t.Errorf("module `%s` brings `%s`, which is already %s", name, c.Name, was)
			}
			taken[c.Name] = "in module " + name
		}
	}
}

// Every module in the table is reachable by name, and every name in the ordered
// list is in the table. The list exists because a map has no order and a
// diagnostic that suggests a spelling needs one.
func TestModuleNamesAndTableAgree(t *testing.T) {
	if len(ModuleNames) != len(Modules) {
		t.Fatalf("%d names for %d modules", len(ModuleNames), len(Modules))
	}
	for _, name := range ModuleNames {
		m, found := Modules[name]
		if !found {
			t.Errorf("`%s` is listed but not in the table", name)
			continue
		}
		if m.Name != name {
			t.Errorf("the table has `%s` under the key `%s`", m.Name, name)
		}
	}
}

// The one that catches a real mistake rather than a typo. A constructor's index
// is its position in TypeCtors, and games.c builds and reads the same values by
// the same numbers written out as an enum. Nothing makes them agree, and a
// disagreement is a wrong answer rather than a failure to compile — a game
// whose up arrow moves it left.
func TestModuleConstructorIndicesAgreeWithTheRuntime(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "rt", "csrc", "games.c"))
	if err != nil {
		t.Fatal(err)
	}
	// The enums are written `enum { HUE_PLAIN = 0, HUE_BLACK, … };`, so the
	// order in the braces is the order of the values.
	enums := regexp.MustCompile(`(?s)enum \{(.*?)\}`).FindAllStringSubmatch(string(src), -1)
	got := map[string]int{}
	for _, e := range enums {
		for i, raw := range strings.Split(e[1], ",") {
			name := strings.TrimSpace(strings.Split(raw, "=")[0])
			name = strings.TrimSpace(strings.ReplaceAll(name, "\n", " "))
			if name == "" {
				continue
			}
			got[name] = i
		}
	}

	// The C spells them in upper case with the type as a prefix, which is the
	// only translation between the two lists.
	prefix := map[string]string{"Hue": "HUE_", "Key": "KEY_"}
	for owner, names := range Modules["daemar"].TypeCtors {
		p, checked := prefix[owner]
		if !checked {
			continue // Glyph has one constructor, so its index cannot drift
		}
		for want, name := range names {
			cname := p + strings.ToUpper(name)
			at, found := got[cname]
			if !found {
				t.Errorf("games.c has no %s for `%s`", cname, name)
				continue
			}
			if at != want {
				t.Errorf("`%s` is %d in the prelude and %d in games.c", name, want, at)
			}
		}
	}
}

// The accessors are what every *tool* uses — the editor, the reference, the
// coverage tests — as against what the checker uses, which is the always-on
// table plus whatever the file actually asked for. An editor asked what `play`
// is should answer whether or not the file has said `daes daemar` yet.
func TestTheAccessorsCoverTheModules(t *testing.T) {
	values := map[string]bool{}
	for _, e := range AllValues() {
		values[e.Name] = true
	}
	ctors := map[string]bool{}
	for _, c := range AllCtors() {
		ctors[c.Name] = true
	}
	for _, name := range ModuleNames {
		for _, e := range Modules[name].Values {
			if !values[e.Name] {
				t.Errorf("AllValues is missing `%s` from `%s`", e.Name, name)
			}
		}
		for _, c := range Modules[name].Ctors {
			if !ctors[c.Name] {
				t.Errorf("AllCtors is missing `%s` from `%s`", c.Name, name)
			}
		}
	}
	// And the always-on vocabulary is still all there, first.
	if len(AllValues()) <= len(Values) || len(AllCtors()) <= len(Ctors) {
		t.Error("the accessors dropped something")
	}
}

// ModuleOf is what lets a hover say what to write to be allowed to use a name.
// It answers for verbs, constructors and types alike, and answers nothing for
// the vocabulary every program already has.
func TestModuleOfNamesTheModule(t *testing.T) {
	for _, name := range []string{"play", "parley", "paint", "glyph", "Bright", "Up", "Hue", "Glyph", "Key"} {
		if got := ModuleOf(name); got != "daemar" {
			t.Errorf("ModuleOf(%q) = %q, want daemar", name, got)
		}
	}
	for _, name := range []string{"bend", "Held", "Thread", "sum", ""} {
		if got := ModuleOf(name); got != "" {
			t.Errorf("ModuleOf(%q) = %q, want nothing", name, got)
		}
	}
}

// A module's verbs appear in the reference under their own heading, and the
// heading carries the word that brings them in — a reference that lists a verb
// a program cannot call, without saying why, is worse than one that omits it.
func TestModuleGroupsAreReachableFromTheReference(t *testing.T) {
	var found bool
	for _, g := range ModuleGroups() {
		if len(g.Entries) == 0 {
			t.Errorf("group `%s` is empty", g.Name)
		}
		if groupDocs[g.Name] == "" {
			t.Errorf("group `%s` has no note saying what it needs", g.Name)
		}
		found = true
	}
	if !found {
		t.Error("no module groups at all")
	}
}
