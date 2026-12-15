# The battery

Twenty-one Advent of Code problems from other years, picked for the kinds of
program a year of puzzles asks for: a machine to interpret, a loop to follow
round a grid, a heap of gaps to fill, rules read with a regular expression,
shortest paths, cycle lengths, interval arithmetic, a disk compactor, memoised
counting, a simulation run until it repeats.

Each `yYYdDD.weave` is a solution, and `yYYdDD.N.in` / `.N.out` are inputs and
the answers to them: the puzzle's own examples, and one generated input where
that is small enough to keep. `make aoc` checks them with the rest.

The answers come from a Python solution written alongside each one, in `py/`
with the generator that made the inputs. `py/run.py` builds every solution and
compares it with Python over freshly generated inputs:

    make build && WV=$PWD/weave SEEDS=5 python3 aoc/battery/py/run.py

None of the inputs here are real puzzle inputs, which are not ours to publish.
