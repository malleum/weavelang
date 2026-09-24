package prelude

// A module is a vocabulary the compiler already holds and does not put in scope
// unless a file asks for it, with `daes NAME` on a line of its own.
//
// It is not an import of Weave code. There is no file to find, no path to
// resolve and no order to work out: the whole of it is a name for a set of
// verbs, types and constructors that live in this package like every other, and
// a switch that says whether the file may see them. What that buys is not
// namespacing — Weave has one flat vocabulary and this does not change that —
// but *consent*. The verbs below leave the process, take the terminal apart and
// put it back; a program that has not said it wants that should not be able to
// reach them by spelling one right, and a program that has said so has said it
// where anyone reading the first line can see.
//
// So a module's names go into the same one scope everything else is in. Two
// modules could collide, and the answer when that happens is to rename one,
// exactly as it would be for two verbs.

// Module is one such vocabulary.
type Module struct {
	Name string
	// Doc is the one-line description `weave verbs` shows.
	Doc string
	// Values, Ctors and TypeCtors are what the module adds, in the same shapes
	// the always-on vocabulary uses.
	Values    []Entry
	Ctors     []Ctor
	TypeCtors map[string][]string
	// Types maps each type constructor the module brings to how many parameters
	// it takes, so the checker can read a signature that mentions one.
	Types map[string]int
}

// Modules is every built-in module, by the name `daes` takes.
var Modules = map[string]*Module{
	daemar.Name: daemar,
}

// ModuleNames lists the modules in a fixed order, for diagnostics and the
// reference. A map's order is not one.
var ModuleNames = []string{"daemar"}

// daemar is the terminal game vocabulary — Daes Dae'mar, the Game of Houses.
//
// The shape of it is one decision, and everything else follows: **the module
// owns the loop**. You write a `step` that is a pure function from a world and
// what the player did to the next world, and a `draw` that is a pure function
// from a world to a screen, and hand both to `play` or `parley`. Nothing you
// write is impure, so every guarantee the language makes about your code still
// holds — and the ordering problem that sinks a naive set of impure verbs (does
// `draw` happen before `key` or after?) never arises, because only one verb
// does impure things and it knows the order.
//
// `step` answers a `Weaving`: `Woven world` to carry on, `Gentled reason` to
// stop. That is the shape `gentle` already has, so a game ends the way a fold
// ends, and the reason is what the program prints when it does.
var daemar = &Module{
	Name: "daemar",
	Doc:  "terminal games: a loop, a screen of coloured Fires, and what the player pressed",

	Types: map[string]int{"Hue": 0, "Glyph": 0, "Key": 0, "Sense": 0},

	TypeCtors: map[string][]string{
		"Hue": {"Plain", "Black", "Red", "Green", "Yellow",
			"Blue", "Purple", "Cyan", "White", "Bright"},
		"Glyph": {"glyph"},
		"Key": {"Up", "Down", "Left", "Right", "Enter", "Space",
			"Escape", "Stroke"},
		"Sense": {"sense"},
	},

	Ctors: []Ctor{
		// The eight the terminal has had since it was a teleprinter, plus the
		// one that means "whatever this terminal was already using", which is
		// what a background usually wants and what a program should not have to
		// guess. `Bright h` rather than eight more names: the bright set is the
		// same eight with a bit set, and saying so keeps the type small enough
		// to `ward` over.
		{"Plain", "Hue", "Hue", 0, "the terminal's own colour, whatever it is"},
		{"Black", "Hue", "Hue", 0, "black"},
		{"Red", "Hue", "Hue", 0, "red"},
		{"Green", "Hue", "Hue", 0, "green"},
		{"Yellow", "Hue", "Hue", 0, "yellow"},
		{"Blue", "Hue", "Hue", 0, "blue"},
		{"Purple", "Hue", "Hue", 0, "purple"},
		{"Cyan", "Hue", "Hue", 0, "cyan"},
		{"White", "Hue", "Hue", 0, "white"},
		{"Bright", "Hue -> Hue", "Hue", 1, "the same colour, brighter"},

		// Lower-case for the same reason `knot` is: it reads as a thing you
		// build rather than a case you match, and it is nearly always applied.
		{"glyph", "Fire -> Hue -> Hue -> Glyph", "Glyph", 3,
			"one cell of the screen: a Fire, its colour, and what is behind it"},

		{"Up", "Key", "Key", 0, "the up arrow"},
		{"Down", "Key", "Key", 0, "the down arrow"},
		{"Left", "Key", "Key", 0, "the left arrow"},
		{"Right", "Key", "Key", 0, "the right arrow"},
		{"Enter", "Key", "Key", 0, "the return key"},
		{"Space", "Key", "Key", 0, "the space bar"},
		{"Escape", "Key", "Key", 0, "the escape key"},
		{"Stroke", "Fire -> Key", "Key", 1, "an ordinary character"},

		// What a ticking frame knows: what was pressed, and which frame this
		// is. It is a constructor rather than a pair so that it can learn
		// something new without every game's `step` changing shape — read it
		// with `key`, `tick` and `beat` and a wider `Sense` costs you nothing.
		{"sense", "Hold Key -> Earth -> Sense", "Sense", 2,
			"what a frame knows: the key, and which frame it is"},
	},

	Values: []Entry{
		// The two loops. Both take the same pair of pure functions and differ
		// only in what a turn is: `play` ticks whether or not anything was
		// pressed, so its step is handed a `Hold Key` and gets `Stilled` on a
		// quiet frame; `parley` waits, so its step is handed a Key it can rely
		// on. Everything else about them is the same, which is the point — a
		// turn-based game that grows a clock changes one line.
		{"play", "Earth -> (w -> Sense -> Weaving w Air) -> (w -> Pattern Glyph) -> w -> Air", "",
			"play fps step draw world: run a game at fps frames a second. Each frame calls step world sense (Woven next world to go on, Gentled reason to stop) and shows draw of the result", "Games"},
		{"parley", "(w -> Key -> Weaving w Air) -> (w -> Pattern Glyph) -> w -> Air", "",
			"parley step draw world: run a turn-based game. It waits for a key, calls step world key (Woven to go on, Gentled to stop) and shows draw of the result", "Games"},

		// Reading a frame. A game has more than one speed in it — the player
		// moves at one, the walls come at another, and neither is the frame
		// rate — so the frame number is what a ticking step is really given,
		// and `beat` is the whole of what a game does with it.
		{"key", "Sense -> Hold Key", "",
			"key s: the key pressed this frame as a Hold; Stilled on a frame with no key", "Games"},
		{"tick", "Sense -> Earth", "",
			"tick s: the number of this frame, counting from 0", "Games"},
		{"beat", "Earth -> Sense -> Spirit", "",
			"beat n s: Light on every nth frame (when tick s is a multiple of n), to move something slower than the frame rate; never when n ≤ 0", "Games"},

		// Whether a key is *held*, which is not what a terminal reports and is
		// what a game needs. A held key repeats at the player's own rate, so a
		// game that moves you once per keypress moves twice as often for a
		// faster keyboard — a difference in hardware wearing the clothes of a
		// difference in skill. See the input section of games.c for the two
		// ways this is answered and which terminals allow the exact one.
		{"down", "Key -> Sense -> Spirit", "",
			"down k s: Light while key k is held down, not only on the frame it was first pressed", "Games"},
		{"loosed", "Key -> Sense -> Spirit", "",
			"loosed k s: Light on the frame key k is let go", "Games"},

		// A number that looks random and is not. Weave has no impurity to hide
		// a generator's state in, and does not need one: a hash of where you
		// are is deterministic, needs nothing threaded through the world, and
		// answers the same thing every time you ask about the same place.
		{"noise", "Earth -> Earth -> Earth", "",
			"noise seed n: a non-negative number that looks random, always the same for the same seed and n. `noise 7 (tick s)` gives a new one each frame", "Games"},

		// The terminal's own size, read once. Values rather than verbs, so a
		// game can say `rows is tall` at the top of the file and everything
		// below it is the right size. Under a pipe they are 80 by 24, which is
		// what a terminal was before anyone could ask.
		{"wide", "Earth", "", "wide: the terminal's width in columns, read once at start-up; 80 under a pipe, or WEAVE_COLS if set", "Games"},
		{"tall", "Earth", "", "tall: the terminal's height in rows, read once at start-up; 24 under a pipe, or WEAVE_ROWS if set", "Games"},

		// Building a screen. `blank` is the one everyone starts from, and
		// `paint` is `glyph` for the common case of not caring what is behind.
		{"blank", "Earth -> Earth -> Glyph -> Pattern Glyph", "",
			"blank height breadth g: a screen of that size with every cell g, to place glyphs on", "Games"},
		{"paint", "Fire -> Hue -> Glyph", "",
			"paint c hue: the glyph c in that colour, with the terminal's own background (glyph c hue Plain)", "Games"},
		{"screen", "Air -> Hue -> Pattern Glyph", "",
			"screen text hue: a screen with one line of text per row and one Fire per cell, all in hue; short lines are padded with spaces", "Games"},
	},
}

