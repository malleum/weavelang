// @ts-check
// Weave for VS Code.
//
// Most of what an editor knows about a program comes from the compiler's own
// language server (`weave lsp`): errors as you type, hovers, completion, go to
// definition, references, rename, the outline, inline types and formatting.
// The rest is here: every line's value written beside it (trace.js), running
// and testing (runner.js), the vocabulary (vocab.js), a function's calls laid
// out as a table (calls.js), and Advent of Code (aocsite.js).
"use strict";

const vscode = require("vscode");
const path = require("path");
const aoc = require("./aoc");
const inputs = require("./inputs");
const settings = require("./settings");
const proc = require("./proc");
const { Tracer } = require("./trace");
const { Runner } = require("./runner");
const { Vocabulary } = require("./vocab");
const { Calls } = require("./calls");
const { DocsSite } = require("./docsite");
const { Site } = require("./aocsite");

/** @type {import("vscode-languageclient/node").LanguageClient | null} */
let client = null;

/** @param {vscode.ExtensionContext} context */
async function activate(context) {
  const log = vscode.window.createOutputChannel("Weave");
  context.subscriptions.push(log);

  const status = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 50);
  status.command = "weave.toggleInput";
  context.subscriptions.push(status);
  const updateStatus = () => refreshStatus(status, tracer);

  const tracer = new Tracer(context, () => updateStatus());
  const runner = new Runner(log);
  const docsSite = new DocsSite(log);
  context.subscriptions.push({ dispose: () => docsSite.dispose() });
  const vocab = new Vocabulary(context, docsSite);
  const calls = new Calls(tracer);
  const site = new Site(context, tracer, log);
  const lenses = new Lenses();

  const cmd = (name, fn) => context.subscriptions.push(vscode.commands.registerCommand(name, fn));
  const puzzleCmd = (name, fn) =>
    cmd(name, async (...args) => {
      const ed = vscode.window.activeTextEditor;
      if (ed && ed.document.isDirty && ed.document.languageId === "weave") await ed.document.save();
      const p = site.puzzle();
      if (p) await fn(p, ed, ...args);
    });

  cmd("weave.run", () => runner.run());
  cmd("weave.runInTerminal", () => runner.runInTerminal());
  cmd("weave.runWithInput", () => runner.runWithInput());
  cmd("weave.test", () => runner.test());
  cmd("weave.toggleInput", () => {
    const ed = vscode.window.activeTextEditor;
    if (!ed || ed.document.uri.scheme !== "file") return;
    const dir = path.dirname(ed.document.uri.fsPath);
    const s = settings.get().inputs;
    if (!inputs.testInputFor(dir, s)) {
      vscode.window.showInformationMessage(`Weave: no sample here. Save one as \`${s.testInputs[0]}\` beside the program, or select it in the problem and run “Advent of Code: Use the Selection as the Example Input”.`);
      return;
    }
    const now = inputs.toggle(dir, s);
    vscode.window.setStatusBarMessage(`Weave: reading ${now}`, 3000);
    tracer.rerunDir(dir);
    lenses.refresh();
    updateStatus();
  });
  cmd("weave.chooseInput", async () => {
    const ed = vscode.window.activeTextEditor;
    if (!ed || ed.document.uri.scheme !== "file") return;
    const dir = path.dirname(ed.document.uri.fsPath);
    const picked = await vscode.window.showOpenDialog({ defaultUri: vscode.Uri.file(dir), canSelectMany: false, openLabel: "Read this as the input" });
    if (!picked || !picked.length) return;
    inputs.choose(dir, picked[0].fsPath);
    tracer.rerunDir(dir);
    updateStatus();
  });
  cmd("weave.trace", () => {
    const ed = vscode.window.activeTextEditor;
    if (ed) tracer.run(ed.document);
  });
  cmd("weave.toggleTrace", () => {
    const ed = vscode.window.activeTextEditor;
    if (!ed) return;
    const on = tracer.toggle(ed.document);
    vscode.window.setStatusBarMessage(`Weave: values ${on ? "shown" : "hidden"}`, 3000);
    lenses.refresh();
  });
  cmd("weave.calls", () => calls.watch());
  cmd("weave.vocabulary", () => vocab.search());
  cmd("weave.whichVerb", () => vocab.whichVerb());
  cmd("weave.card", (name) => (typeof name === "string" ? vocab.card(name) : vocab.cardAtCursor()));
  cmd("weave.openDocs", () => docsSite.open());
  cmd("weave.restartServer", async () => {
    await stopClient();
    await startClient(context, log);
  });

  cmd("weave.aoc.day", (args) => site.day(typeof args === "string" ? args : undefined));
  cmd("weave.aoc.nextDay", () => site.day("next"));
  cmd("weave.aoc.prevDay", () => site.day("prev"));
  puzzleCmd("weave.aoc.input", (p) => site.input(p, false));
  puzzleCmd("weave.aoc.problem", (p) => site.problem(p, {}));
  puzzleCmd("weave.aoc.refetchProblem", (p) => site.problem(p, { force: true }));
  puzzleCmd("weave.aoc.check", (p, _ed, part) => site.check(p, typeof part === "number" ? part : undefined));
  puzzleCmd("weave.aoc.submit", (p, ed, part) => site.submit(p, typeof part === "number" ? part : partAtCursor(ed), false));
  puzzleCmd("weave.aoc.submitAnyway", (p, ed, part) => site.submit(p, typeof part === "number" ? part : partAtCursor(ed), true));
  puzzleCmd("weave.aoc.status", (p) => site.status(p));
  cmd("weave.aoc.sample", () => vscode.window.activeTextEditor && site.sample(vscode.window.activeTextEditor));
  cmd("weave.aoc.expect", () => vscode.window.activeTextEditor && site.expect(vscode.window.activeTextEditor));
  cmd("weave.aoc.setSession", () => site.setSession());
  cmd("weave.aoc.clearSession", () => site.clearSession());

  context.subscriptions.push(
    vscode.languages.registerCodeLensProvider([{ language: "weave" }], lenses),
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.contentChanges.length) tracer.changed(e.document);
    }),
    vscode.workspace.onDidSaveTextDocument((doc) => {
      tracer.saved(doc);
      updateStatus();
    }),
    vscode.workspace.onDidOpenTextDocument((doc) => site.opened(doc)),
    vscode.workspace.onDidCloseTextDocument((doc) => tracer.state.delete(tracer.key(doc))),
    vscode.window.onDidChangeActiveTextEditor((ed) => {
      tracer.show(ed);
      updateStatus();
    }),
    vscode.window.onDidChangeVisibleTextEditors((eds) => eds.forEach((ed) => tracer.show(ed))),
    vscode.workspace.onDidChangeConfiguration(async (e) => {
      if (e.affectsConfiguration("weave.path") || e.affectsConfiguration("weave.languageServer")) {
        await stopClient();
        await startClient(context, log);
      }
      if (e.affectsConfiguration("weave.trace") || e.affectsConfiguration("weave.input") || e.affectsConfiguration("weave.testInputs")) {
        for (const ed of vscode.window.visibleTextEditors) {
          if (tracer.enabledFor(ed.document)) tracer.run(ed.document);
          else tracer.clear(ed.document);
        }
      }
      lenses.refresh();
      updateStatus();
    }),
  );

  await startClient(context, log);
  for (const doc of vscode.workspace.textDocuments) site.opened(doc);
  for (const ed of vscode.window.visibleTextEditors) tracer.show(ed);
  updateStatus();
  return { tracer, vocab, site, runner };
}

