// @ts-check
// The vocabulary: a search over every verb, type and keyword with what each is
// called in other languages, a puzzle cheat sheet, and a card for any of them.
//
// The words come from data/words.json, which is generated from the
// compiler's own prelude (see internal/editorgen), so the editor and the
// compiler cannot disagree about what exists.
"use strict";

const vscode = require("vscode");
const fs = require("fs");
const path = require("path");

class Vocabulary {
  /** @param {vscode.ExtensionContext} context */
  constructor(context, docsSite) {
    this.context = context;
    this.docsSite = docsSite;
    const raw = JSON.parse(fs.readFileSync(path.join(context.extensionPath, "data", "words.json"), "utf8"));
    this.verbs = raw.verbs;
    this.ctors = raw.ctors;
    this.types = raw.types;
    this.words = raw.words;
    this.puzzles = raw.puzzles;
    this.panel = null;
  }

  /** Everything known about a name, as one entry, or null. */
  lookup(name) {
    const v = this.verbs.find((x) => x.name === name);
    if (v) return { kind: "verb", ...v };
    const t = this.types.find((x) => x.name === name);
    if (t) return { kind: "type", ...t, ctors: this.ctors.filter((c) => c.owner === name) };
    const c = this.ctors.find((x) => x.name === name);
    if (c) return { kind: "constructor", ...c };
    const w = this.words.find((x) => x.name === name);
    if (w) return { ...w, kind: w.kind || "keyword" };
    return null;
  }

  items() {
    const out = [];
    for (const v of this.verbs) {
      out.push({
        label: v.name,
        description: v.aka ? `${v.aka}  ·  ${v.sig}` : v.sig,
        detail: v.doc,
        name: v.name,
      });
    }
    for (const t of this.types) {
      out.push({ label: `$(symbol-class) ${t.name}`, description: t.common ? `${t.common}  ·  type` : "type", detail: plain(t.doc), name: t.name });
    }
    for (const w of this.words) {
      out.push({ label: `$(symbol-keyword) ${w.name}`, description: w.kind, detail: plain(w.means), name: w.name });
    }
    return out;
  }

  /** The search: by name, by what other languages call it, or by what it does. */
  async search() {
    const pick = await vscode.window.showQuickPick(this.items(), {
      title: "Weave vocabulary — try a name, “map”, “fold”, “dict”, or what you want to do",
      matchOnDescription: true,
      matchOnDetail: true,
      placeHolder: "bend, sift, braid… or map, filter, reduce…",
    });
    if (pick) this.card(pick.name);
  }

  /** The cheat sheet: the shape a puzzle has, and the verbs for it. */
  async whichVerb() {
    const items = this.puzzles.map((r) => ({ label: plain(r.says), description: plain(r.reach), detail: r.section, row: r }));
    const pick = await vscode.window.showQuickPick(items, {
      title: "Which verb does this puzzle need?",
      placeHolder: "shortest path, count matches, a billion steps, intervals…",
      matchOnDescription: true,
      matchOnDetail: true,
    });
    if (!pick) return;
    const names = [...pick.row.reach.matchAll(/`([a-z][\w]*)/g)].map((m) => m[1]).filter((n) => this.lookup(n));
    if (names.length === 1) this.card(names[0]);
    else if (names.length) {
      const which = await vscode.window.showQuickPick(
        names.map((n) => ({ label: n, description: (this.lookup(n) || {}).sig || "" })),
        { title: plain(pick.row.says) },
      );
      if (which) this.card(which.label);
    }
  }

  /** A card for the word under the cursor. */
  async cardAtCursor() {
    const ed = vscode.window.activeTextEditor;
    if (!ed) return;
    const range = ed.document.getWordRangeAtPosition(ed.selection.active, /[A-Za-z_][\w]*/);
    const word = range ? ed.document.getText(range) : "";
    if (word && this.lookup(word)) {
      this.card(word);
      return;
    }
    if (word) {
      const go = await vscode.window.showInformationMessage(`\`${word}\` is not built in — it is one of this program's names.`, "Go to Definition");
      if (go) vscode.commands.executeCommand("editor.action.revealDefinition");
      return;
    }
    this.search();
  }

  card(name) {
    const e = this.lookup(name);
    if (!e) return;
    if (!this.panel) {
      this.panel = vscode.window.createWebviewPanel("weave.card", "Weave: " + name, { viewColumn: vscode.ViewColumn.Beside, preserveFocus: true }, { enableScripts: true, enableFindWidget: true });
      this.panel.onDidDispose(() => (this.panel = null));
      this.panel.webview.onDidReceiveMessage((m) => {
        if (m.open) this.card(m.open);
        if (m.insert) {
          const ed = vscode.window.visibleTextEditors.find((x) => x.document.languageId === "weave");
          if (ed) ed.insertSnippet(new vscode.SnippetString(m.insert), ed.selection.active);
        }
        if (m.docs && this.docsSite) this.docsSite.open(m.docs);
      });
    }
    this.panel.title = "Weave: " + name;
    this.panel.webview.html = this.html(e);
    this.panel.reveal(vscode.ViewColumn.Beside, true);
  }

