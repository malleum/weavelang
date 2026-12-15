package prelude

import (
	"sort"
	"strings"
	"sync"

	"github.com/malleum/weave/internal/token"
)

// Elsewhere is what each built-in is called in the languages people arrive
// from: the word to search for when you know what you want and not what Weave
// calls it. `weave verbs filter` finds `sift` through this, `weave verbs` and
// docs/verbs.md lead each description with it, and the editor's hover shows it.
//
// The names are the everyday ones — Python's first where it has one, since
// that is what most Advent of Code is written in, then whatever another
// language calls it when that is the better-known word. A test holds every
// built-in to having an entry, so a new verb cannot arrive without one.
var Elsewhere = map[string]string{
	// Input
	"Source": "stdin, read all input",

	// Sequences
	"bend":      "map",
	"sift":      "filter",
	"braid":     "fold, reduce",
	"seek":      "find, next(x for x in xs if …)",
	"span":      "inclusive range, range(lo, hi + 1)",
	"under":     "range(n)",
	"copies":    "replicate, [x] * n",
	"flow":      "iterate, an infinite generator",
	"leap":      "iterate n times with cycle detection, state after 1e9 steps",
	"churn":     "while loop with a result, run until halt",
	"settle":    "fixed point, iterate until unchanged",
	"len":       "len, length, size",
	"empty":     "is_empty, not xs",
	"same":      "identity, id, lambda x: x",
	"count":     "count_if, sum(1 for x in xs if …)",
	"sum":       "sum",
	"prod":      "product, math.prod",
	"sums":      "cumulative sum, itertools.accumulate",
	"prods":     "cumulative product, accumulate(xs, mul)",
	"take":      "take, xs[:n]",
	"drop":      "drop, skip, xs[n:]",
	"takewhile": "takewhile",
	"dropwhile": "dropwhile, skip_while",
	"bond":      "zip",
	"meld":      "zipWith, map(f, xs, ys)",
	"thread":    "list(pair)",
	"weld":      "concat, append, xs + ys",
	"turn":      "rotate left, deque.rotate(-n)",
	"wrap":      "cyclic index, xs[i % len(xs)]",
	"wind":      "cyclic set, xs[i % len(xs)] = x",
	"mend":      "set at index, xs[i] = x",
	"tuck":      "insert at index, xs.insert(i, x)",
	"pluck":     "remove at index, del xs[i]",
	"sever":     "split_at, (xs[:n], xs[n:])",
	"strands":   "itertools.groupby, group consecutive runs",
	"plait":     "interleave, round-robin",
	"cull":      "reject, filterfalse",
	"bendr":     "nested map, map over rows",
	"siftr":     "nested filter, filter each row",
	"bondr":     "nested zipWith, zip rows pairwise",
	"sort":      "sorted, sort",
	"sortby":    "sorted(xs, key=…), sortBy",
	"all":       "all",
	"any":       "any",
	"none":      "not any",
	"first":     "head, xs[0]",
	"second":    "xs[1]",
	"last":      "last, xs[-1]",
	"unwind":    "reverse, xs[::-1]",
	"unravel":   "flatten, concat, itertools.chain",
	"uniq":      "unique, dedup keeping order, nub",
	"isuniq":    "all distinct, len(set(xs)) == len(xs)",
	"enum":      "enumerate",
	"scan":      "scan, accumulate without the start",
	"priors":    "scanl, accumulate(xs, f, initial=start)",
	"gentle":    "fold with early exit, try_fold",
	"dupe":      "first repeat, cycle detection",
	"high":      "max",
	"low":       "min",
	"highidx":   "argmax",
	"lowidx":    "argmin",
	"seekidx":   "find_index, index of first match",
	"siftidx":   "indices where, positions of matches",
	"idxs":      "all indices of x",
	"index":     "{x: first index}, position lookup",
	"squeeze":   "coordinate compression",
	"twist":     "update at index, xs[i] = f(xs[i])",
	"top":       "nlargest, heapq.nlargest",
	"bot":       "nsmallest, heapq.nsmallest",
	"maxby":     "max(xs, key=…), maxBy",
	"minby":     "min(xs, key=…), minBy",
	"pairs":     "pairwise, adjacent pairs",
	"couples":   "combinations(xs, 2), every i < j pair",
	"cross":     "product(xs, ys), cartesian product",
	"combos":    "combinations(xs, n)",
	"choices":   "product(*xss), cartesian product of many",
	"perms":     "permutations",
	"heal":      "catMaybes, drop the Nones",
	"spill":     "flatMap, concatMap",
	"chunk":     "chunks, batched",
	"windows":   "sliding window, windows",
	"cleave":    "split_before, split at matches",
	"pivot":     "transpose, zip(*rows)",
	"group":     "groupBy into a dict, defaultdict(list)",
	"idx":       "index, xs.index(x)",
	"bidx":      "binary search",
	"bisect":    "bisect_left, lower_bound",
	"nth":       "xs[i], nth",
	"has":       "x in xs, contains, elem",
	"glean":     "filter_map, mapMaybe",
	"harvest":   "all-or-nothing map, traverse, collect into Result",
	"wheel":     "cycle, itertools.cycle",
	"freq":      "Counter, frequency count",
	"repeat":    "repeat, xs * n",

	// Ranges
	"overlaps":    "ranges overlap",
	"overlapping": "range intersection",
	"within":      "range contains range",
	"spanning":    "range hull, (min lo, max hi)",
	"holding":     "in range, lo <= x <= hi",
	"width":       "range length, hi - lo + 1",
	"mesh":        "merge intervals",

	// Text
	"contains": "substring test, needle in text",
	"mark":     "find, indexOf",
	"marks":    "find all, non-overlapping",
	"allmarks": "find all, overlapping",
	"like":     "regex test, re.search",
	"snare":    "regex match, re.search(…).groups()",
	"snares":   "regex find all, re.findall",
	"earths":   "all integers in text, re.findall(r'-?\\d+')",
	"spans":    "all a-b ranges in text",
	"waters":   "all decimal numbers in text",
	"lines":    "splitlines",
	"words":    "split(), split on whitespace",
	"carve":    "split on any of several characters",
	"fires":    "list(text), chars",
	"spell":    "''.join(chars)",
	"hex":      "bytes(xs).hex(), hexlify",
	"blocks":   "split('\\n\\n'), paragraphs",
	"split":    "split(sep)",
	"join":     "sep.join(pieces)",
	"scour":    "strip, trim",
	"air":      "str, toString, show",
	"peek":     "dbg!, Debug.trace, print and pass through",
	"earth":    "int(text), parseInt",
	"water":    "float(text), parseFloat",
	"fire":     "a one-character string as a char",
	"upper":    "upper",
	"lower":    "lower",
	"padl":     "rjust, padStart",
	"padr":     "ljust, padEnd",
	"starts":   "startswith",
	"ends":     "endswith",
	"cutstart": "removeprefix",
	"cutend":   "removesuffix",
	"replace":  "replace",
	"delve":    "scanf, parse with a template",
	"base":     "format in base b, bin / hex / toString(radix)",
	"unbase":   "int(text, b)",
	"md5":      "hashlib.md5(…).hexdigest()",

	// Absence and failure
	"otherwise": "unwrap_or, fromMaybe, x if x is not None else d",
	"holds":     "is_some, isJust, x is not None",
	"woven":     "is_ok, isRight",
	"rescue":    "unwrap_or on a Result, fromRight",
	"snag":      "the error or a default, fromLeft",

	// Grids
	"pattern":  "grid of characters, [list(l) for l in lines]",
	"weft":     "2D array from rows, padded",
	"warp":     "build a grid, [[f(r, c) for c …] for r …]",
	"spin":     "rotate the grid 90° clockwise",
	"mirror":   "flip left to right, fliplr",
	"cell":     "grid[r][c], safe get",
	"place":    "grid[r][c] = v",
	"cellwise": "map over every cell",
	"knots":    "every coordinate, product(range(h), range(w))",
	"tallies":  "2D prefix sums, summed-area table",
	"tallied":  "rectangle sum query",
	"cells":    "flatten the grid",
	"sited":    "find a value's coordinate",
	"sites":    "find every coordinate holding a value",
	"rows":     "height, len(grid)",
	"cols":     "width, len(grid[0])",
	"shape":    "shape, (height, width)",
	"inb":      "in bounds",
	"nb4":      "values of the 4 neighbours",
	"nb8":      "values of the 8 neighbours",
	"around4":  "coordinates of the 4 neighbours",
	"around8":  "coordinates of the 8 neighbours",
	"row":      "r, y",
	"col":      "c, x",
	"dirs4":    "the 4 directions, [(-1,0), (1,0), (0,-1), (0,1)]",
	"dirs8":    "the 8 directions",
	"mdist":    "Manhattan distance",
	"hexdist":  "hex grid distance, cube distance",
	"hexnear":  "hex grid neighbours, axial coordinates",
	"shift":    "vector add, (r + dr, c + dc)",
	"kscale":   "vector scale, (n * r, n * c)",
	"extent":   "bounding box",
	"turns":    "every rotation and reflection of a shape",
	"cast":     "ray, line of sight",
	"patches":  "every n×n sub-grid",
	"area":     "shoelace formula",
	"enclose":  "interior points, Pick's theorem",

	// Maps
	"web":     "dict, Map",
	"get":     "dict.get, lookup",
	"put":     "d[k] = v, insert",
	"tend":    "d[k] = f(d.get(k, default)), Counter[k] += 1",
	"known":   "k in d, containsKey",
	"forget":  "del d[k], remove",
	"keys":    "sorted(d.keys())",
	"vals":    "values, in key order",
	"items":   "items, entries, in key order",
	"merge":   "{**a, **b}, dict merge",
	"mapvals": "map over values, {k: f(v) for …}",
	"most":    "most_common(1), mode",

	// Sets
	"circle":  "set",
	"member":  "x in s, contains",
	"insert":  "s.add(x)",
	"remove":  "s.discard(x)",
	"members": "sorted(s)",
	"union":   "s | t, union",
	"inter":   "s & t, intersection",
	"diff":    "s - t, difference",
	"covers":  "issuperset",

	// Priority queues and graphs
	"taveren": "priority queue, heapq.heapify",
	"push":    "heappush",
	"pop":     "heappop",
	"skim":    "Dijkstra, distances from a source",
	"reach":   "BFS / flood fill, everything reachable",
	"spread":  "BFS distances over a grid, dist = [[-1]*w for _ in g]",

	// Heartstone
	"hearten":     "BigInt(n), Python's int that never overflows",
	"earthen":     "Number(big) when it fits, i64::try_from",
	"heartstone":  "BigInt(\"123…\"), int(s) for a long s",
	"heartdigits": "[int(c) for c in str(n)]",
	"heartbits":   "bin(n)[2:]",
	"waygate":     "Dijkstra shortest path",
	"foretell":    "A* search",
	"clumps":      "connected components",
	"link":        "union-find, disjoint set",
	"bind":        "union",
	"bound":       "find(a) == find(b), same set",
	"clumped":     "the disjoint sets",
	"unsnarl":     "topological sort",

	// Numbers
	"add":      "a + b",
	"sub":      "a - b",
	"mul":      "a * b",
	"div":      "a // b for whole numbers, a / b for decimals",
	"mod":      "a % b (Python's: never negative for positive b)",
	"gcd":      "gcd",
	"solve":    "Gaussian elimination, integer linear system",
	"lcm":      "lcm",
	"modpow":   "pow(base, exp, m)",
	"mulmod":   "a * b % m without overflow, mulmod",
	"brink":    "binary search on the answer, partition_point, lower_bound with a predicate",
	"minv":     "modular inverse, pow(a, -1, m)",
	"crt":      "Chinese remainder theorem",
	"isprime":  "is_prime",
	"primes":   "prime generator, sieve",
	"factors":  "prime factorisation",
	"divisors": "divisors",
	"inc":      "x + 1",
	"dec":      "x - 1",
	"abs":      "abs",
	"neg":      "-x",
	"min":      "min(a, b)",
	"max":      "max(a, b)",
	"even":     "n % 2 == 0",
	"odd":      "n % 2 == 1",
	"divby":    "n % d == 0",
	"sign":     "sign, signum",
	"sqrt":     "sqrt",
	"cbrt":     "cbrt, x ** (1/3)",
	"sin":      "sin",
	"cos":      "cos",
	"tan":      "tan",
	"log":      "ln, math.log",
	"log2":     "log2",
	"log10":    "log10",
	"ceil":     "ceil",
	"floor":    "floor",
	"round":    "round (halves away from zero)",
	"clamp":    "clamp, max(lo, min(hi, x))",
	"pow":      "a ** b, pow",
	"bor":      "a | b",
	"band":     "a & b",
	"popcount": "popcount, bit_count, bin(n).count('1')",
	"bxor":     "a ^ b",
	"bnot":     "~x",
	"shl":      "x << n",
	"shr":      "x >> n",
	"pi":       "math.pi",
	"e":        "math.e",
	"inf":      "math.inf",
	"nan":      "math.nan",
	"isnan":    "math.isnan",
	"isinf":    "math.isinf",

	// Other languages
	"rask":   "run a rask program",
	"crust":  "run a cRust program",
	"domain": "run a Domain program",

	// Comparison
	"eq":  "a == b",
	"neq": "a != b",
	"lt":  "x < b (as `lt b x`)",
	"lte": "x <= b (as `lte b x`)",
	"gt":  "x > b (as `gt b x`)",
	"gte": "x >= b (as `gte b x`)",

	// Logic
	"and":  "a and b, &&",
	"or":   "a or b, ||",
	"not":  "not a, !",
	"pick": "if / else, a if c else b, c ? a : b",

	// Characters
	"isdigit": "isdigit",
	"isalpha": "isalpha",
	"isspace": "isspace",
	"ord":     "ord, charCodeAt",
	"spark":   "chr, fromCharCode",
	"digit":   "int(c) for a digit, digitToInt",

	// Games
	"play":   "a game loop at a fixed frame rate",
	"parley": "a turn-based game loop",
	"key":    "the key pressed this frame",
	"tick":   "frame counter",
	"beat":   "every n frames, tick % n == 0",
	"down":   "is the key held",
	"loosed": "was the key released",
	"noise":  "deterministic random number, a hash",
	"wide":   "terminal width",
	"tall":   "terminal height",
	"blank":  "a new screen buffer",
	"paint":  "a coloured character",
	"screen": "text as a screen buffer",

	// Constructors
	"Light":   "true",
	"Shadow":  "false",
	"Held":    "Some, Just",
	"Stilled": "None, Nothing, null",
	"Woven":   "Ok, Right",
	"Gentled": "Err, Left",
	"knot":    "a (row, col) point",
	"Plain":   "the default terminal colour",
	"Black":   "black",
	"Red":     "red",
	"Green":   "green",
	"Yellow":  "yellow",
	"Blue":    "blue",
	"Purple":  "magenta",
	"Cyan":    "cyan",
	"White":   "white",
	"Bright":  "the bright variant of a colour",
	"glyph":   "a screen cell: character, colour, background",
	"Up":      "up arrow",
	"Down":    "down arrow",
	"Left":    "left arrow",
	"Right":   "right arrow",
	"Enter":   "return key",
	"Space":   "space bar",
	"Escape":  "escape key",
	"Stroke":  "a character key",
	"sense":   "what a frame knows",
}

