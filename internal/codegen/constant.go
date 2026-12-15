package codegen

import (
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/types"
)

// Constants.
//
// A literal with nothing in it but other literals is the same value every time
// it is reached, and it was built every time it was reached: `[knot 0 1,
// knot 1 0]` inside a function was an array on the stack, an allocation and a
// copy per call, `"out"` in a comparison was a text header per comparison, and
// `fires "iol"` inside a predicate decoded the same three letters for every
// character it was asked about. A puzzle's inner loop is full of these — a
// list of directions, a set of vowels, the name of an instruction.
//
// Such a value is emitted once, as static data, and the expression becomes the
// address of it. Nothing can tell: a Thread, a Twine or a text is immutable to
// the program, and the three things the runtime does to one behind its back
// all leave a static alone —
//
//   - writing through it needs `rc == W_OWNED`, and a static is W_SHARED for
//     ever: nothing in the generated code or the runtime marks a value owned
//     that it did not just allocate, so the first update of one copies;
//   - freeing it is something the compiler decides by the *expression* (see
//     escape.go), and freshArray refuses an expression that is constant;
//   - moving it out of a region is decided by address, and a static's is in no
//     region.
//
// It is also older than every region there will ever be, which a value built
// on first use inside a loop's turn is not.

// constValue returns a C initializer for a Value when e is a constant, having
// emitted whatever static objects it needs.
func (g *gen) constValue(e ast.Expr, sc *scope) (string, bool) {
	switch e := e.(type) {
	case *ast.IntLit:
		if g.isHeart(e) {
			return fmt.Sprintf("{.tag = W_HEART, .obj = (WObj *)&%s}", g.staticHeart(e)), true
		}
		if g.primitiveType(e) == types.Water {
			return fmt.Sprintf("{.tag = W_WATER, .water = %d.0}", e.Value), true
		}
		return fmt.Sprintf("{.tag = W_EARTH, .earth = %dLL}", e.Value), true
	case *ast.FloatLit:
		return fmt.Sprintf("{.tag = W_WATER, .water = %v}", e.Value), true
	case *ast.CharLit:
		return fmt.Sprintf("{.tag = W_FIRE, .fire = %d}", e.Value), true
	case *ast.TextLit:
		return fmt.Sprintf("{.tag = W_AIR, .obj = &%s.obj}", g.staticText(e.Value)), true
	case *ast.Ctor:
		switch e.Name {
		case "Light":
			return "{.tag = W_SPIRIT, .spirit = true}", true
		case "Shadow":
			return "{.tag = W_SPIRIT, .spirit = false}", true
		}
	case *ast.ThreadLit:
		if name, ok := g.staticThread(e.Elems, sc); ok {
			return fmt.Sprintf("{.tag = W_THREAD, .obj = &%s.obj}", name), true
		}
	case *ast.TwineLit:
		if name, ok := g.staticTwine(e.Elems, sc); ok {
			return fmt.Sprintf("{.tag = W_TWINE, .obj = &%s.t.obj}", name), true
		}
	case *ast.App:
		if n, ok := g.constEarth(e, sc); ok {
			return fmt.Sprintf("{.tag = W_EARTH, .earth = %dLL}", n), true
		}
		if r, c, ok := g.constKnot(e, sc); ok {
			return fmt.Sprintf("{.tag = W_KNOT, .knot = {%d, %d}}", r, c), true
		}
		if name, ok := g.staticFires(e, sc); ok {
			return fmt.Sprintf("{.tag = W_THREAD, .obj = &%s.obj}", name), true
		}
	}
	return "", false
}

// constExpr is constValue for the expressions worth replacing where they
// stand: the ones that would otherwise allocate. It answers the C expression
// for the static's Value.
func (g *gen) constExpr(e ast.Expr, sc *scope) (string, bool) {
	if g.constantsOff() {
		return "", false
	}
	switch e := e.(type) {
	case *ast.TextLit:
		return fmt.Sprintf("w_const_obj(W_AIR, &%s.obj)", g.staticText(e.Value)), true
	case *ast.ThreadLit:
		if name, ok := g.staticThread(e.Elems, sc); ok {
			return fmt.Sprintf("w_thread_value(&%s)", name), true
		}
	case *ast.TwineLit:
		if name, ok := g.staticTwine(e.Elems, sc); ok {
			return fmt.Sprintf("w_const_obj(W_TWINE, &%s.t.obj)", name), true
		}
	case *ast.App:
		if name, ok := g.staticFires(e, sc); ok {
			return fmt.Sprintf("w_thread_value(&%s)", name), true
		}
	}
	return "", false
}