  html(e) {
    const nonce = Math.random().toString(36).slice(2);
    const known = new Set([...this.verbs.map((v) => v.name), ...this.types.map((t) => t.name), ...this.words.map((w) => w.name)]);
    const md = (s) => inline(s, known);
    let body = "";
    const anchor = e.kind === "verb" ? `v-${e.name}` : e.kind === "type" ? `t-${e.name}` : e.kind === "constructor" ? `t-${e.owner}` : `w-${e.name}`;
    body += `<h1><code>${esc(e.name)}</code> <span class="kind">${esc(e.kind)}</span>${e.aka ? `<span class="aka">${esc(e.aka)}</span>` : ""}${e.common ? `<span class="aka">${esc(e.common)}</span>` : ""}</h1>`;
    if (e.sig) body += `<pre class="sig">${esc(e.name)} :: ${esc(e.sig)}</pre>`;
    if (e.kind === "type" && e.shape && /->|,/.test(e.shape)) body += `<pre class="sig">${esc(e.shape)}</pre>`;
    if (e.module) body += `<p class="note">Needs <code>daes ${esc(e.module)}</code> at the top of the file.</p>`;
    if (e.doc) body += `<p>${md(e.doc)}</p>`;
    if (e.means) body += `<p>${md(e.means)}</p>`;
    if (e.ctors && e.ctors.length) {
      body += `<h2>Built with</h2><ul>${e.ctors.map((c) => `<li><code>${esc(c.name)} :: ${esc(c.sig)}</code> — ${md(c.doc)}</li>`).join("")}</ul>`;
    }
    if (e.kind === "constructor") body += `<p class="note">A <a href="#" data-open="${esc(e.owner)}">${esc(e.owner)}</a>.</p>`;
    if (e.example) body += `<h2>Example</h2><pre class="ex">${esc(e.example)}</pre>`;
    if (e.for && e.for.length) body += `<h2>Reach for it when</h2><ul>${e.for.map((f) => `<li>${md(f)}</li>`).join("")}</ul>`;
    body += `<p class="actions"><button data-insert="${esc(e.name)}">Insert <code>${esc(e.name)}</code></button> <button data-docs="reference.html#${esc(anchor)}">Open in the docs</button></p>`;
    return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-${nonce}';">
<style>
body{font-family:var(--vscode-font-family);font-size:var(--vscode-font-size);color:var(--vscode-foreground);padding:0 20px 24px;line-height:1.55;max-width:760px}
h1{font-size:1.5em;font-weight:600;margin:18px 0 10px;display:flex;gap:10px;align-items:baseline;flex-wrap:wrap}
h2{font-size:1.05em;margin:22px 0 6px;color:var(--vscode-descriptionForeground);text-transform:uppercase;letter-spacing:.04em}
code,pre{font-family:var(--vscode-editor-font-family);font-size:var(--vscode-editor-font-size)}
pre{background:var(--vscode-textCodeBlock-background);padding:10px 12px;border-radius:6px;overflow:auto;white-space:pre-wrap}
p code,li code{background:var(--vscode-textCodeBlock-background);padding:1px 4px;border-radius:4px}
.kind{font-size:.6em;color:var(--vscode-descriptionForeground);font-weight:400}
.aka{font-size:.6em;font-weight:400;padding:1px 8px;border-radius:10px;background:var(--vscode-badge-background);color:var(--vscode-badge-foreground)}
.note{color:var(--vscode-descriptionForeground)}
a{color:var(--vscode-textLink-foreground);text-decoration:none;cursor:pointer}
button{background:var(--vscode-button-secondaryBackground);color:var(--vscode-button-secondaryForeground);border:0;padding:5px 12px;border-radius:3px;cursor:pointer;font:inherit;margin-right:6px}
button:hover{background:var(--vscode-button-secondaryHoverBackground)}
.actions{margin-top:24px}
</style></head><body>${body}
<script nonce="${nonce}">
const vscode = acquireVsCodeApi();
document.addEventListener("click", (ev) => {
  const t = ev.target.closest("[data-open],[data-insert],[data-docs]");
  if (!t) return;
  ev.preventDefault();
  if (t.dataset.open) vscode.postMessage({ open: t.dataset.open });
  if (t.dataset.insert) vscode.postMessage({ insert: t.dataset.insert });
  if (t.dataset.docs) vscode.postMessage({ docs: t.dataset.docs });
});
</script></body></html>`;
  }
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
}

/** Inline Markdown: code spans (linked when they name a word), bold, emphasis. */
function inline(s, known) {
  const parts = String(s).split(/(`[^`]+`)/);
  return parts
    .map((p) => {
      if (p.startsWith("`") && p.endsWith("`") && p.length > 1) {
        const code = p.slice(1, -1);
        const head = /^[A-Za-z_]\w*$/.test(code) && known.has(code) ? code : null;
        return head ? `<a href="#" data-open="${esc(head)}"><code>${esc(code)}</code></a>` : `<code>${esc(code)}</code>`;
      }
      return esc(p).replace(/\*\*([^*]+)\*\*/g, "<b>$1</b>").replace(/(^|[^\w])\*([^*]+)\*(?!\w)/g, "$1<i>$2</i>");
    })
    .join("");
}

/** Markdown down to plain text, for a quick pick's one line. */
function plain(s) {
  return String(s || "").replace(/\*\*/g, "").replace(/`/g, "");
}

module.exports = { Vocabulary, inline, plain };
