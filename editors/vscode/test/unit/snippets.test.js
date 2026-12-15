// Every snippet, expanded with its defaults, is a program that compiles.
"use strict";

const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const cp = require("child_process");

const snippets = JSON.parse(fs.readFileSync(path.join(__dirname, "../../snippets/weave.json"), "utf8"));
const weave = process.env.WEAVE || "weave";
const haveWeave = cp.spawnSync(weave, ["version"]).status === 0;

/** A snippet's text with every placeholder at its default. */
function expand(body) {
  let text = body.join("\n");
  const values = {};
  const refs = (s) => s.replace(/\$(\d+)/g, (_m, n) => (n in values ? values[n] : "$" + n));
  // Innermost first, so a default that names another placeholder resolves.
  for (let i = 0; i < 20; i++) {
    const next = text.replace(/\$\{(\d+):([^{}]*)\}/g, (_m, n, def) => {
      values[n] = refs(def);
      return values[n];
    });
    if (next === text) break;
    text = next;
  }
  text = text.replace(/\$\{(\d+)\}/g, (_m, n) => values[n] || "");
  return refs(text).replace(/\$\d+/g, "");
}

const indent = (s) => s.split("\n").map((l) => (l ? "  " + l : l)).join("\n");

// What each fragment needs around it to be a whole program.
const wrap = {
  fn: (s) => s + "\n\nname 1\n",
  sig: (s) => s + "\nname x is x\n\nname 1\n",
  clauses: (s) => s + "\n\nsteps 10\n",
  ward: (s) => "f h is\n" + indent(s) + "\n\nf (Held 1)\n",
  wardwhere: (s) => "f n is\n" + indent(s) + "\n\nf 5\n",
  glimpse: (s) => "f h is " + s + "\n\nf (Held 0) else \"other\"\n",
  weave: (s) => "f is\n" + indent(s) + "\n\nf\n",
  channel: (s) => "f is\n" + indent(s) + "\n\nf\n",
  type: (s) => s + "\n\n[Halt] through len\n",
  record: (s) => s + "\n\npos start\n",
  leap: (s) => "step x is x\nstart is 0\n\n" + s + "\n",
  remember: (s) => s + "\n\nways 5\n",
  numbers: (s) => s + "\n\nnums\n",
  earths: (s) => s + "\n\nnums\n",
  lines: (s) => s + "\n\nrows\n",
  blocks: (s) => s + "\n\ngroups\n",
  grid: (s) => s + "\n\nstart\n",
};

for (const [name, snip] of Object.entries(snippets)) {
  test(`snippet “${name}” compiles`, { skip: !haveWeave && "no weave compiler (set WEAVE)" }, () => {
    const src = (wrap[snip.prefix] || ((s) => s + "\n"))(expand(snip.body));
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "weave-snip-"));
    const file = path.join(dir, "s.weave");
    fs.writeFileSync(file, src);
    const res = cp.spawnSync(weave, ["check", file], { encoding: "utf8" });
    fs.rmSync(dir, { recursive: true, force: true });
    assert.strictEqual(res.status, 0, `${src}\n---\n${res.stdout}${res.stderr}`);
  });
}

module.exports = { expand };
