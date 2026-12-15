# Writing a game with `daes daemar`

Daes Dae'mar is the Game of Houses, and it is also the name of Weave's terminal
game module: a loop, a screen of coloured Fires, and what the player pressed.

This builds a game from nothing, one piece at a time. Every numbered block runs
— the test suite compiles them and checks what they print — so anything here you
can paste into a file and try.

Start with the line that makes any of it visible:

```weave
daes daemar

"the module is in scope"
```

```
the module is in scope
```

`daes NAME` on a line of its own brings a built-in module's vocabulary into the
file. It is not an import: there is no file to look for, no path to resolve
and no order to work out. What it buys is not namespacing — Weave has one flat
vocabulary and this does not change that — but **consent**. The verbs below take
the terminal apart and put it back, and a program that has not said it wants
that should not reach them by spelling one right.

Leave the line out and `play` is simply not a name:

```weave-part
play 20 step draw 0
```

> the checker answers: there is no such verb as `play`

## 1. The one decision

**The module owns the loop.** You write two ordinary pure functions and hand both
to one verb:

- a **step**, from your world and what happened to the next world;
- a **draw**, from your world to the screen to show for it.

Nothing you write is impure, so every guarantee the language makes about your
code still holds. And the ordering problem that sinks a naive set of impure
verbs — does `draw` happen before `key`, or after? — never arises, because only
one verb does impure things and it knows the order.

Here is a whole game:

```weave
daes daemar

step w s is Gentled "goodbye"

draw w is screen "hello" Green

play 0 step draw 0
```

```
hello
goodbye
```

`play` drew the world (`hello`), looked for a key, and called the step. The step
answered `Gentled "goodbye"`, so the game stopped and the reason it gave is what
the program printed.

That answer is a `Weaving`, the same shape `gentle` has:

- `Woven world` — carry on, with this as the next world.
- `Gentled reason` — stop, and this is why.

The `0` at the end is the world you start with. It can be anything at all: a
number, a Twine, a type you declared. `play`'s first argument is the frame rate;
`0` means "as fast as you can", which is what a test wants and what a game does
not.

## 2. What a screen is

A screen is a `Pattern Glyph` — an ordinary Weave Pattern whose cells are
glyphs. That is worth saying plainly, because it means every Pattern verb the
prelude already has works on it. There are three ways to build one.

**From text**, which is the quickest and is what a title card or a scoreboard
wants:

```weave
daes daemar

step w s is Gentled "done"

draw w is screen "ab\ncd" Green

play 0 step draw 0
```

```
ab
cd
done
```

Short lines are padded to the longest, because a Pattern is rectangular and text
is not.

**Empty, and then written on.** `blank` makes a screen of one glyph and `place`
— the prelude's own Pattern verb — puts a cell somewhere:

```weave
daes daemar

step w s is Gentled "done"

draw w is place (blank 3 5 (paint '.' Plain)) (knot 1 2) (paint '@' Yellow)

play 0 step draw 0
```

```
.....
..@..
.....
done
```

**Worked out from the coordinates**, with `warp`. This is the one most games
want: rather than writing cells one at a time, say what the cell at each knot
*is*.

```weave
daes daemar

tile k is
  ward eq (row k) (col k)
    Light  gives paint '#' Cyan
    Shadow gives paint '.' Plain

draw w is warp (tile this) 3 5

step w s is Gentled "done"

play 0 step draw 0
```

```
#....
.#...
..#..
done
```

`this` stands for the argument of the brackets closest to it, so `warp (tile
this) 3 5` reads "warp a 3 by 5 Pattern whose cell is `tile` of the knot". When
the knot has to go somewhere nested, name it instead — `warp (k : glyph '#' White
(behind k)) 1 3` — because a `this` inside an inner bracket group belongs to
*that* group.

And because a screen is a Pattern, you can read one back:

```weave
daes daemar

board is place (blank 2 3 (paint '.' Plain)) (knot 0 1) (paint '#' Red)

walls is count (eq this (paint '#' Red)) (cells board)

air walls
```

```
1
```

## 3. Colour

A `Glyph` is a Fire, the colour it is drawn in, and the colour behind it. `paint`
builds one over whatever was already there:

```weave-part
paint '@' (Bright Yellow)
```

