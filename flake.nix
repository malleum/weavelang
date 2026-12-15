{
  description = "weave — a strict functional language for Advent of Code, compiled through C";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      # Kept dependency-free on purpose: no flake-utils, so `nix build` needs
      # nothing but nixpkgs.
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      # The system name is passed explicitly rather than read back off pkgs,
      # since `pkgs.system` is deprecated in favour of
      # `pkgs.stdenv.hostPlatform.system`.
      forAllSystems = f:
        nixpkgs.lib.genAttrs systems
          (system: f system nixpkgs.legacyPackages.${system});

      version = if self ? shortRev then self.shortRev else "dev";
    in
    {
      packages = forAllSystems (system: pkgs: rec {
        weave = pkgs.buildGoModule {
          pname = "weave";
          inherit version;
          src = ./.;

          # The compiler has no third-party Go dependencies.
          vendorHash = null;

          subPackages = [ "cmd/weave" ];

          ldflags = [ "-s" "-w" "-X" "main.version=${version}" ];

          nativeBuildInputs = [ pkgs.makeWrapper ];

          # The docs-server tests compile and run programs, which needs the
          # same C compiler the installed wrapper pins.
          nativeCheckInputs = [ pkgs.clang ];

          # `weave build` shells out to a C compiler, so pin clang onto the
          # wrapper's PATH rather than trusting whatever the user happens to
          # have installed.
          postInstall = ''
            wrapProgram $out/bin/weave \
              --prefix PATH : ${nixpkgs.lib.makeBinPath [ pkgs.clang ]}
          '';

          meta = with nixpkgs.lib; {
            description = "The Weave language compiler";
            homepage = "https://github.com/malleum/weave";
            license = licenses.mit;
            mainProgram = "weave";
            platforms = platforms.unix;
          };
        };

        # The tree-sitter grammar, built the way nixpkgs builds every other
        # one, so `pkgs.vimPlugins.nvim-treesitter.withPlugins` and nixvim's
        # `grammarPackages` can take it directly.
        #
        # `src/parser.c` is committed, so this needs no tree-sitter CLI: it is
        # the same two translation units the editor would compile.
        tree-sitter-weave = pkgs.tree-sitter.buildGrammar {
          language = "weave";
          inherit version;
          src = ./tree-sitter-weave;
          meta.description = "Weave grammar for tree-sitter";
        };

        # The Neovim plugin, as a vim plugin derivation, so nixvim's
        # `extraPlugins` and lazy.nvim's `dir` can both take it.
        weave-nvim = pkgs.vimUtils.buildVimPlugin {
          pname = "weave.nvim";
          inherit version;
          src = ./weave.nvim;
          meta.description = "Weave in Neovim: every definition's value beside its line";
        };

        # The VS Code extension, laid out the way nixpkgs lays out every other
        # one (share/vscode/extensions/<id>), so `vscode-with-extensions` and
        # home-manager's `programs.vscode` can take it. See docs/editors.md.
        #
        # Only the extension's runtime dependencies are fetched: the lock is
        # read by importNpmLock, which needs no hash kept in step with it, and
        # its dev entries (the test harness and the packager) are dropped.
        # `weave.path` defaults to this flake's compiler, which brings clang
        # with it, so nothing has to be on PATH.
        vscode-weave =
          let
            lib = nixpkgs.lib;
            root = ./editors/vscode;
            package = lib.importJSON (root + "/package.json");
            lock = lib.importJSON (root + "/package-lock.json");
          in
          pkgs.vscode-utils.buildVscodeExtension {
            pname = "weave";
            version = package.version;
            vscodeExtPublisher = package.publisher;
            vscodeExtName = package.name;
            vscodeExtUniqueId = "${package.publisher}.${package.name}";

            src = lib.fileset.toSource {
              inherit root;
              fileset = lib.fileset.unions (map (p: root + "/${p}") [
                "package.json"
                "package-lock.json"
                "README.md"
                "language-configuration.json"
                "src"
                "syntaxes"
                "snippets"
                "data"
                "media"
              ]);
            };
            sourceRoot = "source";

            npmDeps = pkgs.importNpmLock {
              package = removeAttrs package [ "devDependencies" ];
              packageLock = lock // {
                packages = lib.filterAttrs (_: p: !(p.dev or false))
                  (lock.packages // { "" = removeAttrs lock.packages."" [ "devDependencies" ]; });
              };
            };
            npmFlags = [ "--omit=dev" ];
            nativeBuildInputs = [ pkgs.nodejs pkgs.importNpmLock.npmConfigHook ];

            postPatch = ''
              substituteInPlace package.json \
                --replace-fail '"default": "weave",' '"default": "${weave}/bin/weave",'
            '';

            meta = {
              description = "Weave in VS Code: errors, every line's value, run and test, Advent of Code";
              license = nixpkgs.lib.licenses.mit;
            };
          };

        # Everything mvim (github:malleum/nixos, mvim/) needs for Weave, shaped
        # like a runtimepath directory: the plugin, the grammar under the name
        # neovim looks it up by, and a server config. Named on $MVIM_RTP by the
        # `aoc` dev shell below; see `:help $MVIM_RTP`.
        mvim-weave = pkgs.symlinkJoin {
          name = "mvim-weave";
          # weave.nvim already carries lua/, plugin/, ftplugin/ and
          # queries/weave/; only the parser has to be renamed into place.
          paths = [
            weave-nvim
            (pkgs.linkFarm "weave-parser" [
              {
                name = "parser/weave.so";
                path = "${tree-sitter-weave}/parser";
              }
            ])
          ];
          postBuild = ''
            mkdir -p $out/lsp $out/plugin

            # `weave` by bare name: the same dev shell that names this directory
            # puts the compiler on PATH, and mvim starts a server only once its
            # binary is there.
            cat >$out/lsp/weave.lua <<'EOF'
            return {
              cmd = { "weave", "lsp" },
              filetypes = { "weave" },
              root_markers = { ".git" },
            }
            EOF

            # Sourced after the plugin's own plugin/weave.lua (sorted), so the
            # commands exist by the time this configures them. The language
            # server is left to mvim -- lsp/weave.lua above is the same client,
            # and two on one buffer is two sets of diagnostics.
            cat >$out/plugin/zz-weave-mvim.lua <<'EOF'
            require("weave").setup({
              auto = true,
              on_save = true,
              lsp = false,
              input_patterns = { "*.txt", "*.in", "*.input", "input*" },
              timeout_ms = 5000,
              prefix = "  = ",
              highlight = "WeaveTrace",
              max_width = 120,
              -- The <localleader> set, moved off the letters mvim already
              -- gives <leader> (the two are both space there): d deletes to
              -- the black hole, t and p open the picker.
              keymaps = {
                ["<localleader>s"] = "AocSubmit",
                ["<localleader>c"] = "AocCheck",
                ["<localleader>o"] = "AocProblem",
                ["<localleader>i"] = "WeaveInputToggle",
                ["<localleader>n"] = "AocDay next",
                ["<localleader>N"] = "AocDay prev",
                ["<localleader>w"] = "AocTime",
                ["<localleader>v"] = "WeaveCalls",
                ["<localleader>k"] = "WeaveDocToggle",
              },
            })
            EOF
          '';
          meta.description = "Weave support for mvim, as one runtimepath directory";
        };

        default = weave;
      });

      apps = forAllSystems (system: pkgs: rec {
        weave = {
          type = "app";
          program = "${self.packages.${system}.weave}/bin/weave";
        };
        default = weave;
      });

      devShells = forAllSystems (system: pkgs: {
        # For writing Weave, not for working on the compiler: the compiler as a
        # binary, and editor support for mvim under $MVIM_RTP. Used by the
        # Advent of Code repo, whose flake takes this shell whole.
        aoc = pkgs.mkShell {
          packages = [ self.packages.${system}.weave ];
          MVIM_RTP = "${self.packages.${system}.mvim-weave}";
        };

        default = pkgs.mkShell {
          packages = with pkgs; [
            go
            gopls
            gotools
            go-tools # staticcheck
            clang
            gnumake
            tree-sitter # regenerating and testing the grammar
            nodejs # tree-sitter generate runs grammar.js
          ];

          shellHook = ''
            echo "weave dev shell — go $(go version | cut -d' ' -f3), $(clang --version | head -1)"
          '';
        };
      });

      checks = forAllSystems (system: pkgs: {
        inherit (self.packages.${system}) weave tree-sitter-weave weave-nvim mvim-weave vscode-weave;

        tests = pkgs.stdenv.mkDerivation {
          name = "weave-tests";
          src = ./.;
          nativeBuildInputs = [ pkgs.go pkgs.clang ];
          # The Go toolchain wants writable HOME and cache directories.
          buildPhase = ''
            export HOME=$TMPDIR
            export GOFLAGS=-mod=mod
            export GOCACHE=$TMPDIR/go-cache
            go test ./...
          '';
          installPhase = "touch $out";
        };
      });

      formatter = forAllSystems (system: pkgs: pkgs.nixpkgs-fmt);
    };
}
