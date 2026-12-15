package check

import (
	"strings"
	"testing"

	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/style"
	"github.com/malleum/weave/internal/types"
)

// run checks src and returns the diagnostics as one string.
func run(t *testing.T, src string) (*Info, string) {
	t.Helper()
	bag := diag.New("test.weave", src)
	file := parser.Parse(src, bag)
	if !bag.Empty() {
		t.Fatalf("source does not parse:\n%s", bag)
	}
	info := File(file, bag)
	// Warnings are left out: a program that draws one still checks, and the
	// tests that want one ask the bag for it.
	return info, bag.RenderedErrors(style.Plain())
}

// ok checks that src has no diagnostics and returns the inferred types.
func ok(t *testing.T, src string) *Info {
	t.Helper()
	info, errs := run(t, src)
	if errs != "" {
		t.Fatalf("unexpected errors for:\n%s\n\n%s", src, errs)
	}
	return info
}

// fails checks that src reports an error mentioning want.
func fails(t *testing.T, src, want string) {
	t.Helper()
	_, errs := run(t, src)
	if errs == "" {
		t.Fatalf("expected an error mentioning %q, but checking succeeded:\n%s", want, src)
	}
	if !strings.Contains(errs, want) {
		t.Errorf("expected an error mentioning %q, got:\n%s", want, errs)
	}
}

func declType(t *testing.T, info *Info, name string) string {
	t.Helper()
	sch, found := info.Decls[name]
	if !found {
		t.Fatalf("no type recorded for %q", name)
	}
	return types.SchemeString(sch)
}

// ------------------------------------------------------------------ literals

func TestLiteralTypes(t *testing.T) {
	info := ok(t, "a is 1\nb is 1.5\nc is 'x'\nd is \"hi\"\ne is Light\na")
	for name, want := range map[string]string{
		"a": "Earth", "b": "Water", "c": "Fire", "d": "Air", "e": "Spirit",
	} {
		if got := declType(t, info, name); got != want {
			t.Errorf("%s :: %s, want %s", name, got, want)
		}
	}
}

// --------------------------------------------------------------- application

func TestPipelineInfersThroughStdlib(t *testing.T) {
	info := ok(t, "nums is Source | lines | bend earth | bend (otherwise 0)\nnums | sum")
	if got := declType(t, info, "nums"); got != "Thread Earth" {
		t.Errorf("nums :: %s", got)
	}
	if got := types.String(info.Output); got != "Earth" {
		t.Errorf("output :: %s", got)
	}
}

func TestArgumentTypeMismatchIsCaught(t *testing.T) {
	// A number literal is not committed to a Power, so what fails here is the
	// Talent — which says more than a shape mismatch would.
	fails(t, `a is add 1 "two"`+"\na", "Air has no Reckon Talent")
	// With one side already committed the message is the ordinary shape one.
	fails(t, "a is add 1.0 'x'\na", "expects Water here, but found Fire")
}

func TestApplyingANonFunction(t *testing.T) {
	fails(t, "a is 1 2\na", "not a function")
}

func TestUnknownNameSuggests(t *testing.T) {
	_, errs := run(t, "a is bendd (add 1) [1 2]\na")
	if !strings.Contains(errs, "cannot find `bendd`") {
		t.Errorf("got:\n%s", errs)
	}
	if !strings.Contains(errs, "did you mean `bend`?") {
		t.Errorf("expected a suggestion, got:\n%s", errs)
	}
}

// ------------------------------------------------------------- polymorphism

func TestGeneralizationAllowsTwoUses(t *testing.T) {
	// `pair` is used at two element types, which only works if it was
	// generalised before its uses were checked.
	src := `
pair x is (x, x)
both is (pair 1, pair "a")
both
`
	ok(t, src)
}

func TestLocalBindingIsGeneralized(t *testing.T) {
	src := `
main is
  channel twice f x is f (f x)
  (twice (add 1) 0, twice not Light)
main
`
	ok(t, src)
}

func TestPolymorphicIdentityStaysPolymorphic(t *testing.T) {
	info := ok(t, "same x is x\nsame 1")
	if got := declType(t, info, "same"); got != "a -> a" {
		t.Errorf("same :: %s, want a -> a", got)
	}
}

func TestRecursionInfers(t *testing.T) {
	info := ok(t, "count2 n is\n  ward n\n    0 : 0\n    _ : count2 (sub n 1)\ncount2 5")
	if got := declType(t, info, "count2"); got != "Earth -> Earth" {
		t.Errorf("count2 :: %s", got)
	}
}

func TestMutualRecursionInfers(t *testing.T) {
	src := `
isEven n is
  ward n
    0 : Light
    _ : isOdd (sub n 1)

isOdd n is
  ward n
    0 : Shadow
    _ : isEven (sub n 1)

isEven 10
`
	info := ok(t, src)
	if got := declType(t, info, "isEven"); got != "Earth -> Spirit" {
		t.Errorf("isEven :: %s", got)
	}
}

func TestOccursCheckRejectsInfiniteType(t *testing.T) {
	fails(t, "a f is f f\na", "contain itself")
}

// -------------------------------------------------------------- annotations

func TestSignatureIsHonoured(t *testing.T) {
	info := ok(t, "twice :: Earth -> Earth\ntwice n is mul 2 n\ntwice 3")
	if got := declType(t, info, "twice"); got != "Earth -> Earth" {
		t.Errorf("twice :: %s", got)
	}
}

