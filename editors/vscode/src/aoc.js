// @ts-check
// Advent of Code, the parts that are facts rather than editor: which puzzle a
// path is, what a problem page says, what the site answered, and what the
// answers already sent rule out.
//
// Nothing here touches VS Code or the network, so all of it is tested on its
// own (test/unit/aoc.test.js). It is a port of weave.nvim's lua/weave/aoc.lua,
// and reads and writes the same files — `in`, `test`, `test2`, `expect`,
// `problem.md` and the day's `.aoc` — so a day started in one editor carries
// on in the other.
"use strict";

const fs = require("fs");
const path = require("path");

// ------------------------------------------------------------------- puzzle

/**
 * Which puzzle a file belongs to, from a year and a day among the folders
 * above it: `.../2017/5/w.weave`, `.../2017/day05/x.weave`. The nearest day
 * wins, and the nearest year above it.
 * @param {string} file
 * @returns {{year: number, day: number, dir: string} | null}
 */
function puzzleOf(file) {
  if (!file) return null;
  const dir = path.dirname(file);
  const parts = dir.split(/[\\/]+/);
  let day = null;
  let year = null;
  for (let i = parts.length - 1; i >= 0; i--) {
    const part = parts[i];
    if (day === null) {
      const m = /^(?:d?a?y?[-_]?)(\d\d?)$/.exec(part);
      if (m) {
        const d = Number(m[1]);
        if (d >= 1 && d <= 25) day = d;
      }
    }
    if (day !== null && year === null) {
      const m = /^(\d{4})$/.exec(part);
      if (m) {
        const y = Number(m[1]);
        if (y >= 2015 && y <= 2100) year = y;
      }
    }
  }
  if (day === null || year === null) return null;
  return { year, day, dir };
}

/** How many puzzles a year has: twenty-five, and twelve from 2025. */
function daysIn(year) {
  return year >= 2025 ? 12 : 25;
}

/** The instant a puzzle opens, in seconds: midnight in New York, UTC-5. */
function unlockAt(year, day) {
  return Date.UTC(year, 11, day, 5, 0, 0) / 1000;
}

/** Seconds until a puzzle opens, or 0. */
function lockedFor(p, now = Date.now() / 1000) {
  return Math.max(0, Math.ceil(unlockAt(p.year, p.day) - now));
}

/** The puzzle out now, or about to be; null outside the season. */
function today(now = Date.now() / 1000) {
  const t = new Date((now - 5 * 3600) * 1000);
  const y = t.getUTCFullYear();
  const m = t.getUTCMonth() + 1;
  const d = t.getUTCDate();
  if (m === 12 && d <= daysIn(y)) return { year: y, day: d };
  if (m === 11 && d === 30) return { year: y, day: 1 };
  return null;
}

/**
 * Which day `Open a Day` means: `next`, `prev`, `5`, `5 2019`, or nothing
 * for today's in December and the day after this one otherwise.
 * @returns {{year: number, day: number} | {error: string}}
 */
function whichDay(args, from, now = Date.now() / 1000) {
  const here = from ? puzzleOf(from) : null;
  const words = (args || "").trim().split(/\s+/).filter(Boolean);
  const t = new Date((now - 5 * 3600) * 1000);
  const defaultYear = here ? here.year : t.getUTCMonth() === 11 ? t.getUTCFullYear() : t.getUTCFullYear() - 1;
  const step = (by) => {
    if (!here) return { error: "this file is not in a puzzle's folder, so there is no day to go on from" };
    const d = here.day + by;
    if (d < 1 || d > daysIn(here.year)) return { error: `${here.year} has no day ${d}` };
    return { year: here.year, day: d };
  };
  if (words.length === 0) {
    const td = today(now);
    if (td && !(here && here.year === td.year && here.day === td.day)) return td;
    return step(1);
  }
  if (words[0] === "next" || words[0] === "+") return step(1);
  if (words[0] === "prev" || words[0] === "-") return step(-1);
  let day = Number(words[0]);
  let year = words[1] !== undefined && !Number.isNaN(Number(words[1])) ? Number(words[1]) : defaultYear;
  if (!Number.isInteger(day)) return { error: "say a day, `next` or `prev`" };
  if (day > 2000 && words[1]) {
    year = day;
    day = Number(words[1]);
  }
  if (!Number.isInteger(day) || day < 1 || day > daysIn(year)) return { error: `${year} has no day ${words[1] && day > 2000 ? words[1] : day}` };
  return { year, day };
}

