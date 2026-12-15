// Package weave holds the two documents the compiler carries with it.
//
// The tutorial, the specification and the puzzle index are what answer a question about the
// language that is not about one verb — how a type names its fields, what a
// guard may say — and a compiler installed from a package has neither beside
// it. So they are built in, and `weave docs tutorial`, `weave docs spec` and
// `weave docs puzzles` print them, or the sections of them a word names.
package weave

import "embed"

// Tutorial is docs/tutorial.md as it stood when the compiler was built.
//
//go:embed docs/tutorial.md
var Tutorial string

// Puzzles is docs/puzzles.md, the index from a puzzle's shape to the verbs
// that do its work.
//
//go:embed docs/puzzles.md
var Puzzles string

// Spec is SPEC.md as it stood when the compiler was built.
//
//go:embed SPEC.md
var Spec string

// Plain is docs/plain.md, the language on one page in plain words.
//
//go:embed docs/plain.md
var Plain string

// Performance is docs/performance.md.
//
//go:embed docs/performance.md
var Performance string

// Games is docs/games.md, the terminal game module.
//
//go:embed docs/games.md
var Games string

// Editors is docs/editors.md, setting up VS Code and Neovim.
//
//go:embed docs/editors.md
var Editors string

// Walks holds docs/walkthroughs: puzzles solved a step at a time, each step a
// program the site runs.
//
//go:embed docs/walkthroughs/*.md
var Walks embed.FS