// constantsOff is the two builds that keep building every literal where it is
// written. A trace is not timed and has always had the code it has. And
// `-no-specialize` is one of the switches the differential suite turns to get
// a build with nothing clever in it, which is what this has to be compared
// with like everything else.
func (g *gen) constantsOff() bool {
	return g.opts.Trace || g.opts.DisableSpecialize
}

// isConstApp reports whether a call is one constExpr replaces, for the escape
// analysis: a Thread that is static data must never be handed back.
func (g *gen) isConstApp(e *ast.App) bool {
	if g.constantsOff() || len(e.Args) != 1 {
		return false
	}
	v, isVar := e.Fn.(*ast.Var)
	if !isVar || v.Name != "fires" || g.defined(v.Name) {
		return false
	}
	text, isText := e.Args[0].(*ast.TextLit)
	return isText && utf8.ValidString(text.Value) && len(text.Value) > 0
}

// static emits a definition once, however many places write the same constant,
// and answers the name it was given. The definition is handed over as a
// function of that name, because the name cannot be spliced into text that may
// hold anything at all: a literal with the placeholder in it had the
// placeholder replaced.
func (g *gen) static(prefix string, def func(name string) string) string {
	if g.statics == nil {
		g.statics = map[string]string{}
	}
	key := prefix + def("")
	if name, seen := g.statics[key]; seen {
		return name
	}
	name := fmt.Sprintf("%s%d", prefix, len(g.statics))
	g.statics[key] = name
	g.closureDecls = append(g.closureDecls, def(name))
	return name
}

// staticText is a text literal as a WAir that is never allocated. Its hash is
// worked out on first use and kept in the object, as it is for any text, which
// is the one thing ever written to it.
func (g *gen) staticText(s string) string {
	return g.static("ks", func(name string) string {
		return fmt.Sprintf("static WAir %s = {{W_SHARED, W_AIR}, %d, \"%s\", 0};", name, len(s), escape(s))
	})
}

// staticThread is a Thread literal whose every element is a constant. It keeps
// the layout a literal has always had — an array of Values — so that nothing
// which could tell a packed Thread from an ordinary one sees a change.
func (g *gen) staticThread(elems []ast.Expr, sc *scope) (string, bool) {
	if len(elems) == 0 {
		return "", false // the empty Thread is one object the runtime owns
	}
	inits, ok := g.constValues(elems, sc)
	if !ok {
		return "", false
	}
	return g.staticValues(inits), true
}

// staticValues is a Thread over an array of constant Values.
func (g *gen) staticValues(inits []string) string {
	return g.static("kt", func(name string) string {
		return fmt.Sprintf(
			"static Value %s_items[] = {%s};\nstatic WThread %s = {{W_SHARED, W_THREAD}, %d, %s_items, NULL};",
			name, strings.Join(inits, ", "), name, len(inits), name)
	})
}

// staticTwine is a Twine literal of constants, in the layout w_twine_copy
// would have given it: payloads alone when every element is an Earth, Values
// otherwise, following the header in one object.
func (g *gen) staticTwine(elems []ast.Expr, sc *scope) (string, bool) {
	if len(elems) == 0 {
		return "", false
	}
	packed := true
	raw := make([]string, len(elems))
	for i, el := range elems {
		n, isEarth := g.constEarth(el, sc)
		if !isEarth {
			packed = false
			break
		}
		raw[i] = fmt.Sprintf("%dLL", n)
	}
	if packed {
		return g.static("kw", func(name string) string {
			return fmt.Sprintf(
				"static struct { WTwine t; int64_t e[%d]; } %s = {{{W_SHARED, W_TWINE | W_TWN_PACKED}, %d}, {%s}};",
				len(elems), name, len(elems), strings.Join(raw, ", "))
		}), true
	}
	inits, ok := g.constValues(elems, sc)
	if !ok {
		return "", false
	}
	return g.static("kw", func(name string) string {
		return fmt.Sprintf(
			"static struct { WTwine t; Value e[%d]; } %s = {{{W_SHARED, W_TWINE}, %d}, {%s}};",
			len(elems), name, len(elems), strings.Join(inits, ", "))
	}), true
}

