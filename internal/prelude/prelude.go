// Package prelude holds Weave's built-in vocabulary as data: the type of every
// standard verb, every data constructor, and which constructors belong to which
// type. Signatures are written in Weave's own `::` notation so that this file
// stays readable next to the spec, and the checker parses them at start-up.
//
// Two conventions run through the table:
//
//   - Collection verbs are data-last, so partial application composes with the
//     pipeline: `sift even` is a function awaiting its Thread.
//   - Grid verbs take the Pattern first (`at g k`), because grid code reads
//     better that way and a Pattern is rarely the thing being piped.
package prelude

// Entry is one built-in name, its type, and any Talent constraints.
type Entry struct {
	Name string
	// Sig is the type in `::` notation.
	Sig string
	// Where lists Talent constraints, e.g. "Ord a" or "Eq k, Show v".
	Where string
	// Doc is a one-line description, used by diagnostics and by the reference
	// `weave verbs` prints.
	Doc string
	// Group is the heading this verb appears under in that reference. It lives
	// on the entry rather than in a table of its own so that adding a verb
	// without filing it somewhere is impossible.
	Group string
}

// Values are the built-in functions and constants.
var Values = []Entry{
	// Input
	{"Source", "Air", "", "the whole of standard input, read once, as text; `Source | lines` is the usual start", "Input"},

	// Sequences
	{"bend", "(a -> b) -> Thread a -> Thread b", "", "bend f xs: f applied to every element, in order. `[1 2 3] | bend inc` is `[2 3 4]`", "Sequences"},
	{"sift", "(a -> Spirit) -> Thread a -> Thread a", "", "sift test xs: the elements test answers Light to, in order. `sift even [1 2 3 4]` is `[2 4]`", "Sequences"},
	{"braid", "(b -> a -> b) -> b -> Thread a -> b", "", "braid f start xs: a fold from the left, f acc x for each element, beginning from start. `braid add 0 [1 2 3]` is 6", "Sequences"},
	{"seek", "(a -> Spirit) -> Thread a -> Hold a", "", "seek test xs: the first element test answers Light to, as a Hold; Stilled if none does", "Sequences"},
	{"span", "Earth -> Earth -> Thread Earth", "", "span lo hi: the whole numbers lo to hi, both included; empty when lo > hi. `span 3 6` is `[3 4 5 6]`", "Sequences"},
	{"under", "Earth -> Thread Earth", "", "under n: the whole numbers 0 to n-1, the positions of n things; empty when n ≤ 0", "Sequences"},
	{"copies", "Earth -> a -> Thread a", "", "copies n x: a Thread of n copies of x. `repeat` lays a Thread or text end to end instead", "Sequences"},
	{"flow", "(a -> a) -> a -> Thread a", "", "flow f seed: the endless Thread seed, f seed, f (f seed), …; end the chain with take, nth, seek or another verb that stops", "Sequences"},
	{"settle", "(a -> a) -> a -> a", "Eq a", "settle f x: f applied over and over until a round changes nothing, and that value", "Sequences"},
	{"leap", "Earth -> (a -> a) -> a -> a", "Eq a", "leap n f x: f applied n times to x, for any n — the states are remembered and the first repeat makes the rest a cycle. `leap 1_000_000_000 spin g`", "Sequences"},
	{"churn", "(a -> Weaving a b) -> a -> b", "", "churn step x: step applied over and over — it answers Woven next to go on, Gentled answer to stop — and that answer. The shape of an interpreter", "Sequences"},
	{"len", "a -> Earth", "Bulk a", "len xs: how many elements, for a Thread, text (in characters), Web, Circle, Pattern or Taveren", "Sequences"},
	{"empty", "a -> Spirit", "Bulk a", "empty xs: Light when there is nothing in it — a Thread, text, Web, Circle, Pattern or Taveren", "Sequences"},
	{"same", "a -> a", "", "same x: x, unchanged; the function to hand a verb when nothing should change, as in `strands same xs`", "Sequences"},
	{"count", "(a -> Spirit) -> Thread a -> Earth", "", "count test xs: how many elements test answers Light to", "Sequences"},
	{"sum", "Thread a -> a", "Reckon a", "sum xs: every element added up; 0 for an empty Thread", "Sequences"},
	{"prod", "Thread a -> a", "Reckon a", "prod xs: every element multiplied together; 1 for an empty Thread", "Sequences"},
	{"sums", "Thread a -> Thread a", "Reckon a", "sums xs: the running totals. `sums [1 2 3]` is `[1 3 6]`", "Sequences"},
	{"prods", "Thread a -> Thread a", "Reckon a", "prods xs: the running products. `prods [1 2 3]` is `[1 2 6]`", "Sequences"},
	{"take", "Earth -> a -> a", "Ply a", "take n xs: the first n elements, or the first n characters of text; all of them when there are fewer", "Sequences"},
	{"drop", "Earth -> a -> a", "Ply a", "drop n xs: all but the first n elements, or characters of text", "Sequences"},
	{"takewhile", "(a -> Spirit) -> Thread a -> Thread a", "", "takewhile test xs: the elements up to the first one test answers Shadow to", "Sequences"},
	{"dropwhile", "(a -> Spirit) -> Thread a -> Thread a", "", "dropwhile test xs: everything from the first element test answers Shadow to onwards", "Sequences"},
	{"bond", "c -> d -> Thread (a, b)", "Strand c a, Strand d b", "bond xs ys: the elements paired in order, stopping with the shorter; text is read as its characters. `bond [1 2] \"ab\"` is `[(1, a) (2, b)]`", "Sequences"},
	{"meld", "(a -> b -> c) -> Thread a -> Thread b -> Thread c", "", "meld f xs ys: f x y for each pair of elements in order, stopping with the shorter", "Sequences"},
	{"thread", "(a, a) -> Thread a", "", "thread pair: the two halves of a Twine as a two-element Thread", "Sequences"},
	{"weld", "a -> a -> a", "Ply a", "weld ys xs: xs with ys on the end — note the order, so that `xs | weld ys` reads as it runs; a Thread or text", "Sequences"},
	{"turn", "Earth -> a -> a", "Ply a", "turn n xs: the elements rotated left n places, the front ones going to the back; negative n turns right", "Sequences"},
	{"wrap", "Earth -> Thread a -> Hold a", "", "wrap i xs: the element at position i counted round the ring, so -1 is the last; Stilled only for an empty Thread", "Sequences"},
	{"wind", "Earth -> a -> Thread a -> Thread a", "", "wind i x xs: xs with the element at position i, counted round the ring, replaced by x", "Sequences"},
	{"mend", "Earth -> a -> Thread a -> Thread a", "", "mend i x xs: xs with position i replaced by x; unchanged when there is no position i. With a field name for i, the same for that field of a declared type", "Sequences"},
	{"tuck", "Earth -> a -> Thread a -> Thread a", "", "tuck i x xs: xs with x inserted at position i (len xs puts it on the end); unchanged past that", "Sequences"},
	{"pluck", "Earth -> Thread a -> Thread a", "", "pluck i xs: xs without the element at position i; unchanged when there is none", "Sequences"},
	{"sever", "Earth -> a -> (a, a)", "Ply a", "sever n xs: (take n xs, drop n xs), for a Thread or text", "Sequences"},
	{"strands", "(a -> b) -> Thread a -> Thread (Thread a)", "Eq b", "strands key xs: adjacent elements with the same key gathered into runs. `strands same [1 1 2 1]` is `[[1 1] [2] [1]]`", "Sequences"},
	{"plait", "Thread a -> Thread a -> Thread a", "", "plait xs ys: one element from each in turn, stopping with the shorter", "Sequences"},
	{"cull", "(a -> Spirit) -> Thread a -> Thread a", "", "cull test xs: the elements test answers Shadow to — sift the other way round", "Sequences"},
	{"bendr", "(a -> b) -> Thread (Thread a) -> Thread (Thread b)", "", "bendr f xss: f applied to every element of every inner Thread", "Sequences"},
	{"siftr", "(a -> Spirit) -> Thread (Thread a) -> Thread (Thread a)", "", "siftr test xss: each inner Thread filtered by test", "Sequences"},
	{"bondr", "(a -> b -> c) -> Thread (Thread a) -> Thread (Thread b) -> Thread (Thread c)", "", "bondr f xss yss: meld f over each pair of inner Threads", "Sequences"},
	{"sort", "Thread a -> Thread a", "Ord a", "sort xs: the elements in ascending order", "Sequences"},
	{"sortby", "(a -> b) -> Thread a -> Thread a", "Ord b", "sortby key xs: the elements in ascending order of key x; equal keys keep their order", "Sequences"},
	{"all", "(a -> Spirit) -> Thread a -> Spirit", "", "all test xs: Light when test answers Light for every element; Light for an empty Thread", "Sequences"},
	{"any", "(a -> Spirit) -> Thread a -> Spirit", "", "any test xs: Light when test answers Light for at least one element; stops at the first", "Sequences"},
	{"none", "(a -> Spirit) -> Thread a -> Spirit", "", "none test xs: Light when test answers Light for no element", "Sequences"},
	{"first", "c -> Hold e", "Strand c e", "first xs: the first element, or the first character of text, as a Hold; Stilled when empty", "Sequences"},
	{"second", "Thread a -> Hold a", "", "second xs: the second element, as a Hold; Stilled when there is none", "Sequences"},
	{"last", "c -> Hold e", "Strand c e", "last xs: the last element, or the last character of text, as a Hold; Stilled when empty", "Sequences"},
	{"unwind", "a -> a", "Ply a", "unwind xs: the elements, or the characters of text, in reverse order", "Sequences"},
	{"unravel", "Thread (Thread a) -> Thread a", "", "unravel xss: a Thread of Threads flattened one level into one Thread", "Sequences"},
	{"uniq", "Thread a -> Thread a", "Eq a", "uniq xs: each distinct value once, in the order it first appears", "Sequences"},
	{"isuniq", "Thread a -> Spirit", "Eq a", "isuniq xs: Light when no value occurs twice", "Sequences"},
	{"enum", "c -> Thread (Earth, a)", "Strand c a", "enum xs: each element paired with its position, from 0; text is read as its characters. `enum \"ab\"` is `[(0, a) (1, b)]`", "Sequences"},
	{"scan", "(b -> a -> b) -> b -> Thread a -> Thread b", "", "scan f start xs: braid that keeps every running value, one for each element", "Sequences"},
	{"priors", "(b -> a -> b) -> b -> Thread a -> Thread b", "", "priors f start xs: scan with start kept on the front, so one longer than xs; a prefix sum is `priors add 0 xs`", "Sequences"},
	{"gentle", "(b -> a -> Weaving b c) -> b -> Thread a -> Weaving b c", "", "gentle f start xs: a fold that can stop early — f answers Woven acc to go on or Gentled result to stop — answered as a Weaving", "Sequences"},
	{"dupe", "Thread a -> Hold (Earth, Earth, a)", "Eq a", "dupe xs: the first value seen a second time, as Held (position now, position before, value); for cycle finding", "Sequences"},
	{"high", "Thread a -> Hold a", "Ord a", "high xs: the largest element, as a Hold; Stilled when empty", "Sequences"},
	{"low", "Thread a -> Hold a", "Ord a", "low xs: the smallest element, as a Hold; Stilled when empty", "Sequences"},
	{"highidx", "Thread a -> Hold Earth", "Ord a", "highidx xs: the position of the largest element (the first, if tied), as a Hold", "Sequences"},
	{"lowidx", "Thread a -> Hold Earth", "Ord a", "lowidx xs: the position of the smallest element (the first, if tied), as a Hold", "Sequences"},
	{"seekidx", "(a -> Spirit) -> Thread a -> Hold Earth", "", "seekidx test xs: the position of the first element test answers Light to, as a Hold", "Sequences"},
	{"siftidx", "(a -> Spirit) -> Thread a -> Thread Earth", "", "siftidx test xs: the positions of every element test answers Light to", "Sequences"},
	{"idxs", "a -> Thread a -> Thread Earth", "Eq a", "idxs x xs: every position x occurs at", "Sequences"},
	{"index", "c -> Web a Earth", "Strand c a, Eq a", "index xs: a Web from each value to the position it first occurs at; text is read as its characters", "Sequences"},
	{"squeeze", "Thread Earth -> Thread Earth", "", "squeeze xs: the sorted distinct values, with one stand-in value (one more than the value before it) for each gap between neighbours. `squeeze [10 20 30]` is `[10 11 20 21 30]`", "Sequences"},
	{"twist", "Earth -> (a -> a) -> Thread a -> Thread a", "", "twist i f xs: xs with the element at position i put through f; unchanged when there is none. With a field name for i, the same for that field", "Sequences"},

	// Ranges. A Twine is the range, inclusive at both ends, which is how every
	// input that has one writes it.
	{"overlaps", "(a, a) -> (a, a) -> Spirit", "Ord a", "overlaps a b: Light when two inclusive ranges (lo, hi) share at least one value", "Ranges"},
	{"overlapping", "(a, a) -> (a, a) -> Hold (a, a)", "Ord a", "overlapping a b: the range two inclusive ranges share, as a Hold; Stilled when they do not meet", "Ranges"},
	{"within", "(a, a) -> (a, a) -> Spirit", "Ord a", "within outer inner: Light when the range outer holds all of the range inner", "Ranges"},
	{"spanning", "(a, a) -> (a, a) -> (a, a)", "Ord a", "spanning a b: the smallest range holding both, gap between them included. `spanning (1, 3) (6, 8)` is `(1, 8)`", "Ranges"},
	{"holding", "(a, a) -> a -> Spirit", "Ord a", "holding r x: Light when x lies inside the inclusive range r", "Ranges"},
	{"width", "(Earth, Earth) -> Earth", "", "width r: how many whole numbers the inclusive range (lo, hi) holds", "Ranges"},
	{"mesh", "Thread (Earth, Earth) -> Thread (Earth, Earth)", "", "mesh rs: ranges merged where they overlap or touch, in ascending order", "Ranges"},
	{"top", "Earth -> Thread a -> Thread a", "Ord a", "top n xs: the n largest elements, largest first", "Sequences"},
	{"bot", "Earth -> Thread a -> Thread a", "Ord a", "bot n xs: the n smallest elements, smallest first", "Sequences"},
	{"maxby", "(a -> b) -> Thread a -> Hold a", "Ord b", "maxby key xs: the element whose key is largest, as a Hold", "Sequences"},
	{"minby", "(a -> b) -> Thread a -> Hold a", "Ord b", "minby key xs: the element whose key is smallest, as a Hold", "Sequences"},
	{"pairs", "Thread a -> Thread (a, a)", "", "pairs xs: each element with the next one. `pairs [1 2 3]` is `[(1, 2) (2, 3)]`; `couples` pairs every two", "Sequences"},
	{"couples", "Thread a -> Thread (a, a)", "", "couples xs: every pair of two elements in order, each pair once — the i < j loop", "Sequences"},
	{"cross", "Thread a -> Thread b -> Thread (a, b)", "", "cross xs ys: every (x, y), x varying slowest", "Sequences"},
	{"combos", "Earth -> Thread a -> Thread (Thread a)", "", "combos n xs: every way to choose n elements, keeping their order", "Sequences"},
	{"choices", "Thread (Thread a) -> Thread (Thread a)", "", "choices xss: every way to take one element from each Thread, the first varying slowest. `choices [[1 2] [3]]` is `[[1 3] [2 3]]`", "Sequences"},
	{"perms", "Thread a -> Thread (Thread a)", "", "perms xs: every ordering of the elements, in the order itertools.permutations gives them. `perms [1 2 3]` starts `[1 2 3] [1 3 2] [2 1 3]`", "Sequences"},
	{"heal", "Thread (Hold a) -> Thread a", "", "heal hs: the Held values of a Thread of Holds, unwrapped, with the Stilled ones dropped", "Sequences"},
	{"spill", "(a -> Thread b) -> Thread a -> Thread b", "", "spill f xs: f applied to every element, each answering a Thread, all joined into one", "Sequences"},
	{"chunk", "Earth -> Thread a -> Thread (Thread a)", "", "chunk n xs: consecutive runs of n elements; the last may be shorter", "Sequences"},
	{"windows", "Earth -> Thread a -> Thread (Thread a)", "", "windows n xs: every run of n consecutive elements, overlapping. `windows 2 [1 2 3]` is `[[1 2] [2 3]]`", "Sequences"},
	{"cleave", "(a -> Spirit) -> Thread a -> Thread (Thread a)", "", "cleave test xs: xs cut into runs, a new run starting at each element test answers Light to", "Sequences"},
	{"pivot", "Thread (Thread a) -> Thread (Thread a)", "", "pivot xss: rows and columns swapped; a short row just leaves its column shorter", "Sequences"},
	{"group", "(a -> b) -> Thread a -> Web b (Thread a)", "Eq b", "group key xs: a Web from each key to the elements that have it, in order", "Sequences"},
	{"idx", "a -> Thread a -> Hold Earth", "Eq a", "idx x xs: the position x first occurs at, as a Hold", "Sequences"},
	{"bidx", "a -> Thread a -> Hold Earth", "Ord a", "bidx x xs: where x is in a sorted Thread, found by halving, as a Hold", "Sequences"},
	{"bisect", "a -> Thread a -> Earth", "Ord a", "bisect x xs: how many elements of a sorted Thread come before x — the place x would be inserted", "Sequences"},
	{"nth", "Earth -> c -> Hold e", "Strand c e", "nth i xs: the element at position i, counting from 0, or the i-th character of text, as a Hold", "Sequences"},
	{"has", "a -> Thread a -> Spirit", "Eq a", "has x xs: Light when xs contains x", "Sequences"},
	{"glean", "(a -> Hold b) -> Thread a -> Thread b", "", "glean f xs: f applied to every element, keeping only the values that came back Held", "Sequences"},
	{"harvest", "(a -> Hold b) -> Thread a -> Weaving (Thread b) a", "", "harvest f xs: glean, all or nothing — Woven with every value, or Gentled with the first element f answered Stilled to", "Sequences"},
	{"wheel", "Thread a -> Thread a", "", "wheel xs: xs over and over, endlessly; end the chain with something that stops", "Sequences"},
	{"freq", "c -> Web a Earth", "Strand c a, Eq a", "freq xs: a Web from each value to how many times it occurs; text is read as its characters", "Sequences"},
	{"most", "Web a Earth -> Hold a", "", "most counts: the key with the highest count in a Web of counts (what `freq` makes), as a Hold", "Maps"},
	{"contains", "Air -> Air -> Spirit", "", "contains needle text: Light when needle appears in text", "Text"},
	{"mark", "Air -> Air -> Hold Earth", "", "mark needle text: where needle first begins, in characters, as a Hold", "Text"},
	{"marks", "Air -> Air -> Thread Earth", "", "marks needle text: every place needle begins, each after the last one ends, so `len` counts how many times", "Text"},
	{"allmarks", "Air -> Air -> Thread Earth", "", "allmarks needle text: every place needle begins, overlapping ones included", "Text"},

	// The three regex verbs. Their declared type is what the reference shows and
	// what a partial application starts from; the *result* of a `snare` is
	// worked out per call from the pattern, which has to be written out as a
	// literal so that the groups can be counted. See check's regexResult.
	{"like", "Air -> Air -> Spirit", "", "like pattern text: Light when the regular expression matches anywhere; write the pattern as a literal so the compiler can check it", "Text"},
	{"snare", "Air -> Air -> Hold Air", "", "snare pattern text: the first match of a regular expression, as a Hold — the text matched, or with two or more capture groups a Twine of them", "Text"},
	{"snares", "Air -> Air -> Thread Air", "", "snares pattern text: every match of a regular expression, each shaped the way `snare` shapes one", "Text"},
	{"earths", "Air -> Thread Earth", "", "earths text: every whole number written in the text, minus signs included. `earths \"x=3, y=-2\"` is `[3 -2]`; use `spans` for `11-22`", "Text"},
	{"spans", "Air -> Thread (Earth, Earth)", "", "spans text: every range written a-b in the text, as (a, b) pairs", "Text"},
	{"waters", "Air -> Thread Water", "", "waters text: every decimal number written in the text", "Text"},

	// Text
	{"lines", "Air -> Thread Air", "", "lines text: the text split into lines", "Text"},
	{"words", "Air -> Thread Air", "", "words text: the text split on runs of whitespace", "Text"},
	{"carve", "Air -> Air -> Thread Air", "", "carve seps text: the pieces between any of the characters in seps, empty pieces dropped", "Text"},
	{"fires", "Air -> Thread Fire", "", "fires text: the characters of the text, as a Thread of Fire", "Text"},
	{"spell", "Thread Fire -> Air", "", "spell cs: a Thread of Fire back into text — the other half of `fires`", "Text"},
	{"hex", "Thread Earth -> Air", "", "hex bytes: each element as two lower-case hex digits, the way a hash is written. `hex [64 7 255]` is `4007ff`", "Text"},
	{"blocks", "Air -> Thread Air", "", "blocks text: the text split on blank lines, the paragraphs of an input", "Text"},
	{"split", "Air -> Air -> Thread Air", "", "split sep text: the text split at every sep; `split \"\" text` gives one piece per character", "Text"},
	{"join", "Air -> Thread Air -> Air", "", "join sep pieces: the pieces of text joined with sep between them", "Text"},
	{"scour", "Air -> Air", "", "scour text: the text with whitespace trimmed from both ends", "Text"},
	{"air", "a -> Air", "Show a", "air x: any value as text, the way it prints", "Text"},
	{"peek", "a -> a", "Show a", "peek x: x, unchanged, after printing it to standard error — for looking inside a running loop. Two peeks in parts of an expression that do not depend on each other may print in either order", "Text"},
	{"earth", "Air -> Hold Earth", "", "earth text: the whole number the text spells, as a Hold; Stilled when it spells none", "Text"},
	{"water", "Air -> Hold Water", "", "water text: the decimal number the text spells, as a Hold", "Text"},
	{"fire", "Air -> Hold Fire", "", "fire text: the one character of a one-character text, as a Hold", "Text"},
	{"upper", "Air -> Air", "", "upper text: the text in upper case", "Text"},
	{"lower", "Air -> Air", "", "lower text: the text in lower case", "Text"},
	{"padl", "Earth -> Fire -> Air -> Air", "", "padl width fill text: the text with fill added on the left up to width characters", "Text"},
	{"padr", "Earth -> Fire -> Air -> Air", "", "padr width fill text: the text with fill added on the right up to width characters", "Text"},
	{"starts", "Air -> Air -> Spirit", "", "starts prefix text: Light when text begins with prefix", "Text"},
	{"ends", "Air -> Air -> Spirit", "", "ends suffix text: Light when text ends with suffix", "Text"},
	{"cutstart", "Air -> Air -> Air", "", "cutstart prefix text: text without prefix at the front, if it is there", "Text"},
	{"cutend", "Air -> Air -> Air", "", "cutend suffix text: text without suffix at the end, if it is there", "Text"},
	{"replace", "Air -> Air -> Air -> Air", "", "replace old new text: text with every old replaced by new", "Text"},
	{"delve", "Air -> Air -> Hold (Thread Air)", "", "delve shape text: the runs of text where shape has `{}`, as a Hold of a Thread, when everything else matches exactly; Stilled when it does not", "Text"},
	{"repeat", "Earth -> a -> a", "Ply a", "repeat n xs: a Thread or text laid end to end n times. `repeat 3 \"ab\"` is `ababab`", "Sequences"},
	{"base", "Earth -> Earth -> Air", "", "base b n: n written in base b, from 2 to 36. `base 2 5` is `101`", "Text"},
	{"unbase", "Earth -> Air -> Hold Earth", "", "unbase b text: the number text spells in base b, as a Hold", "Text"},
	{"md5", "Air -> Air", "", "md5 text: the MD5 hash of the text's bytes, as 32 lower-case hex digits", "Text"},

	// Absence and failure
	{"otherwise", "a -> Hold a -> a", "", "otherwise d h: the value inside a Hold, or d when it is Stilled, worked out only then. `h else d` is the same thing", "Absence and failure"},
	{"holds", "Hold a -> Spirit", "", "holds h: Light when a Hold has a value", "Absence and failure"},
	{"woven", "Weaving a e -> Spirit", "", "woven w: Light when a Weaving came back Woven rather than Gentled", "Absence and failure"},
	{"rescue", "a -> Weaving a e -> a", "", "rescue d w: the value a Weaving was Woven with, or d when it was Gentled", "Absence and failure"},
	{"snag", "e -> Weaving a e -> e", "", "snag d w: the value a Weaving was Gentled with, or d when it was Woven. `w failing d` is the same thing", "Absence and failure"},

	// Grids
	{"pattern", "Air -> Pattern Fire", "", "pattern text: a grid of characters, one row per line; `Source | pattern` reads a puzzle's grid", "Grids"},
	{"weft", "a -> Thread (Thread a) -> Pattern a", "", "weft fill rows: a grid from a Thread of rows, short rows padded with fill", "Grids"},
	{"warp", "(Knot -> a) -> Earth -> Earth -> Pattern a", "", "warp f rows cols: a rows × cols grid whose cell at each knot k is f k", "Grids"},
	{"spin", "Pattern a -> Pattern a", "", "spin g: the grid turned a quarter clockwise", "Grids"},
	{"mirror", "Pattern a -> Pattern a", "", "mirror g: the grid flipped left to right", "Grids"},
	{"cell", "Pattern a -> Knot -> Hold a", "", "cell g k: the value at knot k, as a Hold; Stilled off the edge. The grid comes first", "Grids"},
	{"place", "Pattern a -> Knot -> a -> Pattern a", "", "place g k v: the grid with the cell at k set to v; unchanged off the edge", "Grids"},
	{"cellwise", "(a -> b) -> Pattern a -> Pattern b", "", "cellwise f g: f applied to every cell, the shape kept", "Grids"},
	{"knots", "Pattern a -> Thread Knot", "", "knots g: every coordinate of the grid, in reading order", "Grids"},
	{"tallies", "Pattern a -> Pattern a", "Reckon a", "tallies g: a summed-area table — each cell the total of the box from the top-left corner to it", "Grids"},
	{"tallied", "Pattern a -> Knot -> Knot -> a", "Reckon a", "tallied t a b: the total over the inclusive box from knot a to knot b, read from a `tallies` grid in constant time", "Grids"},
	{"cells", "Pattern a -> Thread a", "", "cells g: every value, in reading order (row by row)", "Grids"},
	{"sited", "Pattern a -> a -> Hold Knot", "Eq a", "sited g v: the first knot holding v, in reading order, as a Hold", "Grids"},
	{"sites", "Pattern a -> a -> Thread Knot", "Eq a", "sites g v: every knot holding v, in reading order", "Grids"},
	{"rows", "Pattern a -> Earth", "", "rows g: how many rows the grid has", "Grids"},
	{"cols", "Pattern a -> Earth", "", "cols g: how many columns the grid has", "Grids"},
	{"shape", "Pattern a -> (Earth, Earth)", "", "shape g: (rows, cols)", "Grids"},
	{"inb", "Pattern a -> Knot -> Spirit", "", "inb g k: Light when knot k is inside the grid", "Grids"},
	{"nb4", "Pattern a -> Knot -> Thread a", "", "nb4 g k: the values of the up to four orthogonal neighbours of k inside the grid", "Grids"},
	{"nb8", "Pattern a -> Knot -> Thread a", "", "nb8 g k: the values of the up to eight surrounding neighbours of k inside the grid", "Grids"},
	{"around4", "Pattern a -> Knot -> Thread Knot", "", "around4 g k: the knots of the up to four orthogonal neighbours of k inside the grid", "Grids"},
	{"around8", "Pattern a -> Knot -> Thread Knot", "", "around8 g k: the knots of the up to eight surrounding neighbours of k inside the grid", "Grids"},
	{"row", "Knot -> Earth", "", "row k: the row of a knot", "Grids"},
	{"col", "Knot -> Earth", "", "col k: the column of a knot", "Grids"},
	{"dirs4", "Thread Knot", "", "dirs4: the four unit steps as knots, in the order up, down, left, right", "Grids"},
	{"dirs8", "Thread Knot", "", "dirs8: the eight unit steps as knots", "Grids"},
	{"mdist", "Knot -> Knot -> Earth", "", "mdist a b: the Manhattan distance between two knots", "Grids"},
	{"hexdist", "Knot -> Knot -> Earth", "", "hexdist a b: how many steps apart two cells of a hex grid are, in axial coordinates (see `hexnear`)", "Grids"},
	{"hexnear", "Knot -> Thread Knot", "", "hexnear k: the six neighbours of a hex cell in axial coordinates — the steps (-1,0) (1,0) (0,-1) (0,1) (-1,1) (1,-1)", "Grids"},
	{"shift", "Knot -> Knot -> Knot", "", "shift d k: knot k moved by the step d (the two added as vectors)", "Grids"},
	{"kscale", "Earth -> Knot -> Knot", "", "kscale n k: both parts of a knot multiplied by n, a direction turned into a distance", "Grids"},
	{"extent", "Thread Knot -> Hold (Knot, Knot)", "", "extent ks: the bounding box of some knots, as a Hold of (top-left, bottom-right)", "Grids"},
	{"turns", "Thread Knot -> Thread (Thread Knot)", "", "turns ks: every distinct orientation of a sparse shape — rotations and mirror images — each anchored at `knot 0 0`", "Grids"},
	{"spread", "(a -> a -> Spirit) -> Pattern a -> Knot -> Pattern Earth", "", "spread walk g start: a grid of how many orthogonal steps each cell is from start, -1 where it cannot be reached, so `gte 0` keeps the cells reached; a step from one cell to the next is allowed when walk gives Light for their two values. Breadth first on the grid itself, much faster than `reach` over knots", "Grids"},
	{"cast", "Pattern a -> Knot -> Knot -> Thread Knot", "", "cast g k d: the knots along a ray from k in direction d, not counting k, up to the edge", "Grids"},
	{"patches", "Earth -> Pattern a -> Pattern (Pattern a)", "", "patches n g: every n × n square of the grid, in reading order", "Grids"},
	{"area", "Thread Knot -> Earth", "", "area loop: the area inside a closed loop of corner knots, by the shoelace formula", "Grids"},
	{"enclose", "Thread Knot -> Earth", "", "enclose loop: how many whole cells lie strictly inside a closed loop, by Pick's theorem", "Grids"},

	// Maps
	{"web", "Thread (k, v) -> Web k v", "Eq k", "web pairs: a Web built from (key, value) pairs; a later pair wins over an earlier one with the same key", "Maps"},
	{"get", "Web k v -> k -> Hold v", "Eq k", "get w k: the value at key k, as a Hold. The Web comes first, so in a chain write `w | get _ k`", "Maps"},
	{"put", "Web k v -> k -> v -> Web k v", "Eq k", "put w k v: w with key k set to v", "Maps"},
	{"tend", "Web k v -> k -> v -> (v -> v) -> Web k v", "Eq k", "tend w k d f: w with the value at key k put through f, starting from d when k is not there. A counter is `tend w k 0 inc`", "Maps"},
	{"known", "Web k v -> k -> Spirit", "Eq k", "known w k: Light when key k is in the Web", "Maps"},
	{"forget", "Web k v -> k -> Web k v", "Eq k", "forget w k: w without key k", "Maps"},
	{"keys", "Web k v -> Thread k", "", "keys w: every key, in ascending order", "Maps"},
	{"vals", "Web k v -> Thread v", "", "vals w: every value, in the order of the keys", "Maps"},
	{"items", "Web k v -> Thread (k, v)", "", "items w: every (key, value) pair, in ascending order of key", "Maps"},
	{"merge", "Web k v -> Web k v -> Web k v", "Eq k", "merge a b: every entry of both Webs; where both have a key, b's value wins", "Maps"},
	{"mapvals", "(v -> w) -> Web k v -> Web k w", "Eq k", "mapvals f w: w with f applied to every value, the keys unchanged", "Maps"},

	// Sets
	{"circle", "Thread a -> Circle a", "Eq a", "circle xs: a Circle of the elements", "Sets"},
	{"member", "Circle a -> a -> Spirit", "Eq a", "member c x: Light when x is in the Circle. The Circle comes first", "Sets"},
	{"insert", "Circle a -> a -> Circle a", "Eq a", "insert c x: the Circle with x added", "Sets"},
	{"remove", "Circle a -> a -> Circle a", "Eq a", "remove c x: the Circle without x", "Sets"},
	{"members", "Circle a -> Thread a", "", "members c: every value, in ascending order", "Sets"},
	{"union", "Circle a -> Circle a -> Circle a", "Eq a", "union a b: everything in either Circle", "Sets"},
	{"inter", "Circle a -> Circle a -> Circle a", "Eq a", "inter a b: everything in both Circles", "Sets"},
	{"diff", "Circle a -> Circle a -> Circle a", "Eq a", "diff a b: everything in a that is not in b", "Sets"},
	{"covers", "Circle a -> Circle a -> Spirit", "Eq a", "covers outer inner: Light when every member of inner is also in outer", "Sets"},

	// Priority queues and graphs
	{"taveren", "Thread a -> Taveren a", "Ord a", "taveren xs: a priority queue of the elements, smallest first", "Priority queues and graphs"},
	{"push", "Taveren a -> a -> Taveren a", "Ord a", "push q x: the queue with x added", "Priority queues and graphs"},
	{"pop", "Taveren a -> Hold (a, Taveren a)", "Ord a", "pop q: the smallest value and the rest of the queue, as a Hold of a Twine; Stilled when empty", "Priority queues and graphs"},
	{"skim", "(a -> Thread (Earth, a)) -> a -> Web a Earth", "Ord a", "skim step start: a Web from every node reachable from start to the cheapest cost of reaching it; step n gives the (cost, next) roads out of n", "Priority queues and graphs"},
	{"reach", "(a -> Thread a) -> a -> Circle a", "Eq a", "reach step start: every node reachable from start, start included, as a Circle; step n gives the nodes next to n", "Priority queues and graphs"},
	{"waygate", "(a -> Thread (Earth, a)) -> a -> (a -> Spirit) -> Hold (Thread a)", "Ord a", "waygate step start done: the cheapest path, as a Thread of nodes, from start to the first node done answers Light to, as a Hold; for one goal, done is `(eq goal)`", "Priority queues and graphs"},
	{"foretell", "(a -> Thread (Earth, a)) -> (a -> Earth) -> a -> (a -> Spirit) -> Hold (Earth, Thread a)", "Ord a", "foretell step guess start done: waygate guided by guess n, an estimate of the cost left from n that must never be too high; answers Held (cost, path)", "Priority queues and graphs"},
	{"clumps", "(a -> Thread a) -> Thread a -> Thread (Thread a)", "Eq a", "clumps step nodes: the nodes split into groups that can reach one another", "Priority queues and graphs"},
	{"link", "Thread a -> Link a", "Eq a", "link xs: a union-find structure with every node in a group of its own", "Priority queues and graphs"},
	{"bind", "Link a -> a -> a -> Link a", "Eq a", "bind l a b: l with the groups holding a and b joined", "Priority queues and graphs"},
	{"bound", "Link a -> a -> a -> Spirit", "Eq a", "bound l a b: Light when a and b are in the same group", "Priority queues and graphs"},
	{"clumped", "Link a -> Thread (Thread a)", "", "clumped l: the groups, each once, in the order their first member was given", "Priority queues and graphs"},
	{"unsnarl", "(a -> Thread a) -> Thread a -> Hold (Thread a)", "Eq a", "unsnarl step nodes: the nodes ordered so every road step gives points forwards, as a Hold; Stilled when there is a cycle. When several could come next the smallest goes first, so letters come out in the alphabetically first order", "Priority queues and graphs"},

	// Numbers
	{"add", "a -> a -> a", "Reckon a", "add a b: a + b, for Earths, Waters or Heartstones", "Numbers"},
	{"sub", "a -> a -> a", "Reckon a", "sub a b: a − b. `sub 10 4` is 6; to take n off in a chain, `sub _ n`", "Numbers"},
	{"mul", "a -> a -> a", "Reckon a", "mul a b: a × b", "Numbers"},
	{"div", "a -> a -> a", "Reckon a", "div a b: a ÷ b, rounding down (towards minus infinity) for Earths; an Earth divided by zero is 0", "Numbers"},
	{"mod", "a -> a -> a", "Whole a", "mod a b: the remainder of a ÷ b, with the sign of b, so `mod x n` is in 0 … n−1 for positive n; `mod x 0` is 0", "Numbers"},
	{"gcd", "a -> a -> a", "Whole a", "gcd a b: the greatest common divisor", "Numbers"},
	{"solve", "Pattern Earth -> Weaving (Thread Earth) (Thread Earth, Thread Earth, Thread (Thread Earth))", "", "solve m: the whole-number solutions of a linear system written as an augmented matrix — Woven with the one solution, or Gentled with a point and the directions when there are many", "Numbers"},
	{"lcm", "a -> a -> a", "Whole a", "lcm a b: the least common multiple", "Numbers"},
	{"modpow", "Earth -> Earth -> Earth -> Earth", "", "modpow base exp m: base to the power exp, modulo m, without overflowing", "Numbers"},
	{"mulmod", "Earth -> Earth -> Earth -> Earth", "", "mulmod a b m: a × b modulo m, worked out without overflowing however large a and b are", "Numbers"},
	{"brink", "(Earth -> Spirit) -> Earth -> Earth -> Hold Earth", "", "brink test lo hi: the smallest n from lo to hi that test answers Light to, found by halving — test must answer Shadow and then Light, never back; Stilled when test hi is Shadow", "Numbers"},
	{"minv", "Earth -> Earth -> Hold Earth", "", "minv a m: the x with a × x ≡ 1 modulo m, as a Hold; Stilled when there is none", "Numbers"},
	{"crt", "Thread (Earth, Earth) -> Hold (Earth, Earth)", "", "crt rems: the smallest number leaving each (remainder, modulus), and the combined modulus, as a Hold", "Numbers"},
	{"isprime", "Earth -> Spirit", "", "isprime n: Light when n is prime", "Numbers"},
	{"primes", "Thread Earth", "", "primes: the endless Thread 2, 3, 5, 7, …; end the chain with something that stops", "Numbers"},
	{"factors", "Earth -> Thread Earth", "", "factors n: the prime factors of n, smallest first, each as often as it divides; none below 2. `factors 12` is `[2 2 3]`", "Numbers"},
	{"divisors", "Earth -> Thread Earth", "", "divisors n: every number that divides n, 1 and n included, smallest first; none below 1", "Numbers"},
	{"inc", "a -> a", "Reckon a", "inc x: x + 1", "Numbers"},
	{"dec", "a -> a", "Reckon a", "dec x: x − 1", "Numbers"},
	{"abs", "a -> a", "Reckon a", "abs x: x without its sign", "Numbers"},
	{"neg", "a -> a", "Reckon a", "neg x: −x. There are no negative literals: write `neg 5`", "Numbers"},
	{"min", "a -> a -> a", "Ord a", "min a b: the smaller of two values", "Numbers"},
	{"max", "a -> a -> a", "Ord a", "max a b: the larger of two values", "Numbers"},
	{"even", "a -> Spirit", "Whole a", "even n: Light when n is even", "Numbers"},
	{"odd", "a -> Spirit", "Whole a", "odd n: Light when n is odd", "Numbers"},
	{"divby", "a -> a -> Spirit", "Whole a", "divby d n: Light when n is divisible by d — the divisor comes first, so `sift (divby 3)` keeps the multiples of 3", "Numbers"},
	{"sign", "a -> Earth", "Reckon a", "sign x: −1, 0 or 1", "Numbers"},
	{"sqrt", "a -> Water", "Reckon a", "sqrt x: the square root, as a Water", "Numbers"},
	{"cbrt", "a -> Water", "Reckon a", "cbrt x: the cube root, as a Water", "Numbers"},
	{"sin", "a -> Water", "Reckon a", "sin x: the sine of x radians, as a Water", "Numbers"},
	{"cos", "a -> Water", "Reckon a", "cos x: the cosine of x radians, as a Water", "Numbers"},
	{"tan", "a -> Water", "Reckon a", "tan x: the tangent of x radians, as a Water", "Numbers"},
	{"log", "a -> Water", "Reckon a", "log x: the natural logarithm, as a Water; −inf at 0 and nan below it", "Numbers"},
	{"log2", "a -> Water", "Reckon a", "log2 x: the base-2 logarithm, as a Water", "Numbers"},
	{"log10", "a -> Water", "Reckon a", "log10 x: the base-10 logarithm, as a Water", "Numbers"},
	{"ceil", "a -> Earth", "Reckon a", "ceil x: x rounded up to an Earth", "Numbers"},
	{"floor", "a -> Earth", "Reckon a", "floor x: x rounded down to an Earth", "Numbers"},
	{"round", "a -> Earth", "Reckon a", "round x: x rounded to the nearest Earth, halves away from zero", "Numbers"},
	{"clamp", "a -> a -> a -> a", "Ord a", "clamp lo hi x: x held between lo and hi", "Numbers"},
	{"pow", "a -> a -> a", "Reckon a", "pow base exp: base to the power exp", "Numbers"},
	{"bor", "Earth -> Earth -> Earth", "", "bor a b: bitwise or", "Numbers"},
	{"band", "Earth -> Earth -> Earth", "", "band a b: bitwise and", "Numbers"},
	{"popcount", "Earth -> Earth", "", "popcount n: how many bits of n are 1 (of its 64-bit two's complement form, for a negative n)", "Numbers"},
	{"bxor", "Earth -> Earth -> Earth", "", "bxor a b: bitwise exclusive or", "Numbers"},
	{"bnot", "Earth -> Earth", "", "bnot x: bitwise not", "Numbers"},
	{"shl", "Earth -> Earth -> Earth", "", "shl n x: x shifted left n bits — the amount comes first", "Numbers"},
	{"shr", "Earth -> Earth -> Earth", "", "shr n x: x shifted right n bits — the amount comes first", "Numbers"},

	// Heartstone
	{"hearten", "Earth -> Heartstone", "", "hearten n: n as a Heartstone, the whole number of any size. Every arithmetic verb works on one, so `hearten 2 | pow _ 200` is all 61 digits of it", "Heartstone"},
	{"earthen", "Heartstone -> Hold Earth", "", "earthen h: h as an Earth, as a Hold; Stilled when it is too large for one", "Heartstone"},
	{"heartstone", "Air -> Hold Heartstone", "", "heartstone text: the whole number the text spells, of any length, as a Hold; Stilled when it spells none. A sign in front is allowed", "Heartstone"},
	{"heartdigits", "Heartstone -> Thread Earth", "", "heartdigits h: the decimal digits of h, most significant first, sign dropped. `heartdigits (hearten 307)` is `[3 0 7]`", "Heartstone"},
	{"heartbits", "Heartstone -> Thread Earth", "", "heartbits h: the binary digits of h, most significant first, sign dropped; `[0]` for 0", "Heartstone"},
	{"pi", "Water", "", "pi: π, as a Water", "Numbers"},
	{"e", "Water", "", "e: Euler's number, as a Water", "Numbers"},
	{"inf", "Water", "", "inf: positive infinity, as a Water", "Numbers"},
	{"nan", "Water", "", "nan: the Water that is not a number, what `div 0.0 0.0` answers", "Numbers"},
	{"isnan", "Water -> Spirit", "", "isnan x: Light when x is nan — the only way to ask, since `eq nan nan` is Shadow", "Numbers"},
	{"isinf", "Water -> Spirit", "", "isinf x: Light when x is an infinity of either sign", "Numbers"},

	// Other languages. Each hands a program to that language's own interpreter
	// and answers what it printed: `rask src input`, the input last so a chain
	// reads `Source through rask src`. Woven with the output, Gentled with why
	// not — most often that the tool is not installed, since none of the three
	// ships with Weave and none is looked for until it is called.
	{"rask", "Air -> Air -> Weaving Air Air", "", "rask program input: run a rask program on the input; Woven with what it printed, Gentled with its error", "Other languages"},
	{"crust", "Air -> Air -> Weaving Air Air", "", "crust program input: run a cRust program on the input; Woven with what it printed, Gentled with its error", "Other languages"},
	{"domain", "Air -> Air -> Weaving Air Air", "", "domain program input: run a Domain program on the input; Woven with what it printed, Gentled with its error", "Other languages"},

	// Comparison
	{"eq", "a -> a -> Spirit", "Eq a", "eq a b: Light when the two values are equal; works on anything with Eq, your own types included", "Comparison"},
	{"neq", "a -> a -> Spirit", "Eq a", "neq a b: Light when the two values differ", "Comparison"},
	{"lt", "a -> a -> Spirit", "Ord a", "lt b a: Light when a < b — the value tested comes last, so `sift (lt 3)` keeps what is under 3", "Comparison"},
	{"lte", "a -> a -> Spirit", "Ord a", "lte b a: Light when a ≤ b — the value tested comes last", "Comparison"},
	{"gt", "a -> a -> Spirit", "Ord a", "gt b a: Light when a > b — the value tested comes last, so `sift (gt 0)` keeps the positives", "Comparison"},
	{"gte", "a -> a -> Spirit", "Ord a", "gte b a: Light when a ≥ b — the value tested comes last", "Comparison"},

	// Logic
	{"and", "Spirit -> Spirit -> Spirit", "", "and a b: Light when both are; b is looked at only when a is Light", "Logic"},
	{"or", "Spirit -> Spirit -> Spirit", "", "or a b: Light when either is; b is looked at only when a is Shadow", "Logic"},
	{"not", "Spirit -> Spirit", "", "not a: the opposite", "Logic"},
	{"pick", "Spirit -> a -> a -> a", "", "pick c a b: a when c is Light, b otherwise; only the one chosen is worked out", "Logic"},

	// Characters
	{"isdigit", "Fire -> Spirit", "", "isdigit c: Light when the character is 0–9", "Characters"},
	{"isalpha", "Fire -> Spirit", "", "isalpha c: Light when the character is a letter", "Characters"},
	{"isspace", "Fire -> Spirit", "", "isspace c: Light when the character is whitespace", "Characters"},
	{"ord", "Fire -> Earth", "", "ord c: the character's code point", "Characters"},
	{"spark", "Earth -> Fire", "", "spark n: the character with code point n", "Characters"},
	{"digit", "Fire -> Hold Earth", "", "digit c: the value of a digit character, as a Hold; Stilled for anything else", "Characters"},
}