// Described is a built-in's description as the reference prints it: what it is
// called elsewhere, then what it does.
func Described(name, doc string) string {
	if aka := Elsewhere[name]; aka != "" {
		return aka + " — " + doc
	}
	return doc
}

// Aliases splits what a built-in is called elsewhere into the names a person
// might type: `fold, reduce` is two, `find, next(x for x in xs if …)` is `find`
// and `next`, `math.prod` is `math.prod` and `prod`. A phrase — `inclusive
// range`, `fixed point` — is not something anyone types as a name, and is left
// to `weave verbs`, which searches the whole description.
func Aliases(aka string) []string {
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		for _, have := range out {
			if have == s {
				return
			}
		}
		out = append(out, s)
	}
	// Split on the commas that are not inside brackets: `range(lo, hi + 1)` is
	// one name with two arguments.
	depth, start := 0, 0
	parts := []string{}
	for i, r := range aka {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, aka[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, aka[start:])
	for _, part := range parts {
		part = strings.TrimSpace(part)
		// The leading name: letters, digits, `_` and `.`.
		end := 0
		for end < len(part) {
			c := part[end]
			if c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
				end++
				continue
			}
			break
		}
		name := strings.Trim(part[:end], ".")
		if name == "" || name[0] >= '0' && name[0] <= '9' {
			continue
		}
		// Either the whole part is the name, or the whole part is a call of
		// it: `range(n)`, not `len(set(xs)) == len(xs)`, which is an
		// expression that happens to start with a name.
		if end != len(part) && !isOneCall(part[end:]) {
			continue
		}
		add(name)
		if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
			add(name[dot+1:])
		}
	}
	return out
}

