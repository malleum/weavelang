# TODO

Everything that has come up in Weave's design and is not built yet, in the
order it was asked for. Anything already working is in the README's status
table instead.

Prose does not follow a change here. A feature lands in the compiler and gets
a line under **Documentation owed** at the bottom of this file; the SPEC, the
README and the tutorial are brought up to date in batches, once the feature has
been used enough to be worth writing about.

The open work below is grouped by what would be *built together* rather than by
what it is about: each `##` heading from **Text is a Thread of Fire** onwards is
one batch, sharing a file, a mechanism or a decision, so that the same machinery
is not opened twice. **Performance** keeps its own heading because it is a
measurement log as much as a task list.

What Advent of Code turned up lives in [AOC-TODO.md](AOC-TODO.md), and is
worked on only when it is asked for by name.

## Red now

- [x] **`Source` read for the first time inside a region was a segfault.**
  `w_get_source()` reads the input once and keeps it in a static, and a loop
  whose turn was the first to touch it left that static pointing into storage
  the turn then took back:

  ```
  loop 0 acc is acc
  loop n acc is loop (sub n 1) (add acc (len (Source through lines)))

  loop 6 0
  ```

  Fixed in the runtime rather than in the reachability analysis the entry
  proposed: the bytes of the input were already malloc'd, and now the header
  that holds them is too, so the value is outside every region wherever it is
  first read. It costs one allocation per run and needs no analysis to see
  `Source` at all. `TestSourceReadFirstInsideALoopSurvivesIt`.

`TestATimeoutClimbsTheOptimisationLadder` failed a `nix build` of the
flake — a machine slower or more heavily emulated than the ones this was
developed on could not clear `-O1` inside the 2s the test gave it either, so
the ladder ran out of rungs and the definition it was proving *would* come
home reported the hourglass instead. The same lesson as every timeout in this
section, at a different scale: the test's 400,000,000-iteration workload was
sized against one machine's speed, with about 4x margin at `-O1` on it — real,
but not enough for a builder several times slower again.

Fixed by cutting the workload to 20,000,000, twenty times smaller rather than
the timeout twenty times larger, because it is the fast rungs whose margin
matters: `-O0` only has to be slower than `-O1`/`-O3` to exercise the climb,
however slow that is in absolute terms, but `-O1` and `-O3` have to fit inside
whatever the real budget turns out to be on a machine nobody has measured. At
the new size they take tens of milliseconds here rather than hundreds, which
is margin an emulated or oversubscribed builder can actually spend. The
timeout also grew, 2s to 3s, since raising both costs nothing when neither
rests on the other.

Before that, `internal/build` had outgrown its own timeout twice, for the same
reason both times: it compiles and runs a program per case and the case list
only goes up. 33 minutes to 42 over one afternoon, which is why the timeout is
not 40m; then 63 to 65 when `turns` and `cleave` brought 23 cases with them,
which is why it is not 70. Both times it failed as a *timeout* rather than as a
test, which reads like a hang and is not one. `make test` and CI now allow 100
minutes on a 65-minute run, with the job at 115.

Two things worth keeping from the second time. The headroom is the point and it
has to be read, not assumed: the run that prompted this *passed* at 3910s of a
4200s budget, and a green exit code five minutes from the edge is the same
warning as a red one. So when a change adds cases, read the elapsed time.

And the gate is deliberately in two halves — `-short` for everything, and the
four-way differential corpus alone in a job of its own — because between them
they need more than either budget. Running `go test ./...` without `-short`
puts both under one timeout and fails at the corpus with no test having
actually failed. That is not a slower machine, it is the wrong command:

```
make test                                                        # 65 min
go test -timeout 80m -run TestOptimisationsPreserveMeaning ./internal/build/
```

Before that, the last red was `docs/tutorial.md:548` — a Twine of two addressed
with the words for a Twine of three — fixed in `a0af030`, and every run since
has been green on both jobs.

What is worth keeping from it is why it got through: the prose around the
example was updated and the fenced example under it was not, and the check that
would have caught it lives in `internal/build`, which takes half an hour. The
guard is not more discipline, it is knowing that the check is cheap on its own:

```
go test -run TestDocumentationExamplesRun ./internal/build/    # 49s
```

129 snippets, no shared state. That is the first thing to run after touching a
document, and it is a minute rather than the half hour that made it skippable.

## Done

One line each; the detail lives in the commits.

- [x] **A tutorial for `daes daemar`, built from nothing.** `docs/games.md`:
  twelve sections that each add one thing, from the line that brings the module
  into scope to a forty-line game that catches falling stars. Every one of its
  eighteen code blocks is compiled by `TestDocumentationExamplesRun` and
  fourteen of them have their output checked against what the page says, so the
  page cannot rot — which also meant every example had to be written to
  *terminate* under a pipe with nothing typed, and the printed frames are part
  of what is checked.

  What it covers: the module's consent argument; the one decision (the module
  owns the loop) and the `Weaving` a step answers; three ways to build a screen
  and the fact that a screen is a Pattern, so `place`, `cells` and `warp` are
  already there; `Hue`, `Bright`, `Plain` and `glyph`'s background; a world that
  changes; `parley` against `play`; reading a frame with `key` and `tick`; why a
  game has more than one speed and how `beat` is the whole of the answer;
  holding a key, what a TTY will and will not report, and the measured table
  showing `down` at 17 frames either way against `key` at 14 and 8; `noise`;
  `wide`/`tall` and the environment overrides; the complete game; and how to
  record a transcript and test one.

- [x] **The game verbs hover as manual pages, not types.** Asked for directly,
  and the complaint was exact: `play :: Earth -> (w -> Sense -> Weaving w Air)
  -> (w -> Pattern Glyph) -> w -> Air` says everything about the shape and
  nothing about the meaning — which Earth is the frame rate, which function
  thinks and which draws. Every verb the module brings now has a page in
  `internal/docs/games.go`: the call with its arguments named, a line per
  argument saying what it *is*, what comes back, and one line of a real
  program. The signature is rendered underneath rather than repeated in the
  page, so there is one place to change it.

  Only the game module. `add`, `sum` and `nth` are what they look like, and a
  page on one of those would be a second place to keep its documentation — a
  test says so in both directions. Two more hold the pages shut: every module
  verb has one, and a page names one argument per argument its signature takes,
  with the call line spelling exactly those names.

- [x] **A constructor that carries nothing, first built inside a region, was a
  dangling pointer for the rest of the program.** Found by asking why
  `snake.weave` draws its first frame in colour and every frame after it in
  none: the `Hue` the glyphs name is a singleton kept in a static, the game
  loop's draw region was the first thing to build it, and the release at the
  end of that frame took it back. Every later frame read whatever the arena had
  put there since — `\033[32m` became `\033[44m` and then nothing.

  Not a game bug. The same shape segfaults a plain tail-recursive loop whose
  turn is the first to name one, which has been true since the loop regions
  landed. It is the third memoised global — a `remember` table refuses the
  region, a top-level value is forced before it — and the only one that can
  simply be built up front, because it depends on nothing. `main` now interns
  them all as its first act. The corpus case that would have caught it is in
  `TestOptimisationsPreserveMeaning`, which already runs a releasing-only
  build; the shape was just never in it.

- [x] **An owned collection could leave a loop still writable, one constructor
  in.** A wrong answer, not a slow one, and the third of its family after the
  missing `W_THREAD` in `w_disown` and the fold's own escape. The analysis let
  the collection be named anywhere tail position reached inside a constructor;
  codegen only marked a *bare name directly among that constructor's
  arguments*. So `Held (Box xs)` and `Held (pick Light xs [])` both handed the
  caller a Thread still marked owned, and the next loop over it wrote through
  the value the earlier one had answered with — visible only by reading the
  older Thread after the later loop has run, which is how the two new cases in
  `TestOptimisationsPreserveMeaning` are written. The two rules are now one
  rule: `ctorEscape` walks into nested constructors and marks what leaves, and
  `walkEscaping` allows exactly that and reads everything else. `Held (Box xs)`
  gains the optimisation it never safely had; `Held (pick …)` loses it and
  copies.