// AllValues is every built-in name that has a type: the always-on vocabulary
// first, then each module's, in the order ModuleNames gives.
//
// This is what a tool wants — an editor asked what `play` is should answer
// whether or not the file has said `daes daemar` yet, since the answer is the
// same and "no idea" helps nobody. What the *checker* uses is still Values plus
// whatever the file asked for, because that is the question it is answering: a
// name is in scope or it is not.
func AllValues() []Entry {
	out := append([]Entry{}, Values...)
	for _, name := range ModuleNames {
		out = append(out, Modules[name].Values...)
	}
	return out
}

// AllCtors is the same for the data constructors.
func AllCtors() []Ctor {
	out := append([]Ctor{}, Ctors...)
	for _, name := range ModuleNames {
		out = append(out, Modules[name].Ctors...)
	}
	return out
}

// ModuleOf answers which module a name comes from, or "" for the always-on
// vocabulary. It is what lets a hover say `daes daemar` is needed.
func ModuleOf(name string) string {
	for _, m := range ModuleNames {
		for _, e := range Modules[m].Values {
			if e.Name == name {
				return m
			}
		}
		for _, c := range Modules[m].Ctors {
			if c.Name == name {
				return m
			}
		}
		for t := range Modules[m].Types {
			if t == name {
				return m
			}
		}
	}
	return ""
}

// ModuleGroups is each module's verbs, grouped for the reference the way
// Groups does for the always-on vocabulary.
func ModuleGroups() []Group {
	var out []Group
	for _, name := range ModuleNames {
		index := map[string]int{}
		var groups []Group
		for _, e := range Modules[name].Values {
			i, seen := index[e.Group]
			if !seen {
				i = len(groups)
				index[e.Group] = i
				groups = append(groups, Group{Name: e.Group})
			}
			groups[i].Entries = append(groups[i].Entries, e)
		}
		out = append(out, groups...)
	}
	return out
}