// isOneCall reports whether s is one bracketed argument list and nothing after.
func isOneCall(s string) bool {
	if s == "" || s[0] != '(' {
		return false
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i == len(s)-1
			}
		}
	}
	return false
}

// AlsoKnown is the rest of what people type: names from other languages that
// `Elsewhere` has no room for, each with the Weave words it should lead to,
// likeliest first. `Elsewhere` is one line a verb, written to be read; this is
// the long tail behind it — `foldl` and `inject` as well as `fold`, `HashMap`
// as well as `dict` — and it is only ever looked up, never shown.
//
// A word may lead to a keyword as well as to a verb: `memoize` is `remember`,
// and that is not a function. A test holds every name on the right to being
// something Weave has, and every name on the left to being something it has
// not.
var AlsoKnown = map[string][]string{
	// Mapping, filtering, folding
	"each": {"bend"}, "forEach": {"bend"}, "for_each": {"bend"}, "fmap": {"bend"},
	"select": {"sift"}, "grep": {"sift"},
	"foldl": {"braid"}, "foldLeft": {"braid"}, "inject": {"braid"}, "aggregate": {"braid"},
	"foldr": {"braid"}, "reduceRight": {"braid"},
	"partition": {"sift", "cull", "group"},
	"flat_map":  {"spill"}, "concat_map": {"spill"}, "mapcat": {"spill"},
	"filterMap": {"glean"}, "find_map": {"glean"}, "compact": {"heal"},
	"every": {"all"}, "some": {"any"},
	"detect": {"seek"}, "first_where": {"seek"},
	"findIndex": {"seekidx"}, "elemIndex": {"idx"},

	"includes": {"has", "contains", "member"}, "include": {"has"},
	"minimum": {"low"}, "maximum": {"high"},
	"min_by": {"minby"}, "max_by": {"maxby"},
	"sort_by": {"sortby"}, "sortOn": {"sortby"}, "sort_by_key": {"sortby"}, "order_by": {"sortby"},
	"group_by": {"group", "strands"}, "groupBy": {"group", "strands"},
	"count_by": {"freq"}, "countBy": {"freq"}, "tally": {"freq"}, "frequencies": {"freq"}, "histogram": {"freq"},
	"dedup": {"uniq"}, "distinct": {"uniq"},
	"reversed": {"unwind"}, "rev": {"unwind"},
	"tail": {"drop"}, "slice": {"take", "drop"},
	"take_while": {"takewhile"}, "drop_while": {"dropwhile"},
	"splitAt": {"sever"}, "chunksOf": {"chunk"}, "chunks_of": {"chunk"}, "each_slice": {"chunk"},
	"window": {"windows"}, "sliding": {"windows"}, "each_cons": {"windows"},
	"zip_with": {"meld"}, "map2": {"meld"},
	"extend": {"weld"}, "push_back": {"weld"}, "snoc": {"weld"},
	"cumsum": {"sums"}, "prefix_sum": {"sums"}, "running_total": {"sums"}, "cumprod": {"prods"},
	"cartesian": {"cross"}, "comb": {"combos"},
	"repeat_n": {"copies"},
	"for":      {"bend"}, "while": {"churn", "flow", "settle"}, "loop": {"churn", "flow"}, "until": {"churn", "settle"},
	"if": {"pick"}, "ternary": {"pick"}, "cond": {"pick"},
	"switch": {"ward"}, "case": {"ward"}, "let": {"weave"},
	"memoize": {"remember"}, "memoise": {"remember"},
	"lru_cache": {"remember"},
	// The halves of a pair have no verb: a hole word names them, or a pattern
	// takes the pair apart. SPEC showed `bend fst` for years.
	"fst": {"former"}, "snd": {"latter"},
	"unwrap": {"otherwise", "else"}, "expect": {"otherwise", "else"}, "getOrElse": {"otherwise", "else"},
	"or_else": {"otherwise", "else"}, "withDefault": {"otherwise", "else"},
	"nil": {"Stilled"}, "undefined": {"Stilled"},

	// Maps and sets
	"HashMap": {"web"}, "BTreeMap": {"web"}, "OrderedDict": {"web"}, "hashmap": {"web"},
	"to_dict": {"web"}, "toMap": {"web"}, "fromList": {"web", "circle"},
	"HashSet": {"circle"}, "BTreeSet": {"circle"}, "frozenset": {"circle"}, "hashset": {"circle"},
	"to_set": {"circle"}, "toSet": {"circle"},
	"has_key": {"known"}, "hasKey": {"known"}, "contains_key": {"known"}, "haskey": {"known"},
	"getOrDefault": {"get"}, "get_or_default": {"get"}, "fetch": {"get"},
	"delete": {"forget", "remove", "pluck"}, "del": {"forget", "pluck"}, "erase": {"forget", "remove"},
	"setdefault": {"tend"}, "update": {"tend", "merge", "twist"}, "adjust": {"tend", "twist"}, "alter": {"tend"},
	"mapValues": {"mapvals"}, "map_values": {"mapvals"}, "transform_values": {"mapvals"},
	"subtract": {"sub", "diff"}, "intersect": {"inter"},
	"issubset": {"covers"}, "subset": {"covers"},

	// Text
	"toUpperCase": {"upper"}, "to_uppercase": {"upper"}, "toUpper": {"upper"}, "uppercase": {"upper"}, "upcase": {"upper"},
	"toLowerCase": {"lower"}, "to_lowercase": {"lower"}, "toLower": {"lower"}, "lowercase": {"lower"}, "downcase": {"lower"},
	"starts_with": {"starts"}, "ends_with": {"ends"}, "hasPrefix": {"starts"}, "hasSuffix": {"ends"},
	"substring": {"take", "drop", "contains"}, "substr": {"take", "drop"},
	"charAt":  {"nth"},
	"splitOn": {"split"}, "split_on": {"split"}, "explode": {"split", "fires"},
	"unwords": {"join"}, "unlines": {"join"}, "implode": {"join", "spell"}, "concat_all": {"join"},
	"readlines": {"lines"}, "getlines": {"lines"}, "input": {"Source"}, "getContents": {"Source"},
	"dbg": {"peek"}, "trace": {"peek"}, "debug": {"peek"}, "println": {"peek"}, "to_string": {"air"}, "to_s": {"air"}, "tostring": {"air"}, "repr": {"air"}, "format": {"air"}, "String": {"air"},
	"to_i": {"earth"}, "to_int": {"earth"}, "atoi": {"earth"}, "parse": {"earth", "delve"}, "Number": {"earth", "water"},
	"to_f": {"water"}, "atof": {"water"},
	"regex": {"snare", "like", "snares"}, "match": {"snare", "like"}, "matches": {"like", "snares"},
	"gsub": {"replace"}, "replaceAll": {"replace"}, "replace_all": {"replace"},
	"zfill": {"padl"}, "pad_left": {"padl"}, "pad_right": {"padr"},
	"bin": {"base"}, "oct": {"base"}, "bitcount": {"popcount"}, "bits_set": {"popcount"},
	"ints":   {"earths"},
	"BigInt": {"hearten", "heartstone"}, "bigint": {"hearten", "heartstone"}, "BigInteger": {"hearten", "heartstone"},
	"big_int": {"hearten"}, "Integer": {"hearten"}, "i128": {"hearten"}, "u128": {"hearten"}, "int128": {"hearten"},

	// Numbers and logic
	"plus": {"add"}, "minus": {"sub"}, "times": {"mul"}, "multiply": {"mul"}, "divide": {"div"},
	"modulo": {"mod"}, "rem": {"mod"}, "remainder": {"mod"}, "divmod": {"div", "mod"},
	"succ": {"inc"}, "increment": {"inc"}, "pred": {"dec"}, "decrement": {"dec"},
	"negate": {"neg"}, "power": {"pow"}, "isqrt": {"sqrt"}, "powmod": {"modpow"}, "pow_mod": {"modpow"},
	"equals": {"eq"}, "equal": {"eq"}, "ne": {"neq"}, "le": {"lte"}, "ge": {"gte"},
	"less": {"lt"}, "greater": {"gt"}, "xor": {"bxor", "neq"},
	"infinity": {"inf"}, "prime_factors": {"factors"}, "factorize": {"factors"}, "factorise": {"factors"},
	"truncate": {"floor"}, "toInt": {"floor", "earth"},

	// Grids, queues and graphs
	"manhattan": {"mdist"}, "neighbors": {"around4", "around8", "nb4", "nb8"},
	"neighbours": {"around4", "around8", "nb4", "nb8"},

	"rot90": {"spin"}, "rotate_cw": {"spin"}, "flip": {"mirror"},
	"in_bounds": {"inb"}, "inBounds": {"inb"},
	"heapq": {"taveren"}, "PriorityQueue": {"taveren"}, "BinaryHeap": {"taveren"},
	"priority_queue": {"taveren"},
	"bfs":            {"spread", "reach", "waygate"}, "dfs": {"reach"}, "flood_fill": {"reach"}, "floodfill": {"reach"},
	"dijkstra": {"skim", "waygate"}, "shortest_path": {"waygate", "skim"},
	"astar": {"foretell"}, "a_star": {"foretell"},
	"connected_components": {"clumps"},
	"toposort":             {"unsnarl"}, "topological_sort": {"unsnarl"}, "topo_sort": {"unsnarl"},
	"union_find": {"link"}, "UnionFind": {"link"}, "dsu": {"link"}, "DisjointSet": {"link"},
}