function partAtCursor(ed) {
  if (!ed) return 1;
  const lines = ed.document.getText().split(/\r?\n/);
  return aoc.partAt(lines, ed.selection.active.line + 1);
}

// ------------------------------------------------------------ language server

async function startClient(context, log) {
  const s = settings.get();
  if (!s.languageServer.enable) return;
  const { LanguageClient } = require("vscode-languageclient/node");
  const command = proc.resolveWeave(s.path);
  const selector = [{ language: "weave" }];
  if (s.languageServer.markdown) selector.push({ language: "markdown", scheme: "file" });
  client = new LanguageClient(
    "weave",
    "Weave",
    { command, args: ["lsp"], options: { env: { ...process.env, NO_COLOR: "1" } } },
    { documentSelector: selector, outputChannel: log, initializationFailedHandler: () => false },
  );
  try {
    await client.start();
  } catch (e) {
    client = null;
    const msg = e instanceof Error ? e.message : String(e);
    log.appendLine("could not start `weave lsp`: " + msg);
    const pick = await vscode.window.showErrorMessage(
      `Weave: could not start the language server (\`${command} lsp\`). Is the compiler installed, and is "weave.path" right?`,
      "Open Settings",
      "Show Log",
    );
    if (pick === "Open Settings") vscode.commands.executeCommand("workbench.action.openSettings", "weave.path");
    if (pick === "Show Log") log.show();
  }
}

