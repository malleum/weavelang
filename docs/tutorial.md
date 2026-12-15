# Weave, from the beginning

This assumes you have written a little Haskell or Elm or OCaml at some point and
liked it, but could not currently write out the definition of a fold from
memory. Nothing here relies on remembering that. Every idea is introduced with a
program you can run.

Every code block below is a complete program — you can paste any of them into a
file and run it — and they are all compiled by the test suite, so none of them
can quietly stop working.

```sh
weave run hello.weave          # compile and run, with stdin as the input
weave hello.weave              # the same thing
weave repl                     # try things out
weave verbs Knot               # what works on coordinates?
```

---

## 1. A program is some definitions and some answers

Every bare expression in the file is printed, in the order it was written.
Anything bound to a name stays quiet.

```weave
answer is 42

answer
```

```
42
```

There is no `main`, no `print`, no `return`. If you want to see something,
leave it bare.

That is why an Advent of Code file is usually one binding for the input and two
bare chains for the two parts:

```weave
digits is [3 1 4 1 5]

digits through sum

digits through prod
```

```
14
60
```

Definitions can come in any order — this is the same program:

```weave
answer

answer is 42
```

`is` binds. So does `=`, if you prefer, but `is` is idiomatic and `weave fmt`
will rewrite `=` to `is`.

---

## 2. There are no operators

None. Not one. Arithmetic is verbs:

```weave
add 2 3
```

```
5
```

```weave
mul (add 2 3) (sub 10 4)
```

```
30
```

That looks like a lot of brackets, and it would be if you wrote everything this
way. You mostly will not — see §4.

The reason for it is that the symbols you *do* type are then free to mean
something structural. In Weave the only punctuation you use often is `|`, `is`
and `:`.

The full arithmetic vocabulary is `add sub mul div mod`, plus `abs neg min max
gcd lcm pow sqrt` and the rest. `weave verbs Numbers` lists them.

Two rules are worth knowing before you meet them.

**Division rounds down, and the remainder takes the sign of the divisor.** That
is Python's rule, not C's, and the difference shows the moment a number goes
negative:

```weave
[div (neg 7) 3, mod (neg 7) 3, div 7 (neg 3), mod 7 (neg 3)]
  as air
  through join " "
```
```
-3 2 -3 -2
```

C would answer `-2 -1 -2 1`, and it is the `-1` that costs you. Almost
everything anyone writes `mod` for wants a residue *in range* — wrapping an
index round a grid, walking a cycle, hashing into a table — and all of them get
written `mod (add i step) n` without a thought for whether `i` went below zero:

```weave
span 0 6 as (i gives mod (sub i 9) 5) as air through join " "
```
```
1 2 3 4 0 1 2
```

Under C's rule half of those would be negative and index off the front of
whatever they were indexing. What the rule gives up is agreeing with C and Go
about negative operands. What it keeps is the identity worth keeping:
`a = add (mul (div a b) b) (mod a b)`, for every `b` but zero.

And the second: **dividing an Earth by zero answers zero**, and so does the
remainder.

```weave
[div 10 0, mod 10 0, div 10 3] as air through join " "
```
```
0 0 3
```

There was no answer here that costs nothing. Stopping the program is a failure
nothing can catch and nothing can see coming; answering a `Hold` is the honest
type but taxes every division in the language for a divisor that is almost
never zero. So it is named, the way Gleam names it. The price is that
`a = mul (div a b) b | add (mod a b)` stops holding at `b = 0` — worth knowing,
and not worth rediscovering as a bug.

`divby` is the one exception, because the rule would make it say something
silly: if "is the remainder zero" decided it, every number would be divisible
by zero. Divisibility has an answer of its own, and it is that nothing divides
into zero except zero. A `Water` is IEEE's business and keeps IEEE's answers —
an infinity, or a NaN for `0.0`.

Those are values, not failures, and you can ask about them:

```weave
[air (isnan (div 0.0 0.0)), air (isinf (div 1.0 0.0)), air (eq nan nan)]
  through join " "
```
```
Light Light Shadow
```

That last one is why `isnan` has to exist: NaN is the one value that is not
equal to itself, so `eq` cannot ask the question. `inf` and `nan` are how you
write the two.

The logarithms are `log` (natural), `log2` and `log10` — the second and third
being the ones that answer a question anyone has, how many bits and how many
digits:

```weave
[log2 1_024, log10 1_000] as air through join " "
```
```
10.0 3.0
```

---

## 3. Five primitive types, named after the Five Powers

| | | |
|---|---|---|
| `Earth` | integer | `42`, `1_000_000` — and `neg 7` for a negative one |
| `Water` | float | `3.14`, `1.0` |
| `Fire` | character | `'#'`, `'a'`, `'\n'` |
| `Air` | text | `"hello"` |
| `Spirit` | boolean | `Light` and `Shadow` |

```weave
[air 42, air 3.5, air 'x', "hi", air Light] through join " "
```

```
42 3.5 x hi Light
```

An Earth is sixty-four bits. An answer too big for one stops the program and
says where, rather than wrapping round to a wrong number. When the answer
really is that big, `hearten` turns an Earth into a `Heartstone`, the whole
number of any size, and every arithmetic verb works on it the same:

```weave
hearten 2 | pow _ 100
```

```
1267650600228229401496703205376
```

Types are inferred, never written — but they are strict, and you will hear about
it if you get one wrong:

```
add 1 "x"
   |     ^
`add` expects Earth here, but found Air
```

You *can* write a signature if you want one as documentation. The compiler
checks it against what it infers:

```weave
double :: Earth -> Earth
double n is mul n 2

double 21
```

---

## 4. The pipeline, `|`

