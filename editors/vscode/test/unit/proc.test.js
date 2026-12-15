// Reading what the compiler prints, and choosing the input.
"use strict";

const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const proc = require("../../src/proc");
const inputs = require("../../src/inputs");

const eq = assert.deepStrictEqual;

test("trace records", () => {
  eq(proc.parseTrace("1\tfact\tEarth -> Earth\n6\tx\t120\n8\t\t120\nnoise\n4\tslow\t⧖\n"), [
    { line: 1, name: "fact", value: "Earth -> Earth" },
    { line: 6, name: "x", value: "120" },
    { line: 8, name: "", value: "120" },
    { line: 4, name: "slow", value: "⧖" },
  ]);
  // A value may hold tabs' worth of text after the second tab.
  eq(proc.parseTrace("3\tt\ta\tb\n"), [{ line: 3, name: "t", value: "a\tb" }]);
});

test("watched calls", () => {
  const out = "1\tfact\tEarth -> Earth\n@2\t1\tn\t5\n@3\t1\tm\t4\n@2\t2\tn\t4\n@1\t2\t\t1\n@1\t1\t\t120\n6\tx\t120\n@0\t0\tcalls\t2\n";
  const got = proc.parseCalls(out);
  eq(got.total, 2);
  eq(got.columns, ["n", "m", "="]);
  eq(got.calls, [
    { call: 1, values: { n: "5", m: "4", "=": "120" } },
    { call: 2, values: { n: "4", "=": "1" } },
  ]);
});

test("compiler messages", () => {
  const text = "/tmp/x/w.weave:3:5: cannot find `foo`\n  hint: did you mean `for`?\n/tmp/x/other.weave:1:1: elsewhere\nw.weave:9:1: warning: `first` hides the verb of the same name\n";
  eq(proc.parseMessages(text, "/home/me/w.weave"), [
    { line: 3, col: 5, message: "cannot find `foo`\nhint: did you mean `for`?", warning: false },
    { line: 9, col: 1, message: "`first` hides the verb of the same name", warning: true },
  ]);
});

test("Markdown blocks, with the input before each", () => {
  const md = "# x\n\n```input\n1\n2\n```\n\n```weave\nSource\n```\n\n```\n3\n```\n\n```weave\n1\n```\n";
  eq(proc.markdownBlocks(md), [
    { start: 8, src: "Source\n", input: "1\n2\n" },
    { start: 16, src: "1\n", input: "" },
  ]);
});

test("running a command, and stopping one", async () => {
  const res = await proc.run(process.execPath, ["-e", "process.stdin.pipe(process.stdout)"], { stdin: "hello" });
  eq([res.code, res.stdout], [0, "hello"]);
  const slow = await proc.run(process.execPath, ["-e", "setTimeout(() => {}, 10000)"], { timeoutMs: 200 });
  eq(slow.timedOut, true);
  const ac = new AbortController();
  setTimeout(() => ac.abort(), 100);
  const stopped = await proc.run(process.execPath, ["-e", "setTimeout(() => {}, 10000)"], { signal: ac.signal });
  eq(stopped.cancelled, true);
  const missing = await proc.run("/no/such/weave", ["version"], {});
  assert.ok(missing.error);
});

test("choosing the input", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "weave-in-"));
  const s = { input: "in", testInputs: ["test", "test.txt"], inputPatterns: ["*.txt", "*.in", "input*"], test2: "test2" };
  eq(inputs.inputFor(dir, s), null);
  eq(inputs.inputKind(dir, s), "no input");
  // Without `in`, the largest file that looks like an input, never the sample.
  fs.writeFileSync(path.join(dir, "test.txt"), "1\n".repeat(50));
  fs.writeFileSync(path.join(dir, "small.txt"), "1\n");
  fs.writeFileSync(path.join(dir, "big.txt"), "1\n".repeat(10));
  fs.writeFileSync(path.join(dir, "problem.md"), "x".repeat(1000));
  eq(inputs.realInputFor(dir, s), path.join(dir, "big.txt"));
  fs.writeFileSync(path.join(dir, "in"), "42\n");
  eq(inputs.inputKind(dir, s), "in");
  eq(inputs.toggle(dir, s), "test.txt");
  eq(inputs.readingSample(dir, s), true);
  eq(inputs.sourceFor(dir, s), "1\n".repeat(50));
  eq(inputs.toggle(dir, s), "in");
  inputs.choose(dir, path.join(dir, "small.txt"));
  eq(inputs.inputKind(dir, s), "small.txt");
  eq(inputs.toggle(dir, s), "in");
  // Nothing matching the patterns: anything that is not source or notes.
  const bare = fs.mkdtempSync(path.join(os.tmpdir(), "weave-in-"));
  fs.writeFileSync(path.join(bare, "w.weave"), "x".repeat(500));
  fs.writeFileSync(path.join(bare, "problem.md"), "x".repeat(500));
  fs.writeFileSync(path.join(bare, "data"), "1\n");
  eq(inputs.realInputFor(bare, s), path.join(bare, "data"));
  fs.rmSync(dir, { recursive: true, force: true });
  fs.rmSync(bare, { recursive: true, force: true });
});
