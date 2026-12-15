# The tallest stacks

Input that comes in groups: blocks of numbers separated by blank lines. Along
the way: `blocks`, functions written inline, sorting, and taking the largest.

## The puzzle

A warehouse lists its stacks of crates. Each stack is a block of lines, one
crate's weight per line, and a blank line separates one stack from the next.
**Part one:** how heavy is the heaviest stack? **Part two:** what do the three
heaviest stacks weigh together?

```
4
9
2

12

5
5
5

1
1

7
8
```

## Step 1: split the input into stacks

`blocks` splits text at the blank lines:

```input
4
9
2

12

5
5
5

1
1

7
8
```

```weave
stacks is Source through blocks

stacks through len
```

```
5
```

The trace shows each block as text, newlines and all: `["4\n9\n2" "12" …]`.
Five stacks.

## Step 2: weigh each stack

Each block is its own small input: split it into lines, read each number, add
them up. That is a pipeline, and a pipeline can be the function `as` applies
to every block — written in brackets, with `this` standing for the block:

```input
4
9
2

12

5
5
5

1
1

7
8
```

```weave
stacks is Source through blocks

weights is stacks as (lines this as earth as otherwise 0 through sum)

weights
```

```
15
12
15
2
15
```

`(lines this as earth as otherwise 0 through sum)` is a function of one
argument. Weave has a few words for the arguments of a function you did not
bother to name: `this` is the first, `that` the second, and `former` and
`latter` the two halves of a pair, which you met in
[the first walkthrough](counting-climbs.html). With a name it is
`(block gives lines block as earth as otherwise 0 through sum)` — the same
function.

## Step 3: the heaviest

`high` is the largest element. Like everything that might not have an answer —
an empty list has no largest — it answers a Hold, and `else` gives the value
for when there is none:

```input
4
9
2

12

5
5
5

1
1

7
8
```

```weave
weights is Source through blocks as (lines this as earth as otherwise 0 through sum)

heaviest is weights through high else 0

heaviest
```

```
15
```

`else` is `otherwise` written the other way round: `h else 0` is
`otherwise 0 h`. Use whichever reads better where it is.

## Step 4: the three heaviest

`top 3` is the three largest, largest first. Sum them and that is part two:

```input
4
9
2

12

5
5
5

1
1

7
8
```

```weave
weights is Source through blocks as (lines this as earth as otherwise 0 through sum)

part1 is weights through high else 0

part2 is weights through top 3 through sum

[part1, part2]
```

```
15
45
```

Three stacks tie at 15, and `top` keeps all three.

## A second way to write it

`sort` and `unwind` (reverse) and `take` say the same thing in three steps,
which is how you might write it in another language. The trace shows each
stage of a pipeline written across lines — try running this one:

```input
4
9
2

12

5
5
5

1
1

7
8
```

```weave
weights is Source through blocks as (lines this as earth as otherwise 0 through sum)

part2 is
  weights
    through sort
    through unwind
    through take 3
    through sum

part2
```

```
45
```

## What you used

| verb | does | elsewhere |
| :--- | :--- | :--- |
| `blocks` | split text at blank lines | `s.split("\n\n")` |
| `as f` | apply f to every element | `map` |
| `this` | the argument of an unnamed function | `lambda x:` |
| `high` | the largest, as a Hold | `max` |
| `else d` | the value, or d | `?? d` |
| `top n` | the n largest, largest first | `heapq.nlargest` |
| `sort`, `unwind`, `take` | sort, reverse, take the first n | |

Next: [overlapping shifts](overlapping-shifts.html), where each line holds two
ranges.
