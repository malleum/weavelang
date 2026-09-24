package docs

import "strings"

// Manual pages for the game module's verbs.
//
// A type is not a description. `play :: Earth -> (w -> Sense -> Weaving w Air)
// -> (w -> Pattern Glyph) -> w -> Air` says everything about the shape and
// nothing about the meaning: the reader still has to remember that the Earth is
// a frame rate, that the first function is the one that thinks and the second
// the one that draws, and which way round they go. That is exactly what an
// editor should not make anybody remember.
//
// So every verb the module brings has a page here: the call written out with
// its arguments named, a line saying what each argument *is*, what the verb
// answers, and one line of a real program. The rest of the vocabulary does not
// need this — `add`, `sum` and `nth` are what they look like — which is why
// this is the game module's table rather than a field on every prelude entry.
//
// The signature itself is not repeated here. It lives in internal/prelude and
// is rendered beside this, so there is one place to change it and no way for
// the two to drift. What is pinned instead is that every verb has a page and
// that a page names one argument per argument the signature takes — see
// TestEveryGameVerbHasAManual.

// ManualArg is one argument: what to call it, the type it has, and what it
// means, which is the part a signature cannot say.
type ManualArg struct {
	Name, Type, Means string
}

// Manual is a verb written out for someone who has to use it, not classify it.
type Manual struct {
	// Call is the verb applied to its arguments by name — `play fps step draw
	// world` — which is the line most worth having in front of you.
	Call string
	// What is a sentence or two on what the verb is for.
	What string
	// Args is one entry per argument, in order.
	Args []ManualArg
	// Gives says what the verb answers.
	Gives string
	// Shows is one line of a program using it.
	Shows string
}

// ManualOf answers the page for a name, if it has one.
func ManualOf(name string) (Manual, bool) {
	m, ok := manuals[name]
	return m, ok
}

// Markdown renders a page for a hover: the call, what it is for, the arguments
// one to a line, what comes back, and an example.
//
// `lead` is whatever has to be said before the prose — the `daes daemar` line —
// and is passed in rather than looked up here so that this package does not
// have to know what a module is.
func (m Manual) Markdown(lead string) string {
	var b strings.Builder
	b.WriteString("```weave\n" + m.Call + "\n```\n\n")
	b.WriteString(lead)
	b.WriteString(m.What)
	if len(m.Args) > 0 {
		b.WriteString("\n")
		for _, a := range m.Args {
			b.WriteString("\n- `" + a.Name + "` — `" + a.Type + "` — " + a.Means)
		}
	}
	if m.Gives != "" {
		b.WriteString("\n\n**Gives** " + m.Gives)
	}
	if m.Shows != "" {
		b.WriteString("\n\n```weave\n" + m.Shows + "\n```")
	}
	return b.String()
}