- [x] **`Gentled` from `solve` carries the loose unknowns** — `(point, free, dirs)`, so `bond free dirs` says which unknown each direction moves.
- [x] **Verbs named after the Powers, and `parse` retired.**
- [x] **Indexing, membership, and the endless Thread that repeats** — `nth`, `has`, `glean`, `cycle`, `weft`, `digit`.
- [x] **A rename ledger**, so a retired name cannot come back anywhere.
- [x] **The REPL accepts an incomplete definition**: exhaustiveness is a soft diagnostic.
- [x] **The language server's empty replies** now send `result: null`.
- [x] **The language server inside ` ```weave ` blocks in Markdown.**
- [x] **More than one bare expression per file.**
- [x] **A pipeline blames the stage that failed**, not the head of the chain.
- [x] **The graph verbs, and `spin`/`flip`/`perms`** — `reach`, `route`, `toposort`.
- [x] **`weave test`**, over the `.in`/`.out` pairs beside a program.
- [x] **A local function can call itself.**
- [x] **`harvest`**, `glean` but `Gentled` with the element that would not convert.
- [x] **A number literal takes its Power from context.**
- [x] **In-place updates inside a fold**, so `braid` is as fast as the recursion.
- [x] **`Twine`, not "tuple".**
- [x] **Taking a Thread apart in a pattern** — `[a b]` and `[x ..rest]`.
- [x] **`gives`, `is` and the hole words**, spellings of `:`, `=` and `_`.
- [x] **A Water prints exactly**: the shortest text that reads back the same.
- [x] **`inc` and `dec`.**
- [x] **Vim motions and history in `weave repl`**, on raw `syscall.Termios`.
- [x] **`commentstring` for Neovim.**
- [x] **HAMT nodes grow with headroom**, so a path copy is not a realloc per insert.
- [x] **A benchmark suite against Go**, `make bench`.
- [x] **Documentation that cannot rot**: generated `docs/verbs.md`, a staleness test, and a test that every ` ```weave ` block compiles and prints what it says.
- [x] **`dijkstra` owns its working structures.**
- [x] **Specialise a verb standing on its own as a stage.**
- [x] **In-place updates for `Web` and `Circle`**, one ownership bit per trie node.
- [x] **Mutual tail calls**, compiled as one loop with a state variable.
- [x] **Unambiguous rendering**: `Show` prints text quoted inside a collection, and only inside one — at the top level the text is the answer.
- [x] **`weave fmt -`**, reading stdin.
- [x] **Pairwise and deeper verbs** — `pairs`, `cross`, `combos`, `windows`, `flat`.
- [x] **weave.nvim, and the nixvim wiring.**
- [x] **`Weaving` at runtime, and `dijkstra`.**
- [x] **`remember` — memoisation**, keyed on the arguments.
- [x] **`flow` — endless sequences**, which exist only as a fused loop.
- [x] **Tree-sitter grammar**, with the highlighter queries generated from it.
- [x] **`_` for the argument you did not name.**
- [x] **User-defined sum types**, with Maranget exhaustiveness.
- [x] **A flat hash table for a map the compiler owns** (dual representation).
- [x] **`remember` has a table of its own**, not the general map.
- [x] **The arena reuses what is provably dead** (free lists).
- [x] **A pair that is taken apart is never built** — `zip` and `items` fusion.
- [x] **A function hands back the Threads it built and nobody else can see** (escape analysis).
- [x] **Structured input parsing: `delve`.**
- [x] **A map is read back without a comparison sort** (radix-sorted iteration).
- [x] **`zipwith` is a producer, not a call.**
- [x] **A Thread can be edited** — `weld`, `mend`, `sever`, `strands`, `plait`, `cull`, `thread`.
- [x] **`split ""` was handing back Fires typed as Air.**
- [x] **The boxing was already gone; the fold's flag was not.**
- [x] **A `Held` of a Power is not a box.**
- [x] **`weave run` prints every bare expression**, not only the last.
- [x] **Ghost text per pipeline stage**, one value per source line a chain spans.
- [x] **`this`, `that`, `fore` and `aft`** — the first two arguments, and the two halves of the first.
- [x] **`as` implies a verb**: `as f` is `through bend f`, as `where p` is `through sift p`.
- [x] **`scan` is a fusible stage**, one running total per element, so `sums` is `scan add 0`.
- [x] **`dupe`**, the first element seen before — a `seek` with a memory.
- [x] **`gentle`**, a braid that stops when the step answers `Gentled`.
- [x] **The formatter reaches for the words**: `where`/`as` in the wordy style, `| sift`/`| bend` in the terse one, and the hole words wherever a lambda's parameters can be dropped.
- [x] **The formatter defaults to the wordy spelling**; `weave fmt -terse` prints the symbols.
- [x] **The formatter refuses a program it cannot parse**, rather than printing it with the unreadable part missing.
- [x] **Ghost text on an endless chain**: a chain holding a `flow` or a `cycle` is traced whole, since a prefix of one would not compile.
- [x] **`else` and `failing`**, particles for `through otherwise` and `through snag`.
- [x] **`snag`**, `rescue` from the other side: the value a Weaving stopped on, or a default.
- [x] **`siftidx` and `idxs`**, the all-of-them twins of `seekidx` and `idx`.
- [x] **Taking out is as cheap as putting in.** `forget` and `remove` write through on an owned Web or Circle, and a flat map forgets flatly rather than turning itself into a trie to lose one key. Both were ~50× slower and ~12× the memory of their adding twins.
- [x] **Advent of Code, from inside the editor** — `:AocInput`, `:AocProblem`, `:AocSubmit`, `:AocTime`, with the puzzle read off the directory names and the session cookie read from a file.
- [x] **Ghost text survives a compile error.** `weave trace` leaves out the top-level items the mistake reached and reports the rest, at the lines they are on, so the values stay put while a line is being typed.
- [x] **The formatter breaks one long stage across lines**, at its arguments, with a further indent so a continuation cannot be read as the next stage.
- [x] **A ward's arms may be bracketed on its own line** — `ward c (Light : 1) (_ : 0)` — which is also the only form an expression has room for.
- [x] **`weave docs`**, the reference as a searchable page served on localhost (or written out with `-o`), generated from the prelude and the lexer's keyword table: every verb, a second gloss for someone who already writes Weave, the eight language cameos, and the death gate.
- [x] **`high`, `low`, `highidx`, `lowidx`, `seekidx`** — the largest and smallest elements, and where they and the first match are.
- [x] **`dupe` says where as well as what**, answering `Hold (Earth, a)`.
- [x] **`twist i f xs`**, `mend` when the new value is worked out from the old one.
- [x] **Range verbs** — `overlaps`, `overlapping`, `within`, `spanning`, `holding`, `width`, over inclusive Twines of anything ordered.
- [x] **A Thread updates in place.** `mend` threaded through a loop writes through instead of copying the whole array; 200,000 updates of a 1024-element Thread went from 20.3 s and 3139 MB to 0.00 s and 10 MB.
- [x] **`pick`'s branches are tail position for the in-place analysis** too, as they already were for tail calls. The same loop was 0.00 s written with `ward` and 23 s written with `pick`.
- [x] **Filler words: no more for now.** A word that could ever be a verb silently rewrites working code, so `of`, `at`, `from`, `in`, `by`, `with`, `and`, `or` and `not` are permanently out.
- [x] **`thread` casts a Twine to a Thread.**
- [x] **Completions say they are plain text.**
- [x] **The grammar knows a ward's bracketed arms.** `ward c (Light : 1) (_ : 0)` is a `ward` with `ward_arm_inline` arms rather than `c` applied to two lambdas, so structural selection and folding see the right shape; a ward is an atom, as it is in the compiler's parser, but only in its inline form.
- [x] **An editor answers in the reference's voice.** Hover, completion and signature help show `weave docs`' gloss rather than the plain description diagnostics keep, and a test fails if a verb has no gloss to show.
- [x] **The flat table packs itself when keys and values are both unboxed.** Sixteen-byte slots instead of thirty-two, one shared tag per column, one int64 compare to probe; day 22 went from 622.5 ms and 387 MB to 516.9 ms and 261 MB, and `raw/mapbuild` from 175.0 ms and 98 MB to 125.2 ms and 50 MB.
- [x] **Six verbs out of Advent of Code 2025** — `settle` (the fixed point), `clumps` (connected components), `couples` (every pair as Twines), `index` (value to position), `squeeze` (a sparse axis made dense) and `mesh` (overlapping ranges merged). Days 4, 5, 8 and 9 rewritten on them; day 5's part two went from a seven-line hand-written sweep to one line. `settle` never returns when nothing settles, exactly as a recursion that never bottoms out never returns.
- [x] **Every Eq type really compares.** `w_compare`'s default arm answered *equal* for anything it had not been taught, and a Pattern is Eq — so two grids were the same grid whatever they held, `settle` over a grid stopped after one round, and a Pattern in a Circle collided with every other Pattern. Patterns now compare in reading order, with shape breaking a tie.
- [x] **The grid producers fuse.** `knots` and the four neighbour verbs join `span`, `flow`, `zip` and `items` as producers the loop generates rather than builds, and a *generated* producer is now worth fusing with no stages at all. Advent of Code 2025 day 4: 628 ms to 93 ms.
- [x] **`couples` and `enum` are pair producers**, so the Twine every caller takes straight apart is never built. Day 8: 592 ms to 485 ms.
- [x] **A lambda written on the spot fuses on its own.** One stage, or a consumer's predicate, is enough when the function is a lambda: what goes away is a heap closure built every time the enclosing function runs, plus an indirect call per element. Day 12's peak heap went from 2.5 GB to 1.6 GB and its nine million closures to none.
- [x] **`tallies` and `tallied`, the summed-area table**, and **`carve`**, which is `words` with the separators named. Day 9's twelve hand-written lines of running sums and four-corner arithmetic became two, and its padding went away entirely — `tallied` owns the corners, so only the flood's own border is left to shift by. Day 10's eight-line `tokens`, six chained `replace` calls before `words`, became `carve "[](){} " l`. The year is 368 lines now, from 380.
- [x] **`Link`, the disjoint sets** — `link`, `bind`, `bound`, `clumped`. The question `clumps` cannot be asked: `clumps` answers who is joined to whom once the joining has finished, and Kruskal's algorithm asks it while it is still going on. Day 8's hand-rolled union-find over a Web — `root`, `merge`, `sizes`, `add1` and a tuple threaded through the loop to carry the map back out — became four named operations, 1174 characters to 952. Which values exist never changes, so a bind copies only two int32 arrays, and a Link threaded through a loop copies nothing.
- [x] **A loop that skips the update keeps the in-place path.** Handing a collection straight back into its own slot is as single-threaded as writing to it — the next turn holds exactly the reference this one did — and the analysis was reading that bare mention as a second reference. So a loop with a branch that skips the update, which is most loops, copied on *every* turn including the ones that did update. Found by `Link`; it was always true of Webs, Circles, Patterns and Threads.
- [x] **The vocabulary audited for duplicates, gaps and over-specific verbs.** `head` and `tail` retired — exact spellings of `first` and `drop 1`. `bin` retired in favour of `base`/`unbase`, which do any base from 2 to 36 and, unlike `bin`, can read one back. `sited`/`sites` added for the grid search two programs wrote by hand. `earths`, `waters`, `spans`, `contains` refiled under Text and `most` under Maps, where their types always said they belonged. `pairs`/`couples` and `freq`/`index` — same signature, opposite meaning — now name each other in their own descriptions.
- [x] **SPEC.md's examples are checked.** They never were: the doc-example test globbed `docs/*.md` and README.md, and the spec sits at the root. Four of its chains had stopped compiling. A ```weave-part fence marks an illustration written with names it never defines, which is most of what a spec shows — parsed, so the syntax cannot rot, but not run.
- [x] **The prose caught up with the code** — the `Ply` Talent, `spans`, `priors`, `settle`, `clumps`, `couples`, `index`, `squeeze`, `mesh`, `carve`, `tallies`, `tallied`, `Link`, `sited`, `base`, the packed flat table, `weave build -tally`, the fusion rules and Pattern comparison, across README, SPEC and the tutorial.
- [x] **Five more from the audit, found by measuring rather than guessing** — `under` (the places of n things: `span 0 (sub n 1)` was written eight times across four programs), `copies` (`repeat` for a Thread), `warp` (a grid laid out from its knots, which `weft` cannot do), `woven` (`holds` for the other half of the pair) and `covers` (the containment `union`/`inter`/`diff` left unasked). Day 8 also turned out to be writing `sort | rev | take 3` for a `top 3` that already existed. Advent of Code 2025 is 345 lines now, from 380 when the round started.
- [x] **In-place updating is a blacklist now, not a whitelist.** A verb may read a threaded collection unless it can *keep* it: nine hand back a window on the argument's array and three hand the argument itself back, and beyond those the type decides — the collection's own type constructor must not occur in the call's result. That covers the whole prelude and the program's own helpers, where the old rule blessed about seventeen verbs per collection and refused the rest. `gentle` joined `braid` as a fold that owns its accumulator.
- [x] **A miscompile the widening uncovered, present since the analysis was written.** The arguments of a tail call are evaluated in order into the loop's slots, so an update at one writes through before a later one is evaluated: `fill (sub n 1) (put w n n) (add acc (len w))` read the map after the write it had not yet performed, and answered 209 where the copying build answered 190. `len` was on the old whitelist, so this was always reachable — the differential suite found it the moment reading was wide enough to make it easy to write. A sibling argument of the updating call may no longer mention the collection at all.
- [x] **A Twine of state may be a fold's accumulator.** Carrying `(collection, position)` through a walk is how you carry two things, and it used to be the worst shape in the language — the whole collection copied once per element. A Twine the step takes apart on entry and rebuilds on exit has one reference to each half, so the half that is a collection is as single-threaded as a bare accumulator. The update must sit in that half's slot and no other slot may mention it, since the slots are evaluated in order.
- [x] **A named fold step is read back as the lambda it is.** One clause, patterns that cannot fail, not recursive, not `remember`ed — then a definition *is* a lambda under another name, and inlining it puts the body back where the closure, the call per element and the ownership analysis all already work. Lifting a step out to a name, which is what you do the moment it grows past a line, used to cost all three.
- [x] **A reported program went from 10.1 s and 1.2 GB to 6 ms and 1.8 MB** — a walk over 20,000 elements carrying `(thread, index)` through a `gentle` with a named step. It needed both of the above and `gentle` being wired in at all.
- [x] **Chained updates, and a lambda a verb is holding.** `put (put w a 1) b 2` is as single-threaded as one update — each link hands its result to the next. And a lambda written out as a direct argument to a verb cannot outlive the call, so a mention of the collection inside it is a read like any other: `span a b | bend (j : nth j xs)` reads a Thread through a closure that is gone before the next statement, and refusing it used to cost the whole loop.
- [x] **`w_disown` covers `W_THREAD`.** It had four of the five ownable types, so an owned Thread escaped a loop still writable and a second loop over it wrote through the first loop's result. One word; it hid because the shape that shows it has to read the older value *after* the later loop has run, and nobody writes the test that way.
- [x] **Consumed parameters, so the copy that fix reintroduces lands only where it is needed.** A function whose collection parameter is single-threaded within its body and whose result is that collection is written twice: `wu_f_move` keeps the ownership it was handed, `wu_f` is `w_disown(wu_f_move(…))`, and only a call site the analysis has itself cleared uses the first. That carries the ownership across a call boundary — `fill occ ks is ks | braid … occ` handed a board it owns hands one back — and an optimistic fixpoint makes it work through recursion, which is what a loop written as a function needs. Ownership now composes: a variable the generator holds, an update that writes through, and a call the collection was handed over to are all "owned", so `mend 1 2 (one t)` writes through what `one` gave back.
- [x] **Day 12 was depending on the missing disown, and it was wrong.** A minimal backtracking search over a board answered `Shadow Shadow` in place where copying answered `Light Light`: the board `fill` returned stayed writable, so a branch that failed left its placements behind and the search pruned cells that were never occupied. It got the right answer on the real input by luck. See the rewrite below.
- [x] **A `Held` of anything is not a box.** Only a Held of one of the Powers kept its value where it stood; everything else — a Thread, a Web, some text — allocated a WHold. The payload is eight bytes either way, an int64 or a pointer, so size was never the reason. The one shape that genuinely cannot be flattened is a Held of a Held, since there is one `aux` field and the inner one is already using it. Advent of Code 2025 day 8 was building six million WHolds, one per element it read out of a Thread of Threads: 183 MB of its 435.
- [x] **The empty Thread is one object for the whole program.** `else []` is how every program says "nothing was there", and it allocated a header holding nothing every time it was said — another 183 MB of day 8's 435. It is never owned, so an update to it copies like any other shared collection, and the release path knows to leave it alone.
- [x] **A Thread of Earths is packed**: eight bytes to the element, the shared tag in the header, and one predictable branch in the accessor every reader already went through. `earths`, a fused chain whose result is `Thread Earth`, and `rev` build them; `take`, `drop`, `sever`, `chunk`, `windows`, `strands`, `takewhile` and `dropwhile` hand back a window on the payloads rather than unpacking; everything else asks `thr_boxed` and gets an ordinary Thread once. Day 22: 682 ms and 566 MB to 546 ms and 351 MB.
- [x] **`dupe` says where the repeat was seen before**, so the length of a cycle is one subtraction rather than a second pass over the Thread. It costs nothing: a Circle is a Web whose values are all `Light`, and the flat table's cell is two int64s either way, so the slot the position went in was already there holding a constant.
- [x] **Every parameter is highlighted as a parameter**, not just the first. A tree-sitter field that repeats binds once per pattern, so `(definition parameters: (identifier) @variable.parameter)` captured `l` in `rvrs l i t` and left `i` and `t` to fall back to plain `@variable` — two colours for one thing. A quantified capture takes the run, and a second pattern takes the run after a leading pattern, which is how a clause dispatching on `step 0 xs p` gets its names back.
- [x] **The hole words redone.** `it` retired — nought uses, and a third spelling of `_`. `former`/`latter` became `fore`/`aft` with `mid` between them at three, which is what `dupe` now answers with. The point is that the two questions no longer wear one costume: `this`/`that` are demonstratives and say *which argument*, `fore`/`mid`/`aft` are positional and say *which component of the first*. `aft` is the last of however many there are, so `add fore aft` reads on a pair and `fore mid aft` on a triple, and it is a `mid` beside them that settles which. Nothing names the middle of four, deliberately: at that width a pattern says it better.
- [x] **A word per width, which is what finally worked.** `former`/`latter` are the halves of a Twine of two and `fore`/`mid`/`aft` the parts of one of three, so a word carries its *width* as well as its position and a group holding one can be desugared where it stands. Two earlier spellings named a position relative to a width — "the latter of three", "the last of however many" — and a relative word cannot be resolved until the type is known, which is later than the parser and, for a bracket group whose parameter type is settled before its argument arrives, later than it can be asked for at all. Each of them worked in a pipeline stage and failed in brackets or as a function's argument. This one works in all three, at both widths, which the tests now check one by one. Mixing the widths in one group is refused rather than guessed at.
- [x] **`solve`, and it answers with a Weaving.** A Pattern of Earths read as an augmented matrix: `Woven x` when the equations pin one whole-number answer down, `Gentled (point, directions)` when they leave a solution set. The Gentled side carries a point as well as the directions because the answer is point + span(directions); an empty point means no whole answer was found, and empty directions beside it mean there was nothing to find. Integer elimination throughout — rows combined by what their gcd leaves and divided by their content after — and anything that would leave an Earth stops the program rather than wrapping. Forty lines of Advent of Code 2025 day 10 were this.
- [x] **Every verb that answers from one element may stop an endless one.** The list was `take`, `takewhile`, `seek`, `first`, `any`, `all`, `dupe` and `gentle`; `seekidx`, `none`, `idx`, `has`, `nth` and `second` stop just as surely and were refused — `flow (mul 2) 1 | idx 1024` would not build. Being on the list means being a fused consumer, since only a consumer the loop knows about can end it, so each of them gained a loop arm. `nth` rides `Strand` rather than Thread, so it is the one that has to be asked whether it is walking text.
- [x] **A saturating application does not copy the closure.** `w_apply` copied the closure and its slots on every argument, including the last, where nothing has to outlive the call. A predicate given its captured argument and then called once per element — `knots g | sift (reachable g)` — cost two allocations *per element*: 87 MB of day 4's 105, and a third of its runtime.
- [x] **A read through a lambda is a read even when the call builds a collection.** The result-type rule is about the collection being *handed over*; a collection only mentioned inside a lambda the call is holding was never given to the callee to put anywhere, and the walk of the lambda's body already refuses every way the closure could hand it out. All that is left to rule out is the closure surviving, which needs a function in the result. Day 10's back-substitution reads the solution vector inside a `bend`, and the old rule saw a Thread in that `bend`'s result and gave up — a copy of the whole vector per row.
- [x] **A collection the loop owns may leave inside a constructor.** `Held xs` is how a search answers, and it is the same escape a bare mention is, so it gets the same disown. Refusing it was the rest of what day 10's back-substitution was paying.
- [x] **Sorting is Weave's own, and an Earth key is sorted by its digits.** `qsort` compares through a function pointer, moves elements byte-wise, and is not required to be stable — and stability is not optional for a verb that orders by a derived key and is then walked. So: a bottom-up merge sort, stable by construction; and past 256 elements, when every key is an Earth, a least significant digit radix sort over the bytes that actually vary, which is three passes rather than nineteen and has no branch in the inner loop. Day 8's half a million edges went from 171 ms to 58 ms.
- [x] **A binding may take its value apart**, the way a parameter already could. `weave (a, b) is p` locally, and `(width, height) is dimsOf Source` at the top level. A bare name is still a name — `weave x is 1` binds and does not match — so the shapes that count are the bracketed ones and `_`, which is what anyone reaches for. One pattern and no alternative means it has to cover everything, so a refutable one is the same soft diagnostic a one-armed ward gets. The top-level form expands, between parsing and checking, into a hidden definition holding the value and a projection per name: a top-level value is a memoised accessor, so the expression runs once however many names read it, the dependency order falls out of the free variables, and the generated ward carries the exhaustiveness check. `weave trace` reports the line once, under the pattern, holding the whole Twine — the projections report nothing. The formatter reads the parse tree, so it still prints what was written.
- [x] **A right answer fetches part two on its own.** `:AocSubmit` reported the verdict and left you to run `:AocProblem!` yourself, which is a step nobody wants to remember at the moment they have just solved something. A correct answer now refetches the day and writes it, and a window already showing the problem is reloaded and scrolled to `--- Part Two ---`. It opens no window that was not open: a submission is not a request to read.
- [x] **`repeat` lays a Thread end to end too.** It was text-only, so a Thread had to be written `copies n xs | flat` — which builds the outer Thread of n copies purely to throw it away. Its shape is `a -> a` with the count, which is a `Ply` shape, so it carries the Talent like `turn`, `take`, `rev` and `weld`. `copies` keeps the other question: n of the same *element*.
- [x] **`nth`, `first` and `last` read text as well as a Thread.** They answer with an *element*, and what an element is depends on what it came out of — a Thread of `a` holds an `a`, some text holds a Fire. That is a relation between two types rather than a property of one, so no Talent can say it, which is why `Ply` carries `take`, `drop`, `sever` and `rev` and stopped short of these three. It rides as a `Strand c e` constraint instead: recorded when the verb is instantiated, settled when the call is typed, and defaulting to the Thread reading anywhere the container is not known — which is exactly what the language did before, so nothing that worked stops working. Text is read by rune, so a multibyte character is one element.
- [x] **`under n` is generated rather than built.** It is the span 0 to n-1 written the way anyone who wants "the places of n things" writes it, and it was the only allocation left in a Knot Hash written to update in place: 3,858 Threads for 1.4 MB in a loop that needs none. That program now holds 202 KB where it held 1.7 MB.
- [x] **`drop` and `dropwhile` are fusible stages**, the mirror of `take` and `takewhile`. Being stages is what lets an endless producer survive one: `cycle xs | drop 7 | first` used to be refused with "this pipeline would never finish", because the chain broke at the `drop` and the `cycle` had to be built — even though the hint it printed named `first` as a valid ender.
- [x] **`weld` carries `Ply`, so text welds as readily as a Thread.** It never names the element type — its shape is `a -> a -> a`, the same as `rev`'s — so it always fitted the Talent and had simply been left out of the round that added it.
- [x] **`turn` and `wrap`, for the ring shapes.** `turn n xs` shifts a Thread round — what comes off the front goes on the back, a negative count turns the other way, and any count works however far past the length it is. It carries `Ply`, so text turns by rune too. `wrap i xs` is `nth` on a ring: the index goes round rather than falling off, so `wrap (neg 1)` is the last strand and only an empty Thread answers `Stilled`. Between them they are what a `Wheel` type would have been wanted for, without a second sequence type whose verbs each need their own ruling — and without pretending an array with modulo indexing is the O(1) splice a marble-mania ring actually needs.
- [x] **A line that asks for the whole machine reports `⊘`, and the rest of the file still reports.** The same bargain as the hourglass, for the other way a half-written definition ruins an afternoon. Time is the tracer's to keep, since a program that will not finish cannot be asked to notice; memory is the program's own, since only it knows what it has taken — every byte a program gets from the operating system passes through one place in the arena, and that place counts and stops. It comes in through `WEAVE_MEM_CAP` so that a traced program and a run one are the same program, and out through an exit code of its own so a ceiling is not mistaken for an ordinary failure. `weave trace -memory` is 6144 MB by default and the plugin passes its own.
- [x] **A line that runs out of time reports the hourglass, and the rest of the file still reports.** `weave trace -timeout` runs the program under a limit, keeps every record that arrived, gives the first item that never reported a `⧖`, blanks it out of the source and runs again — the same bargain Salvage makes with a line that will not compile, for the same reason. The runtime flushes each record as it writes it, so a killed run keeps what it had already said. Four turns, so a file that is slow all the way down still comes back. The editor plugin passes its own timeout down and reads records whatever the exit status, instead of killing the compiler and throwing away everything it had.
- [x] **Hovering a name where it is bound says what it is.** The checker records types for uses, and a binder is not a use of itself, so a parameter, a `weave` name or a name a pattern takes apart answered nothing at all — worst of all for a parameter used nowhere yet, which is exactly when the question gets asked. Every binder is recorded now, and a binder is answered as itself: a parameter called `sum` is a parameter, not the verb it shadows.
- [x] **The formatter no longer turns a Thread of one into a Thread of two.** `[(inc x)]` came out `[inc x]`, which reads back as two elements. Elements are comma-separated when any of them is not an atom — but the comma that does the separating is never written for a single element, so a Thread of one is always written the space-separated way and keeps the brackets that make it one thing.
- [x] **`weave trace -watch f` shows what a function's names held, call by call.** Ghost text answers "what does this line hold", which has one answer for a top-level definition and no answer at all for a line inside a function body — so the inside of a recursion was the one place in a program with no ghost text, and it is where a bug is most likely to be. Every binder in the watched function records on every call: parameters, `weave` names, the names a pattern takes apart, and what the call answered. The call number is a local rather than a global, so a recursion unwinds correctly and call one answers last. It is bounded at both ends — the first 24 calls written as they happen, the last 24 held in a ring, the count between them — because the head is where a base case that never fires shows up, the tail is where a loop that will not settle does, and neither is in the middle. Records go out on the same stream marked `@`, so anything reading the by-line records skips them. Two things had to give way: a watched function is not inlined into a fused loop, since a `gentle` step lifted out to a name is the commonest thing to want to watch and inlining it would put the body back where it was invisible; and the counter is bumped inside the tail loop, because each turn of that loop is a call. `:WeaveCalls` runs it on demand and shows the table in the window an LSP hover uses.
- [x] **A binding inside a function body reports the first value it ever holds.** Ghost text and nothing asked for: a `weave` inside a recursion now says what it was the first time through, on its own line, where before it said nothing at all. One value where there are many, and the first rather than the last because the first is the call you would have made by hand — the rest are what `-watch` is for. The flag is per binding site rather than per function, which costs one predictable branch and is right for every shape at once: a lambda inside the body, a binding under a `ward`, a self tail call coming round again. It reports out of a fused loop too, since a step lifted out to a name is inlined and that is exactly where a body is hardest to see — but only for a body that came from a *named* definition, because a lambda written out on the spot has the call's own lines and the chain already reports those. It survives the line that never finishes: a `gentle` that times out still shows what its first step held.
- [x] **The language server survives what any one message does to it.** Reported as "the LSP goes iffy and `:LspRestart` will not fix it, I have to restart nvim" — which is the signature of the *process* dying rather than the server misbehaving: a client whose process was reaped cannot be revived by restarting it, only by an editor that starts a fresh one. Three ways it could die, all now closed: a panic anywhere in the front end took the process with it, and is caught, logged with its stack, and answered as an error on that request; a body that would not parse as JSON was fatal, and is now stepped over, since the body was read whole and the stream is still in step; and a header block with no `Content-Length` was read as end of input, so a stray blank line stopped the server outright. Only losing the framing is still fatal, because once the stream is out of step there is no honest way to find the next message. `WEAVE_LSP_LOG` names a file to write every method, its timing and any panic to — stdout is the protocol and stderr is the editor's, so a server with something to say to a person needed somewhere else to say it.
- [x] **The call window fits the window.** `:WeaveCalls` laid out a table as wide as its widest value, which wrapped, and a wrapped table is not a table — nine columns of a real program came back as unreadable ribbon. Columns are sized against the room there is now, the widest giving way first because it is the one that can spare it: `{0 2 7 0 …` says what a Circle is doing as well as the whole of it does, while a one-digit index says nothing at all once it is cut. No pipes and no outer border, a rule under the header, the call number right-aligned as a count, what the call answered moved to the last column, the block fenced so the client renders it fixed-width instead of reflowing it as Markdown, and wrapping turned off in the float so anything still too wide is scrolled to rather than folded over.
- [x] **`:AocTime` says what you already answered, not just that it was wrong.** The verdict alone is the least useful half of a wrong answer: "too high" tells you nothing you can act on, and *which* answer was too high tells you what the next one has to be. Every submission is now appended to `.aoc-answers` beside the program — when, which part, the answer, the verdict — and the report lists the distinct answers tried per part with what came back. The bracket is stated outright rather than left to be worked out: a `too low` is a lower bound and a `too high` an upper one, so two of them say the answer is *between 4000 and 9000*, which is the whole reason the site bothers to say which way you were wrong. Only whole numbers count as bounds, since nothing else compares. A submission held back by the cooldown prints the same report, because that is exactly when it is worth reading.
- [x] **`:AocSubmit` refuses an answer already known to be wrong.** Two ways the record can rule one out before the request goes: the same answer graded before is graded the same way now, and a bound already found puts everything past it out of reach — an answer at or below a `too low` is too low whatever else is true of it. Both cost a submission and the ten minutes after it, which is the whole point of not spending them. Only a verdict the site actually reached counts: `too soon` means the answer was never graded, so repeating it has to be allowed. `:AocSubmit!` sends it anyway, which is what the bang already meant for the wait.
- [x] **A fused `gentle` builds neither its Weaving nor its state Twine.** The largest measured miss in the compiler, and it is gone: the trampoline walk of 2017 day 5 went from **2.9 GB and 5.5 s to 51.7 KB and 0.46 s** — nine allocations for the whole program, twelve times faster. Four allocations a turn, 112 million of them, every one dead before the next turn began. Two objects, and both were built only to be taken straight back apart by the very next lines of the loop. The Weaving: `res = step(...); if (w_data_index(res)) break; res_acc = w_data_field(res, 0);`. And the state Twine, taken apart by the step's own pattern on the way in and written out again on the way out. So the step is compiled in *statement* position instead — `Woven x` assigns, `Gentled y` assigns and sets a flag — and a state Twine is carried one component to a variable. Both are put together once when the loop ends, because `gentle` answers with a Weaving and `failing` reads which case it was. Every component is worked out before any is assigned, since the second half of a state Twine routinely reads the first and writing it early would be reading the next turn's. It is all-or-nothing per loop: the shape is checked before a line is emitted, so a step ending in a `ward`, or handing on something that is not a Twine written out on the spot, compiles exactly as it did. Eight shapes went into the differential corpus, including the ones it declines — and they earned their keep at once, turning up a bug older than this work: a `gentle` folding into a Web reserved its capacity against the loop's *answer* rather than its accumulator, which for a `gentle` means reading a WData as a WMap. Undefined behaviour that happened to be harmless, invisible until the Weaving stopped existing until the loop was over.
- [x] **A fused fold hands back what its turn allocated**, so a backtracking search forgets the branches it abandons: day 10 went 893 ms to 98 ms and 297 MB to 7 MB, behind four escape conditions and `-no-regions`.

