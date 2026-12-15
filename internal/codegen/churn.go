package codegen

import (
	"fmt"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/types"
)

// `churn step x` is a `gentle` with nothing to walk: step answers `Woven next`
// to go on and `Gentled answer` to stop. It was compiled as the runtime's loop,
// which calls the step through a closure and hands it the state as shared — so
// a state holding a collection was copied whole on every step. 10 000 slots
// over 200 000 steps took 0.93 s where the same loop written with `gentle` took
// 6 ms, and a (counter, Web) state doing two million puts took 10.5 s.
//
// So it is compiled as exactly that `gentle`, over an endless source whose
// elements the step never sees, and gets everything a `gentle` already has:
// the step inlined, the state written in place, the Weaving never built per
// turn. The loop can only end with `Gentled`, so the answer is the field of the
// Weaving it ends with.
func (g *gen) churnLoop(b *body, e *ast.App, sc *scope) (string, bool) {
	if g.opts.DisableFusion || len(e.Args) != 2 {
		return "", false
	}
	if name, ok := g.builtinCallee(e, sc); !ok || name != "churn" {
		return "", false
	}
	step, seed := e.Args[0], e.Args[1]
	var lam *ast.Lambda
	if l, ok := step.(*ast.Lambda); ok && len(l.Params) == 1 {
		lam = l
	} else if l, ok := g.lambdaForm(step, 1, sc); ok {
		lam = l
	} else if l, ok := g.partialLambdaForm(b, step, 1, sc); ok {
		lam = l
	}
	if lam == nil || g.info.Partial[lam] {
		g.whyClosureStep("churn", step, seed)
		return "", false
	}
	stateT, ok := g.info.Types[seed]
	if !ok {
		return "", false
	}
	answerT, ok := g.info.Types[e]
	if !ok {
		return "", false
	}
	weavingT := &types.Con{Name: types.WeavingCon, Args: []types.Type{stateT, answerT}}

	pos := e.P
	fn := &ast.Lambda{
		Params: []ast.Pattern{lam.Params[0], &ast.PWild{P: pos}},
		Body:   lam.Body,
		P:      lam.P,
	}
	if g.lifted[lam] {
		g.lifted[fn] = true
	}
	if g.named[lam] {
		g.markNamed(fn)
		if fixed, ok := g.prebound[lam]; ok {
			g.prebound[fn] = fixed
		}
	}
	zero := &ast.IntLit{Value: 0, P: pos}
	one := &ast.ThreadLit{Elems: []ast.Expr{zero}, P: pos}
	endless := &ast.App{Fn: &ast.Var{Name: "wheel", P: pos}, Args: []ast.Expr{one}, P: pos}
	gentle := &ast.App{Fn: &ast.Var{Name: "gentle", P: pos}, Args: []ast.Expr{fn, seed, endless}, P: pos}
	g.info.Types[zero] = types.TEarth
	g.info.Types[one] = types.Thread(types.TEarth)
	g.info.Types[endless] = types.Thread(types.TEarth)
	g.info.Types[fn] = types.Func(weavingT, stateT, types.TEarth)
	g.info.Types[gentle] = weavingT

	out, fused := g.tryFuse(b, gentle, sc)
	if !fused {
		return "", false
	}
	res := fmt.Sprintf("ch%d", g.fresh())
	b.line("Value %s = w_data_field(%s, 0);", res, out)
	return res, true
}

// flowOwnsSeed decides whether a `flow f seed` may write through its state, and
// sets that up: `flow step g | nth 1000` copied the whole of g on every step,
// since each state is an element of the Thread the flow stands for and so,
// in general, somebody else's.
//
// It is nobody else's when the chain ends in `nth` with nothing between: the
// element that is not the one asked for is dead the moment the next is made,
// and the one that is ends the loop before anything writes to it. The step
// then has the shape of a fold's — the state in, the next state out — and is
// held to the same proof, with the same treatment of a Twine of state.
func (g *gen) flowOwnsSeed(b *body, p pipeline, plan callPlan, seed string, sc *scope) (string, int) {
	if p.consumer != conNth || len(p.stages) != 0 || g.opts.DisableInPlace {
		return "", -1
	}
	if plan.lambda == nil || len(plan.lambda.Params) != 1 {
		g.whyClosureStep("flow", p.producer.flowFn, p.producer.flowSeed)
		return "", -1
	}
	lam := plan.lambda
	two := &ast.Lambda{Params: []ast.Pattern{lam.Params[0], &ast.PWild{P: lam.P}}, Body: lam.Body, P: lam.P}
	name, at, ok := g.foldOwned(two, p.producer.flowSeed)
	if !ok {
		return "", -1
	}
	if at >= 0 {
		g.foldOwnedName, g.foldOwnedAt = name, at
	}
	if !g.yieldsOwned(p.producer.flowSeed, sc) {
		if at >= 0 {
			b.line("(void)w_lend(w_twine_at(%s, %d));", seed, at)
		} else {
			b.line("(void)w_lend(%s);", seed)
		}
	}
	return seed, at
}

// holdsOwnable reports whether a value of type t is, or carries in a Twine, a
// collection that could have been written in place.
func holdsOwnable(t types.Type) bool {
	con, ok := types.Resolve(t).(*types.Con)
	if !ok {
		return false
	}
	if _, isOwnable := ownables[con.Name]; isOwnable {
		return true
	}
	if con.Name == types.TwineCon {
		for _, a := range con.Args {
			if holdsOwnable(a) {
				return true
			}
		}
	}
	return false
}

// whyClosureStep explains a loop whose step is called through a closure: the
// state is handed over shared on every turn, so each turn's first write copies
// it. Nothing else would say so — no proof ran, so no proof failed — and it is
// the commonest way left to lose a loop.
func (g *gen) whyClosureStep(verb string, step, state ast.Expr) {
	if g.opts.Why == nil {
		return
	}
	t, ok := g.info.Types[state]
	if !ok || !holdsOwnable(t) {
		return
	}
	pos := step.Pos()
	for _, seen := range g.opts.Why.All() {
		if seen.Pos == pos {
			return
		}
	}
	g.opts.Why.AddHint(pos,
		"write the step out as a lambda, or as a definition (top-level or `channel`) whose parameters are plain names, and it is inlined into the loop",
		"`%s` calls this step through a closure, so its state is copied on every turn instead of written through", verb)
}
