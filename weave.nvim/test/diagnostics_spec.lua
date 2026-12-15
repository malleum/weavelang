-- Reading the compiler's messages as diagnostics, with no editor: the few
-- `vim.*` functions lua/weave/diagnostics.lua touches are stood in for.
--
-- weave.nvim/aoc_test.go runs this when a Lua is on PATH.
-- Run from the plugin root: lua5.1 test/diagnostics_spec.lua
package.path = "lua/?.lua;" .. package.path

vim = {
  fs = { basename = function(p) return (p:gsub("^.*/", "")) end },
  gsplit = function(s, sep) return string.gmatch(s .. sep, "(.-)" .. sep) end,
  api = { nvim_create_namespace = function() return 7 end },
  diagnostic = { severity = { ERROR = 1, WARN = 2 } },
  uv = {},
  fn = {},
  deepcopy = function(t)
    if type(t) ~= "table" then return t end
    local o = {} for k, v in pairs(t) do o[k] = vim.deepcopy(v) end return o
  end,
}

local d = require("weave.diagnostics")

local function eq(what, got, want)
  if tostring(got) ~= tostring(want) then
    print("FAIL " .. what .. ": got " .. tostring(got) .. ", want " .. tostring(want))
    os.exit(1)
  end
  print("ok   " .. what)
end

local out = [[
/home/x/2025/1/w.weave:3:1: warning: `rows` hides the verb of the same name
 3 | rows is Source through lines
   | ^
 hint: every `rows` in this file now means this definition; another name keeps the verb

/home/x/2025/1/w.weave:5:6: `count` expects a -> Spirit here, but found Thread Air
 5 | rows through count
   |      ^

other.weave:1:1: cannot find `x`
 hint: not this file's

2 errors
]]
local got = d.parse(out, "/home/x/2025/1/w.weave")
eq("two messages for this file", #got, 2)
eq("0-based line", got[1].lnum, 2)
eq("0-based column", got[2].col, 5)
eq("a warning is a warning", got[1].severity, 2)
eq("without the word", got[1].message:match("^[^\n]*"), "`rows` hides the verb of the same name")
eq("the hint goes with it", got[1].message:match("\nhint: (.*)$"), "every `rows` in this file now means this definition; another name keeps the verb")
eq("an error is an error", got[2].severity, 1)
eq("with no hint it is one line", got[2].message, "`count` expects a -> Spirit here, but found Thread Air")

local rt = d.parse("w.weave:5:1: `add` overflowed: an Earth holds numbers up to 9223372036854775807\n 5 | add big 1\n   | ^\n hint: a Heartstone holds a whole number of any size\n", "/a/w.weave")
eq("a runtime error, read the same way", rt[1] and rt[1].lnum, 4)
eq("with its hint", rt[1].message, "`add` overflowed: an Earth holds numbers up to 9223372036854775807\nhint: a Heartstone holds a whole number of any size")
eq("trace's own line is not a message", #d.parse("weave trace: 1 definition(s) left out; the rest is below\n", "/a/w.weave"), 0)

print("all ok")
