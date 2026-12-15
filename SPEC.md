# Weave — Language Spec (v0.2)

Weave is a strict, functional, statically-typed language for solving Advent of
Code with minimal syntax and One-Power-themed vocabulary. It compiles to C
(`clang -O3`), with an arena, compile-time freeing and opportunistic in-place
mutation — no collector and no reference counting (§13.4).

> Status: **implemented**, except where noted. The compiler in this repository
> parses, type-checks and compiles this language to native code. Sections
> describing optimisations not yet performed say so explicitly.

---

## 1. Philosophy

- **Immutable to you, mutable underneath.** You never mutate; the compiler does,
  in place, when it proves it's safe (§13).
- **Minimal symbols, maximal words.** The symbols you type often are `|`, `is`,
  and `:`. There are **no arithmetic operators** — arithmetic is named verbs
  (`add`, `mul`, …). Everything structural is a One-Power word.
- **Input is a variable, output is the last expression.** `Source` is the input;
  a program's final top-level expression is its output.
- **No null.** Absence is `Stilled`, the empty half of `Held a | Stilled`, and
  the compiler forces you to handle it.
- **No loops.** Tail-recursion (lowered to real loops, §13.1) and sequence verbs
  (`bend`, `sift`, `braid`, `seek`) replace them.

## 2. Design decisions (fixed)

| Concern | Choice |
|---|---|
| Compiler language | Go |
| Backend | emit C, compile with `clang -O3` (swappable to LLVM-IR text later) |
| Memory | an arena, three compile-time analyses that free what they can prove dead, and one ownership bit for in-place reuse (FBIP, §13). No collector and no reference counting — see §13.4 |
| Evaluation | strict, but `pick`, `and`, `or` and `else` evaluate a side only when they need it (§10.3); `Thread` is lazy and fuses (§5.1) |
| Types | static, inferred (Hindley–Milner, level-based generalisation), sum types, exhaustive matching |
| File extension | `.weave` |
| Modules | none (single-file programs) |

## 3. Lexical

- **Comments:** `# to end of line`.
- **Identifiers:** `letter (letter | digit)*`. No apostrophes — One-Power terms
  drop theirs (`taveren`, `angreal`). lowercase = value/function; Uppercase =
  type or constructor.
- **The entire symbol set:** `is = | : :: -> , [ ] { } ( ) _ " ' #`
  (`->` appears only inside `::` type signatures.)
- **The punctuation has a word spelling**, and the words are what the language
  is for: `is` for `=`, `gives` for `:`, `through` for `|`, `this` for
  `_`. They are the same tokens, so a line ending in `gives` opens a block
  exactly as one ending in `:` does. **`weave fmt` prints the words**;
  `weave fmt -terse` prints the symbols, and either can be read back. Each word
  was chosen because it could never be a verb, which is the rule that had `of`,
  `at` and `from` cut.
- **Eight words have no symbol at all**: `that` names the second argument a
  bracket group can be handed, and `former`/`latter` and `fore`/`mid`/`aft` name
  the components of the first (§10.1a); `else` and `failing` are particles
  carrying a verb of their own (§14).

```weave
[1 2 3] as (mul this this) through sum
```
- **Keywords:** `weave channel ward into where as through else failing
  remember` + the word spellings `is gives this that former latter fore mid aft`, and
  type and constructor names. `pick` and `flow` are ordinary identifiers bound to
  builtins, so they stay usable as pipeline stages and arguments.
- **`is` and `=` are interchangeable** as the binder; `is` is idiomatic.

### Layout

Indentation opens a block only after something that wants one: a line ending in
`is`, a ward arm ending in `:`, or the `ward` line whose arms follow. Anywhere
else a deeper line **continues** the line above, so an application can span
lines:

```weave-part
pick (member seen k)
  (walk rest seen)
  (walk (push rest k) (join seen k))
```

A line that opens with `|`, `as`, `through`, `else` or `failing` continues the
line above too, so a long pipeline can breathe:

```weave-part
nums is
  Source
    | lines
    | glean earth
    | sift (gt 10)
```

### Literals

| Type | Literal | Examples |
|---|---|---|
| Earth (Int) | digits, `_` groups | `42`, `1_000_000` |
| Heartstone | the same digits, any number of them | `123456789012345678901234567890` |
| Water (Float) | decimal | `3.14`, `1.0`, `0.5` |
| Fire (Char) | single-quoted | `'#'`, `'a'`, `'\n'` |
| Air (Text) | double-quoted | `"hello"`, `""` |
| Spirit (Bool) | keywords | `Light` (true), `Shadow` (false) |
| Thread | brackets, space- or comma-sep | `[1 2 3]`, `[]`, `[Step North 3, Rest]` |
| Twine | parens, comma-sep | `(1, "a")`, `(x, y)` |
| Web | braces, `k : v` | `{"a" : 1  "b" : 2}` |
| Knot | constructor | `knot 2 3` |

A Thread literal reads one of two ways. **Without a comma**, elements are
separated by spaces and each is an **atom**, so `[a b]` is unambiguously two
elements and an application must be parenthesised: `[(f x) (g y)]`. **With a
comma anywhere at the top level**, elements are full expressions and commas
separate them: `[Step North 3, Rest]` is two. `weave fmt` picks the first form
when every element is an atom and the second otherwise.

Inside `{ }` each key and value is an atom, as in the space-separated form.

There is no negative literal, because `-` is not in the symbol set: a
negative number is `neg 7`. Reading one out of input is another matter —
`earths` and `earth` read a leading minus sign as part of the number.

## 4. The Five Powers (primitive types)

`Earth`=Int, `Water`=Float, `Fire`=Char, `Air`=Text, `Spirit`=Bool.

A number literal takes its Power from the definition around it. `1` in a
function over Waters *is* a Water, so a Water factorial reads the way an Earth
one does:

```weave
fact 1.0 is 1.0
fact n is mul n (fact (sub n 1))

fact 5.0
```
```weave
120.0
```

A literal that nothing decides is an Earth. That settling happens per
definition, before it is generalised, so a definition mentioning a literal is
monomorphic in that literal's Power — `half x is div x 2` is `Earth -> Earth`,
and a signature is how you say otherwise:

```weave
half :: Water -> Water
half x is div x 2

half 9.0
```
```weave
4.5
```

The reason is the compilation model rather than the type system: a value of
type `a where Reckon a` has no representation to emit, and one C function
cannot hold both an Earth constant and a Water one.

A Water prints as the shortest text that reads back as the same number, and
always with a decimal point, so `1.0` never prints as `1`. Three values are the
exception, because there is no literal for them: an infinity prints `Infinity`
or `-Infinity` and a not-a-number prints `NaN`. They are written `inf`,
`neg inf` and `nan`, and asked about with `isinf` and `isnan` — `nan` is the one
value not equal to itself, so `eq` cannot ask.

All are **unboxed** (raw `i64`/`f64`/`i32`/pointer/`i1`) — never heap-allocated.
`Light` and `Shadow` are the two `Spirit` values (no `true`/`false`).

### 4.1 `Heartstone` — the whole number of any size

An Earth is sixty-four bits, and an answer too large for one stops the program
(§12.1). A `Heartstone` is the whole number that does not stop: any size, at
the cost of a box on the heap. It is a type of its own, not a wider Earth, so
an Earth is still one machine word added with one instruction and nothing in an
Earth loop pays for a number that might one day grow.

Every `Reckon` verb takes one — `add`, `sub`, `mul`, `div`, `abs`, `neg`, `inc`,
`dec`, `pow`, `sum`, `prod`, `min`, `max`, `sort` — and so does every `Whole`
verb: `mod`, `gcd`, `lcm`, `even`, `odd`, `divby`. A number literal is a
Heartstone wherever the types say so, as it is a Water wherever they say that,
and a literal too long for an Earth can only be a Heartstone:

```weave
fact 0 is hearten 1
fact n is mul (hearten n) (fact (sub n 1))

[fact 25, add 99999999999999999999 1, pow (hearten 2) 100] | bend air | join " "
```
```text
15511210043330985984000000 100000000000000000000 1267650600228229401496703205376
```

The two are kept apart, and the way across is a verb in each direction:
`hearten :: Earth -> Heartstone`, and `earthen :: Heartstone -> Hold Earth`,
which is `Stilled` when the number will not fit. `heartstone` reads one out of
text of any length, and `heartdigits` and `heartbits` take one apart into its
decimal or binary digits. Division rounds down and the remainder takes the
divisor's sign, as an Earth's do, and dividing by zero answers zero.

## 5. Built-in types

### 5.1 `Thread a` — the sequence
The core iterable. Verb chains **fuse** into a single pass with no intermediate
Thread at all. Exactly which verbs, since it decides what an endless chain may
be made of:

- **Producers** — a Thread, `span`, `bond`, `meld`, `items`, `enum`,
  `couples`, the grid walks `knots`, `nb4`, `nb8`, `around4` and `around8`, and
  the three endless ones, `flow`, `wheel` and `primes`.
- **Stages** — `bend`, `sift`, `cull`, `take`, `takewhile`, `drop`,
  `dropwhile`, and `scan`, which is a `bend` carrying an accumulator.
- **Consumers** — `braid`, `sum`, `prod`, `len`, `count`, and the ones that can
  answer early: `seek`, `seekidx`, `first`, `second`, `nth`, `idx`, `has`,
  `any`, `all`, `none`, `dupe` and `gentle`. Thirteen, and the whole list
  matters, because it is exactly what an endless chain may end with (§5.1.1).

Anything else in a chain ends the fusion and builds the Thread. An early
answer stops the whole chain where it is, which is what lets `flow` and `wheel`
be consumed at all (§5.1.1).

A chain fuses when there is something to save, and there are three ways for
that to be true. Two stages save the Thread between them. A **generated**
producer — a `span`, or one of the grid walks — saves the array it would have
built, so one stage is enough and a bare consumer is enough too: `nb8 g k |
count (eq '#')` builds no eight-element Thread per cell. And a **lambda written
on the spot** saves the closure: the loop inlines it, so `xs | bend (x : mul x
x)` fuses where `xs | bend twice` does not, because there the runtime verb was
going to call the function either way.

`nb4` and `nb8` are the one exception, and only under a fold: the accumulator
may be the very Pattern being read, and writing through it (§13) would then be
seen by the rest of the walk. The verb copies its four or eight values out
first, so it keeps the meaning the fused loop could not.

A Thread is a strict vector, so `flow` is not one you can hold.

**What a fused `gentle` costs.** A `gentle` is Weave's loop, and the loop it
compiles to builds nothing per turn. Its step is compiled in *statement*
position — `Woven x` assigns the accumulator, `Gentled y` assigns the answer and
sets a flag — so the Weaving the loop would otherwise build and take straight
back apart on the same turn never exists; it is put together once when the loop
ends, because `gentle` answers with one and `failing` reads which case it was.
An accumulator that is a Twine of state is carried one component to a variable,
for the same reason and with the same shape: the step takes it apart on the way
in and writes it out on the way out, so the Twine between those two is a thing
nobody ever looks at. The trampoline walk of Advent of Code 2017 day 5 went from
2.9 GB and four allocations a turn to **51.7 KB and nine allocations for the
whole program**.

Two limits, stated plainly because a step outside them compiles exactly as it
did: a step ending in a `ward` is not split, and neither is one handing on a
Twine it did not write out on the spot.

**What a fused fold hands back.** A turn of a fold whose whole storage is dead
when the turn ends gives it back: the arena is a bump pointer, so the loop marks
where it has got to, lets the turn allocate what it likes, and puts the pointer
back. That is the only thing that helps a *backtracking* search, which uses the
collection it was handed once per **option** — the old value has to survive for
the next branch, so it is genuinely not single-threaded and §13 will never bless
it. Advent of Code 2025 day 10 went from 893 ms and 297 MB to **98 ms and 7 MB**.

