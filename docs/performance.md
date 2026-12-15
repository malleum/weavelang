# How fast is Weave?

Weave compiles to C and hands the result to `clang -O3`, so the interesting
question is not whether it beats an interpreter — it is whether a language with
no loops, no mutation and immutable collections can stay close to the same
program written in Go.

The short answer: on straight-line arithmetic, on Thread pipelines and now on
maps, Weave is as fast as Go and often faster. It holds two to three times the
memory, and one benchmark — Advent of Code 2024 day 22 — is still four times
slower. Both come back to what the runtime allocates and what it can prove is
dead, which is measured at the bottom.

## Method

Every benchmark is a pair of programs — one Weave, one Go — that read the same
input on stdin and print the same answer. The runner refuses to report a timing
for a pair that disagrees, so a fast wrong answer cannot slip in.

```
python3 bench/run.py            # everything
python3 bench/run.py -n 9 day11 # one benchmark, best of nine
```

- Weave is built with `weave build -opt -O3`, which is `clang -O3` underneath.
- Go is built with `go build`, no flags.
- Timing is wall clock, best of five, measured around `fork`/`exec` so process
  start-up is included in both.
- Memory is the child's own peak resident set, from `wait4`.
- Measured on an Intel Xeon at 2.10 GHz, 4 cores, 16 GB, Ubuntu 24.04,
  clang 18.1.3, Go 1.24.7.

Best-of-five rather than an average: the fastest run is the one least disturbed
by everything else on the machine, and it is the number that reproduces.

The Advent of Code inputs are **generated**, not real. Real inputs are per-user
and not redistributable, so `bench/gen.py` produces inputs of the same shape and
size as the 2024 puzzles — 1000 rows for day 1, a 55×55 height map for day 10,
2000 buyers for day 22. The answers differ from yours; the work does not.

## Raw benchmarks

| benchmark | weave | rss | go | rss | ratio |
|---|---|---|---|---|---|
| `fib 32` — naive recursion | 13.9 ms | 9 M | 16.3 ms | 9 M | **0.85×** |
| `chain` — map/filter/sum over 20 M | 35.1 ms | 9 M | 55.3 ms | 9 M | **0.64×** |
| `chainalloc` — the same, written with intermediate slices | 34.7 ms | 9 M | 875.3 ms | 683 M | **0.04×** |
| `loop` — 100 M tail-recursive steps | 117.7 ms | 9 M | 111.2 ms | 9 M | 1.06× |
| `collatz` — longest chain below 300 000 | 41.3 ms | 9 M | 81.3 ms | 9 M | **0.51×** |
| `mapbuild` — 2 M map insertions | 280.5 ms | 50 M | 547.6 ms | 45 M | **0.51×** |
| `text` — 16 MB, 3.2 M words | 255.1 ms | 241 M | 338.2 ms | 95 M | **0.75×** |

Ratios below 1.00 are Weave being faster. These are best of five on one
machine, so the ratios carry and the milliseconds do not — a slower box moves
both columns together.

`mapbuild` moved most since the last round: 0.92× and 98 M before, 0.51× and
50 M now, from two changes with nothing to do with maps — a `Held` of a heap
value stopped allocating, and the flat table packed its slots once its keys and
values were both unboxed. Nothing in this suite sorts, so none of it shows the
sort work below.

**`fib`** is 2.7 million calls with nothing to optimise, so it measures call
overhead and integer arithmetic and little else.

```weave
fib 0 is 0
fib 1 is 1
fib n is add (fib (sub n 1)) (fib (sub n 2))

n is Source through scour through earth else 0

fib n
```

Weave wins here because the C it emits is a plain recursive function over
`int64_t` with no interface dispatch and no stack-growth check, and clang
inlines one level of it. Go's goroutine stacks are cheap but not free.

**`chain` and `chainalloc`** are the same computation twice.

```weave
n is Source through scour through earth else 0

span 1 n as (x gives mod (mul x x) 1_000_003) through sift even through sum
```

Weave fuses that whole pipeline into one loop with no intermediate Thread, so
it costs what the hand-written Go loop costs — 27.8 ms against 25.4 ms, which
is as close as two compilers get on the same loop. `chainalloc` is the Go
program written the way the Weave program *reads*: build the range, map it,
filter it, sum it. That costs 655 ms and 683 MB. Fusion is the difference
between the two Go columns, and it is why Weave can afford to have no loops at
all.

The `mod` is not decoration. Without it the sum of squares up to twenty million
does not fit in an int64, and the first version of this benchmark overflowed —
both languages wrapped identically, so the harness compared two wrong answers
and agreed. The overflow check, which is on by default now, is what found it.
See below.

**`loop`** is a dead heat, within noise either way. A tail-recursive Weave
function compiles to a `for(;;)` with assignments, which is what the Go program
already was, so this measures nothing but the C compiler against the Go
compiler on identical code.

```weave
total 0 acc is acc
total n acc is total (sub n 1) (add acc (mod n 7))

total 100_000_000 0
```

**`collatz`** is branch-heavy integer work over 300 000 starting values.

**`text`** splits 16 MB into 3.2 million words and counts the long ones. Weave
is faster but holds 255 MB against Go's 103 MB, because Weave materialises the
word Thread and never frees it.

## Advent of Code 2024

| day | weave | rss | go | rss | ratio |
|---|---|---|---|---|---|
| 1 — historian hysteria | 2.4 ms | 9 M | 2.3 ms | 9 M | 1.04× |
| 2 — red-nosed reports | 3.4 ms | 9 M | 2.6 ms | 9 M | 1.32× |
| 10 — hoof it | 3.1 ms | 9 M | 2.5 ms | 9 M | 1.25× |
| 11 — plutonian pebbles | 31.8 ms | 20 M | 33.4 ms | 11 M | **0.95×** |
| 22 — monkey market | 539.5 ms | 387 M | 197.5 ms | 9 M | 2.73× |

Days 1, 2 and 10 finish in single-digit milliseconds in both languages, and at
that size the numbers are mostly process start-up and parsing. The 1.4× is real
but it is 1.4× of nothing; both are far below the threshold where anyone
notices. This is the honest shape of most Advent of Code days — the puzzle is
the hard part, not the runtime.