## Performance

- [x] **A verb handed to an inlined definition is called directly, not built as a
  closure** (substitute.go), and `contains` scans with memchr: 2022 day 11 went from
  703 to 483 million instructions.

- [x] **A loop that allocates nothing no longer marks a region every turn.** See
  allocfree.go: the `loop` benchmark went from 132 ms to 94 ms.

- [x] **Memory bugs a profile found.** The pass over the slowest Advent of Code
  programs (`docs/performance.md`) read the code the hot loops run, and found
  nine ways a checked program could give a wrong answer or crash. All nine were
  in the compiler before the pass began; each has a regression test.

  1. Blocks on a free list when an evacuating region opened looked older than
     the region, so what a turn built in one was not copied out
     (`staging_test.go`).
  2. What a loop, a `flow` or a search kept in staging blocks outlived it, and
     pointed at storage an outer loop then released.
  3. A `Held` of a Thread, text or Web is that value where it stands, and was
     taken for an immediate: carried across a turn, it pointed at released
     storage.
  4. A board with heap cells, written through in a loop that releases its
     turns, kept cells the release took back.
  5. A packed Thread was unpacked where it stood by any verb that wanted an
     array — inside a region, the release took the array (`weld` onto a parsed
     input corrupted the input).
  6. A flat map shared by two Webs was turned into a trie in place by an insert
     through one of them.
  7. A collection *lent* to a reader was written through, because the reader —
     a loop updating its own parameter, or a fold seeded with it — found the
     owner's mark on it. Eight shapes, every collection type (`lent_test.go`).
  8. `union` and `merge` did the same in the runtime: they start from their
     first argument and insert in place into anything marked owned.
  9. `cells g` is the grid's own cell array and was freed as if freshly built:
     `g through cells through count (eq '#')`, then any allocation that size,
     wiped the grid.

- [x] **Adding to the end of a list no longer copies it.** `weld [x] acc` in a
  fold of 40,000 steps: 7.4 s and 12 GB to 0.01 s and 6 MB. See "Adding to the
  end of a list does not copy the list" in `docs/performance.md`.

- [x] **Adding to text no longer copies it.** `weld "x" text` keeps room the
  way a Thread does (W_AIR_ROOMY): a forty-thousand-character string built a
  character at a time went from 1.5 s and 771 MB to under 10 ms and 6 MB.

- [ ] **Adding to the front of a list still copies.** `weld acc [x]` puts `x`
  first and copies `acc` every time. Room at the front cannot be found from a
  Thread's header without a field every header would pay for, so the answer for
  a program that pushes on both ends is a structure made for it — see the deque
  entry in AOC-TODO — and for one that only prepends, append and `unwind` once.

- [x] **A set of pairs goes in the flat table.** A Twine of two or three
  immediates, up to four parts in all, is packed into one word whose order is
  the Twine's (TWINE_KEY in collections.c); one that does not fit goes to the
  trie as before. 2024 day 6 part 2: 1.55 s to 0.98 s.

- [x] **A map built every turn kept its table.** The flat table's arrays were
  malloc'd and nothing freed one when its map died: a loop building a fresh
  2000-entry map each turn held 190 MB at the end. They come from the arena now
  and go back with the turn — 6 MB. An evacuated table is marked foreign, so its
  staging copy is never handed to the arena, which also closes a latent crash
  where a carried boxed map that then grew passed a staging pointer to `free`.

- [x] **Two of the three shapes the ownership proof could not see.** A
  reference count would have covered these and is not being built, so they were
  permanent until taken one at a time. Two were, and both were far more
  expensive than "cheap on its own" suggested — each was measured before it was
  touched and after.

  | | before | after |
  | :--- | ---: | ---: |
  | a Web through two mutually recursive functions | 630 ms / 1102 MB | **8.8 ms / 10.1 MB** |
  | a helper with a `[]` base case, consuming its Thread | 463 ms / 921 MB | **1.6 ms / 10.0 MB** |

  **A merged group updates in place.** The refusal was on the grounds that a
  proof "would have to hold for every path through every member, not one loop".
  It does have to, and that is the whole of it: the members *are* one loop over
  one slot array, so slot i is the same C variable in every member and a jump
  between them rebinds it exactly as a self-call rebinds a parameter. The proof
  is the existing proof run once per member and required of all of them.

  One thing had to change underneath, and it was a wrong answer rather than a
  slow one. A merged group passed `slots[1]` as its parameter, which is not a C
  identifier, so `emitBound` copied it into an anonymous local — and the
  ownership bookkeeping, which works by name, could not recognise it. The escape
  then left *without* its `w_disown`: a Web handed back to a caller who keeps
  it, still marked writable. Each member now reads its slots into named locals
  first. My own test caught it, which is the only reason it is written here
  rather than shipped.

  **A consumed parameter may be pattern-matched, so long as the pattern binds no
  window.** The rule was "a plain name in every clause", and it is narrower than
  that: what must not happen is a clause handing back a *view* of the array the
  caller gave up, which only a rest pattern does. `f []` binds nothing at all
  and `f [a b]` binds elements — values copied out, not views onto storage.
  Refusing those cost a helper its consumption for having a base case, which is
  how anyone writes one.

