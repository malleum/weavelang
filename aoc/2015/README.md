# Advent of Code 2015, in Weave

All twenty-five days, both parts (day 25 has only one, as the last day always
does). There are forty-nine puzzles in sixty-two test cases.

    weave test aoc/2015/*.weave

Each program prints its answers, one part per line, and each `dayNN.out` holds
the whole of that output. A fixture is the puzzle's own example wherever the
example fits both parts. Where it does not, the fixture is extended, or a small
case is added whose answers come from an independent reference. Every fixture's
`.out` holds both lines, so the part the puzzle gives no example for is still
checked against something. There are no real puzzle inputs here: those are
personal to an account, and Advent of Code asks that they not be redistributed.

Every answer was accepted by the site. Before each one was sent, it was checked
against the puzzle's examples and against an independent reference in Python,
written from the puzzle text in a different style (loops and mutation rather
than folds), so that a shared misreading is less likely to survive into both.

Times are for the compiled program on a real input:

| day | time | peak | | day | time | peak |
|---|---|---|---|---|---|---|
| 1 | < 0.1 s | 10 MB | | 14 | < 0.1 s | 10 MB |
| 2 | < 0.1 s | 10 MB | | 15 | 0.3 s | 360 MB |
| 3 | < 0.1 s | 10 MB | | 16 | < 0.1 s | 10 MB |
| 4 | 1.3 s | 10 MB | | 17 | < 0.1 s | 25 MB |
| 5 | < 0.1 s | 10 MB | | 18 | 0.3 s | 10 MB |
| 6 | 0.5 s | 30 MB | | 19 | < 0.1 s | 10 MB |
| 7 | < 0.1 s | 10 MB | | 20 | 0.6 s | 210 MB |
| 8 | < 0.1 s | 10 MB | | 21 | < 0.1 s | 10 MB |
| 9 | < 0.1 s | 30 MB | | 22 | < 0.1 s | 45 MB |
| 10 | 1.3 s | 520 MB | | 23 | < 0.1 s | 10 MB |
| 11 | 0.3 s | 10 MB | | 24 | 0.2 s | 160 MB |
| 12 | < 0.1 s | 20 MB | | 25 | < 0.1 s | 10 MB |
| 13 | 0.4 s | 85 MB | | | | |

Day 4 was 26 s when MD5 was written in Weave; it is the `md5` verb now. Day 10's
peak is about the size of its last round of look-and-say, which is 5.1 million
digits. [AOC-TODO.md](../../AOC-TODO.md) has what changed and why.

## What each day needed

| day | part one | part two |
|---|---|---|
| 1 | sum of steps | `priors` from the ground, and where it first reaches -1 |
| 2 | surface plus the smallest side | two shortest edges plus the volume |
| 3 | `priors` over knots, then a Circle | `chunk 2 \| pivot` deals the steps into two walks |
| 4 | `md5`, and a search for the first coin | the same search, from where part one stopped |
| 5 | three one-line tests | `windows 3` for the sandwich, `drop`/`contains` for the pair |
| 6 | `braid (apply rule) dark`: a fold of orders over a grid | the same fold with a different rule for a light |
| 7 | a memoised circuit | the same, with wire b's override as an argument to the memo |
| 8 | a clause walk over escapes | count what needs escaping, plus two quotes |
| 9 | every order of eight places | the same, `high` for `low` |
| 10 | `strands same` into runs, `flow` forty times over | fifty |
| 11 | a password as letters, carried from the right | the next one after that |
| 12 | `earths` and `sum` | a small JSON reader, and a tree walk that skips red objects |
| 13 | every seating of numbered guests, closed round, the feelings read from a grid | the same with one more seat, nobody's feelings |
| 14 | cycles of fly-and-rest, in closed form | the leader at every second |
| 15 | every way to share 100 teaspoons | the same, only at 500 calories |
| 16 | a remembered count equals the reading | a comparison chosen per compound |
| 17 | include-or-skip, counted by container | the first count that is not zero |
| 18 | Life, with `warp` and `around8` | the corners forced on after each step |
| 19 | every replacement at every place | counting, not searching (below) |
| 20 | a sieve: each elf `twist`s every house it calls at | the same, each elf stopping after fifty |
| 21 | every kit in the shop, from `choices` | the same, dearest losing kit |
| 22 | `foretell` to any fight that is `Won`, a state with named fields | hard mode as a bleed before the effects |
| 23 | a two-register interpreter, the registers a Web updated with `tend` | the same from a = 1 |
| 24 | fewest packages first, then least product, `and` testing the cheap side first | four groups, with a packing check for the rest |
| 25 | one `modpow` | — |

## What the real input changed

- **Day 19, part two** is a search in principle and a count in practice. With
  Rn and Ar weighing nothing and Y minus one, every rule in the input adds
  exactly one to a molecule's weight. So every way of making the medicine is
  the same length, and the answer comes from the weights alone. A depth-first
  search for a reduction back to `e` ran for two minutes without finding one;
  a randomised greedy in Python found 207 after three tries, the same as the
  count.
- **Day 11's second fixture** needed 450,000 tries, and carrying the password as
  letters ran out of memory at 13 GB. The first answer was a number in base 26.
  Loops that carry a Thread now copy it out of their region every few
  megabytes, so the letters are back, at 10 MB.
- **Day 20, part two** first passed the present rule to the search as a
  function, which cost the loop its per-turn region: 5.4 GB. The first answer
  made the two parts differ only in numbers. A function handed down a loop
  unchanged no longer costs the region, so the rule is passed again, at 10 MB.
- **Day 24** filtered with `and (weighs a share) (the rest can be packed)`, and
  `and` evaluated both sides: 45 s and 8.5 GB. It short-circuits now, and the
  one `sift` takes 0.1 s.
- **Day 4's fixtures** include two keys besides the puzzle's own. `aadv` (whose
  first five-zero hash also has six zeros) and `aasx` were found by a search for
  keys whose six-zero hash comes early, when part two took 45 s a key. With
  `md5` the puzzle's `abcdef` and `pqrstuv` take a second each, and they are
  fixtures again.
