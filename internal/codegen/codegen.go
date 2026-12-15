// Package codegen emits C for a checked Weave program.
//
// Every Weave value becomes a runtime `Value`. Functions are lifted to
// top-level C functions taking (env, args): lambdas and local `channel`
// bindings capture their free variables into env, while top-level definitions
// capture nothing. A call whose callee is known and saturated compiles to a
// direct C call; anything else goes through the closure protocol, so partial
// application still works.
//
// Top-level values are compiled to memoised accessors, which makes them
// independent of declaration order and free when unused.
package codegen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/regex"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// builtin describes a prelude verb that the runtime implements.
type builtin struct {
	cname string
	arity int
}

// builtins maps prelude names to their C implementations. A prelude name that
// is absent is declared in internal/prelude but not yet backed by the runtime;
// using one is a clean compile error rather than a link failure.
var builtins = map[string]builtin{
	"add": {"wp_add", 2}, "sub": {"wp_sub", 2}, "mul": {"wp_mul", 2},
	"div": {"wp_div", 2}, "mod": {"wp_mod", 2}, "abs": {"wp_abs", 1},
	"inc": {"wp_inc", 1}, "dec": {"wp_dec", 1},
	"neg": {"wp_neg", 1}, "min": {"wp_min", 2}, "max": {"wp_max", 2},
	"even": {"wp_even", 1}, "odd": {"wp_odd", 1}, "divby": {"wp_divby", 2},

	"eq": {"wp_eq", 2}, "neq": {"wp_neq", 2}, "lt": {"wp_lt", 2},
	"lte": {"wp_lte", 2}, "gt": {"wp_gt", 2}, "gte": {"wp_gte", 2},
	"and": {"wp_and", 2}, "or": {"wp_or", 2}, "not": {"wp_not", 1},

	// daemar, the game module. Present in the table always: the checker is what
	// keeps them out of a file that did not ask, and a name that never reaches
	// codegen costs nothing here.
	// `play` and `parley` are in the table so the coverage tests count them as
	// implemented, but g.gameLoop compiles them: they take one more argument
	// than the program wrote. See there.
	"play": {"wg_play", 4}, "parley": {"wg_parley", 3},
	"blank": {"wg_blank", 3}, "paint": {"wg_paint", 2},
	// A lower-case constructor is applied like a verb, so it needs a runtime
	// function as well as a place in the constructor table — the same as `knot`.
	"glyph":  {"wg_glyph", 3},
	"sense":  {"wg_sense", 2},
	"screen": {"wg_screen", 2},

	"key": {"wg_key", 1}, "tick": {"wg_tick", 1}, "beat": {"wg_beat", 2},
	"down": {"wg_down", 2}, "loosed": {"wg_loosed", 2},
	"noise": {"wg_noise", 2},
	// The terminal's size takes no arguments, so naming one calls it. See the
	// zero-arity case in `g.varValue`.
	"wide": {"wg_wide", 0}, "tall": {"wg_tall", 0},

	"isdigit": {"wp_isdigit", 1}, "isalpha": {"wp_isalpha", 1},
	"isspace": {"wp_isspace", 1},

	"lines": {"wp_lines", 1}, "words": {"wp_words", 1}, "fires": {"wp_fires", 1},
	"split": {"wp_split", 2}, "scour": {"wp_scour", 1}, "join": {"wp_join", 2},
	"air": {"wp_air", 1}, "peek": {"wp_peek", 1}, "earth": {"wp_earth", 1},
	"water": {"wp_water", 1}, "fire": {"wp_fire", 1},

	"hearten": {"wp_hearten", 1}, "earthen": {"wp_earthen", 1}, "heartstone": {"wp_heartstone", 1},
	"heartdigits": {"wp_heartdigits", 1}, "heartbits": {"wp_heartbits", 1},

	"otherwise": {"wp_otherwise", 2}, "holds": {"wp_holds", 1},
	"rescue": {"wp_rescue", 2},

	"bend": {"wp_bend", 2}, "sift": {"wp_sift", 2}, "braid": {"wp_braid", 3},
	"seek": {"wp_seek", 2}, "span": {"wp_span", 2}, "len": {"wp_len", 1},
	"count": {"wp_count", 2}, "sum": {"wp_sum", 1}, "prod": {"wp_prod", 1},
	"take": {"wp_take", 2}, "drop": {"wp_drop", 2}, "bond": {"wp_bond", 2},
	"sort": {"wp_sort", 1}, "all": {"wp_all", 2}, "any": {"wp_any", 2},
	"meld": {"wp_meld", 3}, "thread": {"wp_thread", 1}, "weld": {"wp_weld", 2}, "mend": {"wp_mend", 3},
	"sever": {"wp_sever", 2}, "strands": {"wp_strands", 2},
	"turn": {"wp_turn", 2}, "wrap": {"wp_wrap", 2},
	"plait": {"wp_plait", 2}, "cull": {"wp_cull", 2}, "bendr": {"wp_bendr", 2}, "siftr": {"wp_siftr", 2},
	"bondr": {"wp_bondr", 3}, "sums": {"wp_sums", 1}, "prods": {"wp_prods", 1},
	"cellwise": {"wp_cellwise", 2},
	"first":    {"wp_first", 1}, "last": {"wp_last", 1}, "unwind": {"wp_unwind", 1},
	"unravel": {"wp_unravel", 1}, "uniq": {"wp_uniq", 1},

	"web": {"wp_web", 1}, "get": {"wp_get", 2}, "put": {"wp_put", 3}, "tend": {"wp_tend", 4},
	"known": {"wp_known", 2}, "forget": {"wp_forget", 2}, "keys": {"wp_keys", 1},
	"vals": {"wp_vals", 1}, "items": {"wp_items", 1}, "merge": {"wp_merge", 2},
	"freq": {"wp_freq", 1}, "most": {"wp_most", 1},

	"circle": {"wp_circle", 1}, "member": {"wp_member", 2}, "insert": {"wp_insert", 2},
	"remove": {"wp_remove", 2}, "members": {"wp_members", 1},

	"taveren": {"wp_taveren", 1}, "push": {"wp_push", 2}, "pop": {"wp_pop", 1},
	"skim": {"wp_skim", 2}, "reach": {"wp_reach", 2}, "spread": {"wp_spread", 3},
	"waygate": {"wp_waygate", 3}, "unsnarl": {"wp_unsnarl", 2},
	"clumps": {"wp_clumps", 2}, "settle": {"wp_settle", 2},
	"leap": {"wp_leap", 3}, "churn": {"wp_churn", 2},
	"couples": {"wp_couples", 1}, "index": {"wp_index", 1},
	"squeeze": {"wp_squeeze", 1}, "mesh": {"wp_mesh", 1},
	"carve": {"wp_carve", 2},
	"link":  {"wp_link", 1}, "bind": {"wp_bind", 3},
	"bound": {"wp_bound", 3}, "clumped": {"wp_clumped", 1},
	"tallies": {"wp_tallies", 1}, "tallied": {"wp_tallied", 3},

	"earths": {"wp_earths", 1}, "spans": {"wp_spans", 1}, "waters": {"wp_waters", 1}, "contains": {"wp_contains", 2},
	"mark": {"wp_mark", 2}, "marks": {"wp_marks", 2}, "allmarks": {"wp_allmarks", 2},
	"like": {"wp_like", 2}, "snare": {"wp_snare", 2}, "snares": {"wp_snares", 2},
	"chunk": {"wp_chunk", 2}, "windows": {"wp_windows", 2},
	"pivot": {"wp_pivot", 1}, "gcd": {"wp_gcd", 2}, "lcm": {"wp_lcm", 2},
	"solve":    {"wp_solve", 1},
	"foretell": {"wp_foretell", 4},
	"spell":    {"wp_spell", 1},
	"tuck":     {"wp_tuck", 3},
	"pluck":    {"wp_pluck", 2},
	"isuniq":   {"wp_isuniq", 1},
	"empty":    {"wp_empty", 1},
	"same":     {"wp_same", 1},
	"choices":  {"wp_choices", 1},
	"factors":  {"wp_factors", 1},
	"divisors": {"wp_divisors", 1},
	"sin":      {"wp_sin", 1},
	"cos":      {"wp_cos", 1},
	"tan":      {"wp_tan", 1},
	"md5":      {"wp_md5", 1},
	"sortby":   {"wp_sortby", 2}, "group": {"wp_group", 2},
	"idx": {"wp_idx", 2}, "nth": {"wp_nth", 2}, "has": {"wp_has", 2},
	"glean": {"wp_glean", 2}, "harvest": {"wp_harvest", 2},

	"second": {"wp_second", 1},
	"none":   {"wp_none", 2},
	"enum":   {"wp_enum", 1},
	"scan":   {"wp_scan", 3}, "priors": {"wp_priors", 3}, "gentle": {"wp_gentle", 3}, "snag": {"wp_snag", 2},
	"high": {"wp_high", 1}, "low": {"wp_low", 1},
	"highidx": {"wp_highidx", 1}, "lowidx": {"wp_lowidx", 1},
	"seekidx": {"wp_seekidx", 2}, "twist": {"wp_twist", 3},
	"wind":    {"wp_wind", 3},
	"siftidx": {"wp_siftidx", 2}, "idxs": {"wp_idxs", 2},
	"overlaps": {"wp_overlaps", 2}, "overlapping": {"wp_overlapping", 2},
	"within": {"wp_within", 2}, "spanning": {"wp_spanning", 2},
	"holding": {"wp_holding", 2}, "width": {"wp_width", 1}, "dupe": {"wp_dupe", 1},
	"top":       {"wp_top", 2},
	"bot":       {"wp_bot", 2},
	"pairs":     {"wp_pairs", 1},
	"cross":     {"wp_cross", 2},
	"combos":    {"wp_combos", 2},
	"perms":     {"wp_perms", 1},
	"heal":      {"wp_heal", 1},
	"takewhile": {"wp_takewhile", 2},
	"dropwhile": {"wp_dropwhile", 2},
	"spill":     {"wp_spill", 2},
	"maxby":     {"wp_maxby", 2},
	"minby":     {"wp_minby", 2},
	"cleave":    {"wp_cleave", 2},
	"blocks":    {"wp_blocks", 1},
	"upper":     {"wp_upper", 1},
	"lower":     {"wp_lower", 1},
	"padl":      {"wp_padl", 3},
	"padr":      {"wp_padr", 3},
	"starts":    {"wp_starts", 2},
	"ends":      {"wp_ends", 2},
	"cutstart":  {"wp_cutstart", 2},
	"cutend":    {"wp_cutend", 2},
	"replace":   {"wp_replace", 3}, "delve": {"wp_delve", 2},
	"ord":      {"wp_ord", 1},
	"spark":    {"wp_spark", 1},
	"digit":    {"wp_digit", 1},
	"repeat":   {"wp_repeat", 2},
	"sign":     {"wp_sign", 1},
	"sqrt":     {"wp_sqrt", 1},
	"cbrt":     {"wp_cbrt", 1},
	"ceil":     {"wp_ceil", 1},
	"floor":    {"wp_floor", 1},
	"round":    {"wp_round", 1},
	"clamp":    {"wp_clamp", 3},
	"pow":      {"wp_pow", 2},
	"bor":      {"wp_bor", 2},
	"band":     {"wp_band", 2},
	"popcount": {"wp_popcount", 1},
	"hex":      {"wp_hex", 1},
	"bxor":     {"wp_bxor", 2},
	"bnot":     {"wp_bnot", 1},
	"shl":      {"wp_shl", 2},
	"shr":      {"wp_shr", 2},
	"base":     {"wp_base", 2}, "unbase": {"wp_unbase", 2},
	"mdist":   {"wp_mdist", 2},
	"hexdist": {"wp_hexdist", 2},
	"hexnear": {"wp_hexnear", 1},
	"shift":   {"wp_shift", 2},
	"kscale":  {"wp_kscale", 2},
	"extent":  {"wp_extent", 1},
	"turns":   {"wp_turns", 1},
	"rask":    {"wp_rask", 2},
	"crust":   {"wp_crust", 2},
	"domain":  {"wp_domain", 2},
	"cast":    {"wp_cast", 3},
	"patches": {"wp_patches", 2},
	"area":    {"wp_area", 1},
	"enclose": {"wp_enclose", 1},
	"bidx":    {"wp_bidx", 2},
	"bisect":  {"wp_bisect", 2},
	"modpow":  {"wp_modpow", 3},
	"mulmod":  {"wp_mulmod", 3},
	"brink":   {"wp_brink", 3},
	"minv":    {"wp_minv", 2},
	"crt":     {"wp_crt", 1},
	"isprime": {"wp_isprime", 1},
	"pi":      {"wp_pi", 0},
	"e":       {"wp_e", 0},
	"inf":     {"wp_inf", 0},
	"nan":     {"wp_nan", 0},
	"isnan":   {"wp_isnan", 1}, "isinf": {"wp_isinf", 1},
	"log": {"wp_log", 1}, "log2": {"wp_log2", 1}, "log10": {"wp_log10", 1},
	"inb":     {"wp_inb", 2},
	"shape":   {"wp_shape", 1},
	"dirs4":   {"wp_dirs4", 0},
	"dirs8":   {"wp_dirs8", 0},
	"around4": {"wp_around4", 2},
	"around8": {"wp_around8", 2},
	"mapvals": {"wp_mapvals", 2},
	"union":   {"wp_union", 2},
	"inter":   {"wp_inter", 2},
	"diff":    {"wp_diff", 2},

	"pattern": {"wp_pattern", 1}, "weft": {"wp_weft", 2},
	"spin": {"wp_spin", 1}, "mirror": {"wp_mirror", 1}, "cell": {"wp_cell", 2}, "place": {"wp_place", 3},
	"knots": {"wp_knots", 1}, "cells": {"wp_cells", 1},
	"sited": {"wp_sited", 2}, "sites": {"wp_sites", 2},
	"under": {"wp_under", 1}, "copies": {"wp_copies", 2},
	"woven": {"wp_woven", 1}, "covers": {"wp_covers", 2},
	"warp": {"wp_warp", 3},
	"nb4":  {"wp_nb4", 2}, "nb8": {"wp_nb8", 2},
	"rows": {"wp_rows", 1}, "cols": {"wp_cols", 1},
	"knot": {"wp_knot", 2}, "row": {"wp_row", 1}, "col": {"wp_col", 1},
}

