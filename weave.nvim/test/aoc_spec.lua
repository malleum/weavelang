-- The parts of lua/weave/aoc.lua that are logic rather than editor.
--
-- Everything here runs under a plain Lua with a stand-in for the handful of
-- `vim.*` functions the module touches, so the awkward bits — reading a year
-- and a day out of a path, deciding which part the cursor is in, reading what
-- the site said, turning the page into Markdown — are checked without an
-- editor, a network or a session cookie. The parts that do need those are the
-- parts with nothing in them but a request.
--
-- weave.nvim/aoc_test.go runs this when a Lua is on PATH.
-- Run from the plugin root: lua5.1 test/aoc_spec.lua
package.path = "lua/?.lua;" .. package.path

vim = {
  fs = {
    dirname = function(p) return (p:gsub("/[^/]*$", "")) end,
    basename = function(p) return (p:match("[^/]*$")) end,
    normalize = function(p) return p end,
    find = function() return {} end,
  },
  split = function(s, sep) local out = {} for part in (s.."/"):gmatch("([^/]*)/") do out[#out+1] = part end return out end,
  trim = function(s) return (s:gsub("^%s+", ""):gsub("%s+$", "")) end,
  gsplit = function(s, sep) return string.gmatch(s .. sep, "(.-)" .. sep) end,
  list_extend = function(a, b) for _, v in ipairs(b) do a[#a+1] = v end return a end,
  deepcopy = function(t)
    if type(t) ~= "table" then return t end
    local o = {} for k, v in pairs(t) do o[k] = vim.deepcopy(v) end return o
  end,
  tbl_deep_extend = function(_, a, b)
    local o = vim.deepcopy(a)
    for k, v in pairs(b or {}) do
      if type(v) == "table" and type(o[k]) == "table" then o[k] = vim.tbl_deep_extend("force", o[k], v) else o[k] = v end
    end
    return o
  end,
  log = { levels = { INFO = 2, WARN = 3, ERROR = 4 } },
  notify = function(msg) print("NOTIFY " .. msg) end,
  uv = { fs_stat = function() return nil end },
  fn = { expand = function(s) return s end, fnameescape = function(s) return s end },
  uri_encode = function(s) return s end,
  list_slice = function(t, a, b) local o = {} for i = a or 1, b or #t do o[#o + 1] = t[i] end return o end,
  api = { nvim_buf_get_lines = function(_, from, to, _)
    local out = {}
    for i = from + 1, math.min(to, #BUFFER) do out[#out + 1] = BUFFER[i] end
    return out
  end },
  bo = {}, wo = {},
}

local aoc = require("weave.aoc")

local function eq(what, got, want)
  if tostring(got) ~= tostring(want) then
    print("FAIL " .. what .. ": got " .. tostring(got) .. ", want " .. tostring(want))
    os.exit(1)
  end
  print("ok   " .. what)
end

-- puzzle_of
local cases = {
  { "/home/x/aoc/2017/5/pt2.weave", 2017, 5 },
  { "/home/x/advent/2024/day05/a.weave", 2024, 5 },
  { "/x/2015/25/z.weave", 2015, 25 },
  { "/x/2017/day-9/z.weave", 2017, 9 },
}
for _, c in ipairs(cases) do
  local p = aoc.puzzle_of(c[1])
  eq("puzzle " .. c[1], p and p.year, c[2])
  eq("puzzle day " .. c[1], p and p.day, c[3])
end
eq("no puzzle", aoc.puzzle_of("/home/x/scratch/a.weave"), nil)
eq("day out of range", aoc.puzzle_of("/x/2017/40/a.weave"), nil)

-- clock
eq("clock 0", aoc.clock(0), "now")
eq("clock 45", aoc.clock(45), "45s")
eq("clock 90", aoc.clock(90), "1m 30s")
eq("clock 7200", aoc.clock(7200), "2h 0m")

-- verdict
local right = "<article><p>That's the right answer!  You are one gold star closer.</p></article>"
local high = "<article><p>That's not the right answer; your answer is too high.  Please wait one minute and try again.</p></article>"
local low = "<article><p>That's not the right answer; your answer is too low.  Please wait 3 minutes and try again.</p></article>"
local soon = "<article><p>You gave an answer too recently; you have to wait after submitting. You have 30s left to wait.</p></article>"
local msg, wait = aoc.verdict(right);  eq("verdict right", msg, "right");    eq("verdict right wait", wait, 0)
msg, wait = aoc.verdict(high);         eq("verdict high", msg, "too high");  eq("verdict high wait", wait, 60)
msg, wait = aoc.verdict(low);          eq("verdict low", msg, "too low");    eq("verdict low wait", wait, 180)
msg, wait = aoc.verdict(soon);         eq("verdict soon", msg, "too soon");  eq("verdict soon wait", wait, 30)

-- to_markdown
local page = [[<html><body><article class="day-desc"><h2>--- Day 5: A Maze ---</h2><p>You have <em>a list</em> of offsets, like <code>0 3 0 1 -3</code>.</p><pre><code>0
3
0</code></pre><ul><li>first</li><li>second</li></ul></article></body></html>]]
local md = aoc.to_markdown(page, { year = 2017, day = 5 })
local function has(what, needle)
  if not md:find(needle, 1, true) then print("FAIL markdown " .. what .. "\n" .. md) os.exit(1) end
  print("ok   markdown " .. what)
end
has("title", "# Advent of Code 2017, day 5")
has("heading", "## --- Day 5: A Maze ---")
has("emphasis", "**a list**")
has("code", "`0 3 0 1 -3`")
has("fence", "```")
has("list", "- first")
if md:find("<") then print("FAIL markdown: tags left\n" .. md) os.exit(1) end
print("ok   markdown has no tags left")

-- The fence: a block of sample input comes out as a plain fenced block, with
-- no backtick on its first line and none on a line of its own after it. And an
-- `<em>` inside one is dropped rather than turned into asterisks.
has("fence holds the sample alone", "\n```\n0\n3\n0\n```\n")
if md:find("```\n`") then print("FAIL markdown: backtick inside the fence\n" .. md) os.exit(1) end
print("ok   markdown fence has no stray backtick")
local marked = aoc.to_markdown([[<article><p>For example:</p><pre><code>a<em>b</em>c &lt;d&gt;</code></pre><p>The answer is <code><em>42</em></code>.</p><p>What is it?</p></article>]], { year = 2024, day = 1 })
if not marked:find("\n```\nabc <d>\n```\n", 1, true) then print("FAIL markdown emphasis in a block\n" .. marked) os.exit(1) end
print("ok   markdown emphasis inside a block is dropped, entities read")
if not marked:find("**`42`**", 1, true) then print("FAIL markdown answer\n" .. marked) os.exit(1) end
print("ok   markdown an emphasised answer is bold code")

-- examples: the sample and the answer, from a page as it is fetched now.
local ex = aoc.examples(marked)
eq("example input", ex[1].input, "abc <d>")
eq("example answer", ex[1].answer, "42")
eq("example answer is sure", ex[1].sure, true)

-- And from a problem.md saved before the fence was fixed, which older years
-- did not bold: the answer is a guess, and says so.
local legacy = [[# Advent of Code 2017, day 5

For example, consider the following list of jump offsets:

```
`0
3
-3
`
```

Positive jumps move downward. In this example, the exit is reached in `5` steps.

**How many steps** does it take to reach the exit?

## --- Part Two ---

Using this rule with the above example, the process now takes `10` steps, and the offset values are left as `2 3 2 3 -1`.

**How many steps** does it now take to reach the exit?
]]
ex = aoc.examples(legacy)
eq("legacy input", ex[1].input, "0\n3\n-3")
eq("legacy answer", ex[1].answer, "5")
eq("legacy answer is a guess", ex[1].sure, false)
eq("part two reuses part one's input", tostring(ex[2].input), "nil")
eq("part two's answer is the one-word span", ex[2].answer, "10")
eq("unwrap mends the fence", aoc.unwrap_fences(legacy):find("```\n0\n3\n-3\n```", 1, true) ~= nil, true)
eq("unwrap leaves a mended file alone", aoc.unwrap_fences(aoc.unwrap_fences(legacy)), aoc.unwrap_fences(legacy))

-- A worked sum bolds only its answer.
ex = aoc.examples("For example, suppose you've recorded the following:\n\n```\n0: 3\n```\n\nThe trip severity is `0*3 + 6*4 = **24**`.\n\nWhat is it?\n")
eq("worked sum", ex[1].answer, "24")
eq("worked sum is sure", ex[1].sure, true)

-- introduces_input: the wording the site hands a sample over in, and not the
-- wording it shows the old one worked in.
eq("introduces: the following", aoc.introduces_input("For example, suppose you've recorded the following:\n\n"), true)
eq("introduces: For example:", aoc.introduces_input("For example:\n"), true)
eq("introduces: the example above", aoc.introduces_input("In the example above, the following nine regions are visible:\n"), false)
eq("introduces: no example", aoc.introduces_input("The hexes are aligned like this:\n"), false)
eq("introduces: a log", aoc.introduces_input("For example, suppose the player has 10 hit points:\n"), false)

-- verdict_line
local line, right = aoc.verdict_line(1, "142", { answer = "142", sure = true })
eq("verdict right", right, true); eq("verdict right line", line, "part 1: 142 ✓")
line, right = aoc.verdict_line(2, "140", { answer = "142", sure = false })
eq("verdict wrong", right, false)
eq("verdict says guessed", line:find("may be wrong", 1, true) ~= nil, true)

-- part_at: the first bare chain is part one, the second is part two.
BUFFER = {
  "nums is Source through earths",
  "",
  "nums through sum",
  "",
  "nums through prod",
  "",
}
eq("part at the first chain", aoc.part_at(0, 3), 1)
eq("part at the second chain", aoc.part_at(0, 5), 2)
eq("part above everything", aoc.part_at(0, 1), 1)

BUFFER = {
  "# a comment, not an answer",
  "Colour is Red | Green",
  "nums is [1 2 3]",
  "f x is add x 1",
  "nums through sum",
  "nums through prod",
}
eq("declarations are not answers", aoc.part_at(0, 5), 1)
eq("and the one after is part two", aoc.part_at(0, 6), 2)

BUFFER = {
  "calc n is div n 3",
  "",
  "Source through earths through sum",
  "",
  "Source through earths as calc",
  "  through sum",
}
eq("a chain may start with Source", aoc.part_at(0, 3), 1)
eq("and part two too", aoc.part_at(0, 6), 2)

-- line_holding: where a refetched problem scrolls to when part two arrives.
local problem = {
  "# Advent of Code 2017, day 5",
  "",
  "## --- Day 5: A Maze of Twisty Trampolines ---",
  "",
  "text",
  "",
  "## --- Part Two ---",
  "",
  "more text",
}
eq("finds part two", aoc.line_holding(problem, "Part Two"), 7)
eq("finds the first match", aoc.line_holding(problem, "##"), 3)
eq("nothing to find", tostring(aoc.line_holding(problem, "Part Three")), "nil")
eq("an empty file", tostring(aoc.line_holding({}, "Part Two")), "nil")
-- The text is looked for plainly, not as a pattern, since a heading is full of
-- punctuation a pattern would read as syntax.
eq("dashes are not a pattern", aoc.line_holding(problem, "--- Part Two ---"), 7)

-- history, bracket, tried and report: what has already been sent.
--
-- "Wrong" is not the useful part of a wrong answer; which answer was wrong is,
-- and a too-high and a too-low between them say where the answer must be.
local dir = os.getenv("TMPDIR") or "/tmp"
local puzzle = { dir = dir, year = 2017, day = 5 }
local answers = dir .. "/.aoc-answers"
os.remove(answers)
os.remove(dir .. "/.aoc-submitted")
os.remove(dir .. "/.aoc")

eq("nothing sent yet", #aoc.history(puzzle), 0)

local f = assert(io.open(answers, "w"))
f:write("1000\t1\t4000\ttoo low\n")
f:write("1100\t1\t9000\ttoo high\n")
f:write("1200\t1\t5500\twrong\n")
f:write("1300\t1\t5500\twrong\n")
f:write("1400\t2\t17\tright\n")
f:close()

local entries = aoc.history(puzzle)
eq("every answer is read back", #entries, 5)
eq("with its part", entries[5].part, 2)
eq("and what the site said", entries[2].verdict, "too high")

local low, high = aoc.bracket(entries, 1)
eq("a too low is a lower bound", low, 4000)
eq("a too high is an upper one", high, 9000)
eq("and a part with neither has none", tostring(aoc.bracket(entries, 2)), "nil")

local tried = aoc.tried(entries, 1)
eq("three distinct answers", #tried, 3)
eq("the first, with its verdict", tried[1], "4000 (too low)")
eq("the same answer twice is listed once", tried[3], "5500 (wrong)")

local report = aoc.report(puzzle)
eq("no stamp file means you may answer", report[1], "you may answer now")
eq("part one's answers", report[2], "part 1: 4000 (too low), 9000 (too high), 5500 (wrong)")
eq("and where the answer has to be", report[3], "  between 4000 and 9000")
eq("part two's", report[4], "part 2: 17 (right)")

-- The day's .aoc (shared with rfx and the aoc command) holds the same
-- record; an older .aoc-answers beside it is read too, oldest first.
local meta = assert(io.open(dir .. "/.aoc", "w"))
meta:write('{"speed": {}, "answers": [{"at": 900, "part": 1, "answer": "100", "verdict": "too low"}],'
  .. ' "wait": {"at": ' .. os.time() .. ', "secs": 300, "verdict": "too low"}}')
meta:close()
os.remove(dir .. "/.aoc-submitted")
local both = aoc.history(puzzle)
eq("the .aoc answers come first, by time", both[1].answer, "100")
eq("and the older file's follow", #both, 6)
local left, last = aoc.cooldown_left(puzzle)
eq("the wait comes from .aoc", left > 0 and left <= 300, true)
eq("with the verdict", last, "too low")
os.remove(dir .. "/.aoc")

-- Only whole numbers can be compared, so a word answer bounds nothing.
local words = {
  { at = 1, part = 1, answer = "abcdef", verdict = "too high" },
  { at = 2, part = 1, answer = "12", verdict = "too low" },
}
local wlow, whigh = aoc.bracket(words, 1)
eq("a word is not a bound", tostring(whigh), "nil")
eq("but a number beside it still is", wlow, 12)

-- known_false: what the record already rules out, so a submission that cannot
-- be right is not spent finding that out again.
eq("a repeat of a wrong answer", aoc.known_false(entries, 1, "5500"),
  "already sent, and it was wrong")
eq("a repeat of a too high one", aoc.known_false(entries, 1, "9000"),
  "already sent, and it was too high")
eq("at the lower bound", aoc.known_false(entries, 1, "4000"),
  "already sent, and it was too low")
eq("below the lower bound", aoc.known_false(entries, 1, "3999"),
  "3999 is not above 4000, which came back too low")
eq("above the upper bound", aoc.known_false(entries, 1, "12000"),
  "12000 is not below 9000, which came back too high")
eq("inside the bracket is allowed", tostring(aoc.known_false(entries, 1, "6000")), "nil")
eq("a bound is per part", tostring(aoc.known_false(entries, 2, "3999")), "nil")
eq("and a right answer is named as such", aoc.known_false(entries, 2, "17"),
  "already sent, and it was right")

-- An answer nobody graded says nothing. "Too soon" means the site never looked
-- at it, so repeating it has to be allowed.
local ungraded = {
  { at = 1, part = 1, answer = "77", verdict = "too soon" },
  { at = 2, part = 1, answer = "88", verdict = "unclear — read the reply" },
}
eq("a too-soon answer is not ruled out", tostring(aoc.known_false(ungraded, 1, "77")), "nil")
eq("nor an unclear one", tostring(aoc.known_false(ungraded, 1, "88")), "nil")

-- A word answer cannot be bracketed, but it can still be an exact repeat.
local words2 = {
  { at = 1, part = 1, answer = "ZFHKBJZW", verdict = "wrong" },
  { at = 2, part = 1, answer = "40", verdict = "too low" },
}
eq("a repeated word", words2 and aoc.known_false(words2, 1, "ZFHKBJZW"),
  "already sent, and it was wrong")
eq("a different word is not bounded", tostring(aoc.known_false(words2, 1, "ABCDEFGH")), "nil")

-- clock over a day
eq("clock two days", aoc.clock(2 * 86400 + 3 * 3600 + 5), "2d 3h")

-- A part already answered keeps its answer in the saved problem, and the
-- example reader does not take that answer for the example's.
local solved = aoc.to_markdown([[<article><h2>--- Day 1: X ---</h2><p>For example:</p><pre><code>1
2</code></pre><p>Here it gives <code>9</code> in all.</p><p>What is it?</p></article><p>Your puzzle answer was <code>1195</code>.</p><article><h2>--- Part Two ---</h2><p>Now it is <code><em>12</em></code>.</p><p>What now?</p></article><p>Your puzzle answer was <code>6770</code>.</p>]], { year = 2016, day = 1 })
eq("part one's answer is kept", solved:find("\nYour puzzle answer was `1195`.", 1, true) ~= nil, true)
eq("and part two's", solved:find("\nYour puzzle answer was `6770`.", 1, true) ~= nil, true)
local ex = aoc.examples(solved)
eq("the example's answer is still the example's", ex[1].answer, "9")
eq("part two's from the text", ex[2].answer, "12")

-- when puzzles open
eq("2025 has twelve days", aoc.days_in(2025), 12)
eq("2024 has twenty-five", aoc.days_in(2024), 25)
eq("day one opens at five in the morning UTC", os.date("!%Y-%m-%d %H:%M", aoc.unlock_at(2025, 1)), "2025-12-01 05:00")
local before = aoc.unlock_at(2026, 3) - 90
eq("ninety seconds before", aoc.locked_for({ year = 2026, day = 3 }, before), 90)
eq("and open after", aoc.locked_for({ year = 2026, day = 3 }, before + 100), 0)
eq("today in December, New York's day", aoc.today(aoc.unlock_at(2026, 3) + 60).day, 3)
eq("an hour before it opens is still the day before", aoc.today(aoc.unlock_at(2026, 3) - 3600).day, 2)
eq("the eve of December is day one", aoc.today(aoc.unlock_at(2026, 1) - 3600).day, 1)
eq("no puzzle in July", aoc.today(aoc.unlock_at(2026, 1) - 150 * 86400), nil)
eq("nor past the last day", aoc.today(aoc.unlock_at(2025, 13) + 60), nil)

-- which day :AocDay means
local nov = aoc.unlock_at(2026, 1) - 7 * 86400
local here = "/r/2025/4/w.weave"
local function day_of(args, from, now)
  local d, why = aoc.which_day(args, from, now)
  return d and (d.year .. "/" .. d.day) or why
end
eq("no argument outside December is the next day", day_of("", here, nov), "2025/5")
eq("no argument in December is today", day_of("", here, aoc.unlock_at(2026, 2) + 10), "2026/2")
eq("unless that is this file, then the next", day_of("", "/r/2026/2/w.weave", aoc.unlock_at(2026, 2) + 10), "2026/3")
eq("next", day_of("next", here, nov), "2025/5")
eq("prev", day_of("prev", here, nov), "2025/3")
eq("a day of this file's year", day_of("9", here, nov), "2025/9")
eq("a day and a year", day_of("9 2019", here, nov), "2019/9")
eq("the year first works too", day_of("2019 9", here, nov), "2019/9")
eq("a day with no file is last December's in November", day_of("9", "", nov), "2025/9")
eq("2025 stops at twelve", day_of("13", here, nov), "2025 has no day 13")
eq("next stops at the end", day_of("next", "/r/2025/12/w.weave", nov), "2025 has no day 13")
eq("prev from day one", day_of("prev", "/r/2024/1/w.weave", nov), "2024 has no day 0")

-- where a day goes
eq("day folder", (aoc.day_path("/r", 2025, 3)), "/r/2025/3")
eq("day file", select(2, aoc.day_path("/r", 2025, 3)), "/r/2025/3/w.weave")
eq("the template fills in the day", aoc.template(2025, 3)[1], "# 2025 day 3")
eq("and has two parts", #aoc.template(2025, 3), 7)

-- picking an example by hand
local md_lines = { "text", "```", "a", "b", "```", "more", "```", "c", "```" }
eq("the block the cursor is in", table.concat(aoc.block_at(md_lines, 4), ","), "a,b")
eq("on a fence counts", table.concat(aoc.block_at(md_lines, 7), ","), "c")
eq("between blocks is none", aoc.block_at(md_lines, 6), nil)
eq("bold code answer", aoc.answer_word("`**3**`."), "3")
eq("plain answer", aoc.answer_word("(42),"), "42")
eq("answers read from output", table.concat(aoc.answers_in("1195\n\n 6770 \n"), ","), "1195,6770")

-- the answers in a file are its bare chains, each over all its lines
local prog = {
  "input is Source",
  "",
  "step s is",
  "  pick s 1 2",
  "",
  "braid step 0 input",
  "  through len",
  "  # a note",
  "",
  "scan step 0 input",
  "Big :: Earth",
}
local ch = aoc.chains(prog)
eq("two chains", #ch, 2)
eq("part one runs over its continuation", ch[1].first .. "-" .. ch[1].last, "6-7")
eq("part two is one line", ch[2].first .. "-" .. ch[2].last, "10-10")

os.remove(answers)

print("all ok")
