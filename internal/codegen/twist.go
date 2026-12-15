package codegen

import (
	"fmt"

	"github.com/malleum/weave/internal/ast"
)

// twistInline compiles `twist i f xs` on a Thread as the three steps it is —
// read position i, put it through f, mend — with f applied where it stands
// rather than handed to the runtime as a function value.
//
// Handing it over cost a closure per call whenever f was partly applied, and
// in a loop that is a closure per turn that nothing frees. A sieve written the
// natural way, `twist (mul k e) (add (mul 10 e)) houses` for each elf e and each
// multiple k, took 11.9 s and 4 GB for Advent of Code 2015 day 20, and 0.9 s
// and 100 MB spelled out with `mend` and `nth`. planCall already knows how to
// apply a lambda, a named definition or a partly applied verb without building
// anything, so this only has to supply the read and the write.
//
// mend is the C function that writes: wp_mend, or wp_mend_owned when the
// Thread is one this function may write through.
func (g *gen) twistInline(b *body, app *ast.App, mend string, sc *scope) (string, bool) {
	if len(app.Args) != 3 || !g.isThread(app.Args[2]) {
		return "", false
	}
	at := g.hoist(b, g.expr(b, app.Args[0], sc))
	plan := g.planCall(b, app.Args[1], 1, sc)
	xs := g.hoist(b, g.expr(b, app.Args[2], sc))
	out := fmt.Sprintf("tw%d", g.fresh())
	b.line("Value %s = %s;", out, xs)
	// Off the end, or before the start, the Thread comes back unchanged and f
	// is never called — which is what the runtime's `twist` does.
	b.open("if ((%s).earth >= 0 && (size_t)(%s).earth < w_thread_len(%s)) {", at, at, xs)
	old := g.hoist(b, fmt.Sprintf("w_thread_at(%s, (size_t)(%s).earth)", xs, at))
	changed := g.emitCall(b, plan, []string{old}, sc)
	b.line("%s = %s(%s, %s, %s);", out, mend, at, changed, xs)
	b.close("}")
	return out, true
}

// tendInline compiles `tend w k d f` the same way: look k up, fall back to d,
// put the value through f where it stands, and put the answer back. put is
// wp_put, or wp_put_owned for a Web this function may write through.
// hashedPut is the store each `put` becomes when the key's hash is in hand.
var hashedPut = map[string]string{
	"wp_put":       "w_web_put_hashed",
	"wp_put_owned": "w_web_put_owned_hashed",
}

func (g *gen) tendInline(b *body, app *ast.App, put string, sc *scope) (string, bool) {
	if len(app.Args) != 4 {
		return "", false
	}
	w := g.hoist(b, g.expr(b, app.Args[0], sc))
	k := g.hoist(b, g.expr(b, app.Args[1], sc))
	start := g.hoist(b, g.expr(b, app.Args[2], sc))
	plan := g.planCall(b, app.Args[3], 1, sc)
	// The key is hashed once, for the lookup and the store both. A flat map
	// reads no hash, so it is not asked for one; see w_web_trie_hash.
	old := fmt.Sprintf("td%d", g.fresh())
	hash := fmt.Sprintf("th%d", g.fresh())
	b.line("uint64_t %s = w_web_trie_hash(%s, %s);", hash, w, k)
	b.line("Value %s;", old)
	b.line("if (!w_web_find_hashed(%s, %s, %s, &%s)) %s = %s;", w, k, hash, old, old, start)
	changed := g.emitCall(b, plan, []string{old}, sc)
	out := fmt.Sprintf("tn%d", g.fresh())
	b.line("Value %s = %s(%s, %s, %s, %s);", out, hashedPut[put], w, k, hash, changed)
	return out, true
}

// updateInline writes out the updates whose new value comes from a function —
// `twist` on a Thread and `tend` on a Web — so the function is applied where
// it stands rather than handed over as a closure. owned says whether the
// collection may be written through.
func (g *gen) updateInline(b *body, app *ast.App, verb string, owned bool, sc *scope) (string, bool) {
	switch verb {
	case "twist":
		mend := "wp_mend"
		if owned {
			mend = "wp_mend_owned"
		}
		return g.twistInline(b, app, mend, sc)
	case "tend":
		put := "wp_put"
		if owned {
			put = "wp_put_owned"
		}
		return g.tendInline(b, app, put, sc)
	}
	return "", false
}
