# Counting climbs

A first puzzle, solved a line at a time: read a list of numbers, compare each
with the one before it, and count. Along the way: reading input, pairs,
sliding windows, and the trace that shows what every line came to.

## The puzzle

A probe dropped into the sea reports its depth once a second, one number per
line. **Part one:** how many readings are deeper than the reading before? Then
**part two:** the readings are noisy, so compare sums of three readings in a
row instead — how many of those sums are bigger than the sum before?

Here is a small sample, the kind a puzzle gives you to check against:

```
120
125
123
130
141
139
150
155
```

Reading it by hand, the climbs are 120→125, 123→130, 130→141, 139→150 and
150→155: five of them.

Every program below runs on that sample. The value at the end of each line is
the **trace** — what that line's definition came to when the program ran.
Change the program or the input, and the trace follows.

## Step 1: read the numbers

`Source` is the whole input, as text. `lines` splits it, and `earth` reads a
whole number out of a line.

```input
120
125
123
130
141
139
150
155
```

```weave
depths is Source through lines as earth as otherwise 0

depths
```

```
120
125
123
130
141
139
150
155
```

Read the first line left to right: take `Source`, split it into `lines`, read
each `as earth`. A line might not be a number, so `earth` answers a *Hold* —
`Held 120`, or `Stilled` when there is no number — and `as otherwise 0` takes
each one out, with 0 standing in for anything that was not a number. Weave has
no null, so the "what if it is missing" question is asked right where the
value is read.

`through` feeds the value on its left to the verb on its right, as its last
argument. `as` is the same, but applies the verb to every element.

## Step 2: pair each reading with the next

`pairs` turns a list into its neighbouring pairs:

```input
120
125
123
130
```

```weave
depths is Source through lines as earth as otherwise 0

steps is pairs depths

steps
```

```
(120, 125)
(125, 123)
(123, 130)
```

A pair is a *Twine*: `(a, b)`. Four readings make three pairs. A list left bare
at the end of a program prints one element per line; the trace beside it shows
the whole list at once.

## Step 3: count the climbs

A climb is a pair whose second number is bigger than its first. `count` takes
a test and a list, and says how many elements pass:

```input
120
125
123
130
141
139
150
155
```

```weave
depths is Source through lines as earth as otherwise 0

climbs is depths through pairs through count (lt latter former)

climbs
```

```
5
```

`(lt latter former)` is a small function written without naming its argument.
Inside the brackets, `former` and `latter` are the two halves of the pair the
function is handed. The comparison verbs read the way the pipeline does —
**data last** — so `lt latter former` asks "is `former` less than `latter`?",
just as `sift (lt 10)` keeps the elements less than 10.

If you prefer names, `((a, b) gives lt b a)` is the same function: `gives`
separates a lambda's parameters from its body, and `(a, b)` takes the pair
apart.

That is part one.

## Step 4: windows of three

Part two compares sums of three readings in a row. `windows 3` is every run of
three neighbours, and `as sum` adds each one up:

```input
120
125
123
130
141
139
150
155
```

```weave
depths is Source through lines as earth as otherwise 0

totals is depths through windows 3 as sum

totals
```

```
368
378
394
410
430
444
```

## Step 5: both parts

Now part two is part one again, on the sums. Make the counting a function and
use it twice:

```input
120
125
123
130
141
139
150
155
```

```weave
depths is Source through lines as earth as otherwise 0

rises xs is xs through pairs through count (lt latter former)

part1 is rises depths

part2 is depths through windows 3 as sum through rises

[part1, part2]
```

```
5
5
```

A definition with a parameter, `rises xs`, is a function; the trace shows its
type instead of a value, since it has none until it is called. It works on a
list of anything that can be compared, which is what `where Eq or Ord a` says.

Try changing a number in the input so that a window of three gets smaller, and
watch `part2` drop.

## What you used

| verb | does | elsewhere |
| :--- | :--- | :--- |
| `lines` | split text into lines | `str.splitlines` |
| `earth` | read a whole number, as a Hold | `int()` |
| `otherwise` | the value in a Hold, or a default | `?? 0` |
| `pairs` | neighbouring pairs | `zip(xs, xs[1:])` |
| `windows n` | every run of n neighbours | sliding window |
| `count` | how many pass a test | `sum(1 for …)` |
| `sum` | add them up | `sum` |

Next: [the tallest stacks](tallest-stacks.html), where the input comes in
blocks.
