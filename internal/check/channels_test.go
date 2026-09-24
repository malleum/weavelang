package check

import "testing"

// A body's `channel` bindings see each other. One could always call itself and
// the ones written above it; what is new is the ones written below, which is
// what a set of local functions that call each other needs and what kept them
// at the top level with their shared constants threaded through by hand.
//
// The rule: a set tied together by a call that reads downwards is one binding,
// written where its first member is. A `channel` in no such set keeps its own
// position and everything that was in scope there, so nothing that compiled
// before compiles differently now — which is most of what these check.

func TestAChannelMayCallOneWrittenBelowIt(t *testing.T) {
	ok(t, "f n is\n  channel a m is b m\n  channel b m is mul 2 m\n  a n\n\nf 21\n")
}

func TestTwoChannelsMayCallEachOther(t *testing.T) {
	ok(t, `f n is
  channel even m is ward m (0 gives Light) (_ gives odd (sub m 1))
  channel odd m is ward m (0 gives Shadow) (_ gives even (sub m 1))
  even n

f 4
`)
}

func TestThreeChannelsInACycle(t *testing.T) {
	ok(t, `f n is
  channel a m is ward m (0 gives 1) (_ gives b (sub m 1))
  channel b m is ward m (0 gives 2) (_ gives c (sub m 1))
  channel c m is ward m (0 gives 3) (_ gives a (sub m 1))
  a n

f 5
`)
}

// The set closes over what is in scope where it begins, which is the whole
// point: the constants a search is over are bound once and seen by every
// function in it, rather than threaded through four signatures.
func TestASetClosesOverTheBodyAroundIt(t *testing.T) {
	ok(t, `walk w h is
  weave limit is mul w h
  channel down d is ward (lt limit d) (Light gives d) (Shadow gives across (add d w))
  channel across d is ward (gt limit d) (Light gives limit) (Shadow gives down (add d h))
  down 0

walk 3 4
`)
}

// What the set costs: it is one binding written where its first member is, so a
// `weave` between two of its members is not in scope for it. Reported as the
// forward reference it is.
func TestAValueBetweenTwoMembersIsNotInScope(t *testing.T) {
	fails(t, `f n is
  channel a m is b m
  weave k is 10
  channel b m is add m k
  a n

f 5
`, "cannot find `k`")
}

// And that report now says where the name actually is, rather than offering the
// nearest short name in scope — which for a local is nearly always the wrong
// guess and was nearly always what came out.
func TestAForwardReferenceSaysWhereTheNameIs(t *testing.T) {
	fails(t, "f n is\n  weave a is b\n  weave b is 2\n  add n a\n\nf 1\n",
		"is bound on line 3, below this")
}

// A `channel` that calls nothing below it is in no set, so it keeps its own
// position — and therefore every `weave` written above it, including one
// written after another channel.
func TestAChannelThatCallsNothingBelowKeepsItsPosition(t *testing.T) {
	ok(t, `f n is
  channel a m is mul 2 m
  weave k is 100
  channel g m is add k (a m)
  g n

f 5
`)
}

// Nor does being one of several change how a lone channel is generalised: it is
// still generalised at its own binding, so a later one may use it at two types.
func TestALoneChannelIsStillGeneralisedWhereItIsWritten(t *testing.T) {
	ok(t, `f n is
  channel twice g x is g (g x)
  channel go m is [air (twice (add 1) m), twice upper "a"]
  go n

f 1
`)
}

// Inside a set the members are one binding, so they are monomorphic in each
// other, exactly as mutually recursive definitions are at the top level. Worth
// pinning as the known cost rather than discovering it later.
func TestMembersOfASetAreMonomorphicInEachOther(t *testing.T) {
	fails(t, `f n is
  channel twice g x is ward n (0 gives g (g x)) (_ gives other g x)
  channel other g x is [air (twice (add 1) 1), twice upper "a"] through first through otherwise ""
  air (twice (add 1) n)

f 1
`, "`twice`")
}

// A channel that only calls itself is untouched by any of this.
func TestASelfRecursiveChannelIsUnchanged(t *testing.T) {
	ok(t, "f n is\n  channel down m is ward m (0 gives 0) (_ gives down (sub m 1))\n  down n\n\nf 5\n")
}

// A parameter of the same name is what the body means, so it makes no edge and
// no set.
func TestAParameterShadowsASiblingName(t *testing.T) {
	ok(t, `f n is
  channel a b is b n
  channel b m is mul 2 m
  a (add 1)

f 5
`)
}
