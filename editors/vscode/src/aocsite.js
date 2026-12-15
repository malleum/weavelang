// @ts-check
// Advent of Code, from inside the editor: fetch the input, read the problem,
// check the examples, submit, and open the next day.
//
// The session cookie is a credential, so it is kept where credentials go: in
// VS Code's secret storage (Advent of Code: Set the Session Cookie), or in a
// file the settings name, or in `advent_of_code/.session` at the top of the
// repository — never in a setting, which ends up committed.
"use strict";

const vscode = require("vscode");
const fs = require("fs");
const https = require("https");
const path = require("path");
const aoc = require("./aoc");
const proc = require("./proc");
const inputs = require("./inputs");
const examples = require("./examples");
const settings = require("./settings");

const HOST = "https://adventofcode.com";
const SECRET = "weave.aoc.session";

class Site {
  /** @param {vscode.ExtensionContext} context */
  constructor(context, tracer, log) {
    this.context = context;
    this.tracer = tracer;
    this.log = log;
    /** @type {{year:number, day:number, timer: NodeJS.Timeout} | null} */
    this.waiting = null;
    this.fetching = new Set();
  }

  say(msg) {
    vscode.window.setStatusBarMessage("aoc: " + msg, 6000);
    this.log.appendLine("aoc: " + msg);
  }

  warn(msg, ...actions) {
    this.log.appendLine("aoc: " + msg);
    return vscode.window.showWarningMessage("Advent of Code: " + msg, ...actions);
  }

  /** The puzzle the active editor's file belongs to, or a warning. */
  puzzle(uri) {
    const doc = uri ? null : vscode.window.activeTextEditor && vscode.window.activeTextEditor.document;
    const file = uri ? uri.fsPath : doc && doc.uri.scheme === "file" ? doc.uri.fsPath : null;
    const p = file ? aoc.puzzleOf(file) : null;
    if (!p) {
      this.warn("cannot tell which puzzle this is: put the program in a folder like `2024/5/`.");
      return null;
    }
    return { ...p, file };
  }

  // ---------------------------------------------------------------- session

  async session(dir) {
    const stored = await this.context.secrets.get(SECRET);
    if (stored) return { cookie: stored.trim() };
    const cfg = settings.get().aoc;
    let file = cfg.sessionFile;
    if (file && (file === "~" || file.startsWith("~/"))) file = path.join(require("os").homedir(), file.slice(1));
    if (!file) {
      const top = gitTop(dir);
      if (top) file = path.join(top, "advent_of_code", ".session");
    }
    if (file) {
      try {
        const text = fs.readFileSync(file, "utf8").trim();
        if (text) return { cookie: text };
        return { error: `${file} is empty` };
      } catch {}
    }
    return { error: "no session cookie: run “Advent of Code: Set the Session Cookie”" };
  }

  async setSession() {
    const value = await vscode.window.showInputBox({
      title: "Advent of Code session cookie",
      prompt: "Sign in at adventofcode.com, open the browser's developer tools, and copy the value of the `session` cookie. It is kept in VS Code's secret storage.",
      password: true,
      ignoreFocusOut: true,
      validateInput: (v) => (/^[0-9a-f]{20,}$/i.test(v.trim()) ? null : "a session cookie is a long run of hex digits"),
    });
    if (!value) return;
    await this.context.secrets.store(SECRET, value.trim());
    this.say("session cookie saved");
  }

  async clearSession() {
    await this.context.secrets.delete(SECRET);
    this.say("session cookie forgotten");
  }

  // ---------------------------------------------------------------- requests

  request(url, cookie, post) {
    const cfg = settings.get().aoc;
    const agent = "weave-vscode (+https://github.com/malleum/weave)" + (cfg.contact ? ` contact: ${cfg.contact}` : "");
    return new Promise((resolve) => {
      const headers = { "User-Agent": agent };
      if (cookie) headers.Cookie = "session=" + cookie;
      if (post) {
        headers["Content-Type"] = "application/x-www-form-urlencoded";
        headers["Content-Length"] = Buffer.byteLength(post);
      }
      const req = https.request(url, { method: post ? "POST" : "GET", headers, timeout: 20000 }, (res) => {
        const chunks = [];
        res.on("data", (c) => chunks.push(c));
        res.on("end", () => {
          const body = Buffer.concat(chunks).toString("utf8");
          if (res.statusCode && res.statusCode >= 400) resolve({ error: `the site answered ${res.statusCode}: ${body.trim().slice(0, 200)}` });
          else resolve({ body });
        });
      });
      req.on("timeout", () => req.destroy(new Error("no answer in 20 seconds")));
      req.on("error", (e) => resolve({ error: e.message }));
      if (post) req.write(post);
      req.end();
    });
  }

