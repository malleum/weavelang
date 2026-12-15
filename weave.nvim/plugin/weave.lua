-- Commands, registered whether or not setup() was called. `require` is cheap
-- and lazy here: nothing runs until a command does.

if vim.g.loaded_weave_nvim then
  return
end
vim.g.loaded_weave_nvim = true

-- Weave source, by extension. There is nothing else to go on: a Weave program
-- has no shebang and no header. Registering it here rather than in ftdetect/
-- means it works even where filetype detection scripts are not being sourced.
vim.filetype.add({ extension = { weave = "weave" } })

vim.api.nvim_create_user_command("WeaveTrace", function()
  require("weave.trace").attach(vim.api.nvim_get_current_buf())
end, { desc = "Show every definition's value as ghost text" })

vim.api.nvim_create_user_command("WeaveTraceOff", function()
  require("weave.trace").detach(vim.api.nvim_get_current_buf())
end, { desc = "Stop showing definition values" })

vim.api.nvim_create_user_command("WeaveTraceToggle", function()
  require("weave.trace").toggle(vim.api.nvim_get_current_buf())
end, { desc = "Toggle the definition-value ghost text" })

vim.api.nvim_create_user_command("WeaveCalls", function()
  require("weave.calls").show(vim.api.nvim_get_current_buf())
end, { desc = "Show what the enclosing function's names held, call by call" })

-- Which input a program is traced against. `./in` unless told otherwise, and
-- telling it otherwise is per directory, so both parts of a day follow.
--
--   :WeaveInput            say which file is being read
--   :WeaveInput test       the sample beside the program: ./test, or ./test.txt
--   :WeaveInput in         back to the real input
--   :WeaveInput other.txt  any one file
--   :WeaveInputToggle      swap between the real input and the sample
local function switch_input(change)
  local trace = require("weave.trace")
  local dir = vim.fs.dirname(vim.api.nvim_buf_get_name(0))
  local input, why = change(trace, dir)
  if not input then
    vim.notify("weave: " .. why, vim.log.levels.WARN)
    return
  end
  vim.notify("weave: tracing against " .. vim.fn.fnamemodify(input, ":t"), vim.log.levels.INFO)
  trace.rerun_dir(dir)
end

