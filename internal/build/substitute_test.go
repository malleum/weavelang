package build_test

import "testing"

// A definition inlined with a verb short of its arguments as one of its own
// says the verb where the parameter is applied (substitute.go). These are the
// shapes that could tell: a lambda in the body that binds the same name, a
// body with a local binding (which keeps the closure), the parameter applied
// twice, passed on as a value, used inside a lambda of the body's own, and a
// field update partly applied inside a Thread update. The answers are the
// ones the compiler gave before.
func TestAPartlyAppliedVerbSaidWhereItIsAppliedAnswersAsBefore(t *testing.T) {
	const src = `# A definition inlined as a fold's step, partly applied to a verb.
apply f acc x is add acc (f x)

shadow f acc x is add acc (under 3 through bend (f gives f) through sum through add (f x))

viaLet f acc x is
  weave y is f x
  add acc y

twice f acc x is add acc (f (f x))

passed f acc x is add acc (under 4 through bend f through sum)

nest f acc x is add acc (under 3 through bend (y gives f (add x y)) through sum)

Rec is Rec (vals (Thread Earth)) (n Earth)

grow xs i is twist (mod i 3) (twist vals (weld [i])) xs

[ under 100 through braid (apply (mul 3)) 0
, under 100 through braid (shadow (add 7)) 0
, under 100 through braid (viaLet (sub 1000)) 0
, under 100 through braid (twice (add 2)) 0
, under 50 through braid (passed (mul 2)) 0
, under 50 through braid (nest (max 5)) 0
, under 20 through braid grow (copies 3 (Rec [] 0)) as vals as len through sum
]
  as air
  through join "\n"
`
	const want = `14850
5950
95050
5350
600
3856
20`
	stagedAnswers(t, src, want)
}
