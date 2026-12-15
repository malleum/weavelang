package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/malleum/weave/internal/rt"
)

// cacheIn points the runtime cache at a directory of this test's own. These
// tests go through cmdTrace, which picks the cache up from the environment the
// way a person running the command would — and a build sandbox with no writable
// home has nowhere to put it. See defaultCacheDir.
func cacheIn(t *testing.T) {
	t.Helper()
	t.Setenv("WEAVE_CACHE", t.TempDir())
}

// A definition that will not finish used to keep the whole file quiet: the
// editor killed `weave trace` and threw away everything it had said. Now the
// slow one reports the hourglass and the rest of the file reports normally,
// which is the same bargain Salvage makes with a line that will not compile.
func TestTraceMarksTheLineThatRanOutOfTime(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"quick is 1",
		"",
		// Slow and lean, so it is the clock that stops it and not the ceiling
		// below: an endless producer is compiled whole even in trace mode, so
		// this stays one fused loop holding one element at a time.
		//
		// It has to outlast the whole of traceOptLadder. Nine hundred million
		// turns used to be plenty because trace compiled at `-O0` and stayed
		// there; now a timeout climbs to `-O3`, which ran that in well under
		// the two seconds below and reported a value instead of an hourglass —
		// the ladder working, and no longer a test of the clock.
		"slow is wheel [1 2 3] through take 90000000000 through sum",
		"",
		"after is add quick 2",
		"",
		"slow through inc",
		"",
		"after through inc",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "slow.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-timeout", "2s", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	// The hourglass lands on the definition that ran out of time...
	if !strings.Contains(out, "3\tslow\t"+traceTimedOut) {
		t.Errorf("the slow definition was not marked:\n%s", out)
	}
	// ...the lines before it are untouched...
	if !strings.Contains(out, "1\tquick\t1") {
		t.Errorf("a line before the slow one stopped reporting:\n%s", out)
	}
	// ...it is the clock it ran out of, not the memory ceiling...
	if strings.Contains(out, traceOverMemory) {
		t.Errorf("running out of time was reported as running out of memory:\n%s", out)
	}
	// ...and, the point of the whole exercise, so are the lines after it.
	if !strings.Contains(out, "5\tafter\t3") || !strings.Contains(out, "9\t\t4") {
		t.Errorf("the lines after the slow one did not report:\n%s", out)
	}
	// The line that needed the slow definition cannot report a value, exactly
	// as it could not if the definition had failed to compile.
	if strings.Contains(out, "\n7\t") {
		t.Errorf("a line depending on the slow definition reported anyway:\n%s", out)
	}
}

// A recursion that is not in tail position has no promise from SPEC that it
// costs what a loop costs, and one with no base case runs the C stack out and
// the operating system ends it — a crash, not a graceful stop. That used to
// report nothing at all for the line that needed it: `runFor` folded a signal
// kill into the same "stopped for a reason of its own, said why on stderr"
// case a deliberate `w_fail` is, and a crash says nothing on stderr, so the
// silence had nothing behind it. Now it is marked, the same as a timeout or a
// memory ceiling, so the file keeps reporting past it and the line that
// crashed is the one line anybody looking would want pointed at — which is
// the whole of "so I can see where something went wrong."
func TestTraceMarksTheLineThatCrashed(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"quick is 1",
		"",
		// `step` is not tail-recursive — the addition happens after the call
		// returns — and has no base case, so the C stack it builds one frame a
		// call runs out. A tail-recursive one would loop for ever instead and
		// belongs to the timeout test above, not this one.
		"step n is add 1 (step (add n 1))",
		"",
		"boom is step 0",
		"",
		"after is add quick 2",
		"",
		"after through inc",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "crash.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-timeout", "5s", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	if !strings.Contains(out, "5\tboom\t"+traceCrashed) {
		t.Errorf("the crashed definition was not marked:\n%s", out)
	}
	if strings.Contains(out, traceTimedOut) || strings.Contains(out, traceOverMemory) {
		t.Errorf("a crash was reported as the wrong kind of stop:\n%s", out)
	}
	// The lines before and after the crashed one still report, exactly as
	// they do around a timeout or a memory ceiling.
	if !strings.Contains(out, "1\tquick\t1") {
		t.Errorf("a line before the crash stopped reporting:\n%s", out)
	}
	if !strings.Contains(out, "7\tafter\t3") || !strings.Contains(out, "9\t\t4") {
		t.Errorf("the lines after the crash did not report:\n%s", out)
	}
}