The condition is that nothing allocated during a turn may be reachable after it,
and four things have to hold for that. The **accumulator** is an unboxed Power,
so what deliberately outlives the turn carries no pointer into it: the seed of a
`braid`, or the total of `sum` or `prod` over Powers, or the count of `len` or
`count`, or the Spirit of `any`, `all` or `none`. The **producer** is one whose
elements the release cannot reach: a `span`, which makes them out of nothing, a
Thread somebody already built, whose elements are pointers into storage *older*
than the mark, or a walk over a Pattern's `knots` or `cells`. (The element type does not
enter into it. An element cannot reach the turn after it except through the
accumulator, and the accumulator carries no pointer.) **No stage holds state
across turns** — `scan` is the one that does, since its accumulator is built one
turn and read the next; a `bend`, a `sift`, a `take` or a `dropwhile` keeps
nothing, or keeps a count in a variable no arena ever sees, so whatever such a
stage builds per turn goes back at the end of that turn. A stage that skips its
element, or stops the loop, hands the turn's storage back on the way out.
And **nothing reachable stores into a global**, of which a program has two — a
`remember` table, which rules the loop out, and the memoised accessor a
top-level value compiles to, which is forced before the region opens. A function
the enclosing definition was handed is allowed when every call in the program
hands it one that fills no table. Anything
that cannot be shown to satisfy all four is compiled as it was. `weave build
-no-regions` turns it off.

The same thing happens to a loop the *user* wrote. A self-tail-recursive
definition marks once outside the loop and releases at each jump when every
parameter is one of these:

- an **unboxed Power**, which crosses the turn as bits;
- a Thread or Pattern the loop **owns and writes through**, into a buffer made
  before the loop began;
- **handed back unchanged** by every jump — a search's target, or its rule —
  which is the value the loop was called with and so older than every turn.
  When it can hold a function, every call of the loop is looked at too, since
  a function handed in could fill a `remember` table: each must hand in
  something that does not, and the loop must not be passed around as a value;
- of a **type that is still a variable**, which only the value can vouch for:
  the release at each jump happens only when the argument, as passed, is a
  Power;
- a **collection built anew each turn** — a Thread, a Web, some text, a
  declared type holding them — and no function anywhere in it. This is what a
  region alone can never forget, so it is **evacuated**: at a jump, what the
  loop is about to carry is copied out of the region into a block of its own,
  the region is released, and the block the previous copy lived in is freed.
  Only storage built since the loop began is copied — a pointer into older
  storage is kept as it is — and it is amortised the way a copying collector
  is: a loop copies only once its region has grown to twice what the last copy
  came to, so it never copies more than a constant times what it allocates.

A loop allocating one two-element Thread a turn grew by 64 bytes a turn for as
long as it ran — 612 MB over ten million turns — and is flat at 1.9 MB however
long it runs. A search over plain numbers needs no signature for this, and may
take its rule as a function. A loop that carries a growing Thread keeps one
generation of it rather than all of them: fifty rounds of look-and-say went from
1.6 GB to 0.5 GB, and a loop building text a line at a time from 3 GB to 10 MB.

A fused `flow` is the same loop written as a pipeline, and is evacuated the same
way: the value it is on is the one thing that crosses its turns, provided the
consumer keeps nothing but Powers until the turn it answers — `nth`, `seek`,
`any`, `count` and the numeric folds do, a collected Thread does not — and no
stage is a `scan`.

### 5.1.0 Indexing, membership and editing
`span lo hi` names both ends and includes both, because an input that writes a
range writes `11-22`. When what you want is the *places* of n things rather than
a range between two numbers, that is `under n` — zero up to but not including
n — and `copies n x` is a Thread of the same value that many times, which is
`repeat` for a Thread rather than for text.

A Thread is a strict array, so position is a load: `nth i xs` answers with a
`Hold` because most indices are out of bounds most of the time, and `has x xs`
tests membership. `idx x xs` is the position of the first match.

`weld ys xs` is xs with ys on the end, which is also how you append one
(`weld [x] xs`) and prepend one (`weld xs [x]`). The two do not cost the same.
Appending is what a loop collecting its answers does, so it is the one that is
cheap: the list is given room to grow into and the next element goes after the
last, without the list being copied, wherever the `weld` is written. Text grows
the same way. Prepending
copies the list every time — collect on the end and `unwind` once if the order
has to be the other way round.

A ring that is inserted into and taken from at a moving cursor — the marbles of
2018 day 9, the cups of 2020 day 23, any linked list a puzzle describes — is
two Threads of links rather than a structure of its own: `next` and `prev` say,
for each item, which item sits after and before it. Placing an item after `a`
is four `mend`s, taking one out is two, and walking is an `nth`:

```weave-part
place a m next prev is
  weave b is nth a next else 0
  ( next through mend a m through mend m b
  , prev through mend m a through mend b m
  )
```

A loop that hands both Threads straight back to itself writes them in place
(§13), so each step costs what it would in C: the full marble game, seven
million marbles, runs in 0.15 s, where Python's `collections.deque` takes 1.5 s.
`aoc/battery/y18d09.weave` is the whole program. Marking the loop `inplace`
(§13) makes a change that would make it copy a compile error. `mend i x xs` replaces a
position, leaving the Thread alone when there is no such position, the way `place`
does for a grid, and `twist i f xs` is `mend` when the new value is worked out
from the old one. `sever n xs` cuts in two and hands back both halves. None of
them changes the Thread you gave: a Thread is a value, and the compiler decides
separately whether the old one is still needed (§13).

Asking *where* rather than *what* has both halves throughout. `idx x xs` is the
first position a value lies at and `idxs x xs` every one; `seekidx p xs` is the
first position passing a test and `siftidx p xs` every one; `highidx` and
`lowidx` are where `high` and `low` found what they found, which asking `idx`
afterwards would answer wrongly when the value repeats.

`cleave p xs` cuts a Thread into runs, each headed by an element the predicate
accepts. It is what an input made of records with a header line wants, where
`chunk` (fixed size) and `blocks` (blank lines) do not fit:

```weave
["a" "1" "2" "b" "3"]
  through cleave (like "[a-z]" this)
  as len
  as air
  through join " "
```
```
3 2
```

Two rules, both of which fall out of "cut, do not drop". Anything **before the
first head** is a run of its own rather than thrown away, so a file with a
preamble keeps it and a file without one is unaffected. And laying the runs end
to end gives back exactly what went in — `cleave p xs | join []` is `xs` for
every `p`, which is what makes it safe to reach for without checking the input
first.

### 5.1.1 `flow`, `wheel` and `primes` — the endless Threads
`flow f seed` is `seed, f seed, f (f seed), …`, `wheel xs` is `xs` over and
over, and `primes` is `2, 3, 5, 7, …`. None ends, and none is ever built: the
loop that consumes one holds a single element at a time, so each must be created
and consumed in the same pipeline, and something must stop it. Anything that
can answer before the end does: `take n` and `takewhile p`, or one of `seek`, `seekidx`, `first`,
`second`, `nth`, `idx`, `has`, `any`, `all`, `none`, `dupe` and `gentle`. A
chain that ends any other way is refused where it is written rather than run —
the diagnostic prints this same list.

```weave-part
flow (mul 2) 1 through seek (gt 1_000)             # Held 1024
wheel [1 2 3] through take 7 through sum           # 13, the wrap-around for free
wheel [1 2 3] through scan add 0 through dupe      # the first running total seen twice
flow collatz 27 through takewhile (neq 1) through len  # the Collatz chain from 27
primes through takewhile (lt 1_000) through len    # 168, the primes below a thousand
primes through nth 999                             # Held 7919, the thousandth
flow (latter, add former latter) (0, 1)
  as ((a, _) gives a)
  through take 10                                  # the first ten Fibonacci numbers
```

Binding one of the three to a name, or ending a chain with something that must
see every element, is a compile error rather than a program that runs forever.

`primes` is a segmented sieve rather than the incremental one: it strikes out a
block at a time, keeping the base primes that reach it — everything up to the
square root of the block's top — and nothing else. It does not keep the primes
it has already yielded, so walking to the millionth costs the block and the base
rather than a million Earths. Measured, the millionth prime takes 48 ms and the
sum of every prime below ten million takes 30 ms.

### 5.2 `Pattern a` — the grid
2D indexed collection (rows × cols), of anything — `pattern text` reads a grid
of Fires, and `weft fill rows` weaves one out of rows of whatever you have, so
`Source | lines | bend earths | weft 0` is a Pattern of Earths. `cell`, `place`,
`cellwise`, `knots`,
`cells`, `rows`, `cols`, `shape`, `inb`; `nb4`/`nb8` for neighbouring cells and
`around4`/`around8` for their knots; `sited`/`sites` for where a value is,
which is `cell` asked the other way round. Built from text via `pattern Source`.

`weft fill rows` weaves rows you already have. `warp f rows cols` is the other
constructor: given the shape and a function from a knot to what belongs there,
it lays a grid out before anything is on it — a board, a distance table, a mask.
Written by hand that is a `span` inside a `span` inside a `weft`, plus a fill
value nothing will ever read.

`tallies` is not `freq` and is not related to it. A verb once spelled the way
these two begin counted how often each value occurred; that verb is now `freq`.
`tallies` and `tallied` are running totals over a grid and have nothing to do
with counting occurrences. Anyone reaching for the retired name wants `freq`,
and anyone reaching for a running total wants the pair below.

`tallies g` is the running total over a grid — every cell replaced by the total
of the box from the top left corner to it — and `tallied t a b` reads a box back
out of one. Asked once, every "how much is inside this box" afterwards is a
single subtraction whatever the box's size. Three of the four corners sit one
row or one column *before* the box, which is what a hand-written version has to
pad for; `tallied` owns them, so nothing needs a border of zeroes, the knots may
be given either way round, and a box running off the grid is clipped rather than
wrong.

```weave
g is [[1 2 3] [4 5 6] [7 8 9]] through weft 0

t is tallies g

[tallied t (knot 1 1) (knot 2 2), tallied t (knot 0 0) (knot 2 2)]
  as air
  through join " "
```
```
28 45
```

`spin` is a quarter turn clockwise and `mirror` flips left to right; between
them they generate the eight ways a grid can be set down. `turns` does that for
a **sparse** shape — a `Thread Knot` rather than a `Pattern` — and hands back
every distinct one:

```weave
[knot 0 0, knot 0 1, knot 1 0] through turns through len through air
```
```
4
```

Four rather than eight, because this shape has a symmetry and `turns` dedupes.
The rule that makes it useful is the **anchoring**: every orientation is
translated so that its first cell in *reading order* — topmost row, then
leftmost column — sits at `knot 0 0`. Not the bounding box's corner, which is
the obvious choice and the wrong one. Anchoring on the first cell means a
placement is a single offset added to every knot, so "does this piece fit here"
is one addition per cell and no arithmetic about where the shape's box begins.
With the bounding box you would have to carry the box's origin alongside the
shape and add it back at every test.

### 5.3 `Web k v` — the map/dict
Associations, as a hash array mapped trie: 32-way branching with path copying,
so an insert touches about four nodes for a million entries and building a Web
inside a fold stays linear. A Web the compiler has proved unshared (§13) whose
keys are immediates — `Earth`, `Knot`, `Fire`, `Spirit` — is instead a flat
open-addressed table, which is the same map with none of the trie's cost; it
becomes a trie again the moment it is used persistently. When the values are
unboxed as well, that table packs a slot down to two raw payloads with one
shared tag per column — sixteen bytes rather than thirty-two, and a probe that
is one `int64` compare — and widens back to tagged slots the moment anything
disagrees. `get`, `put`, `tend`, `known`,
`forget`, `keys`, `vals`, `items`, `merge`, `mapvals`, `freq`, `most`.