func TestSignatureMismatchIsCaught(t *testing.T) {
	// The signature says Air; `mul` needs Reckon, which Air does not have.
	fails(t, "twice :: Air -> Air\ntwice n is mul 2 n\ntwice \"x\"", "Air has no Reckon Talent")
}

// A signature decides what a parameter is before the body is read, not after.
// `first name` answers a Fire out of text and an element out of a Thread, and
// the stage of a chain with a hole in it is settled before its clause is
// finished — so this was told it took a Thread of Fire, and the hint was to
// give it the signature it already had.
func TestASignatureSaysAParameterIsTextBeforeTheBodyIsRead(t *testing.T) {
	src := "reg :: Air -> Earth\nreg name is ord (first name else 'a') through sub _ 97\n\nreg \"c\"\n"
	info := ok(t, src)
	if got := declType(t, info, "reg"); got != "Air -> Earth" {
		t.Errorf("reg :: %s", got)
	}
	// Disagreeing with the signature is still found, in the same words.
	fails(t, "reg :: Air -> Earth\nreg name is name through sum\n\nreg \"c\"\n", "")
	fails(t, "twice :: Air -> Air\ntwice n is mul 2 n\ntwice \"x\"", "Air has no Reckon Talent")
}

func TestUnknownTypeInSignature(t *testing.T) {
	fails(t, "f :: Threed a -> Earth\nf xs is 1\nf [1]", "unknown type `Threed`")
}

func TestTypeConstructorArity(t *testing.T) {
	fails(t, "f :: Thread -> Earth\nf xs is 1\nf [1]", "takes 1 type argument")
}

// ------------------------------------------------------------------ talents

func TestReckonRejectsText(t *testing.T) {
	fails(t, `a is add "x" "y"`+"\na", "Reckon")
}

func TestReckonAcceptsWater(t *testing.T) {
	info := ok(t, "a is add 1.5 2.5\na")
	if got := declType(t, info, "a"); got != "Water" {
		t.Errorf("a :: %s", got)
	}
}

func TestOrdRejectsUnorderedType(t *testing.T) {
	// Spirit has Eq but not Ord, so it cannot be sorted.
	fails(t, "a is sort [Light Shadow]\na", "Ord")
}

func TestEqOnThreadRequiresEqElement(t *testing.T) {
	// The element type is what actually needs Eq.
	ok(t, "a is eq [1 2] [1 2]\na")
}

// A program's output has to be printable, and a function is not. The message
// says what it is rather than which Talent it lacks, because "a function has no
// Show Talent" names the symptom: the mistake is nearly always a call left
// short of its arguments.
func TestOutputMustBeShowable(t *testing.T) {
	fails(t, "a is (n : n)\na", "a program's output is a function")
	fails(t, "add 1\n", "a program's output is a function")

	// A non-function without Show still names the Talent.
	fails(t, "f n is add n 1\n\nair [f]\n", "Talent")
}

func TestConstraintAppearsInScheme(t *testing.T) {
	info := ok(t, "double n is add n n\ndouble 1")
	got := declType(t, info, "double")
	if !strings.Contains(got, "Reckon") {
		t.Errorf("expected a Reckon constraint, got: %s", got)
	}
}

// ------------------------------------------------------------------- ward

func TestWardArmsMustAgree(t *testing.T) {
	fails(t, "a is\n  ward Light\n    Light : 1\n    Shadow : \"x\"\na", "ward arm")
}

func TestWardBindsPatternVariables(t *testing.T) {
	info := ok(t, "a is\n  ward (first [1 2])\n    Held n : n\n    Stilled : 0\na")
	if got := declType(t, info, "a"); got != "Earth" {
		t.Errorf("a :: %s", got)
	}
}

func TestPatternTypeMismatch(t *testing.T) {
	fails(t, "a is\n  ward 1\n    'x' : 1\n    _ : 2\na", "Fire")
}

func TestConstructorArityInPattern(t *testing.T) {
	fails(t, "a is\n  ward (first [1])\n    Held : 1\n    Stilled : 0\na", "carries 1 value")
}

// --------------------------------------------------------- exhaustiveness

func TestMissingStilledIsCaught(t *testing.T) {
	src := "a is\n  ward (first [1 2])\n    Held n : n\na"
	_, errs := run(t, src)
	if !strings.Contains(errs, "does not handle every case") {
		t.Fatalf("expected an exhaustiveness error, got:\n%s", errs)
	}
	if !strings.Contains(errs, "Stilled") {
		t.Errorf("witness should name Stilled, got:\n%s", errs)
	}
}

func TestMissingSpiritCaseIsCaught(t *testing.T) {
	src := "a is\n  ward Light\n    Light : 1\na"
	_, errs := run(t, src)
	if !strings.Contains(errs, "Shadow") {
		t.Errorf("expected Shadow to be reported missing, got:\n%s", errs)
	}
}

func TestWildcardMakesExhaustive(t *testing.T) {
	ok(t, "a is\n  ward (first [1 2])\n    Held n : n\n    _ : 0\na")
}

func TestVariableArmMakesExhaustive(t *testing.T) {
	ok(t, "a is\n  ward (first [1 2])\n    Held n : n\n    other : 0\na")
}

func TestLiteralMatchNeedsCatchAll(t *testing.T) {
	src := "a is\n  ward 3\n    0 : 1\n    1 : 2\na"
	_, errs := run(t, src)
	if !strings.Contains(errs, "does not handle every case") {
		t.Errorf("matching Earth literals needs a catch-all, got:\n%s", errs)
	}
}

