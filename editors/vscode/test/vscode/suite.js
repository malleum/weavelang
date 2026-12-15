// What a person would see, checked through VS Code's own API: the language
// server's answers, the values beside each line, the example checks, and the
// commands that run things.
"use strict";

const assert = require("assert");
const path = require("path");
const fs = require("fs");
const vscode = require("vscode");

const ws = process.env.WEAVE_TEST_WS;

async function until(what, fn, ms = 30000) {
  const end = Date.now() + ms;
  let last;
  while (Date.now() < end) {
    try {
      last = await fn();
      if (last) return last;
    } catch (e) {
      last = e;
    }
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new Error(`timed out waiting for ${what}: ${last instanceof Error ? last.message : JSON.stringify(last)}`);
}

const checks = [];
const check = (name, fn) => checks.push({ name, fn });

let api;
const program = () => vscode.Uri.file(path.join(ws, "2024", "1", "w.weave"));

check("the extension activates on a .weave file", async () => {
  const doc = await vscode.workspace.openTextDocument(program());
  await vscode.window.showTextDocument(doc);
  assert.strictEqual(doc.languageId, "weave");
  const ext = vscode.extensions.getExtension("weave-local.weave");
  api = await ext.activate();
  assert.ok(api && api.tracer);
});

check("errors arrive from the language server", async () => {
  const uri = vscode.Uri.file(path.join(ws, "broken.weave"));
  await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(uri));
  const diags = await until("diagnostics", () => {
    const d = vscode.languages.getDiagnostics(uri);
    return d.length ? d : null;
  });
  assert.ok(diags.some((d) => /nosuchverb/.test(d.message)), diags.map((d) => d.message).join("\n"));
  await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(program()));
});

check("hover explains a built-in verb", async () => {
  const hovers = await until("hover", async () => {
    const h = await vscode.commands.executeCommand("vscode.executeHoverProvider", program(), new vscode.Position(2, 25));
    return h && h.length ? h : null;
  });
  const text = hovers.map((h) => h.contents.map((c) => (typeof c === "string" ? c : c.value)).join("\n")).join("\n");
  assert.ok(/pairs/.test(text), text);
});

check("go to definition and find references", async () => {
  const defs = await vscode.commands.executeCommand("vscode.executeDefinitionProvider", program(), new vscode.Position(4, 1));
  assert.strictEqual(defs.length, 1);
  const d = defs[0];
  const range = d.range || d.targetRange;
  assert.strictEqual(range.start.line, 2);
  const refs = await vscode.commands.executeCommand("vscode.executeReferenceProvider", program(), new vscode.Position(2, 1));
  assert.deepStrictEqual(refs.map((r) => r.range.start.line).sort(), [2, 4, 6]);
});

check("rename changes every use", async () => {
  const edit = await vscode.commands.executeCommand("vscode.executeDocumentRenameProvider", program(), new vscode.Position(0, 1), "nums");
  const edits = edit.get(program());
  assert.deepStrictEqual(edits.map((e) => e.range.start.line).sort(), [0, 4, 6]);
});

check("the outline lists the definitions", async () => {
  const syms = await vscode.commands.executeCommand("vscode.executeDocumentSymbolProvider", program());
  assert.deepStrictEqual(syms.map((s) => s.name), ["depths", "climbs"]);
});

check("inlay hints give the types", async () => {
  const doc = await vscode.workspace.openTextDocument(program());
  const hints = await vscode.commands.executeCommand("vscode.executeInlayHintProvider", program(), new vscode.Range(0, 0, doc.lineCount, 0));
  const labels = hints.map((h) => (typeof h.label === "string" ? h.label : h.label.map((p) => p.value).join("")));
  assert.ok(labels.includes(":: Thread Earth"), labels.join(", "));
  assert.ok(labels.some((l) => l.startsWith(":: Thread a -> Earth")), labels.join(", "));
});

check("formatting comes from weave fmt", async () => {
  const edits = await vscode.commands.executeCommand("vscode.executeFormatDocumentProvider", program(), { tabSize: 2, insertSpaces: true });
  assert.ok(Array.isArray(edits));
});