async function stopClient() {
  if (!client) return;
  const c = client;
  client = null;
  try {
    await c.stop();
  } catch {}
}

// ------------------------------------------------------------------- lenses

/** *Run*, the input, and *Check* and *Submit* over each answer. */
class Lenses {
  constructor() {
    this.emitter = new vscode.EventEmitter();
    this.onDidChangeCodeLenses = this.emitter.event;
  }

  refresh() {
    this.emitter.fire();
  }

  provideCodeLenses(doc) {
    const s = settings.get();
    if (!s.codeLens || doc.uri.scheme !== "file") return [];
    const dir = path.dirname(doc.uri.fsPath);
    const top = new vscode.Range(0, 0, 0, 0);
    const out = [
      new vscode.CodeLens(top, { title: "▶ Run", command: "weave.run", tooltip: "Run on the input and show what it prints (Ctrl+Alt+Enter)" }),
    ];
    const kind = inputs.inputKind(dir, s.inputs);
    const sample = inputs.testInputFor(dir, s.inputs);
    out.push(
      new vscode.CodeLens(top, {
        title: `reading ${kind}${sample ? " ⇄" : ""}`,
        command: sample ? "weave.toggleInput" : "weave.chooseInput",
        tooltip: sample ? "Switch between the real input and the sample (Ctrl+Alt+I)" : "Choose the input file",
      }),
    );
    const p = s.aoc.enable ? aoc.puzzleOf(doc.uri.fsPath) : null;
    if (!p) return out;
    const lines = doc.getText().split(/\r?\n/);
    const expect = aoc.readExpect(dir, s.inputs.expect);
    aoc.chains(lines).slice(0, 2).forEach((chain, i) => {
      const part = i + 1;
      const at = new vscode.Range(chain.first - 1, 0, chain.first - 1, 0);
      out.push(new vscode.CodeLens(at, { title: `part ${part === 1 ? "one" : "two"}`, command: "" }));
      if (expect[part]) out.push(new vscode.CodeLens(at, { title: "✓ Check example", command: "weave.aoc.check", arguments: [part], tooltip: `The example should give ${expect[part].answer}` }));
      out.push(new vscode.CodeLens(at, { title: "↑ Submit", command: "weave.aoc.submit", arguments: [part], tooltip: "Run on the real input and send the answer" }));
    });
    return out;
  }
}

// ------------------------------------------------------------------- status

function refreshStatus(status, tracer) {
  const ed = vscode.window.activeTextEditor;
  if (!ed || ed.document.languageId !== "weave" || ed.document.uri.scheme !== "file") {
    status.hide();
    vscode.commands.executeCommand("setContext", "weave.inPuzzle", false);
    return;
  }
  const s = settings.get();
  const dir = path.dirname(ed.document.uri.fsPath);
  const bits = [];
  const p = s.aoc.enable ? aoc.puzzleOf(ed.document.uri.fsPath) : null;
  vscode.commands.executeCommand("setContext", "weave.inPuzzle", !!p);
  const tip = new vscode.MarkdownString("", true);
  if (p) {
    const stars = aoc.stars(dir);
    bits.push(`${p.year}·${p.day} ${"★".repeat(stars)}${"☆".repeat(2 - stars)}`);
    const { left } = aoc.cooldownLeft(dir);
    if (left > 0) bits.push(`answer in ${aoc.clock(left)}`);
    tip.appendMarkdown(`**Advent of Code ${p.year}, day ${p.day}**\n\n${aoc.report(dir).map((l) => "- " + l.trim()).join("\n")}\n\n`);
  }
  bits.push(inputs.inputKind(dir, s.inputs));
  const sum = tracer.summary(ed.document);
  if (sum && sum.count) tip.appendMarkdown(`Traced in ${sum.ms} ms.\n\n`);
  tip.appendMarkdown("Click to switch between the real input and the sample.");
  status.text = "$(symbol-event) " + bits.join(" · ");
  status.tooltip = tip;
  status.show();
}

async function deactivate() {
  await stopClient();
}

module.exports = { activate, deactivate };
