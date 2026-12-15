package build_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// `daes daemar` is the game module: a loop, a screen of coloured Fires, and
// what the player pressed.
//
// The shape of it is one decision — **the module owns the loop** — and these
// test what follows from that. The program writes a `step` and a `draw` that
// are ordinary pure functions, and one verb runs them: draw the world the
// player is looking at, find out what they pressed, hand both to the step. So
// nothing the program wrote is impure, and the ordering question that sinks a
// set of loose impure verbs never arises.
//
// All of this runs under a pipe, which is deliberate rather than a compromise:
// raw mode is entered only when standard input is a terminal, and the alternate
// screen only when standard output is, so the same program reads its keystrokes
// from the pipe and writes its frames plainly. A game that could only be run by
// hand is a game nobody can put in a suite.

// A turn-based game: `parley` waits for a key, so its step is handed a Key it
// can rely on. Three keystrokes, three frames, and the reason it stopped.
func TestParleyDrawsATurnAndWaits(t *testing.T) {
	got := compileAndRunFromFile(t, "parley.weave", `daes daemar

step w k is ward k
  Escape gives Gentled "bye"
  _ gives Woven (add w 1)

draw w is screen (air w) Green

parley step draw 0
`, "ab\x1b")
	if got != "0\n1\n2\nbye\n" {
		t.Errorf("got %q, want %q", got, "0\n1\n2\nbye\n")
	}
}

// A real-time game ticks whether or not anything was pressed, so its step is
// handed a `Hold Key` and gets `Stilled` on a quiet frame. With no input at all
// it runs until it gives up on its own.
func TestPlayTicksWithoutInput(t *testing.T) {
	got := compileAndRunFromFile(t, "play.weave", `daes daemar

step w k is ward (gte 3 w)
  Light gives Gentled "done"
  Shadow gives Woven (add w 1)

draw w is screen (air w) Green

play 0 step draw 0
`, "")
	if got != "0\n1\n2\n3\ndone\n" {
		t.Errorf("got %q, want %q", got, "0\n1\n2\n3\ndone\n")
	}
}

// And it sees a key when there is one, as a `Held`, read off the frame.
func TestPlaySeesAKeyWhenThereIsOne(t *testing.T) {
	got := compileAndRunFromFile(t, "key.weave", `daes daemar

step w s is ward key s
  Held Escape gives Gentled "quit"
  _ gives Woven (add w 1)

draw w is screen (air w) Green

play 0 step draw 0
`, "\x1b")
	if got != "0\nquit\n" {
		t.Errorf("got %q, want %q", got, "0\nquit\n")
	}
}

// The arrows arrive as three bytes — ESC [ A — and a lone ESC is the escape
// key. Telling them apart is the whole of what makes an arrow key work, and
// getting it wrong is a game whose up arrow quits.
func TestTheArrowsAndEscapeAreToldApart(t *testing.T) {
	const src = `daes daemar

step w s is ward key s
  Held Up gives Gentled "up"
  Held Down gives Gentled "down"
  Held Left gives Gentled "left"
  Held Right gives Gentled "right"
  Held Escape gives Gentled "escape"
  Held Enter gives Gentled "enter"
  Held Space gives Gentled "space"
  Held (Stroke c) gives Gentled (join "" ["stroke ", spell [c]])
  _ gives Woven w

draw w is screen "." Green

play 0 step draw 0
`
	cases := []struct{ name, in, want string }{
		{"up", "\x1b[A", "up"},
		{"down", "\x1b[B", "down"},
		{"right", "\x1b[C", "right"},
		{"left", "\x1b[D", "left"},
		{"escape alone", "\x1b", "escape"},
		{"enter", "\r", "enter"},
		{"space", " ", "space"},
		{"an ordinary character", "q", "stroke q"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compileAndRunFromFile(t, "arrows.weave", src, tc.in)
			if !strings.HasSuffix(got, tc.want+"\n") {
				t.Errorf("got %q, want it to end with %q", got, tc.want)
			}
		})
	}
}

