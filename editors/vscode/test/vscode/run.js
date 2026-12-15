// Runs the extension inside a real VS Code, downloaded for the purpose, against
// a puzzle folder made up for the run. Set WEAVE to the compiler to use.
//
//   WEAVE=/path/to/weave npm run test:vscode      (on Linux, under xvfb-run)
//
// WEAVE_EXTENSION=dir runs it against another copy of the extension instead of
// this folder: the `extension/` folder of an unzipped weave.vsix, to check that
// the packaged file has everything it needs.
"use strict";

const fs = require("fs");
const os = require("os");
const path = require("path");
const cp = require("child_process");
const { runTests } = require("@vscode/test-electron");

async function main() {
  const weave = process.env.WEAVE || "weave";
  if (cp.spawnSync(weave, ["version"]).status !== 0) {
    console.error(`no weave compiler at ${weave}: set WEAVE`);
    process.exit(1);
  }
  const ws = fs.mkdtempSync(path.join(os.tmpdir(), "weave-vscode-ws-"));
  const day = path.join(ws, "2024", "1");
  fs.mkdirSync(day, { recursive: true });
  fs.mkdirSync(path.join(ws, ".vscode"));
  fs.writeFileSync(
    path.join(ws, ".vscode", "settings.json"),
    JSON.stringify({ "weave.path": path.resolve(weave), "weave.aoc.autoInput": false, "weave.trace.delayMs": 200 }, null, 2),
  );
  fs.writeFileSync(
    path.join(day, "w.weave"),
    ["depths is Source through lines as earth as otherwise 0", "", "climbs xs is xs through pairs through count (lt latter former)", "", "climbs depths", "", "depths through windows 3 as sum through climbs", ""].join("\n"),
  );
  fs.writeFileSync(path.join(day, "in"), "1\n2\n3\n2\n5\n");
  fs.writeFileSync(path.join(day, "test"), "199\n200\n208\n210\n200\n207\n240\n269\n260\n263\n");
  fs.writeFileSync(path.join(day, "expect"), "1: 7\n2: 5\n");
  fs.writeFileSync(path.join(ws, "broken.weave"), "x is add 1\n\ny is x through nosuchverb\n\ny\n");
  fs.writeFileSync(path.join(ws, "notes.md"), "# Notes\n\n```input\n3\n4\n```\n\n```weave\nn is Source through earths through sum\n\nn\n```\n");

  try {
    await runTests({
      version: process.env.VSCODE_VERSION || "stable",
      extensionDevelopmentPath: path.resolve(process.env.WEAVE_EXTENSION || path.resolve(__dirname, "../..")),
      extensionTestsPath: path.resolve(__dirname, "suite.js"),
      launchArgs: [ws, "--disable-extensions", "--disable-workspace-trust", "--skip-welcome", "--skip-release-notes"],
      extensionTestsEnv: { WEAVE_TEST_WS: ws },
    });
  } finally {
    fs.rmSync(ws, { recursive: true, force: true });
  }
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