// keywordDocs says what the keywords `AlsoKnown` leads to are for. A keyword
// has no entry among the built-ins to take a description from.
var keywordDocs = map[string]string{
	"remember": "`remember` in front of a definition memoises it: `remember fib n is …` works each fib n out once",
	"ward":     "`ward x`, then one `pattern : result` to a line, picks the result by the shape of x",
	"weave":    "`weave name is value` binds a local name inside a definition",
	"else":     "`h else d` is the value inside a Hold, or d when it is Stilled",
	"former":   "`former` is the first half of the pair a bracket group is handed — `pairs as (add former latter)` — or take the pair apart: `((a, _) : a)`",
	"latter":   "`latter` is the second half of the pair a bracket group is handed — `pairs as (add former latter)` — or take the pair apart: `((_, b) : b)`",
}

// KnownElsewhere answers which built-ins go by a name in another language:
// `map` is `bend`, `reduce` is `braid`, `range` is `under` and `span`. The
// ones for which it is the first name given come first, since that is the
// closest match — `map` is `bend` before it is `meld`, whose entry mentions
// `map(f, xs, ys)` — and within that they come in the reference's order.
//
// A name Weave itself uses for the same thing is not listed: `sum` is `sum`.
func KnownElsewhere(word string) []string {
	// One letter is a variable — `x` is not a request for a knot's column,
	// whatever the line about `col` says to explain it.
	if len(word) < 2 || isOurs(word) {
		return nil
	}
	// The long tail first where it has the word: it was written out by hand
	// for exactly this word, in the order worth offering.
	if to, ok := AlsoKnown[word]; ok {
		return append([]string(nil), to...)
	}
	// Spelt exactly as it is elsewhere before anything looser — `map` is not
	// `Map` — and whatever the capitals only when nothing is.
	if found := fromElsewhere(word, true); len(found) > 0 {
		return found
	}
	if found := fromElsewhere(word, false); len(found) > 0 {
		return found
	}
	var folded []string
	for alias := range AlsoKnown {
		if strings.EqualFold(alias, word) {
			folded = append(folded, alias)
		}
	}
	if len(folded) > 0 {
		sort.Strings(folded) // a map has no order, and an answer must have one
		return append([]string(nil), AlsoKnown[folded[0]]...)
	}
	return nil
}