// The same crash, watched. The calls before it are exactly what `-watch`
// promises — recorded as they happen and flushed, so a run that is cut short
// still shows how they went — and now the crash that cut them short is marked
// too, rather than the file falling silent right where the question was.
func TestTraceWatchesThroughACrash(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"step n is add 1 (step (add n 1))",
		"",
		"step 0",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "watchcrash.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-watch", "step", "-timeout", "5s", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	if !strings.Contains(out, "@1\t1\tn\t0") {
		t.Errorf("the first watched call did not report:\n%s", out)
	}
	if !strings.Contains(out, "3\t\t"+traceCrashed) {
		t.Errorf("the crashed line was not marked:\n%s", out)
	}
}

// The limit only applies to a program that needs it. One that finishes reports
// every line as it always did, and pays for nothing.
func TestTraceUnderALimitLeavesAQuickProgramAlone(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := "nums is [3 1 4]\n\ntotal is nums through sum\n\ntotal through inc\n"
	path := filepath.Join(t.TempDir(), "quick.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-timeout", "30s", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}
	for _, want := range []string{"1\tnums\t[3 1 4]", "3\ttotal\t8", "5\t\t9"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in the records:\n%s", want, out)
		}
	}
	if strings.Contains(out, traceTimedOut) {
		t.Errorf("a program that finished was marked as timing out:\n%s", out)
	}
}

// A definition that means to allocate the whole machine is the same problem as
// one that means to run for ever, and gets the same answer: it costs its own
// line's ghost text and nothing else. Tracing runs a program nobody asked to
// run, on a file that is being typed into, and a half-written definition is as
// likely to do one as the other.
func TestTraceMarksTheLineThatWantedTooMuchMemory(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"quick is 1",
		"",
		// It has to *collect*: a chain ending in `len` counts as it goes and
		// holds one element at a time, so once trace stopped taking one-line
		// chains apart this fitted in any cap at all — which is the fused
		// compilation working, and no longer a test of the ceiling.
		"hog is span 1 400000000 through bend inc",
		"",
		"after is add quick 2",
		"",
		"after through inc",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "hog.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-memory", "256", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	if !strings.Contains(out, "3\thog\t"+traceOverMemory) {
		t.Errorf("the greedy definition was not marked:\n%s", out)
	}
	if strings.Contains(out, traceTimedOut) {
		t.Errorf("running out of memory was reported as running out of time:\n%s", out)
	}
	if !strings.Contains(out, "1\tquick\t1") || !strings.Contains(out, "5\tafter\t3") ||
		!strings.Contains(out, "7\t\t4") {
		t.Errorf("the other lines did not report:\n%s", out)
	}
}

// The ceiling is the program's own to keep — only it knows what it has taken —
// so the tracer learns about it from an exit code. The two ends of that have to
// agree, and they are written in different languages.
func TestTheOverMemoryExitCodeMatchesTheRuntime(t *testing.T) {
	header, ok := rt.Files()["weave.h"]
	if !ok {
		t.Fatal("the runtime has no weave.h")
	}
	for _, want := range []string{
		fmt.Sprintf("#define W_EXIT_OVER_MEMORY %d", wOverMemory),
		fmt.Sprintf("#define W_EXIT_STACK %d", wStack),
	} {
		if !strings.Contains(string(header), want) {
			t.Errorf("weave.h does not say %q, so the tracer would read an exit as an ordinary failure", want)
		}
	}
}

