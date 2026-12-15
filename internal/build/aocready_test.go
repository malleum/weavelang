package build_test

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// What a year of Advent of Code found by being tried before it was needed: a
// verb whose order differed from the one everybody ports from, input with
// Windows line endings, a recursion deeper than the operating system's stack,
// and an answer too big for an Earth.

func TestOrdersPeopleArriveExpecting(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// itertools.permutations's order, so the first ordering that works is
		// the same one Python finds.
		{"perms in itertools order", `perms [1 2 3] | air`, "[[1 2 3] [1 3 2] [2 1 3] [2 3 1] [3 1 2] [3 2 1]]"},
		// The smallest ready node first: 2018 day 7's example, listed backwards.
		{"unsnarl takes the smallest ready node", `after "C" is ["A" "F"]
after "A" is ["B" "D"]
after "B" is ["E"]
after "D" is ["E"]
after "F" is ["E"]
after _ is []

unsnarl after ["F" "E" "D" "C" "B" "A"] | air`, `Held ["C" "A" "B" "D" "F" "E"]`},
		{"a perfect cube has an exact root", `[cbrt 64, cbrt 27, cbrt (neg 8)] | air`, "[4.0 3.0 -2.0]"},
		{"lines takes \\r\\n as one ending", `lines "a\r\nb\r\n" | air`, `["a" "b"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(compileAndRun(t, "order.weave", tc.src+"\n", ""), "\n")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// An input saved by an editor that writes \r\n reads as if it had not been,
// and so does one that starts with a byte-order mark.
func TestWindowsLineEndingsInTheInputAreRead(t *testing.T) {
	got := compileAndRun(t, "crlf.weave", "Source | lines | bend earth | heal | sum\n\nSource | pattern | shape | air\n", "\ufeff12\r\n34\r\n")
	if got != "46\n(2, 2)\n" {
		t.Errorf("got %q", got)
	}
}

// run compiles src with the given options and runs it, answering what it
// printed on each stream and its exit status.
func run(t *testing.T, name, src string, opts build.Options) (string, string, int) {
	t.Helper()
	requireCC(t)
	dir := t.TempDir()
	opts.Output = filepath.Join(dir, "program")
	bag := diag.New(name, src)
	res, err := build.Compile(name, src, opts, bag)
	if err != nil {
		t.Fatalf("compiling %s failed: %v\n%s", name, err, bag)
	}
	cmd := exec.Command(res.Executable)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	status := 0
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			status = exit.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	return out.String(), errOut.String(), status
}

// A recursion that is not a tail call runs a million levels deep — a flood
// fill over a big grid, written the obvious way — where the operating system's
// 8 MB stack stopped at about four hundred thousand with no message at all.
func TestADeepRecursionRuns(t *testing.T) {
	out, errs, status := run(t, "deep.weave", "depth 0 is 0\ndepth n is inc (depth (dec n))\n\ndepth 1_000_000\n", build.Options{})
	if status != 0 || out != "1000000\n" {
		t.Errorf("status %d, out %q, stderr %q", status, out, errs)
	}
}

// And one with no bottom says what happened, rather than dying silently.
func TestARunawayRecursionSaysItRanOutOfStack(t *testing.T) {
	src := "loop n is inc (loop n)\n\nloop 1\n"
	cmd := func() (string, string, int) {
		t.Setenv("WEAVE_STACK", "16777216")
		return run(t, "runaway.weave", src, build.Options{})
	}
	_, errs, status := cmd()
	if status != 10 || !strings.Contains(errs, "ran out of stack") {
		t.Errorf("status %d, stderr %q", status, errs)
	}
}

// An answer too large for an Earth stops the program and names the verb, by
// default; -wrap asks for C's wrapping instead.
func TestOverflowIsCaughtByDefault(t *testing.T) {
	src := "add 9223372036854775807 1\n"
	_, errs, status := run(t, "over.weave", src, build.Options{})
	if status == 0 || !strings.Contains(errs, "over.weave:1:1: `add` overflowed") ||
		!strings.Contains(errs, " 1 | add 9223372036854775807 1") || !strings.Contains(errs, "Heartstone") {
		t.Errorf("status %d, stderr %q", status, errs)
	}

	// Each says the verb as written and where, whatever shape the call took:
	// in a polymorphic definition, inside a fused `sum`, in `pow` part way
	// through, and in `sum` over a Thread built elsewhere.
	for _, c := range []struct{ src, want string }{
		{"f x is mul x x\nf 4000000000\n", "o.weave:1:8: `mul` overflowed"},
		{"span 1 99 | bend (mul 2000000000000000) | sum\n", "o.weave:1:43: `sum` overflowed"},
		{"pow 3 50\n", "o.weave:1:1: `pow` overflowed"},
		{"xs is [9223372036854775000 500 400]\nxs | sum\n", "o.weave:2:6: `sum` overflowed"},
		{"sub (neg 9223372036854775000) 900\n", "down to -9223372036854775808"},
	} {
		_, errs, status := run(t, "o.weave", c.src, build.Options{})
		if status == 0 || !strings.Contains(errs, c.want) {
			t.Errorf("%q: status %d, stderr %q", c.src, status, errs)
		}
	}

	out, _, status := run(t, "wrap.weave", src, build.Options{WrapOverflow: true})
	if status != 0 || out != "-9223372036854775808\n" {
		t.Errorf("with -wrap: status %d, out %q", status, out)
	}
	// The last squaring of `pow` is skipped when nothing would use it, so an
	// answer that fits is not stopped on the way to it.
	out, errs, _ = run(t, "pow.weave", "[pow 2 62, pow 3 39] | air\n", build.Options{})
	if out != "[4611686018427387904 4052555153018976267]\n" {
		t.Errorf("pow: %q %q", out, errs)
	}
}

// A loop that names `Source` itself, rather than through a top-level value,
// can be the first thing to read it — inside a turn whose storage is about to
// be taken back. The input outlives every turn, so it is never the arena's.
func TestSourceReadFirstInsideALoopSurvivesIt(t *testing.T) {
	src := "loop 0 acc is acc\nloop n acc is loop (sub n 1) (add acc (len (Source through lines)))\n\nloop 6 0\n"
	if got := compileAndRun(t, "loopsource.weave", src, "a\nb\nc\n"); got != "18\n" {
		t.Errorf("got %q", got)
	}
}