Days 11 and 22 are where the work is, and they are where Weave loses.

**Day 11** blinks a handful of stones 75 times. The stones never interact, so
the answer is a sum over each starting stone, and the same (stone, blinks)
question recurs constantly — which is what `remember` is for:

```weave
remember stones s 0 is 1
stones 0 n is stones 1 (sub n 1)
stones s n is
  weave d is digits s
  weave half is pow10 (div d 2)
  pick (even d)
    (add (stones (div s half) (sub n 1)) (stones (mod s half) (sub n 1)))
    (stones (mul s 2_024) (sub n 1))

digits n is pick (gt 9 n) (add 1 (digits (div n 10))) 1

pow10 0 is 1
pow10 k is mul 10 (pow10 (sub k 1))

start is Source through earths

[start as (stones this 25) through sum, start as (stones this 75) through sum]
  as air
  through join "\n"
```

Without `remember` this is 2^75 work; with it, it is about 130 000 distinct
subproblems. The Go program uses a `map[[2]int]int` for the same thing, and
Weave now uses something very close to it: a memo table is private to one
definition, is never copied and is never pruned, so it is a plain
open-addressed table probed straight from the argument array rather than a Web.
It used to be a Web, and the two-argument key was a Twine allocated on every
call — hit or miss — only to be hashed and thrown away. That was 402 ms and
527 MB; it is now 29 ms and 20 MB, which is a tie.

**Day 22** is the most expensive of the four: four million rounds of
shift/xor/mask for part 1, and four million map insertions for part 2. The
first half is a fair fight — the secret-number loop on its own runs in the same
time in both languages. The second half is not, and this is now the one
benchmark Weave loses badly.

It used to be far worse. This program is written as two nested folds, and until
the in-place analysis learned to look inside one it path-copied the whole map
on every step; the version measured here is the idiomatic one, and it is both
faster and lighter than the hand-unrolled tail recursion it replaced.

What was left, once the map was dealt with, turned out not to be `meld`
either. Counting every allocation the program made said where the time went:
**19.6 million blocks of 32 bytes, 597 MB of them**, against 24 000 large ones.
Those 32-byte blocks were *pairs* — a `WTwine` header and its two-element array
— and almost all were built only to be taken apart on the very next line:

```c
Value h67 = wp_zip(l65, l66);        // builds 2000 Twines
...
  Value b72 = w_twine_at(x71, 0);    // and immediately unpacks them
  Value b73 = w_twine_at(x71, 1);
```

Both halves of the program did it: `bond k v | braid (w (key, price) : …)` per
buyer, and `items o | braid (u (k, v) : …)` in the fold that merges them.
Deleting the first from the source took the program from 3.58 s to 1.27 s;
deleting the second took it to 1.83 s.

So the fusion machinery learned both. `bond a b` is a two-source producer and
`items w` walks the map's keys and values as parallel arrays, and where the
function that consumes an element destructures a two-element Twine, its halves
are bound straight from the sources — the pair never exists. Day 22 went from
1489 ms and 1522 MB to **1186 ms and 925 MB**, and the pair-building
disappeared from the generated C entirely.

`meld` was measured and left alone. Its three result arrays are each read
more than once — `d` is read as `drop 1 d`, `drop 2 d` and `drop 3 d` — so a
fused `meld` would still have to write them out. It removes one array of
nine and none of the pairs. That is what day 22's remaining gap is made of.

## Where the gap is

Every benchmark Weave used to lose was a benchmark that built a big map or set.
That is no longer true of the time — `mapbuild` and day 11 both now finish
ahead of Go — but it is still true of the memory, and one benchmark is still
badly behind.

What changed is that a map is no longer always a trie. `Web` and `Circle` are
persistent hash array mapped tries because the language promises immutability,
and the in-place analysis (SPEC §13) already proves, for the loops that matter,
that nothing else can see one. For an *owned* map whose keys are immediates —
`Earth`, `Knot`, `Fire`, `Spirit`, which is very nearly every key anyone
writes — the map is instead a flat open-addressed table: one array, no node per
entry, nothing to path-copy, one cache miss per lookup instead of four. It
turns back into a trie the moment it is used persistently, so nothing the trie
guaranteed is lost.

All the timings on this page come from one machine in one sitting, which is
what makes the ratios worth reading; the absolute milliseconds do not compare
with an earlier version of this document.

That caveat is stronger than it sounds. The same `loop` binary, byte-identical
generated C, measured 54.7 ms at one point in an afternoon and 82.3 ms at
another — and Go's moved by much less over the same span. A ratio within about
ten percent of parity should be read as a tie, and `loop` has landed on both
sides of it.

What remains is the allocator, and here the honest answer is that it is
partly fixed and partly not.

The arena still does not collect, and never will — tracing would cost every
program something to help the few that need it. What it does now is *reuse*.
The places that know a block is dead the instant it happens — a buffer that has
just outgrown its array, a trie node an owned insert has just replaced, a hash
table a grow has just rehashed out of — hand it back, and the next allocation
of that size takes it. The lists are exact-size rather than rounded, because a
loop that builds one Thread per turn asks for the same length every time.

That is worth having and it is not large: day 22 dropped 63 MB, `text` 14 MB,
and the rest is unchanged. It cannot be large, because the blocks it reclaims
are the ones a *growing* structure abandons, and most of what a Weave program
allocates is not that. Day 22's 1.5 GB is intermediate values that are live
right up until the call that made them returns — no local rule can see they are
dead, and the only thing that could is an escape analysis the compiler does not
have.

The values that are live right up until the call that made them returns, and
dead immediately afterwards, are the escape analysis's, described next.

### A `Held` of a Power is not a box

`cell g k | otherwise 0` and `get w k | otherwise 0` are most of how Advent of
Code reads a grid or a map, and both allocated a `Hold` in order to take it
apart on the next instruction. Measured, that was 16.3% of day 10 and 118 MB of
day 22.

There was room to fix it without growing anything. A `Value` is a four-byte tag
and an eight-byte payload, which is sixteen bytes with four of them padding.
Spend the padding:

```c
typedef struct {
  uint32_t tag;
  uint32_t aux;   // what a Hold has inside
  union { int64_t earth; double water; ... };
} Value;
```