A `Hue` is one of the eight a terminal has had since it was a teleprinter —
`Black`, `Red`, `Green`, `Yellow`, `Blue`, `Purple`, `Cyan`, `White` — plus two
more that earn their place. `Bright h` is any of them brighter, which keeps the
set small enough to `ward` over instead of naming sixteen. `Plain` is *whatever
this terminal was already using*, which is what a background usually wants and
what a program should not have to guess.

```weave
daes daemar

warm is [Red, Yellow, Bright Red]

tile k is paint '#' (nth (col k) warm else Plain)

draw w is warp (tile this) 1 3

step w s is Gentled "three warm cells"

play 0 step draw 0
```

```
###
three warm cells
```

When the background matters, `glyph` takes both:

```weave
daes daemar

behind k is nth (col k) [Red Green Blue] else Plain

draw w is warp (k gives glyph '#' (Bright White) (behind k)) 1 3

step w s is Gentled "a bright hash on three backgrounds"

play 0 step draw 0
```

```
###
a bright hash on three backgrounds
```

**Notice what the output does not have.** No escape sequences. Colour is written
only when standard output is a terminal, raw mode is entered only when standard
input is one, and the alternate screen likewise — so the same program that
paints a screen at a terminal writes plain text down a pipe. That was a design
constraint rather than an afterthought: a game that can only be run by hand is a
game nobody can put in a suite, and it is why every example on this page can be
checked.

## 4. A world that changes

The step's answer becomes the next turn's world. That is the whole of how a game
holds state — there is no other place to put it, and no need for one.

```weave
daes daemar

Run is Run Earth

step (Run n) s is
  ward gte 3 n
    Light  gives Gentled (join "" ["counted to ", air n])
    Shadow gives Woven (Run (add n 1))

draw (Run n) is screen (air n) (Bright Cyan)

play 0 step draw (Run 0)
```

```
0
1
2
3
counted to 3
```

The world is a type you declared, matched apart in the step's parameter like any
other. Keep it small: a world of numbers with the screen worked out per frame
runs for ever in one megabyte, while a board threaded through the world and
rebuilt every frame copies itself every frame.

## 5. Two loops

There are two, and they differ in one thing: what a turn is.

**`parley` waits.** No turn begins until a key arrives, so its step is handed a
`Key` it can rely on. This is what a turn-based game wants — a roguelike, a
puzzle, anything where nothing happens until you act.

```weave-part
step w k is
  ward k
    Up     gives Woven (north w)
    Down   gives Woven (south w)
    Escape gives Gentled "you stopped"
    _      gives Woven w

parley step draw start
```

**`play` ticks.** A frame happens whether or not anything was pressed, so its
step is handed a `Sense` — the frame — and what was pressed may be nothing.

A turn-based game that grows a clock changes one line.

## 6. Reading a frame

`key s` is what was pressed, as a `Hold`, because a ticking frame may pass in
silence:

```weave
daes daemar

step w s is
  ward key s
    Held Escape gives Gentled "you quit"
    Held _      gives Gentled "you pressed something else"
    Stilled     gives
      ward gte 2 (tick s)
        Light  gives Gentled "nobody was there"
        Shadow gives Woven w

draw w is screen "waiting" Plain

play 0 step draw 0
```

```
waiting
waiting
waiting
nobody was there
```

`tick s` is which frame this is, counting from 0.

A `Sense` is a constructor rather than a pair on purpose: it can learn something
new — which keys are down, how long they have been — without every game's step
changing shape. Read it with its verbs rather than taking it apart.

## 7. More than one speed

Here is the problem that decides how a game is built. **A game has more than one
speed in it.** The player moves at one, the walls come at another, and neither of
them is the frame rate. Run everything at the frame rate and you get a game where
the obstacle arrives faster than anybody could dodge it.

The answer is not a rate per thing. It is **one clock and a way to count it**:
let the loop tick as fast as the fastest part of the game needs, and gate
everything slower on a beat.

`beat n s` is Light once every n frames.

```weave
daes daemar

Run is Run Earth Earth

step (Run fast slow) s is
  ward gte 5 (tick s)
    Light  gives Gentled (join " " ["fast", air fast, "slow", air slow])
    Shadow gives
      weave slow2 is
        ward beat 3 s
          Light  gives add slow 1
          Shadow gives slow
      Woven (Run (add fast 1) slow2)

draw w is screen "." Plain

play 0 step draw (Run 0 0)
```