`x | f` is `f x`. That is the whole rule, with one wrinkle worth knowing: the
piped value goes in as the **last** argument. `through` is the same pipe spelled
as a word, and it is what `weave fmt` prints, so it is what the examples from
here on use.

```weave
[3 1 2] through sort
```

```
1
2
3
```

Since it goes in last, a verb applied to some of its arguments is a stage:

```weave
[1 2 3 4 5] through sift even through sum
```

```
6
```

`sift even` is `sift` waiting for its Thread. `[1 2 3 4 5] through sift even`
supplies it. This is why the sequence verbs all take their data last — it is
what makes them compose.

A pipeline can be broken across lines by starting each line with `|`:

```weave
Source
  | lines
  | bend earth
  | bend (otherwise 0)
  | sum
```

Read that top to bottom: take the input, split it into lines, parse each one as
an integer, replace anything that failed to parse with 0, add them up.

Some words carry a verb of their own, so the commonest stages read as prose.
`through` is `|` spelled out, `as f` is `| bend f`, and `else d` and
`failing d` are `| otherwise d` and `| snag d`:

```weave
["1", "x", "2", "3"]
  as earth
  as otherwise 0
  | sift (gt 0)
  through sum
```

```
6
```

Every one of them sits at the same precedence as `|`, so they interleave
freely, and `weave fmt` prints the words wherever the plain pipe would do.
(`sift` had one too, `where`, and gave it up: `where` is a condition on a
pattern match now — §7 — and a name cannot mean two things.)

---

## 5. Sequences are `Thread`s

A Thread is the list type. The three verbs you will use constantly:

```weave
[1 2 3] | bend (x : mul x 10)
```

```
10
20
30
```

`bend` is map. The `(x : ...)` is a lambda — parameters, then `:`, then the
body. When the body needs more than a line, end the line at the `:` and write
the body below it as a block, the way a definition's body goes below `is`:

```weave
["#.#" "..." "##."] | bend (row :
  weave cells is row | fires
  cells | count (eq '#'))
```

```
2
0
2
```

```weave
[1 2 3 4 5 6] | sift (x : gt 3 x)
```

```
4
5
6
```

`sift` is filter. Note `gt 3 x` reads "x is greater than 3" — comparison verbs
are data-last too, so `sift (gt 3)` means "keep the ones over 3".

```weave
[1 2 3 4] | braid (total x : add total x) 0
```

```
10
```

`braid` is fold. It takes the combining function, the starting value, and the
Thread. You will rarely need it, because `sum`, `prod`, `len`, `count`, `most`
and friends already exist.

Building a range. `span` names both ends and includes both, because that is
what an input written `11-22` means:

```weave
span 1 5
```

```
1
2
3
4
5
```

When what you want is the *places* of n things rather than a range between two
numbers, `under n` is zero up to but not including n — and `copies n x` is the
same value that many times, which is `repeat` for a Thread rather than for text:

```weave
[air (under 4), air (copies 3 0)] through join " "
```
```
[0 1 2 3] [0 0 0]
```

`nth` gets the element at a position, and `idx` says where a value is:

```weave
(nth 3 (span 10 20), idx 13 (span 10 20))
```

```
(Held 13, Held 3)
```

Asking *where* rather than *what* has both halves throughout: `idx` is the
first position a value lies at and `idxs` every one, `seekidx` is the first
position passing a test and `siftidx` every one, and `highidx`/`lowidx` say
where `high` and `low` found what they found.

```weave
("..#.#..#" through fires through idxs '#', siftidx even [1 2 3 4] through air)
```

```
([2 4 7], "[1 3]")
```

That `Held` above is the next section.

---

## 6. There is no null

A verb that might not have an answer returns a `Hold`: either `Held x` or
`Stilled`.

```weave
[1 2 3] through seek (gt 10)
```

```
Stilled
```

```weave
[1 2 3] through seek (gt 1)
```

```
Held 2
```

You cannot use the value without dealing with the empty case. Usually you want
a default:

```weave
[] through first else 0
```

```
0
```

`holds` asks whether there is a value there without taking it out. A `Weaving`
— which is a `Hold` that says *why* it is empty — has the same question in
`woven`:

```weave
[ holds (Held 1)
, holds ([] through first)
, woven (harvest earth ["1" "2"])
, woven (harvest earth ["x"])
] as air through join " "
```
```
Light Shadow Light Shadow
```

And when you want to do different things in the two cases, you match — which is
the next section.

---

## 7. Pattern matching with `ward`

```weave
describe h is
  ward h
    Held 0  gives "zero"
    Held n  gives "something"
    Stilled gives "nothing"

[describe (Held 0), describe (Held 5), describe Stilled] through join " "
```

```
zero something nothing
```

`ward` takes the value, then one indented arm per case: the pattern, `:`, the
result.

When the arms are short, bracket them on the `ward` line instead. It is the
same ward:

```weave
score c is ward c (Light gives 1) (Shadow gives 0)

[score Light, score Shadow] through air
```

```
[1 0]
```

The bracketed form is also the only one that fits *inside* an expression — a
block owns its indentation, and an argument has nowhere to put one:

```weave
[1 2 3 4]
  as (n gives ward (even n) (Light gives mul n 10) (Shadow gives n))
  through sum
```

```
64
```

`weave fmt` keeps whichever you wrote, for as long as it fits on the line.

**The compiler checks you handled everything.** Delete the `Stilled` line from
that program and you get:

```
ward does not handle every case: `Stilled` is unmatched
 hint: add an arm for `Stilled`
```

This is the single most useful thing the type system does for you. It also
catches an arm that can never be reached.

Patterns can be literals, constructors with names bound to their fields,
Twines, and `_` for "anything":

```weave
sign2 0 is "zero"
sign2 n is pick (gt 0 n) "positive" "negative"

[sign2 0, sign2 5, sign2 (neg 5)] through join " "
```

