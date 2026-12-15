// The grammar, run through the same TextMate engine VS Code uses, on lines
// whose colouring is easy to get wrong.
"use strict";

const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const path = require("path");
const vsctm = require("vscode-textmate");
const oniguruma = require("vscode-oniguruma");

const root = path.join(__dirname, "../..");

async function registry() {
  const wasm = fs.readFileSync(path.join(root, "node_modules/vscode-oniguruma/release/onig.wasm")).buffer;
  await oniguruma.loadWASM(wasm);
  return new vsctm.Registry({
    onigLib: Promise.resolve({
      createOnigScanner: (p) => new oniguruma.OnigScanner(p),
      createOnigString: (s) => new oniguruma.OnigString(s),
    }),
    loadGrammar: async (scope) => {
      if (scope === "source.weave") {
        return vsctm.parseRawGrammar(fs.readFileSync(path.join(root, "syntaxes/weave.tmLanguage.json"), "utf8"), "weave.json");
      }
      return null;
    },
  });
}

let grammarP = null;
function grammar() {
  if (!grammarP) grammarP = registry().then((r) => r.loadGrammar("source.weave"));
  return grammarP;
}

/** Each token of a program as [text, its most specific scope]. */
async function tokens(src) {
  const g = await grammar();
  let state = vsctm.INITIAL;
  const out = [];
  for (const line of src.split("\n")) {
    const r = g.tokenizeLine(line, state);
    for (const t of r.tokens) {
      const text = line.slice(t.startIndex, t.endIndex);
      if (text.trim() === "") continue;
      out.push([text.trim(), t.scopes[t.scopes.length - 1]]);
    }
    state = r.ruleStack;
  }
  return out;
}

async function scopeOf(src, word, nth = 0) {
  const found = (await tokens(src)).filter(([t]) => t === word);
  assert.ok(found[nth], `no token ${word} (#${nth}) in ${JSON.stringify(await tokens(src))}`);
  return found[nth][1];
}

test("definitions, verbs and particles", async () => {
  const src = "climbs is depths through pairs through count (lt latter former)";
  assert.strictEqual(await scopeOf(src, "climbs"), "entity.name.function.weave");
  assert.strictEqual(await scopeOf(src, "is"), "keyword.operator.definition.weave");
  assert.strictEqual(await scopeOf(src, "through"), "keyword.operator.word.particle.weave");
  assert.strictEqual(await scopeOf(src, "pairs"), "support.function.builtin.weave");
  assert.strictEqual(await scopeOf(src, "latter"), "variable.language.hole.weave");
  assert.strictEqual(await scopeOf(src, "depths"), "source.weave");
});

test("an answer in column zero is not a definition", async () => {
  assert.strictEqual(await scopeOf("climbs through len", "climbs"), "source.weave");
});

test("a name that starts like a verb is not the verb", async () => {
  assert.strictEqual(await scopeOf("x is summit 1", "summit"), "source.weave");
  assert.strictEqual(await scopeOf("x is sums [1 2]", "sums"), "support.function.builtin.weave");
});

test("signatures, types and constructors", async () => {
  const sig = "steps :: Thread Earth -> Hold a";
  assert.strictEqual(await scopeOf(sig, "steps"), "entity.name.function.weave");
  assert.strictEqual(await scopeOf(sig, "Thread"), "support.type.builtin.weave");
  assert.strictEqual(await scopeOf(sig, "->"), "keyword.operator.arrow.weave");
  assert.strictEqual(await scopeOf(sig, "a"), "variable.other.type-parameter.weave");
  const decl = "Op is Add Earth | Jmp Earth";
  assert.strictEqual(await scopeOf(decl, "Op"), "entity.name.type.declaration.weave");
  assert.strictEqual(await scopeOf(decl, "Add"), "entity.name.type.weave");
  assert.strictEqual(await scopeOf("x is Held Light", "Held"), "support.constant.constructor.weave");
  assert.strictEqual(await scopeOf("x is Held Light", "Light"), "constant.language.boolean.weave");
  assert.strictEqual(await scopeOf("x is Source", "Source"), "variable.language.source.weave");
});

test("literals and comments", async () => {
  const src = 'x is [1_000 2.5 \'#\' "a # b\\n"]   # a comment';
  const toks = await tokens(src);
  const scope = (t) => (toks.find(([x]) => x === t) || [])[1];
  assert.strictEqual(scope("1_000"), "constant.numeric.weave");
  assert.strictEqual(scope("2.5"), "constant.numeric.weave");
  assert.strictEqual(scope("'#'"), "string.quoted.single.weave");
  assert.strictEqual(scope("\\n"), "constant.character.escape.weave");
  assert.strictEqual(scope("# a comment"), "comment.line.number-sign.weave");
  // The # inside the string is not a comment.
  assert.ok(!toks.some(([t, s]) => s.startsWith("comment") && t.includes("b")));
});

test("keywords, lambdas and local bindings", async () => {
  const src = "  weave n is line through earths through first else 0";
  assert.strictEqual(await scopeOf(src, "weave"), "keyword.control.weave");
  assert.strictEqual(await scopeOf(src, "n"), "entity.name.function.local.weave");
  assert.strictEqual(await scopeOf(src, "else"), "keyword.operator.word.particle.weave");
  assert.strictEqual(await scopeOf("  ward line through words", "ward"), "keyword.control.weave");
  assert.strictEqual(await scopeOf('    "add" gives Add n', "gives"), "keyword.operator.gives.weave");
  assert.strictEqual(await scopeOf("x is bend (y : add y 1) xs", ":"), "keyword.operator.gives.weave");
  assert.strictEqual(await scopeOf("x is xs | sum", "|"), "keyword.operator.weave");
});