```
.
.
.
.
.
.
fast 5 slow 2
```

Six frames ran; three of them — 0, 3 and 6 — were beats, and two of those fell
before the game stopped.

What this buys is that playability becomes arithmetic you can check. If walls
come every `spacing` columns at one column per `creep` frames, you get `spacing`
times `creep` frames to cross `rows` rows. Make that comfortably true and the
game is fair; get it wrong and no amount of skill will save the player.

**Drawing needs no rate at all.** A frame identical to the one before it is
already on the screen, so the module compares and does not write it again. A game
may tick as fast as its fastest part needs and only pays for the frames that
differ. Under a pipe every frame is written, because there each one is the record
of a turn and a test that ran twenty turns wants twenty of them.

## 8. Holding a key

This is the part that will bite you if nobody says it out loud.

**A terminal reports keys going down and nothing else.** There is no key-up in a
TTY. A held key produces the operating system's auto-repeat — one press, then 250
to 600 ms of silence, then a stream at 20 to 40 a second — and every one of those
numbers is the *player's* setting, not your game's. So a game that moves you once
per keypress moves further for a player whose keyboard repeats faster. That is a
difference in hardware wearing the clothes of a difference in skill.

`down k s` is whether a key is being **held**, and it is the answer to that:

```weave
daes daemar

step w s is
  ward gte 3 (tick s)
    Light  gives Gentled (join " " ["up was held on", air w, "frames"])
    Shadow gives
      ward down Up s
        Light  gives Woven (add w 1)
        Shadow gives Woven w

draw w is screen "." Plain

play 0 step draw 0
```

```
.
.
.
.
up was held on 0 frames
```

Nothing was pressed, so nothing was held. At a terminal, holding the up arrow
answers Light on every frame you hold it, and how well it does that depends on
what your terminal will admit to.

**Where the terminal can say.** kitty, ghostty, foot, WezTerm and recent
Alacritty, iTerm2 and Konsole speak the Kitty keyboard protocol, which reports
press, repeat and release as separate events. The module asks at startup and puts
the terminal back the way it found it on the way out. Where it answers, `down` is
exact — one press with no repeats at all keeps you moving for as long as you hold
it, and `loosed k s` is Light on the one frame the key came up.

**Where it cannot**, a key is held until its repeats stop, and how long that is is
measured rather than assumed. The first gap a held key produces is the initial
delay and not the repeat rate, so it takes three sightings before the rate means
anything; three of the measured gaps is the window. It is counted in frames,
which is the clock the loop already has.

You write the same thing either way. Measured through a real terminal at 20
frames a second, holding a key for the same length of time:

| repeat rate | frames moved by `down` | by `key` |
| :--- | ---: | ---: |
| 30 a second | 17 | 14 |
| 10 a second | 17 | 8 |

The right-hand column is the problem. The left-hand one is it gone.

Use `key` for things that happen once — a quit, a jump, a menu choice — and
`down` for things that happen while you hold.

## 9. Randomness with nowhere to keep it

Weave has nowhere to hide a generator's state, and does not need one. `noise seed
n` is a hash of *where you are*: nothing is threaded through the world, and asking
twice about the same place answers the same thing.

```weave
daes daemar

rolls is span 0 7 as (n gives mod (noise 1_234 n) 10)

join " " (rolls as air)
```

```
2 5 8 4 7 4 7 7
```

That last property is the one that matters in a game. `gapat c` for a column
answers the same row when you draw the wall and when you check whether the player
hit it — so the wall you can see is the wall you hit. A generator threaded
through the world would have to be advanced in exactly the same order by both,
and would be a bug waiting to happen.

Change the seed and you get a different course, the same one every time. The
answer is never negative, so `mod` on it behaves.

## 10. Fitting the terminal

`wide` and `tall` are the terminal's size. They are *values* rather than verbs, so
a file says what size it is at the top and everything below it is right:

```weave
daes daemar