That is the other form: **a definition can have several clauses**, each with its
own patterns, tried in order. It is usually tidier than a `ward`.

`pick c a b` is the conditional — `c` decides, and only the branch taken is
evaluated. `and`, `or` and `else` are the same about their second side: `and a
b` looks at `b` only when `a` is Light, `or a b` only when `a` is Shadow, and
`h else d` works `d` out only when `h` is `Stilled`.

### A `where` condition, when the pattern cannot say it

A pattern says what *shape* a value has. Sometimes what you want to ask is
whether something is **true** of it, and no pattern can ask that. `where` can,
on a clause or on a ward arm:

```weave
grade n is
  ward n
    x where gt 100 x gives "big"
    x where gt 10 x  gives "middling"
    _ gives "small"

trend n where gt 0 n is "up"
trend n where lt 0 n is "down"
trend _ is "level"

[grade 500, grade 50, grade 5, trend (neg 2)] through join " "
```

```
big middling small down
```

An arm is taken when its pattern matches **and** its guard says `Light`. One
that declines falls through to the next, exactly as a pattern that did not
match — so they are tried in the order you wrote them.

**A guarded clause does not count as covering anything**, which is the one thing
about guards worth learning up front. Take the `_` off `sign` above and the
compiler asks for it back, even though you can see that the three cases are
between them everything. It cannot see that: it would have to work out what
`gt 0 n` and `lt 0 n` do, and it does not run your program. Counting them would
mean taking your word for it, and a value every guard turned down would have
nowhere to go — which is exactly the runtime failure the rest of the language
goes to some trouble not to have. One `_` is the price.

One smaller rule: the condition is a single call rather than a whole pipeline,
so that the `is` after it is still findable. Brackets buy the rest —
`f x where (x | mod 2 | eq 0) is …`.

### `glimpse`, for a match that does not cover everything

Sometimes you genuinely only care about two of the five cases. Writing that with
`ward` means a `Held` on every arm and a `_ gives Stilled` at the end, and the
word that saves you both is `glimpse`:

```weave
Colour is Red | Green | Blue

name c is glimpse c (Red gives "red") (Green gives "green")

[name Red else "?", name Blue else "?"] through join " "
```

```
red ?
```

A `glimpse` is written exactly where a `ward` is, and answers a `Hold` — `Held`
what the arm gave for a case you covered, `Stilled` for one you did not. So
`else` reads it the way `else` reads any other `Hold`.

Why a second word, rather than letting a `ward` that misses cases quietly answer
a `Hold`? Because then finishing a `ward` — the ordinary last step of writing
one — would change its type and break everything that called it. And adding a
constructor to one of your own types would stop the compiler pointing at the
four `ward`s that do not handle it, which is the most useful thing it does.
`ward` means "I have covered everything, hold me to it"; `glimpse` means "I have
covered what I care about".

The same word goes before a definition's name, where it means the same thing for
a whole set of clauses:

```weave
Shape is Round | Square | Long

glimpse sides Round is 0
sides Square is 4

[sides Round else 9, sides Long else 9] as air through join " "
```

```
0 9
```

Write it on any clause and it marks all of them. It pairs with `where` rather
nicely: a set of guarded clauses has always needed an unguarded one at the end
to satisfy the rule above, and marking the set `glimpse` supplies exactly that
clause — with a type that says the answer might not be there.

---

## 8. Recursion instead of loops

There are no loops. When a sequence verb does not fit, you write a function that
calls itself.

The shape to remember: **one clause for the base case, one for the step**.

```weave
countdown 0 is []
countdown n is unravel [[n], countdown (sub n 1)]

countdown 5
```

```
5
4
3
2
1
```

The important variant is the one with an **accumulator** — a parameter carrying
the answer so far:

```weave
total 0 acc is acc
total n acc is total (sub n 1) (add acc n)

total 100 0
```

```
5050
```

Look at where the recursive call sits in that second clause: it is the *whole*
body, not part of a larger expression. That is a **tail call**, and Weave
compiles it to a jump — the same machine code a `for` loop would produce, in one
stack frame. `total 100000000 0` runs in a third of a second and does not
overflow anything.

Compare the first version: `unravel [[n], countdown (sub n 1)]` has the call
*inside* a `unravel`, so there is work left to do after it comes back. That is not a
tail call and it does use stack. A program has a 1 GB stack, so a million levels
is fine — a flood fill written the obvious way — but ten million is not, and the
program stops with `ran out of stack` when it gets there.

The rule of thumb: **if you are recursing over something big, carry an
accumulator and make the recursive call the last thing that happens.**

Definitions that call *each other* in tail position get the same treatment, so
this also runs in one frame:

```weave
even2 0 is Light
even2 n is odd2 (sub n 1)

odd2 0 is Shadow
odd2 n is even2 (sub n 1)

even2 1_000_000
```

```
Light
```

---

## 9. The hole words, for the arguments you did not name

Writing `(x : mod x 2 | eq 0)` gets tedious. `_` stands for the argument:

```weave
span 1 10 | sift (mod _ 2 | eq 0) | sum
```

```
30
```

The rule: **a `_` is claimed by the brackets around it**, and the group becomes
a function of it. Every `_` in one group is the same value, so `(add _ _)` is
"double".

A pipeline stage claims one too, which is how the collection-first verbs join a
chain:

```weave
web [("a", 1), ("b", 2)] | get _ "a" | otherwise 0
```

```
1
```

`get` takes the map first, so it would not normally fit in a pipeline. `get _
"a"` puts the piped value where the `_` is.

`_` also has a word spelling, `this`, and `:` has one too, `gives`. They are
the same tokens — `weave fmt` prints the words, `weave fmt -terse` the symbols
— and on a line you are going to read a hundred times, the words usually win:

