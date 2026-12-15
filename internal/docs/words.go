package docs

// The parts of the language that are not verbs: the words the lexer reserves,
// the shapes a value can have, and the Talents a type can carry.
//
// These live here rather than in the prelude because the prelude holds things
// with types, and none of these has one. A test walks the lexer's own keyword
// table against this list, so a word cannot be reserved without turning up on
// the page.

var keywords = []Word{
	{Name: "is", Section: "Keywords",
		Means: "binds a name. `=` is the same token.",
		Gloss: "everything at the top level is one of these."},
	{Name: "weave", Section: "Keywords",
		Means: "binds a local value.",
		Gloss: "the block form of `is`, and where a definition keeps its workings."},
	{Name: "channel", Section: "Keywords",
		Means: "binds a local function.",
		Gloss: "`weave` for something that takes arguments. It may call itself, the ones above it, and the ones below it — a set that call each other is one binding, written where the first of them is."},
	{Name: "into", Section: "Keywords",
		Means: "ends an inline `weave`.",
		Gloss: "only needed on one line; a block ends where the indent does."},
	{Name: "ward", Section: "Keywords",
		Means: "matches a value against patterns.",
		Gloss: "every arm answers, every case is covered, and the compiler is the one who checks."},
	{Name: "glimpse", Section: "Keywords",
		Means: "a match that answers a Hold rather than covering every case.",
		Gloss: "what you did not look at is Stilled, and what you did is Held. `ward` still means every case is covered — a word apiece rather than one word whose type depends on its contents. Before a name it marks a whole set of clauses, the way `remember` does, and means the same thing one step out; a set of guarded clauses gets from it exactly the unguarded clause it has always needed."},
	{Name: "daes", Section: "Keywords",
		Means: "brings a built-in module's vocabulary into the file.",
		Gloss: "`daes daemar` on a line of its own. Not an import of Weave code — there is no file to find — but a name for a set of verbs and types the compiler already holds and does not put in scope unless asked. What the word buys is consent: `daemar`'s verbs take the terminal apart and put it back, and a program that has not said it wants that cannot reach them."},
	{Name: "remember", Section: "Keywords",
		Means: "marks a definition memoised.",
		Gloss: "the answers are kept, keyed on the arguments. Every argument must therefore have Eq, and a definition taking none is already computed once."},
	{Name: "inplace", Section: "Keywords",
		Means: "marks a loop whose collections must be written in place.",
		Gloss: "the update a loop makes to a Thread, grid, map or set it carries is written through when the compiler can prove nothing else sees the old one, and copied when it cannot. `inplace` before the name turns that copy into a compile error, with the reason `weave build -why` would give, so a simulation that has to run in place cannot quietly stop doing so."},
	{Name: "where", Section: "Keywords",
		Means: "a guard: the clause or arm is taken only when its test holds.",
		Gloss: "`trend n where gt 0 n is \"up\"`, or in a `ward` arm, `x where gt 10 x gives \"big\"`. The test is one application, read in the scope the pattern bound; brackets buy a whole pipeline. It was once the particle for `sift`, and gave that up: a pipeline filters with `| sift p`."},
	{Name: "gives", Section: "Keywords",
		Means: "`:` spelled as a word.",
		Gloss: "the same token. A line ending in one opens a block."},

	{Name: "through", Section: "Particles",
		Means: "`|` spelled as a word.",
		Gloss: "`x through f` is `f x`, and the value goes in last."},
	{Name: "as", Section: "Particles",
		Means: "`through bend`.",
		Gloss: "feeds the function, so a hole in it makes one: `xs as mul _ 2` doubles every element."},
	{Name: "else", Section: "Particles",
		Means: "`through otherwise`.",
		Gloss: "feeds the value to fall back on. `cell g k else '.'`"},
	{Name: "failing", Section: "Particles",
		Means: "`through snag`.",
		Gloss: "`else` on the other side of a Weaving."},

	{Name: "_", Section: "Holes",
		Means: "the first argument.",
		Gloss: "claimed by the brackets closest to it, or by the pipeline stage it sits in. Nesting one call inside another splits them up."},
	{Name: "this", Section: "Holes",
		Means: "`_` spelled as a word.",
		Gloss: "the same token. This is the one `weave fmt` prints."},
	{Name: "that", Section: "Holes",
		Means: "the second argument.",
		Gloss: "writing it is what makes the group take two. `braid (add this that) 0`"},
	{Name: "former", Section: "Holes",
		Means: "the first half of a Twine of two.",
		Gloss: "writing it says the value arriving is a pair and asks for it taken apart."},
	{Name: "latter", Section: "Holes",
		Means: "the second half of a Twine of two.",
		Gloss: "the other half of the same asking."},
	{Name: "fore", Section: "Holes",
		Means: "the first part of a Twine of three.",
		Gloss: "each width has its own words, so one word says both which part and how many there are."},
	{Name: "mid", Section: "Holes",
		Means: "the second part of a Twine of three.",
		Gloss: "the one between. `dupe` answers with a three, so this is where it was seen before."},
	{Name: "aft", Section: "Holes",
		Means: "the third part of a Twine of three.",
		Gloss: "a group may not mix the widths — `add former aft` says two and three at once."},

	{Name: "..", Section: "Symbols",
		Means: "the rest of a Thread, in a pattern.",
		Gloss: "`[x ..rest]` matches one or more and binds what is left, sharing the storage."},
	{Name: "::", Section: "Symbols",
		Means: "a type signature.",
		Gloss: "optional. The checker works the type out either way; writing it says which one you meant."},
	{Name: "|", Section: "Symbols",
		Means: "the pipeline, and the bar between a sum type's constructors.",
		Gloss: "two jobs, never in the same place."},
}