join " " [air wide, air tall]
```

```
80 24
```

80 by 24 is what they answer under a pipe — what a terminal was before there was
a way to ask, and a size every test can rely on. `WEAVE_COLS` and `WEAVE_ROWS`
override both, which is how a game is run at a size nobody's window happens to
be:

```text
WEAVE_COLS=44 WEAVE_ROWS=14 weave run catch.weave
```

They are read once, so they are the same number all the way down the file.
`min 60 wide` is the usual shape: no wider than the game wants, no wider than the
window has.

## 11. The whole thing

Stars fall; move under them and catch them. Everything above is in here.

```weave
daes daemar

height is min 20 tall

breadth is min 60 wide

# Change this and you get a different sky, the same one every time.
seed is 7

# The loop's rate, and how many of its frames a star takes to fall one row. You
# move on every frame; the star moves on every fourth. That ratio is the game.
pulse is 20

fall is 4

# Where you are, how far the star has fallen, which star it is, and how many you
# have caught.
Sky is Sky Earth Earth Earth Earth

dropat n is mod (noise seed n) breadth

# You move while the key is held, not once per keypress, so the game plays the
# same on a slow keyboard as on a fast one.
moved you s is
  ward down Left s
    Light  gives max 0 (sub you 1)
    Shadow gives
      ward down Right s
        Light  gives min (sub breadth 1) (add you 1)
        Shadow gives you

step (Sky you at n caught) s is
  weave you2 is moved you s
  weave at2 is
    ward beat fall s
      Light  gives add at 1
      Shadow gives at
  weave landed is gte (sub height 1) at2
  weave got is and landed (eq you2 (dropat n))
  weave caught2 is
    ward got
      Light  gives add caught 1
      Shadow gives caught
  ward key s
    Held Escape gives
      Gentled (join "" ["you caught ", air caught, " of ", air n])
    _ gives
      ward landed
        Light  gives Woven (Sky you2 0 (add n 1) caught2)
        Shadow gives Woven (Sky you2 at2 n caught)

look (Sky you at n _) k is
  weave star is and (eq (row k) at) (eq (col k) (dropat n))
  ward star
    Light  gives paint '*' (Bright Yellow)
    Shadow gives
      ward and (eq (row k) (sub height 1)) (eq (col k) you)
        Light  gives paint 'U' (Bright Cyan)
        Shadow gives paint ' ' Plain

draw w is warp (look w this) height breadth

play pulse step draw (Sky (div breadth 2) 0 0 0)
```

Forty lines, and not one of them is impure. `examples/snake.weave` is the same
shape with walls instead of stars.

## 12. Testing a game

Everything above about pipes adds up to this: a game is an ordinary program that
reads keystrokes from standard input and writes frames to standard output, so it
tests like one.

Put the keystrokes in a `.in` file beside the program and the frames it should
draw in a `.out`, and `weave test` runs it. An arrow is the three bytes `ESC [ A`;
`ESC` alone is the escape key.

```text
weave test catch.weave
```

Two things make a transcript stable. Set `WEAVE_COLS` and `WEAVE_ROWS`, so the
recording does not depend on the window it was made in. And end the input with
whatever your game quits on — a ticking game whose input runs out sees quiet
frames for ever, so something has to stop it.

## The whole vocabulary

Types:

| | |
| :--- | :--- |
| `Hue` | `Plain`, the eight, and `Bright h` |
| `Glyph` | `glyph fire colour behind`; `paint` for the common case |
| `Key` | `Up` `Down` `Left` `Right` `Enter` `Space` `Escape` `Stroke c` |
| `Sense` | what a ticking frame knows; read it with the verbs below |

Verbs:

| | |
| :--- | :--- |
| `play fps step draw world` | the loop that ticks |
| `parley step draw world` | the loop that waits for a key |
| `blank rows cols g` | a screen of one glyph, to write on |
| `paint fire hue` | one cell, over whatever was behind it |
| `screen text hue` | a screen out of text, lines padded |
| `key s` | what was pressed this frame, as a `Hold Key` |
| `tick s` | which frame this is |
| `beat n s` | Light once every n frames |
| `down k s` | whether that key is being held |
| `loosed k s` | whether that key came up this frame |
| `noise seed n` | a shuffled non-negative number, the same for the same pair |
| `wide` / `tall` | the terminal's size, read once |

The prelude's own Pattern verbs work on a screen because a screen is one:
`place` writes a cell, `cell` reads one, `cells` is all of them, `warp` builds one
from its knots, `knots` lists them. `weave verbs` prints the rest, and hovering
any of these in an editor gives its arguments one to a line.
