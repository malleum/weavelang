; Weave syntax highlighting.
;
; Captures use nvim-treesitter's names, so a stock colourscheme renders this
; without further configuration. Patterns are ordered general first and
; specific last, which is the order Neovim resolves in: a later capture over
; the same node wins.

; ------------------------------------------------------------------- names

(identifier) @variable
(constructor) @constructor
(type_name) @type

; A verb being applied, and a bare verb standing as a pipeline stage.
(application function: (identifier) @function.call)
(pipeline (identifier) @function.call)

; ----------------------------------------------------------- the built-ins
;
; Names the compiler already knows. Colouring them apart from the program's
; own definitions is the quickest way to spot a mistyped verb.
;
; A module's verbs are left out on purpose. They are in scope only after
; `daes daemar`, which a query cannot see, and `down`, `key`, `tick`, `wide`,
; `tall` and `blank` are names an Advent of Code solution uses for its own
; things — colouring them as built-ins in every file would be wrong in most.

; `gives` and `this` are spellings of `:` and `_`, so they colour as the
; symbols they stand for rather than as words. `that` is the second argument a
; group can be handed; `former` and `latter` are the halves of a Twine of two
; and `fore`, `mid` and `aft` the parts of one of three. They colour with them.
["gives" ".."] @operator
["this" "that" "former" "latter" "fore" "mid" "aft"] @variable.builtin

((identifier) @function.builtin
  (#any-of? @function.builtin
    "bend" "sift" "braid" "seek" "span" "under" "copies" "flow" "settle" "leap" "churn" "len" "count" "sum" "prod"
    "take" "drop" "bond" "meld" "sort" "all" "any" "first" "last" "unwind"
    "weld" "mend" "sever" "strands" "plait" "cull" "thread" "turn" "wrap"
    "unravel" "uniq" "isuniq" "empty" "same" "choices" "factors" "divisors" "sin" "cos" "tan" "md5" "tuck" "pluck" "bendr" "siftr" "bondr" "sums" "prods"
    "freq" "most" "chunk" "windows" "pivot" "sortby" "group" "idx" "bidx" "bisect"
    "second" "none" "enum" "scan" "priors" "gentle" "dupe" "top" "bot" "pairs" "couples" "cross"
    "high" "low" "highidx" "lowidx" "seekidx" "siftidx" "idxs" "index" "squeeze" "twist"
    "combos" "perms" "heal" "takewhile" "dropwhile" "spill" "maxby" "minby"
    "nth" "has" "glean" "harvest" "wheel" "wind"

    "lines" "words" "carve" "fires" "spell" "hex" "split" "scour" "join" "air" "peek" "earths" "spans" "waters" "contains" "mark" "marks" "allmarks" "like" "snare" "snares"
    "earth" "water" "fire"
    "rask" "crust" "domain"
    "cleave" "turns" "blocks" "upper" "lower" "padl" "padr" "starts" "ends" "cutstart" "cutend"
    "replace" "delve" "ord" "spark" "digit" "repeat" "base" "unbase"

    "pattern" "weft" "warp" "spin" "mirror" "cell" "place" "knots" "tallies" "tallied" "sited" "sites" "cells" "cellwise" "nb4" "nb8" "rows" "cols" "knot"
    "row" "col" "shape" "inb" "dirs4" "dirs8" "around4" "around8" "mdist" "hexdist" "hexnear"
    "shift" "kscale" "extent" "cast" "patches" "area" "enclose"

    "get" "put" "tend" "known" "forget" "keys" "vals" "items" "web" "merge" "mapvals"
    "circle" "member" "insert" "remove" "members" "union" "inter" "diff" "covers"
    "taveren" "push" "pop" "skim" "foretell" "reach" "spread" "waygate" "unsnarl" "clumps"
    "link" "bind" "bound" "clumped"

    "add" "sub" "mul" "div" "mod" "gcd" "lcm" "abs" "neg" "min" "max"
    "modpow" "mulmod" "brink" "minv" "crt" "isprime" "primes"
    "inc" "dec" "even" "odd" "divby" "sign" "sqrt" "cbrt" "ceil" "floor" "round" "clamp"
    "pow" "bor" "band" "popcount" "bxor" "bnot" "shl" "shr" "pi" "e" "inf" "nan" "isnan" "isinf"
    "log" "log2" "log10"
    "solve"
    "hearten" "earthen" "heartstone" "heartdigits" "heartbits"

    "eq" "neq" "lt" "lte" "gt" "gte" "and" "or" "not" "pick"
    "otherwise" "holds" "woven" "rescue" "snag"
    "overlaps" "overlapping" "within" "spanning" "holding" "width" "mesh"
    "isdigit" "isalpha" "isspace"))