`keys`, `vals` and `items` come back in ascending key order. A map has no order
of its own, and giving it one costs a sort but means a program's output depends
on what it put in rather than on how the runtime happened to store it.

### 5.4 `Circle a` — the set
Unique members, sharing the Web's storage — both representations and the
ordering guarantee. `circle`, `member`, `insert`, `remove`, `members`, `union`,
`inter`, `diff`, and `covers outer inner` for containment — the question the
other three left unasked, and `within`'s counterpart for a range.

### 5.5 `Taveren a` — the priority queue (min-heap)
A leftist heap: `push` and `pop` are both O(log n) merges, and nothing is
copied. `pop` → `Hold (a, Taveren a)`. Ordered by `Ord` (§11). For Dijkstra
and cost-BFS.

### 5.5a `Link a` — who is joined to whom
Disjoint sets over the nodes it was built from. `link xs` puts every node in a
circle of its own; `bind l a b` joins the circles holding two of them; `bound l
a b` asks whether two are together yet; `clumped l` hands back the circles, each
once, in the order their first member was given.

It is the one graph question `clumps` cannot answer. `clumps` is asked once, of
a finished graph. A Link is asked *while* the joining happens — which is what
Kruskal's algorithm needs, and every minimum-spanning-tree puzzle with it.

```weave
l is link [1 2 3 4 5]

joined is bind (bind l 1 2) 4 5

[air (bound joined 1 2), air (bound joined 1 3), air (clumped joined as len)]
  through join " "
```
```
Light Shadow [2 1 2]
```

Binding hands back a new Link and leaves the old one alone, like everything
else here. Which values exist never changes, so a bind copies only the two
small arrays that say who answers to whom — eight bytes a node — and a Link
threaded single-threadedly through a loop (§13) copies nothing at all. A node
the Link was not built with does not exist: binding it does nothing, and it is
bound only to itself.

### 5.6 `Knot` — a grid coordinate
`knot row col`; accessors `row` and `col`, and `mdist` for the distance between two.
A hex grid uses the same Knot, read as axial coordinates: `hexnear k` is its six
neighbours — the steps (-1, 0), (1, 0), (0, -1), (0, 1), (-1, 1) and (1, -1) —
and `hexdist a b` the steps between two cells. A puzzle's compass names map onto
those six once; for 2017 day 11's `n ne se s sw nw` they are (-1, 0), (-1, 1),
(0, 1), (1, 0), (1, -1), (0, -1).

### 5.7 `Hold a` — Option, `Held a | Stilled`
Replaces null. `Held` = holding a value; `Stilled` = severed, nothing here.
`otherwise d` unwraps with default — `else d` is the same thing as a particle
(§14) — and `holds` tests presence. The *type* is `Hold a`; `Held` and
`Stilled` are its two constructors.

A `Held` costs nothing to build. A Value is a tag, four bytes that used to be
padding, and eight bytes of payload, and a `Held` puts the inner tag in the
spare four and keeps the value where it stands — for *anything*, bar a `Held` of
a `Held`, which is the one case that needs a box. So `cell g k | otherwise 0`,
which is most of how a program reads a grid, allocates nothing at all. The empty
Thread costs nothing either: `else []` is how every program says "nothing was
there", and it is one object for the whole program rather than a fresh header
holding nothing each time it is said.

### 5.8 `Weaving a e` — Result, `Woven a | Gentled e`
`Woven` = success; `Gentled e` = failed, severed with a reason. A `ward` over
the two cases is checked for exhaustiveness like any other sum type. Success
sorts before failure, since `Woven` is declared first.

Both sides come out with a default: `rescue d` takes the `Woven` value, and
`snag d` takes the other — what the weaving stopped on. `failing d` is `snag`
as a particle.

```weave
divide _ 0 is Gentled "divide by zero"
divide a b is Woven (div a b)

divide 10 0 through rescue 0  # 0

divide 10 0 failing "fine"  # "divide by zero"
```

That is a program's own decision to treat zero as a failure, not the
language's. The built-in `div 10 0` answers `0`, and so does `mod` — see §12.1.

`gentle` is the fold built on this. It is `braid` that may stop: the step
answers `Woven acc` to carry on or `Gentled answer` to end the fold there, and
the fold answers whichever it ended on. It short-circuits, so it can consume an
endless chain (§5.1.1), and `snag` is how the answer comes back out.

```weave
deltas is [1, neg 2, 3, 1]

deltas
  through wheel
  through scan add 0
  through gentle
    (s n gives pick (member s n) (Gentled n) (Woven (insert s n)))
    (circle [0])
  failing 0
```
```
2
```

### 5.8.1 Taking a Thread apart in a pattern

`[a b]` matches a Thread of exactly two and binds both; `[x ..rest]` matches
one of at least one and binds the remainder, which is a slice of the same
storage and so costs nothing to make.

```weave
total [] is 0
total [x ..rest] is add x (total rest)

pair [a b] is add a b
pair _ is 0

[total [1 2 3 4], pair [3 4], pair [1 2 3]] as air through join " "
```
```
10 7 0
```

A Thread's length is not drawn from a finite set, so a list of fixed-length
patterns is never exhaustive and always needs a `_`. `[]` together with
`[x ..rest]` is the exception: between them they name every shape there is,
which the checker works out from the patterns rather than from the type.

The same pattern takes **text** apart, because what an element is depends on
what it came out of — the rule `nth`, `first` and `last` already follow (§10.2).
Over an `Air` the elements are `Fire`s, and `..rest` is more text rather than a
`Thread Fire`, because the rest pattern binds the *container* and not a Thread
of its elements:

```weave
initial :: Air -> Air
initial t is
  ward t
    [c ..rest] gives spell [c]
    _ gives ""

runes :: Air -> Earth
runes t is
  ward t
    []         gives 0
    [_ ..rest] gives inc (runes rest)

[initial "hello", air (runes "naïve")] through join " "
```
```
h 5
```

Two things follow from that. Characters are runes, so a multi-byte one is one
element and never comes apart. And the walk is linear: the length test asks a
bounded question — "exactly two", "at least one" — rather than counting the
whole text, and `..rest` shares storage the way `drop` does.

Text is the special case and a Thread is the default, exactly as for `first`.
A definition with nothing in it to say which it meant settles as a Thread and
then refuses the text it was written for, which is why `runes` above carries a
signature. The diagnostic says so when it happens.

### 5.9 `Twine` — `(a, b)`, `(a, b, c)`
Several things wound into one, the way a twine is several strands. Anonymous
and positional: written `(a, b)`, destructured `(x, y) : …`. `bond`, `items`,
`enum` and `pairs` all hand you one.

### 5.10 Declared sum types
A line beginning with an upper-case name declares a type. `is` separates the
head from the alternatives, and `|` reads as "or":

```weave
Direction is North | South | East | West

Move is Step Direction Earth | Rest

Tree a is Leaf | Node (Tree a) a (Tree a)
```

- **Parameters** are lower-case names in the head. A field mentioning a name
  the head does not bind is an error.
- **Fields are type atoms.** An applied type needs brackets — `Node (Tree a) a`
  is two fields, not one.
- **Recursion**, including between declarations, is allowed and needs no
  forward declaration; the checker reads all heads before any fields.
- **Talents are derived**: a declared type has `Eq`, `Ord` and `Show` whenever
  its fields do, so its values sort, print, and serve as `Web` keys with
  nothing written down. `Ord` follows declaration order first and then the
  fields, so `North` sorts before `South`. `Reckon` and `Bulk` are never
  derived: adding two Directions has no meaning.
- **Exhaustiveness** applies exactly as it does to `Hold`: a `ward` or a
  multi-clause head that misses `West` names it.

- **Named fields**: a type with one constructor may name its fields, each
  written `(name Type)` — `State is State (me Earth) (mana Earth)`. A name
  then reads its field (`me s`), and `mend` and `twist` change one, with the
  name where a Thread's position would go: `s | mend mana 250 | twist me (sub
  _ 8)`, and a nested record is changed by nesting them: `twist cpu (twist pc
  inc) game`. Construction and patterns may be positional or by name, never
  both at once: `State (mana is 500) (me is 50)` gives every field, once, in
  any order, and `State (mana is m)` matches the fields it names and leaves the
  others unmatched, as `_`. Both are rewritten into the positional forms
  before anything else reads the file. A local that shares the
  name is the local, and `mend` beside it the ordinary verb. Only one
  constructor is allowed, so that every read is total; the three are
  generated as ordinary definitions before checking, so nothing past the
  checker knows fields exist. A field name is a top-level name like any
  other, so it may not also be a definition.

Longer declarations wrap one alternative per line, which is what `weave fmt`
produces past 80 columns:

```weave
Shape is
  Circle Water
  | Rect Water Water
  | Dot
```

At runtime a value is a constructor index plus its fields. A constructor that
carries nothing is built once and shared, so `North` costs nothing to mention.

## 6. Bindings & functions

### 6.1 Top level — bare, no keyword
The presence of parameters distinguishes a value from a function:
```weave
answer is 42  # value

square n is mul n n  # function of one arg
```

### 6.2 Multi-clause heads + destructuring (recommended over Clojure-style)
Repeat the name with different patterns; the compiler checks exhaustiveness (or
requires a `_` clause):
```weave
fib 0 is 0
fib 1 is 1
fib n is add (fib (sub n 1)) (fib (sub n 2))

dist (knot r1 c1) (knot r2 c2) is add (abs (sub r1 r2)) (abs (sub c1 c2))
```
A clause may also carry a `where` condition, which narrows it beyond what its
patterns can say — see §9.1, and in particular why a guarded clause does not
count towards covering the argument.

### 6.3 Local bindings — `weave` (values) and `channel` (functions)
Inside a body, locals are introduced with `weave` / `channel`; the final,
un-`is`'d expression is the return value. (This is where these two words live
now that top level is bare.)
```weave-part
busy g k is
  weave here is at g k
  ward here
    Held '#' gives gte 2 (count (eq '#') (nb8 g k))
    _        gives Shadow

solve is
  weave nums is Source through lines through glean earth
  channel big n is gt 100 n
  nums through sift big through sum
```
**A binding may take its value apart**, the way a parameter already could:

```weave
f p is
  weave (a, b) is p
  add a b

(width, height) is (7, 3)

[f (1, 2), mul width height]
```

A bare name is still a name — `weave x is 1` binds and does not match — so the
shapes that count are the bracketed ones and `_`, which is what anyone reaches
for. One pattern and no alternative means it has to cover everything the value
could be, so a refutable one — `weave [a b] is words line`, which a line of
three words would not match — gets the same soft diagnostic a one-armed `ward`
gets: an error in a program, and in the REPL a note, since a definition being
written a line at a time is incomplete in between (where it compiles to a trap
on the case it misses). Taking a value of unknown length apart is a `ward`,
which has room for the other case: `ward words line ([a b] : …) (_ : …)`.

The top-level form expands, between parsing and checking, into a hidden
definition holding the whole value and one projection per name. A top-level
value is a memoised accessor, so the expression runs once however many names
read it, the dependency order falls out of the free variables, and the generated
`ward` carries the exhaustiveness check.

A `channel` may call itself, so a helper that recurses does not have to be
lifted to the top level:

```weave
total xs is
  channel go acc ys is
    ward ys
      []         gives acc
      [x ..rest] gives go (add acc x) rest
  go 0 xs