- [x] **The third shape: `isFoldOf` knew `braid` and not `gentle`** — a fold that may stop early now owns its accumulator too, and the door it comes through is `rescue`. A Web threaded through a nested `gentle` went **696 ms and 1096 MB to 10.3 ms and 10.0 MB**, which is the plain `braid` control to within noise. Accepting `gentle` is the one-line half and buys nothing on its own: a bare gentle answers a `Weaving`, so the only way one reaches a fold's tail position is `rescue d w`, and the analysis has to look through that. The condition is the default. `rescue` picks `d` when the fold gave up, and writing through means the accumulator's storage already changed by then — so `gentle step t xs | rescue t` would answer a `t` the language says was never touched, which is both the natural spelling of "if an item fails, keep what we had" and exactly the shape that must be refused. A default that does not name the collection is safe, because the collection is dead the moment the default is chosen. The refusal is spelled dynamically: the accumulator is handed to `w_disown` before the `rescue`, so the runtime finds it shared and the first write copies. Verified in both directions by a program that stops after writing — 3 keys with the collection as default, and 5 without the check.

- [x] **A loop the user wrote hands its turns back.** A self-tail-recursive
  definition whose parameters are *all* immediate Powers may release the arena
  at every jump, because the parameters are the only thing crossing a turn
  boundary and none of them is a pointer. `regions.go`'s question asked of a
  loop the user wrote rather than one the fuser built.

  | 300k turns, peak RSS | before | after |
  | :--- | ---: | ---: |
  | a 64-element fused chain a turn | 270 MB | **1.9 MB** |
  | a 256-element Thread built and `unwind`ed a turn | 1219 MB | **1.9 MB** |
  | a Thread state carried across turns | 610 MB | 609 MB — refused, correctly |
  | a `Web` state carried across turns | 469 MB | 466 MB — refused, correctly |

  Flat at 1.9 MB from 100k turns to 10M — a hundredfold range, one number. So a
  Weave loop can now run without end, which it could not before.

  Three things worth keeping from doing it.

  - **The mark is taken once, outside the loop, not once a turn.** Releasing to
    where the loop *started* gives back every turn's storage at once and is
    sound for exactly the reason releasing one turn is. It is less work and
    reclaims more. A per-turn mark cost day 12 20%; hoisted, it is free.

  - **The return path needs no condition**, which looks like the hole and is
    not. A turn releases only when it jumps, so the turn that returns keeps its
    storage; and since no parameter can point into the arena, a returned value
    cannot point into any turn but its own. So the result may be a Thread or
    Air — there are tests for both.

  - `w_mark` and `w_release` are inlined in weave.h now, with the fast path
    being "no chunk taken and nothing freed since the mark", which is two
    counter compares and two stores. The slow path walks the whole chunk list,
    and day 12 releases fifteen million times while allocating on almost none
    of them.

- [x] **`c->serial` was never assigned, and a region freed chunks on
  uninitialised memory.** `w_release` decides what a region owns by
  `c->serial > m.serial`; nothing ever wrote `c->serial`, and nothing ever
  incremented the global it was compared against, so the test read whatever
  `malloc` left behind and called `free` on the answer. It had not bitten —
  large chunks come back kernel-zeroed often enough — but "works because the
  garbage is usually zero" is not a memory model. Stamped in `new_chunk` now,
  which is the one place a chunk is taken.

  The same pass found `g_mem_taken` never coming down although `w_release_slow`
  does `free(c)`, so `WEAVE_MEM_CAP` counted what a program had ever asked for
  rather than what it held. It now rises and falls.

- [x] **A read that changes the element type no longer defeats the in-place
  update.** The result rule asked whether the collection's type *constructor*
  occurred in a call's result, which refused every verb returning a Thread when
  the collection was a Thread — most of the ways a program reads one. It now
  asks whether the collection's whole type occurs: `rows as air` hands back a
  `Thread Air` from a `Thread Earth`, and no `Thread Earth` is anywhere in the
  answer, so the argument cannot have ended up in it.

  It stays exactly as strict where it was doing work — `copies 3 g`,
  `weld [g] xs` and `put w k g` all have the collection's own type in their
  result, because that is what putting it inside something does — and the
  twelve verbs that hand back a *window* on the buffer still block on their own
  account. `rows as (mul 2)` is still refused, since its result really is the
  collection's type; that is the remaining conservatism and it is sound.

  What it unlocks is rendering. A board updated in place and read every turn to
  draw it was the shape that had no way through.

- [x] **A loop may keep a board.** `loopReleasable` now accepts a parameter that
  is immediate *or* a collection the loop owns and writes through: an owned
  update goes into the buffer the parameter already had, so from the mark
  onwards it names storage the region never touches.

  Three conditions, each a way that could stop being true. The updates must
  never reallocate — `mend`, `twist`, `wind` on a Thread and `place` on a
  Pattern write one slot of a fixed-size buffer, and the element's type is the
  Thread's own so a packed Thread cannot be forced to widen; a `Web`, a `Circle`
  and a `Link` grow, and are refused. No clause may hand the slot a freshly
  built collection, which `ownedParams` allows and this does not. And the buffer
  has to exist before the mark: the owned update verbs copy when handed a shared
  collection, so a loop given one copied it on its first turn — *inside* the
  region — and the release at the end of that turn would take back the buffer
  every later turn writes to. `w_own` forces that copy before the mark instead.

  | peak RSS | before | after |
  | :--- | ---: | ---: |
  | a Thread board, updated in place, rendered every frame, 2M frames | 4647 MB | **2.1 MB** |
  | a Pattern board, likewise, read through `cell`, 200k frames | 3139 MB | **2.0 MB** |

  A TUI game is now possible on the memory question alone. Two things a program
  has to get right, neither of them obvious: the update must be written *inline
  in the tail call* rather than bound to a name first, and a Pattern must be
  read through `cell` rather than `cells`, since `cells` hands back a window on
  the Pattern's own array and writing through it would be visible there. Both
  are the analysis being right; both would be worth a diagnostic.

- [x] **Two things about ownership that should be easier to get right.** Found
  while making a game loop work, and each cost a whole board copy per turn with
  nothing said. Both are done.

  - [x] `weave rows2 is mend … rows` is refused where the same update written
    inline in the tail call is allowed. The binding is not a second owner in any
    real sense — nothing else can reach it — so this looks like a gap rather
    than a rule.

    It was a gap, and it was one line of the walk: a binding's value is walked
    out of tail position, so the mention of `rows` inside the update failed the
    rule that a bare mention anywhere but the tail hands out a second reference.
    Right for a mention, wrong for a *handover*. A binding now moves the
    collection when its value is an update of it and nothing after the binding
    mentions the old name — and from there the collection *is* the new name, so
    a second reference to `rows2` fails exactly where a second reference to
    `rows` would have. The old name being dead is asked bluntly, of the
    remaining bindings and the body together: a mention anywhere in them refuses
    the move, even one the scoping rules would have shadowed.

    The generator needed one line too, and it is what makes a chain work: a
    binding whose value wrote through holds that storage on the same terms, so
    `weave a is mend … rows` then `weave b is mend … a` is two writes rather
    than one write and one copy.

    Measured on a 5,000-element Thread updated through a named intermediate:
    **1.0 MB and 0.002s, against 1.5 GB and 0.936s** at twenty thousand turns,
    with the same answer. At two hundred thousand turns the copying build is
    killed by the operating system and the writing one is unchanged at 1.0 MB.
    Six tests, one of them a ceiling.
  - [x] Nothing tells you when an update has quietly stopped writing through. The
    difference between `wp_mend_owned` and `wp_mend` is a whole buffer a turn,
    and the only way to see it is to read the generated C. `weave build -tally`
    knows where the memory went; something should be able to say *why*.

    It is `weave build -why` (and `weave run -why`), and it says which
    collection, in which definition, and — the part that makes it worth having —
    the *mention that lost it*, with the line and a caret under it:

    ```
    board.weave:3:18: `step` copies `rows` on every turn instead of writing through it
     3 |   weave alias is rows
       |                  ^
     hint: `rows` is named here, where a second reference to it could outlive the call
    ```

    Four hints, one per way of losing it: named outside tail position, captured
    by a lambda, named twice in one call, and read in a sibling argument after
    the update beside it has already written through. The analysis already knew
    all of this — it answers a bool to the code generator — so the work was
    giving it somewhere to say so: the visitor records the first refusal and
    where, and every entry point that walks a body hands it on. The first
    refusal is the one kept, because the walk goes outside-in and the innermost
    refusal names an expression the reader actually wrote.

    Three things it deliberately does not do. It says nothing about a loop that
    never updates its collection, because nothing was lost there and a report
    that fires on every program is one nobody reads. It reports each mention
    once, though four analyses may lose the same lambda capture — they are all
    the same sentence and the same caret. And it changes nothing about the
    program that comes out, which is what makes it safe to leave on; a test
    compiles the same source both ways and compares the C.

    The channel it uses is a second `diag.Bag`, which already renders a position
    with its line and a caret, and which nothing ever asks whether it is empty.
    A note there is not a problem with the program: it is an answer to "why did
    this copy", asked by someone who went looking.

- [x] **A fused fold over a *Thread* releases its turns too.** The one
  condition `turnReleasable` names that does not survive examination: it
  requires a span producer, on the grounds that "a Thread being walked does
  not [count], because its elements are pointers into storage older than the
  region". Older than the region is exactly why it is *safe* — the release puts
  the bump pointer back to the mark, and storage predating the mark is not
  touched. The producer is evaluated before the mark is taken, so even a Thread
  built in the same expression is outside the region.

  So the accumulator being immediate is the whole condition, and the element
  type does not enter into it: an element cannot reach the next turn except
  through the accumulator, which cannot hold a pointer. That would cover
  `nums | braid ... 0`, which is most folds anyone writes, and the fused `bend`
  building a Web per iteration two items below.

  **Done, and the argument held.** `turnReleasable` now takes a span *or* a
  Thread somebody already built, and the element type is no longer asked about
  at all — the accumulator being an unboxed Power is the whole condition, which
  is what the paragraphs above said it should be. Two edits: the producer test,
  and the `WMark` line, which was emitted only in the span branch of the fused
  loop and now also in the Thread one.

  Measured on a fold over 200,000 strings whose step allocates. With the release
  the arena stays **flat at 22.1 MB — the input Thread and nothing else — as the
  work per turn quadruples**; without it, 55.1 MB and then 93.1 MB. It is also
  *faster*: 0.061s against 0.094s, because reusing hot storage beats asking the
  operating system for more. Two ceiling tests pin it, both of which pass with
  the release and go over the ceiling without it.

  Left where it is, deliberately, and pinned by a test so that moving it is a
  decision: the pair producers (`enum`, `bond`, `items`, `couples`) and the ones
  that walk a Pattern (`knots`, `cells`, the neighbour verbs) are safe by exactly
  the same argument — they read out of storage older than the mark and carry
  nothing of their own across a turn — but the mark is emitted in each
  producer's own branch of the loop, so reaching them is eight edits rather than
  two, and they want their own differential run. Day 12 is the program that
  would notice.

- [x] **Measured: how much a long-running loop leaks, and where the floor is.**
  Asked whether Weave could run something unbounded — a TUI game loop — and
  measured it rather than guessing. The first table is kept below because it is
  what the numbers *were*, and because the difference is the point.

  **Then.** Seven loop shapes, `-tally`, turn counts varied tenfold. Every one
  that allocated grew exactly linearly in turns: ten times the turns, ten times
  the bytes, no sublinear term anywhere. 61.0 MB at a million turns for one
  two-element Thread a turn; 503.3 MB at a hundred thousand for a `Web` built
  per iteration of a fused `bend`. The floor was zero — a loop over scalars
  allocates nothing — so the constraint was never "long running", it was
  "allocates per turn", and the smallest allocation there is cost 64 bytes that
  never came back.

  **Now.** Re-measured after the four releases built since: a user-written
  loop's turns, a fused fold's turns, the fused fold's turns through a stage,
  and the nameless buffer a chain builds for one call. The same shapes, the
  arena's own figure for what it holds from the operating system:

  | shape | 10k turns | 100k turns |
  | :--- | ---: | ---: |
  | scalars only, no collection | 1.0 MB | 1.0 MB |
  | one two-element Thread, dead at the end of the turn | 1.0 MB | 1.0 MB |
  | a 64-element chain built and unwound a turn, read once | 1.0 MB | 1.0 MB |
  | a 256-entry `Web` built per iteration of a fused `bend` | 1.0 MB | 1.0 MB |
  | a `Web` *state*, one `put` a turn | 1.0 MB | 1.0 MB |
  | a 256-element Thread built and unwound a turn, then dropped | 1.0 MB | 1.0 MB |
  | **a 256-element Thread *state*, `bend`ed a turn** | **20.0 MB** | **199.0 MB** |

  1.0 MB is one arena chunk: the floor, and six of the seven sit on it however
  long they run. Answers unchanged at every turn count, checked.

  **One shape still grows, and it is the one the item below names.** A
  collection carried *across* a turn and rebuilt by something that is not an
  update verb: `xs as (x : add x 1)` builds a new Thread, the old one is dead,
  and nothing frees it. In-place update does not apply because `bend` is not an
  update; the loop's region does not apply because a region needs every
  parameter to be an unboxed Power and this one is a Thread; escape analysis
  does not apply because the Thread is a loop parameter rather than a binding
  the function made. Perfectly linear at 2.05 KB a turn — 25k turns is 50.0 MB,
  50k is 100.0 MB, 100k is 199.0 MB — which is the 256 payloads plus a header,
  exactly once per turn.

  Note the `Web` state is *not* in that case: a `put` is an update verb, so it
  writes through and the loop is flat. The gap is a collection rebuilt rather
  than updated.

  What that means for anything frame-driven, which is what the question was
  about: a game loop that keeps its world in numbers, in a `Pattern` or a `Web`
  it updates, or in Threads it builds and drops within the turn, runs for ever
  in one megabyte. One that rebuilds a collection into the next turn's state
  with `bend` grows at the size of that collection per frame — at 60 frames a
  second and a 256-element Thread, 442 MB an hour.

- [ ] **A self-recursive local function is a reference cycle, and it is the only
  one.** Weave data cannot be cyclic — strict evaluation, immutable values, no
  mutable references, recursive types built bottom-up — so a reference count
  would be *complete* here with no cycle collector behind it. With one
  exception, found by looking: `w_closure_env` exists to put a closure into its
  own environment, because a local function that calls itself has to appear
  there, and the generated C is `Value c6[] = {l2}; w_closure_env(l2, c6, 1);`.

  That is one shape, at one site, emitted by the compiler where it knows exactly
  what it is doing — so it can be broken by construction (the self slot simply
  not counted) rather than by a collector. Worth recording now because it is the
  fact that decides whether counting is enough, and it is not obvious from
  either the source or the spec.

- [x] **SPEC's memory row was wrong, and is now right.** §Overview said
  "automatic reference counting + in-place reuse (FBIP)". There is no reference
  counting: `WObj.rc` holds `W_SHARED`/`W_OWNED`, one bit for whether an object
  is uniquely owned. The row now reads "an arena, three compile-time analyses
  that free what they can prove dead, and one ownership bit for in-place reuse",
  the opening paragraph no longer says "reference-counted memory" either, and
  **SPEC §13.4** is new prose saying what stands in for a collector: the arena
  and its size-class free lists, the three analyses (in-place update, escape
  analysis, and turn regions for both fused and user-written loops), that
  nothing runs at run time on its own account, and what bargain that makes.