func TestNestedPatternGapIsFound(t *testing.T) {
	// Held is covered, Stilled is covered, but `Held Shadow` is not.
	src := `
a a1 is
  ward a1
    Held Light : 1
    Stilled : 0
a (first [Light])
`
	_, errs := run(t, src)
	if !strings.Contains(errs, "Held Shadow") {
		t.Errorf("expected `Held Shadow` as the witness, got:\n%s", errs)
	}
}

func TestTupleExhaustiveness(t *testing.T) {
	src := `
a p is
  ward p
    (Light, Light) : 1
    (Light, Shadow) : 2
    (Shadow, Light) : 3
    (Shadow, Shadow) : 4
a (Light, Shadow)
`
	ok(t, src)
}

func TestTupleGapIsFound(t *testing.T) {
	src := `
a p is
  ward p
    (Light, Light) : 1
    (Shadow, Shadow) : 4
a (Light, Shadow)
`
	_, errs := run(t, src)
	if !strings.Contains(errs, "does not handle every case") {
		t.Errorf("expected a gap, got:\n%s", errs)
	}
}

func TestUnreachableArmIsReported(t *testing.T) {
	src := "a is\n  ward Light\n    _ : 1\n    Light : 2\na"
	_, errs := run(t, src)
	if !strings.Contains(errs, "can never match") {
		t.Errorf("expected an unreachable-arm warning, got:\n%s", errs)
	}
}

func TestDuplicateArmIsReported(t *testing.T) {
	src := "a is\n  ward Light\n    Light : 1\n    Light : 2\n    Shadow : 3\na"
	_, errs := run(t, src)
	if !strings.Contains(errs, "can never match") {
		t.Errorf("expected the duplicate arm to be reported, got:\n%s", errs)
	}
}

func TestMultiClauseCoverageIsChecked(t *testing.T) {
	src := "f Light is 1\nf 2"
	_, errs := run(t, src)
	if !strings.Contains(errs, "does not handle every case") {
		t.Errorf("expected clause coverage to be checked, got:\n%s", errs)
	}
}

func TestMultiClauseWithCatchAllIsFine(t *testing.T) {
	ok(t, "fib 0 is 0\nfib 1 is 1\nfib n is add (fib (sub n 1)) (fib (sub n 2))\nfib 10")
}

func TestUnreachableClauseIsReported(t *testing.T) {
	src := "f n is 1\nf 0 is 2\nf 3"
	_, errs := run(t, src)
	if !strings.Contains(errs, "can never match") {
		t.Errorf("expected the shadowed clause to be reported, got:\n%s", errs)
	}
}

// ------------------------------------------------ reading a Power from text

// The Power readers are ordinary verbs — that is the point of them. Each is
// Air -> Hold of its own Power, so a failure is a Stilled the caller has to
// handle rather than a second return value.
func TestPowerReadersAreOrdinaryVerbs(t *testing.T) {
	for _, c := range []struct{ verb, want string }{
		{"earth", "Hold Earth"},
		{"water", "Hold Water"},
		{"fire", "Hold Fire"},
	} {
		info := ok(t, "a is "+c.verb+" \"1\"\na")
		if got := declType(t, info, "a"); got != c.want {
			t.Errorf("%s :: Air -> %s, but a :: %s", c.verb, c.want, got)
		}
	}
}

func TestPowerReaderRejectsNonText(t *testing.T) {
	fails(t, "a is earth 3\na", "Air")
}

func TestPowerReaderPartialApplication(t *testing.T) {
	info := ok(t, "a is bend water (lines Source)\na")
	if got := declType(t, info, "a"); got != "Thread (Hold Water)" {
		t.Errorf("a :: %s", got)
	}
}

// ------------------------------------------------------------------- misc

func TestDuplicateTopLevelName(t *testing.T) {
	// Two clauses are fine; two separate definitions with different arity are
	// what the parser rejects. Same-name, same-arity clauses collect instead.
	ok(t, "f 0 is 1\nf _ is 2\nf 1")
}

func TestDuplicateBindingInPattern(t *testing.T) {
	fails(t, "f (x, x) is x\nf (1, 2)", "bound twice")
}

func TestWebLiteralKeysNeedEq(t *testing.T) {
	info := ok(t, `a is {"x" : 1  "y" : 2}`+"\nkeys a")
	if got := declType(t, info, "a"); got != "Web Air Earth" {
		t.Errorf("a :: %s", got)
	}
}

func TestThreadLiteralElementsMustAgree(t *testing.T) {
	fails(t, `a is [1 "x"]`+"\na", "Thread element")
}

func TestGridProgramChecks(t *testing.T) {
	src := `
busy g k is
  ward cell g k
    Held '#' : gte 2 (count (eq '#') (nb4 g k))
    _        : Shadow

sheet is Source through pattern

sheet | knots | sift (busy sheet) | len
`
	info := ok(t, src)
	if got := declType(t, info, "busy"); got != "Pattern Fire -> Knot -> Spirit" {
		t.Errorf("busy :: %s", got)
	}
}

// checkSource parses and checks src, returning the bag so a test can look at
// where a diagnostic landed rather than only at what it says.
func checkSource(t *testing.T, src string) *diag.Bag {
	t.Helper()
	bag := diag.New("test.weave", src)
	file := parser.Parse(src, bag)
	if !bag.Empty() {
		t.Fatalf("source does not parse:\n%s", bag)
	}
	File(file, bag)
	return bag
}

// ------------------------------------------------------- number literals