```weave
[1 2 3 4] through sift (mod this 2 through eq 0) as (mul this 10) through sum
```
```
60
```

Three more words have no symbol. `that` is the *second* argument, so a
two-argument function needs no parameter names either:

```weave
[1 2 3 4] through braid (add this that) 0
```
```
10
```

`this` is the first argument and `that` the second, whichever order they are
written in — `braid (sub that this) 0` is a different fold, not an error.

`former` and `latter` are the two halves of the first argument, when it is a
pair; `fore`, `mid` and `aft` are the three parts of it, when it is a triple.
Writing any of them says the value arriving is a Twine the group wants taken
apart, and which word it is says how wide — so `former` asks for a pair and
`fore` for a triple, and the two kinds cannot be mixed in one group:

```weave
[(1, 5) (3, 2) (4, 4)] as (add former latter) through sum
```
```
19
```

Without one of them, the argument stays whole, Twine or not. They combine with
`this` and `that`: `(sub that former)` takes a pair and a second argument and
subtracts one from the other.

One thing to watch: because the *brackets* bind it, nesting one call inside
another splits them up. `(eq 0 (mod _ 3))` claims the `_` for the inner
brackets, which is a type error. Pipe instead — `(mod _ 3 | eq 0)` — which is
shorter anyway. The compiler says so when you get it wrong.

---

## 10. Reading the input

`Source` is the whole of standard input, as `Air`.

```weave
Source through lines through len
```

The usual first move is to turn it into something structured:

```weave
Source through lines as earth as otherwise 0 through sum
```

Reading a value out of text is one verb per Power, named for it: `earth`,
`water`, `fire`. Each returns a `Hold`, because reading
can fail.

A number that is not written in base ten is `unbase`, and `base` writes one
back — any base from two to thirty-six, either case for the letters:

```weave
[base 2 11, base 16 255, air (unbase 2 "1011" else 0)] through join " "
```
```
1011 ff 11
```

When the input is a mess of numbers with punctuation between them, `earths` pulls
them all out and handles minus signs:

```weave
"move 3 from 1 to 7" through earths
```

```
3
1
7
```

`waters` is the same sweep for the other Power, and a run of digits with no
point still counts — this is reading input, not source:

```weave
"x=1.5, y=-2" through waters
```

```
1.5
-2.0
```

When the *shape* of the line is the point rather than the numbers in it,
`delve` says the shape and hands back the runs you marked with `{}`:

```weave
"Game 11: 3 blue, 4 red" through delve "Game {}: {}"
```

```
Held ["11" "3 blue, 4 red"]
```

Everything that is not `{}` has to match exactly, a run stops at the first place
the text after it appears, and the shape has to account for the whole line — so
a trailing `{}` is how you say "and the rest". A line that does not have the
shape you said comes back `Stilled` rather than as a guess, which makes `glean`
the natural way to read a file where only some lines are interesting:

```weave
["3-5" "not a range" "8-1"]
  through glean (delve "{}-{}" this)
  as (this through harvest earth through rescue [] through sum)
```

```
8
9
```

`delve` is the first thing to reach for, because a shape has nothing to escape
and nothing to learn. What it cannot do is find something *scattered through* a
line rather than laid out along it, and that is what a regular expression is
for: `like` asks whether one matches at all, `snare` gives the first match,
`snares` gives every one.

```weave
snares "mul\\((\\d+),(\\d+)\\)" "why mul(11,8) then mul(3,7)"
  as ((a, b) gives mul (earth a else 0) (earth b else 0))
  through sum
```
```
109
```

The capture groups decide what a match hands you: none or one gives the text
that matched, two or more give a `Twine` that wide — which is why that lambda
can take one apart with `(a, b)`.

That is also why **the pattern is written out where it is used** rather than
built up in a name. The width of a Twine is part of its type, and the only
place that width is written down is the pattern, so the compiler has to read
it. Having read it, it tells you what is wrong with it: a bad pattern is a
compile error at the character it is on, not something your program finds
halfway through a run. `weave verbs snare` has the dialect, and SPEC §11.5 has
it as a table.

Two smaller things worth knowing about text. `contains` asks whether a run is
in some text and `mark` asks *where* — in characters, so the answer feeds
`take` and `drop`:

```weave
[air (contains "ab" "xxabxxab"), air (mark "ab" "xxabxxab"), air (marks "ab" "xxabxxab")]
  through join " "
```
```
Light Held 2 [2 6]
```

`marks` gives every place, stepping past each match, so `marks needle text | len`
is how many of a run some text holds. `allmarks` is the same but counts the ones
that overlap — `marks "aa" "aaaa"` is `[0 2]` where `allmarks "aa" "aaaa"` is
`[0 1 2]` — which is what a repeated run inside a longer one needs.

When the numbers come as ranges, `earths` is the wrong verb and has to be: it
reads a dash before a digit as a sign, because `x=-5` is one number. `spans`
reads the other reading — every `11-22` in the text, as a Twine:

```weave
"11-22, 95-115" through spans as air through join " "
```
```
(11, 22) (95, 115)
```

Ranges usually overlap, and their widths mean nothing until they do not, so
`mesh` rolls a Thread of them into the fewest that cover the same ground. Ranges
that merely touch are joined: these are Earths, and 1-3 and 4-6 leave nothing
between them.

```weave
"1-3, 2-5, 9-9" through spans through mesh as width through sum
```
```
6
```

And when the punctuation is all you want gone, `carve` is `words` with the
separators named: the runs of text lying between any of these characters:

```weave
"Machine [1,2] (34)" through carve "[](){}, " through join "|"
```
```
Machine|1|2|34
```