// Ghost text answers "what does this line hold", and a line inside a function
// body holds a different thing on every call — so the inside of a recursion is
// the one place in a program with no ghost text. -watch records the calls
// instead: what each of the function's names held, on each call.
func TestTraceWatchesAFunctionsCalls(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	// A `gentle` is the shape this is for, and it is the awkward one: the step
	// is lifted out to a name, and a name used as a fold's step is normally
	// inlined into the loop — where it would be exactly as invisible as it was
	// before anybody asked to watch it.
	src := strings.Join([]string{
		"step (seen, n) c is",
		"  weave next is add n n",
		"  pick (lt 5 seen) (Woven (add seen 1, next)) (Gentled n)",
		"",
		"gentle step (0, 1) (flow inc 1) failing 0",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "walk.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-watch", "step", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	// A parameter, a `weave` binding and what the call answered, for the first
	// call and then the second, each under its own call number.
	for _, want := range []string{
		"@1\t1\tseen\t0",
		"@1\t1\tn\t1",
		"@2\t1\tnext\t2",
		"@1\t2\tseen\t1",
		"@2\t2\tnext\t4",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected the record %q:\n%s", want, out)
		}
	}
	// The count, which is an answer in its own right.
	if !strings.Contains(out, "@0\t0\tcalls\t") {
		t.Errorf("no count of the calls:\n%s", out)
	}
	// And the by-line records are still there, unchanged, beside them.
	if !strings.Contains(out, "5\t\t") {
		t.Errorf("watching a function stopped the ordinary records:\n%s", out)
	}
}

// Watching is opt-in per function, because recording per call costs the fusion
// inside the body. Nothing else in the file changes shape.
func TestTraceWithoutWatchRecordsNoCalls(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := "double n is mul n 2\n\ndouble 21\n"
	path := filepath.Join(t.TempDir(), "plain.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error { return cmdTrace([]string{path}) })
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}
	if strings.Contains(out, "@") {
		t.Errorf("a call record turned up without -watch:\n%s", out)
	}
	if !strings.Contains(out, "3\t\t42") {
		t.Errorf("the ordinary records are missing:\n%s", out)
	}
}

// The ghost text a recursion can have without asking for anything: a binding
// inside a function body reports the first value it ever holds. It is one value
// where there are many, and the first is the one you can reason about — it is
// the call you would have made by hand.
func TestTraceReportsTheFirstValueInsideAFunction(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"fact n is",                              // 1
		"  weave lower is dec n",                 // 2
		"  pick (lt 2 n) 1 (mul n (fact lower))", // 3
		"",                                       // 4
		"fact 6",                                 // 5
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "fact.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error { return cmdTrace([]string{path}) })
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	// The first call's value, not the last: `fact 6` binds 5 before it binds 0.
	if !strings.Contains(out, "2\tlower\t5") {
		t.Errorf("the first value inside the function was not reported:\n%s", out)
	}
	if strings.Contains(out, "2\tlower\t0") {
		t.Errorf("a later call overwrote the first:\n%s", out)
	}
	// The definition still reports its type, and the program its answer.
	if !strings.Contains(out, "1\tfact\tEarth -> Earth") || !strings.Contains(out, "5\t\t720") {
		t.Errorf("the ordinary records changed:\n%s", out)
	}
}

// A `gentle` step lifted out to a name is inlined into the fused loop, which is
// where a body is hardest to see — so it has to report from in there too. The
// records carry the definition's own lines, not the call site's.
func TestTraceReportsInsideAnInlinedStep(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"step (seen, n) c is",     // 1
		"  weave next is add n n", // 2
		"  pick (lt 5 seen) (Woven (add seen 1, next)) (Gentled n)", // 3
		"", // 4
		"gentle step (0, 1) (flow inc 1) failing 0", // 5
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "walk.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error { return cmdTrace([]string{path}) })
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "2\tnext\t2") {
		t.Errorf("an inlined body reported nothing:\n%s", out)
	}
}