// `1` is not committed to a Power until the definition around it decides. That
// is what makes a Water function writable without spelling `1.0` everywhere —
// and what stops the error landing two lines from the mistake.
func TestNumberLiteralsTakeTheirPowerFromContext(t *testing.T) {
	info := ok(t, "fact 1.0 is 1.0\nfact n is mul n (fact (sub n 1))\nfact 5.0\n")
	if got := declType(t, info, "fact"); got != "Water -> Water" {
		t.Errorf("fact :: %s", got)
	}

	// A signature decides it where nothing else would.
	info = ok(t, "half :: Water -> Water\nhalf x is div x 2\nhalf 9.0\n")
	if got := declType(t, info, "half"); got != "Water -> Water" {
		t.Errorf("half :: %s", got)
	}

	// Inside a lambda over Waters, likewise.
	ok(t, "a is [1.5 2.5] | bend (x : mul x 2) | sum\na\n")
}

// Nothing that used to be an Earth stops being one. A literal the definition
// leaves undecided settles on Earth before it is generalised, which is both
// what a reader expects and what the compilation model requires: a value of
// type `a where Reckon a` has no representation.
func TestUndecidedNumberLiteralsAreEarths(t *testing.T) {
	for _, c := range []struct{ src, name, want string }{
		{"x is 1\nx\n", "x", "Earth"},
		{"f x is add x 1\nf 1\n", "f", "Earth -> Earth"},
		{"tri 0 is 0\ntri n is add n (tri (sub n 1))\ntri 3\n", "tri", "Earth -> Earth"},
		{"half x is div x 2\nhalf 4\n", "half", "Earth -> Earth"},
	} {
		info := ok(t, c.src)
		if got := declType(t, info, c.name); got != c.want {
			t.Errorf("%s :: %s, want %s", c.name, got, c.want)
		}
	}
}

// A literal cannot become something with no Reckon Talent.
func TestNumberLiteralsStayNumbers(t *testing.T) {
	fails(t, `a is add 1 "two"`+"\na", "Air has no Reckon Talent")
	fails(t, "a is 1 2\na", "not a function")
}

// ------------------------------------------------------- Thread patterns

// A Thread's length is not drawn from a finite set, so a list of fixed-length
// patterns is never exhaustive — but `[]` together with `[x ..rest]` names
// every shape there is, which is the pair that has to work without a `_`.
func TestThreadPatternExhaustiveness(t *testing.T) {
	ok(t, "total [] is 0\ntotal [x ..rest] is add x (total rest)\ntotal [1 2]\n")
	ok(t, "f [] is 0\nf [a] is a\nf [a ..r] is a\nf [1 2]\n")

	fails(t, "f [a b] is a\nf [1 2]\n", "does not handle every case")
	fails(t, "f [a ..r] is a\nf [1 2]\n", "does not handle every case")
}

// A shorter rest pattern shadows every longer fixed one.
func TestThreadPatternReachability(t *testing.T) {
	_, errs := run(t, "f [a ..r] is a\nf [a b] is a\nf [_ ..z] is 0\nf [1 2]\n")
	if !strings.Contains(errs, "can never match") {
		t.Errorf("expected the shadowed clause to be reported, got:\n%s", errs)
	}
}

func TestThreadPatternTypes(t *testing.T) {
	info := ok(t, "f [a b] is add a b\nf _ is 0\nf [1 2]\n")
	if got := declType(t, info, "f"); got != "Thread Earth -> Earth" {
		t.Errorf("f :: %s", got)
	}
	// The rest is a Thread of the element type, not the element type — and
	// nothing here pins the element down, so it stays polymorphic.
	info = ok(t, "g [x ..rest] is rest\ng _ is []\ng [1 2]\n")
	if got := declType(t, info, "g"); got != "Thread a -> Thread a" {
		t.Errorf("g :: %s", got)
	}
}

// ------------------------------------------------------- where a failure lands

// A pipeline's argument is everything to the left of it, so blaming the
// argument put the caret under the first stage for a mistake in the last. The
// stage that could not accept what it was handed is the interesting end.
func TestAPipelineBlamesTheStageThatFailed(t *testing.T) {
	cases := []struct {
		name, src string
		line, col int
	}{
		{
			// `pairs` yields tuples, so `first p` inside the `sift` — which
			// reads an element out of a Thread or text, not a pair — is
			// where this goes wrong, at column 40: the failing stage, and
			// the call in it that failed.
			name: "the failing stage, not the first one",
			src:  "Source | fires | pairs | sift (p : eq (first p) (last p)) | len\n",
			line: 1, col: 40,
		},
		{
			// A stage written as a bare name has no position of its own, so
			// the `|` in front of it is the next best thing.
			name: "a bare stage is blamed on its pipe",
			src:  "[1 2 3] | fires | len\n",
			line: 1, col: 9,
		},
		{
			name: "through reads the same way",
			src:  "Source\n  through fires\n  through pairs\n  through sift (p : eq (first p) (last p))\n",
			line: 4, col: 25,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bag := checkSource(t, c.src)
			if bag.Empty() {
				t.Fatal("expected a type error")
			}
			got := bag.All()[0]
			if got.Pos.Line != c.line || got.Pos.Col != c.col {
				t.Errorf("reported at %d:%d, want %d:%d\n%s",
					got.Pos.Line, got.Pos.Col, c.line, c.col, bag)
			}
		})
	}
}

// An ordinary call still blames the argument, which is where the mistake is.
func TestAPlainCallBlamesTheArgument(t *testing.T) {
	bag := checkSource(t, "a is add 1 \"two\"\na\n")
	if bag.Empty() {
		t.Fatal("expected a type error")
	}
	if got := bag.All()[0]; got.Pos.Col != 12 {
		t.Errorf("reported at column %d, want 12\n%s", got.Pos.Col, bag)
	}
}