Other things you will reach for: `words`, `blocks` (split on blank lines),
`split`, `scour`, `fires`. `split "" text` gives you one piece per character,
as text rather than as `Fire`s — `fires` is the one that gives you those.

### Earths and Waters

A number literal takes its Power from what is around it, so `1` inside a
function over Waters is a Water:

```weave
fact 1.0 is 1.0
fact n is mul n (fact (sub n 1))

fact 5.0
```
```
120.0
```

A literal nothing decides is an Earth, and that decision is made per
definition — so a definition that mentions a literal is fixed to one Power.
`half x is div x 2` is `Earth -> Earth`; to get the other one, say so:

```weave
half :: Water -> Water
half x is div x 2

half 9.0
```
```
4.5
```

A Water prints as the shortest text that reads back as the same number, and
always with a decimal point, so you can tell the two apart at a glance:

```weave
[div 1.0 3.0, 0.1, 1.0]
```
```
0.3333333333333333
0.1
1.0
```

### Taking a Thread apart

A pattern can be a Thread, which saves a lot of `nth`:

```weave
pair [a b] is add a b
pair _ is 0

total [] is 0
total [x ..rest] is add x (total rest)

[pair [3 4], pair [1 2 3], total [1 2 3 4]] as air through join " "
```
```
7 0 10
```

`[a b]` matches a Thread of exactly two. `..rest` takes everything left over —
and because a Thread is an array, that is a slice of the same storage, not a
copy. `[a b ..]` throws the rest away without naming it.

`take`, `drop`, `sever`, `unwind`, `turn`, `weld` and `repeat` work on text
exactly as they work on a Thread — that is the `Ply` Talent, which says a
value's elements lie in a known order. `len` only asks for `Bulk`, which says there is a size and nothing about
order, and that is why a `Web` has a length you can ask for and no front you can
take. On text these count characters rather than bytes, so nothing ever comes
apart in the middle:

```weave
[take 3 "naïve", drop 3 "naïve", unwind "stressed"] through join " "
```
```
naï ve desserts
```

A list of fixed-length patterns can never be exhaustive, so it always needs a
`_`. `[]` with `[x ..rest]` is the one pair that is complete on its own.

The same brackets take text apart, and there is no second syntax to learn. What
an element is depends on what it came out of: over text the elements are
characters, and `..rest` is more text rather than a Thread of them.

```weave
vowel c is has c (fires "aeiou")

vowels :: Air -> Earth
vowels t is
  ward t
    []         gives 0
    [c ..rest] gives add (pick (vowel c) 1 0) (vowels rest)

air (vowels "hello there")
```
```
4
```

Two things to know about it. Characters are runes, so `[a b]` on `"日本"` matches
and binds two — nothing ever comes apart in the middle. And a walk like the one
above is linear rather than quadratic: the pattern asks whether there is *at
least one* character rather than counting them all, and `..rest` shares storage
the way `drop` does.

The signature is doing work there. Nothing inside `vowels` says whether it is
walking a Thread or walking text, and a Thread is the default — so without the
`:: Air -> Earth` it would compile as a Thread walk and then refuse the text you
handed it. The error says exactly that, and says to write the signature.

### Building one up

A Thread is a value, so nothing changes the one you have — these hand back a new
one, and the compiler decides separately whether the old one is still needed.

```weave
xs is [1 2 3]

[ air (xs through weld [4 5])       # weld ys xs: xs with ys on the end
, air (xs through weld [0])         # so appending one is welding a Thread of one
, air ([0] through weld xs)         # and prepending is welding the other way
, air (xs through mend 1 99)        # replace a position
, air (xs through sever 1)          # cut in two, both halves
, air (plait xs [7 8 9])            # one from each in turn: zip, flattened
, air (span 1 8 through cull even)  # keep what the test turns down
] through join "\n"
```
```
[1 2 3 4 5]
[1 2 3 0]
[0 1 2 3]
[1 99 3]
([1], [2 3])
[1 7 2 8 3 9]
[1 3 5 7]
```

`mend` at a position that is not there leaves the Thread alone, the way `place`
does for a grid. `cleave` cuts a Thread into runs, each headed by an element a
test accepts — which is what an input made of records with a header line wants,
where fixed-size chunks and blank-line blocks do not fit:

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

It cuts rather than drops: anything before the first head is a run of its own, so
laying the runs end to end gives back exactly what you put in. And `strands`
breaks a Thread into runs of adjacent elements that have the same key, which is
what counting repeats wants:

```weave
"aaabbc" | fires | strands (c : c) | bend len
```
```
3
2
1
```

Three more that come up whenever a Thread is being cross-referenced rather than
walked. `couples` is every pair of two elements, each once — the all-pairs loop,
without the loop. `index` is the Web from a value to where it sits, which is
what you build the moment you mean to look things up. And `squeeze` turns a
sparse axis into a dense one: the sorted distinct values, plus a single stand-in
for each gap between them, so a plane far too large to draw becomes a grid you
can draw.

```weave
[air (couples [1 2 3]), air (get (index ["a" "b" "c"]) "b" else 0), air (squeeze [1 5 6])]
  through join " "
```
```
[(1, 2) (1, 3) (2, 3)] 1 [1 2 5 6]
```

`squeeze [1, 5, 6]` keeps 1, 5 and 6, and adds one line — the 2 — standing for
the whole run between 1 and 5. Whatever happens across that run happens the same
way at every value in it, so one line does for all of them however wide the gap
is.

---

## 11. Grids

A `Pattern` is a 2-D grid, indexed by `Knot` (a row/column pair). `Source
through pattern` reads the input as one.

```weave
sheet is "ab\ncd" through pattern

[rows sheet, cols sheet] as air through join " "
```

```
2 2
```