; The Five Powers and the built-in type constructors.
((type_name) @type.builtin
  (#any-of? @type.builtin
    "Earth" "Water" "Fire" "Air" "Spirit" "Heartstone"
    "Thread" "Pattern" "Web" "Circle" "Taveren" "Link" "Knot" "Hold" "Weaving"))

((constructor) @constructor.builtin
  (#any-of? @constructor.builtin "Held" "Stilled" "Woven" "Gentled"))

; The two Spirit values are constructors, but they read as the language's own
; truth and falsehood.
((constructor) @boolean
  (#any-of? @boolean "Light" "Shadow"))

; Source is the program's input, not a constructor.
((constructor) @variable.builtin
  (#eq? @variable.builtin "Source"))

; ------------------------------------------------------- what a name names

(definition name: (identifier) @variable)
(definition
  name: (identifier) @function
  parameters: (_))

(local_binding name: (identifier) @variable)
(local_binding
  name: (identifier) @function
  parameters: (_))

(inline_binding name: (identifier) @variable)
(inline_binding
  name: (identifier) @function
  parameters: (_))

(signature name: (identifier) @function)

; The `+` is not decoration. A field that repeats binds once per pattern, so
; without it only the *first* parameter is captured and the rest fall back to
; the plain `(identifier) @variable` above — which is why `rvrs l i t` used to
; colour `l` differently from `i` and `t`.
(definition parameters: (identifier)+ @variable.parameter)
(local_binding parameters: (identifier)+ @variable.parameter)
(inline_binding parameters: (identifier)+ @variable.parameter)
(lambda parameters: (identifier)+ @variable.parameter)

; And again for a list that opens with a pattern rather than a name, which is
; how a clause dispatches: `step 0 xs p`, `f [a] b c`. A quantified capture
; matches one run of adjacent children, so the run after the first one needs
; asking for separately. A second leading pattern is where this stops, and a
; definition with two of those is one to write out.
(definition parameters: (_) parameters: (identifier)+ @variable.parameter)
(local_binding parameters: (_) parameters: (identifier)+ @variable.parameter)
(inline_binding parameters: (_) parameters: (identifier)+ @variable.parameter)
(lambda parameters: (_) parameters: (identifier)+ @variable.parameter)

(type_declaration name: (constructor) @type.definition)
(type_declaration parameters: (identifier)+ @variable.parameter)
(constructor_declaration name: (constructor) @constructor)

; A field given by name, in a construction or a pattern: `Cpu (pc is 0)`.
(named_argument field: (identifier) @variable.member)
(named_pattern field: (identifier) @variable.member)

; ---------------------------------------------------------------- keywords

[
  "is"
  "="
  "weave"
  "channel"
  "into"
  "remember"
  "inplace"
  "daes"
] @keyword

"ward" @keyword.conditional
"glimpse" @keyword.conditional

; The pipeline and the particles that read as prose.
[
  "|"
  "as"
  "through"
  "else"
  "failing"
] @operator

; `where` is a clause guard, not a particle: it narrows a pattern match rather
; than feeding a pipeline, so it colours as the conditional it is.
"where" @keyword.conditional

[
  "::"
  "->"
  ":"
  ","
] @punctuation.delimiter

[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket

(wildcard) @character.special
(hole) @character.special

; ---------------------------------------------------------------- literals

(integer) @number
(float) @number.float
(character) @character
(text) @string

(comment) @comment @spell