total [1 2 3 4]
```
```
10
```

**And a `channel` may call the ones written below it**, so a set of local
functions that call each other can be local. This is what lets a search close
over the thing it is searching, instead of threading the constants through every
signature:

```weave
walk w h is
  weave limit is mul w h
  channel down d is
    ward (lt limit d) (Light gives across (add d w)) (Shadow gives d)
  channel across d is
    ward (lt limit d) (Light gives down (add d h)) (Shadow gives d)
  down 0

walk 3 4
```
```
14
```

The rule, stated exactly: **a set of `channel`s tied together by a call that
reads downwards is one binding, written where its first member is.** Everything
follows from that.

- A `channel` that calls only itself and the ones above it is in no such set. It
  keeps its own position, its own generalisation, and every `weave` written
  above it — including one written after another channel. Nothing that compiled
  before this rule compiles differently after it.
- A set is one binding, so a `weave` written **between** two of its members is
  not in scope for it. That is the cost, and it is reported as the forward
  reference it is.
- Members of a set are **monomorphic in each other**, exactly as mutually
  recursive top-level definitions are. A local helper used at two different
  types by another local is therefore not in a set with it — and, since only a
  downward call makes a set, usually is not.

A name that is bound further down the same body, and is not one of these, is
still an error — bindings are ordered — but the compiler says which line it is
on rather than guessing at a spelling.

Inline let-expression form uses `into`:
```weave
weave a is 1, b is 2 into add a b
```

## 7. Application, currying, precedence

- Application is juxtaposition: `f a b` == `((f a) b)`. Space binds tighter than
  everything except grouping parens.
- **Currying / partial application:** `gt 10 : Earth -> Spirit`.
- **Data-last convention:** every collection verb takes its data as the *last*
  argument, so partial application + pipe compose (see §8).
- Parentheses group only: `bend (mul 2) xs`.
- Precedence, loosest → tightest: `|` < `is`/`into` binding bodies < application.

## 8. The pipeline `|`

`x | f | g` == `g (f x)` — the value is fed as the **last** argument of each
stage. This is canonical for `map | filter | seek`:
```weave-part
Source | lines | glean earth | sift (gt 10) | seek (divby 3) | otherwise 0
```

Three of the commonest stages have a particle of their own, and the same chain
written with them is §14's business. `weave fmt` chooses between the two
spellings by style rather than by what was typed, so a program comes back
consistent either way:
```weave-part
Source through lines through glean earth through sift (gt 10) through seek (divby 3) else 0
```

## 9. Pattern matching — `ward`

The arms go in an indented block, or bracketed on the `ward` line. The two are
the same ward; which reads better is a question of length, and `weave fmt`
keeps whichever was written for as long as it fits.

```
ward EXPR                       ward EXPR (PATTERN : EXPR) (PATTERN : EXPR)
  PATTERN : EXPR
  PATTERN : EXPR
```
- **Exhaustive:** a `ward` (or multi-clause head) missing a variant — including
  `Stilled` — is a compile error. `_` is the wildcard.
- **Patterns:** literals (`0`, `'#'`, `"x"`, `Light`), constructors with binders
  (`Held n`, `Woven x`, `Gentled e`), Twine and Knot destructuring (`(x, y)`,
  `knot r c`), and `_`.
- The arrow is a single `:`.
- The **block form owns its indentation**, so it cannot sit inside brackets —
  layout is suspended there. The bracketed form can, and is the only one an
  expression has room for: `xs | bend (n gives ward (even n) (Light : n) (Shadow : 0))`.
- A bracketed arm and a lambda are written identically, which is not a
  coincidence: `(x : e)` means the same thing read either way. Position is what
  separates them — inside a ward's head a bracketed group holding a `:` is an
  arm, and everywhere else it is a lambda.

### 9.1 `where` — a condition on a match

A pattern says what *shape* a value has. A guard says what has to be **true** of
it, which no pattern can ask:

```weave
grade n is
  ward n
    x where gt 100 x gives "big"
    x where gt 10 x  gives "middling"
    _ gives "small"

grade 500
```
```
big
```

The same word goes on a definition's clause, before the `is`:

```weave
trend n where gt 0 n is "up"
trend n where lt 0 n is "down"
trend _ is "level"

trend (neg 5)
```
```
down
```

An arm or a clause is taken when its pattern matches **and** its guard answers
`Light`. A guard that declines falls through to the next one, exactly as a
pattern that did not match — so the order of the arms is the order the
conditions are tried in, and the last one that could match is the one that
does not need a guard.

**A guarded clause covers nothing.** This is the one rule about guards worth
reading twice. Exhaustiveness is decided by the compiler, and the compiler
cannot evaluate a condition — so it cannot know that a guard is ever true, let
alone that a set of them is between them always true. Counting a guarded clause
towards coverage would mean taking the author's word for it, and a value that
every guard turns down would have nowhere to go. So:

```weave-part
sign n where gt 0 n is "up"
sign n where lt 0 n is "down"
```

is refused for the same reason a `ward` missing `Stilled` is refused, and asks
for the same thing: an arm that covers the rest. What it costs is one `_` on a
set of guards a reader can see is total. What it buys is that "a checked
program does not stop part-way" stays true rather than hopeful — the same
bargain §12.1 makes about dividing by zero.

Two smaller rules:

- The condition is **one application**, not a whole pipeline, so that the `is`
  or the `gives` after it is still findable — a pipeline there would go looking
  for another stage and swallow it. Brackets buy the rest:
  `f x where (x | mod 2 | eq 0) is …`, and `weave fmt` puts them back.
- The guard is read in the scope the pattern bound, which is the point of it:
  `kind (a, b) where gt a b is …` names both halves.

`where` used to be the particle for `sift`; it is this instead, and a pipeline
filters with `| sift p`. A name cannot mean two things.

### 9.2 `glimpse` — a match that answers a `Hold`

A `ward` covers every case, and the compiler holds it to that. `glimpse` is the
other word, for the match that covers what you care about and answers a `Hold`
of it:

```weave
Colour is Red | Green | Blue

name c is glimpse c (Red gives "red") (Green gives "green")

[name Red else "?", name Blue else "?"] through join " "
```
```
red ?
```

`glimpse` is written exactly where `ward` is, in both forms, and the arms are
the same arms. What differs is the type: every arm's answer is wrapped in
`Held`, a `_ gives Stilled` is added on the end, and the whole thing is a
`Hold` of what the arms give. The boilerplate that saves is the whole of it — a
glimpse **is** the ward it stands for, and the compiler rewrites it into one
before anything else looks.

**Why a second word rather than a rule about a ward that misses cases.** Because
then a ward's *type* would depend on whether it happened to be exhaustive, and
two things follow from that, both bad. Completing a ward — the ordinary last
step of writing one — would change the type of the function holding it and break
every caller. And adding a constructor to a declared type would stop reporting
the wards that do not handle it, which is the most valuable thing exhaustiveness
checking does: instead of "add an arm for `Blue`" pointing at the four places to
fix, every one of them would quietly start answering a `Hold` and the mistakes
would surface as type errors at call sites, or nowhere at all where a ward was
already partial. So `ward` still means "I have covered everything, hold me to
it" and `glimpse` means "I have covered what I care about".

A glimpse that happens to cover every case is fine. The `_ gives Stilled` it
gains is then unreachable, and reporting that would blame a line nobody wrote
for being what the word exists to supply.

**The same word marks a set of clauses.** A definition that matches in its
parameters has no keyword to hang this on, so the marker goes where `remember`'s
goes — before the name, marking the definition rather than one equation:

```weave
Shape is Round | Square | Long

glimpse sides Round is 0
sides Square is 4

[sides Round else 9, sides Long else 9] as air through join " "
```
```
0 9
```

which means that each clause answers a `Held` of what it gave, and a final
`sides _ is Stilled` is added on the end. Writing the marker on any clause marks
all of them, and `weave fmt` puts it back on the first. Both markers may be written and in either order; the
formatter prints `remember glimpse`.

Three rules go with it, each of which had to be decided rather than followed
from the ward form:

- **A `glimpse` before a name is a definition; before a subject it is a ward.**
  They are told apart the way `f x is …` is told from an output line beginning
  with `f` — by whether the line has an `is` outside brackets, which a glimpse
  ward never does.
- **It needs something to match on.** A definition taking no arguments has
  nothing that can fail to match, so its `Hold` would always be `Held` and the
  word would be a longer way of writing that. It is an error.
- **The clause the compiler adds is not yours**, so a set of clauses that
  happens to cover everything is not told that its last clause can never match.

One thing falls out of this that is worth having on purpose. A guarded clause
covers nothing (§9.1), so a set of guarded clauses has always needed an
unguarded one at the end, written by hand and usually giving up. Marking the set
`glimpse` supplies exactly that clause, and gives the giving-up a type that says
so:

```weave
glimpse grade n where gt 90 n is "A"
grade n where gt 80 n is "B"

[grade 95 else "?", grade 50 else "?"] through join " "
```
```
A ?
```

## 10. Expressions

### 10.1 Lambdas
`args : body`, arrow is `:`:
```weave-part
Source | lines | bend (line : len line)
xs | braid (acc x : add acc x) 0
```

A lambda whose line **ends at its `:`** has a block body below it, exactly as a
definition's does after `is`: `weave` and `channel` bindings, wards with their
arms indented, then the result. The block is indented past the line the lambda
starts on, and the `)` closes it — on the last line of the body or on a line of
its own. A bracketed ward arm takes a block the same way.
```weave-part
grid | bend (row :
  weave cells is row | fires
  ward cells | count (eq '#')
    0 : "empty"
    n : air n)
