# Overlapping shifts

Each line holds two ranges, and the question is how they sit against each
other. Along the way: pulling numbers out of a line, Twines, taking a value
apart with a pattern, and the range verbs.

## The puzzle

Two guards share a watchtower. For each night the rota gives the hours each
guard is on duty, as two inclusive ranges: `2-6,4-8` means the first guard
works hours 2 to 6 and the second hours 4 to 8. **Part one:** on how many
nights is one guard's shift entirely inside the other's? **Part two:** on how
many nights do the shifts overlap at all?

```
2-4,6-8
2-3,4-5
5-7,7-9
2-8,3-7
6-6,4-6
2-6,4-8
```

## Step 1: read the ranges

`spans` reads every `a-b` in a line as a Twine `(a, b)`. A night is a line, so
each night becomes a list of two ranges:

```input
2-4,6-8
2-3,4-5
5-7,7-9
```

```weave
nights is Source through lines as spans

nights
```

```
[(2, 4) (6, 8)]
[(2, 3) (4, 5)]
[(5, 7) (7, 9)]
```

`spans` knows that the dash in `2-4` is a range and not a minus sign. When you
want every number in a line, minus signs included, the verb is `earths`.

## Step 2: does one range hold the other?

`within outer inner` asks whether `outer` holds all of `inner`. A night is a
pair of ranges, so test it both ways round. A function can take its argument
apart right where it names it — `[a b]` matches a list of exactly two:

```input
2-4,6-8
2-3,4-5
5-7,7-9
2-8,3-7
6-6,4-6
2-6,4-8
```

```weave
nights is Source through lines as spans

nested [a b] is or (within a b) (within b a)
nested _ is Shadow

part1 is nights through count nested

part1
```

```
2
```

`nested` is written as two **clauses**. The first matches a list of two ranges
and names them; the second, `_`, is everything else. Weave checks that the
clauses cover every case — leave out the second and the compiler will tell you
a list of some other length is not handled. `Light` and `Shadow` are true and
false.

## Step 3: any overlap

`overlaps a b` is Light when two ranges share at least one value:

```input
2-4,6-8
2-3,4-5
5-7,7-9
2-8,3-7
6-6,4-6
2-6,4-8
```

```weave
nights is Source through lines as spans

nested [a b] is or (within a b) (within b a)
nested _ is Shadow

touching [a b] is overlaps a b
touching _ is Shadow

[count nested nights, count touching nights]
```

```
2
4
```

## Step 4: how many hours are covered?

A question the puzzle did not ask, but a later one will: across all the
nights, how many distinct hours does anyone work? Overlapping ranges must not
be counted twice. `mesh` merges a list of ranges into the fewest that cover the
same hours, and `width` is how many values a range holds:

```input
2-4,6-8
2-3,4-5
5-7,7-9
2-8,3-7
6-6,4-6
2-6,4-8
```

```weave
hours is Source through lines through bend spans through unravel

merged is mesh hours

merged as width through sum
```

```
8
```

`unravel` flattens the list of lists into one list of ranges. Every hour from 2
to 9 is somebody's: `mesh` merges them all into `(2, 9)`, eight hours.

## What you used

| verb | does | elsewhere |
| :--- | :--- | :--- |
| `spans` | every `a-b` in the text, as Twines | regex `(\d+)-(\d+)` |
| `within outer inner` | does outer contain inner | `a <= c and d <= b` |
| `overlaps` | do two ranges share a value | `a <= d and c <= b` |
| `or` | either | `or` |
| `mesh` | merge overlapping ranges | interval merge |
| `width` | how many values in a range | `b - a + 1` |
| `unravel` | flatten one level | `itertools.chain` |

Next: [escape the maze](escape-the-maze.html), a grid and a shortest path.