```weave
sheet is "abc\ndef" through pattern

cell sheet (knot 1 2) else ' ' through air
```

```
f
```

`cell` returns a `Hold` because the knot might be off the edge. The verbs you
want: `knots` (every coordinate), `cells` (every value), `around4`/`around8`
(the neighbouring knots that are in bounds), `nb4`/`nb8` (their values),
`cellwise` (map over every cell, keeping the shape), `place`.

`weft` weaves rows you already have into a grid. `warp` is the other
constructor: give it the shape and a function from a knot to what belongs there,
and it lays the grid out before anything is on it — a board, a mask, a distance
table:

```weave
board is warp (k gives pick (eq (row k) (col k)) '\\' '.') 3 3

board through rows through air
```
```
3
```

`sited` asks `cell` the other way round — where a value is, rather than what is
at a knot — and `sites` gives every one. Finding where the maze starts is one
verb rather than a search with a default nobody wants:

```weave
sheet is "S.#\n.E." through pattern

[air (sited sheet 'E'), air (sites sheet '.')] through join " "
```
```
Held (knot 1 1) [(knot 0 1) (knot 1 0) (knot 1 2)]
```

When a shape has to be tried every way up — a puzzle piece, a polyomino — `turns`
gives you every distinct one. It works on a *sparse* shape, a Thread of knots
rather than a grid:

```weave
[knot 0 0, knot 0 1, knot 1 0] through turns through len through air
```
```
4
```

Four rather than eight, because this shape is symmetric and `turns` drops the
duplicates. Every orientation comes back anchored so that its first cell in
reading order sits at `knot 0 0` — which means putting a piece down somewhere is
adding one offset to every knot, with no arithmetic about where the shape's box
begins.

When a grid is going to be asked "how much is inside this box" many times over,
`tallies` is worth asking once. (It counts nothing, despite the name. If you
want how often each value occurs, that is `freq` — which is what the retired,
similar-looking name now points at.) It replaces every cell with the total of the box
from the top left corner to it, and then `tallied` reads any box back out in a
single subtraction, however large the box is:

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

Counting the `#`s that have at least two `#` neighbours:

```weave
sheet is "#.#\n###\n#.#" through pattern

busy k is
  ward cell sheet k
    Held '#' gives gte 2 (nb4 sheet k through count (eq '#'))
    _        gives Shadow

sheet through knots through count busy
```

```
3
```

`place g k v` returns a *new* grid — but when the compiler can see you are
threading one grid through a loop and never keeping the old version, it updates
in place. So a loop of grid updates costs what it would in Go, without you
writing anything different.

---

## 12. Maps, sets, queues

```weave
counts is [1 1 2 3 3 3] through freq

[get counts 3 else 0, len counts] as air through join " "
```

```
3 3
```

`freq` counts occurrences into a `Web` (a map). Note `get counts 3` — **keyed
collections take the collection first**, unlike the sequence verbs. That is
deliberate: a map is usually the fixed thing you are consulting, not the thing
flowing through. Use `_` when you want it in a pipeline.

```weave
seen is circle [1 2 3]

[member seen 2, member seen 9] as air through join " "
```

```
Light Shadow
```

`Circle` is a set: `union`, `inter` and `diff` combine two, and `covers` asks
whether one already holds the other.

```weave
[covers (circle [1 2 3]) (circle [1 3]), covers (circle [1]) (circle [1 9])]
  as air
  through join " "
```
```
Light Shadow
```

`Taveren` is a priority queue, but you often will not need it directly — see the
next section.

Both are hash array mapped tries, and both get the same in-place treatment as
grids when threaded through a loop, so building a set of a million things is
linear rather than a million copies.

---

## 13. Shortest paths

`skim` wants one thing: a function from a place to the `(cost, place)` steps
leading out of it. It answers with the cost of reaching everywhere.

```weave
steps n is pick (gte 5 n) [] [(1, add n 1) (3, add n 2)]

get (skim steps 0) 5 else neg 1
```

```
5
```

Because it returns the whole map, a second question about the same graph is a
lookup rather than another search.

`reach` is the same idea with the cost dropped: everywhere you can get to from
here. `clumps` asks it of every node at once, so a graph falls into the groups
that can get to one another — regions of a grid, clusters, islands:

```weave
edges is web [(1, [2]) (2, [1]) (3, []) (4, [5]) (5, [4])]

clumps (get edges this else []) [1 2 3 4 5] as air through join " "
```
```
[1 2] [3] [4 5]
```

`clumps` answers the *finished* question, once. Some puzzles ask it while the
joining is still going on — Kruskal's algorithm walks the pairs closest-first
and watches the circuits form — and that is a `Link`:

```weave
l is link [1 2 3 4 5]

joined is bind (bind l 1 2) 4 5

[air (bound joined 1 2), air (bound joined 1 3), air (clumped joined as len)]
  through join " "
```
```
Light Shadow [2 1 2]
```

`link xs` puts every node alone, `bind` joins two circles, `bound` asks whether
two are together yet, and `clumped` hands back the circles. Like everything else
here it is a value: binding leaves the old Link alone, and a Link threaded
through a loop is updated in place.

For a maze, the step function is "the open neighbours, one step each":

```weave
sheet is "S.#\n..E" through pattern

open k is neq '#' (cell sheet k else '#')

at m is
  sheet
    through knots
    through seek (k gives eq m (cell sheet k else ' '))
    else knot 0 0

steps k is around4 sheet k through sift open as (1, this)

get (skim steps (at 'S')) (at 'E') else neg 1
```

```
3
```

---

## 14. Your own types

```weave
Direction is North | East | South | West

clockwise North is East
clockwise East is South
clockwise South is West
clockwise West is North

clockwise (clockwise North)
```

```
South
```

