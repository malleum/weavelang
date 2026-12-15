# A tiny machine

The input is a program for a made-up machine, and the puzzle is to run it.
Along the way: your own types, records with named fields, matching on
constructors, and a loop that runs until it decides to stop.

## The puzzle

The machine has one register, `acc`, starting at 0, and a program counter `pc`
starting at the first instruction. There are three instructions:

- `add n` adds n to `acc`, then moves to the next instruction;
- `jmp n` jumps n instructions (backwards when n is negative);
- `nop n` does nothing and moves on.

The program below never ends: it loops for ever. **Part one:** just before any
instruction would run a second time, what is in `acc`?

```
add 1
nop 0
jmp 3
add 5
jmp -1
add 10
jmp -4
add 100
```

## Step 1: a type for instructions

An instruction is one of three things, each carrying a number. That is a type
with three **constructors**:

```weave
Op is Add Earth | Jmp Earth | Nop Earth

[Add 1, Jmp (neg 2), Nop 0]
```

```
Add 1
Jmp -2
Nop 0
```

A line starting with a capital declares a type: `Op is` and then the
alternatives, separated by `|`, which reads as "or".

## Step 2: read the program

`words` splits a line into its words. Read the first to decide which
instruction, and the number out of the rest. `ward` matches a value against
patterns, one arm per line — `match` or `switch` elsewhere:

```input
add 1
nop 0
jmp 3
add 5
jmp -1
add 10
jmp -4
add 100
```

```weave
Op is Add Earth | Jmp Earth | Nop Earth

read line is
  weave n is line through earths through first else 0
  ward line through words through first else ""
    "add" gives Add n
    "jmp" gives Jmp n
    _     gives Nop n

program is Source through lines as read

program
```

```
Add 1
Nop 0
Jmp 3
Add 5
Jmp -1
Add 10
Jmp -4
Add 100
```

`weave n is …` names a value inside a definition — `let` elsewhere. `earths`
reads every whole number in the line, minus signs included, and `first` takes
the first of them.

## Step 3: the machine's state

The machine is a program counter, an accumulator, and the instructions already
run. A **record** holds them, with each field named:

```weave
Cpu is Cpu (pc Earth) (acc Earth) (seen (Circle Earth))

boot is Cpu (pc is 0) (acc is 0) (seen is circle [])

later is boot through twist acc (add 5) through twist pc inc

[pc later, acc later]
```

```
1
5
```

Each field is also a function that reads it: `pc later` is `later`'s program
counter. `twist acc (add 5)` hands back a copy with `acc` changed by a
function; `mend acc 7` would set it outright. A `Circle` is a set — `seen`
will hold every `pc` that has run.

## Step 4: one step

A step runs the instruction at `pc`. It either stops — because `pc` is in
`seen` — or hands back the next state. That choice is a **Weaving**: `Woven`
to go on, `Gentled` with an answer to stop. `churn step start` runs `step`
until it answers `Gentled`:

```input
add 1
nop 0
jmp 3
add 5
jmp -1
add 10
jmp -4
add 100
```

```weave
Op is Add Earth | Jmp Earth | Nop Earth

Cpu is Cpu (pc Earth) (acc Earth) (seen (Circle Earth))

read line is
  weave n is line through earths through first else 0
  ward line through words through first else ""
    "add" gives Add n
    "jmp" gives Jmp n
    _     gives Nop n

program is Source through lines as read

step c is
  weave here is c through twist seen (insert this (pc c))
  ward nth (pc c) program
    _ where member (seen c) (pc c) gives Gentled (acc c)
    Held (Add n) gives Woven (here through twist acc (add n) through twist pc inc)
    Held (Jmp n) gives Woven (here through twist pc (add n))
    Held (Nop _) gives Woven (here through twist pc inc)
    Stilled      gives Gentled (acc c)

part1 is churn step (Cpu (pc is 0) (acc is 0) (seen is circle []))

part1
```

```
11
```

Read the arms top to bottom; the first that matches wins.

- `_ where member (seen c) (pc c)` matches anything, but only when the guard
  after `where` holds: this `pc` has run before. Stop, and answer `acc`.
- `Held (Add n)` matches when `nth` found an `Add` at `pc`, and names its
  number `n`.
- `Stilled` is `pc` off the end of the program: it finished, so stop there
  too.

`nth` answers a Hold because `pc` might be off the end, and the `ward` has to
say what happens then — the compiler refuses a `ward` that misses a case.

Following it by hand: `add 1` makes `acc` 1, `nop 0` moves on, `jmp 3` lands
on `add 10` (`acc` is 11), and `jmp -4` goes back to the `jmp 3`, which has run
already — so the machine stops with 11. `add 5` and `add 100` never run. Change
the `jmp -4` to `jmp 1` in the input, and the program runs off the end instead:
the `Stilled` arm answers.

## What you used

| word | does | elsewhere |
| :--- | :--- | :--- |
| `Op is A … \| B …` | declare a type | `enum`, tagged union |
| `Cpu (pc Earth) …` | a record with named fields | `struct`, `dataclass` |
| `twist f`, `mend v` | change a field, in a copy | `dataclasses.replace` |
| `ward` | match on patterns | `match` |
| `where` | a guard on an arm | `case x if …` |
| `weave n is` | a local name | `let` |
| `churn` | loop until the step says stop | `while` with a result |
| `Woven` / `Gentled` | go on / stop with an answer | `Continue` / `Break` |
| `circle`, `insert`, `member` | a set | `set()`, `add`, `in` |

That is the end of the walkthroughs. From here: the [puzzle shapes](../guide/puzzles.html)
page maps the kind of puzzle you have to the verbs that solve it, and the
[reference](../reference.html) has every verb with an example to run.