// Ctor is a data constructor: how a value of a sum type is built, and how it is
// taken apart in a pattern.
type Ctor struct {
	Name string
	// Sig is the constructor's type, e.g. "a -> Hold a".
	Sig string
	// Owner names the type constructor this belongs to.
	Owner string
	// Arity is how many fields the constructor carries.
	Arity int
	Doc   string
}

// Ctors are the built-in data constructors. `knot` is lower-case because it
// reads better applied (`knot 2 3`), and Weave allows a lower-case constructor
// in pattern position for exactly this case.
var Ctors = []Ctor{
	{"Light", "Spirit", "Spirit", 0, "truth"},
	{"Shadow", "Spirit", "Spirit", 0, "falsehood"},

	{"Held", "a -> Hold a", "Hold", 1, "a value that is present"},
	{"Stilled", "Hold a", "Hold", 0, "nothing here: Weave's answer to null"},

	{"Woven", "a -> Weaving a e", "Weaving", 1, "a successful result"},
	{"Gentled", "e -> Weaving a e", "Weaving", 1, "a failed result, with a reason"},

	{"knot", "Earth -> Earth -> Knot", "Knot", 2, "a grid coordinate"},
}

// TypeCtors lists, for each type constructor with a finite set of data
// constructors, what that set is. Exhaustiveness checking uses this to decide
// whether a `ward` covers every case. Types absent from this map (Earth, Air,
// Thread, ...) have unbounded value sets, so a match on them always needs a
// wildcard or variable arm.
var TypeCtors = map[string][]string{
	"Spirit":  {"Light", "Shadow"},
	"Hold":    {"Held", "Stilled"},
	"Weaving": {"Woven", "Gentled"},
	"Knot":    {"knot"},
}