A constructor can carry values, and a type can take parameters and refer to
itself:

```weave
Tree a is Leaf | Node (Tree a) a (Tree a)

total Leaf is 0
total (Node l v r) is add v (add (total l) (total r))

total (Node (Node Leaf 1 Leaf) 2 (Node Leaf 3 Leaf))
```

```
6
```

Declared types **sort, print and hash for free** — you get `Eq`, `Ord` and
`Show` as long as the fields have them, so a declared value can go straight into
a set or be used as a map key:

```weave
Colour is Red | Green | Blue

[Blue Red Green Red] through sort as air through join " "
```

```
Red Red Green Blue
```

And of course `ward` over one is checked for exhaustiveness, so adding a fourth
`Direction` turns every match on it into a compile error until you have handled
it. That is the main reason to declare one.

### Named fields

A type with **one** constructor can name its fields, written `(name Type)`. Each
name reads its field, and `mend` and `twist` change one — the same two verbs
that change a position in a Thread, with the field's name where the position
would go:

```weave
Wizard is Wizard (health Earth) (mana Earth) (spell Air)

start is Wizard 50 500 "missile"

later is
  start
    through mend spell "drain"
    through twist mana (sub this 73)
    through twist health (add 2)

[air (health later), air (mana later), spell later] through join " "
```

```
52 427 drain
```

The constructor can still build one by position, but a record of five
numbers built as `Cpu 0 0 0 1 0` is a line nobody can check by eye. Give the
fields by name instead, in whatever order reads best, and a pattern can take
apart just the fields it cares about:

```weave
Wizard is Wizard (health Earth) (mana Earth) (spell Air)

start is Wizard (spell is "missile") (health is 50) (mana is 500)

drained (Wizard (mana is m)) is lt 100 m

[drained start, drained (mend mana 40 start)]
```

```
Shadow
Light
```

A construction by name has to give every field, once — leaving one out is an
error that names it, since to change a few fields of a record you already have
is what `twist` and `mend` are for. A pattern by name matches every field it
does not name whatever it holds, so it stays right when a field is added. The
two forms do not mix in one construction or one pattern.

A record inside a record is changed by putting one `twist` inside another —
the inner one is the function the outer one applies to its field:

```weave
Cpu is Cpu (pc Earth) (acc Earth)

Game is Game (cpu Cpu) (moves Earth)

g is Game (cpu is Cpu (pc is 0) (acc is 5)) (moves is 1)

g through twist cpu (twist pc (add 10)) through cpu through pc
```

```
10
```

Only a type with one constructor may name its fields, so every read is total —
there is no other constructor for the field to be missing from. A type that
needs several shapes carries a named one inside: `Fight is Going Wizard | Won |
Lost`.

---

## 15. Endless sequences

`flow f seed` is `seed, f seed, f (f seed), …` and never ends.

```weave
flow (mul 2) 1 through seek (gt 1_000)
```

```
Held 1024
```

Because it never ends, something has to stop it. Anything that can answer
before reaching the end will do — `take` and `takewhile`, or one of `seek`,
`seekidx`, `first`, `second`, `nth`, `idx`, `has`, `any`, `all`, `none`, `dupe`
and `gentle`. If nothing does, that is a compile error rather than a program
that hangs, and the error prints the same list.

`primes` is the third endless Thread, and it is used the same way — `2, 3, 5,
7` and onward, for as long as you keep asking:

```weave
[air (primes through takewhile (lt 30)), air (primes through nth 999)]
  through join " "
```
```
[2 3 5 7 11 13 17 19 23 29] Held 7919
```

It is a segmented sieve underneath: a block struck out at a time, keeping only
the primes needed to strike the next one. It does not remember what it has
already handed you, so the millionth prime costs a block rather than a million
Earths — 48 ms, measured. `isprime` is the other question and a different
algorithm entirely: one number, decided in about a hundred nanoseconds, rather
than every prime in order.

```weave
next n is pick (even n) (div n 2) (add 1 (mul 3 n))

flow next 27 through takewhile (neq 1) through len
```

```
111
```

`wheel xs` is the other endless one: `xs` over and over. It comes up whenever
the same list of instructions is walked round again.

The one shape neither can say is "keep going until nothing changes", because the
test for having arrived is about *two* values rather than one. That is `settle`:

```weave
grow s is replace "ab" "b" s

[settle grow "aaaab", settle (n gives pick (gt 100 n) n (add n 1)) 1 through air]
  through join " "
```
```
b 101
```

A step function that never settles never returns, exactly as a recursion that
never bottoms out never returns — if you are not sure yours will, count the
rounds yourself instead.

The shape those two are really for is "walk on, carrying something, and stop at
the first repeat". `scan` is a `bend` that carries a running total — one total
per element, so `sums` is exactly `scan add 0` — and `dupe` is a `seek` with a
memory:

```weave
[1, neg 2, 3, 1] through wheel through scan add 0 through dupe
```

```
Held (5, 2, 2)
```

Three fields, and the middle one is the reason this is a verb rather than a
`seek`. `dupe` answers **where the repeat is, where it was before, and what it
is** — so `Held (5, 2, 2)` says the total 2 turned up again at position 5 having
first been seen at position 2.

The middle field is what a cycle-detection puzzle actually needs. The distance
between the two is the cycle's length, and the earlier one is where the cycle
begins:

```weave
d is [1, neg 2, 3, 1] through wheel through scan add 0 through dupe

cycled is
  ward d
    Held (at, before, _) gives (sub at before, before)
    Stilled gives (0, 0)

air cycled
```
```
(3, 2)
```

A length of 3 starting at position 2. That is enough to answer "where is it
after a billion steps" without taking a billion steps: everything before the
cycle begins is walked once, and the rest is `mod` — which is the whole trick
these puzzles are built on.

