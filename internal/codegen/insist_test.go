package codegen

import (
	"strings"
	"testing"
)

func genDiags(t *testing.T, src string, opts Options) string {
	t.Helper()
	bag, file, info := parseAndCheck(t, src)
	Generate(file, info, bag, opts)
	return bag.String()
}

// A loop marked `inplace` that does write its collections in place compiles
// to the same C it would unmarked: the marker is a check, not a transformation.
func TestAnInplaceLoopCompilesAsItWouldUnmarked(t *testing.T) {
	loop := "play n xs where eq 0 n is sum xs\nplay n xs is play (dec n) (mend (mod n 3) n xs)\n\nplay 10 [0 0 0]\n"
	// The overflow sites quote the line, which the marker is on, so they are
	// the one thing allowed to differ.
	unsited := func(c string) string {
		var keep []string
		for _, l := range strings.Split(c, "\n") {
			if !strings.HasPrefix(l, "static const WSite") {
				keep = append(keep, l)
			}
		}
		return strings.Join(keep, "\n")
	}
	plain := unsited(generate(t, loop))
	marked := unsited(generate(t, "inplace "+loop))
	if plain != marked {
		t.Errorf("marking the loop changed its C")
	}
	if !strings.Contains(marked, "wp_mend_owned") {
		t.Errorf("the loop does not write in place:\n%s", marked)
	}
}

// One that would copy is refused, at the mention -why would name, with its
// hint; one that is not a loop, or is remembered, is refused for that.
func TestAnInplaceLoopThatWouldCopyIsRefused(t *testing.T) {
	for _, c := range []struct{ name, src, want, hint string }{
		{"read after the update",
			"inplace go n xs acc is pick (eq 0 n) acc (go (dec n) (mend 0 n xs) (add acc (first xs else 0)))\n\ngo 3 [1 2 3] 0\n",
			"`go` is marked `inplace`, but it copies `xs` on every turn", "after the update beside it"},
		{"a second name for it",
			"inplace go n xs is\n  weave also is xs\n  pick (eq 0 n) (sum also) (go (dec n) (mend 0 n xs))\n\ngo 3 [1 2 3]\n",
			"`go` is marked `inplace`, but it copies `xs` on every turn", "second reference"},
		{"not a loop",
			"inplace once xs is mend 0 1 xs\n\nonce [1 2]\n",
			"`once` is marked `inplace` but never calls itself in tail position", "calling itself last"},
		{"remembered",
			"remember inplace f n xs is pick (eq 0 n) (sum xs) (f (dec n) (mend 0 n xs))\n\nf 2 [1 2]\n",
			"`f` is marked both `inplace` and `remember`", "drop one"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := genDiags(t, c.src, Options{})
			if !strings.Contains(got, c.want) || !strings.Contains(got, c.hint) {
				t.Errorf("want %q with hint %q, got:\n%s", c.want, c.hint, got)
			}
		})
	}
}

// A parameter the loop only reads is not held to anything, and a build that
// turns in-place updates off on purpose does not check.
func TestInplaceAsksOnlyAboutWhatIsUpdated(t *testing.T) {
	src := "inplace go n xs total where eq 0 n is total\ngo n xs total is go (dec n) xs (add total (len xs))\n\ngo 3 [1 2] 0\n"
	if got := genDiags(t, src, Options{}); got != "" {
		t.Errorf("a loop that only reads its Thread was refused:\n%s", got)
	}
	bad := "inplace go n xs acc is pick (eq 0 n) acc (go (dec n) (mend 0 n xs) (add acc (first xs else 0)))\n\ngo 3 [1 2 3] 0\n"
	if got := genDiags(t, bad, Options{DisableInPlace: true}); got != "" {
		t.Errorf("-no-in-place still checked:\n%s", got)
	}
}