// A lambda written out on the spot is a different case: its lines are the
// call's lines, and the chain already reports those. Reporting again would put
// two answers on one line, and the wrong one first.
func TestTraceLeavesAnInlineLambdaAlone(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := "xs is [1 2 3]\n\ndoubled is xs through bend (n : mul n 2)\n\ndoubled through sum\n"
	path := filepath.Join(t.TempDir(), "inline.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := withStdio(t, "", func() error { return cmdTrace([]string{path}) })
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}
	want := "1\txs\t[1 2 3]\n3\tdoubled\t[2 4 6]\n5\t\t12\n"
	if out != want {
		t.Errorf("the records changed:\ngot:\n%s\nwant:\n%s", out, want)
	}
}

// A line that runs out of time climbs traceOptLadder before anybody is blamed
// for it. `-O0` is the right compile for the file trace was built for and the
// wrong one for a file that does work — on Advent of Code 2025 day 12 it is
// 23.3 s against 1.1 s at `-O3` — so a timeout is taken as evidence about the
// file rather than about the line.
//
// The point is not speed, it is completeness: the same file under the same
// timeout used to abandon a definition and mark it, and now reports it.
func TestATimeoutClimbsTheOptimisationLadder(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	// The iteration count used to be 400,000,000, chosen so `-O0` missed a 2s
	// budget and `-O1` cleared it with about 4x to spare on an ordinary
	// machine. That margin was not real headroom, only the appearance of it: a
	// `nix build` of this repo failed here on a slower or emulated builder,
	// where `-O1` also missed the budget and the ladder ran out of rungs. The
	// lesson is the same one the top-level `make test` timeout learned twice
	// over — see TODO.md's "Red now" — a budget that fits the machine that
	// wrote it is a budget that fails on a slower one.
	//
	// 20,000,000 keeps the shape of the test — `-O0` is meaningfully slower
	// than `-O1`/`-O3`, which is what exercises the climb — while cutting the
	// absolute cost of every rung by 20x, so the fast rungs finish in tens of
	// milliseconds here rather than hundreds. That is margin an emulated or
	// oversubscribed builder can actually use.
	//
	// Endless, so it is compiled whole and stays one fused loop holding one
	// element at a time — the clock is what it runs out of, not the length of
	// a Thread nothing builds.
	src := strings.Join([]string{
		"quick is 1",
		"",
		"chunky is wheel [1 2 3] through take 20000000 through sum",
		"",
		"after is add quick 2",
		"",
		"after through inc",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "climb.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-timeout", "3s", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}

	if strings.Contains(out, traceTimedOut) {
		t.Errorf("the ladder should have got this one home:\n%s", out)
	}
	// 6,666,666 whole turns of 1+2+3, and then 1+2 of one more.
	if !strings.Contains(out, "3\tchunky\t39999999") {
		t.Errorf("the slow definition did not report its value:\n%s", out)
	}
	// And everything else still reports, at the lines it is on.
	for _, want := range []string{"1\tquick\t1", "5\tafter\t3", "7\t\t4"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

// Running out of memory does not climb. The ceiling is the arena's business and
// the C compiler's optimiser has no say in it, so a rung would buy a compile
// and cut at the same place.
func TestRunningOutOfMemoryDoesNotClimb(t *testing.T) {
	requireCC(t)
	cacheIn(t)

	src := strings.Join([]string{
		"quick is 1",
		"",
		"hog is span 1 400000000 through bend inc",
		"",
		"after is add quick 2",
		"",
		"after through inc",
		"",
	}, "\n")

	path := filepath.Join(t.TempDir(), "hog.weave")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	out, err := withStdio(t, "", func() error {
		return cmdTrace([]string{"-memory", "256", path})
	})
	if err != nil {
		t.Fatalf("trace failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "3\thog\t"+traceOverMemory) {
		t.Errorf("the greedy definition was not marked:\n%s", out)
	}
	// Two further compilations would be seconds, not milliseconds.
	if d := time.Since(start); d > 60*time.Second {
		t.Errorf("this looks like it climbed the ladder: %s\n%s", d, out)
	}
}