func (g *gen) constValues(elems []ast.Expr, sc *scope) ([]string, bool) {
	inits := make([]string, len(elems))
	for i, el := range elems {
		init, ok := g.constValue(el, sc)
		if !ok {
			return nil, false
		}
		inits[i] = init
	}
	return inits, true
}

// staticFires is `fires "..."` on a literal: the Thread of its characters,
// decoded here rather than at every call. Only for text that is valid UTF-8,
// where a rune is what the runtime's decoder would have made of it; anything
// else is left to the runtime, which has its own answer for a stray byte.
func (g *gen) staticFires(e *ast.App, sc *scope) (string, bool) {
	if !g.isConstApp(e) {
		return "", false
	}
	if _, shadowed := sc.lookup("fires"); shadowed {
		return "", false
	}
	text := e.Args[0].(*ast.TextLit).Value
	var inits []string
	for _, r := range text {
		inits = append(inits, fmt.Sprintf("{.tag = W_FIRE, .fire = %d}", r))
	}
	return g.staticValues(inits), true
}

// constEarth is an Earth written out: a number, or `neg` of one. A literal
// that the checker made a Water is not one.
func (g *gen) constEarth(e ast.Expr, sc *scope) (int64, bool) {
	switch e := e.(type) {
	case *ast.IntLit:
		if g.primitiveType(e) == types.Water || g.isHeart(e) {
			return 0, false
		}
		return e.Value, true
	case *ast.App:
		v, isVar := e.Fn.(*ast.Var)
		if !isVar || v.Name != "neg" || len(e.Args) != 1 || !g.isVerb("neg", sc) {
			return 0, false
		}
		lit, isLit := e.Args[0].(*ast.IntLit)
		if !isLit || g.primitiveType(lit) == types.Water || g.isHeart(lit) {
			return 0, false
		}
		return -lit.Value, true
	}
	return 0, false
}

// constKnot is `knot r c` with both halves written out, and small enough to be
// the int32s a Knot holds without the truncation w_knot_make would apply.
func (g *gen) constKnot(e *ast.App, sc *scope) (int64, int64, bool) {
	v, isVar := e.Fn.(*ast.Var)
	if !isVar || v.Name != "knot" || len(e.Args) != 2 || !g.isVerb("knot", sc) {
		return 0, 0, false
	}
	r, okR := g.constEarth(e.Args[0], sc)
	c, okC := g.constEarth(e.Args[1], sc)
	const lim = 1 << 31
	if !okR || !okC || r < -lim || r >= lim || c < -lim || c >= lim {
		return 0, 0, false
	}
	return r, c, true
}

// staticHeart is a number literal the checker made a Heartstone, as a WHeart
// that is never allocated: the limbs worked out here, so a loop that adds 1 to
// a Heartstone does not build the 1 every turn. The struct is the WHeart
// layout with the limb array sized, since C will not initialise a flexible one.
func (g *gen) staticHeart(lit *ast.IntLit) string {
	n := new(big.Int)
	if lit.Big != "" {
		n.SetString(lit.Big, 10)
	} else {
		n.SetInt64(lit.Value)
	}
	sign := n.Sign()
	var limbs []string
	for m := new(big.Int).Abs(n); m.Sign() > 0; m.Rsh(m, 32) {
		limbs = append(limbs, fmt.Sprintf("%du", new(big.Int).And(m, big.NewInt(0xFFFFFFFF)).Uint64()))
	}
	room, init := len(limbs), strings.Join(limbs, ", ")
	if room == 0 {
		room, init = 1, "0"
	}
	return g.static("kh", func(name string) string {
		return fmt.Sprintf("static struct { WObj obj; int32_t sign; uint32_t len; uint32_t d[%d]; } %s = "+
			"{{W_SHARED, W_HEART}, %d, %d, {%s}};", room, name, sign, len(limbs), init)
	})
}

// isHeart reports whether the checker made e a Heartstone.
func (g *gen) isHeart(e ast.Expr) bool {
	t, ok := g.info.Types[e]
	if !ok {
		return false
	}
	con, ok := types.Resolve(t).(*types.Con)
	return ok && con.Name == types.Heartstone
}
