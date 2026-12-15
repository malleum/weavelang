# AoC TODO

Everything Advent of Code turned up, kept apart from TODO.md because it is a
different kind of list: TODO.md is the language and the compiler, and this is
what writing programs in them found. Some of it is a bug, some is a verb worth
having, and some is only a measurement worth not losing.

Nothing here is worked on unless it is asked for by name.

## 2015

Found while writing [docs/plain.md](docs/plain.md) — every verb run by hand
before a line of it was written — and then while solving 2015, all 25 days
and both parts, in `aoc/2015/`. Each item was checked against the
documentation and the compiler before it went in, so none of them is a feature
that already exists.

### Documentation that said something untrue (all fixed)

- [x] **The hole words, in the tutorial.** §9 said `fore` and `aft` are the
  first and last parts of the argument and `mid` the middle one "when there are
  three". That is an older design: `former`/`latter` are the halves of a pair
  and `fore`/`mid`/`aft` the parts of a triple, and `add fore aft` on a pair is
  a type error. The code block under the paragraph already used `former
  latter`, which is why the doc test never noticed.
- [x] **The same mistake in SPEC §10.1a's table**, one paragraph after the rule
  it contradicts: `pairs as add fore aft` for `pairs | bend ((a, b) : add a b)`.
  A table row is not a code block, so nothing ran it.
- [x] **Negative literals.** SPEC §3 and the tutorial listed `-7` and `-0.5` as
  literals. The lexer refuses `-` everywhere — which agrees with SPEC's own
  "entire symbol set", which has no `-` in it. A negative number is `neg 7`.
  SPEC now says so, beside the table.
- [x] **The README's sample of `weave verbs` ended "1 of 269 built-ins"** when
  the tool prints 282: the footer learned to count the game module's verbs and
  the sample did not follow. `TestTheDocumentedVerbCountIsRight` passed
  throughout, because it held the sample to the prose count. It now holds the
  footer to the number the footer counts.

### Language issues (all resolved)

- [x] **`[add n 1]` is three elements, and the error did not say so.** A Thread
  literal without commas holds atoms (SPEC §3), and a neighbour list is exactly
  `[add n 1]`. The checker now adds a hint when a comma-less literal holds a
  function followed by something that is not one: "`[add n 1]` is three
  elements; write `[(add n 1)]`". `[inc dec]`, a Thread of functions, gets no
  hint.
- [x] **Some Thread verbs took text and some did not.** `enum`, `freq`, `index`
  and `bond` now read text as its characters, like `take` and `first`. 2015 never
  needed it — `fires` was always wanted anyway — but the split was arbitrary.
- [x] **`and`, `or` and `else` evaluated both sides.** They short-circuit now,
  as `pick` does, and the second side is a tail position, so `or (eq x 3)
  (search rest)` is a loop. Day 24's one-`sift` form went from **45 s and
  8.5 GB to 0.1 s**, and day 7's `earth x else signal b x` no longer recurses on
  a literal. SPEC §10.3 lists the lazy verbs.
- [x] **Nothing warned when a definition hid a verb.** `weave check`, `run` and
  `build` now warn — "`round` hides the verb of the same name" — and the LSP
  shows it as a warning.
- [x] **No named fields.** A type with one constructor may name its fields:
  `State is State (me Earth) (mana Earth) …`. Then `mana s` reads a field,
  `mend mana 250 s` replaces one and `twist me (sub _ 8) s` changes one, the
  same verbs a Thread position uses. Day 22's twelve clauses are gone, and its
  `Fight is Going State | Won | Lost` reads as what it is. See `check/fields.go`
  and the tutorial.
- [x] **No emptiness test.** `empty` answers for a Thread, text, Web, Circle,
  Pattern or Taveren.
- [x] **No identity function.** `same` is it: `strands same digits`,
  `lights same`. Day 18's `sound g is g` is gone.
- [x] **An endless Thread could not be named.** `saying is flow say start` is
  accepted now, and every chain that stops it — `saying | nth 40` — reads
  through the name. A mention that does not stop it is still refused, with the
  error naming the endless Thread.

### Bugs (all fixed)

- [x] **Tail-call merging skipped `remember`.** A memoised definition is no
  longer merged into another's tail group, so every call goes through the table.
  Day 7 with `remember` where it naturally goes takes 5 ms.
- [x] **A definition that hid a verb compiled to the verb when partially
  applied at the verb's arity.** Codegen asks whether the program owns a name
  before treating it as a builtin, everywhere a builtin is dispatched (`app`,
  the fuser and `pick`).

Found while fixing the list above, and fixed with it:

- [x] **`waygate` could return a path that was not the cheapest.** It recorded a
  node's predecessor when the node was first pushed, not when it settled.
  docs/plain.md had written the wrong path down as the example's answer.
