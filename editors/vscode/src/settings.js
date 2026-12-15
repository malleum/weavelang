// @ts-check
// The extension's settings, read in one place.
"use strict";

const vscode = require("vscode");

function get() {
  const c = vscode.workspace.getConfiguration("weave");
  return {
    path: c.get("path", "weave"),
    languageServer: {
      enable: c.get("languageServer.enable", true),
      markdown: c.get("languageServer.markdown", true),
    },
    trace: {
      enable: c.get("trace.enable", true),
      when: c.get("trace.when", "type"),
      delayMs: c.get("trace.delayMs", 600),
      timeoutMs: c.get("trace.timeoutMs", 5000),
      memoryMb: c.get("trace.memoryMb", 4096),
      maxWidth: c.get("trace.maxWidth", 100),
    },
    inputs: {
      input: c.get("input", "in"),
      testInputs: c.get("testInputs", ["test", "test.txt", "example", "example.txt", "small", "small.txt"]),
      inputPatterns: c.get("inputPatterns", ["*.txt", "*.in", "*.input", "input*"]),
      test2: "test2",
      expect: "expect",
    },
    runTimeoutMs: c.get("run.timeoutMs", 0),
    codeLens: c.get("codeLens", true),
    aoc: {
      enable: c.get("aoc.enable", true),
      autoInput: c.get("aoc.autoInput", true),
      sessionFile: c.get("aoc.sessionFile", ""),
      contact: c.get("aoc.contact", ""),
      checkBeforeSubmit: c.get("aoc.checkBeforeSubmit", true),
      checkOnSave: c.get("aoc.checkOnSave", true),
      root: c.get("aoc.root", ""),
      layout: c.get("aoc.layout", "{year}/{day}"),
      fileName: c.get("aoc.fileName", "w.weave"),
      template: c.get("aoc.template", ["# {year} day {day}", "", "input is Source through lines", "", "input through len", "", "input through len"]),
    },
  };
}

module.exports = { get };
