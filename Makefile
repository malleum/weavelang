# weave — development tasks
GO      ?= go
BIN     ?= bin/weave
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: all build test test-full stress fmt vet lint check examples fmtcheck grammar docs editors vscode aoc clean

all: build

build:
	$(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN) ./cmd/weave

# Everything but the differential suite, which compiles the whole corpus four
# ways and takes half an hour on a slow machine. That one belongs on a push, not
# between two edits; `make test-full` and continuous integration run it.
#
# The timeout has been raised twice for the same reason: `internal/build`
# compiles and runs a program per case and the case list only goes up. It went
# 33 minutes to 42 over one afternoon, which is why it is not 40m; it is now 65,
# which is why it is not 70. Both times it failed as a *timeout* rather than as
# a test, which reads like a hang and is not one.
#
# 100m is about 50% headroom on 65. The headroom is the point — a timeout that
# fits exactly is a timeout that fails on a slower machine — and the next verb
# with a dozen cases behind it will eat some of it, so read the elapsed time
# rather than the exit code when adding tests.
test:
	$(GO) test -short -timeout 100m ./...

# The seconds-long checks, for between two edits. `corpus` parses and
# type-checks every program in the differential suite without compiling one:
# that suite proves a great deal and takes the better part of an hour, so
# discovering there that an entry does not *parse* is the wrong way round. Two
# entries once sat in it failing to compile from the commit that added them
# until the next full run, because nothing cheaper than the full run looked.
quick: corpus
	$(GO) test ./internal/format/ ./internal/parser/ ./internal/lexer/ ./internal/check/ \
		./internal/codegen/ ./internal/prelude/ ./internal/docs/ ./internal/regex/

corpus:
	$(GO) test ./internal/build/ -run TestEveryCorpusProgramChecks

test-full:
	$(GO) test -timeout 90m ./...

# The differential suite and the fixtures again, with the runtime set to show a
# memory mistake rather than survive it. WEAVE_POISON builds a runtime that
# overwrites whatever a region hands back and every block freed; a program run
# with WEAVE_EVAC_EAGER copies what a loop carries out of its region on every
# turn rather than once it has grown four megabytes. Between them a pointer left
# aimed at released storage reads as nonsense on a ten-line program, where
# before it took a real input to move the storage out from under it. Six such
# mistakes sat in the runtime until this was run. Slow, and not for timing.
stress: build
	WEAVE_POISON=1 WEAVE_EVAC_EAGER=1 $(GO) test -timeout 120m ./internal/build/ \
		-run TestOptimisationsPreserveMeaning
	WEAVE_POISON=1 WEAVE_EVAC_EAGER=1 ./$(BIN) test examples/*.weave aoc/2025/*.weave

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

# Everything CI should run.
check: fmt vet test examples fmtcheck

# Every example must pass `weave check`, and produce the output its fixtures
# say it should. `weave test` is the same loop a program is written in.
examples: build
	@for f in examples/*.weave; do \
		printf '  %-32s' "$$f"; \
		./$(BIN) check "$$f" >/dev/null || exit 1; \
		echo ok; \
	done
	./$(BIN) test examples/*.weave

# Every example must already be in canonical form, and so must the Advent of
# Code solutions — they are the only programs here written to be read rather
# than to show a feature off, so they are the ones worth holding the canonical
# form to.
fmtcheck: build
	./$(BIN) fmt -check examples/*.weave aoc/*/*.weave

# The Advent of Code solutions, checked against the examples in the puzzle text.
# They are not in `examples/` because they are not teaching material: they are
# the language being used in anger, and what keeps them here is that they break
# when a verb changes under them.
aoc: build
	./$(BIN) test aoc/*/*.weave

# Regenerate the tree-sitter parser after a grammar change. src/parser.c is
# committed, so editors need no CLI; this is what keeps it current.
grammar:
	cd tree-sitter-weave && tree-sitter generate && tree-sitter test
	cp tree-sitter-weave/queries/*.scm weave.nvim/queries/weave/

# The vocabulary reference is generated from the prelude, which the compiler
# parses at start-up, so the two cannot drift. A test fails if this is stale.
docs:
	$(GO) run ./cmd/weave verbs -md > docs/verbs.md

# The VS Code grammar and word list are generated from the same tables as the
# compiler, so a new verb or keyword is coloured and searchable the moment it
# exists. A test fails if they are stale; this rewrites them.
editors:
	$(GO) test ./internal/editorgen -run TestEditorFilesAreCurrent -update

# The VS Code extension as a file to install: `code --install-extension
# editors/vscode/weave.vsix`. See docs/editors.md.
vscode: editors
	cd editors/vscode && npm ci && npm run package

clean:
	rm -rf bin