var talentWords = []Word{
	{Name: "Eq", Means: "can be compared for sameness.",
		Gloss: "structural, all the way down. What a Web key and a `remember` argument both need."},
	{Name: "Ord", Means: "can be ordered.",
		Gloss: "what `sort`, `high`, `low`, `top`, `bot` and a Taveren want. Eq comes with it."},
	{Name: "Show", Means: "can be rendered.",
		Gloss: "what `air` and the printed answer use. Text inside a collection comes back quoted, so what is printed reads back."},
	{Name: "Reckon", Means: "can be counted with.",
		Gloss: "Earth, Water and Heartstone, and nothing else. A bare number literal starts here and settles on Earth if nothing decides otherwise."},
	{Name: "Whole", Means: "is a whole number.",
		Gloss: "Reckon without the Water: Earth and Heartstone. What `mod`, `gcd`, `lcm`, `even`, `odd` and `divby` ask for."},
	{Name: "Bulk", Means: "has a length.",
		Gloss: "what `len` asks for. Air, Thread, Web, Circle, Pattern, Taveren."},
	{Name: "Ply", Means: "has its elements in order.",
		Gloss: "Bulk narrowed to what can be cut: `take`, `drop`, `sever`, `unwind`. Thread and Air. A Web has a length and no order, which is why the two Talents are not one."},
}

// shapeOrder is the order the types are laid out in, which is the order they
// are worth meeting rather than alphabetical.
var shapeOrder = []string{
	"Earth", "Water", "Fire", "Air", "Spirit", "Heartstone",
	"Thread", "Twine", "Web", "Circle", "Pattern", "Knot", "Taveren",
	"Hold", "Weaving",

	// The game module's, which a file sees only after `daes daemar`. They are
	// in the reference all the same: someone reading a game wants to know what
	// a `Glyph` is whether or not their own file has asked for one.
	"Hue", "Glyph", "Key", "Sense",
}

var shapeKinds = map[string]string{
	"Earth":      "Power",
	"Water":      "Power",
	"Fire":       "Power",
	"Air":        "Power",
	"Spirit":     "Power",
	"Heartstone": "Heartstone",
	"Thread":     "a -> Thread a",
	"Twine":      "(a, b), (a, b, c), …",
	"Web":        "k -> v -> Web k v",
	"Circle":     "a -> Circle a",
	"Pattern":    "a -> Pattern a",
	"Knot":       "Knot",
	"Taveren":    "a -> Taveren a",
	"Hold":       "a -> Hold a",
	"Weaving":    "a -> e -> Weaving a e",

	"Hue":   "Hue",
	"Glyph": "Glyph",
	"Key":   "Key",
	"Sense": "Sense",
}

