// @ts-check
// What every definition holds, written at the end of its line.
//
// `weave trace` compiles the program, runs it on its input, and prints one
// record per top-level definition. Here each record becomes a line of faint
// text after the code: `= 142`. A definition that ran out of time shows `⧖`,
// out of memory `⊘`, and one that crashed `⊠`, and the rest of the file is
// traced without it, so a slow part two costs its own value and nobody
// else's. A broken line is left out the same way, so the values hold still
// while a line is being typed.
//
// In a puzzle's folder each answer also says how it compares: `✓` or `✗ 142`
// against the example when the example is what is being read, and against the
// example as well as against the answer the site accepted when the real input
// is.
"use strict";

const vscode = require("vscode");
const crypto = require("crypto");
const fs = require("fs");
const os = require("os");
const path = require("path");
const aoc = require("./aoc");
const proc = require("./proc");
const inputs = require("./inputs");
const examples = require("./examples");
const settings = require("./settings");

const CUT = new Set(["⧖", "⊘", "⊠"]);

class Tracer {
  /** @param {vscode.ExtensionContext} context */
  constructor(context, onChange) {
    this.context = context;
    this.onChange = onChange;
    this.valueType = vscode.window.createTextEditorDecorationType({
      after: { color: new vscode.ThemeColor("weave.traceForeground"), margin: "0 0 0 2.5em", fontStyle: "italic" },
      rangeBehavior: vscode.DecorationRangeBehavior.ClosedOpen,
    });
    this.okType = vscode.window.createTextEditorDecorationType({
      after: { color: new vscode.ThemeColor("weave.traceOk"), fontStyle: "italic" },
    });
    this.badType = vscode.window.createTextEditorDecorationType({
      after: { color: new vscode.ThemeColor("weave.traceBad"), fontStyle: "italic" },
    });
    /** @type {Map<string, {gen: number, abort?: AbortController, timer?: NodeJS.Timeout, records: any[], off?: boolean, stderr: string, ms: number}>} */
    this.state = new Map();
    this.runtime = vscode.languages.createDiagnosticCollection("weave-run");
    this.tmp = path.join(os.tmpdir(), "weave-vscode-" + crypto.randomBytes(4).toString("hex"));
    context.subscriptions.push(this.valueType, this.okType, this.badType, this.runtime, { dispose: () => this.dispose() });
  }

  dispose() {
    for (const st of this.state.values()) {
      if (st.abort) st.abort.abort();
      if (st.timer) clearTimeout(st.timer);
    }
    try {
      fs.rmSync(this.tmp, { recursive: true, force: true });
    } catch {}
  }

  key(doc) {
    return doc.uri.toString();
  }

  stateOf(doc) {
    const k = this.key(doc);
    if (!this.state.has(k)) this.state.set(k, { gen: 0, records: [], stderr: "", ms: 0 });
    return /** @type {any} */ (this.state.get(k));
  }

  /** Whether a document shows values. */
  enabledFor(doc) {
    if (!applies(doc)) return false;
    if (!settings.get().trace.enable) return false;
    return !this.stateOf(doc).off;
  }

  toggle(doc) {
    const st = this.stateOf(doc);
    st.off = !st.off;
    if (st.off) this.clear(doc);
    else this.run(doc);
    return !st.off;
  }

  clear(doc) {
    const st = this.stateOf(doc);
    st.gen++;
    if (st.abort) st.abort.abort();
    st.records = [];
    this.runtime.delete(doc.uri);
    for (const ed of vscode.window.visibleTextEditors) {
      if (ed.document === doc) {
        ed.setDecorations(this.valueType, []);
        ed.setDecorations(this.okType, []);
        ed.setDecorations(this.badType, []);
      }
    }
  }

  /** Called on every edit: traces again once typing stops, when set to. */
  changed(doc) {
    if (!this.enabledFor(doc) || settings.get().trace.when !== "type") return;
    const st = this.stateOf(doc);
    if (st.timer) clearTimeout(st.timer);
    st.timer = setTimeout(() => this.run(doc), settings.get().trace.delayMs);
  }