  url(p, tail = "") {
    return `${HOST}/${p.year}/day/${p.day}${tail}`;
  }

  // ---------------------------------------------------------------- input

  /** Fetches the input beside the program, once: it never changes. */
  async input(p, quiet) {
    const s = settings.get();
    const out = path.join(p.dir, s.inputs.input || "in");
    if (fs.existsSync(out)) {
      if (!quiet) this.say(`the input is already at ${path.basename(out)}`);
      return;
    }
    const left = aoc.lockedFor(p);
    if (left > 0) {
      if (!quiet) this.warn(`${p.year} day ${p.day} opens in ${aoc.clock(left)}`);
      return;
    }
    if (this.fetching.has(out)) return;
    const { cookie, error } = await this.session(p.dir);
    if (!cookie) {
      if (!quiet) this.warn(error || "no session cookie", "Set the Session Cookie").then((a) => a && this.setSession());
      return;
    }
    this.fetching.add(out);
    try {
      this.say(`fetching ${p.year} day ${p.day}…`);
      const res = await this.request(this.url(p, "/input"), cookie);
      if (!res.body) {
        this.warn("could not fetch the input: " + res.error);
        return;
      }
      fs.writeFileSync(out, res.body);
      this.say(`${p.year} day ${p.day}: ${res.body.length} bytes into ${path.basename(out)}`);
      this.tracer.rerunDir(p.dir);
    } finally {
      this.fetching.delete(out);
    }
  }

  // ---------------------------------------------------------------- problem

  names() {
    const s = settings.get().inputs;
    return { testInputs: s.testInputs, test2: s.test2, expect: s.expect };
  }

  /** Shows the problem beside the program, fetching it the first time. */
  async problem(p, opts = {}) {
    const out = path.join(p.dir, "problem.md");
    if (fs.existsSync(out) && !opts.force) {
      aoc.saveExamples(p.dir, fs.readFileSync(out, "utf8"), this.names());
      if (!opts.quiet) await this.show(out);
      return;
    }
    const left = aoc.lockedFor(p);
    if (left > 0) {
      if (!opts.quiet) this.warn(`${p.year} day ${p.day} opens in ${aoc.clock(left)}`);
      return;
    }
    const { cookie, error } = await this.session(p.dir);
    if (!cookie && !opts.quiet) this.say((error || "no session cookie") + " — fetching part one only");
    const res = await this.request(this.url(p), cookie || "");
    if (!res.body) {
      this.warn("could not fetch the problem: " + res.error);
      return;
    }
    const md = aoc.toMarkdown(res.body, p);
    fs.writeFileSync(out, md);
    const wrote = aoc.saveExamples(p.dir, md, this.names());
    if (wrote.length && !opts.quiet) this.say("from the example: " + wrote.join(", "));
    if (wrote.length) this.tracer.rerunDir(p.dir);
    if (!opts.quiet || opts.ifOpen) await this.show(out, opts.ifOpen);
  }

  async show(file, onlyIfOpen) {
    const uri = vscode.Uri.file(file);
    const open = vscode.window.tabGroups.all.some((g) =>
      g.tabs.some((t) => {
        const input = /** @type {any} */ (t.input);
        return input && input.uri && input.uri.toString() === uri.toString();
      }),
    );
    if (onlyIfOpen && !open) return;
    await vscode.commands.executeCommand("markdown.showPreviewToSide", uri);
  }

  // ---------------------------------------------------------------- check

  async check(p, only) {
    const s = settings.get();
    const res = await examples.check(proc.resolveWeave(s.path), p.file, only, s.inputs, s.trace.timeoutMs * 4);
    if (res.checked === 0) {
      this.warn("no example to check against. “Show the Problem” saves one when the problem has it, or select one and run “Use the Selection as the Example Input”.");
      return res;
    }
    const msg = res.lines.join(" · ");
    if (res.ok) vscode.window.showInformationMessage("Example: " + msg);
    else vscode.window.showWarningMessage("Example: " + msg);
    return res;
  }

  // ---------------------------------------------------------------- submit

