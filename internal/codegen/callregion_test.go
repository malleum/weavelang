package codegen

import (
	"strings"
	"testing"
)

// A recursive call that answers a number and allocates is wrapped in a mark
// and a release; one that allocates nothing, one in tail position, and one
// to a remembered definition are not.
func TestWhichRecursiveCallsGetARegion(t *testing.T) {
	builds := generate(t, "sizes k where eq k 0 is 0\nsizes k is add (len (copies k 0)) (sizes (dec k))\n\nsizes 5\n")
	if !strings.Contains(builds, "Value r") || !strings.Contains(builds, "= wu_sizes(NULL,") || !strings.Contains(builds, "w_release(mk") {
		t.Errorf("a recursion that allocates got no region:\n%s", builds)
	}
	numbers := generate(t, "fib n where lt 2 n is n\nfib n is add (fib (sub n 1)) (fib (sub n 2))\n\nfib 20\n")
	if strings.Contains(numbers, "WMark") {
		t.Errorf("a recursion over numbers alone got a region it has nothing to give back to:\n%s", numbers)
	}
	remembered := generate(t, "remember ways k where eq k 0 is 1\nways k is add (len (copies k 0)) (ways (dec k))\n\nways 5\n")
	if strings.Contains(remembered, "WMark") {
		t.Errorf("a remembered recursion got a region:\n%s", remembered)
	}
	tail := generate(t, "ping k where eq k 0 is len (copies 3 0)\nping k is pong (dec k)\npong k is add 0 (ping k)\n\nping 4\n")
	if strings.Contains(tail, "Value r") && strings.Contains(tail, "= wu_pong(NULL,") {
		t.Errorf("a tail call was wrapped and stopped being one:\n%s", tail)
	}
}

// A loop whose turns build nothing gets no region; one whose turns build
// something keeps it.
func TestALoopThatBuildsNothingHasNoRegion(t *testing.T) {
	numbers := generate(t, "total 0 acc is acc\ntotal n acc is total (sub n 1) (add acc (mod n 7))\n\ntotal 100 0\n")
	if strings.Contains(numbers, "WMark") {
		t.Errorf("a loop over numbers alone marks a region:\n%s", numbers)
	}
	builds := generate(t, "total 0 acc is acc\ntotal n acc is total (sub n 1) (add acc (len (copies (mod n 7) 0)))\n\ntotal 100 0\n")
	if !strings.Contains(builds, "WMark") {
		t.Errorf("a loop that builds a Thread every turn lost its region:\n%s", builds)
	}
}