A `Held` of one of the Powers is now that value where it stands, with its own
tag moved into `aux` and `W_HOLD` in `tag`. `Stilled` is a reserved `aux`. Only
a `Held` of something already on the heap — a Thread, some text, a Web — still
needs a `WHold`, and nothing outside the four functions that build and read a
Hold can tell the difference.

The interesting part was what it broke. `Stilled` used to be "the pointer field
is zero", and the pointer field is the same eight bytes as `earth` — so
**`Held 0` and `Stilled` had the same representation** under the old test, and
every `if (h.obj)` in the runtime was a latent bug waiting for someone to store
a zero in a map. There were seven of them: `otherwise`, `holds`, `glean`,
`harvest`, `heal`, the shortest-path walk-back, and `unsnarl`'s degree
count. All seven now ask `w_is_held`, and twenty cases pin them.

Day 22 gave back 117 MB — almost exactly the 118 MB the profile attributed to
`w_held` — and went from 3.1× Go to 2.7×. Day 10 went from 1.32× to 1.25×. The
instruction count moved less than the profile suggested, 5.4% rather than 16%,
because only the allocation goes away; the work of assembling the value stays,
inline and free of a call.

### A Thread of Earths costs eight bytes an element, not sixteen

A `Value` is a tag and a payload — sixteen bytes — and a Thread was an array of
them. But every element of a `Thread Earth` carries the *same* tag, so half of
what a parsed Advent of Code input costs is four bytes written over and over,
millions of times.

So a Thread has two layouts. The ordinary one is the array of Values it always
was, which is what a Thread of anything at all needs. The packed one drops the
tags and keeps the payloads alone, eight bytes each, with the tag they share
held once in the object header:

```c
typedef struct {
  WObj obj;
  size_t len;
  Value *elems;   // NULL when packed
  int64_t *raw;   // the shared-tag payloads, when packed
} WThread;
```

`elems == NULL` is what says which. The header pays nothing for the second
pointer — twenty-four bytes rounded up to the allocator's thirty-two left eight
going spare — and every read of one element goes through `thr_at`, which
branches on it. That branch is the whole cost, and it is the cheapest kind
there is: every read of a given Thread takes the same arm, so a loop over one
predicts perfectly after the first turn.

**Day 22: 636 ms to 532 ms, and 567 MB to 351 MB.**

What keeps it packed is which verbs narrow rather than rebuild. `take`, `drop`,
`sever`, `strands`, `chunk`, `windows`, `takewhile` and `dropwhile` all hand
back a *window* on their source's storage in whichever layout that source has,
so a packed Thread stays packed through them; unpacking to take a window would
undo the producer's work and cost half again as much as never packing at all.
The handful of verbs that want the whole array at once — a weld, a sort, a
rotate — ask `thr_boxed`, which unpacks in place, once per Thread rather than
once per call, and leaves it ordinary from then on.

Two things this cost, both written down rather than papered over. A window
points at storage it does not own, so unpacking can never free the payloads a
window might still be looking at — a deliberate leak, bounded by the number of
Threads that meet a bulk verb after being windowed. And the tail of a packed
Thread is freed rounded up to an even count, because payloads are eight bytes
while the allocator rounds frees to sixteen; without that, a free overran its
block by eight bytes and day 2 read its own header as data.

None of this is visible to a program. The two layouts compute the same answers,
and nothing outside `thr_at`, `thr_put` and `thr_boxed` knows there are two.

### The verbs that build a Thread keep it packed

The packed layout only pays while a Thread stays packed, and it used to stop at
the first verb that built a new one. `sort` was the worst of them: it asked for
the array of Values, which unpacks in place, and then sorted sixteen bytes an
element.

`sort` now sorts payloads. The merge and the radix pass are the same two
algorithms over `int64_t` instead of `Value`, which is half the memory traffic
and no tag to read:

| | before | after |
| :--- | ---: | ---: |
| `sort` of 5M Earths | 306.7 ms / 269.3 MB | **165.9 ms / 116.6 MB** |
| `sortby` of 3M | 328.6 ms / 208.3 MB | 309.9 ms / 185.3 MB |
| `unravel` to 2.5M | 105.2 ms / 165.6 MB | **58.6 ms / 82.5 MB** |
| `uniq` of 2M | 94.7 ms / 38.2 MB | 89.6 ms / 32.6 MB |

The other five — `sortby`, `unravel`, `uniq`, `plait`, `pivot` — build their
answer an element at a time, and whether those elements are all Earths is a
fact about the input rather than about the verb. So they share a buffer that
starts packed and widens the first time it is handed something else, the same
bargain the Web makes between its flat table and its trie.

The instructive part was a regression. Routing `sortby` through that buffer
made it **1.6× slower** than the array it used to allocate once: doubling from
eight is nineteen reallocations and nineteen copies for three million elements,
and `sortby` knows its answer is exactly as long as its argument. A verb that
knows its length has to say so — `unravel` works its total out from the inner
headers before reading a single element — and with that it is faster than
before rather than slower.

What did not move is day 22, still 553 ms and 352 MB. Its memory is not Threads
of Earths: a `Twine (Earth, Earth)` is a header and an array of two Values, 64
bytes where 16 would do, and that is what the 352 MB is. Same trick, different
header, and not done yet.

### A Twine keeps its elements, rather than pointing at them

A Twine was a header and a pointer to an array of Values: two allocations, and
64 bytes for a pair once the allocator has rounded the 24-byte header up to 32.
The elements now follow the header in the same block, and when they are all
Earths they are payloads rather than Values — the same trick the Thread plays,
against a different header. A pair is one allocation of 48 boxed, or 32 packed.

| | before | after |
| :--- | ---: | ---: |
| `pairs` of 1.5M | 111.2 ms / 171.9 MB | **74.3 ms / 126.0 MB** |
| `items` of 400k | 91.6 ms / 73.2 MB | **84.3 ms / 61.0 MB** |
| `sortby` over 800k pairs | 89.7 ms / 112.3 MB | **75.7 ms / 87.7 MB** |
| `bond` then a destructuring `braid`, 3M | 52.2 ms / 93.8 MB | 51.3 ms / 93.8 MB |