  saved(doc) {
    if (this.enabledFor(doc)) this.run(doc);
  }

  /** Traces every open document in a folder again: its input changed. */
  rerunDir(dir) {
    for (const doc of vscode.workspace.textDocuments) {
      if (doc.uri.scheme === "file" && path.dirname(doc.uri.fsPath) === dir && this.enabledFor(doc)) this.run(doc);
    }
  }

  /** The file the compiler should read: the document itself if saved, else a copy of what is on screen. */
  fileFor(doc, text, name) {
    if (doc.uri.scheme === "file" && !doc.isDirty && text === undefined) return doc.uri.fsPath;
    const dir = path.join(this.tmp, crypto.createHash("sha1").update(doc.uri.toString()).digest("hex").slice(0, 12));
    fs.mkdirSync(dir, { recursive: true });
    const file = path.join(dir, name || (doc.uri.scheme === "file" ? path.basename(doc.uri.fsPath) : "untitled.weave"));
    fs.writeFileSync(file, text !== undefined ? text : doc.getText());
    return file;
  }

  dirOf(doc) {
    if (doc.uri.scheme === "file") return path.dirname(doc.uri.fsPath);
    const ws = vscode.workspace.workspaceFolders;
    return ws && ws.length ? ws[0].uri.fsPath : os.homedir();
  }

  async run(doc) {
    if (!applies(doc)) return;
    const cfg = settings.get();
    const st = this.stateOf(doc);
    if (st.timer) clearTimeout(st.timer);
    if (st.abort) st.abort.abort();
    const abort = new AbortController();
    st.abort = abort;
    const gen = ++st.gen;
    const current = () => st.gen === gen && !abort.signal.aborted;
    const dir = this.dirOf(doc);
    const weave = proc.resolveWeave(cfg.path);
    const traceArgs = ["trace", "-timeout", `${cfg.trace.timeoutMs}ms`, "-memory", String(cfg.trace.memoryMb)];

    if (doc.languageId === "markdown") {
      const blocks = proc.markdownBlocks(doc.getText());
      const all = [];
      await Promise.all(
        blocks.map(async (b, i) => {
          const file = this.fileFor(doc, b.src, `block${i + 1}.weave`);
          const stdin = b.input || inputs.sourceFor(dir, cfg.inputs);
          const res = await proc.run(weave, [...traceArgs, file], { cwd: dir, stdin, timeoutMs: cfg.trace.timeoutMs * 8, signal: abort.signal });
          for (const r of proc.parseTrace(res.stdout)) all.push({ ...r, line: r.line + b.start });
        }),
      );
      if (!current()) return;
      st.records = all.map((r) => ({ ...r, marks: [] }));
      this.render(doc);
      return;
    }

    const file = this.fileFor(doc, cfg.trace.when === "type" ? doc.getText() : undefined);
    const inputFile = inputs.inputFor(dir, cfg.inputs);
    const stdin = inputFile ? fs.readFileSync(inputFile) : "";
    const lines = doc.getText().split(/\r?\n/);
    const p = doc.uri.scheme === "file" && cfg.aoc.enable ? aoc.puzzleOf(doc.uri.fsPath) : null;
    const expect = p ? aoc.readExpect(dir, cfg.inputs.expect) : {};

    // The examples, when tracing reads something else and there is an
    // answer to hold them to.
    let exampleRuns = Promise.resolve(/** @type {any} */ (null));
    if (p && cfg.aoc.checkOnSave && Object.keys(expect).length) {
      const parts = [1, 2].filter((part) => {
        const ex = expect[part] && examples.exampleInputFor(dir, part, cfg.inputs);
        return ex && ex !== inputFile;
      });
      if (parts.length) exampleRuns = examples.runExamples(weave, file, parts, cfg.inputs, cfg.trace.timeoutMs, abort.signal, dir);
    }

    const res = await proc.run(weave, [...traceArgs, file], { cwd: dir, stdin, timeoutMs: cfg.trace.timeoutMs * 8, signal: abort.signal });
    if (!current()) return;
    if (res.error) {
      this.missingCompiler(res.error);
      return;
    }
    st.records = proc.parseTrace(res.stdout).map((r) => ({ ...r, marks: [] }));
    st.stderr = res.stderr;
    st.ms = res.ms;
    st.input = inputFile;
    this.markAnswers(st, lines, p, dir, inputFile, expect, null);
    this.render(doc);
    this.runtimeErrors(doc, res.stderr, file);
    if (this.onChange) this.onChange(doc);

    const results = await exampleRuns;
    if (!current() || !results) return;
    this.markAnswers(st, lines, p, dir, inputFile, expect, results);
    this.render(doc);
  }