// Piping a collection into a verb that names it first used to fail with a
// Talent complaint about the type the verb wanted in a slot the author was not
// thinking about, which said nothing about what had gone wrong. The convention
// is deliberate — it is what lets a Web thread through a fold — so the error
// has to teach it.
func TestPipingIntoACollectionVerbSaysSo(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a Web", "w is web [(1, 2)]\na is w | put 3 4\nlen a\n",
			"`put` names its Web first"},
		{"a Circle", "c is circle [1]\na is c | insert 5\nlen (members a)\n",
			"`insert` names its Circle first"},
		{"reading one", "w is web [(1, 2)]\na is w | get 1\nair a\n",
			"`get` names its Web first"},
		{"a Pattern", "g is \"ab\" | pattern\na is g | place (knot 0 0) 'x'\ncells a | len\n",
			"`place` names its Pattern first"},
		{"a Link", "l is link [1 2]\na is l | bind 1 2\nclumped a | len\n",
			"`bind` names its Link first"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { fails(t, c.src, c.want) })
	}
}

// The other half, and the reason this cannot simply refuse `| put`: piping the
// *value* in is how a Web verb belongs in a pipeline, and it type-checks.
func TestPipingTheValueIntoACollectionVerbIsFine(t *testing.T) {
	ok(t, "w is web [(1, 2)]\na is 9 | put w 3\nlen a\n")
	ok(t, "c is circle [1]\na is 5 | insert c\nmembers a | len\n")
}

// A binding may take its value apart the way a parameter does.
func TestABindingTakesItsValueApart(t *testing.T) {
	info := ok(t, "f p is\n  weave (a, b) is p\n  add a b\n\nf (1, 2)\n")
	if got := declType(t, info, "f"); got != "(a, a) -> a  where Reckon a" {
		t.Errorf("f :: %s", got)
	}
	ok(t, "f p is\n  weave ((a, b), c) is p\n  add a (add b c)\n\nf ((1, 2), 3)\n")
	ok(t, "f p is\n  weave (a, _) is p\n  a\n\nf (1, 2)\n")
	ok(t, "f p is weave (a, b) is p into add a b\n\nf (1, 2)\n")
	// The names are in scope for later bindings, not only for the body.
	ok(t, "f p is\n  weave (a, b) is p\n  weave s is add a b\n  mul s 2\n\nf (1, 2)\n")
}

// The pattern has to line up with what the value is.
func TestABindingPatternIsChecked(t *testing.T) {
	fails(t, "f p is\n  weave (a, b) is p\n  add a b\n\nf 1\n", "Reckon")
	fails(t, "f p is\n  weave (a, b) is p\n  add a b\n\nf (1, \"x\")\n", "Reckon")
}

// One pattern and no alternative, so it has to cover everything — the same rule
// a one-armed ward is held to, reported the same way.
func TestARefutableBindingSaysSo(t *testing.T) {
	fails(t, "f h is\n  weave (Held n) is h\n  n\n\nf (nth 0 [5])\n",
		"this binding does not handle every case")
	fails(t, "f xs is\n  weave [a, b] is xs\n  add a b\n\nf [1 2]\n",
		"this binding does not handle every case")
}

// A top-level definition may take its value apart too. It expands into one
// hidden definition holding the value and a projection per name, so the value
// is worked out once however many names read it.
func TestATopLevelDefinitionTakesItsValueApart(t *testing.T) {
	ok(t, "(a, b) is (1, 2)\n\nadd a b\n")
	ok(t, "((a, b), c) is ((1, 2), 3)\n\nadd a (add b c)\n")
	ok(t, "(a, _) is (7, 9)\n\na\n")
	// Order does not matter: a top-level value is an accessor, not a statement.
	ok(t, "total is add w h\n\n(w, h) is (3, 4)\n\ntotal\n")
	// Two of them do not collide.
	ok(t, "(a, b) is (1, 2)\n\n(c, d) is (3, 4)\n\nadd (add a b) (add c d)\n")
	fails(t, "(a, b) is 1\n\nadd a b\n", "this Twine pattern is (a, b), but Earth was expected")
}

// The generated wards say what the reader wrote, and say it once rather than
// once per name the pattern binds.
func TestARefutableTopLevelBindingIsReportedOnce(t *testing.T) {
	bag := checkSource(t, "[a, b] is [1 2]\n\nadd a b\n")
	if n := len(bag.All()); n != 1 {
		t.Errorf("expected one diagnostic, got %d:\n%s", n, bag)
	}
	if !strings.Contains(bag.String(), "this binding does not handle every case") {
		t.Errorf("got:\n%s", bag)
	}
}

// `nth`, `first` and `last` answer with an element, and what an element is
// depends on what it came out of. That is a relation between two types rather
// than a property of one, so it rides as a Strand constraint rather than a
// Talent.
func TestTheElementVerbsReadTextToo(t *testing.T) {
	info := ok(t, "second is nth 1 \"hello\" else '?'\n\nair second\n")
	if got := declType(t, info, "second"); got != "Fire" {
		t.Errorf("second :: %s", got)
	}
	ok(t, "air (first \"hi\" else '?')\n")
	ok(t, "air (last \"hi\" else '?')\n")
	// The Thread reading is untouched, including its element type.
	ok(t, "air (nth 0 [[1 2] [3]] else [])\n")
	ok(t, "f xs is first xs else 0\n\nair (f [7 8])\n")
	// A container that is neither is a mistake, reported at the verb.
	fails(t, "air (first (web [(1, 2)]) else 0)\n", "`first` takes a Thread or some text, and this is Web Earth Earth")
	fails(t, "air (nth 0 5 else 0)\n", "`nth` takes a Thread or some text, and this is Earth")
}