That last row is the one to read. `bond` into a `braid` that takes the pair
apart does not move at all, because the pair was never built: the loop keeps the
two halves in separate C variables and binds the pattern straight from them.
The Twines that cost anything are the ones a program actually keeps.

Day 22 went 582 ms to 543 ms and did not move on memory, which corrected
something written here earlier. Its 352 MB is not Twines: under
`weave build -tally` it is
125 MB of flat hash table, 61 MB of one Thread site, and four generated-code
sites of 30.5 MB apiece. Every Twine in its hot loop is fused away before it
exists.

### Three shapes the ownership proof could not see

The proof that a collection is threaded without duplication is wide, but it is
a proof, and it had holes. Three of them were closed, and none cost what
"a known gap" suggests:

| | before | after |
| :--- | ---: | ---: |
| a Web through two mutually recursive functions | 630 ms / 1102 MB | **8.8 ms / 10.1 MB** |
| a helper with a `[]` base case, consuming its Thread | 463 ms / 921 MB | **1.6 ms / 10.0 MB** |
| a Web through a fold that may stop early | 696 ms / 1096 MB | **10.3 ms / 10.0 MB** |

**A merged group.** Mutually tail-recursive definitions compile to one loop over
one slot array, and in-place updating was not attempted across it — the reason
given was that a proof would have to hold "for every path through every member,
not one loop". It does have to, and that is the whole of it. The members *are*
one loop: slot i is the same C variable in every member, and a jump between them
rebinds it exactly as a self-call rebinds a parameter. So it is the same proof,
run once per member and required of all of them.

One thing had to change underneath, and it was a wrong answer rather than a slow
one. A group passed `slots[1]` as its parameter, which is not a C identifier, so
the binder copied it into an anonymous local — and the ownership bookkeeping,
which works by name, could not recognise it. The escape then left without its
`w_disown`: a Web handed back to a caller who keeps it, still marked writable.
Each member now reads its slots into named locals first.

**A consumed parameter that is pattern-matched.** The rule was that it had to be
a plain name in every clause, and that is narrower than the hazard. What must
not happen is a clause handing back a *window* on the array the caller has given
up — which only a rest pattern does. `f []` binds nothing at all, and `f [a b]`
binds two elements, which are values copied out of the array rather than views
onto it. Refusing those cost a helper its consumption for having a base case,
which is how anyone writes one.

**A fold that may stop early.** `gentle` is `braid` that can give up, and it
threads its accumulator identically — its step answers `Woven acc` to carry on,
which is that fold's tail position. Accepting it beside `braid` is one line, and
on its own it buys nothing, because a `gentle` can hardly be written where the
proof would look. A `braid` answers its accumulator, so one nested inside
another already *is* the tail expression; a `gentle` answers a `Weaving`, which
is the wrong shape for the accumulator of the fold around it. The only way one
gets there is `rescue`, and the proof has to look through it:

```weave-part
braid (w o : gentle (u k : Woven (put u (add (mul o 1000) k) o)) w inner
              | rescue (web []))
  (web []) outer
```

The default is the whole of the condition, and it is not a tidiness rule.
`rescue` picks the default exactly when the fold gave up, and by then writing
through has already changed the accumulator's storage — so `gentle step t xs |
rescue t` would answer a `t` the language says was never touched and the machine
says was. That is the natural spelling of "if this item fails, keep what we had",
and it is exactly the shape that must keep copying.

The refusal is spelled at runtime rather than by declining to emit the write.
The accumulator is handed to `w_disown` before the `rescue`, so the owned form
finds it shared and copies on the first write; every later write goes into that
copy, and the collection the default names is never touched. Which is worth
knowing when reading the generated C: `wp_put_owned` appears either way, and the
disown is what says which of the two you have.

### A chain of updates is one update, and that retired a known trap

An external benchmark of Advent of Code 2017 recorded a Weave finding worth
re-checking: that a swap loop is the wrong shape in this language. Knot Hash
written the obvious way —

```weave-part
swaps (mend a vb ring through mend b va) pos l (add k 1)
```

— was reported at 338 ms against 26 ms for the same algorithm written as a
whole-sequence move (`turn`, then `weld` of a reversed `take`, then `turn`
back), on the grounds that "the first mend's result is still live when the
second runs, so neither can be done in place".

It is no longer true, and the advice has inverted. Both shapes, 640 rounds so
that process startup is not the measurement, against the same algorithm in Go:

| | time | peak | vs Go |
| :--- | ---: | ---: | ---: |
| the swap loop | **12.9 ms** | **10.1 MB** | 4.96× |
| the whole-sequence move | 76.3 ms | 183.6 MB | 29.3× |
| Go | 2.6 ms | 10.1 MB | 1.00× |

All three print the same hash. The swap loop is now **5.9× faster than the
rewrite that was recommended to replace it**, and holds its memory flat where
the rewrite takes 183 MB — `turn`, `weld` and `unwind` build a fresh 256-element
Thread per swap, and that is the garbage the move shape trades for.

What changed is the chain rule in the ownership analysis: `mend b va (mend a vb
ring)` is a *chain*, and a chain is as single-threaded as one update, because
each link hands its result straight to the next and nothing else sees it. The
generated code is `wp_mend_owned(b, va, wp_mend_owned(a, vb, ring))` — both
write through, and `thr_put` keeps the Thread packed while they do.

The rest of that benchmark's Weave column reads the same as it did. Day 15 is
forty million laps of multiply-modulo and nothing else, measured here at 1.10×
Go against the 1.11× reported — there is no memory traffic, so there is no gap,
which was the benchmark's own conclusion.

### The boxing was already gone, and the fold's flag was not

Every value is a 16-byte tagged union, and the plan of record was to unbox it —
monomorphise every polymorphic function, change the calling convention, give the
collections typed storage. It was written down as worth 1.6× on recursive
arithmetic and 2.3× on a fused loop, and it was the last thing on the list.

Reading the assembly first turned out to matter. Here is the whole inner loop of
`span 1 n | bend (x : mod (mul x x) 1000003) | sift even | sum`, as clang
compiles what Weave emits:

```
.LBB0_10:
	movq	%r8, %rdi
	imulq	%r8, %rdi
	movq	%rdi, %rax
	mulq	%r10
	shrq	$19, %rdx
	imulq	$1000003, %rdx, %rax
	subq	%rax, %rdi
	testb	$1, %dil
	jne	.LBB0_12
