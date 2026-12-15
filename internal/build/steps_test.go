package build_test

import "testing"

// `leap` and `churn`: the two loops every year writes by hand, as verbs.

// The state after n steps, against `flow … | nth n` for every n up to sixty
// on a walk with a tail of three and a cycle of seven; a billion steps of the
// same; a list rotated a billion and seven times; a pair holding a Thread;
// zero and negative counts; and a step that never repeats. Then `churn`
// running a three-instruction machine to the end, and a step that stops
// with text. Compiled with regions, without, and without in-place updates.
func TestLeapAndChurnAnswerAsTheLoopsTheyReplaceWould(t *testing.T) {
	const src = `# A walk that settles into a cycle after a tail: the tail is 3 long, the cycle 7.
walk x is pick (lt 3 x) (inc x) (add 3 (mod (sub (mul x 3) 2) 7))

brute n is flow walk 0 through nth n else neg 1

# Text that cycles, and a state that is a pair holding a Thread.
spinlist xs is turn 1 xs

grow (i, xs) is (mod (inc i) 4, xs through turn 1)

# A step that never repeats.
onemore x is inc x

# churn: a little machine. Registers in a Thread, a program counter, a step
# that stops when the counter runs off the end.
Op is Add Earth Earth | Jmp Earth | Dec Earth

prog is [Add 0 1, Dec 1, Jmp 0]

machine (pc, regs) is
  ward pc through gte 3
    Light gives Gentled (first regs else 0)
    Shadow gives
      ward nth pc prog else Jmp 99
        Add r v gives Woven (inc pc, twist r (add v) regs)
        Dec r gives Woven (pick (eq 0 (nth r regs else 0)) 99 (inc pc), twist r dec regs)
        Jmp t gives Woven (t, regs)

[ air (under 60 through all (n gives eq (brute n) (leap n walk 0)))
, air (leap 1_000_000_000 walk 0)
, air (leap 1_000_000_007 spinlist [1 2 3 4 5])
, air (leap 999 grow (0, ["a", "bb", "ccc"]))
, air (leap 0 walk 5)
, air (leap (neg 3) walk 5)
, air (leap 100000 onemore 0)
, air (churn machine (0, [0, 5000]))
, air (churn (n gives pick (gte 10 n) (Gentled (join "" ["done ", air n])) (Woven (inc n))) 0)
]
  through join "\n"
`
	const want = `Light
3
[3 4 5 1 2]
(3, ["a" "bb" "ccc"])
5
5
100000
5001
done 10`
	stagedAnswers(t, src, want)
}

// What churn carries from one step to the next is copied out of its region
// as the region grows, the way a loop the compiler can see through does, so
// two million steps that each build a new Thread finish under a ceiling a
// fraction of what they allocate. Without the region they pass 300 MB.
func TestChurnHandsBackWhatEachStepBuilt(t *testing.T) {
	got, finished := runCapped(t, "churn.weave", `step (i, xs) is pick (eq i 2_000_000) (Gentled (sum xs)) (Woven (inc i, xs through bend (n gives mod (add n i) 1000)))

churn step (0, [1 2 3 4 5 6 7 8])
`, "", 32)
	if !finished {
		t.Fatalf("stopped at the ceiling: churn is keeping every step\n%s", got)
	}
	if got != "36" {
		t.Errorf("got %s, want 36", got)
	}
}
