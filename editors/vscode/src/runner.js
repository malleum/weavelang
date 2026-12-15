// @ts-check
// Running a program: into the Weave output panel, into a terminal (for a game,
// which wants the keyboard), or against the .in/.out files beside it.
"use strict";

const vscode = require("vscode");
const fs = require("fs");
const path = require("path");
const proc = require("./proc");
const inputs = require("./inputs");
const settings = require("./settings");

class Runner {
  constructor(log) {
    this.log = log;
    this.running = null;
  }

  async target() {
    const ed = vscode.window.activeTextEditor;
    if (!ed || ed.document.languageId !== "weave") {
      vscode.window.showWarningMessage("Weave: open a .weave file first.");
      return null;
    }
    if (ed.document.isUntitled) {
      const saved = await ed.document.save();
      if (!saved) return null;
    } else if (ed.document.isDirty) {
      await ed.document.save();
    }
    return ed.document.uri.fsPath;
  }

  /** Runs the active program on its input and shows what it printed. */
  async run(inputFile) {
    const file = await this.target();
    if (!file) return;
    const s = settings.get();
    const dir = path.dirname(file);
    if (inputFile === undefined) inputFile = inputs.inputFor(dir, s.inputs);
    if (this.running) this.running.abort();
    const abort = new AbortController();
    this.running = abort;
    const out = this.log;
    out.clear();
    out.show(true);
    out.appendLine(`▶ weave run ${path.basename(file)}${inputFile ? ` < ${path.relative(dir, inputFile) || path.basename(inputFile)}` : "  (no input)"}`);
    out.appendLine("");
    const res = await vscode.window.withProgress(
      { location: vscode.ProgressLocation.Window, title: `$(sync~spin) weave run ${path.basename(file)}` },
      () =>
        proc.run(proc.resolveWeave(s.path), ["run", file], {
          cwd: dir,
          stdin: inputFile ? fs.readFileSync(inputFile) : "",
          timeoutMs: s.runTimeoutMs,
          signal: abort.signal,
        }),
    );
    if (this.running === abort) this.running = null;
    if (res.error) {
      out.appendLine(`could not start \`${s.path}\`: ${res.error.message}`);
      out.appendLine('Set "weave.path" to where the compiler is.');
      return;
    }
    if (res.stdout) out.append(res.stdout.endsWith("\n") ? res.stdout : res.stdout + "\n");
    if (res.stderr) {
      out.appendLine("");
      out.append(res.stderr.endsWith("\n") ? res.stderr : res.stderr + "\n");
    }
    out.appendLine("");
    if (res.cancelled) out.appendLine("■ stopped");
    else if (res.timedOut) out.appendLine(`■ stopped after ${s.runTimeoutMs} ms (weave.run.timeoutMs)`);
    else out.appendLine(`${res.code === 0 ? "✓" : "✗ exit " + res.code} · ${(res.ms / 1000).toFixed(2)} s`);
  }

  async runWithInput() {
    const file = await this.target();
    if (!file) return;
    const picked = await vscode.window.showOpenDialog({
      defaultUri: vscode.Uri.file(path.dirname(file)),
      canSelectMany: false,
      openLabel: "Run with this input",
    });
    if (!picked || !picked.length) return;
    await this.run(picked[0].fsPath);
  }

  /** Runs in a terminal, for a program that wants the keyboard: a game. */
  async runInTerminal() {
    const file = await this.target();
    if (!file) return;
    const s = settings.get();
    const dir = path.dirname(file);
    const input = inputs.inputFor(dir, s.inputs);
    const term = vscode.window.terminals.find((t) => t.name === "Weave") || vscode.window.createTerminal({ name: "Weave", cwd: dir });
    term.show();
    const q = (p) => (process.platform === "win32" ? `"${p}"` : `'${p.replace(/'/g, "'\\''")}'`);
    const weave = q(proc.resolveWeave(s.path));
    // A game reads the keyboard, not a file; anything else reads its input.
    const usesKeys = /^\s*daes\b/m.test(fs.readFileSync(file, "utf8"));
    const cmd = `cd ${q(dir)} && ${weave} run ${q(path.basename(file))}` + (input && !usesKeys && process.platform !== "win32" ? ` < ${q(path.basename(input))}` : "");
    term.sendText(cmd);
  }

  /** `weave test`: the program against the .in/.out pairs beside it. */
  async test() {
    const file = await this.target();
    if (!file) return;
    const s = settings.get();
    const out = this.log;
    out.clear();
    out.show(true);
    out.appendLine(`▶ weave test ${path.basename(file)}`);
    out.appendLine("");
    const res = await proc.run(proc.resolveWeave(s.path), ["test", file], { cwd: path.dirname(file), timeoutMs: s.runTimeoutMs });
    if (res.error) {
      out.appendLine(`could not start \`${s.path}\`: ${res.error.message}`);
      return;
    }
    out.append(res.stdout);
    out.append(res.stderr);
    out.appendLine("");
    out.appendLine(res.code === 0 ? "✓ every case passes" : "✗ exit " + res.code);
    if (res.code === 0) vscode.window.setStatusBarMessage("$(pass) weave test: every case passes", 5000);
    else vscode.window.showWarningMessage("weave test: a case failed — see the Weave output.");
  }

  stop() {
    if (this.running) this.running.abort();
  }
}

module.exports = { Runner };