  /** The answer for a part, from a run on the real input. */
  async answerFor(p, part) {
    const s = settings.get();
    const real = inputs.realInputFor(p.dir, s.inputs);
    if (!real) return { error: "there is no input to run on: “Fetch the Input” first" };
    const res = await proc.run(proc.resolveWeave(s.path), ["run", p.file], { cwd: p.dir, stdin: fs.readFileSync(real), timeoutMs: 5 * 60 * 1000 });
    if (res.error) return { error: res.error.message };
    if (res.code !== 0) return { error: examples.whyFailed(res, 5 * 60 * 1000) };
    const out = aoc.answersIn(res.stdout);
    if (out.length < part) return { error: `the program printed ${out.length} answer(s), so there is no part ${part}` };
    return { answer: out[part - 1] };
  }

  async submit(p, part, anyway) {
    const s = settings.get();
    const { left } = aoc.cooldownLeft(p.dir);
    if (left > 0 && !anyway) {
      this.warn(aoc.report(p.dir).join(" · "));
      return;
    }
    const { cookie, error } = await this.session(p.dir);
    if (!cookie) {
      this.warn(error || "no session cookie", "Set the Session Cookie").then((a) => a && this.setSession());
      return;
    }
    const doc = await vscode.workspace.openTextDocument(p.file);
    if (doc.isDirty) await doc.save();

    const got = await vscode.window.withProgress(
      { location: vscode.ProgressLocation.Notification, title: `Running part ${part} on the real input…`, cancellable: false },
      () => this.answerFor(p, part),
    );
    if (!got.answer) {
      this.warn(got.error || "no answer");
      return;
    }
    const answer = got.answer;
    const ruledOut = aoc.knownFalse(aoc.history(p.dir), part, answer);
    if (ruledOut && !anyway) {
      const pick = await this.warn(`part ${part}: ${answer} — ${ruledOut}.`, "Send It Anyway");
      if (pick !== "Send It Anyway") return;
    }
    const want = aoc.readExpect(p.dir, s.inputs.expect)[part];
    if (!anyway && s.aoc.checkBeforeSubmit && want && examples.exampleInputFor(p.dir, part, s.inputs)) {
      const res = await examples.check(proc.resolveWeave(s.path), p.file, part, s.inputs, s.trace.timeoutMs * 4);
      if (!res.ok) {
        if (want.sure) {
          const pick = await this.warn(`${res.lines.join(" · ")} — not sent.`, "Send It Anyway");
          if (pick !== "Send It Anyway") return;
        } else {
          this.say(res.lines.join(" · "));
        }
      }
    }
    const sure = await vscode.window.showInformationMessage(`Submit ${answer} for ${p.year} day ${p.day} part ${part}?`, { modal: true }, "Submit");
    if (sure !== "Submit") return;
    const res = await this.request(this.url(p, "/answer"), cookie, `level=${part}&answer=${encodeURIComponent(answer)}`);
    if (!res.body) {
      this.warn("could not submit: " + res.error);
      return;
    }
    const v = aoc.verdict(res.body);
    aoc.rememberSubmission(p.dir, v.wait, v.verdict, part, answer);
    const tail = v.wait > 0 ? `${aoc.clock(v.wait)} to wait` : "go on";
    if (v.verdict === "right") {
      vscode.window.showInformationMessage(`★ Part ${part}: ${answer} is right!`);
      await this.problem(p, { force: true, quiet: true, ifOpen: true });
    } else {
      this.warn(`part ${part}: ${answer} (${v.verdict}) — ${tail}`);
    }
    this.tracer.rerunDir(p.dir);
  }

  status(p) {
    const lines = aoc.report(p.dir);
    const stars = aoc.stars(p.dir);
    vscode.window.showInformationMessage(`${p.year} day ${p.day} ${"★".repeat(stars)}${"☆".repeat(2 - stars)} — ${lines.join(" · ")}`);
  }

  // ---------------------------------------------------------------- examples

  async sample(editor, part) {
    const p = this.puzzle(editor.document.uri);
    if (!p) return;
    const text = editor.document.getText(editor.selection);
    if (!text.trim()) {
      this.warn("select the example's lines first");
      return;
    }
    if (!part) {
      const pick = await vscode.window.showQuickPick(["Part one (and two, unless it has its own)", "Part two only"], { title: "Which part's example is this?" });
      if (!pick) return;
      part = pick.startsWith("Part two") ? 2 : 1;
    }
    const s = settings.get().inputs;
    const name = part === 2 ? s.test2 : s.testInputs[0] || "test";
    fs.writeFileSync(path.join(p.dir, name), text.replace(/\n?$/, "\n"));
    this.say(`${text.split("\n").length} line(s) into ${name}`);
    this.tracer.rerunDir(p.dir);
  }

