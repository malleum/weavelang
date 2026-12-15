// @ts-check
// Running the compiler, and reading what it prints.
"use strict";

const cp = require("child_process");
const os = require("os");
const path = require("path");

/** The compiler path with `~` expanded. */
function resolveWeave(configured) {
  let p = configured || "weave";
  if (p === "~" || p.startsWith("~/")) p = path.join(os.homedir(), p.slice(1));
  return p;
}

/**
 * Runs a command to completion and hands back what it printed.
 *
 * The child is started in a process group of its own, so stopping it stops
 * the program the compiler built and ran as well, not just the compiler.
 *
 * @param {string} cmd
 * @param {string[]} args
 * @param {{cwd?: string, stdin?: string|Buffer, timeoutMs?: number, env?: NodeJS.ProcessEnv, signal?: AbortSignal, maxBytes?: number}} opts
 * @returns {Promise<{code: number|null, signal: string|null, stdout: string, stderr: string, timedOut: boolean, cancelled: boolean, error?: Error, ms: number}>}
 */
function run(cmd, args, opts = {}) {
  return new Promise((resolve) => {
    const started = Date.now();
    let child;
    try {
      child = cp.spawn(cmd, args, {
        cwd: opts.cwd,
        env: { ...process.env, NO_COLOR: "1", ...(opts.env || {}) },
        detached: process.platform !== "win32",
        windowsHide: true,
      });
    } catch (error) {
      resolve({ code: null, signal: null, stdout: "", stderr: "", timedOut: false, cancelled: false, error, ms: 0 });
      return;
    }
    const max = opts.maxBytes || 32 << 20;
    const out = [];
    const err = [];
    let outBytes = 0;
    let errBytes = 0;
    let timedOut = false;
    let cancelled = false;
    let settled = false;
    const kill = () => {
      try {
        if (process.platform !== "win32" && child.pid) process.kill(-child.pid, "SIGKILL");
        else child.kill("SIGKILL");
      } catch {
        try {
          child.kill("SIGKILL");
        } catch {}
      }
    };
    child.stdout.on("data", (b) => {
      if (outBytes < max) out.push(b);
      outBytes += b.length;
    });
    child.stderr.on("data", (b) => {
      if (errBytes < max) err.push(b);
      errBytes += b.length;
    });
    let timer = null;
    if (opts.timeoutMs && opts.timeoutMs > 0) {
      timer = setTimeout(() => {
        timedOut = true;
        kill();
      }, opts.timeoutMs);
    }
    const onAbort = () => {
      cancelled = true;
      kill();
    };
    if (opts.signal) {
      if (opts.signal.aborted) onAbort();
      else opts.signal.addEventListener("abort", onAbort, { once: true });
    }
    const finish = (code, signal, error) => {
      if (settled) return;
      settled = true;
      if (timer) clearTimeout(timer);
      if (opts.signal) opts.signal.removeEventListener("abort", onAbort);
      resolve({
        code,
        signal,
        stdout: Buffer.concat(out).toString("utf8"),
        stderr: Buffer.concat(err).toString("utf8"),
        timedOut,
        cancelled,
        error,
        ms: Date.now() - started,
      });
    };
    child.on("error", (error) => finish(null, null, error));
    child.on("close", (code, signal) => finish(code, signal, undefined));
    child.stdin.on("error", () => {});
    if (opts.stdin !== undefined) child.stdin.end(opts.stdin);
    else child.stdin.end();
  });
}

/**
 * The records `weave trace` prints: `LINE<TAB>NAME<TAB>VALUE`. The output
 * expression has an empty name; a function's record holds its type.
 * @returns {{line: number, name: string, value: string}[]}
 */
function parseTrace(out) {
  const records = [];
  for (const line of out.split("\n")) {
    const m = /^(\d+)\t([^\t]*)\t(.*)$/.exec(line);
    if (m) records.push({ line: Number(m[1]), name: m[2], value: m[3] });
  }
  return records;
}

/**
 * The compiler's messages: `file:line:col: message`, optionally `warning: `
 * first, with a `hint:` line under one folded into it. Messages about some
 * other file are left out.
 * @returns {{line: number, col: number, message: string, warning: boolean}[]}
 */
function parseMessages(text, file) {
  const base = file ? path.basename(file) : null;
  const out = [];
  let last = null;
  for (const line of (text || "").split("\n")) {
    const m = /^(.*?):(\d+):(\d+): (.*)$/.exec(line);
    if (m && (!base || path.basename(m[1]) === base)) {
      let msg = m[4];
      let warning = false;
      const w = /^warning: (.*)$/.exec(msg);
      if (w) {
        warning = true;
        msg = w[1];
      }
      last = { line: Number(m[2]), col: Number(m[3]), message: msg, warning };
      out.push(last);
    } else if (m) {
      last = null;
    } else {
      const h = /^\s*hint: (.*)$/.exec(line);
      if (h && last) {
        last.message += "\nhint: " + h[1];
        last = null;
      }
    }
  }
  return out;
}

/**
 * The `@` records `weave trace -watch f` adds: `@LINE<TAB>CALL<TAB>NAME<TAB>VALUE`,
 * one per name per call, the result under the empty name and the total under
 * `calls` at call zero.
 */
function parseCalls(out) {
  const rows = new Map();
  const columns = [];
  const seen = new Set();
  let total = 0;
  for (const line of out.split("\n")) {
    const m = /^@-?\d+\t(\d+)\t([^\t]*)\t(.*)$/.exec(line);
    if (!m) continue;
    const call = Number(m[1]);
    let name = m[2];
    if (name === "calls" && call === 0) {
      total = Number(m[3]) || 0;
      continue;
    }
    if (name === "") name = "=";
    if (!seen.has(name)) {
      seen.add(name);
      columns.push(name);
    }
    if (!rows.has(call)) rows.set(call, {});
    rows.get(call)[name] = m[3];
  }
  // The result last, whatever order the names came in.
  const i = columns.indexOf("=");
  if (i >= 0) {
    columns.splice(i, 1);
    columns.push("=");
  }
  const calls = [...rows.keys()].sort((a, b) => a - b).map((n) => ({ call: n, values: rows.get(n) }));
  return { calls, columns, total };
}

/** The ```weave blocks of a Markdown file, each with the ```input before it. */
function markdownBlocks(text) {
  const lines = text.split("\n");
  const out = [];
  let input = null;
  let i = 0;
  while (i < lines.length) {
    const fence = /^\s*```\s*(\S*)\s*$/.exec(lines[i]);
    if (!fence) {
      i++;
      continue;
    }
    const lang = fence[1];
    let j = i + 1;
    while (j < lines.length && !/^\s*```\s*$/.test(lines[j])) j++;
    if (j >= lines.length) break;
    const body = lines.slice(i + 1, j).join("\n") + "\n";
    if (lang === "input") input = body;
    else if (lang === "weave") {
      out.push({ start: i + 1, src: body, input: input || "" });
      input = null;
    }
    i = j + 1;
  }
  return out;
}

module.exports = { resolveWeave, run, parseTrace, parseMessages, parseCalls, markdownBlocks };
