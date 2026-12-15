# weave.nvim

Editor support for [Weave](../README.md): every definition's value shown at the
end of its line, run against the real puzzle input.

![what it does](#) <!-- one line per definition, in Comment colour, at end of line -->

```
nums is Source | lines | bend earth | bend (otherwise 0)   = [1721 979 366 299 675 1456]

part1 is                                                           = 514579
  weave hit is nums | seek (a : nums | any (b : eq 2020 (add a b)))
  ward hit
    Held a : mul a (sub 2020 a)
    Stilled : 0
```

## What it does

On save it runs `weave trace` over the buffer, with **`./in`** on stdin — the
file of that name beside the program, which is what `:AocInput` saves the puzzle
input as — and puts each definition's value at the end of the line it was
defined on. A definition that takes arguments has no value, so its inferred
type is shown instead.

**`:WeaveInputToggle`** swaps that for the sample you pasted in to check your
answer: `./test`, `./test.txt`, `./example` or `./small.txt` (the first there).
When part two has a sample of its own in `./test2`, that is the next stop, and
then it is back on `./in`. The values on screen change as it does, and the
choice belongs to the directory, so part one and part two of a day switch
together. `:WeaveInput test` and
`:WeaveInput in` say the same thing by name, `:WeaveInput other.txt` reads any
one file, and `:WeaveInput` on its own says which file is being read.
`:AocSubmit` always works its answer out from the real input, whichever the
buffer is showing.

Where there is no `in`, the input is the largest file beside the program that
looks like one, as it was before there was one name for it — never the sample.

Inside a function body a line has no single value — it holds a different one on
every call — so what is shown there is the **first** value each binding ever
holds. That is the call you would have made by hand, and it survives a
definition that never finishes: a loop that times out still shows what its first
step held.

A definition that runs out of time shows **`⧖`**, one that asks for more memory
than `memory_mb` shows **`⊘`**, and one that *crashes* shows **`⊠`** — nearly
always a recursion with no base case that is not tail-recursive, so it runs the
C stack out rather than looping for ever. None of the three is a value. The rest
of the file
is traced without it, so one slow part two costs its own ghost text and nobody
else's — the compiler does that itself, which is why this plugin no longer kills
`weave trace` and throws away everything it had said.

A mistake is not left as a line with no value and no reason. Each save also
runs `weave check` and puts its errors and warnings on the lines they name as
**diagnostics** — so `]d`, `vim.diagnostic.setqflist()` and any statusline find
them — along with the runtime error a run stopped on, such as an Earth that
overflowed. When `weave lsp` is attached it reports the compile errors itself,
and only the runtime one is added. `:make` does the same check into the
quickfix list.

**`:WeaveCalls`** is for the rest of a recursion. Put the cursor in a function
and it shows what that function's names held on *each* call, in the window an
LSP hover uses — a column per name, a row per call:

```
loop — 12 calls

call  d        c              i  h  m  =
────  ───────  ─────────────  ─  ─  ─  ──────────
   1  0 2 7 0  {}             2  7  2  {0 2 7 0}…
   2  2 3 1 2  {0 2 7 0}      1  3  1  {0 2 7 0…
```

It runs on demand rather than on save, and for good reason: recording per call
costs the fusion inside the body, and a watched function is not inlined into a
fused loop, so it is a real difference in what gets compiled. The first calls
and the last are kept with the count between them, since a base case that never
fires shows up in the head and a loop that will not settle shows up in the tail.

## Commands

| | |
|---|---|
| `:WeaveTrace` | start showing values in this buffer |
| `:WeaveTraceOff` | stop, and clear |
| `:WeaveTraceToggle` | |
| `:WeaveInput` | say which input file is being read; `test`, `in` or a file name switches it |
| `:WeaveInputToggle` | go round `./in`, the sample, and part two's own sample when there is one |
| `:WeaveDoc` | a word's card: type, an example, the puzzles it is for; alone, the puzzle cheat sheet (`!` the word under the cursor) |
| `:WeaveDocToggle` | show or hide the docs window, on the word under the cursor or where you left it |
| `:WeaveVerbs` | search the built-in verbs by name or by meaning, in the same window |
| `:WeaveCalls` | what the enclosing function's names held, call by call |
| `:AocInput` | fetch the puzzle input beside this program |
| `:AocProblem` | show the day's problem in a split (`!` refetches) |
| `:AocCheck` | run the program on the saved example and compare with the answer the problem gives |
| `:AocSubmit` | submit the answer for the part the cursor is in, checking the example first (`!` sends it anyway) |
| `:AocTime` | what has been answered, and how long until another may be sent |
| `:AocDay` | open a day's program, making it and fetching its input and problem; waits for one not out yet (`next`, `prev`, `5`, `5 2019`) |
| `:AocSample` | in `problem.md`: save the example block under the cursor (or the selected lines) as the sample; `2` for part two's |
| `:AocExpect` | set the answer an example gives: `:AocExpect 1 142`, or the word under the cursor |

## Looking a word up

**`K`** on any of Weave's own words opens its card in a window below: a verb,
a keyword like `through`, `ward` or `where`, a hole like `this`, a type, a
constructor. A card leads with the type and a short example that runs, the
answer as a comment, then says what the word does and which kinds of puzzle
it is reached for:

```
sift :: (a -> Spirit) -> Thread a -> Thread a
  filter  ·  Sequences

  [1 2 3 4 5] through sift even   # [2 4]

sift test xs: the elements test answers Light to, in order.

The Thread minus what the test turned down. `cull` is this one inverted.
```

```
through  ·  particle
  `|` spelled as a word.

  "a b c" through words through len   # 3
  [3 1 2] | sort | first              # Held 1
```

Every example on a card is compiled and run by the compiler's tests, so none
of them can quietly stop being true. `K` keeps the cursor in your code; a
language server's hover, once it takes `K`, carries the same example.

**`:WeaveDoc`** with no word is the puzzle cheat sheet, the other way round:
the shape a puzzle has, then what to reach for.

```
Grids
  neighbours                            nb4, nb8 (values) and around4, around8 (coordinates)
  where is the S                        sited g 'S'; every one with sites
Searching
  fewest steps, cheapest path           waygate step start done (Dijkstra)
```

In the window, **`<CR>`** (or `K`) on a word opens its card, **`<BS>`** goes
back and `<C-i>` forward again, **`gs`** is the cheat sheet, **`s`** searches
the verbs and **`q`** closes. A word with no card of its own — `filter`,
`reduce`, `zip`, another language's name — lists the words that mention it.

**`:WeaveDocToggle`** is the one key for all of it: closed, it opens on the
word under the cursor, or where you left it, or on the cheat sheet; open, it
closes. With `keymaps = true` it is `<localleader>k`, a step from `K`, in code and in the window
alike.

**`:WeaveVerbs filter`** searches the whole vocabulary by name, type or
meaning — other languages' names included — into the same window, and
`:WeaveVerbs` alone lists everything to read through with `/`.

`keymaps = true` in setup puts the everyday ones on `<localleader>` in Weave
buffers — `s` submit, `c` check, `p` problem, `t` toggle the input, `n` and `N`
the next and previous day, `w` the wait, `v` `:WeaveCalls`, `k` the docs
window — or give it your
own table of `{ lhs = "Command" }`. Whichever keys are set are listed, in
plain words, at the top of the cheat sheet, so the docs key is the only one to
remember; `:map` shows the same words. Two more worth having:

```lua
vim.keymap.set("n", "<leader>wd", "<cmd>WeaveDocToggle<cr>", { desc = "Weave: docs window" })
vim.o.statusline = "%f %m%=%{v:lua.require'weave'.status()} %l:%c "
```

`require("weave").status()` is a short line for a statusline: the puzzle, its
stars, the input being read and anything being waited for —
`2025·3 ★☆ test · answer in 42s`, or `2025·4 opens in 2h 13m` — and empty in
any file that is not a puzzle's. `require("weave").input_kind()` answers just
`"in"`, `"test"` or a file's name.

## Advent of Code

Which puzzle a file belongs to is read off the directories above it, so none
of the commands needs telling. A tree laid out `.../2017/5/pt2.weave` — or
`.../2024/day05/` — needs no configuration at all.

The session cookie is read from a **file**, not a setting, because a setting
ends up committed and a cookie is a credential. By default that is
`advent_of_code/.session` at the top of the repository the file is in.

```
$ mkdir -p advent_of_code && cp /dev/stdin advent_of_code/.session
<paste the session cookie>
$ echo advent_of_code/.session >> .gitignore
```

**`:AocDay`** starts a day. In December it opens today's puzzle; otherwise, and
with `next`, the day after the one you are in; `prev`, `5` and `5 2019` say
which. A day not started yet gets its folder (`2025/5`, beside the other days)
and a first `w.weave` from the template — the input read and one bare chain per
part, so the ghost text has something to show from the first save — then the
input is fetched and the problem opens on the right. A puzzle that is **not out
yet** is waited for: `:AocDay` before midnight in New York says how long, the
statusline counts down, and the input and the problem arrive a couple of
seconds after it opens, with nothing to type. Nothing asks the site for a
puzzle before then, `:AocInput` and `:AocProblem` included.

**`:AocInput`** fetches the input into the program's own directory as `in`. It
is fetched once and never again — the input does not change, and asking twice
is asking the site for something it already gave. Opening a `.weave` file in a
day directory does this by itself, quietly, which is why most days need the
command not at all.

**`:AocProblem`** fetches the day's text, renders it as Markdown into
`problem.md`, and opens it in a vertical split on the right **without taking
the cursor out of the file you are editing**. Every call after the first reads
the saved copy, so the site is asked once however often the window is closed.
Part two only appears once part one is answered — which a right answer now does
for you: the day is refetched and a window already showing it is scrolled to
`--- Part Two ---`. It opens no window that was not open, because a submission
is not a request to read. `:AocProblem!` refetches by hand if you want it.

It also saves the **worked example** beside the program: part one's sample input
as `test` (unless you already have a `test` or `test.txt`), part two's as
`test2` when part two brings one of its own, and the answers the text gives for
them in `expect`:

```
1: 142
2?: 281
```

A plain `1:` is an answer the site set in bold, which is how it marks the answer
to an example. `2?:` is one read from where it stood in the text, because older
years did not bold their answers; edit the file to correct a guess, and drop the
`?` once you are sure of it. A day whose only blocks are drawings of the rules
or logs of the example being worked gets no `test` at all, since a wrong one is
worse than none. A `problem.md` saved by an older version of this plugin, with a
stray backtick on the first and last line of every block, is mended the next
time `:AocProblem` opens it, and its example saved then.

**`:AocCheck`** runs the program on those examples and compares what it prints
with `expect`:

```
aoc: part 1: 142 ✓
part 2: 276, the example says 281 ✗
```

`:AocCheck 2` checks one part. It compiles once for both parts.

You rarely need it, because **every save checks too**. While the buffer reads the
real input, each part's answer is followed by how the example came out:

```
input | count (eq 0)                       = 1195  ex ✓
input | pairs | bend hits | sum            = 6770  ex 6 ✗ 7
```

and while it reads the sample (`:WeaveInputToggle`), the answer itself is held
to `expect`: `= 3 ✓`, or `= 2 ✗ 3`. Once a part is solved, its answer on the
real input is held to the one that solved it — `= 1195 ★` — so a change made to
speed a solution up that changes its answer says so on the save that did it:
`= 1194 ✗ solved with 1195`. The solved answers come from the saved problem,
which keeps the site's "Your puzzle answer was" lines, and from the day's `.aoc`.
`check_on_save = false` turns the example run off.

When the problem walks through several examples and the one saved is not the
one you want, put the cursor in the right block in `problem.md` and
**`:AocSample`** (or select lines and `:'<,'>AocSample`); `:AocSample 2` saves
part two's. **`:AocExpect 1`** on the answer in the text sets what it should
give — the word under the cursor, cleaned of bold and backticks — or
`:AocExpect 2 281` says it outright. An answer set this way, or one whose `?`
you dropped, stays put when the problem is fetched again.

**`:AocSubmit`** runs the program, takes the answer belonging to the part the
cursor is in, and sends it. A Weave file for a day is one binding for the input
and one bare chain per part, so the first bare chain is part one and the second
is part two — put the cursor in the one you mean. When `expect` has a bold
answer for that part, the program is run on the example first and an answer that
gets the example wrong is **held back**, since it is almost always wrong for the
real input too and sending it costs the cooldown; `:AocSubmit!` sends it anyway.
A guessed answer is only shown, never held against you. The reply is read back as
right, wrong, too high, too low, or too soon, and the cooldown is remembered in
`.aoc` beside the program.

Every submission is also appended to the answers in `.aoc`: when, which part,
the answer, and what came back. The same file holds what rfx, Point and the
`aoc` command keep about the day (timer runs, speed), so committing it carries
the day's history to another machine; older `.aoc-submitted` and `.aoc-answers`
files are read and folded in on the next submission. That ledger is what lets `:AocSubmit` **refuse** an answer the record already rules
out — the same answer graded before is graded the same way now, and an answer at
or past a bound already found is past it. `:AocSubmit!` sends it anyway, which
is what the bang already meant for the wait. Only a verdict the site actually
reached counts: "too soon" means the answer was never graded, so repeating one
is allowed.

**`:AocTime`** reads it back:

```
aoc: 3m 20s to wait — last: too high
part 1: 4000 (too low), 9000 (too high), 5500 (wrong)
  between 4000 and 9000
part 2: 17 (right)
```

The bracket is the whole reason the site bothers to say *which way* you were
wrong, and it is thrown away if nobody writes it down.

## Setup

```lua
require("weave").setup()
```

Everything below is a default, so the call above is a complete configuration.

```lua
require("weave").setup({
  cmd = "weave",            -- the compiler; a bare name is looked up on PATH
  auto = true,              -- start tracing when a .weave file is opened
  on_save = true,           -- re-run on write
  input = "in",             -- the input, beside the program
  test_inputs = { "test", "test.txt", "example", "example.txt", "small", "small.txt" },
  input_patterns = { "*.txt", "*.in", "*.input", "input*" },  -- only where there is no `in`
  timeout_ms = 5000,        -- give up on a *definition* that will not finish
  memory_mb = 6144,         -- and on one that asks for more than this
  call_width = 28,          -- how wide one cell of the :WeaveCalls window may be
  prefix = "  = ",
  highlight = "WeaveTrace", -- links to Comment by default
  max_width = 120,
  lsp = false,              -- start `weave lsp` too; leave off if you already do
  diagnostics = true,       -- compile and runtime errors as diagnostics on save
  keymaps = false,          -- true for the <localleader> set, or a table of your own

  aoc = {
    auto_input = true,      -- fetch the input on opening a day's file
    session_file = "",      -- empty means <git root>/advent_of_code/.session
    input_name = "in",
    problem_name = "problem.md",
    check_before_submit = true,  -- hold back an answer that gets the example wrong
    check_on_save = true,   -- run the examples on every save, beside the real answers
    root = "",              -- where :AocDay puts days; empty works it out
    layout = "{year}/{day}",  -- or "{year}/day{day2}" for 2025/day03
    file_name = "w.weave",  -- what :AocDay calls a new day's program
    template = { ... },     -- its first lines, with {year} and {day}; or a function
    user_agent = "github.com/malleum/weave nvim plugin",  -- put your contact here
    host = "https://adventofcode.com",
    timeout_ms = 20000,
  },
})
```

The user agent names a person because the site asks that automated requests do.
Put your own contact in it.

It runs on Neovim 0.10 and later, and on 0.9: the two newer pieces it uses,
`vim.system` and `vim.uv`, are filled in there when missing.

## The rest of the editor story

- **`weave lsp`** — diagnostics, hover, completion over the built-ins and your
  own definitions, signature help, and formatting. Hover answers where a name is
  *bound* as well as where it is used — a parameter, a `weave` name, a name a
  pattern takes apart — which is the half anybody actually hovers. Set
  `lsp = true` above, or start it however you normally do. It also completes
  by the names other languages use — type `map`, pick `map → bend`, get `bend`
  — and a name like that left in the file gets a hint naming the Weave verb
  and a quick fix (`vim.lsp.buf.code_action()`) that swaps it in. If it ever
  misbehaves, `WEAVE_LSP_LOG=/tmp/weave-lsp.log` makes it append every method,
  its timing, and any panic with its stack.
- **`tree-sitter-weave`** — highlighting, folding, and ```weave blocks inside
  Markdown. It lives in [`tree-sitter-weave/`](../tree-sitter-weave), and the
  flake exposes it as a package `nvim-treesitter` can take directly.

## Why it needs a save

Tracing compiles the program and runs it: about 100 ms warm, since the runtime
is cached as object files and only your program is compiled each time. That is
fast enough for a save hook and not fast enough for every keystroke — which is
also the honest thing, because a value that changes as you type mid-expression
is noise.

Note that tracing evaluates **every** definition, including ones the answer
does not depend on. `timeout_ms` is the limit for *one* definition rather than
for the whole file, and `memory_mb` is the same bargain for memory: one that
runs past either is marked and the rest of the file is traced without it. This
plugin's own kill is a backstop at eight times the timeout, for a compiler that
hangs rather than a program that is slow.