// Under a pipe there are no escape sequences at all — no alternate screen, no
// cursor moves, no colour. That is what lets a test read the frames, and it
// costs the real terminal nothing, because the same run at a tty emits all
// three.
func TestUnderAPipeAFrameIsPlainText(t *testing.T) {
	got := compileAndRunFromFile(t, "plain.weave", `daes daemar

step w k is Gentled "end"

draw w is screen "ab\ncd" (Bright Cyan)

parley step draw 0
`, "x")
	if strings.Contains(got, "\x1b") {
		t.Errorf("a frame under a pipe carried an escape sequence: %q", got)
	}
	if got != "ab\ncd\nend\n" {
		t.Errorf("got %q, want %q", got, "ab\ncd\nend\n")
	}
}

// `screen` pads short lines, because a Pattern is rectangular and text is not.
func TestScreenPadsShortLines(t *testing.T) {
	got := compileAndRunFromFile(t, "pad.weave", `daes daemar

step w k is Gentled "."

draw w is screen "abc\nd" Green

parley step draw 0
`, "x")
	if got != "abc\nd  \n.\n" {
		t.Errorf("got %q, want %q", got, "abc\nd  \n.\n")
	}
}

// `blank` is the screen everyone starts from, and `place` writes on it — which
// is the point of the frame being a Pattern rather than text. A Pattern
// updated through a loop is flat in memory; a string rebuilt per frame is the
// one shape that still grows.
func TestBlankIsAScreenToWriteOn(t *testing.T) {
	got := compileAndRunFromFile(t, "blank.weave", `daes daemar

step w k is Gentled "."

draw w is place (blank 2 3 (paint '.' Plain)) (knot 1 2) (paint '#' Red)

parley step draw 0
`, "x")
	if got != "...\n..#\n.\n" {
		t.Errorf("got %q, want %q", got, "...\n..#\n.\n")
	}
}

// A world threaded through many turns keeps its shape. This is the assertion
// worth having about the loop itself: the step's answer becomes the next turn's
// argument, over and over, and the board carries the marks of every turn before.
//
// What it deliberately does *not* assert is that the loop stays flat in memory,
// because it does not. `place` copies the whole board every frame: the board
// reaches `step` as an ordinary shared argument, and none of the ownership
// analysis reaches across a loop that lives in C. Measured at ~3.4 KB a frame
// for a 10x20 board, exactly one copy. See TODO.md — it is the named next step,
// and a ceiling test here would only pin the wrong number.
func TestAWorldIsThreadedThroughEveryTurn(t *testing.T) {
	got := compileAndRunFromFile(t, "thread.weave", `daes daemar

Game is Game (Pattern Glyph) Earth

step (Game board n) k is ward (gte 40 n)
  Light gives Gentled (air (count (g : eq g (paint '#' Red)) (cells board)))
  Shadow gives Woven (Game (place board (knot (mod n 4) (mod n 10)) (paint '#' Red)) (add n 1))

draw (Game board _) is board

play 0 step draw (Game (blank 4 10 (paint '.' Plain)) 0)
`, "")
	// Forty turns write to (n mod 4, n mod 10), which for n = 0..39 is forty
	// distinct cells, because 4 and 10 are not coprime only up to their gcd —
	// the pair repeats every 20, so twenty cells are written twice.
	if !strings.HasSuffix(got, "20\n") {
		t.Errorf("got %q, want it to end with 20", got[max(0, len(got)-30):])
	}
}

// Half of what a turn allocates goes back with no analysis of the program at
// all: a turn draws, renders what it drew, and throws it away, so the loop
// marks the arena before calling `draw` and releases after rendering. What
// makes it safe for a `draw` that answers part of the world rather than a fresh
// screen is that the world was built before the mark, and a release does not
// reach storage older than the mark it is given.
//
// Twenty thousand frames of a 12x44 screen is a third of a gigabyte of glyphs
// if they are kept. The ceiling is 16 MB.
func TestAGameHandsBackWhatItDrew(t *testing.T) {
	const src = `daes daemar

step f k is
  ward gte 20000 f
    Light  gives Gentled "over"
    Shadow gives Woven (add f 1)

look f k is
  weave lit is eq (mod (add f (col k)) 9) 0
  ward lit
    Light  gives paint '#' Green
    Shadow gives paint ' ' Plain

draw f is warp (k gives look f k) 12 44

play 0 step draw 0
`
	got, done := runCapped(t, "tidy.weave", src, "", 16)
	if !done {
		t.Fatalf("a game did not hand back what it drew:\n%s", got)
	}
	if !strings.HasSuffix(got, "over") {
		t.Errorf("the game did not finish: %q", got[max(0, len(got)-30):])
	}
}