`priors` is `scan` with the value it started from kept, so it comes back one
longer than the Thread it walked. That is the shape a range total wants: the
total between two positions is one subtraction, and an empty range needs no
special case.

```weave
t is priors add 0 [5 1 9 2]

total lo hi is sub (nth hi t else 0) (nth lo t else 0)

[total 1 3, total 0 4] as air through join " "
```
```
10 17
```

When the memory has to be something of your own, `gentle` is the general tool.
It is `braid` that may stop: the step answers `Woven acc` to carry on or
`Gentled answer` to end the fold there, and `failing` takes that answer back
out. This counts the starting total too, which `dupe` on its own cannot:

```weave
[1, neg 2, 3, 1]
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

---

## 16. Remembering answers

Some recursions ask the same question over and over. Put `remember` on the
definition and the answers are kept:

```weave
remember fib 0 is 0
fib 1 is 1
fib n is add (fib (sub n 1)) (fib (sub n 2))

fib 60
```

```
1548008755920
```

Without the marker that is about two billion calls. With it, sixty.

It goes once, on the first clause. Every argument has to be comparable, since
that is what the lookup uses — so a function argument is a compile error, and so
is `remember` on something that takes no arguments, because that is computed
once anyway.

---

## 17. Local names

Inside a definition, an indented block can name things before its result:

```weave
answer is
  weave nums is [1 2 3 4]
  weave total is sum nums
  mul total (len nums)

answer
```

```
40
```

`weave` names a value; `channel` names a function. The last line of the block is
what the block is.

There is a one-line form too, for when a block would be overkill:

```weave
answer is weave x is 6, y is 7 into mul x y

answer
```

A binding can also take its value apart, the way a function's parameters
already could — locally, and at the top level:

```weave
(across, height) is (7, 3)

surface p is
  weave (w, h) is p
  mul w h

[surface (across, height), add across height]
```

```
21
10
```

A bare name is still a name: `weave x is 1` binds `x`, it does not try to match
anything. It is the bracketed shapes — a Twine, a Thread — and `_` that take a
value apart. Since there is only the one pattern and nowhere else to go, it has
to cover every case the value could be; one that might not match is the same
gentle warning a one-armed `ward` gets.

### Local functions can call each other

A `channel` may call itself, and it may call the ones written **below** it. So a
pair of functions that need each other can both be local, and both see whatever
the body around them has already named:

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

That is worth more than it looks. Without it a search made of four functions
that call each other has to live at the top level, and every constant it is
searching over — the width, the height, the grid — has to be threaded through
four signatures and every call site, although it never changes.

The one thing to know: a set of `channel`s that call each other is treated as
**one binding, written where the first of them is**. So a `weave` written
between two of them is not in scope for either. Move it above the set, and the
compiler will tell you which line to move if you forget.

---

## 18. Putting it together

Advent of Code 2020 day 1: find the two entries that sum to 2020 and multiply
them.

```weave
nums is [1_721 979 366 299 675 1_456]

part1 is
  weave hit is
    nums through seek (a gives nums through any (b gives eq 2_020 (add a b)))
  ward hit
    Held a  gives mul a (sub 2_020 a)
    Stilled gives 0

part1
```

```
514579
```

In a real solution `nums` would be `Source | lines | bend earth | bend
(otherwise 0)`.

Day 8, a little machine, using a declared type so the compiler holds you to the
instruction set:

```weave
Op is Nop Earth | Acc Earth | Jmp Earth

arg line is line through earths through first else 0

read line is
  ward line through words through first else ""
    "acc" gives Acc (arg line)
    "jmp" gives Jmp (arg line)
    _     gives Nop (arg line)

program is
  "nop +0\nacc +1\njmp +4\nacc +3\njmp -3\nacc -99\nacc +1\njmp -4\nacc +6"
    through lines
    as read

at n is program through drop n through first

step pc acc seen is pick (member seen pc) acc (advance pc acc (insert seen pc))

advance pc acc seen is
  ward at pc
    Stilled      gives acc
    Held (Nop _) gives step (add pc 1) acc seen
    Held (Acc n) gives step (add pc 1) (add acc n) seen
    Held (Jmp n) gives step (add pc n) acc seen

step 0 0 (circle [])
```

```
5
```

`step` and `advance` call each other in tail position, so that runs in one stack
frame however long the program loops for.

---

## Where to go next

- **`weave docs`** — this tutorial, five worked puzzles and the whole
  vocabulary as a site on localhost. Every example on it runs where it stands:
  change it and it runs again, with each line's value written beside the line.
  There is a playground page for your own code, and search over every name.
- **`weave verbs`** — the same vocabulary at a terminal. `weave verbs Web` when
  you cannot remember what maps can do.
- **[verbs.md](verbs.md)** — the same thing as a document.
- **[puzzles.md](puzzles.md)** — from the shape a puzzle has to the verbs that
  do its work: flood fill, a billion steps, merging intervals.
- **`weave docs tutorial`**, **`weave docs spec`**, **`weave docs puzzles`** —
  these documents, built into the compiler; a word after the name prints the
  sections it heads.
- **[../SPEC.md](../SPEC.md)** — the language definition, including how the
  optimisations work and why.
- **`weave repl`** — give it your puzzle input and iterate a line at a time.
- **[editors.md](editors.md)** — VS Code and Neovim: diagnostics as you type,
  and each definition's value shown at the end of its line.

Two habits worth forming early:

1. **Let `weave check` tell you what you missed.** Exhaustiveness errors are the
   language's main contribution to getting an answer right the first time.
2. **Reach for a verb before writing recursion.** There are 294 of them, and
   `weave verbs <type>` finds the one you want faster than writing it does.