- [x] **Reclaim memory.** Both named sites are done — see the two sub-items
  below, and the note after them for what is deliberately left. The runtime allocates from an arena and does not
  collect. The `weave repl` worry in the earlier version of this item was
  misplaced — the REPL runs each line as a fresh process, so the arena dies with
  it. The real case is one long program with a large working set, and the
  dominant source of garbage there was path-copying a threaded collection, which
  in-place updating now removes for `Pattern`, `Web` and `Circle` (2M Web
  inserts went from 44.6 s and 8.9 GB to 0.50 s and 99 MB), and which `dijkstra`
  avoids outright by owning both its structures (a 360,000-node graph went from
  2.2 GB to 263 MB). The free lists in front of the arena then took back what a
  growing structure abandons.

  The escape analysis above then took the case no *local* rule could see: a
  value live right up until the call that made it returns, and dead immediately
  after.

  `weave build -tally` now says where the memory is, which massif could not:
  the arena bump-allocates, so a profiler sees one 1 MB `malloc` charged to
  whichever call happened to exhaust the previous chunk. On day 22 that call is
  `wp_rev`, and the profile reads as a 131 MB leak in `rev`, which allocates one
  array and hands it straight back. The tally reads instead:

      heap high-water mark 189.6 MB, arena holds 135.0 MB from the OS for
      62.3 MB live, 72.7 MB of it idle; 126.0 MB live outside it

           at peak     allocated    blocks  site
           124.9 MB     125.1 MB      2001  collections.c:694
            60.9 MB      60.9 MB      2000  program.c:202

  Both of those are one buyer's working set, kept two thousand times over, and
  neither is `rev`:

  - [x] **The Web a fused `bend` produces per iteration is never freed.**
    `collections.c:694` is `flat_new`'s table. `buyers | bend offers | braid ...`
    fuses, so only one `offers` Web is *reachable* at a time — and all 2000 were
    live, because releasing a Web is not something the compiler knew how to do.

    It turned out not to want a table at all. The answer was already in the
    building: a fused fold hands back what its turn allocated, and the only
    reason this loop did not was that `turnReleasable` refused any chain with a
    stage in it. Only one stage keeps anything across a turn — `scan`, whose
    accumulator is a Value built one turn and read the next. The rest keep
    nothing, or keep a count in a C variable no arena ever sees. So the
    condition is now "no `scan`" rather than "no stages", and whatever a `bend`
    builds per turn goes back at the end of that turn, Web or Thread or anything
    else.

    The part that needed care was the early exits. A `sift` that declines
    `continue`s straight past the release at the bottom of the loop, and so
    would have kept exactly the turns it skipped — the same for `cull`, `drop`
    and `dropwhile`, and for the `break` in `take` and `takewhile`. All six hand
    the turn's storage back on the way out now, which is one helper and six
    call sites.

    Measured on the shape the item describes, a two-hundred-entry Web built once
    a turn for two thousand turns: **13.0 MB to 1.0 MB flat**, same answer. Every
    early-exit stage measured the same way and separately: `sift` 10.0 to 1.0,
    `dropwhile` 10.0 to 1.0, `takewhile` 2.0 to 1.0, all with unchanged
    answers.

  - [x] **A fused stage feeding a verb loses its buffer.** `program.c:202` is the
    `zipwith` buffer inside `weave k is zipwith (...) hi lo | rev` — the release
    analysis frees `weave` bindings *by name*, and this array has no name: it is
    the fused argument of `rev`, born and abandoned inside one expression. Any
    `producer | stage` handed straight to a verb that copies does this.

    Done. The buffer is bound to a temporary, the call is made, and the
    temporary is handed straight back — right after the call rather than at the
    return, because the point is a loop: a site inside one has to give this
    turn's buffer back before the next turn asks for storage, and a release at
    the return would free the last of them and leak the rest.

    What had to be true is that **the call's result cannot reach the argument's
    array**, and there are two ways to know it, which is what kept the table
    small. Either the result cannot hold a Thread at all — which the type says,
    and needs no list, and covers `join`, `air` and every verb that answers a
    number — or the verb is one of four read in prelude.c and confirmed to
    allocate its answer outright: `unwind`, `sort`, `sortby`, `uniq`. A verb in
    `sharesStorage` is refused before either question is asked.

    The trap the earlier note called out was real and is avoided: `freshThread`
    is *not* the predicate. It answers "does this verb allocate the array it
    returns", which is a different question from "can the result reach the
    argument's array" — `chunk` and `windows` are both in it and both build
    their *elements* as windows into the argument, so freeing what they were
    given would leave every element of the answer pointing into storage the
    allocator has taken back. Both are pinned by a test that requires no release.

    Measured on the shape the item describes, a two-thousand element chain
    unwound once a turn for two thousand turns: **62.0 MB to 1.0 MB flat**, same
    answer. Eight codegen tests and a ceiling test.

  **Past those two**, and this is what is left rather than what was skipped —
  the measurement above now says it is the *only* shape of loop that still
  grows, and gives its rate: it is a `Taveren` or a `Thread` threaded through a loop the
  *user* wrote, which is the ownership bit rather than escape: `push` would need
  the per-node flag the trie has, driven by the same analysis. (A user-written
  loop whose parameters are all *immediate* is done, and is the region item
  above; this is the case where one of them is a collection.) Past *that* it is
  a real collector. The standing guess that the bulk was `Held` boxes from
  `get w k | otherwise 0` is now disproved: they do not appear in the report at
  all, because an Earth in a `Hold` rides in the `Value` and never boxes.

- [x] **A ward lines up its arms.** The patterns in a run of arms are padded to the widest, so the `gives` sit in one column and the bodies start where the eye already is — a ward is read as a table and a ragged separator makes you find the separator first. Two rules keep it from backfiring: a comment between two arms ends the run, because it is a divider the author wrote; and a run splits where the widths stop being comparable, at a spread of 8 columns, because one long pattern would otherwise push every short arm's body out to meet it. The one-line bracketed form is left alone — there is nothing above or below it to line up with. Seven files in the corpus reformatted, none by more than the padding.

- [x] **`where` is a clause guard, and `sift` gave up its particle.** `f n where gt 0 n is …` beside `f n is …`, and the same on a ward arm, bracketed or in a block: a pattern says what shape the argument has, a guard says what has to be *true* of it, and a clause whose guard declines falls through to the next exactly as a pattern that did not match. The concern I raised — that `where` would then mean two things — turned out not to apply: `where Ord a` is how the *reference* renders a Talent constraint and is not in the grammar at all, so `where` had exactly one meaning to give up. Three things fell out of it. The guard is one application rather than a pipeline, so that the `is` after it is still findable, and the formatter puts back the brackets that buy the rest. A guarded clause **covers nothing** — the checker cannot evaluate a condition, so counting it would mean trusting the author that a set of guards is total, and a program whose guards all decline has nowhere to go; that is a runtime failure smuggled back in right after dividing by zero stopped being one. And a ward with a guard in it compiles flat with a jump out of the arm that wins, rather than as an if/else chain whose `else` is out of reach once a pattern has matched — kept to the wards that need it, so not one line of what any existing program compiles to moves. 20 files in the corpus rewrote `where p` to `| sift p`.

- [x] **A third `mark` that counts the overlaps.** `allmarks "aa" "aaaa"` is `[0 1 2]` where `marks` is `[0 2]`: it steps one character on rather than past the match, so every window that could start one is reported. Counting how many times something appears in a line wants `marks`; a repeated run inside a longer one, or a palindrome scan, wants `allmarks` and would silently miss half of them with the other.

- [x] **A regex, with the capture groups as a Twine.** `snare "mul\((\d+),(\d+)\)" line` answers `Hold (Air, Air)`, `snares` the same for every match, `like` for whether it matches at all. Groups decide the shape: none or one gives the text, two or more a Twine that wide, so `(a, b) gives …` takes one apart. **The pattern is parsed by the compiler, not the runtime** — it has to be, since the width of a Twine is part of its type — so it must be written out as a literal, a mistake in one is an error at the character it is on, and the machine in the runtime has no parser at all. The compiled program travels as a static packed Thread of instructions, which is what lets a partly applied `snare "…"` close over one like any other value. Dialect: no flags, no backreferences, no lookaround — literals, `.`, `[a-z]`, `[^a-z]`, `\d \w \s` and their capitals, `*` `+` `?` `{n,m}` with a trailing `?` for the lazy form, `|`, `(…)`, `(?:…)`, `^` and `$`. Backtracking, with a fuel ceiling so `(a+)+b` answers rather than hangs. Measured against Python's `re` on 3.5 MB with 200,000 matches: **72.7 ms against 111.2 ms**, same answer.

- [x] **Division rounds down, and the remainder takes the sign of the divisor** — Python's rule rather than C's, so `div (neg 7) 3` is -3 and `mod (neg 7) 3` is 2. C gives the remainder the sign of the *dividend*, which means `mod` there answers a negative about a third of the time, and almost nothing anyone writes `mod` for wants that: wrapping an index round a grid, walking a cycle, hashing into a table all want a residue in `0 .. b-1`, and all are written `mod (add i step) n` without a thought for whether `i` went below zero. What it gives up is agreement with C and Go on negative operands; what it keeps is `a = add (mul (div a b) b) (mod a b)` for every b but zero. `w_floordiv` and `w_floormod` are the whole of it and both the inline form and the general verb call them, so they cannot drift. `INT64_MIN / -1` traps on the hardware and is answered rather than trapped now. `gcd`, `lcm`, `even`, `odd` and `divBy` read a remainder against zero and are unchanged.

- [x] **A violated Talent said the wrong thing, and now names itself.** `high [f, g]` reported "`high` is not a function" — `high` is a function, and the reader was sent to the wrong end of the line. The cause: "a function has no X Talent" comes out of the Talent check for two different mistakes and the diagnostic reported both as the first. One is applying something that is not a function — `add 1 2 3` binds the callee's own type variable to a function on the way to failing, and that variable carries `Reckon` from `add`'s signature, which is why an arity mistake arrives as a Talent error at all. The other is handing a function to a verb that has to compare, order, print or hash what it is given. What separates them is the *argument*: in the second the function is in what was passed. So `sort [f]` now says "`sort`: a function has no Eq or Ord Talent" with a hint saying nothing can look inside a function, and `add 1 2 3` still says it is not a function. `TalentSet.String` joins with "or" rather than a comma while it was open — these are read inside a sentence, and a bare comma there says "and" when it means "or".

- [x] **Every verb is one lowercase word, and six new ones.** `isUniq`, `divBy`, `isDigit`, `isAlpha` and `isSpace` were the only five of 263 carrying a capital in the middle, which meant remembering which — and `isprime` sat beside `isDigit` saying the same thing two ways. All five are in the ledger, so the old spellings can never come back. There is no hyphen or underscore anywhere and now no capital either: a lowercase word is a verb and a capital is a constructor, which is what tells them apart on sight.

  New: `nan` beside `inf`, and `isnan`/`isinf` to ask. `isnan` has to exist
  rather than being `eq nan` — NaN is the one value not equal to itself, so a
  comparison cannot ask the question, and it is the single place in the language
  where `eq` is not the way to test for a value. And `log`, `log2`, `log10`
  beside `sqrt` and `cbrt`, taking a `Reckon` so an Earth is fine; zero answers
  -`inf` and a negative answers `nan`, which is IEEE and is why `isnan` is next
  door. Three values print as words with no literal to read them back —
  `Infinity`, `-Infinity`, `NaN` — which SPEC §4 now says outright.

- [x] **A green fast suite is not a green suite.** The floored-division change was reported as green on the strength of the fast packages, the corpus and its own new tests; `internal/build` held two older cases in `zero_test.go` asserting C's answers, and the Advent of Code corpus never takes a remainder of a negative, so nothing else looked. Two things came out of it. The claim: "green" names which suites ran. And the gap it exposed — the differential suite had no fast half, so adding a program there bought no signal for the better part of an hour, and two entries sat in it failing to *parse* from the commit that added them until the next full run. `make quick` is that fast half now: `TestEveryCorpusProgramChecks` parses and type-checks all 476 corpus programs in half a second, and the whole target runs in one. Reintroducing the exact bug fails it in 0.47 s. It found something on its first run, too — two corpus entries with the same name, byte-identical, so the shape that section is about had never been compiled.

- [x] **A ward on the definition line ate the program's output.** Found while checking that the diagnostics work had not broken multi-line literals, and it is the worst kind of bug this language can have: `pick2 n is ward n` with its arms indented below, then a blank line, then the program's output — the output was read as an *argument to the ward*, so the program had no output expression left, and it compiled, ran, exited 0 and printed nothing. Not a regression; it predates the whole session. Nothing caught it because `weave fmt` puts `ward` on a line of its own, so no program in the corpus is written this way — the shape is only reachable by hand. A ward's arms are an indented block and a block ends whatever it was part of, so the juxtaposition around it now stops at the dedent, and the dedent ends the line.

- [x] **Eight diagnostics, found by making the mistakes.** Forty-odd wrong programs written the way anyone writes them — typos, wrong arity, wrong variable, bad structure — and read for what came back. What was lacking: a transposed verb name suggested the wrong verb (`sfit` answered `shift`, one insertion away, while `sift` sat two substitutions off — Damerau weights fix it, a swap costing less than an edit); a suggestion preferred a built-in to a name one line away (`m` answered `e`, the base of natural logarithms, over the parameter `n` — scope order fixes it); a misspelt `is` or `gives` arrived as an unknown *name*, saying nothing about the binder; a call left short of its arguments was reported as "a function has no Show Talent", which names the symptom; the `_`-in-the-inner-brackets diagnosis existed but was unreachable, because what turns up is a function and the Talent check answered first; a lambda with one parameter too many was reported at the `sum` far below it, with nothing about partial application; an unclosed bracket put the caret on the blank line where the file ran out rather than on the bracket; and a chain in a `where` reported the `is` that went missing three tokens later rather than the rule.

  Two things worth keeping from doing it this way. The `_` case had a good
  message written for it that no program could ever reach — an ordering bug in
  a diagnostic, which nothing but reading the output finds. And a first attempt
  at the under-applied-call message was wrong for a Web key, where the function
  is not under-applied at all; writing a sentence true in both places was
  better than adding a second branch.

  Left as it is: a Web literal left unclosed still reports the bracket and then
  two follow-on complaints, because layout is suspended inside brackets and the
  parser cannot see that the line ended. The bracket is first, which is what
  matters, and suppressing the rest would cost a genuinely missing `:` its own
  message.

## Asked for, not built yet

