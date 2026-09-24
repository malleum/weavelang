package build_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/build"
	"github.com/malleum/weave/internal/diag"
)

// `weave build -why` answers the question `-tally` could only raise. A tally
// says a program held 300 MB and which line allocated it; it cannot say that
// the line allocated it because a collection threaded through a loop had to be
// copied every turn, nor which mention of that collection lost it. The
// difference between `wp_mend_owned` and `wp_mend` is a whole buffer a turn, and
// until now the only way to see which one you got was to read the generated C.
//
// It is a report and not a diagnostic: nothing about the program changes, a
// program with nothing to explain says nothing, and a program that would not
// compile never gets here.

// why compiles src asking for the report, and answers it.
func why(t *testing.T, name, src string) string {
	t.Helper()
	requireCC(t)

	bag := diag.New(name, src)
	res, err := build.Compile(name, src, build.Options{
		Output: filepath.Join(t.TempDir(), "program"),
		Why:    true,
	}, bag)
	if err != nil {
		if !bag.Empty() {
			t.Fatalf("compiling %s failed:\n%s", name, bag)
		}
		t.Fatalf("compiling %s failed: %v", name, err)
	}
	return res.Why
}

// The four ways a loop loses its collection, each reported with the mention
// that lost it rather than with the definition it was declared in — the line
// the reader has to change is the one the caret is under.
func TestWhyNamesTheMentionThatLostIt(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"bound to a second name", `step rows 0 is rows
step rows n is
  weave alias is rows
  step (mend 0 (len alias) rows) (sub n 1)

step [1 2 3 4] 3
`, "named here, where a second reference to it could outlive the call"},

		{"captured by a lambda", `step rows 0 is rows
step rows n is
  weave peek is (i : nth i rows)
  step (mend 0 (peek 0 else 0) rows) (sub n 1)

step [1 2 3 4] 3
`, "captures `rows`"},

		{"named twice in one call", `step rows 0 is rows
step rows n is
  weave both is weld rows rows
  step (mend 0 (len both) rows) (sub n 1)

step [1 2 3 4] 3
`, "named twice in one call"},

		{"read after the update beside it", `step rows n acc is ward n
  0 gives acc
  _ gives step (mend 0 n rows) (sub n 1) (add acc (len rows))

step [1 2 3 4] 3 0
`, "would see a write that the program has not made yet"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := why(t, "why.weave", tc.src)
			if got == "" {
				t.Fatal("expected an explanation, got none")
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("expected %q in:\n%s", tc.want, got)
			}
			if !strings.Contains(got, "copies `rows`") {
				t.Errorf("the report does not say what is being copied:\n%s", got)
			}
		})
	}
}

// A loop that does write through has nothing to explain, and says nothing. A
// report that fires on every program is one nobody reads.
func TestWhySaysNothingWhenNothingIsLost(t *testing.T) {
	got := why(t, "quiet.weave", `step rows 0 is rows
step rows n is step (mend 0 n rows) (sub n 1)

step [1 2 3 4] 3
`)
	if got != "" {
		t.Errorf("expected no explanation, got:\n%s", got)
	}
}

// Nor does a loop that never updates its collection at all. Nothing was lost
// there — there was nothing to gain — and saying so would bury the reports that
// matter under one for every function that reads a Thread.
func TestWhySaysNothingWhenThereWasNothingToGain(t *testing.T) {
	got := why(t, "reads.weave", `step rows 0 acc is acc
step rows n acc is step rows (sub n 1) (add acc (len rows))

step [1 2 3 4] 3 0
`)
	if got != "" {
		t.Errorf("expected no explanation, got:\n%s", got)
	}
}

// One mention, one line. Several analyses walk the same body, so one lambda
// that captures the collection can lose it four times over — all the same
// sentence and the same caret.
func TestWhyReportsEachMentionOnce(t *testing.T) {
	got := why(t, "once.weave", `step a k is
  weave peek is (i : len a)
  put a k (peek 0)

[1, 2, 3] | braid step (web []) | len
`)
	if n := strings.Count(got, "hint:"); n != 1 {
		t.Errorf("expected one explanation, got %d:\n%s", n, got)
	}
}

// And the report changes nothing about the program that comes out, which is
// what makes it safe to leave on.
func TestWhyChangesNothingAboutTheProgram(t *testing.T) {
	requireCC(t)

	const src = `step rows 0 is rows
step rows n is
  weave alias is rows
  step (mend 0 (len alias) rows) (sub n 1)

step [1 2 3 4] 3 | sum
`
	compile := func(want bool) string {
		bag := diag.New("same.weave", src)
		res, err := build.Compile("same.weave", src, build.Options{
			Output: filepath.Join(t.TempDir(), "program"),
			KeepC:  true,
			Why:    want,
		}, bag)
		if err != nil {
			t.Fatalf("compiling failed: %v\n%s", err, bag)
		}
		c, err := os.ReadFile(res.CFile)
		if err != nil {
			t.Fatal(err)
		}
		return string(c)
	}
	if with, without := compile(true), compile(false); with != without {
		t.Error("asking why changed the generated program")
	}
}