  async expect(editor) {
    const p = this.puzzle(editor.document.uri);
    if (!p) return;
    const sel = editor.document.getText(editor.selection);
    const word = sel || editor.document.getText(editor.document.getWordRangeAtPosition(editor.selection.active, /[^\s]+/));
    const part = await vscode.window.showQuickPick(["1", "2"], { title: "Which part's example answer?" });
    if (!part) return;
    const answer = await vscode.window.showInputBox({ title: `Part ${part}'s example should give`, value: aoc.answerWord(word || "") });
    if (!answer) return;
    const s = settings.get().inputs;
    const want = aoc.readExpect(p.dir, s.expect);
    want[Number(part)] = { answer, sure: true };
    aoc.writeExpect(p.dir, want, s.expect);
    this.say(`part ${part}'s example should give ${answer}`);
    this.tracer.rerunDir(p.dir);
  }

  // ---------------------------------------------------------------- days

  root(from) {
    const cfg = settings.get().aoc;
    if (cfg.root) return cfg.root.replace(/^~(?=$|\/)/, require("os").homedir());
    const p = from ? aoc.puzzleOf(from) : null;
    if (p) {
      const parts = p.dir.split(path.sep);
      for (let i = parts.length - 1; i >= 0; i--) if (parts[i] === String(p.year)) return parts.slice(0, i).join(path.sep) || path.sep;
    }
    const ws = vscode.workspace.workspaceFolders;
    const start = from ? path.dirname(from) : ws && ws.length ? ws[0].uri.fsPath : process.cwd();
    const top = gitTop(start);
    if (top) return fs.existsSync(path.join(top, "advent_of_code")) ? path.join(top, "advent_of_code") : top;
    return start;
  }

  async day(args) {
    const ed = vscode.window.activeTextEditor;
    const from = ed && ed.document.uri.scheme === "file" ? ed.document.uri.fsPath : "";
    if (args === undefined) {
      args = await vscode.window.showInputBox({ title: "Open a day", prompt: "Empty for today (or the next day), `next`, `prev`, `5`, or `5 2019`" });
      if (args === undefined) return;
    }
    const which = aoc.whichDay(args, from);
    if ("error" in which) {
      this.warn(which.error);
      return;
    }
    const cfg = settings.get().aoc;
    const { dir, file } = aoc.dayPath(this.root(from), cfg.layout, cfg.fileName, which.year, which.day);
    fs.mkdirSync(dir, { recursive: true });
    if (!fs.existsSync(file)) fs.writeFileSync(file, aoc.template(cfg.template, which.year, which.day));
    await vscode.window.showTextDocument(vscode.Uri.file(file));
    const p = aoc.puzzleOf(file) || { year: which.year, day: which.day, dir };
    if (this.waiting) {
      clearTimeout(this.waiting.timer);
      this.waiting = null;
    }
    const left = aoc.lockedFor(p);
    if (left === 0) {
      await this.arrive(p, file);
      return;
    }
    // A puzzle not out yet is waited for: the files arrive the moment it is,
    // with nothing to do. Two seconds past the hour, since a request on the
    // stroke can reach the site before the puzzle does.
    if (left < 24 * 3600) {
      const timer = setTimeout(() => {
        this.waiting = null;
        vscode.window.showInformationMessage(`${p.year} day ${p.day} is out`);
        this.arrive(p, file);
      }, (left + 2) * 1000);
      this.waiting = { year: p.year, day: p.day, timer };
    }
    this.say(`${p.year} day ${p.day} opens in ${aoc.clock(left)}${left < 24 * 3600 ? "; the input and the problem will be fetched then" : ""}`);
  }

  async arrive(p, file) {
    const full = { ...p, file };
    await this.input(full, true);
    await this.problem(full, {});
  }

  /** On opening a puzzle's program: fetch its input if it is missing. */
  async opened(doc) {
    const cfg = settings.get().aoc;
    if (!cfg.enable || !cfg.autoInput || doc.uri.scheme !== "file" || doc.languageId !== "weave") return;
    const p = aoc.puzzleOf(doc.uri.fsPath);
    if (!p) return;
    const s = settings.get().inputs;
    if (fs.existsSync(path.join(p.dir, s.input || "in"))) return;
    const { cookie } = await this.session(p.dir);
    if (!cookie) return;
    await this.input({ ...p, file: doc.uri.fsPath }, true);
  }
}

/** The top of the git repository holding dir, or null. */
function gitTop(dir) {
  let d = dir;
  for (;;) {
    if (fs.existsSync(path.join(d, ".git"))) return d;
    const up = path.dirname(d);
    if (up === d) return null;
    d = up;
  }
}

module.exports = { Site, gitTop };