- [x] **An evacuating loop trusted that nothing older than its mark is freed
  during it — and the free lists it trusted were not empty when it started.**
  The lists are emptied as an evacuating region opens (`forget_free_lists`, from
  `w_evac_init`), which is the first of the bugs under "Memory bugs a profile
  found" below. The rest of this entry is how it stood before. Evacuation tells what a region made by its address, so a value
  built during a turn in a block taken from a free list — a block allocated
  *before* the mark and freed since — looks old: it is not copied, and its
  children, which are in the region, go with the release. The shortest-path
  searches met exactly this and are guarded by `w_fresh_only`, which keeps the
  free lists out of use while their regions are open. The loops of
  `loopReleasable` are not guarded, and today they need not be: every arena
  free a turn can make is of something the turn built (escape analysis, a
  throwaway argument, a fused loop's own buffer), a Web's table lives in
  malloc, and an owned parameter is taken only when it never grows. A change
  that lets a turn free older arena storage — growing an owned Thread in place,
  say — opens it, and the fix is the searches' one: `w_fresh_only` up across
  the loop when it evacuates, and down on every way out of the function.

These came out of using the language. They are in the order they were raised.

### The build

- [x] **`make test` cannot finish on slow hardware, and now does** — `-timeout 40m`, because `internal/build` runs past Go's default ten minutes.

- [x] **SETTLED: `high`/`low` are the Thread versions of `max`/`min`**, because a name cannot mean two things.

- [x] **SETTLED: the find-all half is `siftidx` and `idxs`**; a Thread replace verb and a text find were left unbuilt, neither earning a name over `bend (pick (eq old this) new this)`.

- [x] **SETTLED: thread verbs do not take Twines, and `fore`/`aft` do not take Threads** — `thread (a, b)` is the crossing, and it is one call.

- [x] **A body's `channel` bindings see each other.** One could always call
  itself and the ones above it; now it may call the ones below, so a set of
  local functions that call each other can be local, and closes over the body
  around it instead of threading its shared constants through four signatures.

  The open question was whether the group is the whole body or a run of adjacent
  bindings, and the answer is **neither**: it is the set tied together by a call
  that reads *downwards*, taken as one binding written where its first member
  is. Adjacency is not the relation anyone means — two functions that call each
  other are a set whether or not something is written between them — and the
  whole body is more than is needed and costs more than it should: it would put
  every `channel` in one monomorphic group, so a local helper used at two types
  by another local would stop compiling, and it would move every channel's
  scope to the top of the body.

  What the relation buys instead is that **nothing that compiled before compiles
  differently now**. A `channel` that calls only itself and the ones above it is
  in no set at all: it keeps its own position, its own generalisation, and every
  `weave` above it — including one written after another channel. The only
  programs the new rule touches are the ones that did not compile at all.

  The cost, and it is the honest one: a set is one binding, so a `weave` written
  *between* two of its members is not in scope for it. That is reported as the
  forward reference it is, and the report is better than it was — a name bound
  further down the same body now says so and says which line, where it used to
  offer the nearest short name in scope, which for a local is nearly always the
  wrong guess and was nearly always what came out.

  Neither half needed a new idea. The checker infers the set together and
  generalises it as a unit, which is `inferGroup` for the top level moved
  inwards; the generator makes every closure in the set empty, binds the names,
  and fills the environments afterwards, which is what `recursiveBind` already
  did for one binding. Finding the sets is a union-find over the downward calls,
  in `ast/channels.go`, so both phases meet the same set at the same member.

  Not applied to day 12 — that is AOC work and waits to be asked for — but that
  is what it was for, and the four functions its search is made of are now
  writable as one local set over one `w` and `h`.

- [x] **`rask`, `crust` and `domain`** — `Air -> Air -> Weaving Air Air`, the
  source and the input in, what it printed out. The input goes last so a chain
  reads `Source through rask src`.

  All three tools read a *file* and dispatch on its extension, none takes source
  on stdin, so each call writes the program and the input into a temporary
  directory of its own and takes it away afterwards, whether the tool succeeded
  or not. `crust run <f>`, `domain run <f>` and bare `rask <f>` are the three
  invocations, read off each project rather than guessed. Verified end to end
  against a real `rask` built from source: `rask "ints(input) | sum" Source` on
  `1 2 3 4` answers `10`.

  Nothing is shipped and nothing is looked for at build time. A missing binary
  is `Gentled "`rask` is not installed, or is not on PATH"` — exit 127 from the
  shell, which is worth telling apart from the program being wrong — and a tool
  that ran and failed carries its own stderr back in the Gentled. That is the
  whole of "only works if that binary is already present".

  Two things worth knowing, both measured rather than assumed. This is the first
  thing in the runtime that leaves the process, so two calls may answer
  differently — the only place in the language where that is true. And what
  follows from it is not a special case: two separate calls run the tool twice,
  a top-level value holding one runs it *once* however often it is read (a
  top-level value is a memoised accessor), and `remember` over a function that
  calls one caches it. None of that is forbidden, because running an expensive
  solver once and keeping the answer is the reason to reach for either. There
  are tests pinning all three counts.

  It also costs the runtime its first POSIX dependency — `popen`, `mkdtemp`,
  `rmdir` — asked for with a `_POSIX_C_SOURCE` in prelude.c alone rather than by
  loosening `-std=c11` for everything, since the rest of the runtime is ISO C
  and every platform the flake builds for is POSIX anyway.

- [x] **`glimpse`: `ward` that answers a Hold.** The boilerplate this asked to
  remove is real — a `Held` on every arm and a `_ gives Stilled` at the end —
  and it is gone:

  ```
  f n is glimpse n (0 gives "zero") (1 gives "one")   # Earth -> Hold Air
  ```

  It is a second word rather than an implicit rule about a ward that misses
  cases, and the reason is worth keeping. Implicit would make a ward's *type*
  depend on whether it happened to be exhaustive, and two things follow, both
  bad. Completing a ward — the ordinary last step of writing one — would change
  the type of the function holding it and break every caller. Worse, adding a
  constructor to a declared type would stop reporting the wards that do not
  handle it, which is the most valuable thing exhaustiveness does: instead of
  "add an arm for `Blue`" pointing at the four places to fix, each would
  silently start answering a Hold and the errors would surface as type
  mismatches at call sites, or nowhere at all where a ward was already partial.

  So `ward` still means "I have covered everything, hold me to it" and
  `glimpse` means "I have covered what I care about", and neither word's
  meaning depends on its contents. The cost is one word instead of none; the
  saving over writing it out is the same either way.

  It is one rewrite in `ast/glimpse.go`, between parsing and checking, exactly
  where `ExpandPatterns` sits and for the same reason — the formatter reads the
  parse tree and has to print back what was written. Nothing below that pass
  knows the word exists, so the checker, the exhaustiveness algorithm and the
  code generator all see an ordinary total ward and needed no special case. Two
  things did have to know: the *lexer*, whose layout rule opens a block after
  `ward` and had to learn the second word or the indented form would not parse,
  and the *formatter*, since printing a glimpse as a ward would change what the
  program means and there is no style that flips it.

  A glimpse that happens to cover every case is fine — the `_ gives Stilled` it
  gains is then unreachable, and reporting that would blame a line nobody wrote
  for being what the word exists to supply.

- [x] **The same for a set of clauses, and it is the same word.** A definition
  that matches in its parameters has no keyword to hang the meaning on, so the
  marker goes where `remember`'s goes — before the name, marking the definition
  rather than one equation:

  ```
  glimpse sides Round is 0
  sides Square is 4
  ```

  which means `sides Round is Held 0`, `sides Square is Held 4`, `sides _ is
  Stilled`. Writing it on any clause marks all of them, exactly as `remember`
  does, and the formatter puts it back on the first. Both markers may be written
  and in either order — they answer different questions and neither implies the
  other — and the formatter prints `remember glimpse`.

  The decision the entry asked for was between a marker and nothing at all, and
  the answer is a marker with the word already spent rather than a second one.
  It is the same idea in both places — "I have covered what I care about" — and
  the rewrite is the same rewrite one step out: a `Held` round every body and a
  catch-all on the end, done in ExpandGlimpses between parsing and checking, so
  nothing below that pass knows either form exists. `remember` proved the shape
  of the marker; this only had to follow it.

  Three things had to be decided rather than copied. **Telling the two apart**:
  `glimpse` before a name is a definition and before a subject is a ward, and
  the parser separates them the way it already separates `f x is …` from an
  output line beginning with `f` — by whether the line has an `is` outside
  brackets. A glimpse ward never has one, since its arms are bracketed or
  indented and the lookahead stops at the newline either way. **Nothing to match
  on**: a definition taking no arguments has nothing that can fail to match, so
  its Hold would always be Held and the word would be a longer way of writing
  it; that is an error, not a no-op. **The added clause is not the reader's**, so
  it is marked and skipped by the can-never-match report, or a glimpse whose
  clauses happen to cover everything would be blamed for the line it was given.

  One thing falls out that is worth having on purpose. A guarded clause covers
  nothing — the checker cannot know a `where` is ever true — so a set of guarded
  clauses has always needed an unguarded one at the end, written by hand and
  usually giving up. `glimpse` supplies exactly that clause, and gives the
  giving-up a type that says so.

  The tree-sitter grammar needed the marker too, spelled out as the two orders
  rather than a repeat so that a leading `glimpse` is still told from a ward by
  the lookahead a definition already buys — no new conflict.

- [x] **A crash is marked now, the same as a timeout or a memory ceiling.** The
  literal "never ending" case already worked: a self-tail-recursive function
  loops for ever and the timeout catches it exactly as it catches anything
  slow, and `-watch`'s live-flushed head shows the first calls regardless. What
  did not work was a recursion that is *not* tail-recursive and has no base
  case — SPEC's promise that a tail call costs what a loop costs never applied
  to it, so it runs the C stack out, and the operating system ends the process
  with a signal rather than the program stopping on its own. `runFor` folded
  that into the same case as a deliberate `w_fail`: "stopped for a reason of
  its own, said why on stderr" — except a crash says nothing on stderr, so the
  line that needed it reported nothing at all, with nothing anywhere to say a
  crash was why. That was true with `-watch` too: the calls before the crash
  showed, and then the file just went quiet where the answer was most wanted.

  Fixed by telling the two apart. Go reports a signal-killed process with exit
  code -1, which a deliberate `exit(1)` from `w_fail` never produces, so the
  distinction was already sitting in `err` unused. A crash now marks its line
  `⊠`, goes through the same blame-and-blank turn a timeout or a memory ceiling
  already does — so the rest of the file keeps reporting — and prints the
  signal on stderr, which used to be silent. Climbing the optimisation ladder
  does not apply to it: raising `-O0` to `-O3` changes speed, not whether a
  non-tail recursion overflows the stack, and treating a crash as a reason to
  retry at a different optimisation level would make an already-rare outcome
  harder to reason about for no real chance of a different answer.

## Text is a Thread of Fire, or it is not

One group, because all of it is the same machinery — the `Strand` and `Ply`
Talents, and the pattern checker that has to agree with them. Doing any one of
these alone means touching that machinery twice.

- [x] **Thread patterns destructure text.** `[first ..rest]` reads an Air the same way it reads a Thread, `..rest` binding the container so text stays text; the walk is linear because the length test stops as soon as it knows.

- [x] **`spell` is the other half of `fires`**, replacing `xs as air through join ""`.

## Patterns that fail late, and the errors nobody can catch

- [x] **A lambda is held to the same coverage rule as a binding.**

- [x] **A Thread pattern that cannot cover everything is a filter, not a mistake** — your idea: such a lambda answers `Hold b`, so the value that missed leaves by the front door and the type will not let the caller ignore it.

- [x] **Pattern traps carry a position.**

- [x] **Dividing by zero answers zero**, and `divBy 0` answers divisibility instead; the identity `a = mul (div a b) b | add (mod a b)` is given up at zero.

- [x] **What is left that can stop a program, audited**: an opt-in overflow check, `solve` on numbers too large, and out of memory. Nothing a checked program can reach.

## The formatter's remaining opinions

One group: all three are `internal/format`, and two of them are the same
question — does the formatter *preserve* what was written or *impose* a form.

- [x] **The one-line `weave … into …` survives `weave fmt`**, until it outgrows the margin.

- [x] **Digit grouping**, an underscore every three digits above three — and `formatFloat` stopped using `'g'`, which was writing floats the language could not read back.

- [x] **A bracketed ward that outgrows the margin breaks one arm to a line.** I had recorded this as "appears already fixed" having only tried statement position; inside a lambda it ran to 139 characters against a margin of 80. A block ward really cannot go in expression position, but the bracketed form breaks, which the code had not considered.

- [x] **A pipeline stage with no named verb ran past the margin unbroken.** `xs through (n : ward n …)` — the lambda standing in the verb's own place, rather than as an argument to one like `bend` — had no argument for the stage-breaking code to find a seam at, so it gave up and printed the whole stage on one line however long the ward inside got. `through bend (n : …)` already broke correctly; the bare form fell through the gap between that case and the ordinary-call one. Found from a real 108-column line.

## Verbs the vocabulary is still missing

One group: every one of these is the same four-file change — an entry in
`internal/prelude/prelude.go`, a `wp_*` in the runtime, a line in the codegen
table, a word in both highlight queries — so they cost far less together than
apart. Split into the ones that came from writing programs and the ones that
came from reading about the puzzles.

### From programs actually written

- [x] **`isUniq`** — spelled to match `isDigit` and its neighbours, and to pair
  with `uniq`, which drops the repeats this only asks about.
- [x] **`tuck` and `pluck`** — a strand put in at a place and one pulled out, following `mend`'s rule for an index nothing is at.

- [x] **`astar`**, answering the cost as well as the path. Measured honestly: 2.09 s against `route`'s 4.35 s on an open grid, and slower than `dijkstra` on a walled one, which is A*'s worst case.

- [x] **Shoelace and Pick's theorem** — `area` is the ground a closed loop of Knots covers, `enclose` the whole cells strictly inside it. Two verbs rather than one with a flag, because a program usually wants both and adding them is the third question.
- [x] **`primes` and `isprime`**, and they are not the same problem done differently. `primes` is the third endless producer beside `flow` and `cycle` — a segmented sieve holding one block and the base primes that reach it, keeping nothing it has already yielded: the millionth prime in 48 ms, the sum of every prime below ten million in 30 ms. `isprime` is trial division by sixteen small primes and then Miller-Rabin in Montgomery form over a base set chosen by size, three bases below 4,759,123,141 and seven above — both proved, so nothing is probabilistic: about 100 ns a test near 10^12.
- [x] **Binary search: `bidx` and `bisect`** over a sorted Thread — where a value is, and where it would go. `bisect` is an Earth because there is always an answer.
- [x] **Modular arithmetic: `crt`, `minv` and `modpow`.** `crt` does not require coprime moduli, because the puzzles that need it do not supply them; `minv` answers a `Hold` because an inverse genuinely may not exist; `modpow` multiplies through `__int128` because squaring a near-full Earth is the ordinary case here rather than the extreme one.
- [x] **`extent`** — the bounding box of a sparse set of Knots, which is the bridge back from a `Circle Knot` to a `Pattern`.
- [x] **Knot vector maths: `shift` and `kscale`.**
- [x] **`cast`** — the knots along a ray, not counting where you stand. A direction of (0, 0) answers nothing rather than looping.
- [x] **`patches`** — `windows` in two dimensions, answering a Pattern of Patterns.

- [x] **`turns`** — `Thread Knot -> Thread (Thread Knot)`, the four rotations and their mirrors, each slid so its first cell in reading order sits on the origin, deduped. The sparse case of `spin` and `mirror`. Day 12 lost 17 lines to it.
- [x] **`cleave`** — `(a -> Spirit) -> Thread a -> Thread (Thread a)`, runs headed by what the test accepts. `blocks` for a Thread. Anything before the first head is a run of its own rather than dropped.

## Games

- [x] **`daes daemar` — a terminal game module.** Not a module system, and
  deliberately not: there is no file to find, no path to resolve and no order to
  work out. `daes NAME` on a line of its own names a vocabulary the compiler
  already holds and does not put in scope unless asked. What the word buys is
  not namespacing — Weave has one flat vocabulary and this does not change that
  — but *consent*: `daemar`'s verbs take the terminal apart and put it back, and
  a program that has not said it wants that cannot reach them by spelling one
  right.

  **The one decision, from which everything else follows: the module owns the
  loop.** A program writes a `step` and a `draw` that are ordinary pure
  functions and hands both to one verb:

  ```
  play 12 step draw (Run 6 0)      # ticks, twelve frames a second
  parley step draw start           # waits for a key
  ```

  Nothing the program writes is impure, so every guarantee the language makes
  about its code still holds — and the ordering problem that sinks a naive set
  of loose impure verbs (does `draw` happen before `key` or after?) never
  arises, because only one verb does impure things and it knows the order. The
  alternative, handing out `key`/`paint`/`sleep` and letting the program write
  the loop, would have needed an ordering mechanism designed first; this needed
  none.

  `step` answers a `Weaving`: `Woven world` to carry on, `Gentled reason` to
  stop, which is the shape `gentle` already has — a game ends the way a fold
  ends, and the reason is what the program prints. A ticking step is handed a
  `Hold Key`, because a frame may pass with nothing pressed; a waiting one is
  handed a Key it can rely on. That is the only difference between the two
  loops, so a turn-based game that grows a clock changes one line.

  Three types: `Hue` (the eight, plus `Bright h` and `Plain` for the terminal's
  own, which keeps the set small enough to `ward` over), `Glyph` (a Fire and two
  Hues), and `Key`. They are compiled *exactly as if the program had declared
  them* — registered as user constructors — so building one, matching one and
  checking a ward over one are the paths a declared type already takes, and none
  of the machinery below the checker knows a module exists. They derive Eq, Ord
  and Show like any declared type, because a `Key` that could not be compared to
  `Up` would be useless.

  Testable without a terminal, which was a design constraint rather than an
  afterthought: raw mode is entered only when standard input *is* a terminal and
  the alternate screen only when standard output is, so the same program reads
  its keystrokes from a pipe and writes its frames as plain text. A game that
  could only be run by hand is a game nobody can put in a suite. Ten end-to-end
  tests, including every arrow key told apart from a lone escape, and
  `examples/snake.weave` — a side-scroller, with a fixture.

  Verified at a real terminal through a pty: alternate screen in, cursor hidden,
  `\033[96;49m` for `Bright Cyan` on the terminal's own background, home-cursor
  per frame rather than a clear (no flicker), and all of it put back on the way
  out.

- [x] **A game frame's drawing is handed back; its step's is not.** The report
  before this said a game frame's storage was never freed, at ~3.4 KB a frame.
  Half of it is now freed, and the half that is not is a different and narrower
  thing than the item claimed.

  **What was fixed.** A turn draws, renders what it drew, and throws it away —
  so the loop marks the arena before calling `draw` and releases after
  rendering, and everything the drawing built goes back. This needs no analysis
  of the program: a `draw` that answers part of the world rather than a fresh
  screen is safe for exactly the reason a fused fold over a Thread is safe — the
  world was built before the mark, and a release does not reach storage older
  than the mark it is given. The one thing that would break it is a global that
  outlives the region, so a `draw` that can reach a `remember` table is refused
  and the top-level values it reaches are forced before the loop starts. The
  compiler works that out and passes it in; `-no-regions` turns it off.

  Measured with a ceiling rather than a tally, because `-tally`'s own tables
  dominate a loop that allocates ten million times: **a 20,000-frame game of a
  12×44 screen runs under a 16 MB ceiling, and goes past 64 MB without the
  release**. `examples/rain.weave` and `examples/snake.weave` are both this
  shape and both flat.

  **What was not.** Whatever the step allocates — including the world it
  answers, which has to survive the turn by definition. A game that threads a
  `Pattern` through the world and updates it therefore still copies the board
  every turn: measured at 20,000 frames of a 10×20 board, over a 16 MB ceiling
  and under 256 MB. That is the same shape as the one loop the language still
  leaks — a collection carried across a turn and rebuilt rather than updated —
  and the same fix would cover both: teaching the ownership proof to look inside
  a declared type at a collection field, which it has never done.

  The guidance that falls out, and the reason both example games are written the
  way they are: **keep the world small and build the screen in `draw`.** A world
  of numbers with a screen worked out per frame is flat; a board threaded
  through the world and mutated is not, yet.

- [x] **Two of the three ward shapes the grammar could not parse.** Both fixed
  by making `_ward_block` reachable where a block ward can actually appear: as
  the body of an `is` written on the same line, and as the program's own answer.
  The earlier attempt failed because it added only the second — the external
  scanner is asked for an `_indent` only where the block reading is live at all,
  so adding one alternative was not enough and adding both was.

- [x] **The third ward shape parses, and the diagnosis was wrong.** A
  block-form ward whose subject takes a bracketed argument —
  `ward eq (len taken) (len gems)` with its arms indented below, which is what
  `weave fmt` writes — was an ERROR. The shape is not "ends in a group": `f (a) b`
  was fine and `f a (g b) c` was not. It is **a `(` that is not the subject's
  first argument**, and the difference is whether the parser has to reduce an
  `application` before it can start an arm.

  So there was no six-version GLR fork to break; there was no fork at all.
  `application` carries `prec.left`, which resolves the shift/reduce at that `(`
  in favour of the reduce without a word of complaint — `tree-sitter generate`
  called the declared conflicts there *unnecessary*, which is the tell. The
  block reading was not losing a race, it was never entered.

  Three fixes were measured before one held:

  - **Declaring `[$.application]` and dropping its associativity.** Parses every
    shape, and breaks two working examples: `machine.weave` reads a whole
    definition as one application, and `gems.weave` reads a Thread of texts as a
    call. Throughput halves, because every run of atoms in the file now splits.
  - **A ward-only copy of the rule** (`_ward_application`, plus a ward-flavoured
    pipeline so the subject's own first stage does not put the ordinary rule
    back). Keeps `gems.weave` and full speed, still breaks `machine.weave`.
  - **An external-scanner marker**, the one the old note called for: an empty
    token before a `(` whose group holds a `:` or `gives` at its own level. It
    cannot work, and the reason is worth keeping — a marker can only rule an arm
    *out*. Where a separator is present both readings are live, and emitting the
    token takes the `(` away from the argument reading, so `sift (l gives gt 0
    (len l))` turned a pipeline into a ward's arm.

  What was missing from all three is that the two readings can both run to the
  end of the file, and then **dynamic precedence picks the winner by a sum over
  the whole parse**. The inline reading of a block ward swallows the arms into
  one long application — *fewer* `application` nodes at -1 each than the block
  reading's properly nested ones — so it wins on points. `prec.dynamic(2)` on
  `_ward_block` says which is meant, and with the ward-only copy that is the
  whole fix: every shape parses, all eleven examples parse to trees identical to
  before, and the 31-case corpus is green.

  It costs about 30% of tree-sitter's throughput on a 1.8 MB corpus (≈6,500 →
  ≈4,700 bytes/ms on a quiet machine), all of it in ward subjects. On the file
  sizes an editor re-parses that is well under a millisecond.