// The container has to be known where the verb is written. Anywhere it is not,
// the Thread reading is what it settles on — which is what the language did
// before text was carried at all, and what a reader expects.
func TestTheElementVerbsSettleOnThread(t *testing.T) {
	// A helper generalises over Threads, so text at the call site is refused
	// rather than silently reinterpreted.
	fails(t, "head xs is first xs\n\nair (head \"ab\")\n", "expects Thread a here, but found Air")
	// Passed as a value with nothing applied, it is a Thread verb.
	ok(t, "air ([[1 2] [3]] | bend first | heal)\n")
}

// ---------------------------------------------------------------- guards

// A `where` condition answers Spirit, and it is read in the scope the pattern
// bound — naming what the pattern took apart is the point of it.
func TestAGuardIsASpirit(t *testing.T) {
	fails(t, "f n where add 1 n is 1\nf _ is 0\n\nf 1\n", "`where` condition")
}

func TestAGuardSeesWhatThePatternBound(t *testing.T) {
	src := "f (a, b) where gt a b is a\nf (a, _) is a\n\nf (1, 2)\n"
	if _, errs := run(t, src); errs != "" {
		t.Fatalf("a guard may name what the pattern bound:\n%s", errs)
	}
}

// The rule that had to be decided rather than discovered: a guarded clause
// covers nothing, because the checker cannot evaluate a condition and so cannot
// know a guard is ever true. Trusting the author that a set of guards is total
// would put back the runtime failure that a checked program does not have.
func TestGuardedClausesCoverNothing(t *testing.T) {
	src := "sign n where gt 0 n is 1\nsign n where lt 0 n is 0\n\nsign 1\n"
	_, errs := run(t, src)
	if !strings.Contains(errs, "does not handle every case") {
		t.Fatalf("guards alone cannot be exhaustive, got:\n%s", errs)
	}
}

func TestGuardedArmsCoverNothing(t *testing.T) {
	src := "a is\n  ward Light\n    x where x : 1\n    Shadow : 0\na"
	_, errs := run(t, src)
	if !strings.Contains(errs, "does not handle every case") {
		t.Fatalf("a guarded arm covers nothing, so Light is still missing:\n%s", errs)
	}
}

// The other half: an unguarded arm after them closes it, and the guarded ones
// are still checked for reachability against what came before.
func TestAnUnguardedClauseClosesTheGuards(t *testing.T) {
	src := "sign n where gt 0 n is 1\nsign n where lt 0 n is 0\nsign _ is 2\n\nsign 1\n"
	if _, errs := run(t, src); errs != "" {
		t.Fatalf("a `_` after the guards covers the rest:\n%s", errs)
	}
}

func TestAGuardedClauseUnderACatchAllIsStillDead(t *testing.T) {
	src := "sign _ is 2\nsign n where gt 0 n is 1\n\nsign 1\n"
	_, errs := run(t, src)
	if !strings.Contains(errs, "can never match") {
		t.Fatalf("an earlier clause covers it whatever the guard says:\n%s", errs)
	}
}

// ----------------------------------------------------------- regular expressions

// The pattern decides the type, so the compiler has to read it — which means it
// has to be written out where it is used.
func TestARegexNeedsItsPatternWrittenOut(t *testing.T) {
	fails(t, "p is \"\\\\d+\"\nx is snare p \"abc\"\nx\n", "written out as text")
}

// And, since it reads it anyway, a mistake in one is a compile error at the
// character it is on rather than something a run finds.
func TestABadRegexIsRefused(t *testing.T) {
	fails(t, "x is snare \"(\" \"abc\"\nx\n", "never closed")
	fails(t, "x is like \"a{3,1}\" \"abc\"\nx\n", "wrong way round")
}

