// The Advent of Code logic, checked without an editor, a network or a
// session cookie. The cases are weave.nvim's (test/aoc_spec.lua), since the two
// read and write the same files and have to agree.
"use strict";

const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const aoc = require("../../src/aoc");

const eq = assert.deepStrictEqual;

test("which puzzle a path is", () => {
  for (const [p, y, d] of [
    ["/home/x/aoc/2017/5/pt2.weave", 2017, 5],
    ["/home/x/advent/2024/day05/a.weave", 2024, 5],
    ["/x/2015/25/z.weave", 2015, 25],
    ["/x/2017/day-9/z.weave", 2017, 9],
  ]) {
    const got = aoc.puzzleOf(p);
    eq([got.year, got.day], [y, d], p);
  }
  eq(aoc.puzzleOf("/home/x/scratch/a.weave"), null);
  eq(aoc.puzzleOf("/x/2017/40/a.weave"), null);
});

test("clock", () => {
  eq(aoc.clock(0), "now");
  eq(aoc.clock(45), "45s");
  eq(aoc.clock(90), "1m 30s");
  eq(aoc.clock(7200), "2h 0m");
  eq(aoc.clock(2 * 86400 + 3 * 3600 + 5), "2d 3h");
});

test("what the site said", () => {
  const right = "<article><p>That's the right answer!  You are one gold star closer.</p></article>";
  const high = "<article><p>That's not the right answer; your answer is too high.  Please wait one minute and try again.</p></article>";
  const low = "<article><p>That's not the right answer; your answer is too low.  Please wait 3 minutes and try again.</p></article>";
  const soon = "<article><p>You gave an answer too recently; you have to wait after submitting. You have 30s left to wait.</p></article>";
  eq(aoc.verdict(right), { verdict: "right", wait: 0 });
  eq(aoc.verdict(high), { verdict: "too high", wait: 60 });
  eq(aoc.verdict(low), { verdict: "too low", wait: 180 });
  eq(aoc.verdict(soon), { verdict: "too soon", wait: 30 });
});

test("the problem page as Markdown", () => {
  const page = `<html><body><article class="day-desc"><h2>--- Day 5: A Maze ---</h2><p>You have <em>a list</em> of offsets, like <code>0 3 0 1 -3</code>.</p><pre><code>0
3
0</code></pre><ul><li>first</li><li>second</li></ul></article></body></html>`;
  const md = aoc.toMarkdown(page, { year: 2017, day: 5 });
  for (const needle of ["# Advent of Code 2017, day 5", "## --- Day 5: A Maze ---", "**a list**", "`0 3 0 1 -3`", "- first", "\n```\n0\n3\n0\n```\n"]) {
    assert.ok(md.includes(needle), `${needle} in\n${md}`);
  }
  assert.ok(!md.includes("<"), md);
  assert.ok(!md.includes("```\n`"), md);

  const marked = aoc.toMarkdown(`<article><p>For example:</p><pre><code>a<em>b</em>c &lt;d&gt;</code></pre><p>The answer is <code><em>42</em></code>.</p><p>What is it?</p></article>`, { year: 2024, day: 1 });
  assert.ok(marked.includes("\n```\nabc <d>\n```\n"), marked);
  assert.ok(marked.includes("**`42`**"), marked);
  const ex = aoc.examples(marked);
  eq(ex[0], { input: "abc <d>", answer: "42", sure: true });
});

test("examples from an older problem, which did not bold its answers", () => {
  const legacy = `# Advent of Code 2017, day 5

For example, consider the following list of jump offsets:

\`\`\`
\`0
3
-3
\`
\`\`\`

Positive jumps move downward. In this example, the exit is reached in \`5\` steps.

**How many steps** does it take to reach the exit?

## --- Part Two ---

Using this rule with the above example, the process now takes \`10\` steps, and the offset values are left as \`2 3 2 3 -1\`.

**How many steps** does it now take to reach the exit?
`;
  const ex = aoc.examples(legacy);
  eq(ex[0], { input: "0\n3\n-3", answer: "5", sure: false });
  eq(ex[1].input, null);
  eq(ex[1].answer, "10");
});

test("a worked sum bolds only its answer", () => {
  const ex = aoc.examples("For example, suppose you've recorded the following:\n\n```\n0: 3\n```\n\nThe trip severity is `0*3 + 6*4 = **24**`.\n\nWhat is it?\n");
  eq([ex[0].answer, ex[0].sure], ["24", true]);
});

test("which paragraphs hand a sample over", () => {
  eq(aoc.introducesInput("For example, suppose you've recorded the following:\n\n"), true);
  eq(aoc.introducesInput("For example:\n"), true);
  eq(aoc.introducesInput("In the example above, the following nine regions are visible:\n"), false);
  eq(aoc.introducesInput("The hexes are aligned like this:\n"), false);
  eq(aoc.introducesInput("For example, suppose the player has 10 hit points:\n"), false);
});

