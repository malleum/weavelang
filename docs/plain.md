# Weave in plain words

A plain reference: what everything in Weave actually does, with a small example
and exactly what that example prints. No lore — the names are from the Wheel of
Time, but the table in §2 says what each one is called everywhere else.

**Every example on this page is run by the test suite.** The code blocks are
checked by `TestDocumentationExamplesRun`, and every row of the verb tables by
`TestPlainReferenceExamples`, which also fails if a verb is added to the
language without a row here. So if it is written here, it is what happens.

How to read the tables in §4: the **Example** is an expression, and **Gives** is
what `air (example)` prints — that is, the value written out as text on one
line.

- [1. The language on one page](#1-the-language-on-one-page)
- [2. If you know it as…](#2-if-you-know-it-as)
- [3. Things that catch people out](#3-things-that-catch-people-out)
- [4. Every verb](#4-every-verb)
- [5. Constructors and keywords](#5-constructors-and-keywords)

## 1. The language on one page

### A program

A file is some definitions and some bare expressions. **Definitions are quiet;
every bare expression is printed**, in order. There is no `main` and no `print`.

```weave
# A definition is quiet; a bare expression is printed.
length is 6

height is 7

mul length height
```

```
42
```

`#` starts a comment. Definitions can come in any order.

### The types

| Weave | Usually called | Written |
|---|---|---|
| `Earth` | integer (64-bit) | `42`, `1_000_000` |
| `Water` | float | `3.14`, `1.0` |
| `Fire` | character | `'a'`, `'\n'` |
| `Air` | string | `"hello"` |
| `Spirit` | boolean | `Light` (true), `Shadow` (false) |
| `Thread a` | list / array | `[1 2 3]`, `[f x, g y]` |
| `(a, b)` — a Twine | tuple | `(1, "a")` |
| `Hold a` | optional / Maybe | `Held x` or `Stilled` |
| `Weaving a e` | result / Either | `Woven x` or `Gentled why` |
| `Web k v` | map / dictionary | `web [(k, v), …]` |
| `Circle a` | set | `circle [1 2 3]` |
| `Pattern a` | 2-D grid | `pattern text`, `warp`, `weft` |
| `Knot` | grid coordinate (row, column) | `knot 2 3` |
| `Taveren a` | priority queue (min-heap) | `taveren [5 1 3]` |
| `Link a` | union-find | `link [1 2 3]` |

Types are inferred; you never have to write one. You *can* put a signature on a
definition (`area :: Earth -> Earth -> Earth`), and the compiler checks it.

There are **no negative number literals** — write `neg 5`. Numbers read from
input (`earths`, `earth`) handle minus signs fine.

### Calling things

There are no operators at all: arithmetic, comparison and logic are ordinary
functions (`add`, `lt`, `and`). A function is applied by writing its arguments
after it. `|` passes a value in as the **last** argument, and `through` is `|`
spelled as a word:

```weave
sum (sift even (span 1 10))
span 1 10 | sift even | sum
span 1 10 through sift even through sum
```

```
30
30
30
```

The Thread verbs all take the Thread last, so they chain with `|`. Maps, sets
and grids take the collection **first** (`get m k`, `member s x`, `cell g k`),
because in a lookup the collection is the fixed part.

Two more words carry a verb of their own: `xs as f` is `xs | bend f` (map), and
`h else d` is `h | otherwise d` (unwrap a `Hold` with a default):

```weave
first [] else 0
earth "12" | otherwise 0
["7", "x"] as earth as otherwise 0
```

```
0
12
7
0
```

### Functions

A definition is a name, its parameters, `is`, and a body. A function can have
several **clauses**, tried top to bottom; each can match its arguments against
a pattern, and add a `where` condition:

```weave
surface w h is mul w h

fact 0 is 1
fact n is mul n (fact (sub n 1))

label n where gt 100 n is "big"
label _ is "small"

[air (surface 3 4), air (fact 5), label 500, label 5] through join " "
```

```
12 120 big small
```

Patterns can be literals, `_` (anything), names, constructors (`Held x`), Twines
(`(a, b)`) and Threads (`[]`, `[x]`, `[x y]`, `[x ..rest]`). The same Thread
patterns take text apart one character at a time.

### Lambdas and holes

A lambda is `(params : body)`, or `(params gives body)` — the same thing. For a
one-off function you often need no names at all: `_` (or `this`) stands for the
argument of the brackets around it.

```weave
[1 2 3] | bend (x : mul x 10) | air
[1 2 3] | bend (x gives mul x 10) | air
[1 2 3] | bend (mul _ 10) | air
```

```
[10 20 30]
[10 20 30]
[10 20 30]
```

The hole words, all claimed by the nearest enclosing brackets:

| Word | Means |
|---|---|
| `_` / `this` | the argument |
| `that` | a second argument — makes the brackets a two-argument function |
| `former` / `latter` | the two halves of a pair argument |
| `fore` / `mid` / `aft` | the three parts of a triple argument |

```weave
[(1, 5) (3, 2)] as (add former latter) through air

[(1, 2, 3) (4, 5, 6)] as (mul fore aft) through air

[1 2 3 4] through braid (add this that) 0
```

```
[6 5]
[3 24]
10
```

Because the *nearest* brackets claim a hole, `(eq 0 (mod _ 3))` does not work —
the `_` belongs to the inner `(mod _ 3)`. Pipe instead: `(mod _ 3 | eq 0)`.

### Matching: `ward` and `glimpse`

`ward` is `match`. The compiler checks that every case is covered, so a missing
`Stilled` arm is an error rather than a crash waiting to happen:

```weave
describe h is
  ward h
    Held 0 gives "zero"
    Held n where gt 0 n gives "positive"
    Held _  gives "negative"
    Stilled gives "nothing"

[describe (Held 0), describe (Held 3), describe (first [])] through join " "
```

```
zero positive nothing
```

Short arms can go in brackets on one line — `ward c (Light : 1) (Shadow : 0)` —
which is also the form that fits inside an expression. `glimpse` is a `ward`
that does not have to cover everything: it answers a `Hold`, `Stilled` for the
cases it did not mention. `pick c a b` is if-then-else.

### Local names

Inside a definition, an indented block can name things first: `weave` names a
value and `channel` names a local function. The last line is the result.

```weave
average xs is
  weave kept is sift (gt 0) xs
  weave n is len kept
  pick (eq 0 n) 0 (div (sum kept) n)

average [4, 0, 8, neg 1]
```

```
6
```

On one line: `weave x is 6, y is 7 into mul x y`.

### Your own types

```weave
Shape is Circle Water | Rect Water Water

surface (Circle r) is mul pi (mul r r)
surface (Rect w h) is mul w h

[Rect 2.0 3.0, Circle 1.0] as surface through air
```

```
[6.0 3.141592653589793]
```

A declared type can be compared, sorted, printed and used as a map key with no
extra work, and a `ward` over one must handle every constructor.

A type with one constructor can **name its fields**. The name reads the field,
and `mend` and `twist` change it, as they change a position in a Thread:

```weave
Box is Box (width Earth) (label Air)

b is Box 3 "crate" through twist width (mul 2) through mend label "big crate"

[air (width b), label b] through join " "
```

```
6 big crate
```

### Loops are recursion

There are no loops. A function that calls itself as the very last thing it does
(a *tail call*) compiles to a real loop, so it runs in constant stack however
many times round it goes — carry the answer in an accumulator:

```weave
total 0 acc is acc
total n acc is total (sub n 1) (add acc n)

total 10_000_000 0
```

```
50000005000000
```

Before writing recursion, look for a verb: `braid` (fold), `settle` (repeat
until nothing changes), `gentle` (fold that can stop), `flow` (iterate) and
`dupe` (find the first repeat) cover most loops.

### Remembering answers

`remember` on the first clause memoises a function:

```weave
remember ways 0 is 1
ways n where lt 0 n is 0
ways n is add (ways (sub n 1)) (ways (sub n 2))

ways 80
```

```
37889062373143906
```

### Reading the input

`Source` is the whole of standard input, as text. A typical Advent of Code file:

```weave-part
nums is Source through lines as earth through heal

nums through sum

nums through sift (gt 100) through len
```

`weave run day1.weave < input.txt` runs it.

### Modules

`daes daemar` on a line of its own brings in the terminal game verbs (§4, last
table). It is the only module.

## 2. If you know it as…

| You know | Weave | | You know | Weave |
|---|---|---|---|---|
| map | `bend` | | if / else | `pick c a b` |
| filter | `sift` | | match / switch | `ward` |
| reject | `cull` | | let | `weave` |
| reduce / fold | `braid` | | local function | `channel` |
| find | `seek` | | Maybe / Option | `Hold` (`Held` / `Stilled`) |
| findIndex | `seekidx` | | Result / Either | `Weaving` (`Woven` / `Gentled`) |
| indexOf | `idx` | | fromMaybe, ?? | `otherwise`, `else` |
| includes, in | `has`, `member` | | true / false | `Light` / `Shadow` |
| flatMap | `spill` | | list | `Thread` |
| flatten | `unravel` | | tuple | Twine `(a, b)` |
| zip | `bond` | | dict / map | `Web` (`web`, `get`, `put`) |
| zipWith | `meld` | | set | `Circle` (`circle`, `member`) |
| enumerate | `enum` | | Counter | `freq` |
| reverse | `unwind` | | groupBy | `group` |
| append / concat | `weld` | | heapq | `Taveren` |
| range | `span` (inclusive), `under` | | union-find | `link` |
| repeat / replicate | `copies`, `repeat` | | Dijkstra | `skim`, `waygate` |
| iterate | `flow` | | A* | `foretell` |
| cycle | `wheel` | | BFS reachability | `reach` |
| takeWhile | `takewhile` | | connected components | `clumps` |
| slice | `take`, `drop`, `sever` | | topological sort | `unsnarl` |
| transpose | `pivot` | | int(s), parseInt | `earth` |
| chunks | `chunk` | | str(x), toString | `air` |
| sliding window | `windows` | | s.split() | `words`, `lines`, `split` |
| combinations | `combos` | | s.strip(), trim | `scour` |
| permutations | `perms` | | re.findall | `snares` |
| product | `cross` | | ord / chr | `ord` / `spark` |
| distinct / unique | `uniq` | | sorted(key=…) | `sortby` |
| max / min of a list | `high` / `low` | | argmax | `highidx`, `maxby` |
| prefix sums | `sums`, `priors` | | while loop | recursion, `settle`, `gentle` |

## 3. Things that catch people out

- **Data comes last** in the Thread verbs and in the comparisons, which is what
  makes them chain: `sift (gt 0)` keeps what is greater than 0, and `gt 3 5`
  asks whether 5 is greater than 3. Maps, sets and grids are the exception and
  take the collection first.
- **`weld ys xs` puts `ys` on the end of `xs`**, so it reads naturally in a
  pipeline (`xs | weld ys`). Likewise `shl n x` and `shr n x` take the shift
  first.
- **A Thread literal without commas holds atoms.** `[add n 1]` is three
  elements — `add`, `n` and `1`. Write `[(add n 1)]`, or use a comma anywhere
  (`[add n 1, 0]`), which makes every element a full expression.
- **No negative literals.** `neg 5`, not `-5`.
- **Anything that might not have an answer returns a `Hold`** — `first`, `nth`,
  `get`, `cell`, `seek`, `earth`, `high`. Unwrap it with `else` / `otherwise`,
  or `ward` it.
- **Division rounds down and `mod` follows the divisor's sign**, so `mod x n` is
  always between 0 and n−1 for positive `n`. An Earth divided by zero is 0.
- **Text reads as its characters.** `take`, `drop`, `first`, `nth`, `len`,
  `weld`, `unwind`, `enum`, `freq`, `index` and `bond` all accept text and
  treat it as its Fires; the rest of the Thread verbs want `fires text`.
- **A hole belongs to the nearest brackets** — see §1.
- **`ward` must cover every case**; use `glimpse` when you only care about some.
- **Only `pick`, `and`, `or` and `else` skip work.** Each evaluates its second
  side only when it needs it, so `get memo k else compute k` does not compute
  and `or found (search rest)` stops at the first find. Every other call works
  out all its arguments first.

## 4. Every verb

### Transforming a Thread

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `bend f xs` | Map: apply `f` to every element. | `bend (mul 10) [1 2 3]` | `[10 20 30]` |
| `sift test xs` | Filter: keep the elements `test` says Light to. | `sift even [1 2 3 4]` | `[2 4]` |
| `cull test xs` | The opposite of `sift`: keep the elements `test` says Shadow to. | `cull even [1 2 3 4]` | `[1 3]` |
| `spill f xs` | Flat-map: `bend f` then `unravel`. | `spill (x : [x x]) [1 2]` | `[1 1 2 2]` |
| `glean f xs` | `bend f` where `f` answers a `Hold`, keeping only what came back `Held`. | `glean earth ["1" "x" "3"]` | `[1 3]` |
| `heal hs` | Drop the `Stilled`s from a Thread of `Hold`s and unwrap the rest. | `heal [Held 1, seek (gt 9) [1], Held 3]` | `[1 3]` |
| `harvest f xs` | Like `glean`, but all-or-nothing: `Woven` of every result, or `Gentled` with the first element that failed. | `harvest earth ["1" "x" "3"]` | `Gentled "x"` |
| `bendr f xss` | `bend` one level deeper: `f` on every element of every inner Thread. | `bendr (mul 10) [[1 2] [3]]` | `[[10 20] [30]]` |
| `siftr test xss` | `sift` one level deeper. | `siftr even [[1 2] [3 4]]` | `[[2] [4]]` |

### Folding and counting

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `braid f start xs` | Fold (reduce) from the left: `f acc x` for each element, starting from `start`. | `braid (acc x : add (mul acc 10) x) 0 [1 2 3]` | `123` |
| `scan f start xs` | Like `braid`, but keeps every running value instead of just the last. | `scan add 0 [1 2 3 4]` | `[1 3 6 10]` |
| `priors f start xs` | Like `scan`, with `start` kept on the front — one longer than `xs`. Handy for prefix sums. | `priors add 0 [1 2 3 4]` | `[0 1 3 6 10]` |
| `gentle f start xs` | A fold that can stop early. `f` answers `Woven acc` to go on or `Gentled result` to stop; the whole answers a `Weaving`. | `gentle (acc x : pick (gt 5 acc) (Gentled acc) (Woven (add acc x))) 0 [1 2 3 4 5]` | `Gentled 6` |
| `sum xs` | Add every element. Empty is 0. | `sum [1 2 3 4]` | `10` |
| `prod xs` | Multiply every element. Empty is 1. | `prod [1 2 3 4]` | `24` |
| `sums xs` | Running totals. | `sums [1 2 3 4]` | `[1 3 6 10]` |
| `prods xs` | Running products. | `prods [1 2 3 4]` | `[1 2 6 24]` |
| `len xs` | How many elements — works on a Thread, text, Web, Circle, Pattern or queue. | `len [5 6 7]` | `3` |
| `empty xs` | Light if there is nothing in it: a Thread, text, a Web or a Circle. | `empty []` | `Light` |
| `same x` | `x` itself, unchanged — the function to hand a verb when nothing should change. | `strands same [1 1 2]` | `[[1 1] [2]]` |
| `count test xs` | How many elements pass `test`. | `count even [1 2 3 4]` | `2` |
| `all test xs` | Light if every element passes `test` (Light for an empty Thread). | `all (gt 0) [1 2 3]` | `Light` |
| `any test xs` | Light if at least one element passes `test`. | `any (gt 2) [1 2 3]` | `Light` |
| `none test xs` | Light if no element passes `test`. | `none (gt 5) [1 2 3]` | `Light` |

### Making a Thread

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `span lo hi` | The whole numbers from `lo` to `hi`, both ends included. | `span 3 6` | `[3 4 5 6]` |
| `under n` | The whole numbers from 0 up to but not including `n` — the positions of `n` things. | `under 4` | `[0 1 2 3]` |
| `copies n x` | A Thread of `n` copies of `x`. | `copies 3 'a'` | `[a a a]` |
| `repeat n xs` | `xs` laid end to end `n` times — a Thread or text. | `repeat 3 "ab"` | `ababab` |
| `flow f seed` | The endless Thread `seed, f seed, f (f seed), …`. Something must stop it: `take`, `seek`, `nth`, `takewhile` and friends. | `flow (mul 2) 1 \| take 5` | `[1 2 4 8 16]` |
| `wheel xs` | `xs` over and over, endlessly. | `wheel [1 2 3] \| take 7` | `[1 2 3 1 2 3 1]` |
| `settle f x` | Apply `f` again and again until the value stops changing, and answer that value. | `settle (n : pick (gt 1 n) (div n 2) n) 100` | `1` |
| `leap n f x` | `f` applied `n` times, for any `n`: once a state repeats, the rest is a cycle and the answer is read off it. | `leap 1_000_000_000 (turn 1) [1 2 3]` | `[2 3 1]` |
| `churn step x` | Step a state until the step answers `Gentled answer`; `Woven next` goes on. | `churn (n : pick (gte 10 n) (Gentled n) (Woven (inc n))) 0` | `10` |
| `primes` | The endless Thread of primes 2, 3, 5, 7, … — stop it with `take`, `takewhile`, `nth` and so on. | `primes \| take 5` | `[2 3 5 7 11]` |

### Taking part of a Thread

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `take n xs` | The first `n` elements (or characters of text). | `take 2 [1 2 3 4]` | `[1 2]` |
| `drop n xs` | Everything after the first `n` elements (or characters). | `drop 2 [1 2 3 4]` | `[3 4]` |
| `takewhile test xs` | The leading run of elements that pass `test`. | `takewhile (lt 3) [1 2 3 1]` | `[1 2]` |
| `dropwhile test xs` | What is left after that leading run. | `dropwhile (lt 3) [1 2 3 1]` | `[3 1]` |
| `sever n xs` | Split at position `n` into a pair: `(take n xs, drop n xs)`. | `sever 2 [1 2 3 4]` | `([1 2], [3 4])` |
| `first xs` | The first element (or character of text), as a `Hold`. | `first [7 8 9]` | `Held 7` |
| `second xs` | The second element, as a `Hold`. | `second [7 8 9]` | `Held 8` |
| `last xs` | The last element (or character of text), as a `Hold`. | `last [7 8 9]` | `Held 9` |
| `nth i xs` | The element at position `i`, counting from 0, as a `Hold` (or the `i`th character of text). | `nth 1 [7 8 9]` | `Held 8` |
| `wrap i xs` | `nth` that wraps round: -1 is the last element, `len` is the first again. | `wrap (neg 1) [7 8 9]` | `Held 9` |

### Finding things

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `seek test xs` | Find: the first element passing `test`, as a `Hold`. | `seek (gt 2) [1 2 3 4]` | `Held 3` |
| `seekidx test xs` | Where the first element passing `test` is. | `seekidx (gt 2) [1 2 3 4]` | `Held 2` |
| `siftidx test xs` | Every position whose element passes `test`. | `siftidx even [1 2 3 4]` | `[1 3]` |
| `idx x xs` | The position where `x` first occurs, as a `Hold`. | `idx 8 [7 8 9 8]` | `Held 1` |
| `idxs x xs` | Every position where `x` occurs. | `idxs 8 [7 8 9 8]` | `[1 3]` |
| `has x xs` | Light if `xs` contains `x`. | `has 8 [7 8 9]` | `Light` |
| `bidx x xs` | Binary search: where `x` is in a *sorted* Thread, as a `Hold`. | `bidx 30 [10 20 30 40]` | `Held 2` |
| `bisect x xs` | How many elements of a *sorted* Thread come before `x` — where it would be inserted. | `bisect 25 [10 20 30 40]` | `2` |

### Changing one element

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `mend i x xs` | `xs` with position `i` replaced by `x` (unchanged if there is no position `i`). With a field name for `i`, the same for a named field of a declared type. | `mend 1 0 [7 8 9]` | `[7 0 9]` |
| `twist i f xs` | `xs` with the element at position `i` put through `f`. With a field name for `i`, the same for a named field. | `twist 1 (mul 10) [7 8 9]` | `[7 80 9]` |
| `wind i x xs` | `mend` that wraps round, so -1 replaces the last element. | `wind (neg 1) 0 [7 8 9]` | `[7 8 0]` |
| `tuck i x xs` | Insert `x` at position `i`. | `tuck 1 0 [7 8 9]` | `[7 0 8 9]` |
| `pluck i xs` | Remove the element at position `i`. | `pluck 1 [7 8 9]` | `[7 9]` |

### Joining and rearranging

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `weld ys xs` | Append: `xs` with `ys` on the end. Note the order — in a pipeline `xs \| weld ys` reads naturally. | `[1 2] \| weld [3 4]` | `[1 2 3 4]` |
| `turn n xs` | Rotate left by `n`: the front `n` elements move to the back. | `turn 1 [1 2 3 4]` | `[2 3 4 1]` |
| `unwind xs` | Reverse a Thread or text. | `unwind [1 2 3]` | `[3 2 1]` |
| `unravel xss` | Flatten one level: a Thread of Threads into one Thread. | `unravel [[1 2] [3] []]` | `[1 2 3]` |
| `bond xs ys` | Zip: pair up two Threads element by element, stopping at the shorter. | `bond [1 2 3] ['a' 'b']` | `[(1, a) (2, b)]` |
| `meld f xs ys` | Zip with a function: `f x y` for each pair. | `meld add [1 2 3] [10 20 30]` | `[11 22 33]` |
| `bondr f xss yss` | `meld` one level deeper. | `bondr add [[1 2] [3]] [[10 20] [30]]` | `[[11 22] [33]]` |
| `plait xs ys` | Interleave: one from each in turn, stopping at the shorter. | `plait [1 2 3] [10 20 30]` | `[1 10 2 20 3 30]` |
| `thread pair` | A two-part Twine as a two-element Thread. | `thread (4, 5)` | `[4 5]` |
| `enum xs` | Pair each element with its position: `(i, x)`. | `enum ['a' 'b']` | `[(0, a) (1, b)]` |
| `pivot xss` | Transpose: swap rows and columns of a Thread of Threads. | `pivot [[1 2 3] [4 5 6]]` | `[[1 4] [2 5] [3 6]]` |

### Pairs, combinations and windows

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `pairs xs` | Each element paired with the *next* one — the adjacent pairs. | `pairs [1 2 3]` | `[(1, 2) (2, 3)]` |
| `couples xs` | Every pair of two different elements, each pair once (the i < j loop). | `couples [1 2 3]` | `[(1, 2) (1, 3) (2, 3)]` |
| `cross xs ys` | Cartesian product: every `(x, y)`. | `cross [1 2] [10 20]` | `[(1, 10) (1, 20) (2, 10) (2, 20)]` |
| `combos n xs` | Every way to choose `n` elements, keeping their order. | `combos 2 [1 2 3]` | `[[1 2] [1 3] [2 3]]` |
| `choices xss` | Every way to take one element from each Thread, the first varying slowest. | `choices [[1 2] [3 4]]` | `[[1 3] [1 4] [2 3] [2 4]]` |
| `perms xs` | Every ordering (permutation) of `xs`, in the order `itertools.permutations` gives them. | `perms [1 2 3] \| len` | `6` |
| `chunk n xs` | Split into consecutive runs of `n` (the last may be shorter). | `chunk 2 [1 2 3 4 5]` | `[[1 2] [3 4] [5]]` |
| `windows n xs` | Every overlapping run of `n` consecutive elements (sliding window). | `windows 2 [1 2 3 4]` | `[[1 2] [2 3] [3 4]]` |
| `strands key xs` | Group *adjacent* elements that have the same `key` into runs. | `strands (x : x) [1 1 2 2 2 1]` | `[[1 1] [2 2 2] [1]]` |
| `cleave test xs` | Cut into runs, starting a new run at each element `test` accepts. | `cleave (eq 0) [0 1 2 0 3]` | `[[0 1 2] [0 3]]` |

### Sorting, grouping and extremes

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `sort xs` | Sort ascending. | `sort [3 1 2]` | `[1 2 3]` |
| `sortby key xs` | Sort ascending by a derived `key`. | `sortby neg [3 1 2]` | `[3 2 1]` |
| `uniq xs` | Drop repeated values, keeping the first of each. | `uniq [1 2 1 3 2]` | `[1 2 3]` |
| `isuniq xs` | Light if no value occurs twice. | `isuniq [1 2 3]` | `Light` |
| `dupe xs` | The first value seen twice, as `Held (at, before, value)`: its position now, its position the first time, and the value. Made for cycle detection. | `dupe [5 6 7 6 5]` | `Held (3, 1, 6)` |
| `group key xs` | Gather elements by `key` into a Web from key to the elements that had it. | `group even [1 2 3 4]` | `{Shadow : [1 3]  Light : [2 4]}` |
| `freq xs` | Count how many times each value occurs: a Web from value to count. | `freq [1 1 2 3 3 3]` | `{1 : 2  2 : 1  3 : 3}` |
| `index xs` | A Web from each value to the first position it occurs at. | `index ['a' 'b' 'c' 'a']` | `{a : 0  b : 1  c : 2}` |
| `high xs` | The largest element, as a `Hold`. | `high [3 9 2]` | `Held 9` |
| `low xs` | The smallest element, as a `Hold`. | `low [3 9 2]` | `Held 2` |
| `highidx xs` | Where the largest element is. | `highidx [3 9 2]` | `Held 1` |
| `lowidx xs` | Where the smallest element is. | `lowidx [3 9 2]` | `Held 2` |
| `maxby key xs` | The element whose `key` is largest. | `maxby len ["a" "abc" "ab"]` | `Held "abc"` |
| `minby key xs` | The element whose `key` is smallest. | `minby len ["a" "abc" "ab"]` | `Held "a"` |
| `top n xs` | The `n` largest elements, largest first. | `top 2 [3 9 2 7]` | `[9 7]` |
| `bot n xs` | The `n` smallest elements, smallest first. | `bot 2 [3 9 2 7]` | `[2 3]` |
| `squeeze xs` | Coordinate compression: the sorted distinct values, plus one stand-in value for each gap between them. | `squeeze [1 5 6]` | `[1 2 5 6]` |

### Text: splitting and joining

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `lines text` | Split into lines. | `lines "a\nb\nc"` | `["a" "b" "c"]` |
| `words text` | Split on runs of whitespace. | `words "  to be   or "` | `["to" "be" "or"]` |
| `blocks text` | Split on blank lines — the paragraphs of an input. | `blocks "a\nb\n\nc"` | `["a\nb" "c"]` |
| `split sep text` | Split on a separator. `split "" text` gives one piece per character. | `split "," "a,b,,c"` | `["a" "b" "" "c"]` |
| `carve seps text` | Split on *any* of the characters in `seps`, dropping empty pieces. | `carve "[], " "[1,2] [3]"` | `["1" "2" "3"]` |
| `fires text` | The characters of some text, as a Thread of Fire. | `fires "abc"` | `[a b c]` |
| `spell cs` | The other way: a Thread of Fire back into text. | `spell ['h' 'i']` | `hi` |
| `hex bytes` | Each element as two lower-case hex digits, the way a hash is written. | `hex [64 7 255]` | `4007ff` |
| `join sep xs` | Join pieces of text with `sep` between them. | `join "-" ["a" "b" "c"]` | `a-b-c` |

### Text: numbers in and out

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `earths text` | Every whole number in the text, signs included — the quickest way to read a line of numbers. | `earths "move 3 from -1 to 7"` | `[3 -1 7]` |
| `waters text` | Every decimal number in the text. | `waters "x=1.5, y=-2"` | `[1.5 -2.0]` |
| `spans text` | Every range written `a-b` in the text, as pairs. (Use this rather than `earths`, which reads the `-` as a minus sign.) | `spans "2-4,6-8"` | `[(2, 4) (6, 8)]` |
| `earth text` | Read text as one whole number, as a `Hold` — `Stilled` if it is not one. | `earth "42"` | `Held 42` |
| `water text` | Read text as one decimal number, as a `Hold`. | `water "2.5"` | `Held 2.5` |
| `fire text` | The single character of a one-character text, as a `Hold`. | `fire "x"` | `Held x` |
| `air x` | Turn any value into text — how it would print. | `air [1 2]` | `[1 2]` |
| `peek x` | `x` unchanged, after printing it to standard error: a look inside a running loop. | `peek 5 \| inc` | `6` |
| `base b n` | Write `n` in base `b` (2 to 36). | `base 2 11` | `1011` |
| `unbase b text` | Read text written in base `b`, as a `Hold`. | `unbase 16 "ff"` | `Held 255` |
| `md5 text` | The MD5 hash of the text, as 32 lower-case hex digits. | `md5 "abc"` | `900150983cd24fb0d6963f7d28e17f72` |

### Text: searching

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `contains needle text` | Light if `needle` appears in `text`. | `contains "ell" "hello"` | `Light` |
| `starts prefix text` | Light if `text` begins with `prefix`. | `starts "he" "hello"` | `Light` |
| `ends suffix text` | Light if `text` ends with `suffix`. | `ends "lo" "hello"` | `Light` |
| `mark needle text` | Where `needle` first appears (in characters), as a `Hold`. | `mark "l" "hello"` | `Held 2` |
| `marks needle text` | Every place `needle` appears, not counting overlaps — so `len` of it is how many times. | `marks "aa" "aaaa"` | `[0 2]` |
| `allmarks needle text` | Every place `needle` appears, overlapping ones included. | `allmarks "aa" "aaaa"` | `[0 1 2]` |
| `like regex text` | Light if the regular expression matches anywhere. Write the pattern out in place (not in a variable) so the compiler can check it. | `like "[0-9]+" "abc123"` | `Light` |
| `snare regex text` | The first match of a regular expression, as a `Hold`. With two or more capture groups you get a Twine of the groups. | `snare "(\\d+)x(\\d+)" "box 2x3"` | `Held ("2", "3")` |
| `snares regex text` | Every match, each shaped the way `snare` shapes one. | `snares "[0-9]+" "a1 b22 c333"` | `["1" "22" "333"]` |
| `delve shape text` | Take a line apart against a template: each `{}` captures a run, everything else must match exactly. `Stilled` if the line does not fit. | `delve "{} -> {}" "a -> b"` | `Held ["a" "b"]` |

### Text: changing

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `upper text` | Upper case. | `upper "hi"` | `HI` |
| `lower text` | Lower case. | `lower "HI"` | `hi` |
| `scour text` | Trim whitespace from both ends. | `scour "  hi  "` | `hi` |
| `padl width fill text` | Pad on the left with `fill` up to `width` characters. | `padl 5 '0' "42"` | `00042` |
| `padr width fill text` | Pad on the right with `fill` up to `width` characters. | `padr 5 '.' "42"` | `42...` |
| `cutstart prefix text` | Remove `prefix` from the front, if it is there. | `cutstart "re" "redo"` | `do` |
| `cutend suffix text` | Remove `suffix` from the end, if it is there. | `cutend ".txt" "a.txt"` | `a` |
| `replace old new text` | Replace every `old` with `new`. | `replace "a" "o" "banana"` | `bonono` |

### Missing values: Hold and Weaving

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `otherwise default h` | Unwrap a `Hold`, using `default` if it is `Stilled`; `default` is only worked out then. The particle `else` is the same thing: `h else default`. | `otherwise 0 (first [])` | `0` |
| `holds h` | Light if a `Hold` has a value. | `holds (first [1])` | `Light` |
| `woven w` | Light if a `Weaving` is `Woven` (succeeded) rather than `Gentled`. | `woven (harvest earth ["1" "2"])` | `Light` |
| `rescue default w` | Unwrap a `Weaving`'s success value, using `default` if it was `Gentled`. | `rescue [] (harvest earth ["1" "x"])` | `[]` |
| `snag default w` | The other half: the value a `Weaving` stopped on, or `default` if it succeeded. The particle `failing` is the same thing. | `snag "" (harvest earth ["1" "x"])` | `x` |

### Ranges

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `width r` | How many whole numbers an inclusive range `(lo, hi)` holds. | `width (3, 7)` | `5` |
| `holding r x` | Light if `x` is inside the inclusive range `r`. | `holding (3, 7) 5` | `Light` |
| `overlaps a b` | Light if two inclusive ranges share at least one value. | `overlaps (1, 5) (5, 9)` | `Light` |
| `overlapping a b` | The range two ranges share, as a `Hold`. | `overlapping (1, 5) (3, 9)` | `Held (3, 5)` |
| `within outer inner` | Light if `outer` contains all of `inner`. | `within (1, 9) (3, 5)` | `Light` |
| `spanning a b` | The smallest range covering both, including any gap between them. | `spanning (1, 3) (7, 9)` | `(1, 9)` |
| `mesh rs` | Merge a Thread of ranges: overlapping or touching ones become one, in order. | `mesh [(1, 3) (2, 5) (6, 8) (10, 11)]` | `[(1, 8) (10, 11)]` |

### Maps (Web)

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `web pairs` | Build a Web (a map / dictionary) from `(key, value)` pairs. | `web [("a", 1), ("b", 2)]` | `{"a" : 1  "b" : 2}` |
| `get m k` | Look up a key, as a `Hold`. Maps take the collection **first**; in a pipeline write `m \| get _ k`. | `get (web [("a", 1)]) "a"` | `Held 1` |
| `known m k` | Light if the key is present. | `known (web [("a", 1)]) "b"` | `Shadow` |
| `put m k v` | A Web with key `k` set to `v`. | `put (web [("a", 1)]) "b" 2` | `{"a" : 1  "b" : 2}` |
| `tend m k d f` | A Web with the value at `k` put through `f`, starting from `d` when `k` is missing. A counter is `tend m k 0 inc`. | `tend (web [("a", 1)]) "a" 0 inc` | `{"a" : 2}` |
| `forget m k` | A Web with key `k` removed. | `forget (web [("a", 1), ("b", 2)]) "a"` | `{"b" : 2}` |
| `keys m` | Every key. | `keys (web [("a", 1), ("b", 2)])` | `["a" "b"]` |
| `vals m` | Every value. | `vals (web [("a", 1), ("b", 2)])` | `[1 2]` |
| `items m` | Every `(key, value)` pair. | `items (web [("a", 1), ("b", 2)])` | `[("a", 1) ("b", 2)]` |
| `merge a b` | Combine two Webs; where both have a key, `b`'s value wins. | `merge (web [(1, "x")]) (web [(1, "y"), (2, "z")])` | `{1 : "y"  2 : "z"}` |
| `mapvals f m` | Apply `f` to every value, keeping the keys. | `mapvals (mul 10) (web [("a", 1)])` | `{"a" : 10}` |
| `most counts` | The key with the highest count, in a Web of counts (what `freq` makes). | `most (freq [1 2 2 3 2])` | `Held 2` |

### Sets (Circle)

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `circle xs` | Build a Circle (a set) from a Thread. | `circle [3 1 3 2]` | `{1 2 3}` |
| `member s x` | Light if `x` is in the set. Sets take the collection **first**. | `member (circle [1 2]) 2` | `Light` |
| `insert s x` | The set with `x` added. | `insert (circle [1 2]) 3` | `{1 2 3}` |
| `remove s x` | The set with `x` removed. | `remove (circle [1 2]) 1` | `{2}` |
| `members s` | Every value in the set, as a Thread. | `members (circle [2 1])` | `[1 2]` |
| `union a b` | Everything in either set. | `union (circle [1 2]) (circle [2 3])` | `{1 2 3}` |
| `inter a b` | Everything in both sets. | `inter (circle [1 2]) (circle [2 3])` | `{2}` |
| `diff a b` | Everything in `a` that is not in `b`. | `diff (circle [1 2]) (circle [2 3])` | `{1}` |
| `covers outer inner` | Light if every member of `inner` is also in `outer`. | `covers (circle [1 2 3]) (circle [1 3])` | `Light` |

### Grids: building and reading

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `pattern text` | Read text as a grid of characters, one row per line. `Source through pattern` reads a puzzle grid. | `pattern "ab\ncd" \| cells` | `[a b c d]` |
| `weft fill rows` | Build a grid from a Thread of rows, padding short rows with `fill`. | `weft 0 [[1 2 3] [4]] \| cells` | `[1 2 3 4 0 0]` |
| `warp f rows cols` | Build a `rows` × `cols` grid where each cell is `f` of its knot. | `warp (k : add (row k) (col k)) 2 3 \| cells` | `[0 1 2 1 2 3]` |
| `rows g` | How many rows a grid has. | `rows (pattern "ab\ncd\nef")` | `3` |
| `cols g` | How many columns a grid has. | `cols (pattern "ab\ncd\nef")` | `2` |
| `shape g` | `(rows, cols)` together. | `shape (pattern "ab\ncd\nef")` | `(3, 2)` |
| `cell g k` | The value at a knot, as a `Hold` (`Stilled` off the edge). Grids take the grid **first**. | `cell (pattern "ab\ncd") (knot 1 0)` | `Held c` |
| `inb g k` | Light if a knot is inside the grid. | `inb (pattern "ab\ncd") (knot 2 0)` | `Shadow` |
| `place g k v` | The grid with the cell at `k` set to `v` (unchanged off the edge). | `place (pattern "ab\ncd") (knot 0 1) '#' \| cells` | `[a # c d]` |
| `cells g` | Every value, in reading order (row by row). | `cells (pattern "ab\ncd")` | `[a b c d]` |
| `knots g` | Every coordinate, in reading order. | `knots (pattern "ab\ncd")` | `[(knot 0 0) (knot 0 1) (knot 1 0) (knot 1 1)]` |
| `cellwise f g` | Apply `f` to every cell, keeping the shape. | `cellwise (eq 'a') (pattern "ab\ncd") \| cells` | `[Light Shadow Shadow Shadow]` |
| `sited g v` | Where `v` first appears (reading order), as a `Hold`. | `sited (pattern "ab\ncd") 'c'` | `Held (knot 1 0)` |
| `sites g v` | Every knot holding `v`. | `sites (pattern "a.\n.a") 'a'` | `[(knot 0 0) (knot 1 1)]` |

### Grids: coordinates and neighbours

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `knot r c` | A grid coordinate: row `r`, column `c`, counting from 0. | `knot 1 2` | `knot 1 2` |
| `row k` | The row of a knot. | `row (knot 1 2)` | `1` |
| `col k` | The column of a knot. | `col (knot 1 2)` | `2` |
| `nb4 g k` | The values of the up-to-four orthogonal neighbours that are in bounds. | `nb4 (pattern "ab\ncd") (knot 0 0)` | `[c b]` |
| `nb8 g k` | The values of the up-to-eight surrounding neighbours in bounds. | `nb8 (pattern "ab\ncd") (knot 0 0)` | `[c b d]` |
| `around4 g k` | The in-bounds orthogonal neighbour knots. | `around4 (pattern "ab\ncd") (knot 0 0)` | `[(knot 1 0) (knot 0 1)]` |
| `around8 g k` | The in-bounds surrounding neighbour knots. | `around8 (pattern "ab\ncd") (knot 0 0)` | `[(knot 1 0) (knot 0 1) (knot 1 1)]` |
| `dirs4` | The four unit steps as knots, in the order up, down, left, right. | `dirs4` | `[(knot -1 0) (knot 1 0) (knot 0 -1) (knot 0 1)]` |
| `dirs8` | The eight unit steps as knots. | `dirs8 \| len` | `8` |
| `shift d k` | Move knot `k` by the step `d` (vector addition). | `shift (knot 0 1) (knot 2 2)` | `knot 2 3` |
| `kscale n k` | Multiply both parts of a knot by `n` — turn a direction into a distance. | `kscale 3 (knot 0 1)` | `knot 0 3` |
| `mdist a b` | Manhattan distance between two knots. | `mdist (knot 0 0) (knot 2 3)` | `5` |
| `hexdist a b` | Steps between two cells of a hex grid, the knots read as axial coordinates. | `hexdist (knot 0 0) (knot (neg 2) 3)` | `3` |
| `hexnear k` | The six neighbours of a hex cell, in axial coordinates. | `hexnear (knot 0 0) \| len` | `6` |
| `cast g k d` | The knots along a ray from `k` in direction `d`, not counting `k`, up to the edge. | `cast (pattern "abc\ndef") (knot 0 0) (knot 0 1)` | `[(knot 0 1) (knot 0 2)]` |
| `spread walk g k` | Breadth-first distances from `k` over the grid: each cell's step count, `-1` where it cannot be reached. A step between two cells is allowed when `walk` gives Light for their values. Much faster than `reach` over knots. | `spread (a b : neq b '#') (pattern "..#\n...") (knot 0 0) \| cells` | `[0 1 -1 1 2 3]` |

### Grids: transforming and measuring

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `spin g` | Rotate a quarter turn clockwise. | `spin (pattern "ab\ncd") \| cells` | `[c a d b]` |
| `mirror g` | Flip left to right. | `mirror (pattern "ab\ncd") \| cells` | `[b a d c]` |
| `patches n g` | Every `n` × `n` square of the grid, in reading order. | `patches 2 (pattern "abc\ndef") \| cells \| len` | `2` |
| `tallies g` | Summed-area table: each cell becomes the total of the box from the top-left corner to it. | `tallies (weft 0 [[1 2] [3 4]]) \| cells` | `[1 3 4 10]` |
| `tallied t a b` | The total over the inclusive box from knot `a` to knot `b`, read out of a `tallies` grid in constant time. | `tallied (tallies (weft 0 [[1 2] [3 4]])) (knot 0 1) (knot 1 1)` | `6` |
| `extent ks` | The bounding box of some knots: `(top-left, bottom-right)`, as a `Hold`. | `extent [(knot 2 5), (knot 0 1), (knot 4 3)]` | `Held (knot 0 1, knot 4 5)` |
| `turns ks` | Every distinct orientation of a sparse shape (rotations and mirror images), each anchored at `knot 0 0`. | `turns [(knot 0 0), (knot 0 1), (knot 1 0)] \| len` | `4` |
| `area loop` | The area inside a closed loop of corner knots (shoelace formula). | `area [(knot 0 0), (knot 0 4), (knot 3 4), (knot 3 0)]` | `12` |
| `enclose loop` | How many whole cells lie strictly inside a closed loop (Pick's theorem). | `enclose [(knot 0 0), (knot 0 4), (knot 3 4), (knot 3 0)]` | `6` |

### Arithmetic

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `add a b` | `a + b`. Works on Earths and Waters. | `add 2 3` | `5` |
| `sub a b` | `a - b`. | `sub 10 4` | `6` |
| `mul a b` | `a × b`. | `mul 6 7` | `42` |
| `div a b` | `a ÷ b`, rounding *down* (towards minus infinity) for Earths. Dividing an Earth by zero gives 0. | `div (neg 7) 2` | `-4` |
| `mod a b` | Remainder, with the sign of `b` — so `mod x n` is always in `0..n-1` for positive `n`, even when `x` is negative. `mod x 0` is 0. | `mod (neg 7) 3` | `2` |
| `pow base exp` | `base` to the power `exp`. | `pow 2 10` | `1024` |
| `modpow base exp m` | `base^exp mod m`, fast, without overflowing. | `modpow 3 200 1000` | `1` |
| `mulmod a b m` | `a × b mod m`, without overflowing however big `a` and `b` are. | `mulmod 4_000_000_000 4_000_000_000 1_000_000_007` | `784` |
| `brink test lo hi` | The smallest `n` from `lo` to `hi` that `test` answers Light to, found by halving. `test` must answer Shadow and then Light, never back. | `brink (b gives gt 1000 (mul b b)) 0 1_000_000` | `Held 32` |
| `abs x` | Absolute value. | `abs (neg 5)` | `5` |
| `neg x` | Negate. There are no negative literals: write `neg 5`, not `-5`. | `neg 5` | `-5` |
| `inc x` | `x + 1`. | `inc 4` | `5` |
| `dec x` | `x - 1`. | `dec 4` | `3` |
| `sign x` | -1, 0 or 1. | `sign (neg 5)` | `-1` |
| `min a b` | The smaller of two values. | `min 3 8` | `3` |
| `max a b` | The larger of two values. | `max 3 8` | `8` |
| `clamp lo hi x` | `x` held between `lo` and `hi`. | `clamp 0 10 15` | `10` |

### Number theory

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `gcd a b` | Greatest common divisor. | `gcd 12 18` | `6` |
| `lcm a b` | Least common multiple. | `lcm 4 6` | `12` |
| `even n` | Light if `n` is even. | `even 4` | `Light` |
| `odd n` | Light if `n` is odd. | `odd 4` | `Shadow` |
| `divby d n` | Light if `n` is divisible by `d`. | `divby 3 12` | `Light` |
| `isprime n` | Light if `n` is prime. | `isprime 97` | `Light` |
| `factors n` | The prime factors, smallest first, each as often as it divides. None below 2. | `factors 60` | `[2 2 3 5]` |
| `divisors n` | Every number that divides `n`, 1 and `n` included, smallest first. | `divisors 12` | `[1 2 3 4 6 12]` |
| `minv a m` | The modular inverse of `a` mod `m`, as a `Hold`. | `minv 3 7` | `Held 5` |
| `crt pairs` | Chinese remainder theorem: the smallest number with each `(remainder, modulus)`, and the combined modulus, as a `Hold`. | `crt [(2, 3), (3, 5)]` | `Held (8, 15)` |
| `solve m` | Whole-number solutions of a linear system given as an augmented matrix (a grid). `Woven` with the unique solution, `Gentled` when there are many. | `solve (weft 0 [[1 1 5] [1 (neg 1) 1]])` | `Woven [3 2]` |

### Big integers (Heartstone)

An Earth stops the program when an answer will not fit in 64 bits. A
`Heartstone` is a whole number of any size. Every arithmetic verb takes one
(`add`, `mul`, `pow`, `sum`, `mod`, `gcd` and the rest), and a literal too long
for an Earth is a Heartstone by itself.

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `hearten n` | An Earth as a Heartstone. | `pow (hearten 2) 70` | `1180591620717411303424` |
| `earthen h` | A Heartstone as an Earth, as a `Hold`: `Stilled` when it is too large for one. | `earthen (hearten 42)` | `Held 42` |
| `heartstone text` | The whole number the text spells, of any length, as a `Hold`. A sign in front is allowed. | `heartstone "123456789012345678901234"` | `Held 123456789012345678901234` |
| `heartdigits h` | The decimal digits, most significant first, sign dropped. | `heartdigits (hearten 1203)` | `[1 2 0 3]` |
| `heartbits h` | The binary digits, most significant first, sign dropped. | `heartbits (hearten 6)` | `[1 1 0]` |

### Decimals (Water)

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `sqrt x` | Square root, as a Water. | `sqrt 16` | `4.0` |
| `cbrt x` | Cube root, as a Water; exact for a perfect cube. | `cbrt 27` | `3.0` |
| `sin x` | Sine of `x` radians, as a Water. | `sin 0` | `0.0` |
| `cos x` | Cosine of `x` radians. | `cos 0` | `1.0` |
| `tan x` | Tangent of `x` radians. | `tan 0` | `0.0` |
| `log x` | Natural logarithm. | `log 1` | `0.0` |
| `log2 x` | Base-2 logarithm. | `log2 1024` | `10.0` |
| `log10 x` | Base-10 logarithm. | `log10 1000` | `3.0` |
| `floor x` | Round down to an Earth. | `floor 2.7` | `2` |
| `ceil x` | Round up to an Earth. | `ceil 2.1` | `3` |
| `round x` | Round to the nearest Earth. | `round 2.5` | `3` |
| `pi` | π. | `pi` | `3.141592653589793` |
| `e` | Euler's number. | `e` | `2.718281828459045` |
| `inf` | Positive infinity. | `inf` | `Infinity` |
| `nan` | Not-a-number. | `nan` | `NaN` |
| `isnan x` | Light if `x` is NaN (the only way to ask, since `eq nan nan` is Shadow). | `isnan nan` | `Light` |
| `isinf x` | Light if `x` is an infinity. | `isinf inf` | `Light` |

### Bits

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `band a b` | Bitwise AND. | `band 12 10` | `8` |
| `bor a b` | Bitwise OR. | `bor 12 10` | `14` |
| `bxor a b` | Bitwise XOR. | `bxor 12 10` | `6` |
| `bnot x` | Bitwise NOT. | `bnot 0` | `-1` |
| `popcount n` | How many bits of `n` are 1. | `popcount 13` | `3` |
| `shl n x` | Shift `x` left by `n` bits. Note the order: the amount comes first. | `shl 4 1` | `16` |
| `shr n x` | Shift `x` right by `n` bits. | `shr 2 16` | `4` |

### Comparing

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `eq a b` | Light if equal. Works on any values, including Threads and your own types. | `eq [1 2] [1 2]` | `Light` |
| `neq a b` | Light if different. | `neq 1 2` | `Light` |
| `lt b a` | Light if **`a` < `b`**. The value being tested comes *last*, so `sift (lt 3)` keeps what is under 3. | `lt 3 1` | `Light` |
| `lte b a` | Light if **`a` ≤ `b`**. | `lte 3 3` | `Light` |
| `gt b a` | Light if **`a` > `b`**. `sift (gt 0)` keeps the positives. | `gt 3 5` | `Light` |
| `gte b a` | Light if **`a` ≥ `b`**. | `gte 3 2` | `Shadow` |

### Logic

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `and a b` | Light if both are. Looks at `b` only when `a` is Light. | `and Light Shadow` | `Shadow` |
| `or a b` | Light if either is. Looks at `b` only when `a` is Shadow. | `or Light Shadow` | `Light` |
| `not a` | The opposite. | `not Light` | `Shadow` |
| `pick c a b` | If-then-else: `a` when `c` is Light, otherwise `b`. Only the chosen branch is evaluated. | `pick (gt 0 5) "positive" "not"` | `positive` |

### Characters

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `isdigit c` | Light if the character is 0–9. | `isdigit '7'` | `Light` |
| `isalpha c` | Light if the character is a letter. | `isalpha 'q'` | `Light` |
| `isspace c` | Light if the character is whitespace. | `isspace ' '` | `Light` |
| `digit c` | The value of a digit character, as a `Hold`. | `digit '7'` | `Held 7` |
| `ord c` | A character's code point. | `ord 'A'` | `65` |
| `spark n` | The character with code point `n`. | `spark 66` | `B` |

### Priority queues

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `taveren xs` | Build a priority queue (smallest first) from a Thread. | `taveren [5 1 3] \| len` | `3` |
| `push q x` | The queue with `x` added. | `push (taveren [5 1]) 0 \| len` | `3` |
| `pop q` | The smallest value and the rest of the queue, as a `Hold`. | `pop (taveren [5 1 3]) \| otherwise (0, taveren []) \| former` | `1` |

### Graphs and searches

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `skim step start` | Dijkstra: the cheapest cost to every node reachable from `start`. `step n` gives the `(cost, next)` edges out of `n`. | `get (skim (n : pick (gte 4 n) [] [(1, add n 1), (5, add n 2)]) 0) 4` | `Held 4` |
| `waygate step start done` | The cheapest path (a Thread of nodes) from `start` to the first node the test `done` accepts, as a `Hold`. For one particular goal, `done` is `(eq goal)`. | `waygate (n : pick (gte 4 n) [] [(1, add n 1), (5, add n 2)]) 0 (eq 3)` | `Held [0 1 2 3]` |
| `foretell step guess start done` | A* search: like `waygate`, guided by `guess`, an estimate of the remaining cost that must never be too high. Gives `(cost, path)`. | `foretell (n : pick (gte 4 n) [] [(1, add n 1)]) (n : sub 3 n) 0 (eq 3)` | `Held (3, [0 1 2 3])` |
| `reach step start` | Every node reachable from `start` (including it), as a set. `step n` gives the neighbours of `n`. | `reach (n : pick (gte 3 n) [] [(add n 1)]) 0` | `{0 1 2 3}` |
| `clumps step nodes` | Connected components: `nodes` split into groups that can reach one another. | `clumps (n : [(pick (even n) (sub n 1) (add n 1))]) [1 2 3 4]` | `[[1 2] [3 4]]` |
| `unsnarl step nodes` | Topological sort: `nodes` ordered so every edge points forwards, taking the smallest ready node first, or `Stilled` if there is a cycle. | `unsnarl (n : pick (lt 3 n) [(add n 1)] []) [3 1 2]` | `Held [1 2 3]` |

### Union-find (Link)

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `link xs` | A union-find (disjoint set) structure with every node on its own. | `link [1 2 3] \| clumped` | `[[1] [2] [3]]` |
| `bind l a b` | Join the groups holding `a` and `b`. | `bind (link [1 2 3]) 1 3 \| clumped` | `[[1 3] [2]]` |
| `bound l a b` | Light if `a` and `b` are in the same group. | `bound (bind (link [1 2 3]) 1 3) 3 1` | `Light` |
| `clumped l` | The groups, each once. | `clumped (bind (link [1 2 3 4]) 2 4)` | `[[1] [2 4] [3]]` |

### Input and other languages

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `Source` | The whole of standard input, as one piece of text. Read once, however often it is named. |  |  |
| `rask program input` | Run a program written in rask (a stack language) on some input, answering what it printed. |  |  |
| `crust program input` | Run a program written in cRust on some input. |  |  |
| `domain program input` | Run a program written in Domain on some input. |  |  |

### Games (`daes daemar`)

| Verb | What it does | Example | Gives |
|---|---|---|---|
| `play fps step draw world` | Run a real-time game: draw, read keys, step, `fps` times a second. `step world frame` answers `Woven next` or `Gentled reason`; `draw world` answers the screen. See [games.md](games.md). |  |  |
| `parley step draw world` | Run a turn-based game that waits for a key each turn; `step` gets a `Key`. |  |  |
| `blank rows cols g` | A screen (a grid of glyphs) filled with one glyph. | `blank 2 3 (paint '.' Plain) \| cells \| len` | `6` |
| `paint c hue` | One screen cell: character `c` in colour `hue`, on the terminal's own background. | `paint '@' Red` | `glyph @ Red Plain` |
| `screen text hue` | A screen made from text, one character per cell, all in one colour. | `screen "ab\ncd" Green \| rows` | `2` |
| `key frame` | What was pressed this frame, as a `Hold Key`. |  |  |
| `tick frame` | Which frame this is, counting from 0. |  |  |
| `beat n frame` | Light once every `n` frames — how slower things in a game keep their own pace. |  |  |
| `down k frame` | Light while key `k` is held down. |  |  |
| `loosed k frame` | Light on the frame key `k` is released. |  |  |
| `noise seed n` | A scrambled but repeatable non-negative number for `(seed, n)` — randomness without state. | `mod (noise 7 1) 100` | `33` |
| `wide` | The terminal's width in columns (80 under a pipe; `WEAVE_COLS` overrides). | `wide` | `80` |
| `tall` | The terminal's height in rows (24 under a pipe; `WEAVE_ROWS` overrides). | `tall` | `24` |

## 5. Constructors and keywords

**Built-in constructors:**

| | |
|---|---|
| `Light`, `Shadow` | the two `Spirit` values |
| `Held x`, `Stilled` | a `Hold` with a value, and one without |
| `Woven x`, `Gentled e` | a `Weaving` that succeeded, and one that stopped with `e` |
| `knot r c` | a grid coordinate |

**The game module's types** (`daes daemar`): `Hue` is a colour — `Plain`,
`Black`, `Red`, `Green`, `Yellow`, `Blue`, `Purple`, `Cyan`, `White`, or
`Bright h`. `Glyph` is one screen cell, `glyph c fg bg`. `Key` is `Up`, `Down`,
`Left`, `Right`, `Enter`, `Space`, `Escape` or `Stroke c`. `Sense` is what a
frame of `play` knows; read it with `key`, `tick`, `beat`, `down` and `loosed`.
[games.md](games.md) builds a game from them step by step.

**Keywords:**

| Keyword | Does |
|---|---|
| `is` (or `=`) | defines a name |
| `:` (or `gives`) | separates a lambda's parameters from its body, and a `ward` arm's pattern from its result |
| `\|` (or `through`) | pipes a value in as the last argument |
| `as f` | `\| bend f` |
| `else d` | `\| otherwise d` |
| `failing d` | `\| snag d` |
| `_` (or `this`), `that`, `former`, `latter`, `fore`, `mid`, `aft` | the hole words (§1) |
| `ward`, `glimpse` | pattern matching |
| `where` | a condition on a clause or `ward` arm |
| `weave`, `channel`, `into` | local values and functions |
| `remember` | memoise a function |
| `daes` | bring in a built-in module |
| `::` | a type signature |