// A game has more than one speed in it — the player moves at one, the walls
// come at another, and neither is the frame rate. Rather than a knob per
// thing, the loop ticks once and hands the step the frame number: `beat n`
// is Light every nth frame, and everything slower than the loop gates on one.
func TestABeatIsEveryNthFrame(t *testing.T) {
	got := compileAndRunFromFile(t, "beat.weave", `daes daemar

step (fast, slow) s is ward gte 12 (tick s)
  Light gives Gentled (join " " [air fast, air slow])
  Shadow gives
    weave slow2 is ward beat 4 s
      Light  gives add slow 1
      Shadow gives slow
    Woven (add fast 1, slow2)

draw w is screen "." Green

play 0 step draw (0, 0)
`, "")
	// Twelve frames run, so `fast` counted twelve; frames 0, 4 and 8 were
	// beats, so `slow` counted three. Every frame was drawn, so the answer is
	// the last line rather than the whole of it.
	if !strings.HasSuffix(got, "12 3\n") {
		t.Errorf("got %q, want it to end with %q", got, "12 3\n")
	}
}

// `noise` is randomness with nowhere to keep state, which is the only kind
// Weave can have — and the better kind for a game. Asking twice about the same
// place answers the same thing, so the wall a program drew is the wall it
// checks you against.
func TestNoiseIsTheSameEveryTimeAndSpreadOut(t *testing.T) {
	got := compileAndRunFromFile(t, "noise.weave", `daes daemar

rolls is span 1 60 as (n : mod (noise 99 n) 6)

join " " [air (eq (noise 99 7) (noise 99 7)), air (len (uniq rolls)), air (all (n : gte 0 n) rolls)]
`, "")
	// The same question twice is the same answer; sixty rolls of a six-sided
	// die land on all six faces; and not one of them is negative, which is
	// what makes `mod` safe to use on what `noise` hands back.
	if got != "Light 6 Light\n" {
		t.Errorf("got %q, want %q", got, "Light 6 Light\n")
	}
}

// The terminal's size is a value, not a verb, so a game says `rows is tall` at
// the top of the file and everything below it is the right size. Under a pipe
// it is 80 by 24 — a size a test can rely on — and the environment overrides
// both, which is how a game is run at a size nobody's window happens to be.
func TestTheTerminalSizeIsAValue(t *testing.T) {
	got := compileAndRunFromFile(t, "size.weave", `daes daemar

join " " [air wide, air tall]
`, "")
	if got != "80 24\n" {
		t.Errorf("got %q, want %q", got, "80 24\n")
	}
}

// A held key repeats at the operating system's rate — the player's setting,
// not the game's — and a loop that took one keypress a frame fell behind by
// the difference. This is the measurement that showed it: sixty keypresses
// waiting, forty frames run. Before the fix the game consumed forty of them,
// one a frame, and would have gone on acting on the rest long after the key
// came up. Now a frame takes everything waiting and keeps the last.
//
// The keys come from a file rather than a pipe. A pipe is filled by a
// goroutine that starts after the program does, and `play 0` runs its forty
// frames as fast as it can, so under a loaded machine every frame could run
// before the first key arrived: "0 of 40" from a full suite run, with nothing
// wrong but the order the two were scheduled in.
func TestAFrameTakesEveryKeyWaitingAndKeepsTheLast(t *testing.T) {
	got := compileAndRunFromFile(t, "lag.weave", `daes daemar

step (moves, seen) s is ward gte 40 (tick s)
  Light gives Gentled (join " " [air moves, "of", air seen])
  Shadow gives
    weave m is ward key s
      Held Up gives add moves 1
      _       gives moves
    Woven (m, add seen 1)

draw w is screen "." Green

play 0 step draw (0, 0)
`, strings.Repeat("\x1b[A", 60))
	if !strings.HasSuffix(got, "1 of 40\n") {
		t.Errorf("got %q, want it to end with %q — sixty keypresses should be one "+
			"move on one frame, not sixty moves spread over sixty",
			got[max(0, len(got)-40):], "1 of 40\n")
	}
}