// fromElsewhere is the built-ins whose `Elsewhere` line names the word, the
// ones it names first leading.
func fromElsewhere(word string, exact bool) []string {
	aliasOnce.Do(indexAliases)
	found := aliasExact[word]
	if !exact {
		found = aliasFolded[strings.ToLower(word)]
	}
	return append(append([]string(nil), found.first...), found.rest...)
}

// leads is the built-ins one alias leads to: those whose line names it first,
// and then the rest.
type leads struct{ first, rest []string }

var (
	aliasOnce   sync.Once
	aliasExact  map[string]leads // by the alias as it is spelt
	aliasFolded map[string]leads // by the alias in lower case
)

// indexAliases reads every `Elsewhere` line once. The editor asks about every
// alias there is each time it completes, and reading three hundred lines for
// each of three hundred words is the wrong side of instant.
func indexAliases() {
	aliasExact, aliasFolded = map[string]leads{}, map[string]leads{}
	note := func(into map[string]leads, key, name string, leading bool) {
		l := into[key]
		if leading {
			l.first = append(l.first, name)
		} else {
			l.rest = append(l.rest, name)
		}
		into[key] = l
	}
	consider := func(name string) {
		exact, folded := map[string]bool{}, map[string]bool{}
		for i, alias := range Aliases(Elsewhere[name]) {
			if !exact[alias] {
				exact[alias] = true
				note(aliasExact, alias, name, i == 0)
			}
			if low := strings.ToLower(alias); !folded[low] {
				folded[low] = true
				note(aliasFolded, low, name, i == 0)
			}
		}
	}
	for _, e := range AllValues() {
		consider(e.Name)
	}
	for _, c := range AllCtors() {
		consider(c.Name)
	}
}