```
Brackets inside the block suspend layout as they do anywhere. A body begun on
the `:` line may still run on to the next line as a continuation, but a block
may not start partway through it; that is reported once, with the way to
write it.

### 10.1a The hole words — the arguments you did not name

A one-off function needs no parameter names. Seven words stand for what the
enclosing bracket group is handed, and they answer two different questions —
*which argument*, and *which component of the first one*:

| written | means |
|---|---|
| `_`  `this` | the first argument |
| `that` | the second argument |
| `former`  `latter` | the two halves of a Twine of **two** |
| `fore`  `mid`  `aft` | the three parts of a Twine of **three** |

`_` and `this` are one token — the symbol and its word. `weave fmt` prints
`this` and `weave fmt -terse` prints `_`. The rest have no symbol; `weave fmt`
cannot shorten them and does not try.

**A component word carries its width as well as its position**, and that is the
point rather than an accident. `former` and `latter` are what English calls the
parts of a pair, and the only width it calls them at; `fore`, `mid` and `aft`
are the parts of a three. So `(former)` on its own says both which component and
how many there are, and a group holding one can be read where it stands rather
than after its type is known — which is what makes these work the same in a
pipeline stage, in brackets, and as a function's argument.

One group may not ask for both widths: `add former aft` says two and three in
the same breath and is refused. Nothing names a component of a Twine of four; at
that width a pattern says it more clearly than a word would.

| written with holes | the same thing named |
|---|---|
| `xs \| sift (mod _ 2 \| eq 0)` | `xs \| sift (x : mod x 2 \| eq 0)` |
| `xs \| bend (mul _ _)` | `xs \| bend (x : mul x x)` |
| `web \| get _ "a"` | `get web "a"` |
| `xs \| braid (add this that) 0` | `xs \| braid (a b : add a b) 0` |
| `pairs as add former latter` | `pairs \| bend ((a, b) : add a b)` |

Two rules and no more:

1. **Brackets bind them.** Every hole inside one bracket group belongs to that
   group, and the group becomes a function of what they name. `(add _ _)` is
   `(x : add x x)`, not a function of two.
2. **A pipeline stage binds them too**, to the value being piped, which is what
   lets the collection-first verbs (`get`, `cell`, `member`, `insert`) sit in a
   chain. The value is bound, not substituted, so it is evaluated once however
   many holes name it.

What the claim *binds* is decided by which words appear, and by nothing else:

- One argument normally; **two as soon as a `that` appears** anywhere in the
  group. `that` is what makes a group take a second argument, so
  `braid (add this that) 0` needs no parameter names.
- The first argument whole, **or taken apart as soon as a component word
  appears** — into two for `former`/`latter`, into three for `fore`/`mid`/`aft`.
  Without one, `this` is the whole value, Twine or not; it is the arrival of a
  component word that asks for the opening, and which word it is says how wide.

All four combine: `(sub that former)` takes a pair and a second argument and
subtracts one from the other. A pipeline stage hands over one value, so a
`that` in a bare stage is an error — brackets are what supply a second.

Because the brackets are what bind them, nesting one call inside another
splits them up: `(eq 0 (mod _ 3))` claims `_` for the *inner* brackets and is a
type error, not a different meaning. Pipe instead — `(mod _ 3 | eq 0)` — which
is also shorter. A hole with nothing to claim it, or one inside a group that
already names its parameters, is an error.

At a width of three that rule bites in a way worth showing, because the inner
brackets claim the inner words:

```weave-part
triples as add fore (mul mid aft)     # refused
```

The outer group sees `fore` and asks for a Twine of three; the inner group sees
`mid` and `aft` and asks for one *again*, of its own argument, which it has not
got. Both groups are claiming components of different values. Name the parts
instead, which at this width is what a pattern is for:

```weave-part
triples as ((a, b, c) gives add a (mul b c))
```

The pairs case does not show this, because `add former latter` needs no inner
group at all — which is why the rule reads as harmless until the first time a
three-part Twine wants arithmetic on two of its parts.

None of the five can be a variable name; all five are keywords. In a pattern
`_` remains the wildcard, and the two never meet, since one is an expression
and the other is a pattern.

### 10.1.1 `solve` — integer linear systems

`solve` reads a `Pattern Earth` as an augmented matrix — one row per equation,
the last column the right-hand side — and answers with the whole-number
solutions. It exists because forty lines of one Advent of Code program were this
and nothing else, and the same forty lines turn up most years.

What made it a design question rather than a function is the null space: a
system with more unknowns than it pins down has infinitely many answers, and
each puzzle uses that differently. So the answer is a `Weaving`, and which side
it comes back on is the question *was this pinned down*:

```weave
one is weft 0 [[2 3 13] [1 1 5]] through solve

many is weft 0 [[1 1 1 6]] through solve

[air one, air many] through join "\n"
```
```
Woven [2 3]
Gentled ([6 0 0], [1 2], [[-1 1 0] [-1 0 1]])
```

`Woven` is one solution and it is whole numbers. `Gentled` is more than one, and
it carries **a point, the unknowns nothing pinned down, and the directions** —
because the answer is `point + span(basis)` and the directions alone cannot
rebuild it. The point is the particular solution the directions are measured
from, and the middle Thread names which unknown each direction moves: it is one
column index per direction, in the same order, so `bond free dirs` pairs them.
Above, unknowns 1 and 2 are loose and unknown 0 follows from them.

An **empty point** is the other thing `Gentled` says. It means no whole-number
answer was found, which covers three cases that a puzzle rarely needs to tell
apart: the equations contradict each other, or the one solution they have is
fractional, or — with a basis beside it — the solution set is real but does not
pass through the place where every free unknown is zero. The first two have
nothing loose either, so all three Threads come back empty.

```weave
[air (weft 0 [[2 3]] through solve), air (weft 0 [[1 1 2] [1 1 5]] through solve)]
  through join " "
```
```
Gentled ([], [], []) Gentled ([], [], [])
```

The arithmetic is integer throughout: rows are combined by the multipliers
their gcd leaves behind and divided by their content afterwards, which is what
keeps the entries from growing the way plain elimination makes them. A system
that would need numbers larger than an Earth stops the program rather than
wrapping, and says so.

### 10.1.2 `brink` — the least answer that is enough

Many constraint days are not a system at all but a threshold: the least fuel
that lasts, the first second the line fails, the smallest button press that
gets past a mark. When a guess can only be told *too small* or *big enough*,
`brink test lo hi` finds the boundary by halving — the smallest `n` from `lo`
to `hi` that `test` answers Light to, as a `Hold`.

```weave
# The fewest seconds after which a boat held for t seconds beats 940200 mm.
far t is mul t (sub 71_530 t)

brink (t gives gt 940_200 (far t)) 0 35_765
```
```
Held 14
```

`test` must answer Shadow up to some point and Light from there on. It is asked
about sixty-four times whatever the width of the range, the whole span of an
Earth included. When `test hi` is Shadow nothing in range is enough and the
answer is `Stilled`; an empty range answers the same. A test that turns back to
Shadow after turning Light answers *some* boundary, not necessarily the first —
that is a property of halving, and the reason the rule is stated.

### 10.2 `ward` as expression
Every `ward` yields a value (all arms same type).

### 10.3 `pick` — the functional ternary
`pick COND IF_LIGHT IF_SHADOW`, lazy (evaluates only the taken branch):
```weave-part
pick (gt x 10) "big" "small"
```

Four more verbs evaluate a side only when they need it, whenever they are
called with all their arguments:

| call | the side it may skip | evaluated when |
|---|---|---|
| `and a b` | `b` | `a` is Light |
| `or a b` | `b` | `a` is Shadow |
| `h else d`, `otherwise d h` | `d` | `h` is `Stilled` |
| `w failing d`, `snag d w`; `rescue d w` | `d` | `w` is the other case |

Everything else is strict. This is what lets `get memo k else compute k` skip
the computation the table already holds, and `or found (search rest)` stop at
the first find. The skipped side is also a **tail position** (§13.1), so a
search written that way is a loop. Passed around as a value — `braid and Light
xs` — `and` is an ordinary function of two evaluated arguments.

### 10.4 Result propagation (`?`)
> **Not implemented, and not certain to be.** The idea was that `EXPR?` would
> short-circuit a `Gentled e` out of the enclosing function and otherwise
> unwrap the `Woven x`. It is the one place the language would gain a
> non-local exit, which cuts against everything else here, and a `ward` over
> the two cases already reads well. Left out until a real program wants it.

## 11. Talents (minimal typeclasses)

Seven built-in Talents cover AoC ergonomics. User-defined Talents are not a
thing: nothing in an Advent of Code program has wanted one, and adding them
would mean dictionary passing or specialisation for every constrained call.

| Talent | Provides | Default for |
|---|---|---|
| `Eq` | `eq`, `neq` | all Powers, Twine, Knot |
| `Ord` | `lt`, `lte`, `gt`, `gte`, `sort`, `Taveren` order | Earth, Water, Fire, Air |
| `Show` | display / output rendering | all built-ins |
| `Reckon` | `add`, `sub`, `mul`, `div`, `abs`, `neg`, `sum` | Earth, Water, Heartstone |
| `Whole` | `mod`, `gcd`, `lcm`, `even`, `odd`, `divby` | Earth, Heartstone |
| `Bulk` | `len` | Air, Thread, Web, Circle, Taveren, Pattern |
| `Ply` | `take`, `drop`, `sever`, `unwind`, `turn`, `weld`, `repeat` | Air, Thread |

`sort xs`, `eq a b`, and auto-output all dispatch through these; no comparator
needs to be passed for the common orderings. `Reckon` is what lets one `add`
serve both Earth and Water without operators or separate names.

`Ply` is the narrower thing `Bulk` is not. `Bulk` says a value has a size; `Ply`
says its elements lie in a known order, so a run of them can be taken, dropped,
cut or turned round. A Web has a size and no order, which is why `len` asks for
`Bulk` and `take` asks for `Ply` — and why `take 5 "hello world"` is a substring
rather than a round trip through `fires` and back. On Air these count runes, not
bytes, so `take` agrees with `len` and a character never comes apart in the
middle.

`weld` and `repeat` fit the Talent for a reason worth naming: neither mentions
the element type. `weld` is `a -> a -> a` and `repeat` is `Earth -> a -> a`, the
same shape `unwind` has, so both join text and Thread without a word of extra
machinery. `nth`, `first` and `last` do not fit, and cannot: they answer with an
*element*, and what an element is depends on what it came out of — a Thread of
`a` holds an `a`, some text holds a Fire. That is a relation between two types
rather than a property of one, so it rides as a `Strand` constraint instead,
settled when the call is typed and defaulting to the Thread reading wherever the
container is not known.

Container types inherit a Talent from their contents: `Thread a` has `Eq` only
when `a` does, so `eq [1 2] [1 2]` is fine and `sort [Light Shadow]` is a type
error (`Spirit has no Ord Talent`).

Constraints show up in inferred types: `double n is add n n` reports
`double :: a -> a  where Reckon a`.

## 11.4 Taking a line apart

`contains` asks whether a run of text is in another. `mark` says *where* it
first is, `marks` says every place it is, and `allmarks` says the same counting
the ones that overlap:

```weave
[ air (contains "ab" "xxabxxab")
, air (mark "ab" "xxabxxab")
, air (marks "ab" "xxabxxab")
, air (marks "aa" "aaaa")
, air (allmarks "aa" "aaaa")
] through join " | "
```
```
Light | Held 2 | [2 6] | [0 2] | [0 1 2]
```

Positions are counted in **characters and not bytes**, so they can be handed
straight to `take` and `drop`, which slice the same way. `marks` steps past each
match and `allmarks` steps one character on, which is the whole difference
between them: `marks needle text | len` is how many of a run a text holds, and
`allmarks` is what a repeated run inside a longer one needs. An empty run marks
nothing in all three — they say where to *cut*, and there is nowhere to cut
nothing — where `contains "" text` is vacuously `Light`.

Most of Advent of Code wants the numbers and not the punctuation, and `earths`
answers that on its own: `"Game 11: 3 blue, 4 red" | earths` is `[11 3 4]`.
`waters` is the same sweep for the other Power, and a run of digits with no
point still counts, since this reads input rather than source:
`"x=1.5 y=-2" | waters` is `[1.5 -2.0]`. When the shape of the line *is* the
point, `delve` says it:

```weave
"Game 11: 3 blue, 4 red" through delve "Game {}: {}"
```
```weave
Held ["11" "3 blue, 4 red"]
```

`{}` keeps a run and everything else has to match exactly. A run stops at the
first place the text after it appears, and the shape has to account for the
whole line — a trailing `{}` is how you say "and the rest". A line that does
not have the shape you said is `Stilled` rather than a guess, which is what
makes `glean` the natural way to read a whole file:

```weave
["3-5" "not a range" "8-1"]
  through glean (delve "{}-{}" this)
  as (this through harvest earth through rescue [] through sum)
```
```weave
[8 9]
```

`delve` is the first thing to reach for, because a shape has nothing to escape
and nothing to learn. The one thing it cannot say is a literal `{}` in the
input, and the one thing it cannot do is find something *scattered through* a
line rather than laid out along it. That is what §11.5 is for.

### 11.5 Regular expressions

`like` asks whether a pattern matches anywhere, `snare` gives the first match
and `snares` gives every one:

```weave
line is "why mul(11,8) then mul(3,7)"

snares "mul\\((\\d+),(\\d+)\\)" line
  as ((a, b) gives mul (earth a else 0) (earth b else 0))
  through sum