- [x] **A lower-case constructor with no runtime function is now caught.**
  `glyph` was declared in the module's constructor table and had no C behind it,
  and nothing noticed until a program tried to build one — the coverage test
  walks the *values*, and a constructor is not one. `knot` had always had both.
  There is a test for it now.

- [x] **A game runs its parts at different speeds, and the loop is not one of
  them.** Asked for while playing `snake.weave`, where the walls came one column
  a tick and the player moved one row a tick, so a gap that moved from the
  bottom of the screen to the top was a death nothing could avoid.

  The answer is not a rate per thing. It is **one clock and a way to count it**:
  `play` hands the step a `Sense`, and `beat n s` is Light once every n frames.
  The loop ticks as fast as the fastest part of the game needs, and everything
  slower gates on a beat — `creep is 3` in snake, and the walls come a third as
  often as the player moves. What makes it playable is then arithmetic anyone
  can check: `spacing` times `creep` ticks between walls against `rows` rows to
  cross.

  Drawing needed no knob at all. A frame identical to the one before it is
  already on the screen, so `render` compares and skips the write — a ten-second
  game at 20 ticks a second wrote 62 frames rather than 204. Only at a terminal:
  under a pipe every frame is the record of a turn, and a test that ran twenty
  turns wants twenty of them.

  `Sense` is a constructor rather than a pair on purpose. It can learn what the
  keyboard is doing without every game's `step` changing shape, which is where
  the item below lands.

- [x] **`noise`, because Weave has nowhere to keep a generator's state.** And it
  is the better tool for a game anyway: `noise seed n` is a hash, so it needs
  nothing threaded through the world, and asking twice about the same place
  answers the same thing — the wall a program drew is the wall it checks you
  against. splitmix64's finaliser, with the top bit dropped so `mod` on the
  answer behaves. A seed that differs per run is still open — see below.

- [x] **A game is the size of the terminal.** `wide` and `tall` are values
  rather than verbs, so a file says `rows is tall` at the top and everything
  below it is the right size. Read once, 80 by 24 under a pipe, and
  `WEAVE_COLS`/`WEAVE_ROWS` override both — which is how a game is run at a size
  nobody's window happens to be, and how a recorded transcript stays the same on
  every machine.

- [ ] **A `play` game under a pipe never stops when its input runs out.** EOF
  gives `Stilled`, the step sees a quiet frame and carries on, and there is
  nothing left to end it. Every game in the suite ends either by dying or on an
  `Escape` that is the last byte of the fixture, so nothing has caught this —
  but a game that cannot lose is a test that hangs, and "write a game you cannot
  lose" is a reasonable first thing to try. Options: end a ticking game at EOF
  the way a waiting one does (simple, and costs a game nothing at a terminal,
  where stdin never ends); or a frame budget on `play` for tests only. The first
  looks right and wants a test that a real terminal is unaffected.

- [ ] **A `Sense` is built every frame and nothing frees it.** About forty bytes
  a frame — 8 MB an hour at 60 frames a second, which is not urgent and is not
  nothing. It cannot go in the draw region (the step is handed it, and the world
  could keep it), so it wants the same fix as the step half of the loop: the
  ownership proof looking inside a declared type. Recorded next to that.

- [ ] **A seed that differs from run to run.** `noise` takes the seed the
  program picks, which is what determinism needs and what a fixture relies on.
  What is missing is the other half the request named: a way to get a *different*
  course each time without editing the file. Two shapes, and it wants a decision
  rather than a guess:

  - a value like `wide` and `tall` — `spark`, read once from the clock, with an
    environment variable to pin it. Reads best (`seed is spark`), and is one
    more zero-argument builtin, which the machinery already supports.
  - a field on the `Sense`, which keeps it inside the loop where the impurity
    already is, but is then unavailable to a top-level `gapat` — and working out
    a course from the column is exactly where a game wants it.

  The first, unless there is a reason to keep every impure thing inside the
  loop. Note it would be the first Weave value that is not the same on two runs
  of the same program, which is a real thing to give up and the reason it is a
  question rather than a commit.