// ctorArity gives the number of fields each built-in data constructor carries.
var ctorArity = map[string]int{
	"Light": 0, "Shadow": 0, "Held": 1, "Stilled": 0, "knot": 2,
	"Woven": 1, "Gentled": 1,
}

// weavingIndex gives the constructor index of Weaving's two cases. They are
// compiled exactly as a declared sum type would be, on the same runtime
// representation — the only thing built in about them is the name.
var weavingIndex = map[string]int{"Woven": 0, "Gentled": 1}

// userCtor describes a constructor of a sum type the program declares. Index is
// its position in the declaration, which is what a pattern tests and what
// orders the type.
type userCtor struct {
	Index int
	Arity int
}

// Options control code generation.
type Options struct {
	// DisableFusion compiles Thread chains as a call per stage. It exists so
	// tests can run the same program both ways and compare, which is the only
	// cheap way to be confident an optimisation preserves meaning.
	DisableFusion bool
	// Tally says the program is built with `-tally`: each call says which line
	// of the program it is on, so the books can be kept by line. See tally.c.
	Tally bool
	// DisableSpecialize keeps the general, tag-dispatching prelude verbs
	// instead of the typed helpers, for the same reason.
	DisableSpecialize bool
	// DisableRegions keeps every turn of a fused loop's storage instead of
	// handing it back when the turn ends. See regions.go.
	DisableRegions bool
	// DisableInPlace makes every grid update copy, for the same reason.
	DisableInPlace bool
	// DisableRelease keeps every Thread a function builds, instead of handing
	// the dead ones back at the return. Same reason again.
	DisableRelease bool
	// Watch names one function whose calls are recorded: what each of its
	// names held, on each call, rather than one value for the line. It is the
	// answer to "ghost text does not work inside a recursion", and it is opt-in
	// per function because recording per call costs the fusion inside the body.
	// See w_watch in the runtime.
	Watch string

	// Trace makes the program report every top-level definition's value rather
	// than only the output expression, which is what lets an editor show each
	// line's result beside it. See `weave trace`.
	Trace bool

	// Why, when set, collects an explanation for every collection the in-place
	// analysis had to refuse: which name, in which definition, and the mention
	// that lost it.
	//
	// It is a Bag because a Bag already renders a position with its line and a
	// caret under it, which is exactly the shape this wants — but it is not the
	// Bag the compilation is reported into, and nothing ever asks it whether it
	// is empty. A note here is not a problem with the program; it is an answer
	// to "why did this copy", asked by someone who went looking. See
	// `weave build -why`.
	Why *diag.Bag
}

// Generate compiles a checked file to C source. Problems are reported into bag.
func Generate(f *ast.File, info *check.Info, bag *diag.Bag, opts Options) string {
	g := &gen{
		bag:         bag,
		info:        info,
		opts:        opts,
		topFns:      map[string]int{},
		memoed:      map[string]bool{},
		foldOwnedAt: -1,
		byName:      map[string]*ast.Decl{},
		topVals:     map[string]bool{},
		cnames:      map[string]string{},
		wrappers:    map[string]string{},
		closures:    map[string]string{},
		rePrograms:  map[string]string{},
		owned:       map[string]bool{},
		handedIn:    map[string]handedIn{},
		consumed:    map[string][]bool{},
		userCtors:   map[string]userCtor{},
	}
	g.onlyCtor = map[string]bool{}
	for _, td := range f.Types {
		for i, ct := range td.Ctors {
			g.userCtors[ct.Name] = userCtor{Index: i, Arity: len(ct.Fields)}
		}
		if len(td.Ctors) == 1 {
			g.onlyCtor[td.Ctors[0].Name] = true
		}
	}
	// A module's sum types are compiled exactly as if the program had declared
	// them, which is why none of the machinery below knows a module exists:
	// building one, matching one and checking a ward over one are the paths a
	// declared type already takes.
	for _, u := range f.Uses {
		m, known := prelude.Modules[u.Name]
		if !known {
			continue // the checker has already said so
		}
		for _, names := range m.TypeCtors {
			for i, name := range names {
				for _, ct := range m.Ctors {
					if ct.Name == name {
						g.userCtors[name] = userCtor{Index: i, Arity: ct.Arity}
					}
				}
			}
		}
	}
	return g.file(f)
}

type gen struct {
	bag  *diag.Bag
	info *check.Info
	// emitting is the top-level definition whose body is being written, and
	// tailExpr the expression in its tail position that is not a jump, so a
	// call there is left a tail call. reaches caches which definitions each
	// one can call, transitively. See callRegion.
	emitting string
	tailExpr ast.Expr
	reaches  map[string]map[string]bool
	// freeOfAlloc says which definitions allocate nothing. See allocfree.go.
	freeOfAlloc map[string]bool
	// escaping holds the clause bindings whose Thread storage is released
	// before the function returns, and released the C locals they became, in
	// the order they were bound. See escape.go.
	// closures caches the file-scope closure made for each capture-free
	// function, so a program builds one per function rather than one per call,
	// and closureDecls holds their definitions.
	closures     map[string]string
	closureDecls []string
	// statics names the constants already emitted as static data, by their
	// definition, so that one written in ten places is one object. See
	// constant.go.
	statics map[string]string
	// rePrograms is the compiled form of each regex pattern the program uses,
	// keyed by the pattern so that the same one written twice is emitted once.
	rePrograms map[string]string

	// watching is set while the body of Options.Watch's definition is being
	// emitted, and is what turns g.watch from nothing into a record.
	// watchLine is the line the watched definition starts on, which is where
	// the record for what a call answered goes: the answer belongs to the
	// function, not to whichever line the last expression happened to end on.
	watching  bool
	watchLine int
	watchVar  string
	// inFunc is set while a function's body is being emitted, which is where a
	// `weave` binding reports the first value it ever holds. A top-level value
	// is reported line by line already; a function's body is not, because it
	// holds a different thing on every call. See firstValue.
	inFunc bool
	// named holds the lambdas made out of a named definition's body, which are
	// compiled in a scope of their own wherever they are inlined.
	named map[*ast.Lambda]bool
	// prebound holds, for a definition inlined partly applied, the C
	// variables its leading parameters were bound to before the loop.
	prebound map[*ast.Lambda]map[string]string
	// onlyCtor marks the constructors that are the whole of their type, whose
	// patterns cannot fail to match.
	onlyCtor map[string]bool
	// lifted holds the lambdas made out of a named definition's body, so that
	// inlining one still counts as being inside that definition.
	lifted map[*ast.Lambda]bool
	// weaving names the variables a fused `gentle` step assigns instead of
	// building the Weaving the loop would take straight back apart. See
	// weaving.go.
	weaving weavingSplit

	escaping map[*ast.Bind]bool
	released []string

	// siteNames and siteDecls are the overflow sites. See sites.go.
	siteNames map[siteKey]string
	siteDecls []string

	opts Options

	topFns map[string]int  // top-level function name -> arity
	memoed map[string]bool // top-level names declared with `remember`

	// foldOwnedName is the pattern variable a fold's step binds to the half of
	// a Twine accumulator that is a collection, and foldOwnedAt is which half.
	// The inliner marks that variable owned as it binds it; nothing else knows
	// the C name it lands in. See inplace.go.
	foldOwnedName string
	foldOwnedAt   int

	// buildingTop is the top-level value whose accessor is being written,
	// which nothing inside it may force. See forceBeforeRegion.
	buildingTop string
	// foldEscapes is set by the fold proof when a step's `Gentled` answer hands
	// the collection out; the loop that asked reads it straight afterwards.
	foldEscapes bool

	// endless holds the top-level values that are an endless Thread — a
	// `flow`, a `wheel`, `primes` — which are never built, only read through.
	// See endlessBody.
	endless map[string]*ast.Decl
	// feeding is the verb whose arguments are being compiled, if any.
	feeding string

	// source is the file being compiled, for the questions that have to look
	// at every call of a definition rather than at the definition alone.
	source *ast.File

	byName  map[string]*ast.Decl // top-level definitions, for inlining a named step
	topVals map[string]bool      // top-level value name (arity 0)
	cnames  map[string]string

	wrappers  map[string]string // builtin name -> closure wrapper C name
	userCtors map[string]userCtor

	// nullaries are the accessors for constructors that carry nothing, in the
	// order they were first needed. Each builds its value once and keeps it in
	// a static, so they are built at startup rather than wherever they happen
	// to be first mentioned — see emitInternNullary.
	nullaries []string

	// owned holds the C variables that hold a collection nothing else can see,
	// so an update to one may write through. A fused fold puts its accumulator
	// here for as long as its body is being emitted. See inplace.go.
	owned map[string]bool

	// handedIn maps the C variable holding each parameter of the definition
	// being written to the parameter it is, so that a fused loop can ask what
	// every call hands in there. regionForce collects the top-level values a
	// function handed in can reach, found while a loop's region is decided and
	// built before it opens. See handedInHarmless.
	handedIn    map[string]handedIn
	regionForce []string

	// consumed names, for each top-level function that has one, the parameters
	// a caller may hand over outright rather than lend. Those functions get a
	// second entry point that keeps the ownership. See consume.go.
	consumed map[string][]bool

	decls []string // forward declarations
	defs  []string // function definitions
	next  int
}