test("a solved part keeps its answer, and it is not taken for the example's", () => {
  const solved = aoc.toMarkdown(`<article><h2>--- Day 1: X ---</h2><p>For example:</p><pre><code>1
2</code></pre><p>Here it gives <code>9</code> in all.</p><p>What is it?</p></article><p>Your puzzle answer was <code>1195</code>.</p><article><h2>--- Part Two ---</h2><p>Now it is <code><em>12</em></code>.</p><p>What now?</p></article><p>Your puzzle answer was <code>6770</code>.</p>`, { year: 2016, day: 1 });
  assert.ok(solved.includes("\nYour puzzle answer was `1195`."), solved);
  assert.ok(solved.includes("\nYour puzzle answer was `6770`."), solved);
  const ex = aoc.examples(solved);
  eq(ex[0].answer, "9");
  eq(ex[1].answer, "12");
});

test("which part a line is in", () => {
  let lines = ["nums is Source through earths", "", "nums through sum", "", "nums through prod", ""];
  eq(aoc.partAt(lines, 3), 1);
  eq(aoc.partAt(lines, 5), 2);
  eq(aoc.partAt(lines, 1), 1);
  lines = ["# a comment, not an answer", "Colour is Red | Green", "nums is [1 2 3]", "f x is add x 1", "nums through sum", "nums through prod"];
  eq(aoc.partAt(lines, 5), 1);
  eq(aoc.partAt(lines, 6), 2);
  lines = ["calc n is div n 3", "", "Source through earths through sum", "", "Source through earths as calc", "  through sum"];
  eq(aoc.partAt(lines, 3), 1);
  eq(aoc.partAt(lines, 6), 2);
});

test("the answers are the bare chains, each over all its lines", () => {
  const prog = ["input is Source", "", "step s is", "  pick s 1 2", "", "braid step 0 input", "  through len", "  # a note", "", "scan step 0 input", "Big :: Earth"];
  eq(aoc.chains(prog), [{ first: 6, last: 7 }, { first: 10, last: 10 }]);
  eq(aoc.answersIn("1195\n\n 6770 \n"), ["1195", "6770"]);
});

test("what has been sent, and what it rules out", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "weave-aoc-"));
  eq(aoc.history(dir).length, 0);
  fs.writeFileSync(path.join(dir, ".aoc-answers"), "1000\t1\t4000\ttoo low\n1100\t1\t9000\ttoo high\n1200\t1\t5500\twrong\n1300\t1\t5500\twrong\n1400\t2\t17\tright\n");
  const entries = aoc.history(dir);
  eq(entries.length, 5);
  eq(entries[4].part, 2);
  eq(entries[1].verdict, "too high");
  eq(aoc.bracket(entries, 1), { low: 4000, high: 9000 });
  eq(aoc.bracket(entries, 2), { low: null, high: null });
  eq(aoc.report(dir), ["you may answer now", "part 1: 4000 (too low), 9000 (too high), 5500 (wrong)", "  between 4000 and 9000", "part 2: 17 (right)"]);

  eq(aoc.knownFalse(entries, 1, "5500"), "already sent, and it was wrong");
  eq(aoc.knownFalse(entries, 1, "9000"), "already sent, and it was too high");
  eq(aoc.knownFalse(entries, 1, "4000"), "already sent, and it was too low");
  eq(aoc.knownFalse(entries, 1, "3999"), "3999 is not above 4000, which came back too low");
  eq(aoc.knownFalse(entries, 1, "12000"), "12000 is not below 9000, which came back too high");
  eq(aoc.knownFalse(entries, 1, "6000"), null);
  eq(aoc.knownFalse(entries, 2, "3999"), null);
  eq(aoc.knownFalse(entries, 2, "17"), "already sent, and it was right");

  const ungraded = [
    { at: 1, part: 1, answer: "77", verdict: "too soon" },
    { at: 2, part: 1, answer: "88", verdict: "unclear — read the reply" },
  ];
  eq(aoc.knownFalse(ungraded, 1, "77"), null);
  eq(aoc.knownFalse(ungraded, 1, "88"), null);
  const words = [
    { at: 1, part: 1, answer: "ZFHKBJZW", verdict: "wrong" },
    { at: 2, part: 1, answer: "40", verdict: "too low" },
  ];
  eq(aoc.knownFalse(words, 1, "ZFHKBJZW"), "already sent, and it was wrong");
  eq(aoc.knownFalse(words, 1, "ABCDEFGH"), null);
  eq(aoc.bracket([{ at: 1, part: 1, answer: "abcdef", verdict: "too high" }, { at: 2, part: 1, answer: "12", verdict: "too low" }], 1), { low: 12, high: null });

  // The day's .aoc holds the same record; an older .aoc-answers beside it is read too.
  const now = Math.floor(Date.now() / 1000);
  fs.writeFileSync(path.join(dir, ".aoc"), `{"speed": {}, "answers": [{"at": 900, "part": 1, "answer": "100", "verdict": "too low"}], "wait": {"at": ${now}, "secs": 300, "verdict": "too low"}}`);
  const both = aoc.history(dir);
  eq(both[0].answer, "100");
  eq(both.length, 6);
  const cd = aoc.cooldownLeft(dir);
  assert.ok(cd.left > 0 && cd.left <= 300);
  eq(cd.note, "too low");

  // Remembering a submission folds the old files in and keeps the rest of .aoc.
  aoc.rememberSubmission(dir, 60, "too high", 1, "7000", now + 1);
  const meta = JSON.parse(fs.readFileSync(path.join(dir, ".aoc"), "utf8"));
  eq(meta.speed, {});
  eq(meta.answers.length, 7);
  eq(meta.answers[6], { at: now + 1, part: 1, answer: "7000", verdict: "too high" });
  eq(fs.existsSync(path.join(dir, ".aoc-answers")), false);
  eq(aoc.bracket(aoc.history(dir), 1), { low: 4000, high: 7000 });
  fs.rmSync(dir, { recursive: true, force: true });
});