// The number of capture groups is the width of what a match answers.
func TestARegexTypesFromItsGroups(t *testing.T) {
	cases := []struct{ src, want string }{
		{"f is snare \"\\\\d+\"\nf \"a\"\n", "Air -> Hold Air"},
		{"f is snare \"(\\\\d+)\"\nf \"a\"\n", "Air -> Hold Air"},
		{"f is snare \"(\\\\d+)-(\\\\w+)\"\nf \"a\"\n", "Air -> Hold (Air, Air)"},
		{"f is snares \"(\\\\d+)-(\\\\w+)-(\\\\w+)\"\nf \"a\"\n", "Air -> Thread (Air, Air, Air)"},
		{"f is like \"(\\\\d+)-(\\\\w+)\"\nf \"a\"\n", "Air -> Spirit"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			info, errs := run(t, tc.src)
			if errs != "" {
				t.Fatalf("did not check:\n%s", errs)
			}
			if got := declType(t, info, "f"); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A program that binds the name itself gets its own, with none of the above.
func TestAProgramMayShadowARegexVerb(t *testing.T) {
	src := "snare p t is join \"\" [p, t]\n\nsnare \"a\" \"b\"\n"
	if _, errs := run(t, src); errs != "" {
		t.Fatalf("a definition may take the name:\n%s", errs)
	}
}

// ------------------------------------------------- a function has no Talents

// "a function has no X Talent" arrives out of the Talent check for two
// different mistakes, and the diagnostic used to report both as the first one.
//
// Handing a function to a verb that has to compare, order, print or hash what
// it is given is the second, and "`high` is not a function" said nothing true
// about it — `high` is a function, and the reader was sent to the wrong end of
// the line.
func TestAFunctionWithoutATalentSaysSo(t *testing.T) {
	const fns = "f n is add n 1\ng n is add n 2\n\n"
	cases := []struct{ name, src, says string }{
		{"ordering them", fns + "high [f, g] | holds\n", "no Eq or Ord Talent"},
		{"sorting them", fns + "sort [f] | len\n", "no Eq or Ord Talent"},
		{"comparing two", fns + "eq f g\n", "no Eq Talent"},
		{"keying a Web by one", fns + "web [(f, 1)] | len\n", "no Eq Talent"},
		{"arithmetic on one", fns + "add f 1\n", "no Reckon Talent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := run(t, tc.src)
			if !strings.Contains(errs, tc.says) {
				t.Errorf("expected the Talent named, got:\n%s", errs)
			}
			if strings.Contains(errs, "is not a function") {
				t.Errorf("the callee is a function; the argument is the problem:\n%s", errs)
			}
			if !strings.Contains(errs, "nothing can look inside a function") {
				t.Errorf("expected the hint to say why, got:\n%s", errs)
			}
		})
	}
}

// The other half, which must keep the message it had: applying something that
// is not a function. `add 1 2` is an Earth, and the third argument has nowhere
// to go — the callee's own type variable is bound to a function on the way to
// failing, and it carries `Reckon` from `add`'s signature, which is why this
// arrives as a Talent error at all.
func TestApplyingSomethingThatIsNotAFunctionStillSaysSo(t *testing.T) {
	for _, src := range []string{"add 1 2 3\n", "x is 5\n\nx 3\n"} {
		_, errs := run(t, src)
		if !strings.Contains(errs, "not a function") {
			t.Errorf("%q should still say it is not a function, got:\n%s", src, errs)
		}
		if strings.Contains(errs, "nothing can look inside a function") {
			t.Errorf("%q is not about a Talent, got:\n%s", src, errs)
		}
	}
}

// ------------------------------------------------------- what a mistake says

// A diagnostic is read by somebody who has just made the mistake, so it has to
// name the mistake rather than the shape the checker happened to fail on. Each
// of these was written by making the mistake and reading what came back.
func TestMistakesSayWhatWentWrong(t *testing.T) {
	cases := []struct{ name, src, says string }{
		// Two letters swapped is the commonest slip there is, and plain edit
		// distance charges two for it — so `sfit` used to be answered with
		// `shift`, one insertion away, while `sift` sat two substitutions off.
		{"a transposed verb name", "[1 2 3] | sfit even | sum\n", "did you mean `sift`?"},

		// A name in scope beats a built-in at the same distance: `m` is one
		// letter from the parameter `n` and one from `e`, the base of natural
		// logarithms, and the parameter is what was meant.
		{"a name in scope beats a built-in",
			"double n is mul m 2\n\ndouble 4\n", "did you mean `n`?"},

		// A punctuation word misspelt lexes as an ordinary name, so this used
		// to arrive as an unknown name with nothing said about the binder.
		{"a misspelt binder", "total si 5\n\ntotal\n", "did you mean `is`?"},

		// The right word in the wrong language. `map` is two letters from
		// `max`, and somebody who typed it was not reaching for `max`.
		{"another language's name for a verb",
			"[1 2 3] | map inc | sum\n", "Weave's `map` is `bend`"},
		{"another language's name, with what the verb does",
			"[1 2 3] | filter even | sum\n", "sift test xs"},
		{"a name from the long tail", "[1 2 3] | foldl add 0\n", "Weave's `foldl` is `braid`"},
		{"a name that leads to a keyword", "memoize 5\n", "Weave's `memoize` is `remember`"},
		// `int` is one letter from `into`. Both are said, the likelier first.
		{"a name one letter from a punctuation word",
			"int \"5\"\n", "Weave's `int` is `earth`"},
		{"and the punctuation word is still offered",
			"int \"5\"\n", "or did you mean `into`?"},
		// A name the program binds further down is that name, whatever another
		// language uses the word for.
		{"a name bound below is not another language's",
			"part is\n  weave a is head\n  weave head is 1\n  a\n\npart\n", "is bound on line 3"},

		// A call left short of its arguments is a function, and "a function has
		// no Show Talent" names the symptom rather than the mistake.
		{"a call left short", "add 1\n", "still waiting for Earth"},

		// The `_` in the inner brackets: there is a precise account of this,
		// and the Talent check used to answer before it could be given.
		{"a hole claimed by the inner brackets",
			"[1 2 3] | sift (eq 0 (mod _ 2)) | sum\n", "brackets closest to it"},

		// A lambda handed fewer arguments than it takes is partly applied, and
		// nothing complains until something tries to add the results up.
		{"a lambda with one parameter too many",
			"[1 2 3] | bend (x y gives add x y) | sum\n", "left partly applied"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := run(t, tc.src)
			if !strings.Contains(errs, tc.says) {
				t.Errorf("expected the message to mention %q, got:\n%s", tc.says, errs)
			}
		})
	}
}

// The partial-application note is for a Thread of functions that nobody meant
// to build. A Thread written out with functions in it was meant, so saying it
// would be noise.
func TestAThreadOfFunctionsWrittenOutIsNotLectured(t *testing.T) {
	src := "f n is add n 1\ng n is add n 2\n\nhigh [f, g] | holds\n"
	_, errs := run(t, src)
	if !strings.Contains(errs, "no Eq or Ord Talent") {
		t.Fatalf("expected the Talent named, got:\n%s", errs)
	}
	if strings.Contains(errs, "left partly applied") {
		t.Errorf("the Thread was written out, so this note is noise:\n%s", errs)
	}
}

// A local with a field's name is the local, and `mend pc 7 regs` with a local
// `pc` is the Thread `mend` writing position pc — which type-checks whenever the
// local is an Earth, so nothing else would say so. It is warned about; the
// field's own use, with no local in the way, is not.
func TestALocalHidingAFieldIsAWarning(t *testing.T) {
	src := "Cpu is Cpu (pc Earth) (regs (Thread Earth))\n\n" +
		"step cpu is mend pc (inc (pc cpu)) cpu\n\n" +
		"poke regs pc is mend pc 7 regs\n\n" +
		"[pc (step (Cpu 0 [1 2])), poke [1 2 3] 1 through sum]\n"
	bag := checkSource(t, src)
	if !bag.Empty() {
		t.Fatalf("hiding a field must not stop the compilation:\n%s", bag)
	}
	warned := bag.Warnings()
	if len(warned) != 1 || !strings.Contains(warned[0].Msg, "the local `pc` hides the field") || warned[0].Pos.Line != 5 {
		t.Fatalf("want one warning about the local `pc` on line 5, got %v", warned)
	}
}

// A definition that takes a verb's name is allowed, and warned about: the
// program compiles, and says which definition hid which verb. A module's verbs
// count only once the file asks for the module.
func TestADefinitionHidingAVerbIsAWarning(t *testing.T) {
	bag := checkSource(t, "round k acc i is add acc (mul k i)\nplay is 3\nround 1 2 3\n")
	if !bag.Empty() {
		t.Fatalf("hiding a verb must not stop the compilation:\n%s", bag)
	}
	warned := bag.Warnings()
	if len(warned) != 1 || !strings.Contains(warned[0].Msg, "`round` hides the verb") {
		t.Fatalf("want one warning about `round`, got %v", warned)
	}

	bag = checkSource(t, "daes daemar\n\nplay is 3\nplay\n")
	if len(bag.Warnings()) != 1 {
		t.Fatalf("with the module asked for, `play` hides its verb: %v", bag.Warnings())
	}
}

// A Thread written without commas holds atoms, so `[add n 1]` is three
// elements. That is documented and still easy to write by mistake, so it is
// said plainly, with the fix — once, rather than as two type errors elsewhere.
func TestACallWrittenAsAtomsSaysSo(t *testing.T) {
	fails(t, "next n is [add n 1]\nnext 3\n", "so this is 3 elements, not a call of `add`")
	fails(t, "next n is [add n 1]\nnext 3\n", "`[(add n 1)]`")
	ok(t, "fs is [inc dec]\nlen fs\n")
	ok(t, "next n is [add n 1, 5]\nnext 3\n")
}

// ------------------------------------------- text read inside a lambda or clause

// `nth`, `first` and `last` read text as readily as a Thread, and what decides
// which is what the container turns out to be. It used to be decided at the
// call, before anything else had a say: a lambda mapped over lines is inferred
// before the lines are, and one clause of a function settled on its own before
// the clauses were put together.
func TestTextIsReadInsideALambdaAndAcrossClauses(t *testing.T) {
	ok(t, "Source | lines | bend (l : nth 3 l else ' ') | spell\n")
	ok(t, "Source | lines | sift (l : eq '#' (first l else '.')) | len\n")
	ok(t, `spring s n where lt n (len s) is 0
spring s n where contains "." (take n s) is 0
spring s n where eq '#' (nth n s else '.') is 0
spring s n is 1

spring "??#" 2
`)
	// A Thread is still a Thread when nothing says otherwise.
	ok(t, "f xs is first xs else 0\n\nf [1 2]\n")
}

// ------------------------------------------------------- hints that say what to do

func TestABuiltInGivenTextWhereItWantsAThreadSaysFires(t *testing.T) {
	fails(t, "cross [1 2] \"ab\"\n", "`fires text` is the text as a Thread of its characters")
}

func TestAPatternLambdaThatAnswersAHoldSaysSo(t *testing.T) {
	fails(t, "[[1 2 3]] | seek ([a b c] : eq a 1) | holds\n", "this lambda answers a Hold")
}

func TestAThreadOfAtomsHintNamesTheCallItCannotSpell(t *testing.T) {
	fails(t, "P is N Earth | L (Thread P)\n\nx is L [L [(N 2)]]\n\nair x\n", "`[(L …)]`")
}

// A value cannot refer to itself, so inside one its name still means what it
// meant outside: a local named after a verb can be the verb's answer. Only a
// `channel`, which is a function, sees its own name.
func TestALocalNamedAfterAVerbCanUseIt(t *testing.T) {
	ok(t, "f xs is\n  weave first is xs through first else 0\n  add first 1\n\nf [4 5]\n")
	ok(t, "f n is\n  channel down k is pick (eq 0 k) 0 (down (dec k))\n  down n\n\nf 3\n")
}

// A Hold handed on to a verb that maps or filters says how to reach inside it.
func TestAHoldWhereAThreadWasWantedSaysHowToOpenIt(t *testing.T) {
	fails(t, "x is [1 2] | seek (gt 1) | bend inc\nx\n", "a Hold is not a Thread")
}
