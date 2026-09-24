package build_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// `rask`, `crust` and `domain` hand a program to another language's own
// interpreter and answer what it printed.
//
// None of the three binaries ships with Weave, so the tests that need one skip
// without it — but the interesting half needs no interpreter at all. What can
// be checked anywhere is the contract around the call: that a missing tool is a
// `Gentled` saying so rather than a crash or a compile error, that a tool which
// fails carries its stderr back, that the source and the input reach it, and
// that the temporary files go away afterwards. A stub on PATH answers all of
// those, and answers them the same on a machine that has the real thing.

// withStubs puts a directory of stub interpreters at the front of PATH for one
// test, and reports the directory so more can be added.
func withStubs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func stub(t *testing.T, dir, name, script string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// The case the TODO called out: the tool is not installed. That has to be an
// answer rather than a failure, because whether it is installed is not
// something the program can be compiled against.
func TestAMissingInterpreterIsAnAnswer(t *testing.T) {
	dir := withStubs(t)
	// PATH now holds one empty directory ahead of the rest, which is not enough
	// on its own — the real tool might be further along it. A stub that is
	// *not* one of the three names keeps the directory non-empty without
	// providing them.
	stub(t, dir, "not-a-weave-language", "exit 0")
	if _, err := exec.LookPath("rask"); err == nil {
		t.Skip("rask is installed here, so it cannot be missing")
	}

	got := strings.TrimRight(compileAndRun(t, "missing.weave",
		"air (rask \"anything\" \"\")\n", ""), "\n")
	if !strings.Contains(got, "Gentled") || !strings.Contains(got, "not installed") {
		t.Errorf("expected a Gentled saying the tool is missing, got %q", got)
	}
}

// A tool that runs and fails hands back why, so the Gentled is worth reading
// rather than just being not-a-Woven.
func TestAFailingInterpreterCarriesItsStderr(t *testing.T) {
	dir := withStubs(t)
	stub(t, dir, "crust", `echo "crust: boom on line 3" >&2; exit 4`)

	got := strings.TrimRight(compileAndRun(t, "failing.weave",
		"air (crust \"anything\" \"\")\n", ""), "\n")
	if !strings.Contains(got, "Gentled") {
		t.Fatalf("expected a Gentled, got %q", got)
	}
	if !strings.Contains(got, "boom on line 3") {
		t.Errorf("the tool's own message did not come back: %q", got)
	}
}

// What the tool is actually given: its subcommand, a file with the extension it
// dispatches on, and the input on standard input.
func TestTheInterpreterGetsItsProgramAndInput(t *testing.T) {
	dir := withStubs(t)
	// Echo the arguments, then whatever arrived on stdin, then the program
	// file's own contents — which between them are the whole contract.
	stub(t, dir, "domain", `echo "argv: $*"; cat; cat "$2"`)

	got := compileAndRun(t, "args.weave",
		"out is domain \"THE PROGRAM\" \"THE INPUT\"\n\nout through rescue \"?\"\n", "")
	for _, want := range []string{"argv: run ", ".domain", "THE INPUT", "THE PROGRAM"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in what the tool saw:\n%s", want, got)
		}
	}
}

// A tool that succeeds answers Woven with exactly what it printed.
func TestASucceedingInterpreterAnswersWhatItPrinted(t *testing.T) {
	dir := withStubs(t)
	stub(t, dir, "rask", `printf 'hello\n'`)

	got := strings.TrimRight(compileAndRun(t, "ok.weave",
		"rask \"anything\" \"\" through rescue \"?\"\n", ""), "\n")
	if got != "hello" {
		t.Errorf("got %q, want %q", got, "hello")
	}
}

// The temporary directory each call works in has to go away, whether the tool
// succeeded or failed — a program that calls one of these in a loop would
// otherwise fill /tmp.
func TestTheTemporaryFilesAreCleanedUp(t *testing.T) {
	dir := withStubs(t)
	stub(t, dir, "rask", `exit 0`)
	stub(t, dir, "crust", `exit 9`)

	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	compileAndRun(t, "clean.weave",
		"a is rask \"x\" \"\"\nb is crust \"x\" \"\"\n\n[woven a, woven b] as air through join \" \"\n", "")

	left, err := filepath.Glob(filepath.Join(tmp, "weave-lang-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("temporary directories were left behind: %v", left)
	}
}

// These three leave the process, so two calls may answer differently — the only
// place in the language where that is true. What follows from it was measured
// rather than assumed, because none of it is a special case for these verbs and
// all of it is worth knowing before reaching for one.
func TestHowOftenAnInterpreterActuallyRuns(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		// Nothing folds two calls together, however alike they look.
		{"two calls run it twice", `a is rask "same" "" through rescue "?"
b is rask "same" "" through rescue "?"

[a, b] through join " "`, 2},

		// A top-level value is a memoised accessor, so it runs once however
		// many times it is read. That is not about these verbs; it is what a
		// top-level value already is.
		{"one top-level value, read three times, runs it once", `once is rask "same" "" through rescue "?"

[once, once, once] through join " "`, 1},

		// And `remember` caches it exactly as it caches anything else. Worth
		// pinning: running an expensive solver once and keeping the answer is a
		// reason to reach for it, not a hazard to forbid.
		{"remember caches it", `remember shell s is rask s "" through rescue "?"

[shell "same", shell "same", shell "same"] through join " "`, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := withStubs(t)
			log := filepath.Join(t.TempDir(), "calls")
			stub(t, dir, "rask", "echo x >> "+log+"; echo out")

			compileAndRun(t, "count.weave", tc.src+"\n", "")

			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatalf("the stub never ran: %v", err)
			}
			if got := strings.Count(string(data), "\n"); got != tc.want {
				t.Errorf("the tool ran %d times, want %d", got, tc.want)
			}
		})
	}
}