- [ ] **A game should not be at the mercy of the player's key repeat rate.**
  Asked for directly. Today a ticking game is handed a `Hold Key` — *one*
  keypress, the next one waiting in the buffer — and that is the whole of what
  it knows about the keyboard. Everything a game actually wants to ask is
  missing: is this key down *now*, did it just go down, did it just come up,
  how long has it been held.

  **What a terminal can and cannot tell you.** A TTY delivers bytes, not key
  events. There is no key-up at all, and a held key produces the operating
  system's auto-repeat: one press, then a delay of 250–600 ms, then a stream at
  20–40 a second. Both numbers are the player's settings. So "held" is not
  something the terminal reports; it is something the loop has to infer.

  **One thing that was simply a bug, and came first — done.** `read_key` took
  exactly one keypress a frame, so at `play 20` against a 30-a-second repeat,
  ten keypresses a second piled up and the game went on reading them long after
  the player let go. Measured: sixty keypresses waiting, forty frames run,
  forty consumed. A frame now takes everything waiting and keeps the most
  recent, and polls first so a quiet frame is a frame rather than a block.
  Sixty keypresses are one move on one frame. Two tests hold it.

  **The real fix, where it is available.** The Kitty keyboard protocol
  (`CSI > 1 u`, with the event-types flag) reports press, repeat and release as
  distinct events. kitty, ghostty, foot, WezTerm and recent Alacritty, iTerm2
  and Konsole speak it; support is asked for with `CSI ? u` and a reply that
  comes back or does not. Where it answers, `down`, `loosed` and `since` are
  exact and none of the paragraph above applies.

  **The fallback everywhere else: a latch.** Per key, remember when a byte for
  it last arrived, and call it down until nothing has arrived for a window —
  ~150 ms covers a 30-a-second repeat with margin. The honest limitation is the
  *initial* delay: for the first half-second of a hold there is one event and
  then silence, so either the latch drops the key in the gap or it is widened
  to ~600 ms and every release lags by that much. Recommendation: widen it, and
  say so — for movement, "the ship keeps going until you let go" is what a
  player means by holding a key, and a sixth of a second of overshoot is what
  that costs on a terminal that cannot say otherwise.

  **The shape it takes in the language, and half of it now exists.** `play`
  hands the step a `Sense` — what was pressed and which frame it is, read with
  `key`, `tick` and `beat`. That is the snapshot this item asked for, built for
  the clock rather than the keyboard, and the keyboard half goes in the same
  value without any game's `step` changing shape again.

  ```
  step w keys is ward down Right keys
    Light gives Woven (right w)
    Shadow gives Woven w
  ```

  - `down k keys` — held right now
  - `struck k keys` — went down this frame
  - `loosed k keys` — came up this frame
  - `since k keys` — how long it has been down, and 0 when it is not
  - `last keys` — a `Hold Key`, the most recent press, for menus and for typing

  `parley` needs none of it: a turn-based game gets one key a turn and that is
  already exact. This is `play`'s problem alone, which also means the change
  need not touch the waiting loop.

  Three things to settle:

  - **The type's name.** `Sense` reads best of the ones tried — `ward down Up
    (sense w)` — but the step is handed it, so it is a parameter and not a
    verb. Others: `Touch`, `Feel`, `Press`. The verbs `down`/`struck`/`loosed`
    are placeholders too; `held` is the obvious one and is taken by the `Hold`
    constructor.
  - **What `since` counts.** Frames are exact and are what a fixed-`fps` game
    means; milliseconds survive `play 0`, which paces nothing. Frames, with the
    frame rate available, is the likelier answer.
  - **Whether the old shape stays.** Handing `step` a `Hold Key` is right for a
    game that only wants the last keystroke, and it is what all three example
    games are written against. Adding a second `play` that hands a snapshot
    instead is cheap; making the snapshot the only shape is a breaking change
    to a two-day-old module, which is the moment to make it if it is going to
    be made.

  Beyond keys, the same snapshot is where the rest of the terminal's state
  belongs once it is wanted: the screen size (SIGWINCH, so a game can redraw on
  a resize instead of tearing), focus in and out (`CSI ?1004h`, to pause when
  the player looks away), and the mouse (`CSI ?1000;1006h`).

  **The first and third are done — `down k s` and `loosed k s`.** One verb,
  two implementations, and the terminal decides which.

  Where it speaks the Kitty keyboard protocol — kitty, ghostty, foot, WezTerm
  and recent Alacritty, iTerm2 and Konsole — `CSI ? u` asks and `CSI > 3 u`
  turns on disambiguated codes and event types, so press, repeat and release
  arrive as separate events and "is this key down" is a fact. `CSI < u` puts
  the terminal back on the way out. Where it does not, a key is held until its
  repeats stop, and how long that is is *measured*: the first gap a held key
  produces is the initial delay rather than the repeat rate, so it takes three
  sightings before the rate means anything, and three of the measured gaps is
  the window. Counted in frames, which is the clock the loop already has —
  which makes it adapt by construction and keeps the whole of it deterministic.

  What it was worth, measured through a pty at 20 frames a second, holding a
  key for the same length of time with two different repeat rates:

  | repeat rate | frames moved by `down` | by `key` |
  | :--- | ---: | ---: |
  | 30 a second | 17 | 14 |
  | 10 a second | 17 | 8 |

  The right-hand column is the complaint: the same hold, and a faster keyboard
  carries you three quarters further. The left-hand one is it gone. Under the
  protocol it is better still — a single press with no repeats at all held for
  a second moved 20 frames of 20 — and `examples/snake.weave` now plays on four
  key events, two presses and two releases.

  Both paths are testable under a pipe, which is the module's whole design
  principle: an event type is the protocol's own syntax, so a key that arrives
  carrying one is a terminal saying it will report releases, however the
  negotiation went. A test feeds `CSI 1;1:1 A` and gets the exact path.

  **What is left.** `since k s` — how long a key has been held — which wants
  the frames-or-milliseconds decision first. And the second idea below, which
  is the only one that removes the dependence rather than narrowing it.

  Draining fixed the lag but
  not the dependence: a game that moves the player on every frame a key arrived
  still moves twice as often for a player whose repeat rate is twice as fast.
  Three tiers answer that, and they are not alternatives — the first two share
  one verb and the third makes it exact.

  - **A sticky `heading s`, for games that would rather not have a stutter at
    all.** The last direction key pressed, which persists until another one
    arrives. The repeat rate stops mattering *entirely*, because one press is
    all it ever takes. It is a different game — classic snake rather than
    hold-to-climb — and for something like `snake.weave`, where the complaint
    started, it may be the better one.
  The stutter the latch cannot remove — move, pause, then smooth, because the
  operating system is silent through its own initial delay — is the reason
  `heading` is still worth having on a terminal that will not report releases.
  On one that will there is no stutter to remove.

## The thematic rename — done

Signed off and applied as one change, which is the only way it could be
applied: a vocabulary half-renamed is worse than either end of it, and the
ledger in `internal/prelude/renamed_test.go` makes every name a one-way door.
Fifteen verbs.

| was | is | why it earned it |
| :--- | :--- | :--- |
| `compact` | **`heal`** | `Stilled` is already the word for a channeler cut off; Healing a Stilling is what the lore is about. |
| `flip` | **`mirror`** | A verb, plain to a reader who has never opened the books. |
| `rev` | **`unwind`** | A spindle rolled backwards, and it reads correctly on text too. |
| `flat` | **`unravel`** | A Thread of Threads pulled back into one line. |
| `mapcat` | **`spill`** | Was the only verb whose name was two abbreviations welded together. |
| `cycle` | **`wheel`** | The one place the title of the series *is* the semantics. |
| `zip` | **`bond`** | Warder and Aes Sedai, paired one to one. |
| `zipwith` | **`meld`** | Two threads combined through a function, the way linking combines two channelers. |
| `zipr` | **`bondr`** | Follows `bond`, as `bendr` follows `bend`. |
| `strip` | **`scour`** | No worse than `strip` at any call site and thematic enough. |
| `toposort` | **`unsnarl`** | Untangling threads until they lie in order, which is what it does; and a verb, unlike the `chronicle` that was proposed. |
| `dijkstra` | **`skim`** | Skimming is how the dark is crossed to reach everywhere. |
| `astar` | **`foretell`** | A\* is Dijkstra plus foresight, and the guess "must never overestimate" is a Foretelling's own constraint. |
| `route` | **`waygate`** | A noun, which breaks the imperative rule — but it is *the* word for the way from here to there, and it pairs with `skim`. |
| `set` | **`place`** | Not thematic: a fix. It was the one verb named after a data structure the language has, so `set grid k v` read as though it made a Circle. |

What was refused, and why, since the reasons are the useful part:

- **`drop` → `shed` was blocked by the ledger.** `shed` was the old name for
  `remove`, and a retired name may never come back — not even for a different
  verb, because every document written before the retirement would quietly
  become wrong.
- **Words that name a different operation.** `fold` for `squeeze` (fold is
  reduce, including in `braid`'s own doc line), `slice` for `split` (slice is a
  subrange, which is `sever`), `mask` for `replace` (masking hides), `skew` for
  `pivot` (a skew is a shear). A word that lies is worse than a plain one,
  because the reader does not know to look it up.
- **Renames that would leave a family half-moved.** `get`/`put`/`forget` would
  strand `known`, `keys`, `vals`, `items`, `merge` and `mapvals`;
  `all`/`any`/`none` is a triple and only two were proposed; `uniq` strands
  `isUniq`; `clumps` strands `clumped`; `sort` would drag `sortby` to
  `compelby`; `take` strands `takewhile`; `span` strands `spans` and `spanning`.
- **Synonyms rather than themes.** `score`, `total`, `yield`, `stride`,
  `batches`, `panes`, `alliances`, `turnings`, `reflections`, `interlace`. None
  buys anything over the plain name, several are plural nouns in a language of
  imperatives, and `yield` means the opposite of a fold in five languages.

One cost accepted and worth writing down: `bond` and `bind` now differ by a
letter. Their types are nothing alike, so the checker catches a slip
immediately, and both are WoT-correct — the Warder bond, and binding two
circles in a `Link`. It is the one row of the fifteen where the new name is
harder to tell from an existing one than the old name was.

- [x] **Nothing checks the names in a `weave-part` block.** Checked now, by the narrower question that does tell a placeholder from a missing verb: a name a fragment uses and defines nowhere, which another language uses for one of Weave's verbs — `fst`, `filter`, `foldl` — is reported with the Weave name (internal/mdblock/fragments_test.go). `fst` and `snd` joined the alias table, leading to `former` and `latter`. Two placeholders, `flip` and `next`, were renamed so they read as placeholders. Was: A fragment is parsed and not compiled — that is the point of it, since it is an illustration written with names it never defines — so SPEC showed `bend fst` for years and `fst` has never been a verb. A check was written and taken back out: flagging a free *callee* would not have caught it, because `fst` sat in argument position, and flagging every free name reports `walk` and `flip` in the fragments that show one function's body, which are exactly the placeholders a fragment is for. Telling a placeholder from a missing verb needs something in the block to say which, and inventing that notation for one class of bug is not obviously worth it. Recorded rather than solved.

- [x] **The grammar did not parse a block-form `ward` as the program's output
  expression, and the compiler did.** Fixed: the corpus case "A block ward as
  the body of `is`, and as the program's answer" parses it, and the grammar
  test now parses every program in the repository in all three spellings. What
  follows is the history. Found while adding corpus cases for the
  clause-set `glimpse`. This compiles and runs:

  ```
  glimpse n
    0 : "zero"
    1 : "one"
  ```

  as the last thing in a file, and tree-sitter reports an `ERROR` node over the
  whole of it. `ward` at top level is the same, so it is not about `glimpse` and
  it predates it — the grammar's `output` rule is `expression newline`, with no
  room for the indented block a ward opens, while `_body` (the right-hand side
  of an `is`, and of an arm) has both forms. The two agree everywhere a ward is
  the body of something, which is every ward in `aoc/` and `examples/`, which is
  why the grammar test never caught it: it parses the examples, and the examples
  never write one.

  Worth fixing at the grammar end rather than the compiler end — the compiler is
  right and an editor showing an error over a working program is the visible
  cost.

  The obvious fix does not work, and knowing why saves the next attempt an hour.
  Giving `output` the block alternative — `choice(seq(_expression, _newline),
  alias(_ward_block, ward))` — generates without a conflict and changes nothing:
  the same ERROR, in the same place. So does making it a top-level rule of its
  own beside `output`. `tree-sitter parse --debug normal` says why: after `ward`
  and its subject at top level the trace shows `lex_internal` and never
  `lex_external`, so the scanner is not asked for an `_indent` at all, and the
  newline is skipped as an extra and the arms are read as more arguments. The
  state has no external lex state, while the state for the identical shape
  *inside* a body does. So the question is what makes the two states differ —
  something else live at top level keeps the block reading out of the state's
  external set — and not whether the alternative is written down.

## Documentation owed

A feature lands in the compiler and in this file; the prose waits until the
feature has been used enough to be worth writing about. These are the prose
changes owed, to be done in batches.

*The batch of 2026-08-31 cleared everything below and is signed off:*

- [x] `turns` and `cleave`. `turns` is in SPEC §5.2 beside `spin` and `mirror`
  and in the tutorial's grid chapter, with the anchoring rule stated outright —
  first cell in reading order, not the bounding box — and why that is what makes
  a placement a single offset. `cleave` is in SPEC §5.1.0 and the tutorial's
  sequence chapter, with the rule that anything before the first head is a run
  of its own and the property that the runs laid end to end give back what went
  in.

- [x] `glimpse` in both of its positions, as SPEC **§9.2** and a section of the
  tutorial's pattern-matching chapter: the ward form, the reason it is a second
  word rather than a rule about a ward that misses cases, the clause-set form
  before a name, the three rules that had to be decided, and the way it supplies
  the unguarded clause a set of guards has always needed. The keyword reference
  in `internal/docs/words.go` now covers the second position too.

- [x] `rask`, `crust` and `domain` as SPEC **§12.2**, a section of their own,
  because they are the one impure thing in the language: the tool is somebody
  else's program, two calls may differ, a missing binary is a `Gentled` rather
  than a compile error, and a top-level value or a `remember` runs it once where
  two plain calls run it twice.

- [x] **Local functions that call each other**, in SPEC §6.3 and the tutorial's
  chapter on local names. The rule stated exactly — a set tied together by a
  downward call is one binding, written where its first member is — with the
  cost beside it, and the note that a channel in no such set is unaffected. The
  keyword reference's line for `channel` said "It may call itself", which was
  less than the truth.

- [x] **`weave build -why`** in the README beside `-tally`, and as a paragraph
  in SPEC §13 where the four rules it reports against are stated. What it
  reports, that it is a report and not a diagnostic, and that it changes nothing
  about the program.

- [x] `⊠`, the third `weave trace` marker, in the README beside `⧖` and `⊘` and
  in the plugin's README. What it marks — a crash, nearly always a non-tail
  recursion with no base case running the C stack out — and that it does not
  climb the optimisation ladder, since raising `-O0` to `-O3` changes speed and
  not whether a stack overflows.

- [x] The **fused-fold region condition** in SPEC §5.1, which said the elements
  had to be immediate. They do not, and the sentence was the one the widening
  above disproved. It now says what the rule actually is, and the user-written
  loop's version of it is stated beside it, which was missing entirely.

**Otherwise nothing is owed.** The batch of 2026-08-31 cleared the seven items
above and, while it was in there, corrected two things the code had outgrown:
the memory row and the fused-fold region condition. The sweep of 2026-08-17 went through every `.md` file and
the verb notes against what the compiler actually does, closed the six items
that were open, and turned up four things nobody had flagged: SPEC and the
tutorial both promised there would never be a regular expression engine; the
`weave` command list in README had lost `docs`; the status table still called
monomorphised container storage "next"; and SPEC's endless-Thread example
called a verb, `fst`, that has never existed.

- [x] `solve` — SPEC §10.1.1: what each side of the Weaving means, that `Gentled` carries a point *and* the directions because the answer is point + span(basis), and that an empty point covers three cases a puzzle rarely tells apart.
- [x] The bracket rule as it bites at three — SPEC §10.1, with `add fore (mul mid aft)` shown being refused and the pattern that replaces it. The pairs case never shows this, which is why the rule reads as harmless until a three-part Twine wants arithmetic on two of its parts.
- [x] The verbs that can stop an endless producer: SPEC §5.1 and §5.1.1 and the tutorial named six or eight of thirteen. All three now list all thirteen and say it is the same list the diagnostic prints.
- [x] `dupe`'s middle field, in the tutorial: what the second position means, and the cycle-length idiom — the distance between the two is the cycle's length and the earlier one is where it begins, which is what answers "where is it after a billion steps".
- [x] The retired name that looks like `tallies`, in SPEC and the tutorial. Written as English rather than in backticks, because the ledger test refuses the retired spelling as code — which is the ledger working.
- [x] `[first ..rest]` over text, in SPEC §5.8.1 and the tutorial: elements are Fires, `..rest` is text because the rest pattern binds the container, runes not bytes, the walk is linear, and why the example carries a signature.
- [x] Dividing by zero, in the tutorial's arithmetic section and SPEC §12.1, with the identity it gives up named outright — plus the note that a checked program now has almost nothing left that can stop it part-way.
- [x] Guards on a clause and on a ward arm — SPEC §9.1 and the tutorial's §7, both leading with the rule that a guarded clause covers nothing and why.
- [x] `allmarks` beside `marks`, in SPEC §11.4 and the tutorial.
- [x] Division rounds down — SPEC §12.1 with the sign table, and the tutorial's arithmetic section with the wrapping-round-a-cycle example.
- [x] The regex verbs — SPEC §11.5 with the dialect as a table, and the tutorial. §11.4's "there is no regular expression engine, and there is not going to be one" was the largest stale claim in the documentation.
- [x] `mark` and `marks`, in SPEC §11.4 and the tutorial: characters not bytes, and why an empty run marks nothing.
- [x] A ward lines up its arms, in README's formatter section with the before and after.
- [x] `rescue` is the door a `gentle` fold owns its accumulator through — SPEC §13 gained the rule and the one spelling it refuses, and docs/performance.md gained the third row, the worked shape and the note that the refusal is a `w_disown` rather than a missing `wp_put_owned`. The same pass found SPEC still listing all three ownership gaps as open, two of which had been closed a commit earlier: that paragraph is now the rules that replaced them.
- [x] The packed Thread layout, in docs/performance.md: eight bytes an element, `elems == NULL` as the discriminator, day 22's 636→532 ms and 567→351 MB, which verbs keep it packed and which widen it, and the two costs it carries.

Earlier batches, one line each:

- [x] What the formatter breaks into, and that every line is inside the margin.
- [x] `turn`, `wrap`, `wind` and `repeat`; `weld` and `repeat` under `Ply`; the
  fusible-stage list gaining `drop` and `dropwhile`; and why `nth`, `first` and
  `last` ride a `Strand` constraint instead of the Talent.
- [x] `:AocSubmit` refetching part two on a right answer.
- [x] A binding that takes its value apart, in SPEC.md and the tutorial.
- [x] The benchmark table in docs/performance.md, remeasured.
- [x] What a value costs to hold: a `Held` of anything is unboxed bar a Held of
  a Held, and the empty Thread is one object for the whole program.
- [x] Consumed parameters, and the backtrack that no analysis will ever bless.
- [x] `weave trace -timeout` and `-memory`, the `⧖` and the `⊘`, and what the
  plugin's `timeout_ms` now means.
- [x] Hover on a binder.
- [x] `:AocTime`, `.aoc-answers`, the bracket, and `:AocSubmit` refusing an
  answer the record rules out.
- [x] What a fused `gentle` costs, and what a fused fold hands back.
- [x] That `weave build -tally` does not hear about a release.
- [x] `WEAVE_LSP_LOG`, and `WEAVE_MEM_CAP` beside `WEAVE_CACHE`.
- [x] First values inside a function body, and `weave trace -watch` with `:WeaveCalls`.