  /** The records that are answers: the value each bare chain comes to. */
  answers(records, lines) {
    const out = {};
    aoc.chains(lines).forEach((chain, k) => {
      for (const rec of records) {
        if (rec.name === "" && rec.line >= chain.first && rec.line <= chain.last && (!out[k + 1] || rec.line > out[k + 1].line)) out[k + 1] = rec;
      }
    });
    return out;
  }

  markAnswers(st, lines, p, dir, input, expect, results) {
    for (const r of st.records) r.marks = [];
    if (!p) return;
    const cfg = settings.get();
    const answers = this.answers(st.records, lines);
    const markedExample = new Set();
    for (const part of [1, 2]) {
      const rec = answers[part];
      const want = expect[part];
      if (rec && want && input && examples.exampleInputFor(dir, part, cfg.inputs) === input) {
        markedExample.add(part);
        if (rec.value === want.answer) rec.marks.push({ text: " ✓", ok: true, why: "the example's answer" });
        else rec.marks.push({ text: ` ✗ ${want.answer}${want.sure ? "" : "?"}`, ok: false, why: `the example says ${want.answer}` });
      }
    }
    if (input && input === inputs.realInputFor(dir, cfg.inputs)) {
      const known = aoc.accepted(dir);
      for (const part of [1, 2]) {
        const rec = answers[part];
        if (rec && known[part]) {
          if (rec.value === known[part]) rec.marks.push({ text: " ★", ok: true, why: "the answer the site accepted" });
          else rec.marks.push({ text: ` ✗ solved with ${known[part]}`, ok: false, why: "the site accepted a different answer" });
        }
      }
    }
    if (results) {
      for (const part of [1, 2]) {
        const rec = answers[part];
        const r = results[part];
        const want = expect[part];
        if (!rec || !r || !want || r.compile || markedExample.has(part)) continue;
        if (r.err) rec.marks.push({ text: "  ex ⊠ " + r.err, ok: false, why: "on the example" });
        else if (r.got === want.answer) rec.marks.push({ text: "  ex ✓", ok: true, why: `the example gives ${want.answer}` });
        else rec.marks.push({ text: `  ex ${r.got === undefined ? "nothing" : r.got} ✗ ${want.answer}${want.sure ? "" : "?"}`, ok: false, why: "on the example" });
      }
    }
  }