/** Where a day's program goes under a root, by the layout setting. */
function dayPath(root, layout, fileName, year, day) {
  const rel = layout
    .replace(/\{year\}/g, String(year))
    .replace(/\{day2\}/g, String(day).padStart(2, "0"))
    .replace(/\{day\}/g, String(day));
  const dir = path.join(root, rel);
  return { dir, file: path.join(dir, fileName) };
}

/** The program a new day starts with. */
function template(lines, year, day) {
  return lines.map((l) => l.replace(/\{year\}/g, String(year)).replace(/\{day\}/g, String(day))).join("\n") + "\n";
}

/** A number of seconds, the way a person reads one. */
function clock(secs) {
  secs = Math.floor(secs);
  if (secs <= 0) return "now";
  if (secs < 60) return `${secs}s`;
  if (secs < 3600) return `${Math.floor(secs / 60)}m ${secs % 60}s`;
  if (secs < 86400) return `${Math.floor(secs / 3600)}h ${Math.floor((secs % 3600) / 60)}m`;
  return `${Math.floor(secs / 86400)}d ${Math.floor((secs % 86400) / 3600)}h`;
}

// ------------------------------------------------------------------ problem

const entities = {
  "&gt;": ">", "&lt;": "<", "&amp;": "&", "&quot;": '"', "&apos;": "'", "&#39;": "'",
  "&hellip;": "…", "&mdash;": "—", "&ndash;": "–", "&nbsp;": " ", "&eacute;": "é",
};

function unescape(s) {
  return s.replace(/&[#\w]+;/g, (e) => {
    if (entities[e]) return entities[e];
    const m = /^&#(x?)([0-9a-f]+);$/i.exec(e);
    if (m) return String.fromCodePoint(parseInt(m[2], m[1] ? 16 : 10));
    return e;
  });
}

/**
 * The problem page as Markdown: each part's article, and the "Your puzzle
 * answer was" line after a part already solved, which is how a later save
 * knows which answers are right.
 */
function toMarkdown(html, p) {
  const parts = [];
  const re = /<article[\s\S]*?<\/article>/g;
  let m;
  while ((m = re.exec(html))) {
    parts.push(m[0]);
    const after = html.slice(re.lastIndex);
    const upto = after.indexOf("<article");
    const between = upto >= 0 ? after.slice(0, upto) : after;
    const known = /Your puzzle answer was\s*<code>([\s\S]*?)<\/code>/.exec(between);
    if (known) parts.push(`<p>Your puzzle answer was <code>${known[1]}</code>.</p>`);
  }
  let body = parts.join("\n") || html;

  // A block of sample input is taken out whole before anything else touches
  // it, so an <em> inside one does not turn into asterisks in what is meant
  // to be pasted as input.
  const blocks = [];
  const keep = (_all, inner) => {
    inner = unescape(inner.replace(/<[^>]+>/g, "")).replace(/^\n+/, "").replace(/\n+$/, "");
    blocks.push(inner);
    return `\n\u0001${blocks.length - 1}\u0001\n`;
  };
  body = body.replace(/<pre[^>]*>\s*<code[^>]*>([\s\S]*?)<\/code>\s*<\/pre>/g, keep);
  body = body.replace(/<pre[^>]*>([\s\S]*?)<\/pre>/g, keep);

  body = body.replace(/<h2[^>]*>([\s\S]*?)<\/h2>/g, "\n## $1\n");
  body = body.replace(/<em[^>]*class="star"[^>]*>([\s\S]*?)<\/em>/g, "**$1**");
  body = body.replace(/<code><em>([\s\S]*?)<\/em><\/code>/g, "**`$1`**");
  body = body.replace(/<em><code>([\s\S]*?)<\/code><\/em>/g, "**`$1`**");
  body = body.replace(/<code>([\s\S]*?)<\/code>/g, "`$1`");
  body = body.replace(/<em>([\s\S]*?)<\/em>/g, "**$1**");
  body = body.replace(/<li>([\s\S]*?)<\/li>/g, "\n- $1");
  body = body.replace(/<p>/g, "\n\n");
  body = body.replace(/<span[^>]*>/g, "");
  body = body.replace(/<a[^>]*>([\s\S]*?)<\/a>/g, "$1");
  body = body.replace(/<[^>]+>/g, "");
  body = unescape(body);
  body = body.replace(/\n\u0001(\d+)\u0001\n/g, (_all, i) => "\n```\n" + blocks[Number(i)] + "\n```\n");
  body = body.replace(/\n\n\n+/g, "\n\n");
  return `# Advent of Code ${p.year}, day ${p.day}\n\n${body.trim()}\n\n---\n\nhttps://adventofcode.com/${p.year}/day/${p.day}\n`;
}

