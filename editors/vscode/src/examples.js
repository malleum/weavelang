// @ts-check
// Running a program on the worked examples a problem gives, and saying how
// each part came out.
"use strict";

const fs = require("fs");
const os = require("os");
const path = require("path");
const aoc = require("./aoc");
const proc = require("./proc");
const inputs = require("./inputs");

/** The sample a part is checked on: part two's own when it has one. */
function exampleInputFor(dir, part, s) {
  if (part === 2) {
    const own = path.join(dir, s.test2 || "test2");
    if (fs.existsSync(own)) return own;
  }
  return inputs.testInputFor(dir, s);
}

/** One line saying why a run did not finish. */
function whyFailed(res, limitMs) {
  if (res.timedOut) return `still running after ${aoc.clock(Math.floor(limitMs / 1000))}`;
  if (res.error) return res.error.message;
  const first = (res.stderr || "").trim().split("\n")[0];
  if (!first) return "the program did not run";
  return first.replace(/^[^:]*[\\/]([^\\/:]+:\d+:\d+:)/, "$1");
}

/**
 * Compiles the program once and runs it on each part's example.
 * @returns {Promise<Record<number, {got?: string, err?: string, compile?: boolean}>>}
 */
async function runExamples(weave, file, parts, s, timeoutMs, signal, programDir) {
  const results = {};
  if (parts.length === 0) return results;
  // The file compiled may be a copy of what is on screen, kept elsewhere; the
  // examples are beside the program itself.
  const dir = programDir || path.dirname(file);
  const exe = path.join(os.tmpdir(), `weave-ex-${process.pid}-${Date.now()}${process.platform === "win32" ? ".exe" : ""}`);
  const built = await proc.run(weave, ["build", "-o", exe, file], { cwd: dir, timeoutMs: timeoutMs * 4, signal });
  if (built.cancelled) return results;
  if (built.code !== 0) {
    const why = whyFailed(built, timeoutMs * 4);
    for (const part of parts) results[part] = { err: why, compile: true };
    return results;
  }
  try {
    const byInput = new Map();
    for (const part of parts) {
      const input = exampleInputFor(dir, part, s);
      if (!byInput.has(input)) byInput.set(input, []);
      byInput.get(input).push(part);
    }
    await Promise.all(
      [...byInput.entries()].map(async ([input, ps]) => {
        const stdin = fs.readFileSync(input);
        const res = await proc.run(exe, [], { cwd: dir, stdin, timeoutMs, signal });
        const out = res.code === 0 ? aoc.answersIn(res.stdout) : null;
        for (const part of ps) results[part] = out ? { got: out[part - 1] } : { err: whyFailed(res, timeoutMs) };
      }),
    );
  } finally {
    try {
      fs.unlinkSync(exe);
    } catch {}
  }
  return results;
}

/** How one part came out on its example. */
function verdictLine(part, got, want) {
  const guessed = want.sure ? "" : " (read from the text, so it may be wrong: see ./expect)";
  if (got === undefined || got === null) return { line: `part ${part}: printed nothing, the example says ${want.answer}${guessed}`, ok: false };
  if (got === want.answer) return { line: `part ${part}: ${got} ✓`, ok: true };
  return { line: `part ${part}: ${got}, the example says ${want.answer} ✗${guessed}`, ok: false };
}

/**
 * Runs the program on the examples and compares with `expect`.
 * @returns {Promise<{ok: boolean, lines: string[], checked: number}>}
 */
async function check(weave, file, only, s, timeoutMs) {
  const dir = path.dirname(file);
  const expect = aoc.readExpect(dir, s.expect);
  const parts = [1, 2].filter((p) => expect[p] && (!only || only === p) && exampleInputFor(dir, p, s));
  if (parts.length === 0) return { ok: true, lines: [], checked: 0 };
  const results = await runExamples(weave, file, parts, s, timeoutMs);
  const lines = [];
  let ok = true;
  for (const part of parts) {
    const r = results[part] || { err: "did not run" };
    if (r.err) {
      lines.push(`part ${part}: ${r.err}`);
      ok = false;
    } else {
      const v = verdictLine(part, r.got, expect[part]);
      lines.push(v.line);
      ok = ok && v.ok;
    }
  }
  return { ok, lines, checked: parts.length };
}

module.exports = { exampleInputFor, runExamples, verdictLine, check, whyFailed };