  /** Draws a document's records in every editor showing it. */
  render(doc) {
    const st = this.stateOf(doc);
    const cfg = settings.get();
    const values = [];
    const ok = [];
    const bad = [];
    const last = doc.lineCount;
    for (const rec of st.records) {
      if (rec.line < 1 || rec.line > last) continue;
      const line = doc.lineAt(rec.line - 1);
      const range = new vscode.Range(line.range.end, line.range.end);
      const isFn = isType(rec);
      let shown = rec.value === "" ? '""' : rec.value;
      if (shown.length > cfg.trace.maxWidth) shown = shown.slice(0, cfg.trace.maxWidth - 1) + "…";
      const text = (isFn ? ":: " : "= ") + shown;
      const hover = new vscode.MarkdownString();
      const who = rec.name === "" ? "the answer" : `\`${rec.name}\``;
      if (CUT.has(rec.value)) {
        const why = { "⧖": `ran past the time limit (${cfg.trace.timeoutMs} ms, \`weave.trace.timeoutMs\`)`, "⊘": `asked for more than ${cfg.trace.memoryMb} MB (\`weave.trace.memoryMb\`)`, "⊠": "crashed" }[rec.value];
        hover.appendMarkdown(`${who} ${why}`);
        if (rec.value === "⊠" && st.stderr.trim()) hover.appendCodeblock(st.stderr.trim().slice(0, 2000), "text");
        bad.push({ range, hoverMessage: hover, renderOptions: { after: { contentText: "= " + rec.value, margin: "0 0 0 2.5em" } } });
      } else {
        hover.appendMarkdown(`${who}${isFn ? " is a function" : ""}`);
        if (st.input) hover.appendMarkdown(` · reading \`${path.basename(st.input)}\``);
        hover.appendCodeblock(rec.value.length > 20000 ? rec.value.slice(0, 20000) + "…" : rec.value, isFn ? "weave" : "text");
        values.push({ range, hoverMessage: hover, renderOptions: { after: { contentText: text } } });
      }
      for (const m of rec.marks || []) {
        const opt = { range, hoverMessage: new vscode.MarkdownString(m.why || ""), renderOptions: { after: { contentText: m.text } } };
        (m.ok ? ok : bad).push(opt);
      }
    }
    for (const ed of vscode.window.visibleTextEditors) {
      if (ed.document !== doc) continue;
      ed.setDecorations(this.valueType, values);
      ed.setDecorations(this.okType, ok);
      ed.setDecorations(this.badType, bad);
    }
  }

  /** Redraws what is known when an editor comes into view. */
  show(editor) {
    if (!editor || !applies(editor.document)) return;
    const st = this.stateOf(editor.document);
    if (st.records.length) this.render(editor.document);
    else if (this.enabledFor(editor.document)) this.run(editor.document);
  }

  /** The error a run stopped on, on the line it names. */
  runtimeErrors(doc, stderr, file) {
    const diags = [];
    for (const m of proc.parseMessages(stderr, file)) {
      if (m.line < 1 || m.line > doc.lineCount) continue;
      // Compile errors are the language server's to report; these are the
      // ones only running the program finds.
      if (!/^(runtime|the program|weave:)/.test(m.message) && settings.get().languageServer.enable) continue;
      const range = doc.lineAt(m.line - 1).range;
      const d = new vscode.Diagnostic(range, m.message, m.warning ? vscode.DiagnosticSeverity.Warning : vscode.DiagnosticSeverity.Error);
      d.source = "weave run";
      diags.push(d);
    }
    this.runtime.set(doc.uri, diags);
  }

  missingCompiler(error) {
    if (this.warned) return;
    this.warned = true;
    vscode.window
      .showErrorMessage(`Weave: could not start the compiler (${error.message}). Set "weave.path" to where \`weave\` is.`, "Open Settings")
      .then((pick) => {
        if (pick) vscode.commands.executeCommand("workbench.action.openSettings", "weave.path");
      });
  }

  /** What the last trace of a document said, for the status bar. */
  summary(doc) {
    const st = this.state.get(this.key(doc));
    if (!st) return null;
    return { ms: st.ms, input: st.input, count: st.records.length };
  }
}

/**
 * Whether a record holds a type rather than a value: what the tracer prints
 * for a function, which has no value it could show.
 */
function isType(rec) {
  return rec.name !== "" && / -> /.test(rec.value) && /^[A-Za-z(]/.test(rec.value) && !/["']/.test(rec.value);
}

function applies(doc) {
  if (doc.languageId === "weave") return true;
  if (doc.languageId === "markdown") return /```weave\s*\n/.test(doc.getText());
  return false;
}

module.exports = { Tracer, applies, isType };
