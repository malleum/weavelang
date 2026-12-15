// @ts-check
// Which file a program reads as `Source`.
//
// The real input is `./in`, or failing that the largest file beside the
// program that looks like an input. The sample is the first of the test input
// names that is there. Which of the two a folder is reading is remembered per
// folder, not per file, because part one and part two of a day are often two
// files reading one input.
"use strict";

const fs = require("fs");
const path = require("path");

function isFile(p) {
  try {
    return fs.statSync(p).isFile();
  } catch {
    return false;
  }
}

/** A glob of the simple kind input patterns use (`*.txt`, `input*`) as a RegExp. */
function globToRegExp(glob) {
  const body = glob.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, ".");
  return new RegExp("^" + body + "$");
}

/**
 * @typedef {{input: string, testInputs: string[], inputPatterns: string[], test2?: string}} InputSettings
 */

/** The sample beside a program, or null. */
function testInputFor(dir, s) {
  for (const name of s.testInputs) {
    const p = path.join(dir, name);
    if (isFile(p)) return p;
  }
  return null;
}

/** The real input beside a program, or null. */
function realInputFor(dir, s) {
  if (s.input && isFile(path.join(dir, s.input))) return path.join(dir, s.input);
  const sample = new Set(s.testInputs.map((n) => path.join(dir, n)));
  if (s.test2) sample.add(path.join(dir, s.test2));
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return null;
  }
  const files = entries.filter((e) => e.isFile()).map((e) => e.name);
  let best = null;
  let bestSize = -1;
  const consider = (name) => {
    const p = path.join(dir, name);
    if (sample.has(p)) return;
    let size;
    try {
      size = fs.statSync(p).size;
    } catch {
      return;
    }
    if (size > bestSize) {
      best = p;
      bestSize = size;
    }
  };
  for (const pattern of s.inputPatterns) {
    const re = globToRegExp(pattern);
    for (const name of files) if (re.test(name)) consider(name);
  }
  if (best) return best;
  // Nothing matched the usual names: anything that is not source, not
  // hidden, and not one of the files a puzzle keeps beside its program.
  const kept = new Set(["problem.md", "expect", "README.md"]);
  for (const name of files) {
    if (name.startsWith(".") || name.endsWith(".weave") || name.endsWith(".md") || kept.has(name)) continue;
    if (/\.(out|exe)$/.test(name)) continue;
    consider(name);
  }
  return best;
}

/** What each folder has been switched to: "test", or a file named outright. */
const chosen = new Map();

/** The file to feed a program in dir: the real input unless switched. */
function inputFor(dir, s) {
  const c = chosen.get(dir);
  if (c === "test") return testInputFor(dir, s) || realInputFor(dir, s);
  if (c && isFile(c)) return c;
  return realInputFor(dir, s);
}

/** A short name for what a folder is reading: "in", "test", a file name, or "no input". */
function inputKind(dir, s) {
  const p = inputFor(dir, s);
  if (!p) return "no input";
  return path.basename(p);
}

/** Whether a folder is reading its sample. */
function readingSample(dir, s) {
  const p = inputFor(dir, s);
  return p !== null && p === testInputFor(dir, s);
}

/** Swaps between the real input and the sample; returns what it reads now. */
function toggle(dir, s) {
  if (readingSample(dir, s) || (chosen.get(dir) && chosen.get(dir) !== "test")) chosen.delete(dir);
  else chosen.set(dir, "test");
  return inputKind(dir, s);
}

function choose(dir, file) {
  if (file) chosen.set(dir, file);
  else chosen.delete(dir);
}

/** The text of the input a program in dir reads, or "". */
function sourceFor(dir, s) {
  const p = inputFor(dir, s);
  if (!p) return "";
  try {
    return fs.readFileSync(p, "utf8");
  } catch {
    return "";
  }
}

module.exports = { testInputFor, realInputFor, inputFor, inputKind, readingSample, toggle, choose, sourceFor, globToRegExp };
