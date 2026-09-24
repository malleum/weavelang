# Advent of Code 2025, in Weave

All twelve days, both parts (day 12 has only one, as the last day always does).
Twenty-three puzzles in thirteen test cases — day 11's two parts are set on
different example graphs, so it has one fixture each.

    weave test aoc/2025/*.weave

Each `dayNN.in` is the example from the puzzle text and each `dayNN.out` is the
answer that text gives, one part per line. There are no real puzzle inputs here:
those are personal to an account, and Advent of Code asks that they not be
redistributed.

All twelve have also been run against a real input, and every answer agrees with
an independent reference written in Python — written from the puzzle text in a
different style, loops and mutation rather than folds, so that a shared
misreading is less likely to survive into both. The reference was checked
against every worked example first. Times are for the compiled program on that
input:

| day | time | | day | time |
|---|---|---|---|---|
| 1 | 7 ms | | 7 | 10 ms |
| 2 | 94 ms | | 8 | 513 ms |
| 3 | 6 ms | | 9 | 213 ms |
| 4 | 4.4 s | | 10 | 997 ms |
| 5 | 5 ms | | 11 | 6 ms |
| 6 | 9 ms | | 12 | 9.0 s |

Day 4 is a whole pass over the sheet per round and day 12 is a backtracking
search over a thousand regions; both are honest about it in their own comments.

## What each day needed

| day | part one | part two |
|---|---|---|
| 1 | fold over rotations | crossings by arithmetic, not simulation |
| 2 | generate the repeated-digit IDs, don't walk the ranges | same, any number of copies |
| 3 | greedy maximum subsequence of length k | same with k = 12 |
| 4 | count in an eight-neighbourhood | erode to a fixed point |
| 5 | membership in overlapping ranges | one-pass sweep over sorted ranges |
| 6 | read the worksheet across | read it down — the same code with a `pivot` |
| 7 | sweep rows carrying a set of live columns | the same sweep carrying weights |
| 8 | Kruskal with union-find | keep going to one circuit |
| 9 | largest rectangle over pairs | compress the plane, flood the outside, 2-D running sums |
| 10 | smallest subset XOR-ing to a target | integer elimination, then count the free buttons through |
| 11 | memoised path count in a DAG | the same, carrying two bits of state |
| 12 | backtracking polyomino packing | — |

## What the real input changed

Three days needed a different algorithm once the input stopped being a toy. The
example had hidden all three.

- **Day 9** — the coordinates run to six figures, so drawing the plane would
  have been ten thousand million tiles; on the example it was 126. The plane is
  compressed first — one line per distinct coordinate and one for each run
  between two of them — which turns a grid that would not fit in memory into
  about a thousand a side. Killed by the kernel at 99 s before; 213 ms after.
- **Day 10, part two** — one machine has more reachable counter states than
  there are atoms in a person, so the shortest path over them was never going to
  finish. The system is tiny, though — at most ten counters and thirteen buttons
  — so it is solved rather than searched: integer elimination leaves at most
  three buttons free, and those are counted through. Everything stays whole, the
  rows being divided by their own gcd rather than carrying fractions.
- **Day 8** — the connection count is the one number the puzzle gives per input
  rather than in the rules: ten for the example, a thousand for a real list. It
  is read off the size of the list, since no list of twenty boxes wants a
  thousand connections.

Two limits stand, and hold on this input:

- **Day 12** — occupancy is one bitmask per row, so a region may be any height
  but at most 62 columns wide. The widest here is 50.
- **Day 2** assumes an ID fits in an Earth, which allows eighteen digits.