// ------------------------------------------------------------------ scoping

// scope maps Weave names to the C expression that reads them.
type scope struct {
	parent *scope
	names  map[string]string
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, names: map[string]string{}}
}

func (s *scope) bind(name, expr string) { s.names[name] = expr }

func (s *scope) lookup(name string) (string, bool) {
	for e := s; e != nil; e = e.parent {
		if v, ok := e.names[name]; ok {
			return v, true
		}
	}
	return "", false
}

// ------------------------------------------------------------------- output

// body accumulates the statements of one C function.
type body struct {
	g      *gen
	sb     strings.Builder
	indent int
	tmps   int
}

func (b *body) line(format string, args ...any) {
	b.sb.WriteString(strings.Repeat("  ", b.indent))
	fmt.Fprintf(&b.sb, format, args...)
	b.sb.WriteByte('\n')
}

func (b *body) open(format string, args ...any) {
	b.line(format, args...)
	b.indent++
}

func (b *body) close(format string, args ...any) {
	b.indent--
	b.line(format, args...)
}

// tmp declares a fresh local and returns its name.
func (b *body) tmp() string {
	b.tmps++
	name := fmt.Sprintf("t%d", b.tmps)
	b.line("Value %s;", name)
	return name
}

// --------------------------------------------------------------------- file

func (g *gen) file(f *ast.File) string {
	g.source = f
	g.inlineHoles(f)
	g.liftChannels(f)
	for _, d := range f.Decls {
		g.byName[d.Name] = d
		if d.Arity() > 0 {
			g.topFns[d.Name] = d.Arity()
			if d.Memo {
				g.memoed[d.Name] = true
			}
		} else {
			g.topVals[d.Name] = true
		}
		// `wu_` rather than `w_`: the runtime owns the `w_` namespace, and a
		// definition called `apply` or `equal` must not collide with it.
		g.cnames[d.Name] = "wu_" + sanitize(d.Name)
	}

	// The grouping has to be known before the consumed-parameter fixpoint runs:
	// a set of mutually tail-recursive definitions is compiled into one C
	// function with a shared slot array, and a second entry point per member is
	// not a shape that fits. Those members simply do not consume.
	groups := tailGroups(f.Decls, g.topFns)
	merged := map[string]bool{}
	for _, group := range groups {
		if len(group.members) > 1 {
			for _, d := range group.members {
				merged[d.Name] = true
			}
		}
	}
	g.computeConsumed(f, merged)

	// A value that is an endless Thread is never built: every use of it reads
	// through it into the chain that stops it. See endlessBody.
	g.endless = map[string]*ast.Decl{}
	for _, d := range f.Decls {
		if d.Arity() == 0 && g.endlessBody(d) != nil {
			g.endless[d.Name] = d
		}
	}

	// Values first, in declaration order; then the functions, grouped so that a
	// set which tail-calls itself round becomes one loop.
	for _, d := range f.Decls {
		if d.Arity() == 0 && g.endless[d.Name] == nil {
			g.emitTopValue(d)
		}
	}
	for _, group := range groups {
		if len(group.members) > 1 {
			g.emitMergedGroup(group)
			continue
		}
		g.emitTopFunc(group.members[0], group.loops)
	}

	// The program is a function of its own, run by w_run on a stack big
	// enough for a deep recursion; see stack.c.
	main := &body{g: g}
	main.open("static int w_program(void) {")
	main.line("w_init();")
	main.line("w_intern_nullary();")
	if g.opts.Trace {
		g.emitTrace(main, f)
		if g.opts.Watch != "" {
			// The head of the ring has been written as it went; this is the
			// count and the tail. A run cut short by a limit never gets here,
			// and the head is the half that matters most.
			main.line("w_watch_flush();")
		}
	} else {
		// Every bare expression is an answer, printed in the order it was
		// written. A chain bound to a name stays quiet; a chain left bare is
		// something the program was asked for. An Advent of Code file is then
		// one binding for the input and two bare chains for the two parts.
		for _, e := range f.Outputs {
			out := g.expr(main, e, newScope(nil))
			main.line("w_print_result(%s);", out)
		}
	}
	main.line("return 0;")
	main.close("}")

	g.emitInternNullary()

	var sb strings.Builder
	sb.WriteString("// Generated by the Weave compiler. Do not edit.\n")
	sb.WriteString("#include \"weave.h\"\n\n")
	sb.WriteString("static Value g_source;\nstatic bool g_source_ready;\n")
	sb.WriteString("static Value w_get_source(void) {\n")
	sb.WriteString("  if (!g_source_ready) { g_source = w_source(); g_source_ready = true; }\n")
	sb.WriteString("  return g_source;\n}\n\n")
	for _, d := range g.siteDecls {
		sb.WriteString(d)
		sb.WriteByte('\n')
	}
	for _, d := range g.decls {
		sb.WriteString(d)
		sb.WriteByte('\n')
	}
	for _, d := range g.closureDecls {
		sb.WriteString(d)
		sb.WriteByte('\n')
	}
	sb.WriteByte('\n')
	for _, d := range g.defs {
		sb.WriteString(d)
		sb.WriteByte('\n')
	}
	sb.WriteString(main.sb.String())
	sb.WriteString("\nint main(void) { return w_run(w_program); }\n")
	return sb.String()
}

// emitTrace reports every top-level definition in source order, which is what
// `weave trace` and the editor plugin built on it consume.
//
// A definition with no arguments has a value, so it is evaluated and rendered.
// One with arguments does not, and its inferred type is the useful thing to
// show instead — that is known at compile time, so it goes in as a literal.
//
// A value that spans several lines reports one value per line rather than one
// for the whole definition; see trace.go.
func (g *gen) emitTrace(b *body, f *ast.File) {
	// Definitions and bare expressions are forced in one source-ordered pass,
	// so `weave trace` reads down the file the way the file does. A definition
	// another one needs still reports early, since that is when it is built.
	decls, outs := f.Decls, f.Outputs
	for len(decls) > 0 || len(outs) > 0 {
		if len(decls) > 0 && (len(outs) == 0 || decls[0].NamePos.Line <= outs[0].Pos().Line) {
			d := decls[0]
			decls = decls[1:]
			if d.Arity() > 0 && d.Hidden {
				continue // a lifted channel, which is reported where it is written
			}
			if d.Arity() > 0 {
				text := "a function"
				if sch, ok := g.info.Decls[d.Name]; ok {
					text = types.SchemeString(sch)
				}
				b.line("w_trace_text(%d, \"%s\", \"%s\");", d.NamePos.Line, escape(d.Name), escape(text))
				continue
			}
			if g.endless[d.Name] != nil {
				// Never built, so there is nothing to show but what it is.
				b.line("w_trace_text(%d, \"%s\", \"an endless Thread\");", d.NamePos.Line, escape(d.Name))
				continue
			}
			// The accessor reports itself, line by line; forcing it is enough.
			// A definition ExpandPatterns generated reports nothing of its own —
			// the line already reported the whole value it was taken out of —
			// but it still has to be forced, or the names it binds never run.
			b.line("(void)%s();", g.cnames[d.Name])
			continue
		}
		e := outs[0]
		outs = outs[1:]
		g.traced(b, e, newScope(nil), "", e.Pos().Line)
	}
}

// endlessBody is the definition's endless producer when that is the whole of
// it — `saying is flow say start` — and nil otherwise.
//
// Such a value cannot be built, and never needs to be: every use that can
// finish at all is a chain that stops it, and that chain reads straight
// through the name to the `flow` it stands for. Advent of Code 2015 day 10
// wanted exactly this — the same sequence read at the 40th and the 50th
// place — and had to make it a function of the place instead.
func (g *gen) endlessBody(d *ast.Decl) *ast.App {
	if len(d.Clauses) != 1 {
		return nil
	}
	app, ok := d.Clauses[0].Body.(*ast.App)
	if !ok {
		return nil
	}
	fn, ok := app.Fn.(*ast.Var)
	if !ok || g.defined(fn.Name) {
		return nil
	}
	if (fn.Name == "flow" && len(app.Args) == 2) || (fn.Name == "wheel" && len(app.Args) == 1) {
		return app
	}
	return nil
}

// emitTopValue compiles a nullary definition into a memoised accessor, so that
// declaration order does not matter and an unused definition costs nothing.
func (g *gen) emitTopValue(d *ast.Decl) {
	cname := g.cnames[d.Name]
	// The flag is declared up front too, so that code written before the
	// accessor can test it rather than call: see callRegion.
	g.decls = append(g.decls, fmt.Sprintf("static Value %s(void);\nstatic bool %s_ready;", cname, cname))

	g.buildingTop = d.Name
	defer func() { g.buildingTop = "" }()
	b := &body{g: g}
	b.line("static Value %s_v;", cname)
	b.line("static bool %s_ready;", cname)
	b.open("static Value %s(void) {", cname)
	b.open("if (!%s_ready) {", cname)
	if len(d.Clauses) == 0 {
		b.line("%s_v = w_earth(0);", cname)
	} else if g.opts.Trace && !d.Hidden {
		// Reporting happens where the value is built, so that a definition
		// spanning several lines reports one value per line. emitTrace only
		// has to make sure the accessor runs.
		//
		// A definition that took its value apart reports under the pattern that
		// was written, holding the Twine or Thread whole: `(width, height)` on
		// one line rather than `width` and `height` on the same one. The
		// projections it expanded into are Hidden and report nothing.
		label := d.Name
		if d.Display != "" {
			label = d.Display
		}
		v := g.traced(b, d.Clauses[0].Body, newScope(nil), label, d.NamePos.Line)
		b.line("%s_v = %s;", cname, v)
	} else {
		v := g.expr(b, d.Clauses[0].Body, newScope(nil))
		b.line("%s_v = %s;", cname, v)
	}
	b.line("%s_ready = true;", cname)
	b.close("}")
	b.line("return %s_v;", cname)
	b.close("}")
	g.defs = append(g.defs, b.sb.String())
}

