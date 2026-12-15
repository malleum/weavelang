package codegen

import (
	"fmt"
	"strings"

	"github.com/malleum/weave/internal/token"
)

// Overflow sites.
//
// An Earth that overflows used to stop the program with the name of the C
// helper's verb and nothing else: "add overflowed". In a two-hundred-line
// solution with forty additions that says almost nothing, and for a fused
// `sum` it named a verb the program never wrote. So every checked Earth helper
// the compiler emits is reached through a wrapper of its own that carries a
// WSite — the file, the line and column, the verb as written and the line's
// text — and the message reads like a compile error, caret and all.
//
// The wrapper keeps the helper's arity and calling convention, so a site can
// stand anywhere the bare helper could: a direct call, a fused stage, the
// accumulator of a `sum`. It is static inline, so clang folds it straight back
// into the call and the fast path is the instruction it always was; the site
// is only read on the way to exit.

// sitedHelpers are the checked Earth helpers and how many operands each takes.
var sitedHelpers = map[string]int{
	"w_add_e": 2, "w_sub_e": 2, "w_mul_e": 2,
	"w_neg_e": 1, "w_abs_e": 1, "w_inc_e": 1, "w_dec_e": 1,
}

// sitedGeneral are the verbs a polymorphic definition calls, which dispatch on
// the tag at run time, mapped to the checked Earth helper their Earth case
// is. The wrapper takes that case itself, with the site, and hands every other
// tag — Water, Heartstone — to the general verb. `pow` has a site-taking form
// of its own in the runtime, since its overflow happens part way through.
var sitedGeneral = map[string]string{
	"wp_add": "w_add_e", "wp_sub": "w_sub_e", "wp_mul": "w_mul_e",
	"wp_neg": "w_neg_e", "wp_abs": "w_abs_e", "wp_inc": "w_inc_e", "wp_dec": "w_dec_e",
}

// sitedRuntime are the verbs whose overflow happens part way through a loop in
// the runtime, so they take the site themselves, as wp_pow_s does.
var sitedRuntime = map[string]int{"wp_pow": 2, "wp_sum": 1, "wp_prod": 1}

type siteKey struct {
	cname, verb string
	line, col   int
}

// sited returns the name to call in place of cname for a use of verb at pos:
// a wrapper that reports an overflow there, or cname itself when it cannot
// overflow or there is nowhere to point.
func (g *gen) sited(cname, verb string, pos token.Pos) string {
	helper, general := sitedGeneral[cname]
	arity, ok := sitedHelpers[cname]
	runtime := false
	if general {
		arity, ok = sitedHelpers[helper], true
	} else if n, has := sitedRuntime[cname]; has {
		arity, ok, runtime = n, true, true
	}
	if !ok || pos.Line == 0 || g.bag == nil {
		return cname
	}
	key := siteKey{cname, verb, pos.Line, pos.Col}
	if g.siteNames == nil {
		g.siteNames = map[siteKey]string{}
	}
	if name, ok := g.siteNames[key]; ok {
		return name
	}
	n := len(g.siteNames)
	site := fmt.Sprintf("w_site%d", n)
	name := fmt.Sprintf("%s_at%d", cname, n)
	g.siteNames[key] = name

	text := strings.ReplaceAll(g.bag.Line(pos.Line), "\t", " ")
	var sb strings.Builder
	fmt.Fprintf(&sb, "static const WSite %s = {\"%s\", \"%s\", %d, %d, \"%s\"};\n",
		site, escape(g.bag.File), escape(verb), pos.Line, pos.Col, escape(text))
	switch {
	case runtime && arity == 2:
		fmt.Fprintf(&sb, "static inline Value %s(Value a, Value b) { return %s_s(a, b, &%s); }",
			name, cname, site)
	case runtime:
		fmt.Fprintf(&sb, "static inline Value %s(Value a) { return %s_s(a, &%s); }",
			name, cname, site)
	case general && arity == 2:
		fmt.Fprintf(&sb, "static inline Value %s(Value a, Value b) {\n"+
			"  return a.tag == W_EARTH && b.tag == W_EARTH ? %ss(a, b, &%s) : %s(a, b);\n}",
			name, helper, site, cname)
	case general:
		fmt.Fprintf(&sb, "static inline Value %s(Value a) {\n"+
			"  return a.tag == W_EARTH ? %ss(a, &%s) : %s(a);\n}",
			name, helper, site, cname)
	case arity == 2:
		fmt.Fprintf(&sb, "static inline Value %s(Value a, Value b) { return %ss(a, b, &%s); }",
			name, cname, site)
	default:
		fmt.Fprintf(&sb, "static inline Value %s(Value a) { return %ss(a, &%s); }",
			name, cname, site)
	}
	g.siteDecls = append(g.siteDecls, sb.String())
	return name
}