```
```
109
```

**The capture groups decide what a match answers.** None or one gives the text
that matched; two or more give a `Twine` that wide, which is why the lambda
above can take one apart with `(a, b)`:

| groups | `snare` | `snares` |
|---|---|---|
| none | `Hold Air` — the whole match | `Thread Air` |
| one | `Hold Air` — that group | `Thread Air` |
| `n` ≥ 2 | `Hold (Air, …)`, `n` wide | `Thread (Air, …)` |

That is also why **the pattern has to be written out where it is used**. A
Twine's width is part of its type and the only place the width is written down
is the pattern, so the compiler reads it — and there is nothing to count in a
pattern that is only known once the program runs:

```weave-part
p is "(\\d+)"

snare p line  # refused: `snare` needs its pattern written out as text
```

Having read the pattern anyway, the compiler says what is wrong with it. A bad
pattern is a **compile error at the character it is on**, not something a run
discovers:

```weave-part
snare "a{3,1}" line  # refused: the counts are the wrong way round
```

This is the part that differs from every other language's regex, and it is the
reason the restriction is worth having: what reaches the runtime is a compiled
program rather than text, the machine there has no parser at all, and a regular
expression cannot fail while a program is running.

The dialect is the conventional one with everything that needs a second
implementation left out — **no flags, no backreferences, no lookaround**:

| | |
|---|---|
| `.` | any character but a newline |
| `[a-z]`, `[^a-z]` | a class, and its negation |
| `\d \w \s` | digits, word characters, whitespace — `\D \W \S` negate them |
| `*` `+` `?` | none or more, one or more, none or one |
| `{n}` `{n,}` `{n,m}` | counted, up to 1000 |
| `?` after any of those | the lazy form: as few as will do |
| `\|` | either side |
| `(…)` `(?:…)` | a group, capturing and not |
| `^` `$` | the start and the end of the **text**, not of a line |

It backtracks, which is what capture groups want, with a ceiling on how far —
so a pattern built to make it backtrack answers `Shadow` rather than hanging.
A pattern is a value once compiled, so a partly applied one closes over like
anything else: `lines Source | glean (snare "=(\\d+)")`.

## 12. Source & output

- `Source : Air` — the raw program input. Shape it with `lines`, `fires`,
  `words`, `pattern`, `earth`, `delve`. Input saved with Windows line endings
  reads as if it had not been: a `\r\n` is a line break, and no line or row
  ends in a stray `\r`.
- **Output** is every bare top-level expression, in the order it was written,
  rendered via `Show`: Earth/Water/Air print bare; `Thread` prints one element
  per line; a `Hold` prints as `Held x` or `Stilled`, so an answer that might
  not be there says so. `air x` forces a `Show` to `Air`. A Thread's elements
  are separated by newlines and the whole output ends with one.

  A chain bound to a name stays quiet; a chain left bare is an answer. So a
  file for one Advent of Code day is one binding for the input and two bare
  chains for the two parts, and both get printed:

  ```weave-part
  digits is [3 1 4 1 5]

  digits through sum

  digits through prod
  ```
  ```
  14
  60
  ```

- **`weave trace`** reports every definition as well, one tab-separated record
  per line — `LINE`, `NAME`, `VALUE` — which is what an editor shows as ghost
  text. A chain written one stage to a line reports what it holds at the end of
  *every* line it spans, so a pipeline reads as a sequence of shapes rather
  than a single answer. A file that does not compile still reports: the
  top-level items the mistake reached are left out and the rest is traced, at
  the lines they are on.

## 12.1 Primitive specialisation

Arithmetic and comparison verbs are polymorphic, so the runtime versions
dispatch on a value's tag. When inference has determined that a call's operands
are a primitive — Earth, Water, Fire or Spirit — the compiler emits the typed
operation instead, and the dispatch disappears. `eq` at Earth becomes an
integer comparison rather than a call into structural comparison.

This is invisible: the specialised and general forms compute the same answers,
and a definition whose type is still a variable keeps the general verb.

**Division rounds down and the remainder takes the sign of the divisor**, in
both forms — Python's rule rather than C's:

| | `div` | `mod` |
|---|---:|---:|
| `7 3` | 2 | 1 |
| `(neg 7) 3` | **-3** | **2** |
| `7 (neg 3)` | **-3** | **-2** |
| `(neg 7) (neg 3)` | 2 | -1 |

C rounds towards zero and gives the remainder the sign of the *dividend*, so
`mod` there answers a negative about a third of the time. Almost nothing anyone
writes `mod` for wants that: wrapping an index round a grid, walking a cycle,
hashing into a table all want a residue in `0 .. b-1`, and all get written
`mod (add i step) n` with no thought about whether `i` went below zero. Under
C's rule that is a bug that appears on some inputs and not others. What this
gives up is agreement with C and Go on negative operands; what it keeps is
`a = add (mul (div a b) b) (mod a b)`, which holds for every `b` but zero.

**Dividing an Earth by zero answers zero**, in both forms, and so does `mod`.
There was no free answer: stopping the program is a failure nothing can catch
and nothing can see coming, and a `Hold` is the honest type but taxes every
division in the language for a divisor that is almost never zero. So it is
named, the way Gleam names it — at the cost of the identity
`a = mul (div a b) b | add (mod a b)`, which stops holding at `b = 0`.

`divby` is the exception, because that rule would make it say something silly:
if "is the remainder zero" decided it, every number would be divisible by zero.
Divisibility has an answer of its own, and it is that nothing divides into zero
except zero. A `Water` follows IEEE — an infinity, or a NaN for `0.0 / 0.0`.
Those are values rather than failures: `inf` and `nan` write them, `isinf` and
`isnan` ask about them, and `isnan` has to exist because NaN is the one value
that is not equal to itself, so `eq` cannot ask. `sqrt` and `log` of a negative
answer NaN for the same reason.

With that, a checked Weave program has almost nothing left that can stop it
part-way, and each of what remains stops it with a message rather than a wrong
answer or silence:

- **An Earth too large for an `int64`.** `add`, `sub`, `mul`, `neg`, `abs`,
  `inc`, `dec`, `pow`, `sum` and `prod` are checked, and the program stops the
  way a compile error does: the file, line and column, the verb as it was
  written there — `sum` for a `sum`, not the `add` inside it — the line with a
  caret under it, and a hint pointing at `Heartstone`.
  `weave build -wrap` compiles C's wrapping instead.
- **A recursion deeper than the stack.** A program gets a 1 GB stack, reserved
  rather than taken, so a recursion that is not a tail call can go a million
  levels deep; one with no bottom stops with `ran out of stack` and exit status
  10. `WEAVE_STACK` sets another size.
- **`solve` on numbers too large for an Earth**, and running out of memory.

## 12.2 `rask`, `crust`, `domain` — handing a program to another language

Three verbs of one shape:

```
rask   :: Air -> Air -> Weaving Air Air
crust  :: Air -> Air -> Weaving Air Air
domain :: Air -> Air -> Weaving Air Air
```

The source and the input in, what the tool printed out. The input goes last, so
a chain reads `Source through rask src`. `Woven` is what it printed; `Gentled`
is why it could not.

**These are the one impure thing in the language, and the section exists to say
so.** Everywhere else, a call with the same arguments answers the same thing,
and the compiler leans on that. Here the answer is somebody else's program: it
may differ between two calls, it may depend on the machine, and the tool may not
be installed at all. A missing binary is a `Gentled` saying so rather than a
compile error — whether it is installed is not something a program can be
compiled against — and a tool that ran and failed hands back its own stderr.

What follows from impurity is not a special case, which is worth knowing before
reaching for one:

- **Two calls run the tool twice**, however alike they look. Nothing folds them
  together.
- **A top-level value holding one runs it once**, however many times it is read,
  because a top-level value is a memoised accessor (§6.1). That is not about
  these verbs; it is what a top-level value already is.
- **`remember` caches it** exactly as it caches anything else. Neither is
  forbidden: running an expensive solver once and keeping the answer is the
  reason to reach for either.

Nothing is shipped with Weave and nothing is looked for at build time. Each call
writes the program and the input into a temporary directory of its own and takes
it away afterwards, because all three tools read a *file* and dispatch on its
extension rather than taking source on standard input.

## 13.1 Tail calls

A definition that calls itself in tail position compiles to a jump, not a call:
its parameters become local variables and the body is wrapped in a loop, so
recursion costs what a loop costs and the C stack does not grow.

```weave
total 0 acc is acc
total n acc is total (sub n 1) (add acc n)

total 100_000_000 0
```

runs in about a third of a second and uses one stack frame. The arguments are
evaluated into temporaries before any parameter is rebound, since they normally
read the values they replace.

`pick` counts as tail position in both branches, because only the taken branch
runs, and so does the side `and`, `or` and `else` may skip (§10.3).

**Mutual** tail recursion gets the same guarantee. Definitions that tail-call
each other form a cycle in the tail-call graph, and each cycle compiles into
one function whose loop switches on which member is running:

```weave
iseven 0 is Light
iseven n is isodd (sub n 1)

isodd 0 is Shadow
isodd n is iseven (sub n 1)

iseven 50_000_000
```

runs in one frame. Every member keeps its own entry point, so an ordinary call
to one is exactly what it was — the alternative, a trampoline, would have taxed
every call in the program to pay for the few that needed it.

Two things are deliberately left out of a merged cycle. A `remember`ed
definition keeps its calls as calls, since a jump would step around the lookup;
and in-place grid updating is not attempted across a cycle, because proving a
grid is threaded without duplication would have to hold along every path
through every member rather than around one loop.

## 13. In-place mutation (FBIP) — why updates cost what Go costs

> **Implemented for a `Pattern`, `Web`, `Circle` or `Thread` threaded through a
> loop**, which is the case that matters. The general form — every container,
> decided by a reference count maintained everywhere — still needs a counting
> allocator, which the runtime does not have. What is not written through is
> copied, and what the compiler cannot prove dead is kept: see §13.4.

Everything is immutable *to you*. An update verb like `place sheet k v` returns "a
new grid," but the runtime checks `sheet`'s refcount:

- **Refcount 1** (last live reference — the old binding is dead after this call):
  mutate the buffer in place, hand back the same memory. **O(1).**
- **Shared** (something else still reads `sheet`): copy first, then mutate the
  copy. **O(n)**; the old grid stays valid for the other reader.

```weave-part
twice g k1 v1 k2 v2 is
  weave g2 is place g k1 v1  # g unused below -> in-place
  weave g3 is place g2 k2 v2  # g2 dead        -> in-place
  g3  # a chain of O(1) updates, as Go's g[k]=v is