// emitTopFunc compiles a definition with parameters, including its clauses.
//
// Parameters are copied into locals so that a tail call can rebind them, and
// the body is wrapped in a loop when the definition calls itself in tail
// position. That is what makes recursion cost what a loop costs, rather than
// growing the C stack until it runs out.
func (g *gen) emitTopFunc(d *ast.Decl, loops bool) {
	cname := g.cnames[d.Name]
	if d.Memo {
		// The name every call site uses becomes the lookup, and the body moves
		// aside. Recursive calls go through it too, which is the whole point:
		// `fib` calling itself hits the table.
		g.emitMemo(d, cname)
		cname += "_body"
	}

	// A function with a consumed parameter is written twice over: the body,
	// which keeps the ownership it was handed, and the name everyone else
	// calls, which gives it back. See consume.go.
	consumed := g.consumed[d.Name]
	if len(consumed) > 0 {
		g.decls = append(g.decls, fmt.Sprintf("static Value %s(Value *env, Value *args);", cname))
		// The body takes its consumed parameters for its own, which is right
		// when the caller handed them over and wrong for everyone who comes in
		// by this name: they are lending, and a mark the argument still carries
		// is theirs. See w_lend.
		var lend, unlend strings.Builder
		for i, takes := range consumed {
			if takes {
				fmt.Fprintf(&lend, "  WObj *lent%d = w_lend(args[%d]);\n", i, i)
				fmt.Fprintf(&unlend, "  out = w_unlend(lent%d, out);\n", i)
			}
		}
		g.defs = append(g.defs, fmt.Sprintf(
			"static Value %s(Value *env, Value *args) {\n%s  Value out = w_disown(%s_move(env, args));\n%s  return out;\n}\n",
			cname, lend.String(), cname, unlend.String()))
		cname += "_move"
	}

	g.decls = append(g.decls, fmt.Sprintf("static Value %s(Value *env, Value *args);", cname))

	b := &body{g: g}
	b.open("static Value %s(Value *env, Value *args) {", cname)
	b.line("(void)env; (void)args;")

	params := make([]string, d.Arity())
	for i := range params {
		params[i] = fmt.Sprintf("p%d", g.fresh())
		b.line("Value %s = args[%d];", params[i], i)
		g.handedIn[params[i]] = handedIn{decl: d, index: i}
		defer delete(g.handedIn, params[i])
	}

	// The consumed parameters are ours for the length of the body, so an update
	// to one writes through and a fold seeded with one inherits the ownership
	// rather than disowning what it hands back.
	for i, takes := range consumed {
		if takes {
			g.owned[params[i]] = true
			defer delete(g.owned, params[i])
		}
	}

	var ti *tailInfo
	if !loops || d.Memo {
		g.checkInPlace(d, nil, consumed, false)
	}
	// A memoised definition keeps its self-calls as calls: turning one into a
	// jump would step around the very lookup the marker asked for.
	if loops && !d.Memo {
		owned := g.ownedParams(d)
		g.checkInPlace(d, owned, consumed, true)
		vars := map[string]bool{}
		for i, ok := range owned {
			// A consumed parameter is not disowned on the way out: the caller
			// gave up its reference, so what leaves is still ours to write.
			if ok && !(i < len(consumed) && consumed[i]) {
				vars[params[i]] = true
			}
		}
		ti = &tailInfo{name: d.Name, params: params, owned: owned, ownedVars: vars}
		// A parameter this loop may write through, and was not handed outright,
		// arrives as somebody else's: whatever mark it carries is theirs. It
		// comes off here, so the first update copies, and goes back on as the
		// loop returns. See w_lend.
		for i, ok := range owned {
			if ok && !(i < len(consumed) && consumed[i]) {
				lent := fmt.Sprintf("lent%d", g.fresh())
				b.line("WObj *%s = w_lend(%s);", lent, params[i])
				ti.lent = append(ti.lent, lent)
			}
		}
		// Nothing is shadowed at the top level, so an empty scope is the right
		// question to ask: a parameter sharing a name with a `remember`ed
		// definition is read as the definition, which refuses the region rather
		// than wrongly allowing it.
		outer := newScope(nil)
		if plan, ok := g.loopReleasable(d, outer); ok {
			// A top-level value is a memoised accessor, and one first mentioned
			// inside a turn would leave a global pointing at storage that turn
			// is about to forget. Forcing them here puts them outside every
			// region, which is where they were always going to end up. That
			// includes the ones a function handed in unchanged can reach.
			for _, name := range append(g.loopTopValues(d, outer), plan.force...) {
				b.line("(void)%s();", g.cnames[name])
			}
			// A loop whose turns build nothing has nothing to give back, and a
			// mark and a release every turn would be all it got (allocfree.go).
			// The values above are still built here and not later: one may read
			// the input or the terminal, and when that happens is something a
			// program can see.
			if !g.allocFree(d.Name) {
				for _, i := range plan.dynamic {
					ti.checked = append(ti.checked, params[i])
				}
				for _, i := range plan.evac {
					ti.evac = append(ti.evac, params[i])
				}
				// A collection the loop owns is copied here rather than on the first
				// turn, where the owned update verbs would otherwise do it — inside
				// the region, so that the release at the end of that turn would take
				// back the buffer every later turn writes to. See w_own.
				for _, i := range plan.inPlace {
					b.line("%s = w_own(%s);", params[i], params[i])
					was := fmt.Sprintf("own%d", g.fresh())
					b.line("WObj *%s = (%s).obj;", was, params[i])
					ti.kept = append(ti.kept, [2]string{params[i], was})
				}
				ti.region = fmt.Sprintf("mk%d", g.fresh())
				// One mark for the whole loop rather than one a turn. Releasing to
				// where the loop started gives back everything every turn so far
				// built, which is sound for the same reason releasing one turn is —
				// nothing that survives a turn points into it — and is both less
				// work per turn and more storage reclaimed.
				b.line("WMark %s = w_mark();", ti.region)
				if len(ti.evac) > 0 {
					ti.evacState = fmt.Sprintf("ev%d", g.fresh())
					b.line("WEvac %s;", ti.evacState)
					b.line("w_evac_init(&%s);", ti.evacState)
				}
			}
		}
		b.open("for (;;) {")
	}

	if g.opts.Trace {
		g.inFunc = true
		defer func() { g.inFunc = false }()
	}

	if g.opts.Watch != "" && d.Name == g.opts.Watch {
		// Everything emitted from here reports per call. This sits inside the
		// loop when there is one, because a self tail call is a jump and each
		// turn of that loop is a call — a counter bumped outside would file the
		// whole recursion as one.
		//
		// It also sits before the parameters are matched, so that every record
		// a call makes carries the same number, including the ones a pattern in
		// the parameter list binds.
		g.watchVar = fmt.Sprintf("c%d", g.fresh())
		b.line("int64_t %s = w_watch_enter();", g.watchVar)
		g.watching, g.watchLine = true, d.NamePos.Line
		defer func() { g.watching = false }()
	}

	g.emitting = d.Name
	g.emitClauses(b, d, params, ti)
	g.emitting = ""

	if ti != nil {
		b.close("}")
		// Unreachable: every path through the loop returns or continues.
		b.line("return w_earth(0);")
	}
	b.close("}")
	g.defs = append(g.defs, b.sb.String())
}

// emitMemo writes the lookup half of a `remember`ed definition: a table from
// the arguments to the result, consulted before the body runs and extended
// after.
//
// The table hashes and compares with the operations every other value already
// uses, so a remembered function can be keyed on a Knot, a Twine or a declared
// sum type without another line of runtime. It is never pruned, which is
// exactly the cost the marker asks you to accept.
//
// The arguments are copied to the stack first, because the body is free to
// overwrite them: a self tail call is a jump that assigns the parameters.
func (g *gen) emitMemo(d *ast.Decl, cname string) {
	g.decls = append(g.decls, fmt.Sprintf("static Value %s(Value *env, Value *args);", cname))
	g.decls = append(g.decls, fmt.Sprintf("static Value %s_body(Value *env, Value *args);", cname))

	n := d.Arity()
	b := &body{g: g}
	b.line("static WMemo *%s_memo;", cname)
	b.open("static Value %s(Value *env, Value *args) {", cname)
	b.line("if (%s_memo == NULL) %s_memo = w_memo_new(%d);", cname, cname, n)
	b.line("Value key[%d];", n)
	for i := 0; i < n; i++ {
		b.line("key[%d] = args[%d];", i, i)
	}
	b.line("Value seen;")
	b.line("if (w_memo_get(%s_memo, key, &seen)) return seen;", cname)
	b.line("Value result = %s_body(env, args);", cname)
	b.line("w_memo_put(%s_memo, key, result);", cname)
	b.line("return result;")
	b.close("}")
	g.defs = append(g.defs, b.sb.String())
}

// emitClauses lays out a multi-clause definition as ordered pattern tests over
// the parameter variables.
func (g *gen) emitClauses(b *body, d *ast.Decl, params []string, ti *tailInfo) {
	for _, cl := range d.Clauses {
		sc := newScope(nil)
		var conds []string
		var binds []binding
		for i, p := range cl.Params {
			c, bs := g.match(p, params[i])
			if c != "" {
				conds = append(conds, c)
			}
			binds = append(binds, bs...)
		}

		g.escaping, g.released = g.releasable(cl), nil

		if len(conds) == 0 && cl.Guard == nil {
			g.emitBound(b, binds, sc)
			v, jumped := g.exprTail(b, cl.Body, sc, ti)
			if !jumped {
				g.emitReturn(b, leaveLoop(ti, v))
			}
			g.escaping, g.released = nil, nil
			return // an unconditional clause ends the chain
		}
		// The clause chain already falls through — each arm is an `if` that
		// returns, not an `else` — so a guard only has to nest one level
		// further in. It goes *after* the bindings because it reads what they
		// bound, and inside the pattern test because reading them before the
		// pattern matched would be reading the wrong constructor's fields.
		if len(conds) > 0 {
			b.open("if (%s) {", strings.Join(conds, " && "))
		} else {
			b.open("{")
		}
		g.emitBound(b, binds, sc)
		if cl.Guard != nil {
			b.open("if ((%s).spirit) {", g.expr(b, cl.Guard, sc))
		}
		v, jumped := g.exprTail(b, cl.Body, sc, ti)
		if !jumped {
			g.emitReturn(b, leaveLoop(ti, v))
		}
		if cl.Guard != nil {
			b.close("}")
		}
		b.close("}")
		g.escaping, g.released = nil, nil
	}
	b.line("w_fail(\"no clause of `%s` matched\");", escape(d.Name))
	b.line("return w_earth(0);")
}

// leaveLoop is what a loop that evacuates answers with: v, copied out of the
// staging blocks the loop kept its carried value in, which are then freed. Any
// other definition answers v as it stands. See w_evac_leave in the runtime for
// why a value may not go on pointing at a staging block once its loop is over.
func leaveLoop(ti *tailInfo, v string) string {
	if ti == nil {
		return v
	}
	if ti.evacState != "" {
		v = fmt.Sprintf("w_evac_leave(&%s, %s, %s)", ti.evacState, ti.region, v)
	}
	// What was borrowed goes back to whoever lent it, last: the answer is
	// worked out first, since it is what says whether the thing lent is the
	// thing coming out.
	for _, lent := range ti.lent {
		v = fmt.Sprintf("w_unlend(%s, %s)", lent, v)
	}
	return v
}

// emitReturn writes the return, handing back first whatever Threads this clause
// built and nothing else can reach. The result is taken into a local before the
// frees run, since it is usually read out of one of them.
func (g *gen) emitReturn(b *body, v string) {
	if g.watching {
		// What the call answered. A tail call does not come through here — it
		// is a jump, and the next call's records are what follows it — which is
		// right: an iteration's answer is the next iteration.
		out := fmt.Sprintf("z%d", g.fresh())
		b.line("Value %s = %s;", out, v)
		b.line("w_watch(%s, %d, \"\", %s);", g.watchVar, g.watchLine, out)
		v = out
	}
	if len(g.released) == 0 {
		b.line("return %s;", v)
		return
	}
	out := fmt.Sprintf("z%d", g.fresh())
	b.line("Value %s = %s;", out, v)
	for _, name := range g.released {
		b.line("w_thread_release(%s);", name)
	}
	b.line("return %s;", out)
}

// binding is one variable a pattern introduces, with the C expression that
// reads it out of the matched value.
type binding struct {
	name string
	expr string
	pos  token.Pos // where the name was written, for `weave trace -watch`
}

func (g *gen) emitBound(b *body, binds []binding, sc *scope) {
	for _, bd := range binds {
		// A pattern that binds a whole variable needs no copy: naming the same
		// C variable is both cheaper and keeps the identity, which is what lets
		// the ownership analysis recognise a parameter it is threading.
		if isCIdent(bd.expr) {
			sc.bind(bd.name, bd.expr)
			g.watch(b, bd.pos, bd.name, bd.expr)
			continue
		}
		v := fmt.Sprintf("b%d", g.fresh())
		b.line("Value %s = %s;", v, bd.expr)
		sc.bind(bd.name, v)
		g.watch(b, bd.pos, bd.name, v)
	}
}

