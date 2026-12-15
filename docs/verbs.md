# The Weave vocabulary

Every built-in, with its type. This file is generated — `weave verbs -md` — from
`internal/prelude/prelude.go`, which the compiler parses at start-up, so the
signatures here are the signatures the type checker uses and cannot drift from
them.

At a terminal, `weave verbs` prints the same thing, and `weave verbs Knot` filters
it — by name, by type, or by description, so searching for a type answers
"what works on one of these".

Two conventions run through the whole table, and the difference is deliberate.
**Sequence transforms are data-last**, so partial application composes with the
pipeline: `sift even` is a function still waiting for its Thread. **Keyed
collections take the collection first**, because a grid or a map is usually the
fixed thing being consulted rather than the thing flowing through. `_` bridges
the two when you want the second form in a chain: `w | get _ "a"`.

## Contents

- [Input](#input) — 1
- [Sequences](#sequences) — 94
- [Ranges](#ranges) — 7
- [Maps](#maps) — 12
- [Text](#text) — 38
- [Absence and failure](#absence-and-failure) — 5
- [Grids](#grids) — 38
- [Sets](#sets) — 9
- [Priority queues and graphs](#priority-queues-and-graphs) — 13
- [Numbers](#numbers) — 53
- [Heartstone](#heartstone) — 5
- [Other languages](#other-languages) — 3
- [Comparison](#comparison) — 6
- [Logic](#logic) — 4
- [Characters](#characters) — 6
- [Games](#games) — 13
- [Constructors](#constructors) — 27

## Input

Read once, whatever the program does with it.

| | |
|---|---|
| `Source :: Air` | **stdin, read all input** — the whole of standard input, read once, as text; `Source | lines` is the usual start |

## Sequences

`Thread a`. A chain of these fuses into a single pass with no intermediate Thread, and one that can answer early — `seek`, `first`, `any`, `all` — stops the whole chain there.

| | |
|---|---|
| `bend :: (a -> b) -> Thread a -> Thread b` | **map** — bend f xs: f applied to every element, in order. `[1 2 3] | bend inc` is `[2 3 4]` |
| `sift :: (a -> Spirit) -> Thread a -> Thread a` | **filter** — sift test xs: the elements test answers Light to, in order. `sift even [1 2 3 4]` is `[2 4]` |
| `braid :: (b -> a -> b) -> b -> Thread a -> b` | **fold, reduce** — braid f start xs: a fold from the left, f acc x for each element, beginning from start. `braid add 0 [1 2 3]` is 6 |
| `seek :: (a -> Spirit) -> Thread a -> Hold a` | **find, next(x for x in xs if …)** — seek test xs: the first element test answers Light to, as a Hold; Stilled if none does |
| `span :: Earth -> Earth -> Thread Earth` | **inclusive range, range(lo, hi + 1)** — span lo hi: the whole numbers lo to hi, both included; empty when lo > hi. `span 3 6` is `[3 4 5 6]` |
| `under :: Earth -> Thread Earth` | **range(n)** — under n: the whole numbers 0 to n-1, the positions of n things; empty when n ≤ 0 |
| `copies :: Earth -> a -> Thread a` | **replicate, [x] * n** — copies n x: a Thread of n copies of x. `repeat` lays a Thread or text end to end instead |
| `flow :: (a -> a) -> a -> Thread a` | **iterate, an infinite generator** — flow f seed: the endless Thread seed, f seed, f (f seed), …; end the chain with take, nth, seek or another verb that stops |
| `settle :: (a -> a) -> a -> a  where Eq a` | **fixed point, iterate until unchanged** — settle f x: f applied over and over until a round changes nothing, and that value |
| `leap :: Earth -> (a -> a) -> a -> a  where Eq a` | **iterate n times with cycle detection, state after 1e9 steps** — leap n f x: f applied n times to x, for any n — the states are remembered and the first repeat makes the rest a cycle. `leap 1_000_000_000 spin g` |
| `churn :: (a -> Weaving a b) -> a -> b` | **while loop with a result, run until halt** — churn step x: step applied over and over — it answers Woven next to go on, Gentled answer to stop — and that answer. The shape of an interpreter |
| `len :: a -> Earth  where Bulk a` | **len, length, size** — len xs: how many elements, for a Thread, text (in characters), Web, Circle, Pattern or Taveren |
| `empty :: a -> Spirit  where Bulk a` | **is_empty, not xs** — empty xs: Light when there is nothing in it — a Thread, text, Web, Circle, Pattern or Taveren |
| `same :: a -> a` | **identity, id, lambda x: x** — same x: x, unchanged; the function to hand a verb when nothing should change, as in `strands same xs` |
| `count :: (a -> Spirit) -> Thread a -> Earth` | **count_if, sum(1 for x in xs if …)** — count test xs: how many elements test answers Light to |
| `sum :: Thread a -> a  where Reckon a` | **sum** — sum xs: every element added up; 0 for an empty Thread |
| `prod :: Thread a -> a  where Reckon a` | **product, math.prod** — prod xs: every element multiplied together; 1 for an empty Thread |
| `sums :: Thread a -> Thread a  where Reckon a` | **cumulative sum, itertools.accumulate** — sums xs: the running totals. `sums [1 2 3]` is `[1 3 6]` |
| `prods :: Thread a -> Thread a  where Reckon a` | **cumulative product, accumulate(xs, mul)** — prods xs: the running products. `prods [1 2 3]` is `[1 2 6]` |
| `take :: Earth -> a -> a  where Ply a` | **take, xs[:n]** — take n xs: the first n elements, or the first n characters of text; all of them when there are fewer |
| `drop :: Earth -> a -> a  where Ply a` | **drop, skip, xs[n:]** — drop n xs: all but the first n elements, or characters of text |
| `takewhile :: (a -> Spirit) -> Thread a -> Thread a` | **takewhile** — takewhile test xs: the elements up to the first one test answers Shadow to |
| `dropwhile :: (a -> Spirit) -> Thread a -> Thread a` | **dropwhile, skip_while** — dropwhile test xs: everything from the first element test answers Shadow to onwards |
| `bond :: c -> d -> Thread (a, b)  where Strand c a, Strand d b` | **zip** — bond xs ys: the elements paired in order, stopping with the shorter; text is read as its characters. `bond [1 2] "ab"` is `[(1, a) (2, b)]` |
| `meld :: (a -> b -> c) -> Thread a -> Thread b -> Thread c` | **zipWith, map(f, xs, ys)** — meld f xs ys: f x y for each pair of elements in order, stopping with the shorter |
| `thread :: (a, a) -> Thread a` | **list(pair)** — thread pair: the two halves of a Twine as a two-element Thread |
| `weld :: a -> a -> a  where Ply a` | **concat, append, xs + ys** — weld ys xs: xs with ys on the end — note the order, so that `xs | weld ys` reads as it runs; a Thread or text |
| `turn :: Earth -> a -> a  where Ply a` | **rotate left, deque.rotate(-n)** — turn n xs: the elements rotated left n places, the front ones going to the back; negative n turns right |
| `wrap :: Earth -> Thread a -> Hold a` | **cyclic index, xs[i % len(xs)]** — wrap i xs: the element at position i counted round the ring, so -1 is the last; Stilled only for an empty Thread |
| `wind :: Earth -> a -> Thread a -> Thread a` | **cyclic set, xs[i % len(xs)] = x** — wind i x xs: xs with the element at position i, counted round the ring, replaced by x |
| `mend :: Earth -> a -> Thread a -> Thread a` | **set at index, xs[i] = x** — mend i x xs: xs with position i replaced by x; unchanged when there is no position i. With a field name for i, the same for that field of a declared type |
| `tuck :: Earth -> a -> Thread a -> Thread a` | **insert at index, xs.insert(i, x)** — tuck i x xs: xs with x inserted at position i (len xs puts it on the end); unchanged past that |
| `pluck :: Earth -> Thread a -> Thread a` | **remove at index, del xs[i]** — pluck i xs: xs without the element at position i; unchanged when there is none |
| `sever :: Earth -> a -> (a, a)  where Ply a` | **split_at, (xs[:n], xs[n:])** — sever n xs: (take n xs, drop n xs), for a Thread or text |
| `strands :: (a -> b) -> Thread a -> Thread (Thread a)  where Eq b` | **itertools.groupby, group consecutive runs** — strands key xs: adjacent elements with the same key gathered into runs. `strands same [1 1 2 1]` is `[[1 1] [2] [1]]` |
| `plait :: Thread a -> Thread a -> Thread a` | **interleave, round-robin** — plait xs ys: one element from each in turn, stopping with the shorter |
| `cull :: (a -> Spirit) -> Thread a -> Thread a` | **reject, filterfalse** — cull test xs: the elements test answers Shadow to — sift the other way round |
| `bendr :: (a -> b) -> Thread (Thread a) -> Thread (Thread b)` | **nested map, map over rows** — bendr f xss: f applied to every element of every inner Thread |
| `siftr :: (a -> Spirit) -> Thread (Thread a) -> Thread (Thread a)` | **nested filter, filter each row** — siftr test xss: each inner Thread filtered by test |
| `bondr :: (a -> b -> c) -> Thread (Thread a) -> Thread (Thread b) -> Thread (Thread c)` | **nested zipWith, zip rows pairwise** — bondr f xss yss: meld f over each pair of inner Threads |
| `sort :: Thread a -> Thread a  where Ord a` | **sorted, sort** — sort xs: the elements in ascending order |
| `sortby :: (a -> b) -> Thread a -> Thread a  where Ord b` | **sorted(xs, key=…), sortBy** — sortby key xs: the elements in ascending order of key x; equal keys keep their order |
| `all :: (a -> Spirit) -> Thread a -> Spirit` | **all** — all test xs: Light when test answers Light for every element; Light for an empty Thread |
| `any :: (a -> Spirit) -> Thread a -> Spirit` | **any** — any test xs: Light when test answers Light for at least one element; stops at the first |
| `none :: (a -> Spirit) -> Thread a -> Spirit` | **not any** — none test xs: Light when test answers Light for no element |
| `first :: c -> Hold e  where Strand c e` | **head, xs[0]** — first xs: the first element, or the first character of text, as a Hold; Stilled when empty |
| `second :: Thread a -> Hold a` | **xs[1]** — second xs: the second element, as a Hold; Stilled when there is none |
| `last :: c -> Hold e  where Strand c e` | **last, xs[-1]** — last xs: the last element, or the last character of text, as a Hold; Stilled when empty |
| `unwind :: a -> a  where Ply a` | **reverse, xs[::-1]** — unwind xs: the elements, or the characters of text, in reverse order |
| `unravel :: Thread (Thread a) -> Thread a` | **flatten, concat, itertools.chain** — unravel xss: a Thread of Threads flattened one level into one Thread |
| `uniq :: Thread a -> Thread a  where Eq a` | **unique, dedup keeping order, nub** — uniq xs: each distinct value once, in the order it first appears |
| `isuniq :: Thread a -> Spirit  where Eq a` | **all distinct, len(set(xs)) == len(xs)** — isuniq xs: Light when no value occurs twice |
| `enum :: c -> Thread (Earth, a)  where Strand c a` | **enumerate** — enum xs: each element paired with its position, from 0; text is read as its characters. `enum "ab"` is `[(0, a) (1, b)]` |
| `scan :: (b -> a -> b) -> b -> Thread a -> Thread b` | **scan, accumulate without the start** — scan f start xs: braid that keeps every running value, one for each element |
| `priors :: (b -> a -> b) -> b -> Thread a -> Thread b` | **scanl, accumulate(xs, f, initial=start)** — priors f start xs: scan with start kept on the front, so one longer than xs; a prefix sum is `priors add 0 xs` |
| `gentle :: (b -> a -> Weaving b c) -> b -> Thread a -> Weaving b c` | **fold with early exit, try_fold** — gentle f start xs: a fold that can stop early — f answers Woven acc to go on or Gentled result to stop — answered as a Weaving |
| `dupe :: Thread a -> Hold (Earth, Earth, a)  where Eq a` | **first repeat, cycle detection** — dupe xs: the first value seen a second time, as Held (position now, position before, value); for cycle finding |
| `high :: Thread a -> Hold a  where Ord a` | **max** — high xs: the largest element, as a Hold; Stilled when empty |
| `low :: Thread a -> Hold a  where Ord a` | **min** — low xs: the smallest element, as a Hold; Stilled when empty |
| `highidx :: Thread a -> Hold Earth  where Ord a` | **argmax** — highidx xs: the position of the largest element (the first, if tied), as a Hold |
| `lowidx :: Thread a -> Hold Earth  where Ord a` | **argmin** — lowidx xs: the position of the smallest element (the first, if tied), as a Hold |
| `seekidx :: (a -> Spirit) -> Thread a -> Hold Earth` | **find_index, index of first match** — seekidx test xs: the position of the first element test answers Light to, as a Hold |
| `siftidx :: (a -> Spirit) -> Thread a -> Thread Earth` | **indices where, positions of matches** — siftidx test xs: the positions of every element test answers Light to |
| `idxs :: a -> Thread a -> Thread Earth  where Eq a` | **all indices of x** — idxs x xs: every position x occurs at |
| `index :: c -> Web a Earth  where Strand c a, Eq a` | **{x: first index}, position lookup** — index xs: a Web from each value to the position it first occurs at; text is read as its characters |
| `squeeze :: Thread Earth -> Thread Earth` | **coordinate compression** — squeeze xs: the sorted distinct values, with one stand-in value (one more than the value before it) for each gap between neighbours. `squeeze [10 20 30]` is `[10 11 20 21 30]` |
| `twist :: Earth -> (a -> a) -> Thread a -> Thread a` | **update at index, xs[i] = f(xs[i])** — twist i f xs: xs with the element at position i put through f; unchanged when there is none. With a field name for i, the same for that field |
| `top :: Earth -> Thread a -> Thread a  where Ord a` | **nlargest, heapq.nlargest** — top n xs: the n largest elements, largest first |
| `bot :: Earth -> Thread a -> Thread a  where Ord a` | **nsmallest, heapq.nsmallest** — bot n xs: the n smallest elements, smallest first |
| `maxby :: (a -> b) -> Thread a -> Hold a  where Ord b` | **max(xs, key=…), maxBy** — maxby key xs: the element whose key is largest, as a Hold |
| `minby :: (a -> b) -> Thread a -> Hold a  where Ord b` | **min(xs, key=…), minBy** — minby key xs: the element whose key is smallest, as a Hold |
| `pairs :: Thread a -> Thread (a, a)` | **pairwise, adjacent pairs** — pairs xs: each element with the next one. `pairs [1 2 3]` is `[(1, 2) (2, 3)]`; `couples` pairs every two |
| `couples :: Thread a -> Thread (a, a)` | **combinations(xs, 2), every i < j pair** — couples xs: every pair of two elements in order, each pair once — the i < j loop |
| `cross :: Thread a -> Thread b -> Thread (a, b)` | **product(xs, ys), cartesian product** — cross xs ys: every (x, y), x varying slowest |
| `combos :: Earth -> Thread a -> Thread (Thread a)` | **combinations(xs, n)** — combos n xs: every way to choose n elements, keeping their order |
| `choices :: Thread (Thread a) -> Thread (Thread a)` | **product(*xss), cartesian product of many** — choices xss: every way to take one element from each Thread, the first varying slowest. `choices [[1 2] [3]]` is `[[1 3] [2 3]]` |
| `perms :: Thread a -> Thread (Thread a)` | **permutations** — perms xs: every ordering of the elements, in the order itertools.permutations gives them. `perms [1 2 3]` starts `[1 2 3] [1 3 2] [2 1 3]` |
| `heal :: Thread (Hold a) -> Thread a` | **catMaybes, drop the Nones** — heal hs: the Held values of a Thread of Holds, unwrapped, with the Stilled ones dropped |
| `spill :: (a -> Thread b) -> Thread a -> Thread b` | **flatMap, concatMap** — spill f xs: f applied to every element, each answering a Thread, all joined into one |
| `chunk :: Earth -> Thread a -> Thread (Thread a)` | **chunks, batched** — chunk n xs: consecutive runs of n elements; the last may be shorter |
| `windows :: Earth -> Thread a -> Thread (Thread a)` | **sliding window, windows** — windows n xs: every run of n consecutive elements, overlapping. `windows 2 [1 2 3]` is `[[1 2] [2 3]]` |
| `cleave :: (a -> Spirit) -> Thread a -> Thread (Thread a)` | **split_before, split at matches** — cleave test xs: xs cut into runs, a new run starting at each element test answers Light to |
| `pivot :: Thread (Thread a) -> Thread (Thread a)` | **transpose, zip(*rows)** — pivot xss: rows and columns swapped; a short row just leaves its column shorter |
| `group :: (a -> b) -> Thread a -> Web b (Thread a)  where Eq b` | **groupBy into a dict, defaultdict(list)** — group key xs: a Web from each key to the elements that have it, in order |
| `idx :: a -> Thread a -> Hold Earth  where Eq a` | **index, xs.index(x)** — idx x xs: the position x first occurs at, as a Hold |
| `bidx :: a -> Thread a -> Hold Earth  where Ord a` | **binary search** — bidx x xs: where x is in a sorted Thread, found by halving, as a Hold |
| `bisect :: a -> Thread a -> Earth  where Ord a` | **bisect_left, lower_bound** — bisect x xs: how many elements of a sorted Thread come before x — the place x would be inserted |
| `nth :: Earth -> c -> Hold e  where Strand c e` | **xs[i], nth** — nth i xs: the element at position i, counting from 0, or the i-th character of text, as a Hold |
| `has :: a -> Thread a -> Spirit  where Eq a` | **x in xs, contains, elem** — has x xs: Light when xs contains x |
| `glean :: (a -> Hold b) -> Thread a -> Thread b` | **filter_map, mapMaybe** — glean f xs: f applied to every element, keeping only the values that came back Held |
| `harvest :: (a -> Hold b) -> Thread a -> Weaving (Thread b) a` | **all-or-nothing map, traverse, collect into Result** — harvest f xs: glean, all or nothing — Woven with every value, or Gentled with the first element f answered Stilled to |
| `wheel :: Thread a -> Thread a` | **cycle, itertools.cycle** — wheel xs: xs over and over, endlessly; end the chain with something that stops |
| `freq :: c -> Web a Earth  where Strand c a, Eq a` | **Counter, frequency count** — freq xs: a Web from each value to how many times it occurs; text is read as its characters |
| `repeat :: Earth -> a -> a  where Ply a` | **repeat, xs * n** — repeat n xs: a Thread or text laid end to end n times. `repeat 3 "ab"` is `ababab` |

## Ranges

| | |
|---|---|
| `overlaps :: (a, a) -> (a, a) -> Spirit  where Ord a` | **ranges overlap** — overlaps a b: Light when two inclusive ranges (lo, hi) share at least one value |
| `overlapping :: (a, a) -> (a, a) -> Hold (a, a)  where Ord a` | **range intersection** — overlapping a b: the range two inclusive ranges share, as a Hold; Stilled when they do not meet |
| `within :: (a, a) -> (a, a) -> Spirit  where Ord a` | **range contains range** — within outer inner: Light when the range outer holds all of the range inner |
| `spanning :: (a, a) -> (a, a) -> (a, a)  where Ord a` | **range hull, (min lo, max hi)** — spanning a b: the smallest range holding both, gap between them included. `spanning (1, 3) (6, 8)` is `(1, 8)` |
| `holding :: (a, a) -> a -> Spirit  where Ord a` | **in range, lo <= x <= hi** — holding r x: Light when x lies inside the inclusive range r |
| `width :: (Earth, Earth) -> Earth` | **range length, hi - lo + 1** — width r: how many whole numbers the inclusive range (lo, hi) holds |
| `mesh :: Thread (Earth, Earth) -> Thread (Earth, Earth)` | **merge intervals** — mesh rs: ranges merged where they overlap or touch, in ascending order |

## Maps

`Web k v`, a hash array mapped trie. Keyed access takes the collection first, so `w | get _ k` is how it joins a pipeline.

| | |
|---|---|
| `most :: Web a Earth -> Hold a` | **most_common(1), mode** — most counts: the key with the highest count in a Web of counts (what `freq` makes), as a Hold |
| `web :: Thread (k, v) -> Web k v  where Eq k` | **dict, Map** — web pairs: a Web built from (key, value) pairs; a later pair wins over an earlier one with the same key |
| `get :: Web k v -> k -> Hold v  where Eq k` | **dict.get, lookup** — get w k: the value at key k, as a Hold. The Web comes first, so in a chain write `w | get _ k` |
| `put :: Web k v -> k -> v -> Web k v  where Eq k` | **d[k] = v, insert** — put w k v: w with key k set to v |
| `tend :: Web k v -> k -> v -> (v -> v) -> Web k v  where Eq k` | **d[k] = f(d.get(k, default)), Counter[k] += 1** — tend w k d f: w with the value at key k put through f, starting from d when k is not there. A counter is `tend w k 0 inc` |
| `known :: Web k v -> k -> Spirit  where Eq k` | **k in d, containsKey** — known w k: Light when key k is in the Web |
| `forget :: Web k v -> k -> Web k v  where Eq k` | **del d[k], remove** — forget w k: w without key k |
| `keys :: Web k v -> Thread k` | **sorted(d.keys())** — keys w: every key, in ascending order |
| `vals :: Web k v -> Thread v` | **values, in key order** — vals w: every value, in the order of the keys |
| `items :: Web k v -> Thread (k, v)` | **items, entries, in key order** — items w: every (key, value) pair, in ascending order of key |
| `merge :: Web k v -> Web k v -> Web k v  where Eq k` | **{**a, **b}, dict merge** — merge a b: every entry of both Webs; where both have a key, b's value wins |
| `mapvals :: (v -> w) -> Web k v -> Web k w  where Eq k` | **map over values, {k: f(v) for …}** — mapvals f w: w with f applied to every value, the keys unchanged |

## Text

`Air`. Text is a `Bulk` type, so `len` counts its characters.

| | |
|---|---|
| `contains :: Air -> Air -> Spirit` | **substring test, needle in text** — contains needle text: Light when needle appears in text |
| `mark :: Air -> Air -> Hold Earth` | **find, indexOf** — mark needle text: where needle first begins, in characters, as a Hold |
| `marks :: Air -> Air -> Thread Earth` | **find all, non-overlapping** — marks needle text: every place needle begins, each after the last one ends, so `len` counts how many times |
| `allmarks :: Air -> Air -> Thread Earth` | **find all, overlapping** — allmarks needle text: every place needle begins, overlapping ones included |
| `like :: Air -> Air -> Spirit` | **regex test, re.search** — like pattern text: Light when the regular expression matches anywhere; write the pattern as a literal so the compiler can check it |
| `snare :: Air -> Air -> Hold Air` | **regex match, re.search(…).groups()** — snare pattern text: the first match of a regular expression, as a Hold — the text matched, or with two or more capture groups a Twine of them |
| `snares :: Air -> Air -> Thread Air` | **regex find all, re.findall** — snares pattern text: every match of a regular expression, each shaped the way `snare` shapes one |
| `earths :: Air -> Thread Earth` | **all integers in text, re.findall(r'-?\d+')** — earths text: every whole number written in the text, minus signs included. `earths "x=3, y=-2"` is `[3 -2]`; use `spans` for `11-22` |
| `spans :: Air -> Thread (Earth, Earth)` | **all a-b ranges in text** — spans text: every range written a-b in the text, as (a, b) pairs |
| `waters :: Air -> Thread Water` | **all decimal numbers in text** — waters text: every decimal number written in the text |
| `lines :: Air -> Thread Air` | **splitlines** — lines text: the text split into lines |
| `words :: Air -> Thread Air` | **split(), split on whitespace** — words text: the text split on runs of whitespace |
| `carve :: Air -> Air -> Thread Air` | **split on any of several characters** — carve seps text: the pieces between any of the characters in seps, empty pieces dropped |
| `fires :: Air -> Thread Fire` | **list(text), chars** — fires text: the characters of the text, as a Thread of Fire |
| `spell :: Thread Fire -> Air` | **''.join(chars)** — spell cs: a Thread of Fire back into text — the other half of `fires` |
| `hex :: Thread Earth -> Air` | **bytes(xs).hex(), hexlify** — hex bytes: each element as two lower-case hex digits, the way a hash is written. `hex [64 7 255]` is `4007ff` |
| `blocks :: Air -> Thread Air` | **split('\n\n'), paragraphs** — blocks text: the text split on blank lines, the paragraphs of an input |
| `split :: Air -> Air -> Thread Air` | **split(sep)** — split sep text: the text split at every sep; `split "" text` gives one piece per character |
| `join :: Air -> Thread Air -> Air` | **sep.join(pieces)** — join sep pieces: the pieces of text joined with sep between them |
| `scour :: Air -> Air` | **strip, trim** — scour text: the text with whitespace trimmed from both ends |
| `air :: a -> Air  where Show a` | **str, toString, show** — air x: any value as text, the way it prints |
| `peek :: a -> a  where Show a` | **dbg!, Debug.trace, print and pass through** — peek x: x, unchanged, after printing it to standard error — for looking inside a running loop. Two peeks in parts of an expression that do not depend on each other may print in either order |
| `earth :: Air -> Hold Earth` | **int(text), parseInt** — earth text: the whole number the text spells, as a Hold; Stilled when it spells none |
| `water :: Air -> Hold Water` | **float(text), parseFloat** — water text: the decimal number the text spells, as a Hold |
| `fire :: Air -> Hold Fire` | **a one-character string as a char** — fire text: the one character of a one-character text, as a Hold |
| `upper :: Air -> Air` | **upper** — upper text: the text in upper case |
| `lower :: Air -> Air` | **lower** — lower text: the text in lower case |
| `padl :: Earth -> Fire -> Air -> Air` | **rjust, padStart** — padl width fill text: the text with fill added on the left up to width characters |
| `padr :: Earth -> Fire -> Air -> Air` | **ljust, padEnd** — padr width fill text: the text with fill added on the right up to width characters |
| `starts :: Air -> Air -> Spirit` | **startswith** — starts prefix text: Light when text begins with prefix |
| `ends :: Air -> Air -> Spirit` | **endswith** — ends suffix text: Light when text ends with suffix |
| `cutstart :: Air -> Air -> Air` | **removeprefix** — cutstart prefix text: text without prefix at the front, if it is there |
| `cutend :: Air -> Air -> Air` | **removesuffix** — cutend suffix text: text without suffix at the end, if it is there |
| `replace :: Air -> Air -> Air -> Air` | **replace** — replace old new text: text with every old replaced by new |
| `delve :: Air -> Air -> Hold (Thread Air)` | **scanf, parse with a template** — delve shape text: the runs of text where shape has `{}`, as a Hold of a Thread, when everything else matches exactly; Stilled when it does not |
| `base :: Earth -> Earth -> Air` | **format in base b, bin / hex / toString(radix)** — base b n: n written in base b, from 2 to 36. `base 2 5` is `101` |
| `unbase :: Earth -> Air -> Hold Earth` | **int(text, b)** — unbase b text: the number text spells in base b, as a Hold |
| `md5 :: Air -> Air` | **hashlib.md5(…).hexdigest()** — md5 text: the MD5 hash of the text's bytes, as 32 lower-case hex digits |

## Absence and failure

`Hold a` is `Held a | Stilled` and `Weaving a e` is `Woven a | Gentled e`. There is no null: the compiler makes you handle the empty case.

| | |
|---|---|
| `otherwise :: a -> Hold a -> a` | **unwrap_or, fromMaybe, x if x is not None else d** — otherwise d h: the value inside a Hold, or d when it is Stilled, worked out only then. `h else d` is the same thing |
| `holds :: Hold a -> Spirit` | **is_some, isJust, x is not None** — holds h: Light when a Hold has a value |
| `woven :: Weaving a e -> Spirit` | **is_ok, isRight** — woven w: Light when a Weaving came back Woven rather than Gentled |
| `rescue :: a -> Weaving a e -> a` | **unwrap_or on a Result, fromRight** — rescue d w: the value a Weaving was Woven with, or d when it was Gentled |
| `snag :: e -> Weaving a e -> e` | **the error or a default, fromLeft** — snag d w: the value a Weaving was Gentled with, or d when it was Woven. `w failing d` is the same thing |

## Grids

`Pattern a`, indexed by `Knot`. A grid threaded through a loop is updated in place rather than copied.

| | |
|---|---|
| `pattern :: Air -> Pattern Fire` | **grid of characters, [list(l) for l in lines]** — pattern text: a grid of characters, one row per line; `Source | pattern` reads a puzzle's grid |
| `weft :: a -> Thread (Thread a) -> Pattern a` | **2D array from rows, padded** — weft fill rows: a grid from a Thread of rows, short rows padded with fill |
| `warp :: (Knot -> a) -> Earth -> Earth -> Pattern a` | **build a grid, [[f(r, c) for c …] for r …]** — warp f rows cols: a rows × cols grid whose cell at each knot k is f k |
| `spin :: Pattern a -> Pattern a` | **rotate the grid 90° clockwise** — spin g: the grid turned a quarter clockwise |
| `mirror :: Pattern a -> Pattern a` | **flip left to right, fliplr** — mirror g: the grid flipped left to right |
| `cell :: Pattern a -> Knot -> Hold a` | **grid[r][c], safe get** — cell g k: the value at knot k, as a Hold; Stilled off the edge. The grid comes first |
| `place :: Pattern a -> Knot -> a -> Pattern a` | **grid[r][c] = v** — place g k v: the grid with the cell at k set to v; unchanged off the edge |
| `cellwise :: (a -> b) -> Pattern a -> Pattern b` | **map over every cell** — cellwise f g: f applied to every cell, the shape kept |
| `knots :: Pattern a -> Thread Knot` | **every coordinate, product(range(h), range(w))** — knots g: every coordinate of the grid, in reading order |
| `tallies :: Pattern a -> Pattern a  where Reckon a` | **2D prefix sums, summed-area table** — tallies g: a summed-area table — each cell the total of the box from the top-left corner to it |
| `tallied :: Pattern a -> Knot -> Knot -> a  where Reckon a` | **rectangle sum query** — tallied t a b: the total over the inclusive box from knot a to knot b, read from a `tallies` grid in constant time |
| `cells :: Pattern a -> Thread a` | **flatten the grid** — cells g: every value, in reading order (row by row) |
| `sited :: Pattern a -> a -> Hold Knot  where Eq a` | **find a value's coordinate** — sited g v: the first knot holding v, in reading order, as a Hold |
| `sites :: Pattern a -> a -> Thread Knot  where Eq a` | **find every coordinate holding a value** — sites g v: every knot holding v, in reading order |
| `rows :: Pattern a -> Earth` | **height, len(grid)** — rows g: how many rows the grid has |
| `cols :: Pattern a -> Earth` | **width, len(grid[0])** — cols g: how many columns the grid has |
| `shape :: Pattern a -> (Earth, Earth)` | **shape, (height, width)** — shape g: (rows, cols) |
| `inb :: Pattern a -> Knot -> Spirit` | **in bounds** — inb g k: Light when knot k is inside the grid |
| `nb4 :: Pattern a -> Knot -> Thread a` | **values of the 4 neighbours** — nb4 g k: the values of the up to four orthogonal neighbours of k inside the grid |
| `nb8 :: Pattern a -> Knot -> Thread a` | **values of the 8 neighbours** — nb8 g k: the values of the up to eight surrounding neighbours of k inside the grid |
| `around4 :: Pattern a -> Knot -> Thread Knot` | **coordinates of the 4 neighbours** — around4 g k: the knots of the up to four orthogonal neighbours of k inside the grid |
| `around8 :: Pattern a -> Knot -> Thread Knot` | **coordinates of the 8 neighbours** — around8 g k: the knots of the up to eight surrounding neighbours of k inside the grid |
| `row :: Knot -> Earth` | **r, y** — row k: the row of a knot |
| `col :: Knot -> Earth` | **c, x** — col k: the column of a knot |
| `dirs4 :: Thread Knot` | **the 4 directions, [(-1,0), (1,0), (0,-1), (0,1)]** — dirs4: the four unit steps as knots, in the order up, down, left, right |
| `dirs8 :: Thread Knot` | **the 8 directions** — dirs8: the eight unit steps as knots |
| `mdist :: Knot -> Knot -> Earth` | **Manhattan distance** — mdist a b: the Manhattan distance between two knots |
| `hexdist :: Knot -> Knot -> Earth` | **hex grid distance, cube distance** — hexdist a b: how many steps apart two cells of a hex grid are, in axial coordinates (see `hexnear`) |
| `hexnear :: Knot -> Thread Knot` | **hex grid neighbours, axial coordinates** — hexnear k: the six neighbours of a hex cell in axial coordinates — the steps (-1,0) (1,0) (0,-1) (0,1) (-1,1) (1,-1) |
| `shift :: Knot -> Knot -> Knot` | **vector add, (r + dr, c + dc)** — shift d k: knot k moved by the step d (the two added as vectors) |
| `kscale :: Earth -> Knot -> Knot` | **vector scale, (n * r, n * c)** — kscale n k: both parts of a knot multiplied by n, a direction turned into a distance |
| `extent :: Thread Knot -> Hold (Knot, Knot)` | **bounding box** — extent ks: the bounding box of some knots, as a Hold of (top-left, bottom-right) |
| `turns :: Thread Knot -> Thread (Thread Knot)` | **every rotation and reflection of a shape** — turns ks: every distinct orientation of a sparse shape — rotations and mirror images — each anchored at `knot 0 0` |
| `spread :: (a -> a -> Spirit) -> Pattern a -> Knot -> Pattern Earth` | **BFS distances over a grid, dist = [[-1]*w for _ in g]** — spread walk g start: a grid of how many orthogonal steps each cell is from start, -1 where it cannot be reached, so `gte 0` keeps the cells reached; a step from one cell to the next is allowed when walk gives Light for their two values. Breadth first on the grid itself, much faster than `reach` over knots |
| `cast :: Pattern a -> Knot -> Knot -> Thread Knot` | **ray, line of sight** — cast g k d: the knots along a ray from k in direction d, not counting k, up to the edge |
| `patches :: Earth -> Pattern a -> Pattern (Pattern a)` | **every n×n sub-grid** — patches n g: every n × n square of the grid, in reading order |
| `area :: Thread Knot -> Earth` | **shoelace formula** — area loop: the area inside a closed loop of corner knots, by the shoelace formula |
| `enclose :: Thread Knot -> Earth` | **interior points, Pick's theorem** — enclose loop: how many whole cells lie strictly inside a closed loop, by Pick's theorem |

## Sets

`Circle a`, sharing the map's trie.

| | |
|---|---|
| `circle :: Thread a -> Circle a  where Eq a` | **set** — circle xs: a Circle of the elements |
| `member :: Circle a -> a -> Spirit  where Eq a` | **x in s, contains** — member c x: Light when x is in the Circle. The Circle comes first |
| `insert :: Circle a -> a -> Circle a  where Eq a` | **s.add(x)** — insert c x: the Circle with x added |
| `remove :: Circle a -> a -> Circle a  where Eq a` | **s.discard(x)** — remove c x: the Circle without x |
| `members :: Circle a -> Thread a` | **sorted(s)** — members c: every value, in ascending order |
| `union :: Circle a -> Circle a -> Circle a  where Eq a` | **s | t, union** — union a b: everything in either Circle |
| `inter :: Circle a -> Circle a -> Circle a  where Eq a` | **s & t, intersection** — inter a b: everything in both Circles |
| `diff :: Circle a -> Circle a -> Circle a  where Eq a` | **s - t, difference** — diff a b: everything in a that is not in b |
| `covers :: Circle a -> Circle a -> Spirit  where Eq a` | **issuperset** — covers outer inner: Light when every member of inner is also in outer |

## Priority queues and graphs

`Taveren a` is a leftist heap. Every graph verb here takes the same thing — a function from a place to the steps out of it — which works on an implicit graph, a grid or a state machine, as readily as on one you built. An explicit graph is a `Web k (Thread k)`, which `group` and `mapvals` make in a line.

| | |
|---|---|
| `taveren :: Thread a -> Taveren a  where Ord a` | **priority queue, heapq.heapify** — taveren xs: a priority queue of the elements, smallest first |
| `push :: Taveren a -> a -> Taveren a  where Ord a` | **heappush** — push q x: the queue with x added |
| `pop :: Taveren a -> Hold (a, Taveren a)  where Ord a` | **heappop** — pop q: the smallest value and the rest of the queue, as a Hold of a Twine; Stilled when empty |
| `skim :: (a -> Thread (Earth, a)) -> a -> Web a Earth  where Ord a` | **Dijkstra, distances from a source** — skim step start: a Web from every node reachable from start to the cheapest cost of reaching it; step n gives the (cost, next) roads out of n |
| `reach :: (a -> Thread a) -> a -> Circle a  where Eq a` | **BFS / flood fill, everything reachable** — reach step start: every node reachable from start, start included, as a Circle; step n gives the nodes next to n |
| `waygate :: (a -> Thread (Earth, a)) -> a -> (a -> Spirit) -> Hold (Thread a)  where Ord a` | **Dijkstra shortest path** — waygate step start done: the cheapest path, as a Thread of nodes, from start to the first node done answers Light to, as a Hold; for one goal, done is `(eq goal)` |
| `foretell :: (a -> Thread (Earth, a)) -> (a -> Earth) -> a -> (a -> Spirit) -> Hold (Earth, Thread a)  where Ord a` | **A* search** — foretell step guess start done: waygate guided by guess n, an estimate of the cost left from n that must never be too high; answers Held (cost, path) |
| `clumps :: (a -> Thread a) -> Thread a -> Thread (Thread a)  where Eq a` | **connected components** — clumps step nodes: the nodes split into groups that can reach one another |
| `link :: Thread a -> Link a  where Eq a` | **union-find, disjoint set** — link xs: a union-find structure with every node in a group of its own |
| `bind :: Link a -> a -> a -> Link a  where Eq a` | **union** — bind l a b: l with the groups holding a and b joined |
| `bound :: Link a -> a -> a -> Spirit  where Eq a` | **find(a) == find(b), same set** — bound l a b: Light when a and b are in the same group |
| `clumped :: Link a -> Thread (Thread a)` | **the disjoint sets** — clumped l: the groups, each once, in the order their first member was given |
| `unsnarl :: (a -> Thread a) -> Thread a -> Hold (Thread a)  where Eq a` | **topological sort** — unsnarl step nodes: the nodes ordered so every road step gives points forwards, as a Hold; Stilled when there is a cycle. When several could come next the smallest goes first, so letters come out in the alphabetically first order |

## Numbers

There are no operators anywhere in Weave: arithmetic is these verbs. The `Reckon` Talent is Earth, Water and Heartstone; `Whole` is Earth and Heartstone, which is what `mod`, `gcd` and `even` ask for.

| | |
|---|---|
| `add :: a -> a -> a  where Reckon a` | **a + b** — add a b: a + b, for Earths, Waters or Heartstones |
| `sub :: a -> a -> a  where Reckon a` | **a - b** — sub a b: a − b. `sub 10 4` is 6; to take n off in a chain, `sub _ n` |
| `mul :: a -> a -> a  where Reckon a` | **a * b** — mul a b: a × b |
| `div :: a -> a -> a  where Reckon a` | **a // b for whole numbers, a / b for decimals** — div a b: a ÷ b, rounding down (towards minus infinity) for Earths; an Earth divided by zero is 0 |
| `mod :: a -> a -> a  where Whole a` | **a % b (Python's: never negative for positive b)** — mod a b: the remainder of a ÷ b, with the sign of b, so `mod x n` is in 0 … n−1 for positive n; `mod x 0` is 0 |
| `gcd :: a -> a -> a  where Whole a` | **gcd** — gcd a b: the greatest common divisor |
| `solve :: Pattern Earth -> Weaving (Thread Earth) (Thread Earth, Thread Earth, Thread (Thread Earth))` | **Gaussian elimination, integer linear system** — solve m: the whole-number solutions of a linear system written as an augmented matrix — Woven with the one solution, or Gentled with a point and the directions when there are many |
| `lcm :: a -> a -> a  where Whole a` | **lcm** — lcm a b: the least common multiple |
| `modpow :: Earth -> Earth -> Earth -> Earth` | **pow(base, exp, m)** — modpow base exp m: base to the power exp, modulo m, without overflowing |
| `mulmod :: Earth -> Earth -> Earth -> Earth` | **a * b % m without overflow, mulmod** — mulmod a b m: a × b modulo m, worked out without overflowing however large a and b are |
| `brink :: (Earth -> Spirit) -> Earth -> Earth -> Hold Earth` | **binary search on the answer, partition_point, lower_bound with a predicate** — brink test lo hi: the smallest n from lo to hi that test answers Light to, found by halving — test must answer Shadow and then Light, never back; Stilled when test hi is Shadow |
| `minv :: Earth -> Earth -> Hold Earth` | **modular inverse, pow(a, -1, m)** — minv a m: the x with a × x ≡ 1 modulo m, as a Hold; Stilled when there is none |
| `crt :: Thread (Earth, Earth) -> Hold (Earth, Earth)` | **Chinese remainder theorem** — crt rems: the smallest number leaving each (remainder, modulus), and the combined modulus, as a Hold |
| `isprime :: Earth -> Spirit` | **is_prime** — isprime n: Light when n is prime |
| `primes :: Thread Earth` | **prime generator, sieve** — primes: the endless Thread 2, 3, 5, 7, …; end the chain with something that stops |
| `factors :: Earth -> Thread Earth` | **prime factorisation** — factors n: the prime factors of n, smallest first, each as often as it divides; none below 2. `factors 12` is `[2 2 3]` |
| `divisors :: Earth -> Thread Earth` | **divisors** — divisors n: every number that divides n, 1 and n included, smallest first; none below 1 |
| `inc :: a -> a  where Reckon a` | **x + 1** — inc x: x + 1 |
| `dec :: a -> a  where Reckon a` | **x - 1** — dec x: x − 1 |
| `abs :: a -> a  where Reckon a` | **abs** — abs x: x without its sign |
| `neg :: a -> a  where Reckon a` | **-x** — neg x: −x. There are no negative literals: write `neg 5` |
| `min :: a -> a -> a  where Ord a` | **min(a, b)** — min a b: the smaller of two values |
| `max :: a -> a -> a  where Ord a` | **max(a, b)** — max a b: the larger of two values |
| `even :: a -> Spirit  where Whole a` | **n % 2 == 0** — even n: Light when n is even |
| `odd :: a -> Spirit  where Whole a` | **n % 2 == 1** — odd n: Light when n is odd |
| `divby :: a -> a -> Spirit  where Whole a` | **n % d == 0** — divby d n: Light when n is divisible by d — the divisor comes first, so `sift (divby 3)` keeps the multiples of 3 |
| `sign :: a -> Earth  where Reckon a` | **sign, signum** — sign x: −1, 0 or 1 |
| `sqrt :: a -> Water  where Reckon a` | **sqrt** — sqrt x: the square root, as a Water |
| `cbrt :: a -> Water  where Reckon a` | **cbrt, x ** (1/3)** — cbrt x: the cube root, as a Water |
| `sin :: a -> Water  where Reckon a` | **sin** — sin x: the sine of x radians, as a Water |
| `cos :: a -> Water  where Reckon a` | **cos** — cos x: the cosine of x radians, as a Water |
| `tan :: a -> Water  where Reckon a` | **tan** — tan x: the tangent of x radians, as a Water |
| `log :: a -> Water  where Reckon a` | **ln, math.log** — log x: the natural logarithm, as a Water; −inf at 0 and nan below it |
| `log2 :: a -> Water  where Reckon a` | **log2** — log2 x: the base-2 logarithm, as a Water |
| `log10 :: a -> Water  where Reckon a` | **log10** — log10 x: the base-10 logarithm, as a Water |
| `ceil :: a -> Earth  where Reckon a` | **ceil** — ceil x: x rounded up to an Earth |
| `floor :: a -> Earth  where Reckon a` | **floor** — floor x: x rounded down to an Earth |
| `round :: a -> Earth  where Reckon a` | **round (halves away from zero)** — round x: x rounded to the nearest Earth, halves away from zero |
| `clamp :: a -> a -> a -> a  where Ord a` | **clamp, max(lo, min(hi, x))** — clamp lo hi x: x held between lo and hi |
| `pow :: a -> a -> a  where Reckon a` | **a ** b, pow** — pow base exp: base to the power exp |
| `bor :: Earth -> Earth -> Earth` | **a | b** — bor a b: bitwise or |
| `band :: Earth -> Earth -> Earth` | **a & b** — band a b: bitwise and |
| `popcount :: Earth -> Earth` | **popcount, bit_count, bin(n).count('1')** — popcount n: how many bits of n are 1 (of its 64-bit two's complement form, for a negative n) |
| `bxor :: Earth -> Earth -> Earth` | **a ^ b** — bxor a b: bitwise exclusive or |
| `bnot :: Earth -> Earth` | **~x** — bnot x: bitwise not |
| `shl :: Earth -> Earth -> Earth` | **x << n** — shl n x: x shifted left n bits — the amount comes first |
| `shr :: Earth -> Earth -> Earth` | **x >> n** — shr n x: x shifted right n bits — the amount comes first |
| `pi :: Water` | **math.pi** — pi: π, as a Water |
| `e :: Water` | **math.e** — e: Euler's number, as a Water |
| `inf :: Water` | **math.inf** — inf: positive infinity, as a Water |
| `nan :: Water` | **math.nan** — nan: the Water that is not a number, what `div 0.0 0.0` answers |
| `isnan :: Water -> Spirit` | **math.isnan** — isnan x: Light when x is nan — the only way to ask, since `eq nan nan` is Shadow |
| `isinf :: Water -> Spirit` | **math.isinf** — isinf x: Light when x is an infinity of either sign |

## Heartstone

`Heartstone` is the whole number of any size, for the answer an Earth would overflow on. Every arithmetic verb takes one, and a number literal is one wherever the types say so — even one too long for an Earth. It is a type of its own, so an Earth is still sixty-four bits and costs what it did.

| | |
|---|---|
| `hearten :: Earth -> Heartstone` | **BigInt(n), Python's int that never overflows** — hearten n: n as a Heartstone, the whole number of any size. Every arithmetic verb works on one, so `hearten 2 | pow _ 200` is all 61 digits of it |
| `earthen :: Heartstone -> Hold Earth` | **Number(big) when it fits, i64::try_from** — earthen h: h as an Earth, as a Hold; Stilled when it is too large for one |
| `heartstone :: Air -> Hold Heartstone` | **BigInt("123…"), int(s) for a long s** — heartstone text: the whole number the text spells, of any length, as a Hold; Stilled when it spells none. A sign in front is allowed |
| `heartdigits :: Heartstone -> Thread Earth` | **[int(c) for c in str(n)]** — heartdigits h: the decimal digits of h, most significant first, sign dropped. `heartdigits (hearten 307)` is `[3 0 7]` |
| `heartbits :: Heartstone -> Thread Earth` | **bin(n)[2:]** — heartbits h: the binary digits of h, most significant first, sign dropped; `[0]` for 0 |

## Other languages

| | |
|---|---|
| `rask :: Air -> Air -> Weaving Air Air` | **run a rask program** — rask program input: run a rask program on the input; Woven with what it printed, Gentled with its error |
| `crust :: Air -> Air -> Weaving Air Air` | **run a cRust program** — crust program input: run a cRust program on the input; Woven with what it printed, Gentled with its error |
| `domain :: Air -> Air -> Weaving Air Air` | **run a Domain program** — domain program input: run a Domain program on the input; Woven with what it printed, Gentled with its error |

## Comparison

`Eq` and `Ord` are Talents, so these work on anything that has them — including a type you declared, which derives both.

| | |
|---|---|
| `eq :: a -> a -> Spirit  where Eq a` | **a == b** — eq a b: Light when the two values are equal; works on anything with Eq, your own types included |
| `neq :: a -> a -> Spirit  where Eq a` | **a != b** — neq a b: Light when the two values differ |
| `lt :: a -> a -> Spirit  where Ord a` | **x < b (as `lt b x`)** — lt b a: Light when a < b — the value tested comes last, so `sift (lt 3)` keeps what is under 3 |
| `lte :: a -> a -> Spirit  where Ord a` | **x <= b (as `lte b x`)** — lte b a: Light when a ≤ b — the value tested comes last |
| `gt :: a -> a -> Spirit  where Ord a` | **x > b (as `gt b x`)** — gt b a: Light when a > b — the value tested comes last, so `sift (gt 0)` keeps the positives |
| `gte :: a -> a -> Spirit  where Ord a` | **x >= b (as `gte b x`)** — gte b a: Light when a ≥ b — the value tested comes last |

## Logic

`Spirit` is `Light` and `Shadow`. `pick` is the conditional, and evaluates only the branch it takes.

| | |
|---|---|
| `and :: Spirit -> Spirit -> Spirit` | **a and b, &&** — and a b: Light when both are; b is looked at only when a is Light |
| `or :: Spirit -> Spirit -> Spirit` | **a or b, ||** — or a b: Light when either is; b is looked at only when a is Shadow |
| `not :: Spirit -> Spirit` | **not a, !** — not a: the opposite |
| `pick :: Spirit -> a -> a -> a` | **if / else, a if c else b, c ? a : b** — pick c a b: a when c is Light, b otherwise; only the one chosen is worked out |

## Characters

`Fire`.

| | |
|---|---|
| `isdigit :: Fire -> Spirit` | **isdigit** — isdigit c: Light when the character is 0–9 |
| `isalpha :: Fire -> Spirit` | **isalpha** — isalpha c: Light when the character is a letter |
| `isspace :: Fire -> Spirit` | **isspace** — isspace c: Light when the character is whitespace |
| `ord :: Fire -> Earth` | **ord, charCodeAt** — ord c: the character's code point |
| `spark :: Earth -> Fire` | **chr, fromCharCode** — spark n: the character with code point n |
| `digit :: Fire -> Hold Earth` | **int(c) for a digit, digitToInt** — digit c: the value of a digit character, as a Hold; Stilled for anything else |

## Games

**Needs `daes daemar` at the top of the file** — these are not in scope without it. The module owns the loop: you write a `step` and a `draw` that are ordinary pure functions, and one verb runs them. A `step` answers `Woven world` to carry on and `Gentled reason` to stop, and a screen is a `Pattern Glyph`, so `place` writes one cell and `warp` lays a whole screen out.

| | |
|---|---|
| `play :: Earth -> (w -> Sense -> Weaving w Air) -> (w -> Pattern Glyph) -> w -> Air` | **a game loop at a fixed frame rate** — play fps step draw world: run a game at fps frames a second. Each frame calls step world sense (Woven next world to go on, Gentled reason to stop) and shows draw of the result |
| `parley :: (w -> Key -> Weaving w Air) -> (w -> Pattern Glyph) -> w -> Air` | **a turn-based game loop** — parley step draw world: run a turn-based game. It waits for a key, calls step world key (Woven to go on, Gentled to stop) and shows draw of the result |
| `key :: Sense -> Hold Key` | **the key pressed this frame** — key s: the key pressed this frame as a Hold; Stilled on a frame with no key |
| `tick :: Sense -> Earth` | **frame counter** — tick s: the number of this frame, counting from 0 |
| `beat :: Earth -> Sense -> Spirit` | **every n frames, tick % n == 0** — beat n s: Light on every nth frame (when tick s is a multiple of n), to move something slower than the frame rate; never when n ≤ 0 |
| `down :: Key -> Sense -> Spirit` | **is the key held** — down k s: Light while key k is held down, not only on the frame it was first pressed |
| `loosed :: Key -> Sense -> Spirit` | **was the key released** — loosed k s: Light on the frame key k is let go |
| `noise :: Earth -> Earth -> Earth` | **deterministic random number, a hash** — noise seed n: a non-negative number that looks random, always the same for the same seed and n. `noise 7 (tick s)` gives a new one each frame |
| `wide :: Earth` | **terminal width** — wide: the terminal's width in columns, read once at start-up; 80 under a pipe, or WEAVE_COLS if set |
| `tall :: Earth` | **terminal height** — tall: the terminal's height in rows, read once at start-up; 24 under a pipe, or WEAVE_ROWS if set |
| `blank :: Earth -> Earth -> Glyph -> Pattern Glyph` | **a new screen buffer** — blank height breadth g: a screen of that size with every cell g, to place glyphs on |
| `paint :: Fire -> Hue -> Glyph` | **a coloured character** — paint c hue: the glyph c in that colour, with the terminal's own background (glyph c hue Plain) |
| `screen :: Air -> Hue -> Pattern Glyph` | **text as a screen buffer** — screen text hue: a screen with one line of text per row and one Fire per cell, all in hue; short lines are padded with spaces |

## Constructors

How a value of a built-in sum type is made, and how a pattern takes it apart.

| | | |
|---|---|---|
| `Light :: Spirit` | `Spirit` | **true** — truth |
| `Shadow :: Spirit` | `Spirit` | **false** — falsehood |
| `Held :: a -> Hold a` | `Hold` | **Some, Just** — a value that is present |
| `Stilled :: Hold a` | `Hold` | **None, Nothing, null** — nothing here: Weave's answer to null |
| `Woven :: a -> Weaving a e` | `Weaving` | **Ok, Right** — a successful result |
| `Gentled :: e -> Weaving a e` | `Weaving` | **Err, Left** — a failed result, with a reason |
| `knot :: Earth -> Earth -> Knot` | `Knot` | **a (row, col) point** — a grid coordinate |
| `Plain :: Hue` | `Hue` | **the default terminal colour** — the terminal's own colour, whatever it is |
| `Black :: Hue` | `Hue` | **black** — black |
| `Red :: Hue` | `Hue` | **red** — red |
| `Green :: Hue` | `Hue` | **green** — green |
| `Yellow :: Hue` | `Hue` | **yellow** — yellow |
| `Blue :: Hue` | `Hue` | **blue** — blue |
| `Purple :: Hue` | `Hue` | **magenta** — purple |
| `Cyan :: Hue` | `Hue` | **cyan** — cyan |
| `White :: Hue` | `Hue` | **white** — white |
| `Bright :: Hue -> Hue` | `Hue` | **the bright variant of a colour** — the same colour, brighter |
| `glyph :: Fire -> Hue -> Hue -> Glyph` | `Glyph` | **a screen cell: character, colour, background** — one cell of the screen: a Fire, its colour, and what is behind it |
| `Up :: Key` | `Key` | **up arrow** — the up arrow |
| `Down :: Key` | `Key` | **down arrow** — the down arrow |
| `Left :: Key` | `Key` | **left arrow** — the left arrow |
| `Right :: Key` | `Key` | **right arrow** — the right arrow |
| `Enter :: Key` | `Key` | **return key** — the return key |
| `Space :: Key` | `Key` | **space bar** — the space bar |
| `Escape :: Key` | `Key` | **escape key** — the escape key |
| `Stroke :: Fire -> Key` | `Key` | **a character key** — an ordinary character |
| `sense :: Hold Key -> Earth -> Sense` | `Sense` | **what a frame knows** — what a frame knows: the key, and which frame it is |

## Special forms

One name the checker handles itself, because it does not have an ordinary type.

| | |
|---|---|
| `Source :: Air` | the program's input, read once |
