package build_test

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// Two ways of writing the same loop should cost about the same. Each of the
// pairs below was, at one point, a factor of a hundred or a thousand apart —
// a local `channel` copied its collection on every turn where the same function
// at the top level wrote through it; `g | place _ k v` copied where `place g k
// v` did not; `churn` and `flow | nth` copied the state every step where
// `gentle` and a tail call did not — and nothing but a stopwatch would have
// said so, because the answers were the same.
//
// The measure is the bytes of whole collections copied, from a `-tally` build,
// rather than the time: it is exact, so the test cannot drift with the machine,
// and a copy per turn is precisely the difference that made the slow spelling
// slow. Within a factor of two, plus a little for the copies a function is
// allowed to make once on the way in.

type spelling struct{ name, a, b string }

var spellings = []spelling{
	{
		name: "channel against top-level loop",
		a: `f xs is
  channel go i acc is pick (gte 3000 i) acc (go (add i 1) (mend (mod i 100) i acc))
  go 0 xs
f (copies 3000 0) through sum`,
		b: `go i acc is pick (gte 3000 i) acc (go (add i 1) (mend (mod i 100) i acc))
go 0 (copies 3000 0) through sum`,
	},
	{
		name: "channel step against lambda step",
		a: `f xs is
  channel step acc i is mend (mod i 100) i acc
  span 1 3000 through braid step xs
f (copies 3000 0) through sum`,
		b: `f xs is span 1 3000 through braid (acc i : mend (mod i 100) i acc) xs
f (copies 3000 0) through sum`,
	},
	{
		name: "pipeline hole against nested call",
		a: `walk g n is pick (eq n 0) g (walk (g through place _ (knot (mod n 40) (mod n 37)) '#') (sub n 1))
walk (pattern (join "\n" (copies 40 (spell (copies 40 '.'))))) 3000 through cells through count (eq '#')`,
		b: `walk g n is pick (eq n 0) g (walk (place g (knot (mod n 40) (mod n 37)) '#') (sub n 1))
walk (pattern (join "\n" (copies 40 (spell (copies 40 '.'))))) 3000 through cells through count (eq '#')`,
	},
	{
		name: "churn against gentle",
		a:    `churn ((i, m) : pick (gte 3000 i) (Gentled (sum m)) (Woven (add i 1, mend (mod i 100) i m))) (0, copies 3000 0)`,
		b:    `gentle ((i, m) _ : pick (gte 3000 i) (Gentled (sum m)) (Woven (add i 1, mend (mod i 100) i m))) (0, copies 3000 0) (wheel [0]) failing 0`,
	},
	{
		name: "flow and nth against a tail call",
		a: `step m is mend (mod (len m) 100) 1 m
flow step (copies 3000 0) through nth 3000 else [] through sum`,
		b: `go n m is pick (eq n 0) m (go (sub n 1) (mend (mod (len m) 100) 1 m))
go 3000 (copies 3000 0) through sum`,
	},
	{
		name: "Twine state handed back unchanged against always updated",
		a: `step (acc, n) i is pick (odd i) (mend (mod i 100) i acc, add n 1) (acc, n)
span 1 3000 through braid step (copies 3000 0, 0) through (former) through sum`,
		b: `step (acc, n) i is (mend (mod i 100) (pick (odd i) i (nth (mod i 100) acc else 0)) acc, add n (pick (odd i) 1 0))
span 1 3000 through braid step (copies 3000 0, 0) through (former) through sum`,
	},
}

var copiedLine = regexp.MustCompile(`, ([0-9.]+) ([KMGT]?B) of it copies of whole collections`)

// copied builds src with the tally and answers its output and the bytes of
// whole collections it copied.
func copied(t *testing.T, name, src string) (string, float64) {
	t.Helper()
	dir := t.TempDir()
	bag := diag.New(name, src)
	res, err := build.Compile(name, src, build.Options{
		Output: filepath.Join(dir, "program"),
		Tally:  true,
		Opt:    "-O1",
	}, bag)
	if err != nil {
		t.Fatalf("compiling %s failed: %v\n%s", name, err, bag)
	}
	cmd := exec.Command(res.Executable)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("running %s failed: %v\n%s", name, err, errOut.String())
	}
	m := copiedLine.FindStringSubmatch(errOut.String())
	if m == nil {
		t.Fatalf("%s: no copy total in the tally:\n%s", name, errOut.String())
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	scale := map[string]float64{"B": 1, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "TB": 1 << 40}[m[2]]
	return strings.TrimSpace(out.String()), n * scale
}

func TestEquivalentSpellingsCopyAlike(t *testing.T) {
	requireCC(t)
	const slack = 256 << 10 // a few copies of the collection on the way in
	for _, s := range spellings {
		t.Run(s.name, func(t *testing.T) {
			outA, a := copied(t, "a.weave", s.a)
			outB, b := copied(t, "b.weave", s.b)
			if outA != outB {
				t.Fatalf("the two spellings disagree: %q against %q", outA, outB)
			}
			if a > 2*b+slack || b > 2*a+slack {
				t.Errorf("one spelling copies far more than the other: %.0f bytes against %.0f", a, b)
			}
		})
	}
}