- [x] **An inlined named step saw the caller's locals.** `total k is xs | braid
  step 0`, with `step` reading a top-level `k`, read the parameter instead: 21
  rather than 306. Inlined definitions get their own scope now.
- [x] **A remembered call inside a fused stage crashed under regions**, because
  the table's entries went into storage the turn gave back. The stage is now
  checked like the step.
- [x] **A fused loop only built the top-level values its step reached before the
  region opened**, not the ones a stage or a predicate reached. Also, a `flow |
  seek` evacuation never checked its predicate for `remember`. Both were found
  while widening regions for day 6 below, and neither had been hit by a program
  yet.

### Memory (all fixed)

Three times in 2015 the natural way to write a loop held gigabytes. Each has a
region now:

- [x] **A loop whose parameter was not an immediate type kept every turn.** A
  parameter that is only handed back unchanged, or whose type variable is only
  ever given Earths, no longer rules the region out. Day 4's unsigned `coin`
  went from **10.35 GB to 10 MB**.
- [x] **A function parameter did the same.** A function handed down a loop
  unchanged is allowed when every call in the program hands in something that
  cannot fill a `remember` table. Day 20 with the rule passed in went from
  **5.4 GB to 10 MB**.
- [x] **A loop that carried a Thread kept every generation.** A loop carrying a
  data value now *evacuates*: when the region has grown past the larger of
  4 MB and twice the size of the last copy, the live value is copied out and
  the region released. Day 11 with letters went from **13 GB (out of memory)
  to 10 MB**, and day 10's fifty rounds from **1.64 GB to 0.5 GB**, which is
  about what the last generation is.
- [x] **`flow f x | seek p` never got a region.** A fused `flow` evacuates the
  same way.
- [x] **Passing a named function straight to `braid` copied what it folded
  over.** Ownership now follows the accumulator into a named step, including a
  partly applied one, so `braid (apply rule) dark` makes one copy. Day 6 went
  from **4.5 GB to 30 MB**.
- [x] **Day 6 checking each light against every order ran out of memory at
  14 GB.** `knots | bend (lit rule) | sum` is a fused loop whose total is a
  number, but only `braid` released its turns, and only over a span or a
  Thread. `sum`, `prod`, `len`, `count`, `any`, `all` and `none` release now,
  over a Pattern walk too, and a function handed in is allowed on the same
  terms as above. **13 GB (out of memory) to 30 MB**, in 15.6 s. The rectangle
  version in `aoc/2015/day06.weave` is still the fast one, at 0.5 s.

### Verbs 2015 wrote for itself (all added)

- [x] **MD5.** `md5 text` gives 32 lower-case hex digits. Day 4 is a few lines
  now, and **26 s went to 1.2 s**. The RFC 1321 test vectors and the 55/56/64-byte
  padding boundaries are in `TestVerbsFrom2015`. `sin`, `cos` and `tan` came
  with it.
- [x] **Prime factors and divisors.** `factors 12` is `[2 2 3]` and
  `divisors 12` is `[1 2 3 4 6 12]`. Day 20 uses `divisors`.
- [x] **One from each of several Threads.** `choices [weapons armours rings]`,
  Python's `itertools.product`. Day 21 uses it.
- [x] **A goal test for `waygate` and `foretell`.** Both take `done :: a ->
  Spirit` now; one goal is `(eq goal)`. Day 22 asks for `(eq Won)`.

### Found by profiling the slowest days (all fixed)

Once every day ran, the four slowest and the longest were profiled for what
the language, rather than the program, was costing.

- [x] **`twist` with a partly applied function built a closure every call.**
  A sieve for day 20, `twist (mul k e) (add (mul 10 e)) houses` for each elf
  and each house it calls at, took **11.9 s and 4 GB**, and 0.9 s spelled out
  with `mend` and `nth`. The Thread was written in place either way; the
  closure for `add (mul 10 e)` was the cost, 51 million of them, none freed.
  `twist` is now compiled as read, apply, mend, with the function applied
  where it stands: **0.5 s and 100 MB**. Day 20 is that sieve now.
- [x] **No verb updated one key of a Web through a function.** 2025 day 7
  wrote its own `bump`, and day 23 kept its registers in a pair so it could
  write `change A f`. `tend w k d f` is the value at k, or d, put through f
  and set back; a counter is `tend w k 0 inc`. It is compiled the same way as
  `twist`, and writes through a Web the loop owns.
- [x] **`high` and `low` could only be handed a finished Thread.** They are
  fused consumers now, and release their turns as `sum` does. Day 13 went from
  **445 MB to 80 MB**.
- [x] **Text keys were rehashed on every lookup, a byte at a time.** A text
  keeps a digest of its bytes once it has been hashed, the hash mixes a word at
  a time and finishes with a full avalanche, and equality stops at the first
  thing that settles it (the same text, a different length, different digests)
  instead of asking which way round two keys sort. Day 13's instructions fell
  13%. Most of what is left is the lookups themselves, about 72 million in
  part two, so day 13 now numbers its guests and reads a grid: 0.9 s to 0.5 s.
- [x] **A region's release emptied every free list when anything had been
  freed.** 20 KB of memset per turn, which after `high` began releasing was
  more than half of day 13. It empties only the lists that were pushed to.

### Tools

- [x] **`-keep-c` did not say where it kept the C.** It prints "the generated C
  is in …" now.
- [x] **`weave fmt` joined a Thread literal written over two lines** into one
  line of 150 columns. A long atom literal is filled to the margin now, and one
  written a row to a line — a picture — keeps its rows.
- [x] **`weave fmt` deleted the blank line after a file's header comment.** It
  keeps it now, so the header stays a header rather than becoming the first
  definition's doc comment.
- [x] **`weave fmt` lines up `gives` in a ward except after a closing `_`.**
  Working as designed: a run of arms splits where pattern widths spread by more
  than 8 columns, so that one long pattern does not push every short arm's body
  out (TODO.md, "A ward lines up its arms"). Day 23's table crosses that line
  and day 24's does not.

## 2025

All twelve days, both parts, are in `aoc/2025/`, verified against the examples
in the puzzle text. These are what writing them turned up, worst first. Nothing
here is a verb for one puzzle: each is something that came up more than once,
or that would have come up in any year.

### Bugs

- [x] **`spans` reads a range and `earths` keeps reading a sign**, a verb each rather than a guess from context: `x=-5` is one number and `11-22` is two.

- [x] **A substring is one verb** — `take`, `drop`, `sever` and `rev` carry `Ply` and read text by rune, sharing storage.

- [x] **`nth`, `first` and `last` read text**, on a `Strand c e` pair beside the Talents rather than an associated type.

- [x] **`priors`**, `scan` keeping the value it started from, so a prefix sum's range total is one subtraction with no empty case.

- [x] **SETTLED: `fore`/`aft` stop at two.** A three-part Twine is written `((d, _, _) : d)`.

- [x] **Merging a Thread of ranges is `mesh`**, built long before this entry was closed.

- [x] **SETTLED: a ring is read round and written straight** — `wrap` wraps, `mend` does not.

- [x] **SETTLED: the comparison verbs read backwards** — `gt 0 x` is `x > 0`, right for pipelines, and the checker cannot catch a swap.

- [x] **Backtracking search keeps every branch it abandons — for the shapes
  regions do not reach.** The recursion that is not a fold now has one: a call
  back into the caller's own recursion that answers a Power runs in a region of
  its own (callregion.go), so a branch's boards go back when the branch
  returns. N-queens on twelve as two functions calling each other: 107 MB to
  6 MB. A search that allocates nothing gets no region (allocfree.go), so 2025
  day 12 is unchanged. What is left is a search that answers a collection —
  "the first board that works" — whose answer would have to be copied out. Largely answered: a fused fold whose turn is
  self-contained now hands its storage back, which took day 10 from 893 ms and
  297 MB to 98 ms and 7 MB. What is left is every search that does not sit in
  one: a recursion that is not a fused fold at all, a fold over a Thread rather
  than a span, one with a stage in the chain, one whose accumulator is a
  collection. Each is a separate widening of the same four conditions in
  regions.go, and each wants its own measurement first.

  On the real input day 12's packing held 2.5 GB at exit and freed none of it.

  The closure half of that is fixed, and not by the escape analysis this item
  first proposed: a lambda passed to `any` or `all` is now *inlined into a fused
  loop*, so it is never allocated at all. Nine million closures became none and
  the peak fell to 1.6 GB. That is the better answer — freeing a thing is worse
  than not building it — and it says the same trick is worth reaching for
  wherever an escape question looks hard.

  Day 12 itself no longer shows it: with the disown fixed the search allocated a
  board per node and needed more memory than the machine had, so it was
  rewritten to carry the board as three row bitmasks and the counts as one
  packed number, and it now allocates nothing inside the search at all. That is
  the honest answer for a *hot* search and it is not an answer for the language:
  it took hand-packing state into integers, which is exactly what nobody should
  have to do.

  In-place updating cannot help here and it is worth saying why. A backtrack
  uses the board it was handed once *per option*, not once — the old reference
  has to survive for the next branch — so it is genuinely not single-threaded
  and no analysis will ever say otherwise. What a search wants is the branch's
  allocations going away when the branch does, which is the **reclaim memory**
  item above, not this one. Of everything in this file, that is still what most
  decides whether a search-shaped puzzle can be written naturally.

### Found again on a real input

The twelve days were written against the worked examples. Running them on a real
one, and checking every answer against an independent reference, turned up two
more things — and made the case for one already listed.

- [x] **`uniq` was quadratic** — forty of the forty-four seconds day 2 took.

- [x] **Text is quoted inside a collection**, so `["a b", "c"]` and `["a", "b", "c"]` no longer render alike.

- [x] **A ward's two shapes are told apart by the line, not by the brackets**, so a lambda in the subject is no longer read as an inline arm.

- [ ] **Three of twelve days needed a different algorithm at full size**, and
  each was a case the example could not have shown: day 9's plane is 10¹⁰ tiles
  rather than 126, day 10 has a machine with more counter states than there are
  atoms in a person, day 8's constant is given per input. None of that is the
  language's fault. It does say what a `weave test` fixture is worth: the
  examples all passed while three programs were wrong.

### What the four biggest programs suggest for the vocabulary

Lines are `weave fmt -terse`, comments and blanks dropped; times are the real
input. This is the reading that produced the six verbs — the numbers are as
they stood *before* them and before the fusion work; the current ones are in
**Measured again**, below.

| day | lines | time | | day | lines | time |
|---|---|---|---|---|---|---|
| 10 | 78 | 1.0 s | | 6 | 18 | 9 ms |
| 12 | 60 | 9.0 s | | 1 | 16 | 7 ms |
| 9 | 51 | 213 ms | | 11 | 15 | 6 ms |
| 8 | 31 | 513 ms | | 4 | 15 | **4.4 s** |
| 7 | 21 | 10 ms | | 3 | 13 | 6 ms |
| 2 | 19 | 94 ms | | 5 | 10 | 5 ms |

Days 10, 12, 9 and 8 are both the longest and the slowest. Day 4 is the odd one
out — fifteen lines and four seconds, because the loop *is* the program.

Reading those five for what a verb could have carried:

- [x] **`combos 2` was already there and I had written it out twice**, in the two longest programs.

- [x] **Every code line in the repository is inside the margin**, after two missing cases — neither the one this item guessed.

- [x] **A long call breaks at its arguments**, the seam a pipeline stage already broke at.

- [x] **Day 12 allocated 1.6 GB and freed none of it**, nineteen million Twines, and the search was wrong as well as slow.

- [ ] **Day 8 is entirely `couples` + `sortby` on half a million triples.** The
  union-find walk over them is free by comparison; cutting the program to just
  the edge list and its sort reproduces the whole runtime. `Link` duly bought
  clarity and no time at all — as predicted.

  Two thirds of what it was holding turned out to be boxing rather than sorting,
  and both are gone: a `Held` of a heap value no longer allocates, and the empty
  Thread `else []` hands back is one object. 435 MB became 69 MB without
  touching the program.

  The sort itself was then measured rather than assumed, and the claim recorded
  here was wrong: `sortby` already worked the key out once per *element*, and
  `Keyed` was an array slot, not a box. The cost was libc's `qsort` — an
  indirect call per comparison, generic byte-wise moves, and no guarantee of
  stability. A stable merge sort with a radix path for Earth keys took it from
  171 ms to 58 ms, and day 8 to 190 ms.

  What is left is the other half of the day: 125 ms building half a million
  `(distance, i, j)` triples, which is a boxed 3-Twine each. That is the
  **monomorphised container storage** item and nothing else.

- [x] **Day 12 halved, and the win was where nothing predicted it.** It was 88
  code lines and the whole rest of the year put together several times over.
  Six changes were written and A/B'd against it, all answering correctly:

  | day 12, `-O3`, best of many | |
  | :--- | ---: |
  | as it stood | 1.124 s |
  | `placements` sorted biggest present first | no change |
  | the placement flattened from `(si, (p0, p1, p2, lo, wide))` to one 6-Twine | +12% |
  | `remember fit` | 27.7 s |
  | `fit` as a `ward` with guards instead of nested `pick` | 1.085 s |
  | + `placements` grouped by kind | 0.618 s |
  | + `attempt` as a list of refusals | **0.591 s** |

  **86 code lines and 0.59 s**, and the year's twelve days now total 655 ms
  against day 12's own 590. Two lines shorter and 47% faster.

  Then `turns` and `cleave` were built and day 12 rewritten on them: **69 code
  lines**, and the year 318. It runs about 5% slower and not because of either
  verb — `turns` hands the orientations back in a different order from the
  hand-rolled loop, and the search finds a fitting arrangement in a different
  order for it. Shown rather than assumed: sorting the *old* program's own
  orientations reproduces the same slowdown, 598 ms to 626, and four orderings
  out of `turns` all land between 618 and 664. The precomputed `placements` are
  the same tuples in both, kind for kind.

  The one that mattered was **grouping `placements` by kind**. `tryHere` walks
  the placements at every undecided cell and checks `held counts si` on each; a
  flat list checks it once per *orientation*, up to eight times per kind for an
  answer that is the same all eight times. Grouped, it is checked once per kind
  and an exhausted kind skips its whole group. That is 43% of the runtime, and
  nothing about the shape of the program suggested it — it is the cheapest
  operation in the search, done the most often.

  The second, worth 4% and worth more as a rule: **`and` and `or` are verbs, so
  they take both sides.** `attempt` tested four bounds inside one `and` tree, so
  every placement paid for all four and for all five Twine fields even when the
  first refused it. Rewritten as four guarded `ward` arms — one refusal to a
  line — each stops at the first that bites. Anywhere a hot test reads
  `and (cheap) (dear)`, that is two guards, not one `and`.

  Four are worth keeping as findings rather than as changes:

  - **Ordering cannot help**, and the reason generalises: part one *counts* the
    regions that fit, so most regions are exhaustive failures and the whole tree
    is walked whatever order it is walked in. Ordering heuristics pay for a
    search that stops early; they buy nothing from a search that has to finish.

  - **Memoisation is 38× worse**, and not because the states repeat too rarely —
    because `remember` keys on *all nine* arguments and marks *every* call. Most
    of the calls are the sweep stepping right over a covered cell, which is
    never revisited and never worth a Web insert; and `remember` gives up the
    tail-call-to-jump, so the walking steps become real calls as well. A memo
    that paid would have to be taken at the branching cell only, on a key of the
    three masks and the counts. That is not something a marker on a definition
    can express, and it is the first case found where `remember` is the right
    idea at the wrong granularity.

  - **The two-level Twine is faster than the flat one**, which is the opposite of
    what boxing arithmetic predicts, and it is a laziness effect: the `any`
    lambda takes `(si, o)` apart and reads `si` alone, and only the placements
    whose kind is still in hand ever have the other five fields read. Flattening
    made every placement pay for all six at every cell. Worth remembering when
    the **monomorphised container storage** item comes to weigh Twine layouts:
    the shallow field is the hot one.

  - **A 5% A/B is not a result.** The `ward`-with-guards form of `fit` measured
    5% *slower* than the nested `pick` on one machine and 3.5% *faster* on
    another, from the same two binaries — the container restarted in between and
    the sign flipped. The generated C is the same loop with the same tests in
    the same order (the ward even compares the scrutinee as a bare
    `.earth == 0` where the `pick` calls `w_eq_e`), so there was never anything
    there to measure. Anything under about 10% on this workload needs the same
    binaries re-run on the same machine before it is written down, and the first
    version of this item wrote the wrong sign down.

- [x] **Local functions in one body see each other now.** A `channel` binding
  could call itself and the ones written above it, but not the ones written
  below — so the four mutually recursive functions day 12's search is made of
  could not be local, and `w` and `h` had to be threaded through four signatures
  and twelve call sites although they are fixed for a whole region. Found while
  trying it on day 12; the diagnostic was `cannot find` at the forward
  reference, correct for what the compiler did and no hint that the order was
  the problem.

  Answered and built — the write-up is in [TODO.md](TODO.md). Neither of the two
  candidates: the group is the set tied together by a call that reads
  *downwards*, taken as one binding written where its first member is. Adjacency
  is not the relation anyone means, and all-of-them would put every `channel` in
  a body into one monomorphic group. The relation as chosen leaves every program
  that compiled before compiling the same way.

  Day 12 itself is not rewritten — that waits to be asked for — but its four
  functions are now writable as one local set over one `w` and `h`.

- [ ] **Custom types on day 12: a readability tool, and measurably not a speed
  one.** Asked whether declared types would help the year's slowest program.
  They would help twice at the edges — `Shape is Shape Earth Earth Earth Earth
  Earth` and `Region is Region Earth Earth (Thread Earth)` name fields that are
  currently positions in a 5-Twine passed between four functions, and derive
  `Eq`/`Ord`/`Show` for nothing — and they would hurt in the search, because a
  declared value is a constructor index plus its fields on the heap, which is
  exactly what day 12 was rewritten to stop allocating. The measured
  flat-6-Twine result above says even *reshaping* the existing boxes costs 12%.

  So: types where the time is not, and not where it is. That is the same wall
  as the memory item — the search is fast because its state is loose unboxed
  Earths, and every way of giving that state a name gives it a box.

- [ ] **A backtracking verb, and why the obvious one would not pay** — but see
  `turns`, `cleave` and the packed `Web` below, which is where the answer to
  "what verb helps here" actually was. Day 12 is
  the only day of the twelve that searches rather than folds, and the graph
  verbs do not fit it: `reach`, `skim`, `waygate` and `foretell` all visit
  *nodes*, and a backtrack extends and retracts a partial assignment. The two
  shapes worth naming if this comes up again:

  - `cover` — exact cover, Algorithm X. Day 12 reduces to it exactly: the
    items are the cells plus one per present, the options are the placements
    plus a one-cell "leave this empty", and Knuth's choose-the-most-constrained
    item is a strictly better rule than the fixed reading-order sweep. Against
    it: the reduction is about as much code as the program already is, and it
    would allocate per node where day 12 now allocates nothing.

  - A general `quest step state` taking a state and yielding branches. This is
    the short version of day 12 and it is also the slow one, for the reason in
    the custom-types item: the state would have to be a value, and a value is
    a box.

  This item first concluded from that "so no verb helps here", which was the
  wrong reading and is corrected by the two items below. The mistake was
  looking for a verb that does the *search*. The search is the bespoke part of
  day 12; the reusable parts are the shape algebra around it and the cutting up
  of the input, and both of those are verbs that a whole family of puzzles
  would use. What day 12 wants from the *runtime* is still **reclaim memory** —
  with a branch's allocations going when the branch goes, the board could be a
  `Pattern` and the counts a `Web`, and `slot`/`held`/`spend`/`packed` and the
  three masks would not need to exist.

- [x] **`turns` — the eight orientations of a sparse shape.** Built. `turns ::
  Thread Knot -> Thread (Thread Knot)`: the four rotations and their mirrors,
  each slid so its first cell in reading order sits on the origin, deduped — so
  a shape with a symmetry hands back fewer than eight and each is a canonical
  form. A square answers 1, a bar 2, an L-tromino 4, a T-tetromino 4 because it
  is its own mirror, an L-tetromino 8 because it is not.

  Anchoring on the first cell in reading order rather than on the bounding box
  is the decision in it: it makes a placement a single offset, and it is why a
  cell left of the anchor comes back with a negative column. `spin` and `mirror`
  are this for a `Pattern`; this is the sparse case, where a shape is a handful
  of cells and the rectangle around it would be mostly holes.

  Settled the two questions this item opened with. Eight, not four: day 12 wants
  the mirrors and nothing has yet asked for the four alone. And not 3-D: 2021
  day 19's 24 rotations are a different verb on a different type.

- [x] **`cleave` — cut a Thread at the elements that start a new run.** Built.
  `cleave :: (a -> Spirit) -> Thread a -> Thread (Thread a)`, each run headed by
  the element the test accepted. `blocks` is this for text on blank lines.

  The design decision is what happens to elements before the first head: they
  are a run of their own. Dropping them reads better in the common case and
  loses data silently in the other, and a verb should not do that — a program
  that answers wrongly with nothing to show for it is the worst outcome
  available. The property the tests pin is that `cleave p xs | unravel` is `xs`,
  whatever `p` says.

- [ ] **A `Web` over a small dense key range should be a packed word.** Day 12's
  `slot`/`held`/`spend`/`packed` are seven lines hand-packing a bag of at most
  seven kinds into one Earth, which the memory item above already calls "exactly
  what nobody should have to do". The general form is not a verb, it is a
  representation: a `Web Earth Earth` whose keys are known small and dense is a
  word, and `get`/`put` on it are a shift and a mask. Counting a handful of
  kinds is everywhere — inventories, resources, letters — and every one of them
  either allocates a Web per step or hand-packs. This is the **monomorphised
  container storage** item wearing a different hat, and day 12 is the case that
  says what it would be worth.

  Measured, and part of it taken: a walk of eight million `tend` steps on a bag
  of seven kinds is 0.08 s hand-packed and was 0.91 s as a Web. `tend` now
  hashes its key once and the trie compares and hashes immediates inline, which
  brings it to 0.75 s (197 M → 142 M instructions). The packed word itself is
  not built: a Web with no object behind it would have to be taught to every
  piece of code that reads a collection's object pointer without knowing which
  collection it is — ownership, evacuation, the generic comparisons — and one
  missed would be a crash, not a slow program. docs/performance.md has the
  numbers.

- [x] **Integer linear systems** — `solve`, SPEC §10.1.1, answers the integer solutions of an augmented matrix. Day 10 part two is 40 of its 87 lines: Gauss
  elimination over the integers with gcd row reduction, a null-space sweep and
  back-substitution. It is genuinely common — 2023 day 24, 2024 day 13 — but it
  is also genuinely large, and a verb that solved it would have to decide what
  to do about the null space, which is the part each puzzle uses differently.
  Recorded as observed, not proposed.

  Asked: does this mean a shelf of linear-algebra verbs on Threads or Patterns?
  Answered no, and the reason is worth keeping. Nothing in the 40 lines is a
  matrix operation. There is no `matmul`, no determinant, no inverse; a
  determinant over the rationals would not even answer the question, because
  the puzzles want the *integer* solutions and that is a different problem. The
  40 lines are one algorithm — integer Gauss with gcd reduction — and the verbs
  it is written out of already exist. Adding `matmul`, `transpose`, `identity`
  and friends would leave those 40 lines exactly as they are.

  So if anything is added here it is the one thing that is actually wanted:
  a verb that takes a Pattern of Earth as an augmented matrix and hands back
  the integer solutions, and whose whole difficulty is what it says about the
  null space. That is a design question, not a shelf of functions. Two shapes
  worth weighing when it comes up: hand back the particular solution plus a
  basis for the null space and let the puzzle pick, or hand back `Stilled` for
  anything not uniquely determined and make the under-determined case somebody
  else's problem. The first is honest and the second is what four puzzles out
  of five actually need. Not started; recorded so the next look starts here.

- [x] **`weave trace` gives up the fusion `weave run` gets** — half fixed, and the diagnosis in this item was wrong about which half mattered. A chain sitting on **one line** has exactly one place to report, so taking it apart gained nothing and cost the fusion; it is compiled whole now, the way `weave run` compiles it. Two thirds of the definitions in the corpus are that shape. Measured on a file made entirely of them, warm: **1.49 s to 0.60 s**, against `weave run`'s 0.12 s.

  It bought **nothing at all** on the one real program where trace is slow.
  Day 12 was 23.30 s before and 23.46 s after, and the reason is not staging:

  | day 12, warm | |
  | :--- | ---: |
  | `weave run` at `-O3` | 1.12 s |
  | `weave run` at `-O0` | 23.26 s |
  | `weave trace`, which uses `-O0` | 23.52 s |

  **The whole gap is `-O0`.** Staging is 0.26 s of the 22 — about 1%. This item
  blamed staging and ranked `-O0` second; it is the other way round by two
  orders of magnitude.

- [x] **`weave trace` raises its optimisation level when a program turns out to be slow.** `-O0` is right for the file trace was built for and wrong for any file that does work, and nothing can say which a file is without trying — which is the shape of the timeout machinery already here. A timeout now climbs `-O0` → `-O1` → `-O3` and runs again *before* it blames a line, so a fast compile is kept for the files it suits and a file doing real work stops paying for it after one timeout. Running out of *memory* does not climb: the ceiling is the arena's business and the optimiser has no say in it, so a rung would buy a compile and cut at the same place.

  Cold, compiling and running, on Advent of Code 2025 day 12:

  | | trivial file | day 12 |
  | :--- | ---: | ---: |
  | `-O0` | **0.49 s** | 23.75 s |
  | `-O1` | 2.94 s | **4.21 s** |
  | `-O3` | 3.66 s | 4.90 s |

  What it is worth, on the same file, two ways:

  | | time | records |
  | :--- | ---: | :--- |
  | `trace`, no limit — the ladder never engages | 23.77 s | 41 |
  | `trace -timeout 3s`, before | 6.70 s | 40, one hourglass |
  | `trace -timeout 3s`, after | 7.65 s | **41, none** |

  So against an unlimited trace it is 3.1× with nothing lost, and against the
  same timeout before it costs about a second and buys back the definition that
  was being given up on — which is the point, since a line with no ghost text is
  the thing ghost text exists to prevent. A file that is already fast pays
  nothing: 0.52 s without a timeout, 0.50 s with one.

## 2017 day 18, and a review against a whole year

Written while rewriting 2017 day 18 (the two-program duet) around a named-field
`Cpu` record, and then reading the vocabulary, this file and TODO.md for what a
full year would still trip on. Ordered by how much each would matter across a
year. Two of these are already open elsewhere and are only cross-referenced.

### Runtime and performance

- [x] **Backtracking search keeps every branch it abandons.** See 2025 → Bugs. Already open
  under **2025 → Bugs** above; listed again because it is still the one item
  most likely to decide a hard day. Nothing new here beyond agreeing with its
  ranking.

- [x] **A real deque or ring** — answered with the next-pointer idiom, now in SPEC §5.1 and `aoc/battery/y18d09.weave`: the full marble game (7.2 million marbles) in 0.15 s against Python's deque at 1.5 s. Guaranteeing the in-place writes is the entry below. Was: `turn` rotates a Thread, which most likely
  copies it. 2018 day 9 (marbles, ~7 million inserts) and 2020 day 23 (cups,
  10 million moves) want constant-time insert and rotate at a cursor. Either a
  `Ring` type, or a documented next-pointer-array idiom with guaranteed
  in-place writes. The battery has y20d23, but only at a small size.

- [x] **Guaranteed in-place updates.** Built: `inplace` before a loop's name makes a collection it would copy a compile error carrying the `-why` reason (SPEC §13). `aoc/battery/y18d09.weave` uses it. Was: In-place writes are an optimisation the
  compiler applies when it can prove nothing else holds the old value. A way to
  say "this Thread is never shared, refuse to compile if it is" would make the
  big simulation days predictable rather than dependent on the analysis.
  `weave build -why` already reports when it does not apply, which is half of
  this.

- [ ] **Sets of pairs, and prepending.** Already open in TODO.md under
  **Performance** (a set of pairs still goes through the trie; adding to the
  front of a list or to text still copies).

### Numbers

- [x] **`mulmod`, or big integers.** `mulmod a b m` is built, on the 128-bit product. Big integers are not, on purpose: the overflow check is on by default, so an Earth that would wrap stops the program naming the verb rather than answering wrong, and no Advent of Code answer has yet needed more than 64 bits. If one does, this is where it starts. Was: Earth is 64 bits and wraps silently unless
  the overflow check is on. `modpow` avoids overflow but there is no general
  multiply-mod, which 2019 day 22 needs. `mulmod` through a 128-bit product is
  the minimum; an arbitrary-precision type would also cover the occasional
  answer past 64 bits.

- [x] **`popcount`.** Built: `popcount n`, the 1 bits of its 64-bit form. Was: no bit-count verb. 2016 day 13 and 2017 day 14 count set
  bits, and it is one instruction in C.

- [x] **More than `solve` for constraint days.** Built the part that is a verb: `brink test lo hi`, binary search on the answer (SPEC §10.1.2), for the threshold days. A general solver of the z3 kind is not attempted — 2018 day 23 wants branch and bound over boxes, and that is a program, not a verb. Was: `solve` handles exact linear
  systems. 2018 day 23 and 2023 day 24 are usually handed to z3; even a bounded
  integer search helper would beat writing one by hand.

### Language, from writing day 18

- [x] **Named fields in construction and patterns.** Built: `Cpu (pc is 0) (regs is web [])` gives every field by name, in any order, and `Cpu (pc is p)` matches only the fields it names. Fields read by name, but
  building and matching are positional: `Cpu (web […]) 0 [] [] 0` and
  `Cpu r p _ _ _`. Something like `Cpu { pc 0, regs … }` and a pattern that
  names only the fields it binds would make a five-field record safe to change.

- [x] **Field names beyond `mend` and `twist`, or a field path.** Answered without a new form: `twist cpu (twist pc inc) game` changes a field of a record inside a record, and the tutorial now shows it. Only those two
  verbs take a field name. `twist regs (put this x v)` works, but a nested
  record (the regs of the cpu inside the game state) wants a path form.

- [x] **Warn when a local hides a field name.** Built: `mend pc …` or `twist pc …` with a local `pc` is warned about, at the `pc`. With a local called `pc`,
  `mend pc …` silently becomes the Thread `mend` with `pc` as an index. A
  definition hiding a verb already warns; a local hiding a field should too.

- [x] **A step loop that ends with a result.** Built as `churn step x` — not `loop`, which five programs in this repository and omnis already define. It frees each step's storage as a loop does. Day 18's `run` and `duel` are both
  "apply a step until it says stop, then answer something". `flow f x | seek
  done` covers part of it and `settle` needs Eq. A verb `loop step x`, where
  step answers `Woven next` to go on or `Gentled result` to stop, is `gentle`
  without the Thread, and is the shape of every interpreter and
  run-until-blocked puzzle.

- [x] **Inline debug printing.** Built: `peek x` prints x to standard error and answers it unchanged. `weave trace` shows every top-level value, but
  nothing prints a value from inside a running loop and passes it through, the
  way `Debug.Trace` or `dbg!` do.

### Documentation and discoverability

- [x] **Ship the tutorial and SPEC with the binary, and put declarations in
  `weave docs`.** Built: `weave docs tutorial`, `weave docs spec` and `weave docs puzzles` print the documents built into the compiler, whole or the sections a word heads (`weave docs named fields`), and the reference page has a Declarations section — types, named fields, construction and patterns by name, signatures, guards, destructuring. The generated reference documents verbs and keywords but not
  syntax like named fields (`(name Type)`). From the nix package alone the only
  way to find it was guessing, then searching the binary's error strings; the
  answer was in docs/tutorial.md, which is not installed.

- [x] **The docs and `weave fmt` agree on style.** Done: the examples are now
  what `weave fmt` prints. Measured first: it would have changed 81 of the
  tutorial's 99 examples, 26 of SPEC's 38 and all 4 of the README's, and the
  programs in this repository and omnis already wrote `through` (476 and 198
  lines against 18 and 7 with `|`), so the formatter's form was the one in use.

  The examples that are *about* a spelling keep it, because formatting them
  would erase what they show: the tutorial's answer written above its
  definition (fmt reorders it), `|` starting continuation lines, the first
  lambdas before the hole words are introduced, `_` where `_` is the subject,
  the side-by-side spellings in plain.md and SPEC §8, the comma `weave … into`
  form, the wrapped declaration, and the refused hole example. Four blocks whose
  formatted form ran well past 80 columns — lists with a comment per element —
  were respelled by hand in the same style and kept their layout. §4 of the
  tutorial now says `through` is what the examples use from there on.

- [x] **An index from puzzle shape to verbs.** Built: docs/puzzles.md, also `weave docs puzzles`, linked from the README and the tutorial. "Cycle then extrapolate → `dupe`
  + `nth`", "interval merge → `mesh`", "flood fill → `reach`". aoc/2015's
  per-day table nearly is this; one cross-year index would make 292 verbs much
  easier to find.

### Smaller verb gaps

- [x] **Hex-grid coordinates** (2017 day 11, 2020 day 24). Built: `hexnear k`
  and `hexdist a b`, on a Knot read as axial coordinates; SPEC §5.6 gives the
  compass mapping for both puzzles' orientations.

- [x] **Cycle extrapolation in one verb.** Built: `leap n f x` is f applied n times, reading the answer off the first cycle. `dupe` finds the repeat, but "the
  state at step 1,000,000,000" still means working out the cycle length and
  offset by hand each time, which is where the off-by-ones live.

- [x] **Bytes to hex.** Built: `hex [64 7 255]` is `4007ff`. 2017 days 10 and 14 (knot hash) want a Thread of bytes as
  a hex string. `base` likely covers part of it; the round trip is worth one
  verb.

## The November 2026 review: what is still open

Found while measuring the in-place cliffs (2023 day 14's tilt went from 97 s to
0.2 s once local channels, the hole form, `churn` and `flow | nth` kept their
writes in place) and running the spellings side by side. Both are done now.

### Runtime and performance

- [x] **Text and grid code built from text was 3 to 4 times slower than
  Python.** Measured again first: a slice of Text was already a view into the
  input (an offset and a length over storage that is there), so the cost was
  elsewhere. What changed, with the battery against the same Python:
  - `fires` of ASCII text gives a packed Thread of Fires (one word a
    character, no boxed cells), and `spell`, `pivot` and `unwind` work on the
    packed words directly, so a grid round-tripped through rows and columns
    no longer boxes every cell.
  - `len (marks "O" row)` (or `marks … through len`) counts with `memchr`
    instead of building the Thread of positions it only measures.
  - The regex machine runs a greedy single-character loop (`\w+`, `\d*`,
    `[^,]*`) forward and backs off without calling itself per character,
    decodes ASCII without the UTF-8 path, and tests an all-ASCII class as a
    128-bit set.
  - A Web keyed on Text reads back (`keys`, `items`) by a radix sort on the
    first eight bytes, with the comparison sort only for keys that tie there.

  2023 day 14 (text rows, `pivot`, `spell`, `split`): 0.64 s to 0.33 s, Python
  0.23 s. 2023 day 8 (115k lines through `snare`, a Text-keyed Web): 0.33 s to
  0.26 s, Python 0.21 s. What is left of the gap is a 32-byte header per slice
  and Text hashing on lookup; neither is per character any more. The advice to
  read a grid with `pattern` still holds, since that has no slices at all.

- [x] **A Twine braid seed in a non-tail position was copied once per call.**
  `tiltcol g c is span 0 h | braid step (g, 0) | (former)` copied g into the
  seed `(g, 0)` every time tiltcol was called, once per column: 1.3 s where
  the loop written by hand takes 0.2 s. The consume proof now follows a
  parameter into one slot of a Twine literal seed and back out through the
  projection (`(former)`, or `((a, _) gives a)`), so long as the other slot
  never mentions it, the step threads that slot (the same proof a pair
  accumulator already had), and the Thread reads it only in a `span` or
  `under` bound, which is worked out before the first step. Named and lifted
  `channel` steps are read as the lambda the loop inlines. The repro now runs
  in 0.16 s.

- [x] **`flow f s | dupe` kept every turn's storage.** Finding a cycle held
  each intermediate value a step built (every fires row, pivot column and
  spelled row of every spin in 2023 day 14: 560 MB, about 0.5 s of it in the
  kernel). `dupe`'s table of seen states is now copied out with the flow's
  value when the region is due, and everything else the turns built goes:
  14 MB, and 0.33 s down to 0.26 s.

### Editor and AoC ideas

Ideas from the nvim work. The first five are done (see weave.nvim/README.md);
the rest are not started.

- [x] **Example results as virtual text on save.** Each save compiles the
  program once more and runs it on the saved examples, and puts each part's
  verdict beside its answer on the real input (`= 1195  ex ✓`). A solved part
  is also held to the answer that solved it (`★`, or `✗ solved with …`), from
  the "Your puzzle answer was" lines the saved problem now keeps.
- [x] **Part 2 arrives by itself.** A right answer refetches `problem.md`,
  saves part two's example and answer, and scrolls an open split to it.
- [x] **Errors where they happen.** Compile errors (when no LSP is attached) and
  the runtime error a run stopped on are diagnostics after each save, and
  `:make` fills the quickfix list from `weave check`.
- [x] **`:AocDay`** starts a day: folder, template with the input read and both
  parts stubbed, input and problem fetched; `next`/`prev`/`5 2019`.
- [x] **An unlock countdown.** `:AocDay` on a day not out yet waits and fetches
  it a couple of seconds after it opens; `require("weave").status()` counts
  down in the statusline.
- [ ] **The `-why` report in the quickfix list**, one entry per copy, so the
  lines that cost a copy can be walked with `:cnext`.
- [ ] **An AoC cookbook page**: the shapes that keep coming back (grids with
  `pattern` and `spread`, `earths` for every number on a line, cycle
  detection for "after a billion steps", `remember` for memoised counts,
  Heartstone for the day the answer will not fit), each as a short runnable
  program.
- [x] **`weave doc` on `K`**, LSP or not: `weave doc <word>` draws a card for
  any verb, keyword, hole or type — type, a short runnable example, the puzzle
  shapes it is for — and `K` puts it in a window below; `:WeaveDocToggle`
  (`<localleader>k`, beside `K`) shows or hides it. Every example (about 260, in
  internal/docs/examples.txt) is compiled and checked by a test, and the
  language server's hover carries the same example. Keywords had no hover at
  all before.
- [x] **Verbs by kind of puzzle, in the editor**: `weave doc` alone, and
  `:WeaveDoc`, lay docs/puzzles.md out as a cheat sheet; `<CR>` on a verb
  opens its card, `<BS>` comes back.
- [x] **The reference called `where` the particle for `sift`**, which it gave
  up for clause guards; the card now says what it does.
