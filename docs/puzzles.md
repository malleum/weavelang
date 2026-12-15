# Puzzle shapes

Advent of Code puzzles come in a few dozen shapes, and most shapes have a verb
or two in Weave that do the work. Find the shape the puzzle has and read across.
Every verb here is in `weave verbs`, with its type; `weave verbs <word>` finds
one by the name another language gives it.

`weave docs puzzles <word>` prints the section of this page a word names,
`weave doc` prints the whole page as a cheat sheet, and `weave doc <verb>`
lists the rows a verb turns up in.

## Reading the input

| the input is… | reach for |
| :--- | :--- |
| one number per line | `Source as earth as otherwise 0`, or `earths Source` |
| numbers scattered through prose | `earths line` — every integer, minus signs included |
| `a-b` ranges | `spans line` |
| decimals | `waters line` |
| a template, `#1 @ 3,2: 5x4` | `delve "#{} @ {},{}: {}x{}" line` |
| a regular expression's groups | `snare "mul\\((\\d+),(\\d+)\\)" line`, `snares` for every match |
| paragraphs separated by blank lines | `blocks Source` |
| a picture | `pattern Source`, then the grid verbs below |
| a word list | `words line`; `carve ",; " line` splits on any of several characters |
| digits as a list | `fires line as digit as otherwise 0` |

## Running a simulation

| the puzzle says… | reach for |
| :--- | :--- |
| do this n times | `leap n step state` — works for any n, see the next row |
| after a billion steps | `leap` again: it remembers states and reads the answer off the first cycle |
| when does it first repeat | `dupe`, on `flow step start` — answers (now, before, state) |
| until nothing changes | `settle step state` |
| until it says stop, then answer something | `churn step state` — step answers `Woven next` or `Gentled answer` |
| fold, but stop early | `gentle` — the same two answers, over a Thread |
| every intermediate state | `flow step start`, ended with `take`, `nth`, `seek` or `takewhile` |
| running totals | `sums`, `scan`, `priors` |
| a ring of marbles or cups | `turn`, `wrap`, `wind`, `tuck` and `pluck` on a Thread |
| an interpreter for a little machine | a record with named fields, `twist pc inc`, and `churn` |
| this loop must not copy its state | `inplace` before the definition's name |

## Grids

| the puzzle says… | reach for |
| :--- | :--- |
| neighbours | `nb4`, `nb8` (values) and `around4`, `around8` (coordinates) |
| walk in a direction | `dirs4`, `dirs8`, `shift d k`, `kscale n d` |
| line of sight | `cast g k d` |
| where is the `S` | `sited g 'S'`; every one with `sites` |
| Manhattan distance | `mdist a b` |
| rotate or flip the picture | `spin`, `mirror`; every orientation of a shape with `turns` |
| sum over a rectangle, many times | `tallies g` once, then `tallied t a b` |
| the area inside a loop | `area` (shoelace) and `enclose` (Pick's theorem) |
| a hex grid | `hexnear k`, `hexdist a b` — axial coordinates in a knot |
| the bounding box | `extent ks` |
| tiles, n×n | `patches n g` |
| an infinite or sparse grid | a `Circle` or `Web` keyed on knots |

## Searching

| the puzzle says… | reach for |
| :--- | :--- |
| everything reachable, flood fill | `reach step start` |
| fewest steps, cheapest path | `waygate step start done` (Dijkstra) |
| the same, with a good estimate | `foretell step guess start done` (A*) |
| distance to every cell | `skim step start` |
| connected regions | `clumps step nodes` |
| join things and ask if they meet | `link`, `bind`, `bound`, `clumped` (union-find) |
| an order that respects every rule | `unsnarl step nodes` (topological sort) |
| a priority queue of your own | `taveren`, `push`, `pop` |
| how many ways, with overlapping subproblems | `remember` before the definition |
| try every assignment | `perms`, `combos`, `choices`, `cross`, `couples` |

## Ranges

| the puzzle says… | reach for |
| :--- | :--- |
| merge overlapping intervals | `mesh rs` |
| do two ranges overlap, or contain | `overlaps`, `within`, `overlapping` |
| how many values in a range | `width r` |
| is x in any range | `holding r x` |
| huge coordinates, few distinct values | `squeeze xs` (coordinate compression) |

## Counting and grouping

| the puzzle says… | reach for |
| :--- | :--- |
| how many of each | `freq xs`; the commonest with `most` |
| keep a count as you go | `tend w k 0 inc` |
| group by a key | `group key xs` |
| runs of equal things | `strands same xs` |
| adjacent pairs, sliding windows | `pairs`, `windows n` |
| every pair once | `couples xs` |
| the n largest | `top n xs`, `bot n xs` |
| all different | `isuniq xs` |

## Numbers

| the puzzle says… | reach for |
| :--- | :--- |
| when do the cycles line up | `lcm`, `crt` |
| huge multiplications modulo m | `mulmod a b m`, `modpow`, `minv` |
| a system of linear equations | `solve` on the augmented matrix |
| the least value that is enough | `brink test lo hi` — binary search on the answer |
| primes and factors | `isprime`, `primes`, `factors`, `divisors` |
| bits | `band`, `bor`, `bxor`, `shl`, `shr`, `popcount` |
| another base | `base b n` and `unbase b text` |
| a hash | `md5 text`; a list of bytes as hex with `hex` |

## Text

| the puzzle says… | reach for |
| :--- | :--- |
| does it contain | `contains`, `like` for a regular expression |
| where, and how often | `mark`, `marks`, `allmarks` |
| replace | `replace old new text` |
| characters and back | `fires` and `spell` |
| pad or trim | `padl`, `padr`, `scour`, `cutstart`, `cutend` |