```
Proving it takes two halves, because neither alone is enough.

**Dynamically**, that the collection did not arrive already shared. Everything
is born shared, since the caller usually still holds what it hands over, so the
first update in a loop copies and marks the copy owned and every later one
writes through. This half is what makes the static half safe: calling the
writing form on something shared is never wrong, it simply copies.

**Statically**, that nothing else can reach it. This is the part with rules, and
they are stated as what is *refused* rather than what is allowed:

- A mention is **read-only** unless the verb can keep the collection. Two things
  disqualify a verb, and only two. Nine hand back a *window* on the argument's
  own array — `take`, `drop`, `sever`, `strands`, `takewhile`, `dropwhile`,
  `chunk`, `windows`, `cells` — and three hand the argument itself straight back
  when the update had nowhere to go: `mend`, `twist`, `place`. Everything else in
  the prelude may read it, wherever in the argument list it sits.
- Beyond that, the **type** decides: the collection's own type constructor must
  not occur in the call's result type. That is what stops `copies 3 g`,
  `weld [g] xs` or `put w k g` from quietly keeping it, and it needs no list to
  maintain — a verb that hands the collection back inside something has that
  something's type say so. A result the checker cannot resolve to a concrete
  type counts as mentioning everything.
- **The program's own functions** are read on the same terms, unless they are
  `remember`ed: a memo table keeps its arguments for the rest of the program and
  no type can say that.
- **A second name is a second owner.** Binding it with `weave`, putting it in a
  Twine or a Thread, or capturing it in a lambda all give up, because each
  leaves a reference the analysis cannot follow. A lambda written out *as a
  direct argument to a verb* is the exception: the verb cannot keep it past the
  call, so a mention inside is a read like any other.
- **A chain of updates is one update.** `put (put w a 1) b 2` hands each result
  straight to the next and nothing else sees the links.
- **A sibling argument of the updating call may not read it.** The arguments of
  a tail call are evaluated in order into the loop's slots, so an update at one
  writes through *before* a later one is evaluated — and a later argument that
  reads would see a write that, in the language, has not happened. A read
  anywhere else in the body is fine, because everything else runs first.
- **Handing it straight back unchanged** into its own slot counts as threading
  it, not as duplicating it: the next turn holds exactly the reference this one
  did. That is what a loop with a branch that skips the update looks like, which
  is most loops.
- Some clause must **actually update** it. A loop that only reads gains nothing,
  and is left alone so that nothing is ever disowned that was never owned.

**`weave build -why` says when one of these rules refused.** The rules above are
the whole of it, and the difference between passing and failing them is a whole
buffer copied every turn — with nothing in the source to say which you got. So
the compiler will say, on request, which collection it had to copy, in which
definition, and the mention that lost it:

```text
board.weave:3:18: `step` copies `rows` on every turn instead of writing through it
 3 |   weave alias is rows
   |                  ^
 hint: `rows` is named here, where a second reference to it could outlive the call
```

One hint per rule: named outside tail position, captured by a lambda, named
twice in one call, and read in a sibling argument after the update beside it has
already written through. It is a **report and not a diagnostic** — it changes
nothing about the program, a loop that never updates its collection says nothing
(there was nothing to gain), and each mention is reported once however many
analyses lost it. `weave run -why` says the same thing. Where `weave build
-tally` answers *where the memory went*, this answers *why*.

**`inplace` before a definition makes it a demand.** A report waits to be asked
for; a simulation that has to run in place should not depend on someone
remembering to ask. Written before the name — `inplace play m cur next prev is
…` — it says that every collection the loop updates in its own tail call is to
be written through, and the program does not compile if one would be copied.
The error is the report's, at the same mention, with the same hint:

```text
ring.weave:1:69: `go` is marked `inplace`, but it copies `xs` on every turn
 hint: this argument reads `xs` after the update beside it has already written through, …
```

A parameter the loop only reads is not held to anything, and the generated code
is the code the unmarked loop gets: the marker changes nothing but whether a
copy is allowed. It marks a loop, so a definition that never calls itself in
tail position, or one that is also `remember`ed, is refused. Builds that turn
in-place updates off on purpose (`-no-in-place`) skip the check.

Two shapes carry an update: a **self-tail-recursive parameter**, and a **fold's
accumulator** — `braid` or `gentle`. `gentle` is `braid` that may stop and
threads its accumulator identically; its step answers `Woven acc` to carry on,
which is that fold's tail position, and `Gentled x` to stop, whose `x` is the
answer leaving the fold rather than the accumulator.

**A `gentle` reaches a fold's tail position through `rescue`.** A `braid`
answers its accumulator, so one nested inside another already *is* the tail
expression; a `gentle` answers a `Weaving`, which is the wrong shape for the
accumulator of the fold around it. `gentle step t xs | rescue d` is how one is
written, and `rescue` is looked through to the fold inside it.

The default is the whole of the condition, and it is not a tidiness rule.
`rescue` picks `d` exactly when the fold gave up, and by then writing through
has already changed the accumulator's storage — so

```weave-part
gentle step t xs through rescue t
```

must be refused, and is. It reads as "if this item fails, keep what we had",
which is how anyone would write it, and it would answer a `t` the language says
was never touched and the machine says was. A default that does not mention the
collection is safe, because the collection is dead the moment the default is
chosen.

A fold's accumulator may be the collection itself, or a **Twine of state with
the collection as one half** — `(board, position)` threaded through a walk,
which is how you carry two things. A Twine the step takes apart on entry and
rebuilds on exit has exactly one reference to each half, so the half that is a
collection is as single-threaded as a bare accumulator. The update has to sit in
that half's slot of the rebuilt Twine, and no other slot may mention it: the
slots are evaluated in order, so a later one would read a write that has not
happened.

The step may be **written out or named**. A definition of one clause, whose
parameters are patterns that cannot fail, which does not call itself and is not
`remember`ed, *is* a lambda under another name and is read back as one — so
lifting a step out to a name, which is what you do the moment it grows past a
line, costs nothing.

**`pick` counts as tail position in both branches here** as it does for tail
calls (§13.1), so the two spellings of one loop compile to the same program.
Without that they differed by three orders of magnitude with nothing in the
source to say which you had written.

**Ownership can cross a call.** A helper that updates a collection and hands it
back is written twice over: a body that keeps the ownership it was given, and
the name everyone else calls, which gives it back. A caller that was itself
holding the collection owned calls the first, so `search (fill board ks) …`
costs one copy rather than one per turn. The two forms are found by a fixpoint
over the call graph, started optimistically and cut back wherever a body turns
out to let its parameter escape.

A member of a *mutually* tail-recursive group consumes like any other, because
the members are one loop over one slot array: slot i is the same variable in
every member, and a jump between them rebinds it exactly as a self-call rebinds
a parameter. So it is the same proof, run once per member and required of all of
them.

**A consumed parameter may be taken apart**, so long as no clause binds a
*window* on the array the caller gave up. Only a rest pattern does that:
`f [x ..rest]` gives `rest` a Thread over that very array, and writing through
would move ground the returned window still stands on. `f []` binds nothing at
all and `f [a b]` binds elements copied out, and both consume — which matters
because refusing them cost a helper its consumption for having a base case,
which is how anyone writes one.

**And what no analysis will ever bless**, so that none of this reads as a
promise: a *backtracking* search uses the collection it was handed once per
**option**, not once. The old value has to survive for the next branch, so it is
genuinely not single-threaded and there is nothing here to find. What helps
there is not writing through but forgetting — a fused fold turn handing its
whole storage back at the end of it, which is in §5.1.

`Taveren` is not covered. Its `push` path-copies, but a leftist heap's spine is
short — 200,000 pushes cost 0.02 s and 36 MB — so it is not the cliff the
others were.

## 13.4 No collector, and what stands in for one

Weave has **no garbage collector and no reference counting**. This is worth
stating outright, because a language with `Hold` and immutable collections is
expected to have one, and because everything above about ownership is often the
shape a reference count takes.

What there is instead:

- **An arena.** Memory comes from the operating system in chunks and is
  bump-allocated inside them, with size-class free lists in front so that what a
  growing structure abandons is handed back to the next allocation of the same
  size. `WObj.rc` is one *bit* — shared or owned — not a count. A full count
  fits the same field if the allocator ever grows one.
- **Three compile-time analyses**, each of which emits a free where it can prove
  something dead. In-place update (§13) writes through instead of copying when
  nothing else can reach a collection. Escape analysis frees the Threads a
  function built that cannot outlive its return — the ones it gave a name to at
  the return, and the nameless buffer a chain builds for one call the moment
  that call returns. And a loop turn whose whole storage is dead when the turn
  ends hands the storage back at the end of it — fused folds and user-written
  tail loops both (§5.1).
- **Nothing at run time on its own account.** No scan, no pause, no count
  maintained on assignment. A program that allocates and keeps everything grows
  until it stops; a program whose allocation the analyses can see stays flat
  however long it runs.

The bargain this makes is deliberate. A collector would take back what none of
the three can see — the classic case is a value kept alive by an aliasing
pattern no local rule can rule out — at the cost of a runtime cost on every
program, including the ones for which the analyses are already exact. Advent of
Code programs are the ones for which they are exact. `weave build -tally` says
what a program is actually holding, and `-why` says which of the analyses gave
up and where.

## 14. D-particle aliases (optional prose glue)

Canonical is C (pipelines + `ward`). These desugar to canonical — pure sugar,
no new semantics — so easy code can read like prose.

| Particle | Desugars to | Example |
|---|---|---|
| `through f` | `\| f` | `Source through lines` |
| `as f` | `\| bend f` | `lines Source as earth` |
| `else d` | `\| otherwise d` | `cell g k else '.'` |
| `failing d` | `\| snag d` | `harvest earth lines failing 0` |

`through` is the pipe spelled as a word; the other three carry a verb of their
own. `as` feeds the **function**, so a hole in it makes a lambda — `xs as mul _
2` maps by `(x : mul x 2)`. `else` and `failing` feed a **value**, the one to
fall back on, so a hole in one has nothing there to claim it.

`sift` had a particle too, `where`, and gave it up: `where` is a clause guard
now (§9.1), and a name cannot mean two things. `| sift p` is how a pipeline
filters.

Which spelling a chain was written with is not a matter of meaning: a particle
desugars to its verb *by name*, so both forms resolve to the same thing even
where the name has been shadowed. `weave fmt` therefore chooses — the wordy
style prints `as f`, the terse style `| bend f`.

Particles sit at exactly the same precedence as `|` and associate left to
right, so they interleave freely: `xs | sift p as f | len`. A line opening
with one continues the line above, which is what lets a long chain be broken
one stage to a line.

The no-op glue words `of`, `at` and `from` were **cut**: a glue word that can
shadow a verb would silently rewrite working code, and readability glue is not
worth that.

## 15. Standard verbs (a sample; data-last)

The authoritative catalogue is `internal/prelude/prelude.go`, which the
compiler parses at start-up — the signatures there *are* these signatures, and
there are 294 of them. **[docs/verbs.md](docs/verbs.md) lists every one, with
its type and what it does**, generated from that same table by `make docs`; a
test fails if it falls out of date, so no verb can exist without appearing
there. `weave docs` serves the same vocabulary as a page with search over every
name, signature and description at once; `weave verbs [search]` prints it at
the terminal,
`weave repl` answers `:type name`, and the language server completes and
documents the lot.

What follows is the *shape* of the vocabulary rather than the whole of it: one
screen that shows how the pieces fit together, where the full reference is a
list. A test keeps every name below in step with the prelude.

```
# Sequence (Thread a)
bend    : (a -> b) -> Thread a -> Thread b            # map
sift    : (a -> Spirit) -> Thread a -> Thread a       # filter
braid   : (b -> a -> b) -> b -> Thread a -> b         # fold
seek    : (a -> Spirit) -> Thread a -> Hold a
span    : Earth -> Earth -> Thread Earth              # inclusive range
under   : Earth -> Thread Earth                       # 0 .. n-1: the places of n things
copies  : Earth -> a -> Thread a                      # n of the same value
flow    : (a -> a) -> a -> Thread a                   # endless: seed, f seed, ...
len     : a -> Earth                                  # any Bulk type
count   : (a -> Spirit) -> Thread a -> Earth
sum prod : Thread a -> a                              # needs Reckon a
sums prods : Thread a -> Thread a                     # the running totals
scan    : (b -> a -> b) -> b -> Thread a -> Thread b  # braid keeping every one
priors  : (b -> a -> b) -> b -> Thread a -> Thread b  # scan, keeping the seed too
settle  : (a -> a) -> a -> a                          # apply until nothing changes
gentle  : (b -> a -> Weaving b c) -> b -> Thread a -> Weaving b c  # braid that stops
take drop  : Earth -> Thread a -> Thread a
takewhile dropwhile : (a -> Spirit) -> Thread a -> Thread a
bond     : Thread a -> Thread b -> Thread (a, b)
meld : (a -> b -> c) -> Thread a -> Thread b -> Thread c
couples : Thread a -> Thread (a, a)                   # every two, each once
index   : Thread a -> Web a Earth                     # where each value sits
squeeze : Thread Earth -> Thread Earth                # a sparse axis made dense
sort    : Thread a -> Thread a                        # needs Ord a
nth     : Earth -> Thread a -> Hold a                 # by position
has     : a -> Thread a -> Spirit                     # membership; needs Eq a
high low : Thread a -> Hold a                         # the largest, the smallest
dupe    : Thread a -> Hold (Earth, Earth, a)          # the first repeat, and where