var shapeGlosses = map[string]string{
	"Earth":      "the whole number. Sixty-four bits, wrapping, unless the program was built to stop instead.",
	"Water":      "the number with a point in it. Printed as the shortest text that reads back the same, always with the point, so it is never mistaken for the Earth it is not.",
	"Fire":       "the one character. A code point, not a byte: `fires` on Air knows the difference.",
	"Air":        "the text. Immutable, and every verb over it hands back a new one.",
	"Spirit":     "Light or Shadow, and nothing between them.",
	"Heartstone": "the whole number that does not break. Any size, at the cost of a box on the heap, so it is what an Earth that overflowed asks for and not what an Earth should be. `hearten` makes one, `earthen` asks whether one will fit back, and every arithmetic verb takes it.",

	"Thread":  "the sequence. Strict, so it is all there; `take`, `drop`, `sever` and `strands` share its storage rather than copying it, and `mend` writes through when nothing else can see it.",
	"Twine":   "several strands wound into one, and they need not be of a kind. Two is the usual number, and `former` and `latter` open one without a pattern; `thread` casts a Twine of two of a kind to the Thread it already was.",
	"Web":     "the map. A trie until the compiler owns it, a flat table after, and it reads back in ascending key order either way.",
	"Circle":  "the set. A Web with nothing on the other side of the key.",
	"Pattern": "the grid, indexed by Knot. Its cells are one block, which is why `place` can write through and why `cells` ends that.",
	"Knot":    "a row and a column. Ordered, so it is a Web key and a Taveren value without another line.",
	"Taveren": "the queue that answers smallest first, whatever order things went in. `skim` is built on one and owns it.",

	"Hold":    "there or not there. Weave's answer to null, and the reason a lookup cannot lie about having failed.",
	"Weaving": "done or stopped, with the reason carried. `rescue` takes one side and `snag` the other.",

	"Hue":   "a colour a terminal has had since it was a teleprinter: the eight, `Bright` of any of them, and `Plain` for whatever this terminal was already using — which is what a background usually wants and what a program should not have to guess. Needs `daes daemar`.",
	"Glyph": "one cell of the screen: a Fire, the colour it is drawn in, and the colour behind it. `paint` builds one over `Plain`, `glyph` says what is behind. A screen is a `Pattern Glyph`, so `place` writes a cell and `warp` lays a whole one out. Needs `daes daemar`.",
	"Sense": "what a ticking frame knows: what was pressed, and which frame this is. It is a constructor rather than a pair so that it can learn something new — which keys are down, how long they have been — without every game's `step` changing shape, so read it with `key`, `tick` and `beat` rather than taking it apart. Needs `daes daemar`.",
	"Key":   "what the player pressed. The four arrows, `Enter`, `Space`, `Escape`, and `Stroke` for an ordinary character. A game that ticks is handed a `Hold Key`, because a frame may pass with nothing pressed; one that waits is handed a Key it can rely on. Needs `daes daemar`.",
}

// forms are the shapes a declaration can take, which have no word to hang a
// card on: a type, its named fields, a signature, a guard, a destructuring.
// The tutorial and the spec explain each, and `weave docs` prints them; these
// cards are so the page answers "how do I write one" without either.
var forms = []Word{
	{Name: "Name is A | B Earth", Section: "Declarations",
		Means: "declares a type and its constructors.",
		Gloss: "each alternative is a constructor followed by the types of its fields, and a type may take parameters and name itself: `Tree a is Leaf | Node (Tree a) a (Tree a)`. A declared type sorts, prints and hashes for free when its fields do, and every `ward` over one is checked to cover each constructor."},
	{Name: "(name Type)", Section: "Declarations",
		Means: "a named field, in a type with one constructor.",
		Gloss: "`Wizard is Wizard (health Earth) (mana Earth)`. Each name reads its field (`mana w`), and `mend mana 40 w` and `twist mana (sub _ 73) w` change one. A record inside a record is changed by nesting them: `twist cpu (twist pc inc) game`."},
	{Name: "Ctor (field is value)", Section: "Declarations",
		Means: "builds a record by naming its fields.",
		Gloss: "`Wizard (mana is 500) (health is 50)`, in any order, every field once. A constructor is given its fields all by name or all in order, never a mix."},
	{Name: "Ctor (field is pattern)", Section: "Declarations",
		Means: "takes apart only the fields it names.",
		Gloss: "`drained (Wizard (mana is m)) is lt 100 m` matches every other field whatever it holds, so the pattern stays right when a field is added."},
	{Name: "name :: Type", Section: "Declarations",
		Means: "a signature, on the line before the definition.",
		Gloss: "`double :: Earth -> Earth`. Never required — every type is inferred — but it says what was meant, and the definition is checked against it."},
	{Name: "f pattern where test is body", Section: "Declarations",
		Means: "a clause taken only when its test holds.",
		Gloss: "`collatz n where even n is …`. The test reads what the patterns bound. A guarded clause covers nothing, so a set of them still needs a clause that always matches; `glimpse` before the name supplies one that answers `Stilled`."},
	{Name: "(a, b) is value", Section: "Declarations",
		Means: "takes a value apart instead of naming it.",
		Gloss: "at the top level and after `weave`, a bracketed pattern or `_` binds every name in it: `(rows, cols) is shape g`, `weave [first ..rest] is xs`, `weave (Cpu (pc is p)) is cpu`."},
	{Name: "# comment", Section: "Declarations",
		Means: "a comment, to the end of the line.",
		Gloss: "`weave fmt` keeps every comment where it was written."},
}