// watch records what a name held, when the function being emitted is the one
// `weave trace -watch` was pointed at. It is off everywhere else, which is the
// whole design: recording per call defeats the fusion inside a body the way
// staged compilation defeats it across lines, so it is paid for one function at
// a time and only when it is asked for.
func (g *gen) watch(b *body, pos token.Pos, name, val string) {
	if !g.watching {
		return
	}
	b.line("w_watch(%s, %d, \"%s\", %s);", g.watchVar, pos.Line, escape(name), val)
}

// firstValue reports the first value a binding inside a function body ever
// holds, as an ordinary by-line record — so the ghost text on that line says
// what the name was the first time through.
//
// It is one value where there are many, and it is the first rather than the
// last because the first is the one you can reason about: it is the call you
// would have made by hand. The rest are what `-watch` is for.
//
// The flag is per binding site rather than per function, which costs one
// predictable branch and is right for every shape at once — a lambda inside the
// body, a binding under a `ward`, a self tail call that comes round again. It
// records the first time this line is reached, whatever reached it.
func (g *gen) firstValue(b *body, pos token.Pos, name, val string) {
	if !g.opts.Trace || !g.inFunc || pos.Line == 0 {
		return
	}
	seen := fmt.Sprintf("seen%d", g.fresh())
	b.line("static bool %s;", seen)
	b.open("if (!%s) {", seen)
	b.line("%s = true;", seen)
	b.line("w_trace(%d, \"%s\", %s);", pos.Line, escape(name), val)
	b.close("}")
}

