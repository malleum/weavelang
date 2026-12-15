# Escape the maze

A picture as input, and a shortest path through it. Along the way: grids and
coordinates, neighbours, a step function, and searching a graph with one verb.

## The puzzle

You are at `S` in a maze. `#` is wall, `.` is floor, and the exit is `E`. Each
move goes one square up, down, left or right. **Part one:** how many moves to
the exit? **Part two:** how many squares can you reach in at most 4 moves?

```
#########
#S..#...#
#.#.#.#.#
#.#...#E#
#########
```

## Step 1: the grid

`pattern` reads the input as a grid of characters. A position in a grid is a
`Knot`: a row and a column, written `knot r c`, counting from 0. `sited`
finds where a character is:

```input
#########
#S..#...#
#.#.#.#.#
#.#...#E#
#########
```

```weave
maze is Source through pattern

start is sited maze 'S' else knot 0 0
exit is sited maze 'E' else knot 0 0

[start, exit]
```

```
knot 1 1
knot 3 7
```

A grid might not contain an `S`, so `sited` answers a Hold, and `else` gives a
fallback.

## Step 2: where can one move go?

`around4 maze k` is the squares next to `k` — up, down, left and right — that
are inside the grid. `cell maze k` is what is at a square, again as a Hold,
since a knot can be off the edge. A square is open unless it is a wall:

```input
#########
#S..#...#
#.#.#.#.#
#.#...#E#
#########
```

```weave
maze is Source through pattern

open k is cell maze k else '#' through neq '#'

moves k is around4 maze k through sift open

start is sited maze 'S' else knot 0 0

moves start
```

```
knot 2 1
knot 1 2
```

`sift` keeps the elements a test accepts — `filter` elsewhere. `moves` is the
whole maze as a graph: give it a square, and it answers the squares one move
away.

## Step 3: the shortest path

Searching a graph is a verb. `skim step start` walks out from `start` and
answers how far every reachable square is — a Web (a map) from square to
distance. It wants each move with its cost, so the step function hands back
`(1, square)` pairs. Then look up the exit:

```input
#########
#S..#...#
#.#.#.#.#
#.#...#E#
#########
```

```weave
maze is Source through pattern

open k is cell maze k else '#' through neq '#'

step k is around4 maze k through sift open as (1, this)

start is sited maze 'S' else knot 0 0
exit is sited maze 'E' else knot 0 0

distances is skim step start

get distances exit else neg 1
```

```
12
```

`skim` is Dijkstra's algorithm: the costs may differ, and a cheaper route found
later still wins. With every move costing 1 it is a breadth-first search.
`get` looks a key up in a Web, as a Hold; `neg 1` is −1, for an exit that
cannot be reached (there are no operators in Weave, so no `-1` either).

When you only need the path to one place, `waygate step start done` stops as
soon as `done` is satisfied and answers the path itself.

## Step 4: everything within four moves

The same distances answer part two. `items` is a Web's entries as
`(key, value)` pairs; count the ones no further than 4:

```input
#########
#S..#...#
#.#.#.#.#
#.#...#E#
#########
```

```weave
maze is Source through pattern

open k is cell maze k else '#' through neq '#'

step k is around4 maze k through sift open as (1, this)

distances is sited maze 'S' else knot 0 0 through skim step

part1 is get distances (sited maze 'E' else knot 0 0) else neg 1

part2 is distances through items through count (lte 4 latter)

[part1, part2]
```

```
12
7
```

`lte 4 latter` is "the distance is at most 4" — comparisons are data last, so
`lte 4 d` reads "d is at most 4". The start counts — it is zero moves away —
and so do six more: two along the top, two down the left side, and two down
the column between the walls.

## What you used

| verb | does | elsewhere |
| :--- | :--- | :--- |
| `pattern` | text as a 2-D grid | `[list(l) for l in lines]` |
| `knot r c` | a position | `(r, c)` |
| `sited g c` | where c is | `index` over the grid |
| `cell g k` | what is at k, as a Hold | `g[r][c]` with a bounds check |
| `around4 g k` | the in-bounds neighbours | the four `(dr, dc)` |
| `sift` | keep what passes | `filter` |
| `skim` | distance to everything | Dijkstra / BFS |
| `get w k` | look up a key, as a Hold | `d.get(k)` |
| `items` | a map's entries | `d.items()` |

Next: [a tiny machine](a-tiny-machine.html), where the input is a program.
