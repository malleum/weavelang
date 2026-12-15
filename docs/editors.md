# Editors

Weave has full editor support in **VS Code** and **Neovim**. Both editors call
the compiler for everything: errors, types, formatting and the values shown
beside each line. That means you need `weave` itself first, and that the
editor and `weave check` always agree.

- [Install weave](#install-weave)
- [NixOS](#nixos): weave and the VS Code extension from the flake
- [VS Code](#vs-code): [install](#install-the-extension),
  [first program](#a-first-program), [what it does](#what-it-does),
  [Advent of Code](#advent-of-code), [settings](#settings),
  [when something is wrong](#when-something-is-wrong)
- [Neovim](#neovim)

## Install weave

You need **Go 1.24 or newer** and **clang**.

| system | how |
|---|---|
| macOS | `xcode-select --install` gives you clang. Get Go from <https://go.dev/dl/> or with `brew install go`. |
| Linux | `sudo apt install clang` (or your distribution's package). If the packaged Go is older than 1.24, get Go from <https://go.dev/dl/>. |
| Windows | Use WSL: `wsl --install` in PowerShell, then follow the Linux steps inside Ubuntu. Weave is built and tested on Linux and macOS. |
| NixOS, or Nix | Use the flake instead, for weave and the extension: see [NixOS](#nixos). |

Then build weave and put it on your `PATH`:

```sh
git clone https://github.com/malleum/weavelang weave
cd weave
make build                        # -> bin/weave
sudo cp bin/weave /usr/local/bin/ # or: export PATH="$PWD/bin:$PATH" in your shell's rc file
weave version
```

To check that the compiler and clang work, save this as `first.weave`:

```weave
nums is Source through lines as earth as otherwise 0

nums through sum
nums through pairs through count (lt latter former)
```

and run it with five numbers as input:

```sh
$ printf '3\n1\n4\n1\n5\n' | weave run first.weave
14
2
```

The first answer is the sum. The second counts how often a number is bigger
than the one before it.

## NixOS

The repository is a flake, and it builds both halves:

- `weave`, the compiler, with clang wrapped in, so nothing else has to be
  installed;
- `vscode-weave`, the VS Code extension, already pointed at that compiler, so
  there is no setting to make.

**To try weave first**, without installing anything:

```sh
nix run github:malleum/weavelang -- version
nix shell github:malleum/weavelang   # a shell with weave on PATH
```

**In your system configuration**, add the flake as an input, and pass
`inputs` to your modules (`specialArgs = { inherit inputs; };`):

```nix
# flake.nix
inputs.weave.url = "github:malleum/weavelang";
```

Then install the compiler and a VS Code that has the extension:

```nix
# configuration.nix
{ pkgs, inputs, ... }:

let
  weave = inputs.weave.packages.${pkgs.stdenv.hostPlatform.system};
in
{
  environment.systemPackages = [
    weave.weave
    (pkgs.vscode-with-extensions.override {
      vscodeExtensions = [ weave.vscode-weave ];
    })
  ];

  # VS Code itself is unfree. Not needed for VSCodium.
  nixpkgs.config.allowUnfree = true;
}
```

For VSCodium, add `vscode = pkgs.vscodium;` inside the override.
`vscode-with-extensions` fixes the set of extensions, so put any others in the
same list, from `pkgs.vscode-extensions`.

**With home-manager**, other extensions can still be installed from the
Marketplace as usual:

```nix
# home.nix
{ pkgs, inputs, ... }:

let
  weave = inputs.weave.packages.${pkgs.stdenv.hostPlatform.system};
in
{
  home.packages = [ weave.weave ];

  programs.vscode = {
    enable = true;
    profiles.default.extensions = [ weave.vscode-weave ];
    # home-manager before 25.05: extensions = [ weave.vscode-weave ];
  };
}
```

Rebuild (`sudo nixos-rebuild switch` or `home-manager switch`), and open a
`.weave` file. **To update**, run `nix flake update weave` in your
configuration and rebuild.

**Without touching your configuration**, the `.vsix` works on NixOS too, with
VS Code from nixpkgs. Put weave on your `PATH` with
`nix profile install github:malleum/weavelang`, then install `weave.vsix` as
below. To build the `.vsix` yourself, `nix develop` in a clone gives Go, clang
and Node.js, and `make vscode` does the rest.

## VS Code

The extension is in [`editors/vscode/`](../editors/vscode). It is not on the
Marketplace, so you install it from a file: `weave.vsix`.

### Install the extension

**If someone sent you `weave.vsix`**, install it either way:

- In VS Code: open the Extensions view (`Ctrl+Shift+X`), click the `…` menu at
  its top, choose **Install from VSIX…**, and pick the file.
- From a terminal: `code --install-extension weave.vsix`

**To build the file yourself**, you also need Node.js 18 or newer. In the weave
repository:

```sh
make vscode                                        # -> editors/vscode/weave.vsix
code --install-extension editors/vscode/weave.vsix
```

`make vscode` is `cd editors/vscode && npm ci && npm run package`.

**To update**, build or fetch the new `weave.vsix` and install it the same way,
then run **Developer: Reload Window**. **To remove it**, uninstall *Weave*
from the Extensions view.

**On Windows with WSL**, install VS Code on Windows with its *WSL* extension.
Open your folder from inside WSL (`code .` in the Ubuntu shell), then install
`weave.vsix` there: run `code --install-extension weave.vsix` from the WSL
shell, or use **Install from VSIX…** while the window is connected to WSL. The
extension runs in WSL, next to the compiler.

If `weave` is on your `PATH`, or the extension came from the flake, there is
nothing to set up. If it is not, set
**`weave.path`** to the binary's full path (Settings, search for *weave path*),
which is the file `make build` made in your weave checkout.

### A first program

Open a folder, create `first.weave` with the program above, and save
`3 1 4 1 5` one per line as `in` next to it. Within a second:

- Each line shows its value at the end: `nums` shows `[3 1 4 1 5]`, and the two
  answers show `14` and `2`.
- `Ctrl+Alt+Enter` runs the program, and the answers appear in the *Weave*
  output panel. *Run* also appears above the first answer.
- Hover `pairs` to see its type and what it does, with an example.
- Change `sum` to `summ`: the error appears as you type, with a hint.

### What it does

**As you type**

| | |
|---|---|
| Errors | The compiler's own errors and hints, as you type. ` ```weave ` blocks in Markdown are checked too. |
| Values beside lines | Each definition's value shows at the end of its line, worked out from the input file. A function shows its inferred type. Inside a function body, a line shows the first value it held. Hover a value to see all of it. |
| Cut marks | `⧖` ran out of time, `⊘` asked for too much memory, `⊠` crashed (nearly always recursion with no base case). The rest of the file still runs. |
| Hover | The inferred type of anything. For a built-in: what it does, an example, and its names in other languages. |
| Completion | Your definitions and every built-in, with signatures. Names from other languages work too: type `map` and pick `map → bend`, and `bend` is written. |
| Signature help | The verb's arguments while you apply it. |
| Quick fixes | `Ctrl+.` on a name from another language replaces it with the Weave word. |
| Navigation | `F12` go to definition, `Shift+F12` all references, `F2` rename (every use, and only those), `Ctrl+Shift+O` the outline of types and definitions. The word under the cursor is highlighted everywhere it is used. |
| Inlay types | `:: type` after each definition that has no signature written. |
| Formatting | **Format Document** (`Shift+Alt+F`; `Ctrl+Shift+I` on Linux) runs `weave fmt`. Turn on `editor.formatOnSave` to format on every save. |
| Snippets | `day` (a new puzzle), `ward`, `glimpse`, `type`, `fn`, `record`, and about fifteen more. Type a prefix, then `Tab`. |

**Running**

| key | command (**Weave:** in the command palette) |
|---|---|
| `Ctrl+Alt+Enter` | **Run** — the answers go to the *Weave* output panel |
| | **Run in Terminal** — for a program that prints a lot, or loops |
| | **Run with Input File…** — any file, once |
| `Ctrl+Alt+I` | **Switch Between the Real Input and the Sample** — the values beside the lines follow |
| | **Choose the Input File…** |
| | **Test Against the .in/.out Files** — `weave test` on this program |
| `Ctrl+Alt+W` | **Watch Each Call of This Function** — a table of every call to the function under the cursor: its arguments and what it gave back |
| | **Show Every Line's Value Now**, **Toggle Values Beside Lines** |

The input is the file named `in` next to the program. If there is none, it is
the largest file there that looks like an input. The sample is the first of
`test`, `test.txt`, `example` or `small` that exists. The status bar shows
which file is being read; click it to switch. On a Mac, every `Ctrl+Alt` is `Cmd+Alt`.

**Finding a word**

| key | command |
|---|---|
| `Ctrl+Alt+V` | **Find a Verb, Type or Keyword…** — search every word by name, by what it does, or by its name in another language (`filter`, `groupBy`, `HashMap`) |
| `Ctrl+Alt+K` | **Explain the Word Under the Cursor** — the full card: type, description, example, related words |
| | **Which Verb Does This Puzzle Need?** — from a puzzle's shape (“count the ways”, “shortest path”) to the verbs for it |
| | **Open the Docs Site** — starts `weave docs` and opens it in your browser: the reference, the tutorials, and examples you can edit, run and trace |

**Markdown.** In a `.md` file, ` ```weave ` blocks are highlighted, checked,
and traced. A ` ```input ` block just before one is its input. Notes and
working can sit in the same file.

### Advent of Code

A program in a folder named like `2024/1/` is treated as that day's puzzle:
year, then day.

**Set your session cookie once.** Log in at adventofcode.com. Open your
browser's developer tools and find the `session` cookie for adventofcode.com
(*Application → Cookies* in Chrome, *Storage → Cookies* in Firefox). Copy its
value, then run **Advent of Code: Set the Session Cookie…** and paste it. VS
Code keeps it in your system keychain, not in a file. The site asks tools to
say who is using them, so also set **`weave.aoc.contact`** to your email or a
repository URL.

Then:

| key | command (**Advent of Code:**) |
|---|---|
| | **Open a Day…** — makes `YEAR/DAY/w.weave` from a template, opens it, and fetches the input and the problem. A puzzle that is not out yet is fetched the moment it unlocks. **Next Day** and **Previous Day** step through the days. |
| | **Fetch the Input** — automatic when a day's program is opened and `in` is not there yet |
| `Ctrl+Alt+P` | **Show the Problem** — the puzzle text, beside your program. A right answer fetches it again, so part two appears. |
| | **Use the Selection as the Example Input** — select the example in the problem and save it as `test` |
| | **Set the Example's Answer…** — saved in `expect` |
| `Ctrl+Alt+C` | **Check Against the Example** — runs on `test` and compares with `expect` |
| `Ctrl+Alt+S` | **Submit This Part** — runs on the real input, checks the example first, asks before sending, and refuses an answer already known to be wrong |
| | **What Has Been Sent, and the Wait** — every answer sent so far, what the site said, and how long until you can send again |

Each answer line shows `✓` or `✗` against the example once there is an
`expect`, and `★` once the site has accepted it. *Check example* and *Submit*
also appear above the answers.

### Settings

The ones worth knowing (search for *weave* in Settings for all of them):

| setting | default | |
|---|---|---|
| `weave.path` | `weave` | The compiler |
| `weave.trace.when` | `type` | `type`: values follow your typing. `save`: only on save. |
| `weave.trace.delayMs` | `600` | How long after the last keystroke |
| `weave.trace.timeoutMs` | `5000` | When a definition shows `⧖` |
| `weave.input` | `in` | The input file's name |
| `weave.testInputs` | `test`, `example`, … | The sample's possible names |
| `weave.codeLens` | `true` | *Run*, *Check* and *Submit* above the answers |
| `weave.aoc.contact` | | Your contact, sent to adventofcode.com |
| `weave.aoc.checkBeforeSubmit` | `true` | Hold back an answer when the example comes out wrong |
| `weave.aoc.template` | | The program a new day starts with |

The colours of the values are `weave.traceForeground`, `weave.traceOk` and
`weave.traceBad`. Change them under `workbench.colorCustomizations`.

### When something is wrong

- **“could not start the language server”**: VS Code cannot find `weave`. Set
  `weave.path`, then run **Weave: Restart the Language Server**. GUI apps on
  macOS do not see your shell's `PATH`, so a full path is the reliable fix.
- **Run fails with a clang error**: clang is not installed or not on `PATH`.
  `clang --version` in a terminal should work.
- **No values beside lines**: check that the input file exists (the status bar
  names it) and that `weave.trace.enable` is on. A file with errors shows
  values for the definitions that check.
- **Anything else**: the *Weave* output panel logs what was run and what the
  language server said.

## Neovim

[weave.nvim](../weave.nvim/README.md) does the same work in Neovim:

- values at the ends of lines;
- run and test;
- the vocabulary cards;
- the Advent of Code commands (`:AocInput`, `:AocSubmit`, …).

The language server is `weave lsp` and the grammar is
[tree-sitter-weave](../tree-sitter-weave). With Nix,
[nixvim.md](nixvim.md) wires all four up in about thirty lines.
