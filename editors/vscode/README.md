# Weave for VS Code

Everything for writing [Weave](https://github.com/malleum/weave) in VS Code:

- **Errors as you type**, from the compiler itself, with its hints.
- **Every line's value** at the end of the line, worked out from your input as
  you type. Functions show their type. `⧖` means it ran out of time, `⊘` out of
  memory, `⊠` it crashed.
- **Hover** for any type, and for a built-in: what it does, an example, and its
  names in other languages.
- **Completion** that also knows other languages: type `map`, get `bend`.
- **Go to definition** (`F12`), **references** (`Shift+F12`), **rename** (`F2`),
  the **outline**, **inlay types**, **formatting** with `weave fmt`.
- **Run** (`Ctrl+Alt+Enter`), switch between the real input and the sample
  (`Ctrl+Alt+I`), test against `.in`/`.out` files, and **watch every call** of
  a function (`Ctrl+Alt+W`).
- **Find any word** by name, by what it does, or by its name elsewhere
  (`Ctrl+Alt+V`). Get the full card for the word under the cursor
  (`Ctrl+Alt+K`).
- **Advent of Code**: open a day, fetch the input and the problem, check
  against the example (`Ctrl+Alt+C`), and submit (`Ctrl+Alt+S`). It checks the
  example first and refuses answers already known to be wrong.
- ` ```weave ` blocks in **Markdown** are highlighted, checked and traced.
- About twenty **snippets**.

On a Mac, `Ctrl+Alt` is `Cmd+Alt`.

## Setup

1. Install `weave`, with Go 1.24+ and clang: `make build` in the weave
   repository, then put `bin/weave` on your `PATH`. Or set `weave.path` to it.
2. Install this extension from `weave.vsix`: **Extensions → … → Install from
   VSIX…**, or `code --install-extension weave.vsix`. To build the file:
   `make vscode` in the weave repository (needs Node.js 18+).
3. On NixOS, use the flake instead: it builds `weave` and this extension
   (`vscode-weave`), already pointed at each other. The guide below shows how.
4. For Advent of Code, run **Advent of Code: Set the Session Cookie…** once.

The full guide, with Windows (WSL), NixOS, every command and every setting, is
[docs/editors.md](https://github.com/malleum/weavelang/blob/main/docs/editors.md).

## Developing the extension

Plain JavaScript, no build step. `npm ci`, then:

- `npm test` runs the unit tests. Set `WEAVE` to a weave binary.
- `npm run test:grammar` runs the grammar tests.
- `npm run test:vscode` runs the integration tests in a real VS Code. On a
  machine with no display, wrap it in `xvfb-run -a`.

`syntaxes/weave.tmLanguage.json` and `data/words.json` are generated from the
compiler's tables: run `make editors` after changing a verb or keyword. A Go
test fails if they are stale.