// isOurs reports whether a word is already Weave's: a built-in, a
// constructor or a keyword. Such a word is never somebody else's name for
// something, whatever another language uses it for.
func isOurs(word string) bool {
	if _, reserved := token.Keywords()[word]; reserved {
		return true
	}
	for _, e := range AllValues() {
		if e.Name == word {
			return true
		}
	}
	for _, c := range AllCtors() {
		if c.Name == word {
			return true
		}
	}
	return false
}

// EveryAlias is every name from another language that leads to a built-in,
// each with the built-ins it leads to, for an editor to offer as you type.
// A name that is also a built-in's own is left out: typing `sum` wants `sum`.
func EveryAlias() map[string][]string {
	own := map[string]bool{}
	for _, e := range AllValues() {
		own[e.Name] = true
	}
	for _, c := range AllCtors() {
		own[c.Name] = true
	}
	out := map[string][]string{}
	seen := map[string]bool{}
	note := func(name string) {
		for _, alias := range Aliases(Elsewhere[name]) {
			// One letter is a variable in somebody's example, and a dotted
			// name is not one word to type; its last part is listed on its own.
			if own[alias] || seen[alias] || len(alias) < 2 || strings.Contains(alias, ".") {
				continue
			}
			seen[alias] = true
			if verbs := KnownElsewhere(alias); len(verbs) > 0 {
				out[alias] = verbs
			}
		}
	}
	for _, e := range AllValues() {
		note(e.Name)
	}
	for _, c := range AllCtors() {
		note(c.Name)
	}
	for alias := range AlsoKnown {
		if verbs := KnownElsewhere(alias); len(verbs) > 0 {
			out[alias] = verbs
		}
	}
	return out
}

// ElsewhereHint is the sentence for a name that is not Weave's but is some
// other language's word for something Weave has: what to write instead, and
// what that does. Empty when the name is nobody's.
//
// It is the answer to the commonest thing a person new to the vocabulary
// types: `map`, when the verb is `bend`.
func ElsewhereHint(word string) string {
	verbs := KnownElsewhere(word)
	if len(verbs) == 0 {
		return ""
	}
	doc := ""
	for _, e := range AllValues() {
		if e.Name == verbs[0] {
			doc = e.Doc
		}
	}
	for _, c := range AllCtors() {
		if c.Name == verbs[0] {
			doc = c.Doc
		}
	}
	if kw := keywordDocs[verbs[0]]; kw != "" {
		doc = kw
	}
	hint := "Weave's `" + word + "` is `" + verbs[0] + "`"
	if doc != "" {
		hint += " — " + doc
	}
	if len(verbs) > 1 {
		others := verbs[1:]
		if len(others) > 3 {
			others = others[:3]
		}
		hint += "; see also `" + strings.Join(others, "`, `") + "`"
	}
	return hint
}

// KeywordDoc is the line about a keyword that another language's name leads
// to; empty for anything else.
func KeywordDoc(name string) string { return keywordDocs[name] }