/** The fenced blocks in some Markdown, each with where it starts and ends. */
function fenced(md) {
  const out = [];
  const re = /\n```\n([\s\S]*?)\n```/g;
  let m;
  while ((m = re.exec(md))) {
    let text = m[1];
    if (text.startsWith("`") && text.endsWith("`")) text = text.slice(1, -1).replace(/\n$/, "");
    out.push({ at: m.index, stop: m.index + m[0].length, text });
  }
  return out;
}

/** Whether the paragraph ending some text hands over a sample input. */
function introducesInput(before) {
  const m = /([^\n]+)\n*$/.exec(before);
  if (!m) return false;
  const low = m[1].toLowerCase();
  if (!low.includes("example") || low.includes("above") || low.includes("earlier")) return false;
  for (const says of ["following", "these", "here is", "example input"]) {
    if (low.includes(says)) return true;
  }
  return /^\s*for example[,:]?\s*$/.test(low);
}

/**
 * The answer a part's text gives for its example: the last bold code span
 * before the question, or — in an older year that sets none in bold — the
 * first one-word code span of the last paragraph that has any.
 * @returns {[string|null, boolean]} the answer, and whether the site set it in bold
 */
function answerIn(text) {
  const cut = /\n[^\n]*\?[^\n]*\s*$/.exec(text);
  if (cut) text = text.slice(0, cut.index + 1);
  let bold = null;
  const re = /`([^`\n]+)`/g;
  let m;
  while ((m = re.exec(text))) {
    const s = m.index;
    const e = s + m[0].length;
    if (text.slice(s - 2, s) === "**" && text.slice(e, e + 2) === "**") {
      bold = m[1];
    } else {
      const inner = /\*\*([^*]+)\*\*\s*$/.exec(m[1]);
      if (inner) bold = inner[1];
    }
  }
  if (bold !== null) return [bold.trim(), true];
  let found = null;
  for (const para of (text + "\n\n").split(/\n\n/)) {
    const spans = para.match(/`([^`\n]+)`/g) || [];
    for (const span of spans) {
      let a = span.slice(1, -1).replace(/\*\*/g, "").trim();
      const sum = /=\s*([^\s=]+)$/.exec(a);
      if (sum) a = sum[1];
      if (!/\s/.test(a)) {
        found = a;
        break;
      }
    }
  }
  return [found, false];
}