vim.api.nvim_create_user_command("WeaveInput", function(a)
  if a.args == "" then
    local file = vim.api.nvim_buf_get_name(0)
    local input = require("weave.trace").input_for(vim.fs.dirname(file))
    vim.notify(input and ("weave: tracing against " .. input)
      or "weave: no input file found next to this program", vim.log.levels.INFO)
    return
  end
  switch_input(function(trace, dir)
    return trace.choose_input(dir, a.args)
  end)
end, {
  nargs = "?",
  complete = function(arglead)
    local out = {}
    for _, name in ipairs({ "in", "test" }) do
      if name:sub(1, #arglead) == arglead then
        out[#out + 1] = name
      end
    end
    local dir = vim.fs.dirname(vim.api.nvim_buf_get_name(0))
    for _, path in ipairs(vim.fn.glob(dir .. "/" .. arglead .. "*", false, true)) do
      local name = vim.fn.fnamemodify(path, ":t")
      if vim.fn.isdirectory(path) == 0 and not name:match("%.weave$") and name ~= "in" and name ~= "test" then
        out[#out + 1] = name
      end
    end
    return out
  end,
  desc = "Say which input file tracing reads, or switch it: in, test, or a file",
})

vim.api.nvim_create_user_command("WeaveInputToggle", function()
  switch_input(function(trace, dir)
    return trace.toggle_input(dir)
  end)
end, { desc = "Swap tracing between the real input and the sample beside the program" })

-- The vocabulary, without leaving the editor. See lua/weave/verbs.lua.
vim.api.nvim_create_user_command("WeaveVerbs", function(a)
  local verbs = require("weave.verbs")
  if a.bang and a.args == "" then
    verbs.show_word()
  else
    verbs.show(a.args)
  end
end, {
  nargs = "*",
  bang = true,
  complete = function(arglead)
    return require("weave.verbs").complete(arglead)
  end,
  desc = "Search the built-in verbs by name or by meaning (! looks up the word under the cursor)",
})

-- One word's card, the puzzle cheat sheet, and the key that shows or hides
-- them. See lua/weave/docs.lua.
vim.api.nvim_create_user_command("WeaveDoc", function(a)
  local docs = require("weave.docs")
  if a.bang and a.args == "" then
    docs.lookup_cursor()
  else
    docs.lookup(a.args)
  end
end, {
  nargs = "?",
  bang = true,
  complete = function(arglead)
    return require("weave.docs").complete(arglead)
  end,
  desc = "A word's card — type, example, puzzles it is for — or the puzzle cheat sheet (! the word under the cursor)",
})

vim.api.nvim_create_user_command("WeaveDocToggle", function()
  require("weave.docs").toggle()
end, { desc = "Open the docs window on the word under the cursor (or where it was left), or close it" })

-- Advent of Code. Each works out which puzzle the current file is from the
-- directories above it, so none of them takes an argument.

vim.api.nvim_create_user_command("AocInput", function()
  require("weave.aoc").input()
end, { desc = "Fetch the puzzle input beside this program" })

vim.api.nvim_create_user_command("AocProblem", function(a)
  require("weave.aoc").problem(nil, { force = a.bang })
end, { bang = true, desc = "Show the day's problem in a split (! refetches)" })

-- A right answer refetches the problem on its own, so part two is there the
-- moment part one lands, and a window already showing it scrolls to it.
vim.api.nvim_create_user_command("AocSubmit", function(a)
  require("weave.aoc").submit(nil, a.bang)
end, { bang = true, desc = "Submit the answer for the part the cursor is in (! ignores the cooldown)" })

vim.api.nvim_create_user_command("AocTime", function()
  require("weave.aoc").time()
end, { desc = "What has been answered, and how long until another may be sent" })

-- :AocProblem saves the worked example beside the program as `test` (and
-- `test2` when part two has its own) with the answers the text gives in
-- `expect`. This runs the program on them.
vim.api.nvim_create_user_command("AocCheck", function(a)
  require("weave.aoc").check(nil, tonumber(a.args))
end, { nargs = "?", desc = "Run the program on the example and compare with the answer the problem gives (1 or 2 for one part)" })

-- A day at a time. Makes the folder and a first program when they are not
-- there, fetches the input and the problem, and waits for a puzzle that has
-- not opened yet: the files arrive the moment it does.
--
--   :AocDay            today's puzzle in December, the next day otherwise
--   :AocDay next|prev  the day after or before this one
--   :AocDay 5 [2019]   that day
vim.api.nvim_create_user_command("AocDay", function(a)
  require("weave.aoc").day(a.args)
end, {
  nargs = "*",
  complete = function() return { "next", "prev" } end,
  desc = "Open a day's program, making it and fetching its input and problem as needed",
})

-- When the problem walks through more than one example and the one saved was
-- not the one wanted: in problem.md, put the cursor in the right block (or
-- select lines) and save it as the sample for part one, or for part two with
-- an argument of 2. The answer it should give goes in with :AocExpect, from
-- the argument or the word under the cursor.
vim.api.nvim_create_user_command("AocSample", function(a)
  local first, last
  if a.range > 0 then
    first, last = a.line1, a.line2
  end
  require("weave.aoc").sample(tonumber(a.args) == 2 and 2 or 1, first, last)
end, { nargs = "?", range = true, desc = "Save the example block under the cursor (or the selection) as the sample: 1 or 2" })

vim.api.nvim_create_user_command("AocExpect", function(a)
  local part, answer = a.args:match("^%s*(%d)%s*(.-)%s*$")
  if not part then
    part, answer = "1", vim.trim(a.args)
  end
  require("weave.aoc").expect(tonumber(part) == 2 and 2 or 1, answer)
end, { nargs = "*", desc = "Set the answer a part's example gives: :AocExpect 1 142, or the word under the cursor" })
