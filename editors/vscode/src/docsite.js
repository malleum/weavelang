// @ts-check
// The docs site: `weave docs`, started once on a free port and opened in the
// browser, where every example runs and shows each line's value.
"use strict";

const vscode = require("vscode");
const cp = require("child_process");
const proc = require("./proc");
const settings = require("./settings");

class DocsSite {
  constructor(log) {
    this.log = log;
    this.child = null;
    /** @type {Promise<string|null> | null} */
    this.url = null;
  }

  start() {
    if (this.url) return this.url;
    this.url = new Promise((resolve) => {
      const weave = proc.resolveWeave(settings.get().path);
      let child;
      try {
        child = cp.spawn(weave, ["docs", "-port", "0"], { env: { ...process.env, NO_COLOR: "1" }, windowsHide: true });
      } catch (e) {
        resolve(null);
        return;
      }
      this.child = child;
      let seen = "";
      const timer = setTimeout(() => resolve(null), 15000);
      child.stdout.on("data", (b) => {
        seen += b.toString("utf8");
        const m = /(http:\/\/127\.0\.0\.1:\d+)/.exec(seen.replace(/\x1b\[[0-9;]*m/g, ""));
        if (m) {
          clearTimeout(timer);
          resolve(m[1] + "/");
        }
      });
      child.stderr.on("data", (b) => this.log.appendLine("weave docs: " + b.toString("utf8").trim()));
      child.on("error", (e) => {
        clearTimeout(timer);
        this.log.appendLine("weave docs: " + e.message);
        resolve(null);
      });
      child.on("exit", () => {
        this.child = null;
        this.url = null;
      });
    });
    return this.url;
  }

  async open(page = "") {
    const base = await this.start();
    if (!base) {
      vscode.window.showErrorMessage("Weave: `weave docs` did not start. Check that \"weave.path\" points at the compiler.");
      this.url = null;
      return;
    }
    await vscode.env.openExternal(vscode.Uri.parse(base + page));
  }

  dispose() {
    if (this.child) this.child.kill();
  }
}

module.exports = { DocsSite };
