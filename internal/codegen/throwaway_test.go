package codegen

import (
	"strings"
	"testing"
)

// The release analysis frees `weave` bindings, so it only ever frees a Thread
// somebody gave a name to. The commonest intermediate in a Weave program has no
// name: it is the array a chain builds when the verb it feeds cannot be fused
// into. That buffer is handed back the moment the call returns — see escape.go
// for what has to be true first.

func releases(t *testing.T, src string) int {
	t.Helper()
	return strings.Count(generate(t, src), "w_thread_release(")
}

// The result cannot hold a Thread at all, so it cannot hold the buffer. No list
// is consulted: the type settles it.
func TestABufferFeedingAVerbThatAnswersNoThreadIsFreed(t *testing.T) {
	if releases(t, `under 6 as (i : air i) | join " "
`) != 1 {
		t.Error("expected the chain's buffer to be released after the call")
	}
}

// The result is a Thread, so the type settles nothing and the verb has to be
// one that was read in prelude.c and allocates its answer outright.
func TestABufferFeedingAVerbThatAllocatesItsResultIsFreed(t *testing.T) {
	for _, verb := range []string{"unwind", "sort", "uniq"} {
		t.Run(verb, func(t *testing.T) {
			src := "under 6 as (i : mul i 2) | " + verb + " | len\n"
			// One for the chain's buffer under the verb, one for the verb's own
			// answer under `len`, whose result is an Earth.
			if got := releases(t, src); got != 2 {
				t.Errorf("got %d releases, want 2", got)
			}
		})
	}
}

// The ones that must not: a verb whose result is a *window* on what it was
// given keeps the argument's array alive inside its own answer, whatever the
// answer's type says. Freeing it would leave every element pointing into
// storage the allocator has taken back.
func TestABufferFeedingAWindowingVerbIsKept(t *testing.T) {
	for _, verb := range []string{"chunk 2", "windows 2"} {
		t.Run(verb, func(t *testing.T) {
			src := "under 6 as (i : mul i 2) | " + verb + " | bend sum | sum\n"
			if got := releases(t, src); got != 0 {
				t.Errorf("got %d releases, want 0 — %s hands back a window", got, verb)
			}
		})
	}
}

// And a verb whose result could carry the argument. The result type says so,
// and no list has to: `weld` answers a Thread and is not one of the few known to
// build its own, so its arguments stay.
func TestABufferAVerbCouldKeepIsNotFreed(t *testing.T) {
	if got := releases(t, "weld (under 3 as (i : mul i 2)) [9]\n"); got != 0 {
		t.Errorf("got %d releases, want 0 — the result is a Thread the verb may share", got)
	}
}

// An argument that is a name rather than a chain is somebody else's Thread, and
// freeing it would free theirs.
func TestANamedThreadArgumentIsNotFreed(t *testing.T) {
	if got := releases(t, "xs is under 6\n\nxs | unwind | len\n"); got != 1 {
		// The one release is `unwind`'s own answer, under `len`. `xs` is not
		// this call's to give back.
		t.Errorf("got %d releases, want 1", got)
	}
}

// A user function might be `remember`ed, and a memo table keeps its arguments
// for the rest of the program.
func TestABufferHandedToTheProgramsOwnFunctionIsKept(t *testing.T) {
	if got := releases(t, "count2 xs is len xs\n\ncount2 (under 6 as (i : mul i 2))\n"); got != 0 {
		t.Errorf("got %d releases, want 0", got)
	}
}

// `-no-release` turns the whole thing off, which is what the differential suite
// compares against.
func TestNoReleaseKeepsTheBuffer(t *testing.T) {
	bag, file, info := parseAndCheck(t, "under 6 as (i : air i) | join \" \"\n")
	c := Generate(file, info, bag, Options{DisableRelease: true})
	if strings.Contains(c, "w_thread_release(") {
		t.Error("-no-release still released a buffer")
	}
}

// A constructor that carries nothing is built once and kept in a static, so
// where it is first built decides where it lives for the whole run. Inside a
// region that is a pointer the release takes back — so they are all built at
// startup instead, before anything can have taken a mark.
func TestConstructorsCarryingNothingAreBuiltAtStartup(t *testing.T) {
	src := `
Colour is Red | Green

pickc n is ward (mod n 2)
  0 gives Red
  _ gives Green

score c is ward c
  Red   gives 1
  Green gives 2

loop 0 acc is acc
loop n acc is loop (sub n 1) (add acc (score (pickc n)))

loop 9 0
`
	c := generate(t, src)
	for _, want := range []string{"w_intern_nullary();", "(void)wd_Red();", "(void)wd_Green();"} {
		if !strings.Contains(c, want) {
			t.Errorf("expected %q in the generated C:\n%s", want, c)
		}
	}
	// And it has to run before anything else does, which in a file whose
	// function definitions all precede `main` is a question about main's first
	// two lines rather than about where the text sits.
	if !strings.Contains(c, "w_init();\n  w_intern_nullary();") {
		t.Errorf("the singletons are not interned as main's first act:\n%s", c)
	}
}