# %bb.11:
	testb	$1, %bl                 <-- the fold's `started` flag
	movzbl	%bl, %ebx
	cmovel	%r11d, %ebx
	cmoveq	%r9, %rsi
	addq	%rdi, %rsi
```

There is not a tag in it. The `Value` struct never reaches memory: the typed
helpers are `static inline`, clang sees through all of them, and everything
lives in registers. **The unboxing that mattered for speed was already
happening**, done by the C compiler for free, and had been all along.

What was actually costing `chain` its gap to Go is the four instructions in the
middle: a test and two conditional moves for a flag saying whether the fold had
seen its first element yet. `sum` is `Reckon a`, so the loop could not start the
accumulator at zero — it might be summing Waters — and waited to be told.

But the fused loop usually knows: `p.elem` already records the element type,
which is what picks `w_add_e` over the tag-dispatching `wp_add`. When that type
is Earth the identity is known too, so the fold starts there and adds
unconditionally. Only Earth: `sum` of an *empty* Thread answers an Earth `0`
whatever the element type, so starting a Water fold at `0.0` would disagree with
the unfused verb, and the differential tests would be right to say so.

The flag goes, and clang then turns the filter branchless as well:

```
.LBB0_14:
	movq	%rdi, %r8
	imulq	%rdi, %r8
	...
	testb	$1, %r8b
	je	.LBB0_16
	xorl	%r8d, %r8d              <-- odd: add zero instead of branching
.LBB0_16:
	addq	%r8, %rsi
```

`chain` went from 1.09× to 0.98×, and with it the last raw benchmark Weave was
losing. Measured on an idle machine, best of 21: Weave is 54.7 ms on `loop`
against Go's 65.0, and steady to within a millisecond across runs where Go
varies by fifteen.

Boxing has not stopped mattering — it has moved. A `Thread Earth` still stores
sixteen bytes per `int64`, and a `Web Earth Earth` stores thirty-two per entry.
That is what the two-to-three times memory is, and on day 22 it is why
`flat_put` and `map_lookup` are 29% of the run: half the bytes they touch are
tags. Fixing *that* is monomorphised container storage, which is a real project
with a memory payoff rather than an instruction-count one — and now that the
loops are settled, it is the only unboxing left worth costing out.

### `meld` is a producer, not a call

A chain fuses into one loop until it reaches a stage that needs two Threads at
once, and `meld` is that stage. It was left alone once already, on the
grounds that fusing it would save no allocation — its result arrays are read
more than once, so the loop has to write them out either way. That was true and
it was the wrong question. What `meld` costs is not the array, it is the
closure and the call: a function value built before the loop and reached
through `w_call` once per element.

So it is now a producer, like `bond` with the combining done on the spot, and its
function is planned exactly like a stage's — which means a lambda is inlined
into the loop body and specialised against its inferred types:

```weave
p is [3 1 4 1 5 9 2 6]

meld (sub that this) p (drop 1 p)
```

```c
for (size_t i = 0; i < n; i++) {
  Value l = w_thread_at(p, i);
  Value r = w_thread_at(shifted, i);
  o[k++] = w_sub_e(r, l);        // no closure, no call, typed subtraction
}
```

Two smaller things came out of the same profile. The prelude's own `call1` and
`call2` went through `w_call` rather than the inline fast paths beside it, so
every higher-order verb in the runtime paid a function call in front of the
closure dispatch — two lines, and 6% of day 22. And `w_thread_len` and
`w_thread_at` were out-of-line functions wrapping a single dereference, which a
fused loop calls once or twice per element; inlining them was another 12%.

Whole-program instructions fell from 510M to 416M, and the day from 3.3× Go to
3.0×. That last figure is the honest one: the instruction count fell by 18% and
the wall clock by 7%, because what is left is memory-bound rather than
instruction-bound.

### A map is read back without a comparison sort

`keys`, `vals` and `items` hand a map's entries back in ascending key order.
That is what makes the flat table and the trie indistinguishable from inside the
language, and what makes a program's output depend on what it put in rather than
on how the runtime stored it. It is a good guarantee, and for a while it was a
quarter of day 22's running time.

Two things fixed that. Nothing that moves is bigger than it has to be: the sort
orders *ranks* — a key's ordering value and where its entry sits, sixteen bytes,
four to a cache line — and the entries themselves never move at all. For a flat
map they are not even copied; the ranks carry slot numbers and the table is read
where it lies.

And it is a radix sort over only the bytes that actually differ:

```c
uint64_t varying = ones ^ zeros;   // a bit is set where the keys disagree
```

Keys agree on their high bits far more often than not. Every Earth key a program
builds is small and positive, so five of its eight bytes are the same in all of
them, and those passes are skipped — day 22's keys take three passes over the
array rather than eleven comparisons per element.

```
before                     after
24.3%  cells_sort           7.6%  ranks_sort
 2.2%  web_cells            3.5%  web_entries_of
```

Whole-program instruction count fell 26%, and the day went from 4.4× Go to 3.3×.
A key that is not an immediate — text, a Twine, a declared type — has no
one-word ordering and keeps the comparison sort, which is one more reason to key
a map on Earths or Knots.

### A function hands back the Threads it built

The free lists can only take back what the *runtime* knows is dead. The larger
case is a function that builds half a dozen intermediate Threads, uses them, and
returns something with nothing to do with any of them — day 22 doing that two
thousand times over was 694 MB of Thread arrays nobody ever asked for again.

The answer comes mostly from the types. If a function's result cannot *contain*
a Thread — `Web Earth Earth` cannot, a type variable might, a function might have
captured one — then no Thread the function built can be reached through what it
returns. Weave has no assignment and no mutable globals, so being returned is
the only way a value outlives its call.

The one exception is a `remember`ed function, whose table keeps its arguments
for the rest of the program. That is why a local handed to a *user* function is
left alone, while one handed to a prelude verb is not: a verb cannot outlive the
call, so whatever it does with the Thread, the result is still something this
function either drops or returns — and the return has already been ruled out.

So a `weave` binding is released just before the return when it is a Thread, was
bound to a verb that allocates a fresh array, and is only ever passed to prelude
verbs. The slicing verbs are deliberately not on that list: `drop 1 xs` shares
`xs`'s storage, so freeing one would free the other.

```weave
offers s is
  weave p is flow (n gives mod (mul n 7) 101) s through take 20 as (mod this 10)
  weave d is meld (sub that this) p (drop 1 p)
  weave k is unwind d
  bond k p through braid (w (key, price) gives put w key price) (web [])