# Asking where rather than what. Both halves throughout: the first, and all.
idx  idxs    : a -> Thread a -> ...                   # Hold Earth, Thread Earth
seekidx siftidx : (a -> Spirit) -> Thread a -> ...    # the same, by test
highidx lowidx  : Thread a -> Hold Earth              # where high and low found it
glean   : (a -> Hold b) -> Thread a -> Thread b       # bend, keeping the Held
harvest : (a -> Hold b) -> Thread a -> Weaving (Thread b) a   # or say which failed
wheel   : Thread a -> Thread a                        # endless; bound it
all any : (a -> Spirit) -> Thread a -> Spirit

# Building and editing one. A Thread is a value: none of these changes the one
# you gave it.
thread  : (a, a) -> Thread a                          # a pair as a Thread
weld    : Thread a -> Thread a -> Thread a            # weld ys xs: xs then ys
mend    : Earth -> a -> Thread a -> Thread a          # replace one position
twist   : Earth -> (a -> a) -> Thread a -> Thread a   # mend, from the old value
sever   : Earth -> Thread a -> (Thread a, Thread a)   # cut in two
strands : (a -> b) -> Thread a -> Thread (Thread a)   # runs of adjacent equals
plait   : Thread a -> Thread a -> Thread a            # zip, flattened
cull    : (a -> Spirit) -> Thread a -> Thread a       # sift the other way round

# The same three verbs one level deeper, for a Thread of Threads. rask's
# equivalents descend to whatever depth the data has, which it can do because
# it is dynamically typed; here the type says how deep the data is, so these
# say exactly one level.
bendr : (a -> b) -> Thread (Thread a) -> Thread (Thread b)
siftr : (a -> Spirit) -> Thread (Thread a) -> Thread (Thread a)
bondr  : (a -> b -> c) -> Thread (Thread a) -> Thread (Thread b) -> Thread (Thread c)

# Text (Air)
lines : Air -> Thread Air
words : Air -> Thread Air
fires : Air -> Thread Fire
split : Air -> Air -> Thread Air                      # split sep text; "" is per character
earth : Air -> Hold Earth                             # also water, fire
base unbase : Earth -> ... -> ...                     # write and read any base 2..36
air   : a -> Air                                      # render anything, needs Show
scour : Air -> Air
earths waters : Air -> Thread Earth, Thread Water     # every number in some text
spans : Air -> Thread (Earth, Earth)                  # every `11-22` in some text
carve : Air -> Air -> Thread Air                      # carve seps text; words, named
delve : Air -> Air -> Hold (Thread Air)               # delve shape text
contains : Air -> Air -> Spirit                       # contains needle haystack
mark  : Air -> Air -> Hold Earth                      # where a run begins, in characters
marks : Air -> Air -> Thread Earth                    # every place it does, none overlapping
allmarks : Air -> Air -> Thread Earth                 # the same, counting the overlaps
like  : Air -> Air -> Spirit                          # does this regex match (11.5)
snare snares : Air -> Air -> ...                      # the first match, and all of them

# Grid (Pattern a)
pattern  : Air -> Pattern Fire
weft     : a -> Thread (Thread a) -> Pattern a        # a Pattern of anything
warp     : (Knot -> a) -> Earth -> Earth -> Pattern a # a Pattern from its knots
spin mirror : Pattern a -> Pattern a                    # a quarter turn, a mirror
cell     : Pattern a -> Knot -> Hold a
place      : Pattern a -> Knot -> a -> Pattern a
knots    : Pattern a -> Thread Knot
cells    : Pattern a -> Thread a
sited sites : Pattern a -> a -> ...                   # where a value is: the first, and all
cellwise : (a -> b) -> Pattern a -> Pattern b         # map, keeping the shape
nb4 nb8  : Pattern a -> Knot -> Thread a              # neighbouring cells
around4 around8 : Pattern a -> Knot -> Thread Knot    # neighbouring knots
tallies  : Pattern a -> Pattern a                     # the box above and left of each cell
tallied  : Pattern a -> Knot -> Knot -> a             # a box out of one, in one subtraction

# Ranges. A Twine, inclusive at both ends, which is how every input writes one.
overlaps    : (a, a) -> (a, a) -> Spirit              # needs Ord a
overlapping : (a, a) -> (a, a) -> Hold (a, a)         # the part they share
within      : (a, a) -> (a, a) -> Spirit              # does the first hold the second
spanning    : (a, a) -> (a, a) -> (a, a)              # the smallest round both
holding     : (a, a) -> a -> Spirit
width       : (Earth, Earth) -> Earth
mesh        : Thread (Earth, Earth) -> Thread (Earth, Earth)  # merged, in order

# Web / Circle / Taveren / graphs
get   : Web k v -> k -> Hold v
put   : Web k v -> k -> v -> Web k v
forget : Web k v -> k -> Web k v                      # and remove, for a Circle
freq  : Thread a -> Web a Earth                       # frequency count
push  : Taveren a -> a -> Taveren a
pop   : Taveren a -> Hold (a, Taveren a)

# A graph is a function from a place to the steps out of it — which fits an
# implicit graph, a Pattern or a state machine, as readily as one you built.
skim : (a -> Thread (Earth, a)) -> a -> Web a Earth      where Ord a
reach    : (a -> Thread a) -> a -> Circle a                  where Eq a
waygate    : (a -> Thread (Earth, a)) -> a -> (a -> Spirit) -> Hold (Thread a)
unsnarl : (a -> Thread a) -> Thread a -> Hold (Thread a)     where Eq a
clumps   : (a -> Thread a) -> Thread a -> Thread (Thread a)   where Eq a

# A Link answers the same question while the joining is still going on.
link    : Thread a -> Link a                                  where Eq a
bind    : Link a -> a -> a -> Link a                          where Eq a
bound   : Link a -> a -> a -> Spirit                          where Eq a
clumped : Link a -> Thread (Thread a)

# Hold / Weaving
otherwise : a -> Hold a -> a                           # `else d` as a particle
holds     : Hold a -> Spirit
woven     : Weaving a e -> Spirit                      # `holds`, for the other pair
rescue    : a -> Weaving a e -> a
snag      : e -> Weaving a e -> e                      # `failing d` as a particle

# Numbers / logic (no operators — these are the verbs)
add sub mul div      : a -> a -> a                     # needs Reckon
mod gcd lcm          : a -> a -> a                     # needs Whole
abs neg              : a -> a
min max              : a -> a -> a                     # needs Ord
eq neq               : a -> a -> Spirit                # needs Eq
lt lte gt gte        : a -> a -> Spirit                # needs Ord
even odd             : a -> Spirit                     # needs Whole
divby                : a -> a -> Spirit                # divby d n  ==  n mod d == 0
hearten              : Earth -> Heartstone             # room to grow without end
earthen              : Heartstone -> Hold Earth        # Stilled when it will not fit
heartstone           : Air -> Hold Heartstone          # any number of digits
heartdigits heartbits : Heartstone -> Thread Earth     # most significant first
sqrt cbrt            : a -> Water                      # needs Reckon
log log2 log10       : a -> Water                      # natural, bits, digits
pi e inf nan         : Water                           # the four constants
isinf isnan          : Water -> Spirit                 # `eq nan nan` is Shadow
and or               : Spirit -> Spirit -> Spirit
not                  : Spirit -> Spirit
```

Reading a value out of text is one verb per Power, named for the Power:
`earth :: Air -> Hold Earth`, and likewise `water` and `fire`. Each answers
`Stilled` when the text does not spell one, so a failed read is a value the
caller has to handle rather than an error. Going the other way is
`air :: a -> Air`, which needs `Show` and cannot fail. No verb in the language
takes a type as an argument.

Two argument conventions run side by side, and the difference is deliberate:
**sequence transforms are data-last** so they compose with the pipeline
(`xs | sift even`), while **keyed collections take the collection first** and
are called rather than piped (`get w k`, `cell g k`, `put w k v`). A grid or a
map is usually the fixed thing being consulted, not the thing flowing through.
`_` bridges the two when you want the second form in a chain: `w | get _ "a"`.

### Naming

A verb keeps a One-Power name when it has one — `bend`, `sift`, `braid`,
`flow`, `span`, `knot`, `circle`, `web`, `taveren`, and the `Hold`/`Weaving`
verbs. Everywhere else the name is the one
[rask](https://github.com/malleum/rask) uses, so the two languages read the
same: `len`, `prod`, `unwind`, `unravel`, `scour`, `idx`, `chunk`, `pivot`, `group`,
`freq`, `items`, `cell`, `nb4`, `nb8`, `r`, `c`, `join`, `insert`, `remove`.

**Every verb is lowercase.** No hyphen, no underscore, no capital: a verb is a
word, so `isdigit` and `isprime` are spelled the same way rather than one of
them carrying a capital in the middle. Constructors are what carry one — `Held`,
`Woven`, `Light` — which is what tells the two apart on sight.

Three of rask's names could not be taken. Weave has no operators, so `add`,
`sub` and the comparisons are arithmetic and cannot also be set insertion —
`insert` and `remove` carry rask's list-verb names for the Circle instead. And
`place` is the grid update, so building a Circle stays `circle`.

## 15.1 `remember` — memoisation

Manual, and deliberately so. A compiler can prove a Weave function is pure —
every function is — but purity is not the question. Whether a call repeats with
the same arguments depends on the call graph at run time, not on the source,
and a memo table is unbounded: it hashes every argument it ever sees and never
forgets one. Guessing wrong turns a fast function into a slow one that also
leaks.

So it is a marker on the definition:

```weave
remember fib 0 is 0
fib 1 is 1
fib n is add (fib (sub n 1)) (fib (sub n 2))
```

- It marks the **definition**, not one equation, so it goes once, on the first
  clause. Writing it on a later clause works and `weave fmt` moves it.
- Every argument must have the **Eq** Talent, since a remembered call is looked
  up by them. A function argument is therefore a compile error.
- A definition with **no arguments** is already computed once, the first time
  it is used, so the marker on one is an error rather than a no-op.
- The table is a `Web` from the arguments — a Twine of them, past the first —
  to the result, so it works on a `Knot`, a Twine, or a declared sum type with
  no further machinery. It is never pruned: that is the cost the marker asks
  you to accept.
- A remembered definition keeps its self-calls as calls rather than turning a
  tail call into a jump, since a jump would step around the lookup.

What the compiler does without being asked is the bounded version: constant
folding, and common subexpressions within one expression. Those need no table.

## 16. Worked example — AoC 2020 Day 1 (both parts)

```weave
# input: one Earth per line. part1: two entries summing to 2020, multiplied.
# part2: three entries summing to 2020, multiplied.

nums is Source through lines as earth as otherwise 0

part1 is
  weave pair is
    nums through seek (a gives nums through any (b gives eq 2_020 (add a b)))
  ward pair
    Held a  gives mul a (sub 2_020 a)
    Stilled gives 0

part2 is
  weave hit is combos 3 nums through seek (t gives eq 2_020 (sum t))
  ward hit
    Held t  gives prod t
    Stilled gives 0

[part1 part2] as air through join "\n"
```