test("when puzzles open", () => {
  eq(aoc.daysIn(2025), 12);
  eq(aoc.daysIn(2024), 25);
  eq(new Date(aoc.unlockAt(2025, 1) * 1000).toISOString().slice(0, 16), "2025-12-01T05:00");
  const before = aoc.unlockAt(2026, 3) - 90;
  eq(aoc.lockedFor({ year: 2026, day: 3 }, before), 90);
  eq(aoc.lockedFor({ year: 2026, day: 3 }, before + 100), 0);
  eq(aoc.today(aoc.unlockAt(2026, 3) + 60).day, 3);
  eq(aoc.today(aoc.unlockAt(2026, 3) - 3600).day, 2);
  eq(aoc.today(aoc.unlockAt(2026, 1) - 3600).day, 1);
  eq(aoc.today(aoc.unlockAt(2026, 1) - 150 * 86400), null);
  eq(aoc.today(aoc.unlockAt(2025, 13) + 60), null);
});

test("which day Open a Day means", () => {
  const nov = aoc.unlockAt(2026, 1) - 7 * 86400;
  const here = "/r/2025/4/w.weave";
  const dayOf = (args, from, now) => {
    const d = aoc.whichDay(args, from, now);
    return "error" in d ? d.error : `${d.year}/${d.day}`;
  };
  eq(dayOf("", here, nov), "2025/5");
  eq(dayOf("", here, aoc.unlockAt(2026, 2) + 10), "2026/2");
  eq(dayOf("", "/r/2026/2/w.weave", aoc.unlockAt(2026, 2) + 10), "2026/3");
  eq(dayOf("next", here, nov), "2025/5");
  eq(dayOf("prev", here, nov), "2025/3");
  eq(dayOf("9", here, nov), "2025/9");
  eq(dayOf("9 2019", here, nov), "2019/9");
  eq(dayOf("2019 9", here, nov), "2019/9");
  eq(dayOf("9", "", nov), "2025/9");
  eq(dayOf("13", here, nov), "2025 has no day 13");
  eq(dayOf("next", "/r/2025/12/w.weave", nov), "2025 has no day 13");
  eq(dayOf("prev", "/r/2024/1/w.weave", nov), "2024 has no day 0");
});

test("where a day goes, and what it starts with", () => {
  eq(aoc.dayPath("/r", "{year}/{day}", "w.weave", 2025, 3), { dir: path.join("/r", "2025", "3"), file: path.join("/r", "2025", "3", "w.weave") });
  eq(aoc.dayPath("/r", "{year}/day{day2}", "w.weave", 2025, 3).dir, path.join("/r", "2025", "day03"));
  const t = aoc.template(["# {year} day {day}", "", "x"], 2025, 3);
  eq(t, "# 2025 day 3\n\nx\n");
  eq(aoc.answerWord("`**3**`."), "3");
  eq(aoc.answerWord("(42),"), "42");
});

test("saving the examples beside the program", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "weave-ex-"));
  const md = aoc.toMarkdown(`<article><p>For example:</p><pre><code>1
2</code></pre><p>The answer is <code><em>3</em></code>.</p><p>What is it?</p></article><article><h2>--- Part Two ---</h2><p>For example, consider these:</p><pre><code>5
6</code></pre><p>Now <code><em>11</em></code>.</p><p>What now?</p></article>`, { year: 2024, day: 1 });
  const names = { testInputs: ["test", "test.txt"], test2: "test2", expect: "expect" };
  eq(aoc.saveExamples(dir, md, names), ["test", "test2", "expect"]);
  eq(fs.readFileSync(path.join(dir, "test"), "utf8"), "1\n2\n");
  eq(fs.readFileSync(path.join(dir, "test2"), "utf8"), "5\n6\n");
  eq(aoc.readExpect(dir), { 1: { answer: "3", sure: true }, 2: { answer: "11", sure: true } });
  // A sample already there is yours, and an answer you settled stays.
  fs.writeFileSync(path.join(dir, "test"), "mine\n");
  aoc.writeExpect(dir, { 1: { answer: "4", sure: true }, 2: { answer: "11", sure: true } });
  eq(aoc.saveExamples(dir, md, names), []);
  eq(fs.readFileSync(path.join(dir, "test"), "utf8"), "mine\n");
  eq(aoc.readExpect(dir)[1].answer, "4");
  fs.rmSync(dir, { recursive: true, force: true });
});
