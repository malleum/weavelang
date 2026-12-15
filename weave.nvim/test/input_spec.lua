-- The parts of the plugin that decide which input a program is traced against,
-- and that read `weave verbs`, as logic: no editor, a file system that is a
-- table, and the handful of `vim.*` functions the modules touch stood in for,
-- exactly as test/aoc_spec.lua does.
--
-- weave.nvim/aoc_test.go runs this when a Lua is on PATH.
-- Run from the plugin root: lua5.1 test/input_spec.lua
package.path = "lua/?.lua;" .. package.path

-- FILES is the whole of the disk: path -> size.
local FILES = {}

local function glob_to_pattern(glob)
  return "^" .. glob:gsub("[%.%-%+%(%)%[%]%^%$%%]", "%%%0"):gsub("%*", "[^/]*") .. "$"
end

vim = {
  fs = {
    dirname = function(p) return (p:gsub("/[^/]*$", "")) end,
    basename = function(p) return (p:gsub("^.*/", "")) end,
  },
  gsplit = function(s, sep) return string.gmatch(s .. sep, "(.-)" .. sep) end,
  trim = function(s) return (s:gsub("^%s+", ""):gsub("%s+$", "")) end,
  uv = {
    fs_stat = function(path)
      if FILES[path] then return { type = "file", size = FILES[path] } end
      return nil
    end,
    fs_scandir = function(dir)
      local names = {}
      for path in pairs(FILES) do
        if vim.fs.dirname(path) == dir then names[#names + 1] = vim.fs.basename(path) end
      end
      table.sort(names)
      return { names = names, at = 0 }
    end,
    fs_scandir_next = function(it)
      it.at = it.at + 1
      if it.names[it.at] then return it.names[it.at], "file" end
      return nil
    end,
  },
  fn = {
    glob = function(pattern)
      local out, want = {}, glob_to_pattern(pattern)
      for path in pairs(FILES) do
        if path:match(want) then out[#out + 1] = path end
      end
      table.sort(out)
      return out
    end,
  },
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
  api = {
    nvim_create_namespace = function() return 1 end,
  },
}

local trace = require("weave.trace")
local verbs = require("weave.verbs")

local function eq(what, got, want)
  if tostring(got) ~= tostring(want) then
    print("FAIL " .. what .. ": got " .. tostring(got) .. ", want " .. tostring(want))
    os.exit(1)
  end
  print("ok   " .. what)
end

-- `./in` is the input. Not the largest file: the sample is beside it, and so
-- is the problem text, which is bigger than either.
FILES = { ["/a/in"] = 500, ["/a/test"] = 20, ["/a/problem.md"] = 9000, ["/a/pt1.weave"] = 300 }
eq("in is the input", trace.input_for("/a"), "/a/in")
eq("and it says so", trace.input_kind("/a"), "in")

-- Switched to the sample, and back.
eq("test switches to ./test", trace.choose_input("/a", "test"), "/a/test")
eq("which is then what is read", trace.input_for("/a"), "/a/test")
eq("and it says so", trace.input_kind("/a"), "test")
eq("an answer is still worked out from the real input", trace.real_input_for("/a"), "/a/in")
eq("in switches back", trace.choose_input("/a", "in"), "/a/in")
eq("which is then what is read", trace.input_for("/a"), "/a/in")

-- The toggle is those two, in turn.
eq("toggle goes to the sample", trace.toggle_input("/a"), "/a/test")
eq("and back", trace.toggle_input("/a"), "/a/in")
eq("and to the sample again", trace.toggle_input("/a"), "/a/test")
eq("and back again", trace.toggle_input("/a"), "/a/in")

-- With part two's own sample there, the toggle takes it in as a third stop.
FILES["/a/test2"] = 8
eq("toggle to the sample", trace.toggle_input("/a"), "/a/test")
eq("then part two's", trace.toggle_input("/a"), "/a/test2")
eq("and which is being read says so", trace.input_kind("/a"), "test2")
eq("then back to the input", trace.toggle_input("/a"), "/a/in")
FILES["/a/test2"] = nil

-- One directory's choice is its own: the day next door is not on its sample.
FILES["/b/in"], FILES["/b/test"] = 700, 30
trace.choose_input("/a", "test")
eq("the other directory still reads its input", trace.input_for("/b"), "/b/in")
trace.choose_input("/a", "in")

-- `test.txt` is the sample where there is no `test`; `test` wins where both are.
FILES = { ["/c/in"] = 500, ["/c/test.txt"] = 20 }
eq("test.txt is the sample", trace.choose_input("/c", "test"), "/c/test.txt")
FILES["/c/test"] = 10
eq("test before test.txt", trace.input_for("/c"), "/c/test")
trace.choose_input("/c", "in")

-- No sample: the switch says so and changes nothing.
FILES = { ["/d/in"] = 500 }
local got, why = trace.choose_input("/d", "test")
eq("no sample, no switch", got, nil)
eq("and it says which names it looked for", why, "no sample next to this program (looked for test, test.txt, example, example.txt, small, small.txt)")
eq("the input is still the input", trace.input_for("/d"), "/d/in")
got, why = trace.toggle_input("/d")
eq("the toggle does not switch either", got, nil)
eq("and the next toggle is not a switch back from nowhere", trace.input_kind("/d"), "in")

-- A sample that is deleted while it is in use: the real input, not nothing.
FILES = { ["/e/in"] = 500, ["/e/test"] = 20 }
trace.choose_input("/e", "test")
FILES["/e/test"] = nil
eq("a deleted sample falls back to the input", trace.input_for("/e"), "/e/in")
eq("and says it is reading the input", trace.input_kind("/e"), "in")
trace.choose_input("/e", "in")

-- One file named outright, relative to the program or not.
FILES = { ["/f/in"] = 500, ["/f/edge.txt"] = 5, ["/g/other"] = 7 }
eq("a file by name", trace.choose_input("/f", "edge.txt"), "/f/edge.txt")
eq("which is then what is read", trace.input_for("/f"), "/f/edge.txt")
eq("and it says which", trace.input_kind("/f"), "edge.txt")
eq("a file by path", trace.choose_input("/f", "/g/other"), "/g/other")
got, why = trace.choose_input("/f", "nothing.txt")
eq("a file that is not there", got, nil)
eq("says so", why, "no such file: /f/nothing.txt")
eq("and leaves the choice as it was", trace.input_for("/f"), "/g/other")
eq("the toggle from a named file goes back to the input", trace.toggle_input("/f"), "/f/in")

-- No `in`: what was done before there was one name for it — the largest file
-- that looks like an input. The sample is never it, however big.
FILES = { ["/h/input.txt"] = 500, ["/h/small.txt"] = 20, ["/h/test.txt"] = 9000, ["/h/pt1.weave"] = 99999 }
eq("no in: the largest input", trace.input_for("/h"), "/h/input.txt")
eq("and the sample is still the sample", trace.choose_input("/h", "test"), "/h/test.txt")
trace.choose_input("/h", "in")
FILES = { ["/i/test"] = 20, ["/i/pt1.weave"] = 300 }
eq("only a sample: no input", trace.input_for("/i"), nil)
FILES = { ["/j/data"] = 20, ["/j/pt1.weave"] = 300, ["/j/.hidden"] = 900 }
eq("no usual name: anything that is not source or hidden", trace.input_for("/j"), "/j/data")
FILES = { ["/k/pt1.weave"] = 300 }
eq("nothing at all", trace.input_for("/k"), nil)
got, why = trace.choose_input("/k", "in")
eq("and switching to it says so", why, "no input file found next to this program")

-- `weave verbs`, read back.
local out = table.concat({
  "",
  "Sequences",
  "  sift :: (a -> Spirit) -> Thread a -> Thread a",
  "    filter — sift test xs: the elements test answers Light to, in order. `sift even [1 2 3 4]` is `[2 4]`",
  "  cull :: (a -> Spirit) -> Thread a -> Thread a",
  "    reject, filterfalse — cull test xs: the elements test answers Shadow to",
  "",
  "Input",
  "  Source :: Air",
  "    stdin, read all input — the whole of standard input, read once, as text",
  "",
  "3 of 292 built-ins",
  "",
}, "\n")
local entries = verbs.parse(out)
eq("three verbs", #entries, 3)
eq("the first one's name", entries[1].name, "sift")
eq("its type", entries[1].type, "(a -> Spirit) -> Thread a -> Thread a")
eq("its group", entries[1].group, "Sequences")
eq("what it does starts with the name it has elsewhere", entries[1].doc:sub(1, 6), "filter")
eq("a value has a type with no arrow", entries[3].type, "Air")
eq("and its own group", entries[3].group, "Input")
eq("the count is not a group", entries[3].name, "Source")
eq("names, sorted", table.concat(verbs.names(entries), " "), "Source cull sift")
eq("names starting with what was typed", table.concat(verbs.names(entries, "s"), " "), "sift")
eq("nothing matched is no entries", #verbs.parse('no built-in matches "zzz"\n'), 0)
eq("the window's title is the search", verbs.title("filter map"), "weave verbs: filter map")
eq("or just what it is", verbs.title(""), "weave verbs")

print("all ok")