offers 3 through items through len
```

The three Threads are `Thread Earth`; the result is `Web Earth Earth`, which
cannot hold a Thread; so all three go back:

```c
  Value z29 = r25;             // the Web the fold built
  w_thread_release(l14);       // p
  w_thread_release(l18);       // d
  w_thread_release(l19);       // k
  return z29;
```

Three smaller things came out of the same measurement. A buffer that doubled
hands back the slack as it seals, so a `sift` that thinned a million elements to
ten does not keep the million. A fused loop over `items` frees the two arrays
`w_web_entries` gave it. And a fold into a map whose length is known reserves it
up front instead of rehashing its way up from sixteen, which was costing as much
again as the inserts themselves.

Day 22: 1186 ms and 925 MB to 827 ms and 505 MB. `weave build -no-release` turns
the whole thing off, and the differential tests compile every program both ways.

### A pair that is taken apart is never built

`bond a b` and `items w` are producers the fused loop generates rather than
values it builds. Where the function consuming an element destructures a
two-element Twine, its halves are bound straight from the two sources:

```weave
ks is [1 2 3]

ps is [10 20 30]

bond ks ps through braid (w (key, price) gives put w key price) (web [])
```

```c
for (size_t i = 0; i < n; i++) {
  Value l = w_thread_at(ks, i);       // no Twine, no Thread of Twines
  Value r = w_thread_at(ps, i);
  acc = w_web_put_owned(acc, l, r);
}
```

`items` gets a runtime call of its own, `w_web_entries`, which hands back the
keys and the values as two parallel arrays in the order `items` would have
given. It reads the map into fresh arrays before the loop starts, so a fold
that writes back into the same map it is walking is still safe.

If anything in the chain wants the pair whole — a `first`, a collected result,
a function that does not take it apart — the loop builds one at the top of the
body and everything proceeds as before. Deciding that before the loop rather
than per element is what keeps the fast path free of tests.

### Folds update in place too

The in-place analysis used to recognise only a collection threaded through a
**tail recursion**. The same loop written as a `braid` path-copied, because the
accumulator lived inside the runtime's fold where the compiler could not see
it — so the idiomatic spelling was the slow one, which is the wrong way round.

It sees it now. A chain ending in a fold is fused whatever it is over, so the
accumulator is an ordinary C variable and the same proof applies: the body may
read it, and must otherwise only update it and hand the result back. A fold
*over* the accumulator counts as an update too, which is what makes two nested
folds writing to one map cost one copy rather than one per turn. Both folds
count — `braid`, and `gentle` reached through a `rescue` whose default is not
the collection, which is the section above.

```weave
ks is span 1 2_000_000 as (k gives mod (mul k 2_654_435_761) 1_000_003)

