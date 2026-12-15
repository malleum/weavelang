// @ts-check
// Looking inside a function that runs a million times.
//
// The values at the end of each line answer "what does this hold" for a
// top-level definition, and have no answer for a line inside a function body:
// it holds something different on every call. `weave trace -watch f` records
// what f's names held on each call instead, and this lays those records out
// as a table, a row per call, so a recursion is read by comparing rows.
"use strict";

const vscode = require("vscode");
const fs = require("fs");
const path = require("path");
const proc = require("./proc");
const inputs = require("./inputs");
const settings = require("./settings");

const MAX_ROWS = 2000;

/** The top-level definition the cursor is inside: the nearest line in column zero. */
function enclosing(lines, line) {
  for (let i = Math.min(line, lines.length - 1); i >= 0; i--) {
    const l = lines[i];
    if (l !== "" && !/^[ \t]/.test(l)) {
      const m = /^([A-Za-z_][\w]*)/.exec(l);
      if (m && !/^[A-Z]/.test(m[1])) return { name: m[1], line: i };
      return null;
    }
  }
  return null;
}

class Calls {
  constructor(tracer) {
    this.tracer = tracer;
    this.panel = null;
  }

  async watch() {
    const ed = vscode.window.activeTextEditor;
    if (!ed || ed.document.languageId !== "weave") return;
    const doc = ed.document;
    const at = enclosing(doc.getText().split(/\r?\n/), ed.selection.active.line);
    if (!at) {
      vscode.window.showWarningMessage("Weave: put the cursor inside a function to watch its calls.");
      return;
    }
    const s = settings.get();
    const dir = this.tracer.dirOf(doc);
    const file = this.tracer.fileFor(doc, doc.getText());
    const input = inputs.inputFor(dir, s.inputs);
    const res = await vscode.window.withProgress(
      { location: vscode.ProgressLocation.Notification, title: `Watching each call of ${at.name}…`, cancellable: true },
      (_p, token) => {
        const abort = new AbortController();
        token.onCancellationRequested(() => abort.abort());
        return proc.run(proc.resolveWeave(s.path), ["trace", "-watch", at.name, "-timeout", `${s.trace.timeoutMs}ms`, "-memory", String(s.trace.memoryMb), file], {
          cwd: dir,
          stdin: input ? fs.readFileSync(input) : "",
          timeoutMs: s.trace.timeoutMs * 8,
          signal: abort.signal,
          maxBytes: 64 << 20,
        });
      },
    );
    if (res.cancelled) return;
    const data = proc.parseCalls(res.stdout);
    if (!data.calls.length) {
      const why = res.stderr.trim().split("\n")[0] || `${at.name} was not called, or is not a function`;
      vscode.window.showWarningMessage(`Weave: no calls of ${at.name} to show — ${why}`);
      return;
    }
    this.show(at.name, data, input ? path.basename(input) : "no input", res.stderr);
  }

  show(name, data, inputName, stderr) {
    if (!this.panel) {
      this.panel = vscode.window.createWebviewPanel("weave.calls", "Calls", { viewColumn: vscode.ViewColumn.Beside, preserveFocus: true }, { enableFindWidget: true });
      this.panel.onDidDispose(() => (this.panel = null));
    }
    this.panel.title = `Calls of ${name}`;
    const rows = data.calls.slice(0, MAX_ROWS);
    const head = `<tr><th>call</th>${data.columns.map((c) => `<th>${c === "=" ? "answer" : esc(c)}</th>`).join("")}</tr>`;
    const body = rows
      .map((r) => `<tr><td class="n">${r.call}</td>${data.columns.map((c) => `<td${c === "=" ? ' class="res"' : ""}>${r.values[c] === undefined ? "" : esc(r.values[c])}</td>`).join("")}</tr>`)
      .join("");
    const more = data.calls.length > MAX_ROWS ? `<p class="muted">The first ${MAX_ROWS} of ${data.calls.length} calls recorded.</p>` : "";
    const total = data.total ? `${data.total.toLocaleString()} call${data.total === 1 ? "" : "s"}` : `${data.calls.length} calls`;
    const err = stderr.trim() ? `<pre class="err">${esc(stderr.trim().slice(0, 3000))}</pre>` : "";
    this.panel.webview.html = `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline';">
<style>
body{font-family:var(--vscode-font-family);color:var(--vscode-foreground);padding:8px 16px}
h1{font-size:1.2em;font-weight:600}
.muted{color:var(--vscode-descriptionForeground)}
table{border-collapse:collapse;font-family:var(--vscode-editor-font-family);font-size:var(--vscode-editor-font-size)}
th{position:sticky;top:0;background:var(--vscode-editor-background);text-align:left;border-bottom:1px solid var(--vscode-panel-border);padding:4px 12px 4px 0}
td{padding:2px 12px 2px 0;vertical-align:top;max-width:28em;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
td:hover{white-space:normal;word-break:break-all}
td.n{color:var(--vscode-descriptionForeground);text-align:right}
td.res{color:var(--vscode-charts-green)}
tr:hover td{background:var(--vscode-list-hoverBackground)}
pre.err{color:var(--vscode-errorForeground);white-space:pre-wrap}
</style></head><body>
<h1><code>${esc(name)}</code> <span class="muted">· ${total} · reading ${esc(inputName)}</span></h1>
<p class="muted">A row per call, in the order the calls began; the answer is what that call gave back.</p>
${err}<table>${head}${body}</table>${more}
</body></html>`;
    this.panel.reveal(vscode.ViewColumn.Beside, true);
  }
}

function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
}

module.exports = { Calls, enclosing };
