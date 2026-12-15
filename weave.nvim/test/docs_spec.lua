-- The parts of lua/weave/docs.lua that are logic rather than editor: which
-- word a key was pressed on, what command draws a page, and what the window
-- is called.
--
-- weave.nvim/aoc_test.go runs this when a Lua is on PATH.
-- Run from the plugin root: lua5.1 test/docs_spec.lua
package.path = "lua/?.lua;" .. package.path

vim = {
  gsplit = function(s, sep) return string.gmatch(s .. sep, "(.-)" .. sep) end,
  trim = function(s) return (s:gsub("^%s+", ""):gsub("%s+$", "")) end,
  deepcopy = function(t)
    local function copy(v)
      if type(v) ~= "table" then return v end
      local out = {}
      for k, inner in pairs(v) do out[k] = copy(inner) end
      return out
    end
    return copy(t)
  end,
  tbl_deep_extend = function(_, a, b)
    local out = {}
    for k, v in pairs(a) do out[k] = v end
    for k, v in pairs(b or {}) do out[k] = v end
    return out
  end,
  system = function() error("docs_spec does not run commands") end,
  uv = {},
  fn = {},
}

local docs = require("weave.docs")

local function eq(what, got, want)
  if tostring(got) ~= tostring(want) then
    print("FAIL " .. what .. ": got " .. tostring(got) .. ", want " .. tostring(want))
    os.exit(1)
  end
  print("ok   " .. what)
end

-- Which word: Weave names, and the symbols that have cards of their own.
eq("a verb", docs.word_at("input through sift even", 15), "sift")
eq("a verb's last letter", docs.word_at("input through sift even", 17), "sift")
eq("a keyword", docs.word_at("input through sift even", 7), "through")
eq("a hole", docs.word_at("bend (sub _ 1)", 10), "_")
eq("a name with an underscore", docs.word_at("my_name is 3", 2), "my_name")
eq("the rest pattern", docs.word_at("[x ..rest]", 3), "..")
eq("a signature", docs.word_at("f :: Earth", 2), "::")
eq("the pipe", docs.word_at("xs | sort", 3), "|")
eq("a space", docs.word_at("xs | sort", 2), "")
eq("a bracket", docs.word_at("(sub _ 1)", 0), "")

-- The command each page is drawn by.
local function joined(t) return table.concat(t, " ", 2) end
eq("a card", joined(docs.args({ kind = "card", arg = "ward" })), "doc ward")
eq("the cheat sheet", joined(docs.args({ kind = "sheet" })), "doc")
eq("a search", joined(docs.args({ kind = "verbs", arg = "grid  path" })), "verbs grid path")
eq("every verb", joined(docs.args({ kind = "verbs", arg = "" })), "verbs")

-- What the window says it is showing.
eq("card title", docs.title({ kind = "card", arg = "through" }), "weave doc: through")
eq("sheet title", docs.title({ kind = "sheet" }), "weave: puzzle cheat sheet")
eq("search title", docs.title({ kind = "verbs", arg = "grid" }), "weave verbs: grid")
eq("all verbs title", docs.title({ kind = "verbs", arg = "" }), "weave verbs")
-- The key list at the top of the cheat sheet.
local keys = require("weave.keys")
eq("no keys, no list", #keys.lines(false, " "), 0)
eq("space spelled out", keys.spell("<localleader>k", " "), "space k")
eq("backslash leader", keys.spell("<localleader>k", nil), "\\k")
local mvim = keys.lines({
  ["<localleader>s"] = "AocSubmit",
  ["<localleader>o"] = "AocProblem",
  ["<localleader>k"] = "WeaveDocToggle",
  ["<localleader>x"] = "Something",
}, " ")
eq("key list", table.concat(mvim, "\n"), table.concat({
  "Keys in a Weave file",
  "  space o   show the day's problem",
  "  space s   submit the answer for this part",
  "  space k   open or close these docs",
  "  space x   :Something",
  "",
}, "\n"))
eq("defaults listed", #keys.lines(true, " "), 11)
print("all ok")
