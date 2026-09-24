package check

import "testing"

// `daes daemar` brings a built-in module's vocabulary into a file. What the
// word is for is that the vocabulary is *not there* until it is written: the
// game verbs take the terminal apart and put it back, and a program that has
// not said it wants that should not reach them by spelling one right.

func TestAModuleBringsItsVerbsIn(t *testing.T) {
	ok(t, "daes daemar\n\nblank 3 3 (paint '#' Red)\n")
}

func TestWithoutTheImportTheVerbsAreNotThere(t *testing.T) {
	fails(t, "blank 3 3 (paint '#' Red)\n", "cannot find `blank`")
}

// Nor its types and constructors, which is the half that would otherwise leak:
// a name like `Red` is short enough to be somebody's own constructor.
func TestWithoutTheImportTheConstructorsAreNotThere(t *testing.T) {
	fails(t, "air Red\n", "cannot find constructor `Red`")
}

// A file may declare its own `Red` when it has not asked for the module, and
// the module is what takes the name away.
func TestAProgramMayUseTheNamesAModuleWouldHaveTaken(t *testing.T) {
	ok(t, "Colour is Red | Green\n\nward Red (Red gives 1) (Green gives 2)\n")
}

// The module's types are types, so a signature may name one and a ward over one
// is checked for coverage like any other.
func TestAModuleTypeIsAnOrdinaryType(t *testing.T) {
	ok(t, `daes daemar

move :: Key -> Earth
move k is ward k
  Up gives 1
  Down gives 2
  _ gives 0

move Up
`)
}

func TestAWardOverAModuleTypeIsCheckedForCoverage(t *testing.T) {
	fails(t, "daes daemar\n\nward Up (Up gives 1) (Down gives 2)\n",
		"does not handle every case")
}

// A name that is not a module says so, and suggests the one it is nearest.
func TestAnUnknownModuleIsReported(t *testing.T) {
	fails(t, "daes deamar\n\n3\n", "there is no built-in module called `deamar`")
}

func TestAnUnknownModuleSuggestsTheRealOne(t *testing.T) {
	fails(t, "daes deamar\n\n3\n", "daemar")
}

// Asking twice is a mistake worth naming rather than a no-op, because the
// second one reads as though it brought something the first did not.
func TestAskingForAModuleTwiceIsReported(t *testing.T) {
	fails(t, "daes daemar\ndaes daemar\n\n3\n", "asked for twice")
}

// The loops take the two pure functions and nothing else, which is what keeps
// everything the program wrote pure. Getting the shape wrong is an ordinary
// type error rather than anything special.
func TestTheLoopsTakeAStepAndADraw(t *testing.T) {
	ok(t, `daes daemar

step w k is ward k
  Escape gives Gentled "bye"
  _ gives Woven (add w 1)

draw w is blank 2 2 (paint '#' Green)

parley step draw 0
`)
}

// A ticking game is handed a `Hold Key`, because a frame may pass with nothing
// pressed; a waiting one is handed a Key it can rely on. Swapping the two is
// caught.
func TestATickingStepIsHandedAHold(t *testing.T) {
	fails(t, `daes daemar

step w k is ward k
  Escape gives Gentled "bye"
  _ gives Woven w

draw w is blank 2 2 (paint '#' Green)

play 30 step draw 0
`, "")
}

// A file may define a name the module also brings, and its own wins. This is
// not a nicety: `wide` and `tall` are short enough that a program that asked
// for the module for the loop's sake will already have used one for something
// of its own, and finding out that asking for a game module broke a definition
// three screens down would be a poor trade.
func TestAFileMayDefineANameTheModuleBrings(t *testing.T) {
	ok(t, "daes daemar\n\nwide is 44\n\nblank 3 wide (paint '#' Red)\n")
}

// The frame a ticking step is handed is read rather than taken apart, so that
// it can learn something new without every game changing shape — but it is an
// ordinary constructor underneath, and matching one works like anything else.
func TestAFrameIsReadWithItsVerbs(t *testing.T) {
	ok(t, `daes daemar

step w s is ward beat 4 s
  Light  gives Woven (add w (tick s))
  Shadow gives ward key s
    Held Escape gives Gentled "bye"
    _           gives Woven w

draw w is screen (air w) Green

play 30 step draw 0
`)
}