var manuals = map[string]Manual{
	"play": {
		Call: "play fps step draw world",
		What: "The game that ticks: it draws, looks for a key, and steps, `fps` times a second, whether or not anything was pressed. You write `step` and `draw` as ordinary pure functions and this runs them, so nothing in your program is impure.",
		Args: []ManualArg{
			{"fps", "Earth", "how many times a second to tick. `0` runs flat out, which is what a test wants and what a game does not."},
			{"step", "w -> Sense -> Weaving w Air", "your world and this frame, in; `Woven world` to carry on or `Gentled reason` to stop, out. Read the frame with `key`, `tick` and `beat`."},
			{"draw", "w -> Pattern Glyph", "your world in, the screen to show for it out. Called once a frame; a frame the same as the last one is not written again."},
			{"world", "w", "what you start with. Anything at all — a number, a Twine, a type you declared."},
		},
		Gives: "the `Air` from the `Gentled` that stopped it, which is what the program prints.",
		Shows: "play 20 step draw (Run 12 0 0)",
	},

	"parley": {
		Call: "parley step draw world",
		What: "The game that waits: no turn begins until a key arrives. The same pair of functions `play` takes, and the same shape of answer — a turn-based game that grows a clock changes one line.",
		Args: []ManualArg{
			{"step", "w -> Key -> Weaving w Air", "your world and the key that was pressed, in; `Woven world` or `Gentled reason` out. A `Key`, not a `Hold Key`: a waiting game has one by definition."},
			{"draw", "w -> Pattern Glyph", "your world in, the screen to show for it out. Called once before each wait."},
			{"world", "w", "what you start with."},
		},
		Gives: "the `Air` from the `Gentled` that stopped it.",
		Shows: "parley step draw (Board start 0)",
	},

	"blank": {
		Call: "blank rows cols g",
		What: "A screen of one glyph, to write on. `place` puts a cell somewhere, and `warp` is the other way to build one — work every cell out from its knot instead of writing them.",
		Args: []ManualArg{
			{"rows", "Earth", "how many rows tall."},
			{"cols", "Earth", "how many columns wide."},
			{"g", "Glyph", "what every cell starts as. `paint ' ' Plain` is an empty screen."},
		},
		Gives: "a `Pattern Glyph` — which is what a screen is, so `place`, `cells` and `warp` all work on it.",
		Shows: "place (blank 10 20 (paint ' ' Plain)) (knot 3 4) (paint '@' Yellow)",
	},

	"paint": {
		Call: "paint fire hue",
		What: "One cell: a character in a colour, over whatever was behind it. `glyph` is this one when the background matters too.",
		Args: []ManualArg{
			{"fire", "Fire", "the character to draw — `'#'`, `'@'`, `' '`."},
			{"hue", "Hue", "what colour to draw it. `Plain` is the terminal's own."},
		},
		Gives: "a `Glyph`, with `Plain` behind it.",
		Shows: "paint '@' (Bright Yellow)",
	},

	"screen": {
		Call: "screen text hue",
		What: "A whole screen out of text, one character to a cell, all in one colour. Lines shorter than the longest are padded, because a Pattern is rectangular and text is not.",
		Args: []ManualArg{
			{"text", "Air", "the text to show. Newlines separate rows."},
			{"hue", "Hue", "what colour to draw all of it."},
		},
		Gives: "a `Pattern Glyph` as tall as the text has lines and as wide as its longest.",
		Shows: `draw w is screen (join "\n" (rows w)) Green`,
	},

	"key": {
		Call: "key s",
		What: "What was pressed this frame. A `Hold` because a ticking frame may pass with nothing pressed at all — `otherwise Space (key s)` is the usual way to say \"nothing pressed means carry on\".",
		Args: []ManualArg{
			{"s", "Sense", "the frame, which `play` hands your `step`."},
		},
		Gives: "`Held k` for the key that was pressed, `Stilled` for a quiet frame.",
		Shows: "ward key s (Held Escape gives Gentled \"bye\") (_ gives Woven w)",
	},

	"tick": {
		Call: "tick s",
		What: "Which frame this is, counting from 0. A game has more than one speed in it, and the frame number is what the slower ones count — though `beat` is usually what you want instead of doing the arithmetic.",
		Args: []ManualArg{
			{"s", "Sense", "the frame, which `play` hands your `step`."},
		},
		Gives: "an `Earth`: 0 on the first frame, 1 on the next.",
		Shows: "ward gte 600 (tick s) (Light gives Gentled \"time\") (Shadow gives Woven w)",
	},

	"beat": {
		Call: "beat n s",
		What: "Light once every `n` frames. This is the whole of how a game runs its parts at different speeds: let the loop tick as fast as the fastest thing needs, and gate everything slower on a beat. Walls that come a third as often as you move are `beat 3`.",
		Args: []ManualArg{
			{"n", "Earth", "how many frames between beats. `1` is every frame; `0` or less never."},
			{"s", "Sense", "the frame, which `play` hands your `step`."},
		},
		Gives: "`Light` on the frames that are beats, `Shadow` on the rest.",
		Shows: "ward beat 3 s (Light gives add far 1) (Shadow gives far)",
	},

	"down": {
		Call: "down k s",
		What: "Whether that key is being *held*, which is not the same as whether it was pressed this frame — and is what a game that moves you while you hold a direction actually wants. A terminal reports keys going down and nothing else, and a held key repeats at the player's own rate, so a game built on `key` alone moves twice as often for a player whose keyboard repeats twice as fast. This is that difference removed.",
		Args: []ManualArg{
			{"k", "Key", "which key to ask about — `Up`, `Escape`, `Stroke 'w'`."},
			{"s", "Sense", "the frame, which `play` hands your `step`. The answer is settled once a frame, so it is the same all the way through one."},
		},
		Gives: "`Light` while the key is held, `Shadow` when it is not. Exact on a terminal that reports releases — kitty, ghostty, foot, WezTerm and recent Alacritty, iTerm2 and Konsole — and elsewhere held until its repeats stop, measured rather than guessed.",
		Shows: "ward down Up s (Light gives sub you 1) (Shadow gives you)",
	},

	"loosed": {
		Call: "loosed k s",
		What: "Whether that key came up on this frame. The other half of `down`, for the things that happen once when the player lets go rather than while they hold.",
		Args: []ManualArg{
			{"k", "Key", "which key to ask about."},
			{"s", "Sense", "the frame, which `play` hands your `step`."},
		},
		Gives: "`Light` on the one frame the key came up, `Shadow` on every other. Exact where the terminal reports releases; elsewhere it is the frame the key's repeats were found to have stopped, which is a little later.",
		Shows: "ward loosed Space s (Light gives Woven (fire w)) (Shadow gives Woven w)",
	},

	"noise": {
		Call: "noise seed n",
		What: "A number that looks random and is not. There is nowhere in Weave to keep a generator's state and no need for one: this is a hash of *where you are*, so nothing has to be threaded through the world, and asking twice about the same place answers the same thing — the wall you drew is the wall you check against. Change the seed and you get a different course, the same one every time.",
		Args: []ManualArg{
			{"seed", "Earth", "which course. Any number; a different one gives an unrelated sequence."},
			{"n", "Earth", "where you are asking about — a column, a row, a turn."},
		},
		Gives: "an `Earth`, never negative, so `mod` on it behaves.",
		Shows: "gapat c is mod (noise seed c) rows",
	},

	"wide": {
		Call:  "wide",
		What:  "How many columns the terminal has. A value rather than a verb, so a file can say `cols is wide` at the top and everything below it is the right size. Read once, so it is the same number all the way down.",
		Gives: "an `Earth`. 80 under a pipe; `WEAVE_COLS` overrides it.",
		Shows: "cols is min 100 wide",
	},

	"tall": {
		Call:  "tall",
		What:  "How many rows the terminal has. A value rather than a verb, so a file can say `rows is tall` at the top and everything below it is the right size. Read once, so it is the same number all the way down.",
		Gives: "an `Earth`. 24 under a pipe; `WEAVE_ROWS` overrides it.",
		Shows: "rows is min 24 tall",
	},
}