// And the last is the last: a frame that sees several keys acts on the most
// recent, which is what the player last asked for.
func TestAFrameActsOnTheMostRecentKey(t *testing.T) {
	got := compileAndRunFromFile(t, "recent.weave", `daes daemar

step w s is ward key s
  Held Up    gives Gentled "up"
  Held Down  gives Gentled "down"
  Held Left  gives Gentled "left"
  Stilled    gives Woven w
  _          gives Gentled "other"

draw w is screen "." Green

play 0 step draw 0
`, "\x1b[A\x1b[B\x1b[D")
	if !strings.HasSuffix(got, "left\n") {
		t.Errorf("got %q, want the last of the three keys", got)
	}
}

// `down` is whether a key is *held*, which is not what a terminal reports and
// is what a game needs. A held key repeats at the operating system's rate — the
// player's setting, not the game's — so a game built on keypresses alone moves
// further for a faster keyboard. These are the two ways that is answered.

// The exact one. A terminal that speaks the Kitty keyboard protocol reports
// press, repeat and release as separate events, and then holding a key needs no
// repeats at all: one press, and the key is down until a release says otherwise.
// The protocol's syntax is its own — an event type is a colon sub-parameter —
// so a program fed one through a pipe is being told the same thing a terminal
// would tell it, and that is what makes this testable.
func TestAKeyStaysDownUntilTheTerminalSaysItCameUp(t *testing.T) {
	const src = `daes daemar

step (held, up) s is ward gte 12 (tick s)
  Light gives Gentled (join " " [air held, air up])
  Shadow gives
    weave h is ward down Up s
      Light  gives add held 1
      Shadow gives held
    weave u is ward loosed Up s
      Light  gives add up 1
      Shadow gives up
    Woven (h, u)

draw w is screen "." Green

play 0 step draw (0, 0)
`
	// One press and no release: down for every frame there is, and never
	// loosed. A single keypress, and the game moves for as long as it is held.
	if got := compileAndRunFromFile(t, "held.weave", src, "\x1b[1;1:1A"); !strings.HasSuffix(got, "12 0\n") {
		t.Errorf("a key pressed and not released: got %q, want it to end with %q",
			got[max(0, len(got)-20):], "12 0\n")
	}
	// Pressed and released before the first frame was read: down for none of
	// it, and loosed exactly once.
	if got := compileAndRunFromFile(t, "loosed.weave", src, "\x1b[1;1:1A\x1b[1;1:3A"); !strings.HasSuffix(got, "0 1\n") {
		t.Errorf("a key pressed and released: got %q, want it to end with %q",
			got[max(0, len(got)-20):], "0 1\n")
	}
}

// The measured one, for every terminal that will not say. A key is held until
// its repeats stop, and how long that is has to be worked out rather than
// assumed — a wait long enough to cover the operating system's initial delay
// would leave half a second of movement after the player let go. Counted in
// frames, which is the clock the loop already has, so this is exactly as
// deterministic as everything else here.
func TestWithoutReleasesAKeyIsHeldUntilItsRepeatsStop(t *testing.T) {
	got := compileAndRunFromFile(t, "latch.weave", `daes daemar

step (held, up) s is ward gte 12 (tick s)
  Light gives Gentled (join " " [air held, air up])
  Shadow gives
    weave h is ward down Up s
      Light  gives add held 1
      Shadow gives held
    weave u is ward loosed Up s
      Light  gives add up 1
      Shadow gives up
    Woven (h, u)

draw w is screen "." Green

play 0 step draw (0, 0)
`, "\x1b[A")
	// One arrow in the old encoding, which carries no event type. The key is
	// down for the frame it arrived on and the three after it, and comes up on
	// the frame after that.
	if !strings.HasSuffix(got, "4 1\n") {
		t.Errorf("got %q, want it to end with %q", got[max(0, len(got)-20):], "4 1\n")
	}
}

// compileAndRunFromFile is compileAndRun with the input already in a file, so
// that all of it is waiting before the program's first read.
func compileAndRunFromFile(t *testing.T, name, src, input string) string {
	t.Helper()
	requireCC(t)
	dir := t.TempDir()
	bag := diag.New(name, src)
	res, err := build.Compile(name, src, build.Options{Output: filepath.Join(dir, "program")}, bag)
	if err != nil {
		t.Fatalf("compiling %s failed: %v\n%s", name, err, bag)
	}
	in := filepath.Join(dir, "input")
	if err := os.WriteFile(in, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cmd := exec.Command(res.Executable)
	cmd.Stdin = f
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("running %s failed: %v\nstderr: %s", name, err, errOut.String())
	}
	return out.String()
}