/** The worked example of each part: its sample input and the answer the text gives. */
function examples(md) {
  md = "\n" + md.replace(/\nYour puzzle answer was `[^`\n]*`\.?/g, "");
  const two = md.search(/\n## --- Part Two ---/);
  const texts = [two >= 0 ? md.slice(0, two + 1) : md, two >= 0 ? md.slice(two) : null];
  const parts = [];
  texts.forEach((text, i) => {
    if (text === null) return;
    let input = null;
    let after = null;
    for (const b of fenced(text)) {
      if (introducesInput(text.slice(0, b.at + 1))) {
        input = b.text;
        after = b.stop;
        break;
      }
    }
    let answer = null;
    let sure = false;
    if (input !== null || (i === 1 && parts[0] && parts[0].input !== null)) {
      [answer, sure] = answerIn(after !== null ? text.slice(after) : text);
    }
    parts.push({ input, answer, sure });
  });
  return parts;
}

/** The answers the examples give, from `expect`: `1: 142` sure, `1?: 142` a guess. */
function readExpect(dir, name = "expect") {
  const out = {};
  let text;
  try {
    text = fs.readFileSync(path.join(dir, name), "utf8");
  } catch {
    return out;
  }
  for (const line of text.split("\n")) {
    const m = /^\s*(\d)\s*(\??)\s*:\s*(.*?)\s*$/.exec(line);
    if (m && m[3] !== "") out[Number(m[1])] = { answer: m[3], sure: m[2] === "" };
  }
  return out;
}

/** Writes the answers back; reports whether the file changed. */
function writeExpect(dir, want, name = "expect") {
  const lines = [];
  for (const part of [1, 2]) {
    if (want[part]) lines.push(`${part}${want[part].sure ? "" : "?"}: ${want[part].answer}`);
  }
  const text = lines.join("\n") + "\n";
  const file = path.join(dir, name);
  let old = null;
  try {
    old = fs.readFileSync(file, "utf8");
  } catch {}
  if (old === text) return false;
  fs.writeFileSync(file, text);
  return true;
}

/**
 * Saves what `examples` found beside the program: part one's sample as the
 * first test input name, part two's as `test2` when it has its own, and the
 * answers as `expect`. A sample already there is yours and is never touched.
 * @returns {string[]} the files written
 */
function saveExamples(dir, md, names) {
  const ex = examples(md);
  const wrote = [];
  const test = names.testInputs[0] || "test";
  const hasTest = names.testInputs.some((n) => fs.existsSync(path.join(dir, n)));
  if (ex[0] && ex[0].input !== null && !hasTest) {
    fs.writeFileSync(path.join(dir, test), ex[0].input + "\n");
    wrote.push(test);
  }
  if (ex[1] && ex[1].input !== null && (!ex[0] || ex[1].input !== ex[0].input) && !fs.existsSync(path.join(dir, names.test2))) {
    fs.writeFileSync(path.join(dir, names.test2), ex[1].input + "\n");
    wrote.push(names.test2);
  }
  const have = readExpect(dir, names.expect);
  const want = {};
  for (const part of [1, 2]) {
    const e = ex[part - 1];
    const fresh = e && e.answer ? { answer: e.answer, sure: e.sure } : null;
    const old = have[part];
    want[part] = old && (old.sure || !(fresh && fresh.sure)) ? old : fresh;
  }
  if ((want[1] || want[2]) && writeExpect(dir, want, names.expect)) wrote.push(names.expect);
  return wrote;
}

// ------------------------------------------------------------------ answers

/**
 * The bare chains in a program — its answers — as the lines each spans, 1-based.
 * A definition has an `is` or a `::` at the top level; anything else starting
 * in column zero is an answer. The first is part one and the second part two.
 */
function chains(lines) {
  const out = [];
  let cur = null;
  lines.forEach((line, idx) => {
    const i = idx + 1;
    if (line !== "" && !/^\s/.test(line)) {
      cur = null;
      if (!/^#/.test(line) && !/(^|[^\w])is([^\w]|$)/.test(line) && !line.includes("::") && !/^[A-Za-z_]\w*.*?\s=\s/.test(line)) {
        cur = { first: i, last: i };
        out.push(cur);
      }
    } else if (cur && /^\s+\S/.test(line) && !/^\s*#/.test(line)) {
      cur.last = i;
    }
  });
  return out;
}

/** Which part a line is in: the number of answers that start at or above it. */
function partAt(lines, line) {
  return Math.min(Math.max(chains(lines.slice(0, line)).length, 1), 2);
}

/** A program's output as answers: one per bare chain, blank lines dropped. */
function answersIn(stdout) {
  return (stdout || "").split("\n").map((l) => l.trim()).filter((l) => l !== "");
}

// ------------------------------------------------------------------ verdicts

/** What the site said, and how long to wait before the next answer. */
function verdict(body) {
  const text = body.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ");
  let wait = 60;
  const mins = /wait (\d+) minute/.exec(text) || /have (\d+)m/.exec(text);
  if (mins) wait = Number(mins[1]) * 60;
  else if (/wait one minute/.test(text) || /have 1m/.test(text)) wait = 60;
  const secs = /(\d+)s left to wait/.exec(text);
  if (secs) wait = Number(secs[1]);
  if (/That's the right answer/.test(text)) return { verdict: "right", wait: 0 };
  if (/answer is too high/.test(text)) return { verdict: "too high", wait };
  if (/answer is too low/.test(text)) return { verdict: "too low", wait };
  if (/That's not the right answer/.test(text)) return { verdict: "wrong", wait };
  if (/You gave an answer too recently/.test(text)) return { verdict: "too soon", wait };
  if (/Did you already complete it/.test(text)) return { verdict: "already answered", wait: 0 };
  return { verdict: "unclear — read the reply", wait };
}

function readMeta(dir) {
  try {
    const meta = JSON.parse(fs.readFileSync(path.join(dir, ".aoc"), "utf8"));
    return meta && typeof meta === "object" && !Array.isArray(meta) ? meta : {};
  } catch {
    return {};
  }
}

/** Every answer sent for this puzzle, oldest first. */
function history(dir) {
  const out = [];
  const seen = new Set();
  const add = (at, part, answer, v) => {
    at = Number(at);
    part = Number(part);
    if (!Number.isFinite(at) || !Number.isFinite(part)) return;
    const key = [at, part, answer, v].join("\t");
    if (seen.has(key)) return;
    seen.add(key);
    out.push({ at, part, answer: String(answer), verdict: v || "" });
  };
  for (const e of readMeta(dir).answers || []) add(e.at, e.part, e.answer, e.verdict);
  try {
    for (const line of fs.readFileSync(path.join(dir, ".aoc-answers"), "utf8").split("\n")) {
      const m = /^(\d+)\t(\d+)\t([^\t]*)\t(.*)$/.exec(line);
      if (m) add(m[1], m[2], m[3], m[4]);
    }
  } catch {}
  out.sort((a, b) => a.at - b.at);
  return out;
}

/** Seconds until another answer may be sent, and what the site said last. */
function cooldownLeft(dir, now = Date.now() / 1000) {
  let at;
  let wait;
  let note = "";
  try {
    const legacy = /^(\d+)\s+(\d+)\s*(.*)$/.exec(fs.readFileSync(path.join(dir, ".aoc-submitted"), "utf8"));
    if (legacy) [at, wait, note] = [Number(legacy[1]), Number(legacy[2]), legacy[3]];
  } catch {
    const w = readMeta(dir).wait;
    if (w && typeof w === "object") [at, wait, note] = [Number(w.at), Number(w.secs), w.verdict || ""];
  }
  if (!Number.isFinite(at) || !Number.isFinite(wait)) return { left: 0, note: "" };
  return { left: Math.max(0, Math.ceil(at + wait - now)), note: String(note).trim() };
}

/**
 * Records a submission in the day's `.aoc`, keeping every other member as it
 * was: the file is shared with other tools.
 */
function rememberSubmission(dir, wait, note, part, answer, now = Math.floor(Date.now() / 1000)) {
  const meta = readMeta(dir);
  const answers = history(dir).map((e) => ({ at: e.at, part: e.part, answer: e.answer, verdict: e.verdict }));
  answers.push({ at: now, part: part || 0, answer: String(answer || "").replace(/[\t\n]/g, " "), verdict: note });
  meta.answers = answers;
  meta.wait = { at: now, secs: wait, verdict: note };
  const file = path.join(dir, ".aoc");
  fs.writeFileSync(file + ".tmp", JSON.stringify(meta, null, 2) + "\n");
  fs.renameSync(file + ".tmp", file);
  for (const old of [".aoc-submitted", ".aoc-answers"]) {
    try {
      fs.unlinkSync(path.join(dir, old));
    } catch {}
  }
}

/** The bounds the answers sent so far put on a part. */
function bracket(entries, part) {
  let low = null;
  let high = null;
  for (const e of entries) {
    if (e.part !== part || !/^-?\d+$/.test(e.answer)) continue;
    const n = Number(e.answer);
    if (e.verdict === "too low" && (low === null || n > low)) low = n;
    else if (e.verdict === "too high" && (high === null || n < high)) high = n;
  }
  return { low, high };
}

const judged = (v) => v === "wrong" || v === "too high" || v === "too low" || v === "right";

/** Why the answers already sent rule this one out, or null. */
function knownFalse(entries, part, answer) {
  for (const e of entries) {
    if (e.part === part && e.answer === answer && judged(e.verdict)) return `already sent, and it was ${e.verdict}`;
  }
  if (!/^-?\d+$/.test(answer)) return null;
  const n = Number(answer);
  const { low, high } = bracket(entries, part);
  if (low !== null && n <= low) return `${n} is not above ${low}, which came back too low`;
  if (high !== null && n >= high) return `${n} is not below ${high}, which came back too high`;
  return null;
}

/** When another answer may go, and every answer sent with the site's verdict. */
function report(dir, now) {
  const { left, note } = cooldownLeft(dir, now);
  const lines = [left === 0 ? "you may answer now" : `${clock(left)} to wait`];
  if (note) lines[0] += " — last: " + note;
  const entries = history(dir);
  for (const part of [1, 2]) {
    const seen = new Set();
    const tried = [];
    for (const e of entries) {
      if (e.part === part && !seen.has(e.answer)) {
        seen.add(e.answer);
        tried.push(`${e.answer} (${e.verdict})`);
      }
    }
    if (tried.length) {
      lines.push(`part ${part}: ${tried.join(", ")}`);
      const { low, high } = bracket(entries, part);
      if (low !== null && high !== null) lines.push(`  between ${low} and ${high}`);
      else if (low !== null) lines.push(`  above ${low}`);
      else if (high !== null) lines.push(`  below ${high}`);
    }
  }
  return lines;
}

/** What the site has said is right for each part. */
function accepted(dir, problemName = "problem.md") {
  const out = {};
  try {
    const md = fs.readFileSync(path.join(dir, problemName), "utf8");
    let part = 0;
    for (const m of md.matchAll(/\nYour puzzle answer was `([^`\n]*)`/g)) out[++part] = m[1];
  } catch {}
  for (const e of history(dir)) {
    if (e.verdict === "right" && (e.part === 1 || e.part === 2)) out[e.part] = e.answer;
  }
  return out;
}

/** How many parts are solved. */
function stars(dir, problemName) {
  const done = new Set(Object.keys(accepted(dir, problemName)).map(Number));
  for (const e of history(dir)) {
    if (e.verdict === "already answered" && (e.part === 1 || e.part === 2)) done.add(e.part);
  }
  return done.size;
}

/** The selected text or block cleaned into an answer word. */
function answerWord(word) {
  return word.replace(/[*`]/g, "").replace(/[.,;:!?)]+$/, "").replace(/^\(+/, "");
}

module.exports = {
  puzzleOf, daysIn, unlockAt, lockedFor, today, whichDay, dayPath, template, clock,
  toMarkdown, fenced, introducesInput, answerIn, examples, readExpect, writeExpect, saveExamples,
  chains, partAt, answersIn, verdict, history, cooldownLeft, rememberSubmission, bracket,
  knownFalse, report, accepted, stars, answerWord,
};