// isCIdent reports whether an emitted expression is just a variable name.
func isCIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			(i > 0 && c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func (g *gen) fresh() int {
	g.next++
	return g.next
}

// match compiles a pattern into a test on subject plus the variables it binds.
// An empty condition means the pattern always matches.
// matchFailure is the message a pattern trap carries: where it is written, and
// what shape it wanted. A failure with no position is a failure you cannot
// find — the program stops, says four words, and leaves you grepping.
func (g *gen) matchFailure(pos token.Pos, what string) string {
	return fmt.Sprintf("%q", fmt.Sprintf("%s:%d:%d: %s did not match the value given to it",
		g.bag.File, pos.Line, pos.Col, what))
}

// isText answers whether a `[…]` pattern is taking text apart rather than a
// Thread. The checker settled that during inference; a type variable resolves
// in place, so what it recorded reads correctly here even when it was still
// undecided when it was written down.
func (g *gen) isText(p *ast.PThread) bool {
	t, ok := g.info.Pats[p]
	if !ok {
		return false
	}
	con, named := types.Resolve(t).(*types.Con)
	return named && con.Name == types.Air
}

func (g *gen) match(p ast.Pattern, subject string) (string, []binding) {
	switch p := p.(type) {
	case *ast.PWild, *ast.PBad:
		return "", nil

	case *ast.PVar:
		return "", []binding{{p.Name, subject, p.P}}

	case *ast.PInt:
		return fmt.Sprintf("(%s).earth == %dLL", subject, p.Value), nil
	case *ast.PFloat:
		return fmt.Sprintf("(%s).water == %v", subject, p.Value), nil
	case *ast.PChar:
		return fmt.Sprintf("(%s).fire == %d", subject, p.Value), nil
	case *ast.PText:
		return fmt.Sprintf("w_equal(%s, w_air_cstr(\"%s\"))", subject, escape(p.Value)), nil

	case *ast.PTwine:
		var conds []string
		var binds []binding
		for i, sub := range p.Elems {
			c, bs := g.match(sub, fmt.Sprintf("w_twine_at(%s, %d)", subject, i))
			if c != "" {
				conds = append(conds, c)
			}
			binds = append(binds, bs...)
		}
		return strings.Join(conds, " && "), binds

	case *ast.PThread:
		// A length test, then the elements by position. The rest, when there
		// is one, is a slice sharing the same storage — Threads are arrays and
		// text is a pointer and a length, so either way that costs a header and
		// no copying, and `wp_drop` already knows which it was handed.
		//
		// The same pattern serves both: `[a b]` over a Thread binds two
		// elements and over text binds two Fires. Only the two reads differ,
		// and the checker recorded which subject this was.
		n := len(p.Elems)
		text := g.isText(p)
		var length string
		switch {
		case text && p.Rest != nil:
			length = fmt.Sprintf("w_air_runes_upto(%s, %d) == %d", subject, n, n)
		case text:
			length = fmt.Sprintf("w_air_runes_upto(%s, %d) == %d", subject, n+1, n)
		case p.Rest != nil:
			length = fmt.Sprintf("w_thread_len(%s) >= %d", subject, n)
		default:
			length = fmt.Sprintf("w_thread_len(%s) == %d", subject, n)
		}
		at := "w_thread_at(%s, %d)"
		if text {
			at = "w_air_rune_at(%s, %d)"
		}
		conds := []string{length}
		var binds []binding
		for i, sub := range p.Elems {
			c, bs := g.match(sub, fmt.Sprintf(at, subject, i))
			if c != "" {
				conds = append(conds, c)
			}
			binds = append(binds, bs...)
		}
		if v, ok := p.Rest.(*ast.PVar); ok {
			binds = append(binds, binding{v.Name,
				fmt.Sprintf("wp_drop(w_earth(%d), %s)", n, subject), v.P})
		}
		return strings.Join(conds, " && "), binds

	case *ast.PCtor:
		return g.matchCtor(p, subject)
	}
	return "", nil
}

func (g *gen) matchCtor(p *ast.PCtor, subject string) (string, []binding) {
	switch p.Name {
	case "Light":
		return fmt.Sprintf("(%s).spirit", subject), nil
	case "Shadow":
		return fmt.Sprintf("!(%s).spirit", subject), nil
	case "Stilled":
		return fmt.Sprintf("!w_is_held(%s)", subject), nil

	case "Held":
		cond := fmt.Sprintf("w_is_held(%s)", subject)
		if len(p.Args) != 1 {
			return cond, nil
		}
		inner := fmt.Sprintf("w_hold_inner(%s)", subject)
		sub, binds := g.match(p.Args[0], inner)
		if sub != "" {
			cond += " && " + sub
		}
		return cond, binds

	case "knot":
		var binds []binding
		var conds []string
		fields := []string{
			fmt.Sprintf("w_earth((%s).knot.row)", subject),
			fmt.Sprintf("w_earth((%s).knot.col)", subject),
		}
		for i, sub := range p.Args {
			if i >= len(fields) {
				break
			}
			c, bs := g.match(sub, fields[i])
			if c != "" {
				conds = append(conds, c)
			}
			binds = append(binds, bs...)
		}
		return strings.Join(conds, " && "), binds
	}

	if idx, ok := weavingIndex[p.Name]; ok {
		cond := fmt.Sprintf("w_data_index(%s) == %d", subject, idx)
		if len(p.Args) != 1 {
			return cond, nil
		}
		sub, binds := g.match(p.Args[0], fmt.Sprintf("w_data_field(%s, 0)", subject))
		if sub != "" {
			cond += " && " + sub
		}
		return cond, binds
	}

	if uc, ok := g.userCtors[p.Name]; ok {
		conds := []string{fmt.Sprintf("w_data_index(%s) == %d", subject, uc.Index)}
		var binds []binding
		for i, sub := range p.Args {
			c, bs := g.match(sub, fmt.Sprintf("w_data_field(%s, %d)", subject, i))
			if c != "" {
				conds = append(conds, c)
			}
			binds = append(binds, bs...)
		}
		return strings.Join(conds, " && "), binds
	}

	g.bag.Add(p.P, "`%s` is not supported by the backend yet", p.Name)
	return "0", nil
}

// -------------------------------------------------------------- expressions

// expr emits any statements the expression needs and returns a C expression
// holding its value.
func (g *gen) expr(b *body, e ast.Expr, sc *scope) string {
	switch e := e.(type) {
	case *ast.IntLit:
		// A number literal settles on Earth unless the definition it sits in
		// made it a Water — `sub n 1` where n is a Water is a Water 1.
		if g.primitiveType(e) == types.Water {
			return fmt.Sprintf("w_water(%d)", e.Value)
		}
		if g.isHeart(e) {
			return fmt.Sprintf("((Value){.tag = W_HEART, .obj = (WObj *)&%s})", g.staticHeart(e))
		}
		return fmt.Sprintf("w_earth(%dLL)", e.Value)
	case *ast.FloatLit:
		return fmt.Sprintf("w_water(%v)", e.Value)
	case *ast.CharLit:
		return fmt.Sprintf("w_fire(%d)", e.Value)
	case *ast.TextLit:
		if c, ok := g.constExpr(e, sc); ok {
			return c
		}
		return fmt.Sprintf("w_air(\"%s\", %d)", escape(e.Value), len(e.Value))

	case *ast.Var:
		return g.variable(b, e, sc)

	case *ast.Ctor:
		// `Source` is capitalised but is a value, not a constructor.
		if e.Name == "Source" {
			return "w_get_source()"
		}
		return g.ctorValue(b, e.Name, nil, e.P, sc)

	case *ast.App:
		return g.app(b, e, sc)

	case *ast.Lambda:
		return g.lambda(b, e, sc)

	case *ast.Let:
		inner := newScope(sc)
		done := map[*ast.Bind]bool{}
		groups := ast.ChannelGroups(e.Binds)
		for _, bind := range e.Binds {
			if done[bind] {
				continue // emitted with the rest of its group
			}
			if group, mutual := groups[bind]; mutual {
				g.bindGroup(b, group, inner)
				for _, m := range group {
					done[m] = true
				}
				continue
			}
			g.bind(b, bind, inner)
		}
		return g.expr(b, e.Body, inner)

	case *ast.Ward:
		return g.ward(b, e, sc)

	case *ast.ThreadLit:
		if len(e.Elems) == 0 {
			return "w_thread_empty()"
		}
		if c, ok := g.constExpr(e, sc); ok {
			return c
		}
		items := make([]string, len(e.Elems))
		for i, el := range e.Elems {
			items[i] = g.expr(b, el, sc)
		}
		arr := fmt.Sprintf("a%d", g.fresh())
		b.line("Value %s[] = {%s};", arr, strings.Join(items, ", "))
		return fmt.Sprintf("w_thread_copy(%s, %d)", arr, len(items))

	case *ast.TwineLit:
		if c, ok := g.constExpr(e, sc); ok {
			return c
		}
		items := make([]string, len(e.Elems))
		for i, el := range e.Elems {
			items[i] = g.expr(b, el, sc)
		}
		arr := fmt.Sprintf("a%d", g.fresh())
		b.line("Value %s[] = {%s};", arr, strings.Join(items, ", "))
		return fmt.Sprintf("w_twine_copy(%s, %d)", arr, len(items))

	case *ast.WebLit:
		// A literal builds up from the empty Web, one entry at a time.
		acc := fmt.Sprintf("m%d", g.fresh())
		b.line("Value %s = w_web_empty();", acc)
		for _, pair := range e.Pairs {
			k := g.expr(b, pair.Key, sc)
			v := g.expr(b, pair.Val, sc)
			b.line("%s = w_web_put(%s, %s, %s);", acc, acc, k, v)
		}
		return acc
	}
	return "w_earth(0)"
}

func (g *gen) variable(b *body, e *ast.Var, sc *scope) string {
	if c, ok := sc.lookup(e.Name); ok {
		return c
	}
	if e.Name == "Source" {
		return "w_get_source()"
	}
	if d := g.endless[e.Name]; d != nil {
		g.bag.AddHint(e.P,
			fmt.Sprintf("read it through something that stops: `%s | nth 10`, `%s | take 5`, `%s | seek …`", e.Name, e.Name, e.Name),
			"`%s` is an endless Thread, and here nothing stops it", e.Name)
		return "w_thread_empty()"
	}
	if g.topVals[e.Name] {
		return g.cnames[e.Name] + "()"
	}
	if arity, ok := g.topFns[e.Name]; ok {
		return fmt.Sprintf("w_closure_value(&%s)", g.constClosure(g.cnames[e.Name], arity))
	}
	if bi, ok := builtins[e.Name]; ok {
		// A builtin taking no arguments is a constant, so naming it calls it.
		if bi.arity == 0 {
			return fmt.Sprintf("%s()", bi.cname)
		}
		return fmt.Sprintf("w_closure_value(&%s)", g.constClosure(g.wrapper(e.Name, bi), bi.arity))
	}
	g.unsupported(e.P, e.Name)
	return "w_earth(0)"
}

// unsupported reports a prelude name the runtime does not implement yet.
func (g *gen) unsupported(pos token.Pos, name string) {
	if name == "flow" || name == "wheel" || name == "primes" {
		// None is ever built, only run: the loop that consumes one holds a
		// single element at a time. So it has to be created and consumed in
		// the same pipeline, where the compiler can see both ends.
		example := "`flow (add 1) 1 | take 10`"
		switch name {
		case "wheel":
			example = "`wheel [1 2 3] | take 10`"
		case "primes":
			example = "`primes | takewhile (gt 100)`"
		}
		g.bag.AddHint(pos,
			"consume it in the same pipeline that creates it, as in "+example,
			"a `%s` is endless, so it cannot be bound to a name or passed around", name)
		return
	}
	g.bag.AddHint(pos, "the runtime does not implement it yet",
		"`%s` cannot be compiled", name)
}

// wrapper emits, once per builtin, a closure-shaped adapter so the verb can be
// passed around as a value.
func (g *gen) wrapper(name string, bi builtin) string {
	if w, ok := g.wrappers[name]; ok {
		return w
	}
	w := "wrap_" + sanitize(name)
	g.wrappers[name] = w

	args := make([]string, bi.arity)
	for i := range args {
		args[i] = fmt.Sprintf("args[%d]", i)
	}
	g.decls = append(g.decls, fmt.Sprintf("static Value %s(Value *env, Value *args);", w))
	g.defs = append(g.defs, fmt.Sprintf(
		"static Value %s(Value *env, Value *args) {\n  (void)env;\n  return %s(%s);\n}\n",
		w, bi.cname, strings.Join(args, ", ")))
	return w
}

// ctorValue builds a constructor application, or a closure over the
// constructor when it is used as a plain value, as in `bend Held xs`.
func (g *gen) ctorValue(b *body, name string, args []string, pos token.Pos, sc *scope) string {
	arity, known := ctorArity[name]
	if uc, isUser := g.userCtors[name]; isUser {
		arity, known = uc.Arity, true
	}
	if !known {
		g.unsupported(pos, name)
		return "w_earth(0)"
	}

	// A constructor that carries nothing is already a value.
	switch name {
	case "Light":
		return "W_LIGHT"
	case "Shadow":
		return "W_SHADOW"
	case "Stilled":
		return "w_stilled()"
	}
	if uc, isUser := g.userCtors[name]; isUser && uc.Arity == 0 {
		return g.nullaryCtor(name, uc.Index) + "()"
	}

	if len(args) < arity {
		closure := fmt.Sprintf("w_closure_value(&%s)", g.constClosure(g.ctorWrapper(name, arity), arity))
		if len(args) == 0 {
			return closure
		}
		// Partially applied, as in `bend (Step North) ns`: hand the arguments
		// so far to the closure, which keeps them until the rest arrive.
		arr := fmt.Sprintf("a%d", g.fresh())
		b.line("Value %s[] = {%s};", arr, strings.Join(args, ", "))
		return fmt.Sprintf("w_call(%s, %s, %d)", closure, arr, len(args))
	}
	return g.ctorBuild(name, args)
}

// nullaryCtor emits an accessor for a constructor that carries nothing, so the
// one object it needs is built once rather than on every mention.
// emitInternNullary builds every constructor that carries nothing, once, at
// startup — before anything can have taken a region mark.
//
// A nullary constructor's value is a singleton kept in a static, so the *first*
// mention of `Green` decides where it lives for the rest of the program. Inside
// a region that is a dangling pointer the moment the turn is released, and the
// static goes on handing it out: a game drew its first frame in colour and its
// second in whatever the arena had put there since, and a loop that named one
// segfaulted outright. It is the third memoised global, after a `remember`
// table (which refuses the region) and a top-level value (which is forced
// before it) — and the only one that can simply be built up front, because it
// depends on nothing.
//
// The call is unconditional so that main reads the same either way; with no
// such constructors the function is empty and the C compiler drops it.
func (g *gen) emitInternNullary() {
	var b strings.Builder
	b.WriteString("static void w_intern_nullary(void) {\n")
	for _, fn := range g.nullaries {
		fmt.Fprintf(&b, "  (void)%s();\n", fn)
	}
	b.WriteString("}\n")
	g.decls = append(g.decls, "static void w_intern_nullary(void);")
	g.defs = append(g.defs, b.String())
}

func (g *gen) nullaryCtor(name string, index int) string {
	key := "nullary:" + name
	if w, ok := g.wrappers[key]; ok {
		return w
	}
	fn := "wd_" + sanitize(name)
	g.wrappers[key] = fn
	g.nullaries = append(g.nullaries, fn)
	g.decls = append(g.decls, fmt.Sprintf("static Value %s(void);", fn))
	g.defs = append(g.defs, fmt.Sprintf(`static Value %s(void) {
  static Value v;
  static bool built;
  if (!built) {
    v = w_data("%s", %d, NULL, 0);
    built = true;
  }
  return v;
}
`, fn, name, index))
	return fn
}

// ctorBuild is the C expression constructing name from its fields.
func (g *gen) ctorBuild(name string, args []string) string {
	switch name {
	case "Held":
		return fmt.Sprintf("w_held(%s)", args[0])
	case "knot":
		return fmt.Sprintf("w_knot_make((%s).earth, (%s).earth)", args[0], args[1])
	}
	if idx, ok := weavingIndex[name]; ok {
		return fmt.Sprintf("w_data(\"%s\", %d, (Value[]){%s}, 1)", name, idx, args[0])
	}
	if uc, ok := g.userCtors[name]; ok {
		return fmt.Sprintf("w_data(\"%s\", %d, (Value[]){%s}, %d)",
			name, uc.Index, strings.Join(args, ", "), len(args))
	}
	return "w_earth(0)"
}

// ctorWrapper emits, once per constructor, a closure-shaped adapter so the
// constructor can be passed around like any other function.
func (g *gen) ctorWrapper(name string, arity int) string {
	key := "ctor:" + name
	if w, ok := g.wrappers[key]; ok {
		return w
	}
	w := "wrap_ctor_" + sanitize(name)
	g.wrappers[key] = w

	fields := make([]string, arity)
	for i := range fields {
		fields[i] = fmt.Sprintf("args[%d]", i)
	}
	g.decls = append(g.decls, fmt.Sprintf("static Value %s(Value *env, Value *args);", w))
	g.defs = append(g.defs, fmt.Sprintf(
		"static Value %s(Value *env, Value *args) {\n  (void)env;\n  return %s;\n}\n",
		w, g.ctorBuild(name, fields)))
	return w
}

// arrayOf lays out arguments as the C array a compiled function takes, and
// names it.
func (g *gen) arrayOf(b *body, args []string) string {
	arr := fmt.Sprintf("a%d", g.fresh())
	b.line("Value %s[] = {%s};", arr, strings.Join(args, ", "))
	return arr
}

// app compiles a call, using a direct C call whenever the callee is known and
// saturated.
func (g *gen) app(b *body, e *ast.App, sc *scope) string {
	// `fires "abc"` is the same Thread every time: see constant.go.
	if c, ok := g.constExpr(e, sc); ok {
		return c
	}
	if g.opts.Tally && e.P.Line > 0 {
		b.line("w_tally_src = %d;", e.P.Line)
	}
	if out, looped := g.churnLoop(b, e, sc); looped {
		return out
	}
	// A chain of Thread verbs becomes one loop rather than a call per stage.
	if out, fused := g.tryFuse(b, e, sc); fused {
		return out
	}

	// `pick` must not evaluate the branch it does not take, and the other
	// verbs with a lazy argument must not evaluate it until they know they
	// need it. See lazyArgs.
	if v, ok := e.Fn.(*ast.Var); ok && g.isVerb(v.Name, sc) {
		if _, tail, lazy := lazyArgs(v.Name, len(e.Args)); lazy {
			if v.Name == "pick" {
				return g.pick(b, e, sc)
			}
			return g.lazy(b, e, v.Name, tail[0], sc)
		}
	}

	if v, ok := e.Fn.(*ast.Ctor); ok && v.Name != "Source" {
		args := g.args(b, e.Args, sc)
		return g.ctorValue(b, v.Name, args, v.P, sc)
	}

	// An update to a collection the compiler is holding owned — a fused fold's
	// accumulator — writes through instead of copying.
	if out, ok := g.ownedUpdate(b, e, sc); ok {
		return out
	}

	// A helper handed a collection the generator holds owned takes it outright,
	// so what it hands back is still ours to write to.
	if out, ok := g.movedCall(b, e, sc); ok {
		return out
	}

	if v, ok := e.Fn.(*ast.Var); ok {
		if _, shadowed := sc.lookup(v.Name); !shadowed {
			if arity, isTop := g.topFns[v.Name]; isTop && len(e.Args) == arity {
				tail := g.tailExpr == ast.Expr(e)
				args := g.args(b, e.Args, sc)
				call := fmt.Sprintf("%s(NULL, %s)", g.cnames[v.Name], g.arrayOf(b, args))
				if !tail && g.callRegion(b, e, v.Name, sc) {
					mk, r := fmt.Sprintf("mk%d", g.fresh()), fmt.Sprintf("r%d", g.fresh())
					b.line("WMark %s = w_mark();", mk)
					b.line("Value %s = %s;", r, call)
					b.line("w_release(%s);", mk)
					return r
				}
				return call
			}
			// A definition of the program's own that shares a verb's name
			// hides the verb whatever it is applied to. Called with fewer
			// arguments than it takes it is a partial application of *it*:
			// reading `round 10` as the prelude's `round`, because one
			// argument happens to be the prelude's arity, handed a number to
			// a fold that wanted a function.
			if g.isVerb(v.Name, sc) {
				if out, ok := g.verbCall(b, e, v.Name, sc); ok {
					return out
				}
			}
		}
	}

	// General case: build the callee, then apply the arguments one at a time.
	fn := g.expr(b, e.Fn, sc)
	saved := g.feeding
	g.feeding = ""
	args := g.regexArgs(g.args(b, e.Args, sc), e)
	g.feeding = saved
	arr := fmt.Sprintf("a%d", g.fresh())
	b.line("Value %s[] = {%s};", arr, strings.Join(args, ", "))
	return fmt.Sprintf("w_call(%s, %s, %d)", fn, arr, len(args))
}

// verbCall compiles a saturated call of a prelude verb as a direct call into
// the runtime, when the verb has one.
func (g *gen) verbCall(b *body, e *ast.App, name string, sc *scope) (string, bool) {
	// The game loops are the one place a Weave function is called from C, so
	// nothing that reasons about loops reaches inside them. What can still be
	// said is what a turn's *drawing* costs: see gameLoop.
	if out, ok := g.gameLoop(b, e, name, sc); ok {
		return out, true
	}
	bi, ok := builtins[name]
	if !ok || len(e.Args) != bi.arity {
		return "", false
	}
	if out, ok := g.countMarks(b, e, name, sc); ok {
		return out, true
	}
	if out, ok := g.updateInline(b, e, name, false, sc); ok {
		return out, true
	}
	if out, ok := g.searchInRegions(b, e, name, sc); ok {
		return out, true
	}
	// An endless Thread handed to a verb that wants all of it is reported
	// naming that verb, which is the one in the way. See acceptEndless.
	saved := g.feeding
	g.feeding = name
	args := g.regexArgs(g.args(b, e.Args, sc), e)
	// An argument built for this call and reachable from nothing else goes
	// back the moment the call returns. It has to be in a variable first: what
	// `args` holds is the expression that *builds* the Thread, and naming it
	// twice would build two. See escape.go.
	g.feeding = saved
	throwaway := g.throwawayArgs(e, name, sc)
	for _, i := range throwaway {
		args[i] = g.hoist(b, args[i])
	}
	// With the operand type known, call the typed helper rather than the verb
	// that has to dispatch on tags.
	cname := bi.cname
	if typed, ok := g.specialiseCall(name, e.Args); ok {
		cname = typed
	} else if typed, ok := g.specialiseRead(name, e.Args); ok {
		cname = typed
	}
	call := fmt.Sprintf("%s(%s)", g.sited(cname, name, e.Fn.Pos()), strings.Join(args, ", "))
	if len(throwaway) == 0 {
		return call, true
	}
	out := fmt.Sprintf("z%d", g.fresh())
	b.line("Value %s = %s;", out, call)
	for _, i := range throwaway {
		b.line("w_thread_release(%s);", args[i])
	}
	return out, true
}

// countMarks reads `marks run text | len` as the count it is. Counting how
// often a run appears in a line is how a text grid is measured — the round
// rocks in a column, the `#`s in a row — and building the Thread of where they
// all are only to ask how long it is was most of what such a count cost.
func (g *gen) countMarks(b *body, e *ast.App, name string, sc *scope) (string, bool) {
	if name != "len" || len(e.Args) != 1 {
		return "", false
	}
	inner, ok := e.Args[0].(*ast.App)
	if !ok || len(inner.Args) != 2 {
		return "", false
	}
	v, ok := inner.Fn.(*ast.Var)
	if !ok || v.Name != "marks" {
		return "", false
	}
	if _, shadowed := sc.lookup(v.Name); shadowed || !g.isVerb(v.Name, sc) {
		return "", false
	}
	if _, isTop := g.topFns[v.Name]; isTop {
		return "", false
	}
	args := g.args(b, inner.Args, sc)
	return fmt.Sprintf("wp_marks_count(%s, %s)", args[0], args[1]), true
}

// regexArgs puts the compiled program in place of the pattern a regex call was
// written with.
//
// The pattern is parsed by the *checker* — it has to be, since the number of
// capture groups is what decides the type of a match — so by the time the
// backend sees the call there is a program to hand and no text worth passing.
// What arrives in the runtime is an array of instructions, which is why the
// machine there has no parser and a regex cannot fail at runtime.
func (g *gen) regexArgs(args []string, e *ast.App) []string {
	pattern, isRegex := g.info.Regex[e]
	if !isRegex || len(args) == 0 {
		return args
	}
	name, seen := g.rePrograms[pattern]
	if !seen {
		prog, err := regex.Compile(pattern)
		if err != nil {
			// The checker reported this already and stopped the build; reaching
			// here at all would mean the two disagree.
			return args
		}
		name = fmt.Sprintf("re%d", len(g.rePrograms))
		g.rePrograms[pattern] = name
		g.closureDecls = append(g.closureDecls,
			fmt.Sprintf("static const int64_t %s_code[] = {%s};", name, prog.GoString()),
			// The header a packed Thread has: `obj.kind` is the tag its
			// elements share rather than W_THREAD, and `elems == NULL` is what
			// says it is packed. See w_thread_packed.
			fmt.Sprintf("static WThread %s = {{W_SHARED, W_EARTH}, %d, NULL, (int64_t *)%s_code};",
				name, len(prog.Code), name))
	}
	args[0] = fmt.Sprintf("w_thread_value(&%s)", name)
	return args
}

func (g *gen) args(b *body, exprs []ast.Expr, sc *scope) []string {
	out := make([]string, len(exprs))
	for i, a := range exprs {
		out[i] = g.expr(b, a, sc)
	}
	return out
}

// pick compiles the lazy conditional to a C statement so only the taken branch
// runs.
func (g *gen) pick(b *body, e *ast.App, sc *scope) string {
	cond := g.expr(b, e.Args[0], sc)
	res := b.tmp()
	b.open("if ((%s).spirit) {", cond)
	v := g.expr(b, e.Args[1], sc)
	b.line("%s = %s;", res, v)
	b.close("} else {")
	b.indent++
	w := g.expr(b, e.Args[2], sc)
	b.line("%s = %s;", res, w)
	b.close("}")
	return res
}

// lazy compiles `and`, `or`, `otherwise`, `rescue` or `snag` so that the
// argument it may not need is worked out only when it is. See lazyArgs.
func (g *gen) lazy(b *body, e *ast.App, name string, tail int, sc *scope) string {
	cond, now, _ := g.lazyTest(b, e, name, sc)
	res := b.tmp()
	b.open("if (%s) {", cond)
	b.line("%s = %s;", res, now)
	b.close("} else {")
	b.indent++
	v := g.expr(b, e.Args[tail], sc)
	b.line("%s = %s;", res, v)
	b.close("}")
	return res
}

// lazyTest evaluates the argument a lazy verb always needs and answers the C
// condition under which the other one is *not* needed, together with what
// the call answers in that case.
func (g *gen) lazyTest(b *body, e *ast.App, name string, sc *scope) (cond, now string, first int) {
	switch name {
	case "and":
		a := g.hoist(b, g.expr(b, e.Args[0], sc))
		return fmt.Sprintf("!(%s).spirit", a), "w_spirit(false)", 0
	case "or":
		a := g.hoist(b, g.expr(b, e.Args[0], sc))
		return fmt.Sprintf("(%s).spirit", a), "w_spirit(true)", 0
	case "otherwise":
		if cond, now, ok := g.directRead(b, e.Args[1], sc); ok {
			return cond, now, 1
		}
		h := g.hoist(b, g.expr(b, e.Args[1], sc))
		return fmt.Sprintf("w_is_held(%s)", h), fmt.Sprintf("w_hold_inner(%s)", h), 1
	case "rescue":
		w := g.hoist(b, g.expr(b, e.Args[1], sc))
		return fmt.Sprintf("w_data_index(%s) == 0", w), fmt.Sprintf("w_data_field(%s, 0)", w), 1
	case "snag":
		w := g.hoist(b, g.expr(b, e.Args[1], sc))
		return fmt.Sprintf("w_data_index(%s) == 1", w), fmt.Sprintf("w_data_field(%s, 0)", w), 1
	}
	panic("lazyTest: " + name)
}

// lambda lifts an anonymous function to the top level, capturing whatever it
// refers to from the enclosing scope.
func (g *gen) lambda(b *body, e *ast.Lambda, sc *scope) string {
	cname, captured := g.lambdaFn(e, sc)
	if len(captured) == 0 {
		return fmt.Sprintf("w_closure_value(&%s)", g.constClosure(cname, len(e.Params)))
	}
	arr := g.captureArray(b, captured, sc)
	return fmt.Sprintf("w_closure(%s, %d, %s, %d)", cname, len(e.Params), arr, len(captured))
}

// captureArray emits the array of values a closure carries.
// constClosure names a file-scope closure for a function that captures nothing.
//
// Such a closure is a constant: `w_apply` copies before it writes, so nothing
// can ever mutate one, and every `w_closure(f, n, NULL, 0)` in a program builds
// the identical object. Building it per call cost two allocations each time —
// on Advent of Code 2024 day 2, which makes two of them per report and then
// again per damped retry, that was nine thousand allocations of the same two
// values.
func (g *gen) constClosure(cname string, arity int) string {
	if name, seen := g.closures[cname]; seen {
		return name
	}
	name := fmt.Sprintf("cl%d", g.fresh())
	slots := arity
	if slots == 0 {
		slots = 1
	}
	// These go after every forward declaration rather than among them: the
	// static names the function, and the function may not have been declared
	// at the point its first closure was wanted.
	g.closureDecls = append(g.closureDecls,
		fmt.Sprintf("static Value %s_slots[%d];", name, slots),
		fmt.Sprintf("static WClosure %s = {{W_SHARED, W_CLOSURE}, %s, %d, 0, 0, %s_slots};",
			name, cname, arity, name))
	g.closures[cname] = name
	return name
}

func (g *gen) captureArray(b *body, captured []string, sc *scope) string {
	vals := make([]string, len(captured))
	for i, name := range captured {
		c, _ := sc.lookup(name)
		vals[i] = c
	}
	arr := fmt.Sprintf("c%d", g.fresh())
	b.line("Value %s[] = {%s};", arr, strings.Join(vals, ", "))
	return arr
}

// lambdaFn lifts a lambda's body to a top-level C function and reports the
// names it captures, so the caller can decide how to build the closure. A
// local function that calls itself has to be built in two steps, which is why
// this is separate from lambda.
func (g *gen) lambdaFn(e *ast.Lambda, sc *scope) (string, []string) {
	bound := map[string]bool{}
	for _, p := range e.Params {
		ast.BindPatternVars(p, bound)
	}
	free := map[string]bool{}
	ast.FreeVars(e.Body, bound, free)

	// Only names that live in an enclosing scope need capturing; globals and
	// builtins are reachable directly.
	var captured []string
	for name := range free {
		if _, ok := sc.lookup(name); ok {
			captured = append(captured, name)
		}
	}
	sort.Strings(captured)

	cname := fmt.Sprintf("w_lam%d", g.fresh())
	g.decls = append(g.decls, fmt.Sprintf("static Value %s(Value *env, Value *args);", cname))

	inner := newScope(nil)
	for i, name := range captured {
		inner.bind(name, fmt.Sprintf("env[%d]", i))
	}

	lb := &body{g: g}
	lb.open("static Value %s(Value *env, Value *args) {", cname)
	lb.line("(void)env; (void)args;")
	// A lambda whose Thread pattern cannot cover everything answers a Hold, so
	// a value it does not match leaves by the front door rather than stopping
	// the program. See check.Info.Partial.
	partial := g.info.Partial[e]
	var binds []binding
	for i, p := range e.Params {
		cond, bs := g.match(p, fmt.Sprintf("args[%d]", i))
		if cond != "" {
			if partial {
				lb.line("if (!(%s)) return w_stilled();", cond)
			} else {
				// The checker refuses anything else that could miss, so this is
				// only reachable through a soft diagnostic the REPL let past, a
				// line at a time. When it happens it has to say where.
				lb.line("if (!(%s)) w_fail(%s);", cond,
					g.matchFailure(p.Pos(), "this lambda's argument"))
			}
		}
		binds = append(binds, bs...)
	}
	g.emitBound(lb, binds, inner)
	v := g.expr(lb, e.Body, inner)
	if partial {
		v = fmt.Sprintf("w_held(%s)", v)
	}
	lb.line("return %s;", v)
	lb.close("}")
	g.defs = append(g.defs, lb.sb.String())
	return cname, captured
}

// bind compiles one local binding. A binding with parameters becomes a lambda,
// which keeps local functions and anonymous ones on the same path.
func (g *gen) bind(b *body, bind *ast.Bind, sc *scope) {
	// A binding that takes its value apart is the value in a local, then the
	// same match a parameter gets. A pattern that can fail is a soft
	// diagnostic in the checker, so the trap here is the case that got past it.
	if bind.Pat != nil {
		v := g.expr(b, bind.Value, sc)
		name := fmt.Sprintf("l%d", g.fresh())
		b.line("Value %s = %s;", name, v)
		cond, binds := g.match(bind.Pat, name)
		if cond != "" {
			b.line("if (!(%s)) w_fail(%s);", cond, g.matchFailure(bind.Pos(), "this binding"))
		}
		g.emitBound(b, binds, sc)
		return
	}
	if len(bind.Params) > 0 {
		lam := &ast.Lambda{Params: bind.Params, Body: bind.Value, P: bind.Pos()}
		if g.mentions(bind) {
			g.recursiveBind(b, bind, lam, sc)
			return
		}
		v := g.lambda(b, lam, sc)
		name := fmt.Sprintf("l%d", g.fresh())
		b.line("Value %s = %s;", name, v)
		sc.bind(bind.Name, name)
		return
	}
	owned := g.yieldsOwned(bind.Value, sc)
	v := g.expr(b, bind.Value, sc)
	name := fmt.Sprintf("l%d", g.fresh())
	b.line("Value %s = %s;", name, v)
	sc.bind(bind.Name, name)
	// An update that wrote through hands back the very storage it was given, so
	// the name it is bound to holds it on the same terms — which is what makes a
	// chain of named updates cost one copy rather than one per link. The
	// analysis has already refused the clause unless the collection was
	// genuinely handed over here; see movesInto.
	if owned {
		g.owned[name] = true
	}
	g.watch(b, bind.NamePos, bind.Name, name)
	g.firstValue(b, bind.NamePos, bind.Name, name)
	if g.escaping[bind] {
		g.released = append(g.released, name)
	}
}

// mentions reports whether a local function's body refers to itself.
func (g *gen) mentions(bind *ast.Bind) bool {
	bound := map[string]bool{}
	for _, p := range bind.Params {
		ast.BindPatternVars(p, bound)
	}
	if bound[bind.Name] {
		return false // the parameter shadows the name
	}
	free := map[string]bool{}
	ast.FreeVars(bind.Value, bound, free)
	return free[bind.Name]
}

// recursiveBind compiles a local function that calls itself.
//
// The closure has to exist before its own environment can mention it, so it is
// made empty, its name is bound, and the captured values — which now include
// the closure itself — are filled in afterwards. `channel` was the one binder
// whose obvious use did not work: the checker had always allowed a local
// function to recurse, and only the code generator could not say it.
func (g *gen) recursiveBind(b *body, bind *ast.Bind, lam *ast.Lambda, sc *scope) {
	name := fmt.Sprintf("l%d", g.fresh())
	sc.bind(bind.Name, name)

	cname, captured := g.lambdaFn(lam, sc)
	b.line("Value %s = w_closure(%s, %d, NULL, 0);", name, cname, len(lam.Params))
	if len(captured) == 0 {
		return
	}
	arr := g.captureArray(b, captured, sc)
	b.line("w_closure_env(%s, %s, %d);", name, arr, len(captured))
}

// bindGroup compiles a set of local functions that call each other.
//
// It is recursiveBind's trick done once for the whole set rather than once for
// one binding: every closure is made empty and its name bound first, so that by
// the time any environment is filled in, every name the set can mention already
// stands for something. A set of one is not sent here — recursiveBind still
// handles it — so this is only ever reached by a genuinely mutual set, which
// did not compile at all before.
//
// The whole set is emitted where its first member is written, which is what the
// checker inferred it at, so what a member can capture is what was in scope
// there.
func (g *gen) bindGroup(b *body, group []*ast.Bind, sc *scope) {
	names := make([]string, len(group))
	lams := make([]*ast.Lambda, len(group))
	for i, bind := range group {
		names[i] = fmt.Sprintf("l%d", g.fresh())
		lams[i] = &ast.Lambda{Params: bind.Params, Body: bind.Value, P: bind.Pos()}
		sc.bind(bind.Name, names[i])
	}
	captures := make([][]string, len(group))
	for i, lam := range lams {
		var cname string
		cname, captures[i] = g.lambdaFn(lam, sc)
		b.line("Value %s = w_closure(%s, %d, NULL, 0);", names[i], cname, len(lam.Params))
	}
	// Only now, with every local declared, can an environment name the others.
	for i, captured := range captures {
		if len(captured) == 0 {
			continue
		}
		arr := g.captureArray(b, captured, sc)
		b.line("w_closure_env(%s, %s, %d);", names[i], arr, len(captured))
	}
}

// gameLoop compiles `play` and `parley`, which differ from every other builtin
// in one way that is worth a special case: they call back into the program, so
// a turn of theirs allocates and nothing above knows it.
//
// Half of what a turn allocates can be handed back with no analysis of the
// program at all. A turn draws, renders what it drew, and throws it away — so
// the loop marks the arena before calling `draw` and releases after rendering,
// and everything the drawing built goes back. A `draw` that answers part of the
// world rather than a fresh screen is safe for the reason a fused fold over a
// Thread is safe: the world was built before the mark, and a release does not
// reach storage older than the mark it is given.
//
// The one thing that would break it is a global that outlives the region, of
// which a program has two. A `remember` table keeps what it is given for the
// rest of the program, so a `draw` that can reach one is refused. A top-level
// value is a memoised accessor, so the ones the drawing reaches are forced
// before the loop starts, where the storage is outside every region.
//
// What this does *not* reclaim is the other half: whatever the step allocates,
// including the world it answers, which has to survive the turn by definition.
// A game that threads a board through the world and updates it therefore still
// copies the board every turn. See TODO.md.
func (g *gen) gameLoop(b *body, e *ast.App, name string, sc *scope) (string, bool) {
	var cname string
	switch {
	case name == "play" && len(e.Args) == 4:
		cname = "wg_play"
	case name == "parley" && len(e.Args) == 3:
		cname = "wg_parley"
	default:
		return "", false
	}
	// The draw is the argument before the world, in both.
	draw := e.Args[len(e.Args)-2]
	tidy := !g.opts.DisableRegions &&
		g.storesNothingGlobal(draw, sc, map[string]bool{})
	if tidy {
		for _, top := range g.topValuesReached(draw, sc) {
			b.line("(void)%s();", g.cnames[top])
		}
	}
	args := g.args(b, e.Args, sc)
	spirit := "W_SHADOW"
	if tidy {
		spirit = "W_LIGHT"
	}
	return fmt.Sprintf("%s(%s, %s)", cname, strings.Join(args, ", "), spirit), true
}

// ward compiles a pattern match into ordered tests over a temporary.
func (g *gen) ward(b *body, e *ast.Ward, sc *scope) string {
	v, _ := g.wardWith(b, e, sc, nil)
	return v
}

// wardWith emits a ward as a chain of nested if/else. Nesting rather than
// breaking out of a block matters for tail calls: a `continue` in an arm has to
// belong to the enclosing function loop, not to a construct wrapped around the
// match.
//
// When ti is non-nil the arms are in tail position, and the second result says
// whether every one of them jumped rather than producing a value.
// wardWith lays a ward out as an if/else chain: each arm's test opens an `if`
// and the rest of the chain goes in its `else`, which is the shape that costs
// one comparison per arm tried and none per arm skipped.
//
// A guard cannot be part of that test — it reads what the pattern bound, so it
// can only be evaluated once the pattern has matched, and by then the `else`
// holding the rest of the chain is out of reach. So a ward with a guard in it
// is laid out flat instead, with a jump out of the arm that wins. It is kept
// to the wards that need it rather than made the one shape: a ward is the
// match construct and sits in the hot path of most programs, and this way not
// one line of what any existing program compiles to moves.
func (g *gen) wardWith(b *body, e *ast.Ward, sc *scope, ti *tailInfo) (string, bool) {
	for _, arm := range e.Arms {
		if arm.Guard != nil {
			return g.wardGuarded(b, e, sc, ti)
		}
	}
	subject := g.expr(b, e.Subject, sc)
	sv := fmt.Sprintf("s%d", g.fresh())
	b.line("Value %s = %s;", sv, subject)

	res := b.tmp()
	allJumped := true
	depth := 0

	closeAll := func() {
		for ; depth > 0; depth-- {
			b.close("}")
		}
	}

	for _, arm := range e.Arms {
		cond, binds := g.match(arm.Pat, sv)
		inner := newScope(sc)

		if cond == "" {
			// An irrefutable arm ends the chain.
			g.emitBound(b, binds, inner)
			v, jumped := g.exprTail(b, arm.Body, inner, ti)
			if !jumped {
				b.line("%s = %s;", res, v)
				allJumped = false
			}
			closeAll()
			return res, allJumped
		}

		b.open("if (%s) {", cond)
		g.emitBound(b, binds, inner)
		v, jumped := g.exprTail(b, arm.Body, inner, ti)
		if !jumped {
			b.line("%s = %s;", res, v)
			allJumped = false
		}
		b.close("} else {")
		b.indent++
		depth++
	}

	// Exhaustiveness is checked before this point, so reaching here means the
	// compiler is wrong rather than the program.
	b.line("w_fail(\"no ward arm matched\");")
	b.line("%s = w_earth(0);", res)
	closeAll()
	return res, allJumped
}

// wardGuarded is wardWith for a ward at least one of whose arms carries a
// `where`. Every arm is tested at the same level and the arm that wins jumps
// to the end, so an arm whose pattern matched but whose guard declined falls
// through to the next one — which is what a guard means.
func (g *gen) wardGuarded(b *body, e *ast.Ward, sc *scope, ti *tailInfo) (string, bool) {
	subject := g.expr(b, e.Subject, sc)
	sv := fmt.Sprintf("s%d", g.fresh())
	b.line("Value %s = %s;", sv, subject)

	res := b.tmp()
	end := fmt.Sprintf("wend%d", g.fresh())
	allJumped := true
	// Whether the chain can reach its end at all. An arm with no pattern test
	// and no guard always matches, so nothing after it — including the trap —
	// is reachable.
	open := true

	for _, arm := range e.Arms {
		cond, binds := g.match(arm.Pat, sv)
		inner := newScope(sc)

		if cond != "" {
			b.open("if (%s) {", cond)
		} else {
			b.open("{")
		}
		g.emitBound(b, binds, inner)
		if arm.Guard != nil {
			b.open("if ((%s).spirit) {", g.expr(b, arm.Guard, inner))
		}
		v, jumped := g.exprTail(b, arm.Body, inner, ti)
		if !jumped {
			b.line("%s = %s;", res, v)
			allJumped = false
			b.line("goto %s;", end)
		}
		if arm.Guard != nil {
			b.close("}")
		}
		b.close("}")
		if cond == "" && arm.Guard == nil {
			open = false
			break
		}
	}

	if open {
		// Exhaustiveness is checked before this point, and a guarded arm covers
		// nothing — so a ward whose arms are all guarded has an unguarded one
		// at the end and never lands here. Reaching it means the compiler is
		// wrong rather than the program.
		b.line("w_fail(\"no ward arm matched\");")
		b.line("%s = w_earth(0);", res)
	}
	b.line("%s:;", end)
	return res, allJumped
}

// ------------------------------------------------------------------- naming

// sanitize turns a Weave name into a C identifier. Weave identifiers are
// already C-safe, so this only guards against colliding with the runtime.
func sanitize(name string) string {
	var sb strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	return sb.String()
}

// escape renders a Weave string as a C string literal body.
func escape(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			sb.WriteString("\\\"")
		case '\\':
			sb.WriteString("\\\\")
		case '\n':
			sb.WriteString("\\n")
		case '\t':
			sb.WriteString("\\t")
		case '\r':
			sb.WriteString("\\r")
		default:
			if c < 32 || c >= 127 {
				fmt.Fprintf(&sb, "\\%03o", c)
			} else {
				sb.WriteByte(c)
			}
		}
	}
	return sb.String()
}