ks through braid (put this that 1) (web []) through len
```
```
1000003
```

| | before | after |
|---|---|---|
| that fold, 2 M inserts | 13.8 s, 9052 M | 0.42 s, 99 M |
| AoC 2024 day 22 | 6.2 s, 4198 M | 1.8 s, 1647 M |

The proof is deliberately narrow, and `weave build -no-in-place` turns it off —
the differential suite compiles every program both ways and requires the same
answer. Bind the accumulator to another name, capture it in a lambda, take its
`keys`, or return something that is not the update, and it copies.

### A `gentle` loop builds nothing per turn

`gentle` is Weave's loop, and it used to allocate four objects a turn: the
`Weaving` its step answers with, and — when the accumulator is a Twine of state,
which is how a walk carries two things — the Twine as well. Both were built and
taken straight back apart by the very next lines of the loop, and nothing else
ever saw either.

Neither is built now. The step is compiled in *statement* position, so `Woven x`
assigns the accumulator and `Gentled y` assigns the answer and sets a flag; the
state Twine is carried one component to a variable. Both are put together once
when the loop ends, because `gentle` answers with a Weaving and `failing` reads
which case it was.

| the trampoline walk of AoC 2017 day 5 | before | after |
|---|---|---|
| time | 5.5 s | 0.46 s |
| peak heap | 2.9 GB | 51.7 KB |
| allocations | 112 M | 9 |

A step ending in a `ward` is not split, and neither is one handing on a Twine it
did not write out on the spot; both compile exactly as they did.

### A regular expression is compiled before the program runs

The pattern is parsed by the compiler, so what reaches the runtime is a program
rather than text and the machine there has no parser. That is a correctness
decision — a regex cannot fail at runtime here — but it is a speed one too:
nothing is parsed per call, and a partly applied `snare "…"` closes over a
static array rather than re-reading a string per element.

Against Python's `re` on 3.5 MB of text holding 200,000 matches, summing
`mul(a,b)`:

| | time | memory |
| :--- | ---: | ---: |
| Weave, `snares` into a destructuring `bend` | **72.7 ms** | 40.3 MB |
| Python, `re.findall` into a generator | 111.2 ms | — |

Both print the same total. The machine backtracks, which is what capture groups
want and what makes a pattern built to defeat it slow — there is a ceiling on
how far it will go, so such a pattern answers rather than hanging.

### A search forgets the branches it abandons

In-place updating cannot help a *backtracking* search, and it is worth being
plain about why: a backtrack uses the collection it was handed once per
**option**, not once. The old value has to survive for the next branch, so it is
genuinely not single-threaded and no analysis will ever say otherwise. AoC 2025
day 10 spent 70% of its memory on `mend` copying a row per node of the search,
and held all 296 MB of it at exit.

So instead of freeing those one at a time, a turn of a fused fold forgets them
all at once. The arena is a bump pointer: the loop marks where it has got to,
lets the turn allocate whatever it likes, and puts the pointer back.

| AoC 2025 day 10 | before | after |
|---|---|---|
| time | 893 ms | 98 ms |
| taken from the OS | 297 MB | 7 MB |

The condition is that nothing allocated during a turn may be reachable after it,
and four things have to hold for that — the accumulator is an unboxed Power (a
`braid` seed, or what `sum`, `count`, `len`, `any`, `all` or `none` keeps), the
producer's elements are older than the mark or made fresh each turn, no stage
holds state across turns, and nothing reachable
stores into a global (a `remember` table rules the loop out; a top-level value is
forced before the region opens). Anything that cannot be shown to satisfy all
four compiles as it did, and `weave build -no-regions` turns it off.

One thing to know when reading a profile: **`weave build -tally` does not hear
about a release.** It records every allocation against its site, so a program
using regions reports its cumulative allocation as live at exit while the arena
line beside it correctly reports what was taken from the operating system. Day
10 says 296.6 MB and 7.0 MB on the same screen; the second is the true one.

### A shortest-path search keeps what it settles, and nothing else

`waygate`, `foretell`, `skim`, `reach` and `clumps` are loops in the runtime
rather than folds the compiler fuses, so the region above never reached them.
2023 day 17 — Dijkstra over states of position, heading and run length — took
20 to 26 seconds and 1.57 GB, against Python's 3.4 s with `heapq`.

Three things were wrong, and the third was most of it. The frontier was a
sorted structure where a binary heap of plain entries does; each state was
hashed again at every lookup of the table it keys; and every `step` call's
allocations — the Thread of roads, the Twines inside it, the states it made —
lived until the program ended, though all but the states that win a place in
the table are garbage the moment the call returns. Now the frontier is an array
heap, a state's hash is computed once and carried with it, and each `step` call
runs in a region of its own that keeps only the states the search settles: they
are moved out, and the rest is released at once.

| 2023 day 17 | before | after |
|---|---|---|
| time | 20–26 s | 6.2 s |
| taken from the OS | 1.57 GB | 410 MB |

The region is used when the step function's result can be seen through and the
state's type can be moved — which is the shape of every search in the battery
in `aoc/battery`. Anything else runs as before, and `-no-regions` turns it off.
Python is still ahead on this one; it is a dictionary-heavy problem, and a
dictionary is the thing CPython is best at.

### A pass over the slowest Advent of Code programs

Everything above was found a benchmark at a time. This pass went the other way
round: every program in `aoc/` was timed at its real input, the slowest were
profiled, and each was followed down to whatever it was actually spending its
time on. 115 inputs took 21 seconds between them before it and under 8 after.

| program | before | after | what it was |
|---|---|---|---|
| 2024 day 6 part 2 — guard loops, a set of (position, heading) | 10.6 s, 2.3 GB | 1.9 s, 8 MB | the set was copied on every insert: a binding that hands a collection on (`weave seen2 is insert seen k`) now writes through |
| 2023 day 17 part 2 — Dijkstra with `foretell` | 5.4 s | 0.75 s | 46% of the run was one `memset`, clearing a table the search only ever grew |
| 2015 day 11 — the next password | 2.1 s | 0.92 s | a list of literals rebuilt on every call; `fires "iol"` decoded for every character it was asked about |
| 2015 day 4 — md5 mining | 1.9 s | 1.1 s | a number printed through `snprintf`; the md5 rounds as a loop over a table |
| 2020 day 23 — ten million `mend`s | 1.09 s | 0.47 s | four calls a turn where the types were known: `nth … else 0` now builds no `Hold` |
| 2025 day 12 — a packing search over bitmasks | 0.65 s | 0.46 s | `band`, `bor`, `shl`, `shr` were calls |
| 2023 day 14 part 2 — tilting a platform | 0.62 s | 0.41 s | a call per element pushed onto a Thread being built |
| 2022 day 11 part 2 — the monkeys | 0.34 s | 0.18 s | `weld` copying the list it added to |

The same pass found the memory bugs listed in `TODO.md` under "Done", every one
of which could give a wrong answer with nothing reported. That is the more
important half: a profile is a very good way to read the code the hot loops
actually run.

### A set of pairs is a set of numbers

`(position, heading)` is the commonest state in Advent of Code, and a set of
them was the one hot set the flat table could not hold, so it went through the
trie: a hash and a path copy for every state a walk visited. A Twine of two or
three immediates is a handful of small numbers, and up to four of them fit in
one word — 32 bits each for two, 21 for three, 16 for four, which covers any
grid a puzzle draws. The parts go in highest first, each offset so its smallest
value is all zeros, so the word's unsigned order is the Twine's own order and a
set of them still lists in ascending order with a one-word sort. A Twine with a
part too large for its field sends the map to the trie, as any key the flat
table cannot hold always has.

| 2024 day 6 part 2 | before | after |
|---|---|---|
| time | 1.55 s | 0.98 s |

The first version of it was slower than the trie, for a reason worth keeping:
working the word out was 61% of the run, because lookup, insert and the check
that a key fits each derived it again. Deriving it once per operation, in one
pass over the Twine, is what made it a win.

It also found that a flat table's arrays had never been given back. They were
malloc'd, on the measured grounds that malloc reuses a doubling table's old
arrays better than the arena's exact-size lists, and nothing freed one when its
map died — so a loop that built a fresh map every turn kept every table: 190 MB
for 3,000 turns of a 2,000-entry map that end holding nothing. They come from
the arena now, and a region's release takes them back with the turn. That loop
is 6 MB.

### A recursive call that answers a number hands back what it built

A backtracking search tries an option by calling itself, and everything the
option built is garbage the moment the call returns. A fold has a region for
that; a search written as functions that call each other did not, and kept a
board for every node it ever visited. Now a call back into the caller's own
recursion that answers a Power — a count, a cost, whether a solution exists —
runs between a mark and a release, as long as nothing it reaches can store
into a global. Arguments are worked out before the mark, and top-level values
it reaches are built first.

| N-queens on twelve, two functions calling each other | before | after |
|---|---|---|
| taken from the OS | 107 MB | 6 MB |

The first version was 30% slower on 2025 day 12, whose search allocates
nothing at all: a mark and a release on tens of millions of calls with nothing
to give back. So a definition that provably allocates nothing — arithmetic,
comparisons, reads, a fused `any` or `count` with an inlined test, and calls to
others like it — gets no region, and day 12 is where it was.

The same answer takes the region off a *loop* whose turns build nothing. Every
self-tail-recursive loop over numbers used to mark and release per turn with
nothing in between: the `loop` benchmark, a hundred million turns of `add` and
`mod`, went from 132 ms to 94 ms. The top-level values such a loop reaches are
still built before it starts, as they were: one may read the input, and when
that happens is something a program can see.

### A verb handed to an inlined definition is called, not built

2022 day 11 throws every item with `twist to (twist items (weld [fresh])) acc`.
The field update `twist items` is inlined, and its `change` parameter was bound
to `weld [fresh]` as a closure — built once per item and called through
`w_apply`, an eighth of the program. Now a parameter bound to a verb short of
its last arguments is replaced by the verb where the body applies it, so the
call is `wp_weld` directly, with `[fresh]` worked out once. A body that would
need a local binding rebuilt to do that keeps the closure. With `contains`
finding the needle's first byte by `memchr` rather than comparing at every
position, the program went from 703 to 483 million instructions.

### Adding to the end of a list does not copy the list

`weld [x] acc` is how a loop collects its answers, and `weld` copied `acc` to
do it — so collecting twenty thousand things copied two hundred million
elements, and a fold that did it, having no region to hand the copies back to,
kept every one:

| | before | after |
|---|---|---|
| `under 40000 \| braid (acc i : weld [i] acc) []` | 7.4 s, 12 GB | 0.01 s, 6 MB |
| a scoreboard grown to two million digits, one or two a turn (2018 day 14) | over ten minutes | 0.53 s |

The copy a `weld` makes is now given room to spare when a little was added to a
lot, and a `weld` onto a Thread that reaches exactly as far as its storage has
been written — the tip — puts the new elements after the old ones and answers
with a new header over the same storage. The Thread it was handed is untouched:
it names the elements it named, and nothing below the high-water mark is ever
written again, so two lists can share storage without either seeing the other.
That is why it needed no ownership proof, and why it works wherever `weld` is
written — a fold, a loop, a helper — rather than only where the compiler can
follow the list.

Two things had to learn about it. Storage shared this way belongs to no one
Thread, so none of them hands it back; and storage older than a region can now
hold an element built inside it, so a Thread over such storage has its elements
read through when it is copied out of a region, however old the storage is.

Adding to text works the same way, with the same room in front of its bytes:
a forty-thousand-character string built a character at a time went from 1.5 s
and 771 MB to under 10 ms and 6 MB. Putting on the *front* (`weld acc [x]`)
still copies; `TODO.md` says why.

### A count kept in a small Web hashes its key once

A search that carries a bag of a few kinds — `tend bag kind 0 inc` on every
branch — pays for a persistent update of a small trie at every step. Measured
on a walk of eight million steps against the same walk with the bag packed into
one number by hand:

| | time | instructions (2¹⁷ steps) |
|---|---|---|
| bag hand-packed into an Earth | 0.08 s | — |
| bag as a `Web`, before | 0.91 s | 197 M |
| bag as a `Web`, now | 0.75 s | 142 M |

`tend` looked the key up and then stored it, hashing it twice; it now hashes it
once and hands the hash to the store. The trie compared every key through
`w_equal` and hashed every key through the structural walk; numbers, characters
and knots are now compared and hashed where they stand, to the same answers.

The rest of the gap is the trie itself — a path copy of the root on every
persistent update — and closing it means a `Web` of a few small keys held in
the value itself, with no object behind it. That is not done, because a Web's
object pointer is read by code that does not know which collection it holds
(ownership, evacuation, the generic comparisons), and a Web with no object
would have to be found in every one of those first. AOC-TODO.md keeps the item.

## What an overflow check costs

An `Earth` is an `int64` and int64 arithmetic wraps. Weave compiles `add`,
`sub`, `mul`, `neg`, `abs` and `pow` at Earth with `__builtin_*_overflow`, so a
number too large stops the program and names the verb instead of silently
becoming a negative one. `weave build -wrap` compiles C's wrapping instead.

It is not free. Measured by building each
benchmark both ways and running them alternately, so both see the same machine.
These were taken before the flat map table and the memo table below, so the
`mapbuild` and day 11 rows are slower than those benchmarks are now; the shape
of the answer — which is what the section is about — is unchanged:

| benchmark | plain | checked | cost |
|---|---|---|---|
| `fib 32` | 9.2 ms | 12.6 ms | +36% |
| `loop` — 100 M tail-recursive steps | 70.5 ms | 92.3 ms | +31% |
| `collatz` | 41.1 ms | 71.8 ms | +75% |
| `mapbuild` — 2 M map insertions | 405.8 ms | 406.9 ms | +0.3% |
| day 1 | 3.1 ms | 2.9 ms | −5% |
| day 2 | 3.8 ms | 3.7 ms | −2% |
| day 10 | 2.9 ms | 3.0 ms | +2% |
| day 11 | 386.4 ms | 393.4 ms | +2% |

The shape is clear: a loop that does nothing but arithmetic pays a third to
three quarters, because the check is a real fraction of the work and the branch
stops clang vectorising. A program that also touches memory pays nothing
measurable — the negative numbers are noise, not a speed-up.

So it is cheap for the programs anyone actually writes, and expensive for the
ones that exist to measure arithmetic — which is why it is on by default. A
wrapped answer looks like any other answer and is submitted as one; 2024 day 11
already produces numbers in the 10^14 range, and this document found one in its
own benchmark suite.

## Compile time and binary size

Weave goes through C, which sounds slow and is not:

```
$ weave build bench/weave/day22.weave
123 ms
```

The C runtime is compiled once and cached, so a rebuild is one `clang -O3` of a
few hundred lines of generated C. The executable is 80 KB, against 2.3 MB for
the equivalent Go program, because there is no runtime to carry — no scheduler,
no garbage collector, and no reflection metadata.

## Reproducing

```
python3 bench/gen.py     # regenerate the inputs
python3 bench/run.py     # build both languages and time everything
```

The sources are in `bench/weave` and `bench/go`. If you add a benchmark, add
both halves: the runner exists to make it impossible to publish a timing for
two programs that do not agree on the answer.