check("every line's value is shown beside it, and the answers are checked", async () => {
  const doc = await vscode.workspace.openTextDocument(program());
  const st = await until("trace records", () => {
    const s = api.tracer.stateOf(doc);
    return s.records.length >= 3 ? s : null;
  });
  const by = Object.fromEntries(st.records.map((r) => [r.line, r]));
  assert.strictEqual(by[1].value, "[1 2 3 2 5]");
  assert.ok(by[3].value.startsWith("Thread a -> Earth"), by[3].value);
  assert.strictEqual(by[5].value, "3");
  // On the real input, each answer is checked against the example.
  await until("example marks", () => (by[5].marks || []).length && st.records.find((r) => r.line === 5).marks.length);
  const mark = st.records.find((r) => r.line === 5).marks[0].text;
  assert.ok(/ex ✓/.test(mark), mark);
});

check("switching to the sample traces it, and checks it against expect", async () => {
  await vscode.commands.executeCommand("weave.toggleInput");
  const doc = await vscode.workspace.openTextDocument(program());
  const st = await until("trace on the sample", () => {
    const s = api.tracer.stateOf(doc);
    const r = s.records.find((x) => x.line === 5);
    return r && r.value === "7" ? s : null;
  });
  const five = st.records.find((r) => r.line === 5);
  assert.ok(five.marks.some((m) => m.text === " ✓"), JSON.stringify(five.marks));
  const seven = st.records.find((r) => r.line === 7);
  assert.strictEqual(seven.value, "5");
  await vscode.commands.executeCommand("weave.toggleInput");
});

check("typing re-traces without saving", async () => {
  const ed = await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(program()));
  await ed.edit((e) => e.insert(new vscode.Position(7, 0), "\nextra is 40 through add 2\n"));
  const st = await until("the new line's value", () => {
    const s = api.tracer.stateOf(ed.document);
    return s.records.some((r) => r.name === "extra" && r.value === "42") ? s : null;
  });
  assert.ok(st);
  await vscode.commands.executeCommand("workbench.action.files.revert");
});

check("Markdown blocks are traced with the input before them", async () => {
  const uri = vscode.Uri.file(path.join(ws, "notes.md"));
  const doc = await vscode.workspace.openTextDocument(uri);
  await vscode.window.showTextDocument(doc);
  const st = await until("markdown trace", () => {
    const s = api.tracer.stateOf(doc);
    return s.records.some((r) => r.name === "n") ? s : null;
  });
  const n = st.records.find((r) => r.name === "n");
  assert.strictEqual(n.value, "7");
  assert.strictEqual(n.line, 9);
});

check("running prints the answers", async () => {
  await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(program()));
  await vscode.commands.executeCommand("weave.run");
  // The output channel cannot be read back through the API, so run the
  // same way the submit path does and look at what it answers.
  const p = { year: 2024, day: 1, dir: path.join(ws, "2024", "1"), file: program().fsPath };
  const got = await api.site.answerFor(p, 2);
  assert.strictEqual(got.answer, "2");
});

check("the vocabulary knows other languages' names", async () => {
  const items = api.vocab.items();
  const bend = items.find((i) => i.name === "bend");
  assert.ok(/map/.test(bend.description), bend.description);
  api.vocab.card("bend");
  assert.ok(api.vocab.panel);
  api.vocab.panel.dispose();
});

check("code lenses offer run, check and submit", async () => {
  const lenses = await vscode.commands.executeCommand("vscode.executeCodeLensProvider", program(), 20);
  const titles = lenses.map((l) => (l.command ? l.command.title : ""));
  for (const want of ["▶ Run", "✓ Check example", "↑ Submit"]) assert.ok(titles.includes(want), titles.join(" | "));
  assert.ok(titles.some((t) => t.startsWith("reading in")), titles.join(" | "));
});

async function run() {
  const failures = [];
  for (const c of checks) {
    const started = Date.now();
    try {
      await c.fn();
      console.log(`ok   ${c.name} (${Date.now() - started} ms)`);
    } catch (e) {
      console.log(`FAIL ${c.name}\n     ${(e && e.stack) || e}`);
      failures.push(c.name);
    }
  }
  if (failures.length) throw new Error(`${failures.length} of ${checks.length} checks failed: ${failures.join("; ")}`);
  console.log(`all ${checks.length} checks passed`);
}

module.exports = { run };
