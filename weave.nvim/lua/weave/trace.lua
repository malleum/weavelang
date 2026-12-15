-- Ghost text showing what every definition in the buffer evaluated to.
--
-- It runs `weave trace` over the program with `./in` on stdin — or the sample
-- beside it, when that has been asked for — and puts each record at the end of
-- the line it came from.
-- That is the whole idea: the answer to "what is in `nums` right now" should
-- be on the screen, not something you go and print.

require("weave.compat")

local M = {}

local config = require("weave.config")

local ns = vim.api.nvim_create_namespace("weave-trace")

-- enabled is per buffer, so one file can be left running while another is not.
local enabled = {}

--- clear removes the ghost text from a buffer.
function M.clear(buf)
  if vim.api.nvim_buf_is_valid(buf) then
    vim.api.nvim_buf_clear_namespace(buf, ns, 0, -1)
  end
end

-- which is per directory: "test" where the sample has been asked for, a path
-- where one file has been named outright, and nothing at all for the real
-- input. A directory rather than a buffer, because part one and part two of a
-- day are two files reading one input.
local which = {}

local function is_file(path)
  local stat = vim.uv.fs_stat(path)
  return stat ~= nil and stat.type == "file"
end

--- test_input_for finds the sample input beside a program: the first of the
--- configured names that is there.
---@param dir string
---@return string|nil
function M.test_input_for(dir)
  for _, name in ipairs(config.get().test_inputs or {}) do
    if is_file(dir .. "/" .. name) then
      return dir .. "/" .. name
    end
  end
  return nil
end

--- real_input_for finds the real input beside a program: `./in`, and failing
--- that the largest file there that looks like an input and is not the sample.
--- Advent of Code inputs sit next to the program, and before there was one
--- name for them the real one was always the big one.
---@param dir string
---@return string|nil
function M.real_input_for(dir)
  local cfg = config.get()
  if cfg.input and cfg.input ~= "" and is_file(dir .. "/" .. cfg.input) then
    return dir .. "/" .. cfg.input
  end

  local sample = {}
  for _, name in ipairs(cfg.test_inputs or {}) do
    sample[dir .. "/" .. name] = true
  end

  local best, best_size = nil, -1
  local function consider(path)
    if sample[path] then
      return
    end
    local stat = vim.uv.fs_stat(path)
    if not stat or stat.type ~= "file" then
      return
    end
    if stat.size > best_size then
      best, best_size = path, stat.size
    end
  end

  for _, pattern in ipairs(cfg.input_patterns) do
    for _, path in ipairs(vim.fn.glob(dir .. "/" .. pattern, false, true)) do
      consider(path)
    end
  end
  if best then
    return best
  end

  -- Nothing matched the usual names, so fall back to anything in the directory
  -- that is not source and not hidden.
  local entries = vim.uv.fs_scandir(dir)
  if not entries then
    return nil
  end
  while true do
    local name, kind = vim.uv.fs_scandir_next(entries)
    if not name then
      break
    end
    if kind == "file" and not name:match("^%.") and not name:match("%.weave$") then
      consider(dir .. "/" .. name)
    end
  end
  return best
end

--- input_for finds the file to feed the program: the real input, unless this
--- directory has been switched to its sample or to a file named outright.
---
--- A sample that has since been deleted falls back to the real input rather
--- than to nothing: ghost text that goes blank says the program broke.
---@param dir string
---@return string|nil
function M.input_for(dir)
  local chosen = which[dir]
  if chosen == "test" then
    return M.test_input_for(dir) or M.real_input_for(dir)
  end
  if chosen and is_file(chosen) then
    return chosen
  end
  return M.real_input_for(dir)
end

--- input_kind names what a directory is reading, for a message or a
--- statusline: "in", "test", or the name of the file chosen.
---@param dir string
---@return string
function M.input_kind(dir)
  local chosen = which[dir]
  if chosen == "test" and M.test_input_for(dir) then
    return "test"
  end
  if chosen and chosen ~= "test" and is_file(chosen) then
    return vim.fs.basename(chosen)
  end
  return "in"
end

--- choose_input points a directory at its real input ("in"), at its sample
--- ("test"), or at one file, and answers the file that now is — or nil and a
--- sentence saying why not, with nothing changed.
---@param dir string
---@param what string  "in", "test", or a path
---@return string|nil, string|nil
function M.choose_input(dir, what)
  if what == nil or what == "" or what == "in" then
    which[dir] = nil
    local real = M.real_input_for(dir)
    if not real then
      return nil, "no input file found next to this program"
    end
    return real
  end
  if what == "test" then
    local sample = M.test_input_for(dir)
    if not sample then
      local names = table.concat(config.get().test_inputs or {}, ", ")
      return nil, "no sample next to this program (looked for " .. names .. ")"
    end
    which[dir] = "test"
    return sample
  end
  local path = what
  if not path:match("^/") then
    path = dir .. "/" .. path
  end
  if not is_file(path) then
    return nil, "no such file: " .. path
  end
  which[dir] = path
  return path
end

--- toggle_input swaps a directory between its real input and its sample.
---@param dir string
---@return string|nil, string|nil
function M.toggle_input(dir)
  if which[dir] == nil then
    return M.choose_input(dir, "test")
  end
  -- Part two's own sample is the next stop when there is one: the three
  -- inputs of a day go round in the order the day uses them.
  local test2 = dir .. "/" .. config.get().aoc.test2_name
  if which[dir] == "test" and is_file(test2) then
    return M.choose_input(dir, test2)
  end
  return M.choose_input(dir, "in")
end

--- parse turns `weave trace` output into records.
---@param out string
---@return table[]
local function parse(out)
  local records = {}
  for line in vim.gsplit(out, "\n", { plain = true }) do
    local lnum, name, value = line:match("^(%d+)\t([^\t]*)\t(.*)$")
    if lnum then
      records[#records + 1] = {
        lnum = tonumber(lnum),
        name = name,
        value = value,
      }
    end
  end
  return records
end

-- The check marks' colours, for anyone not calling setup(). `default` leaves
-- a colour scheme's own choice alone.
if vim.api.nvim_set_hl then
  vim.api.nvim_set_hl(0, "WeaveTraceOk", { link = "DiagnosticOk", default = true })
  vim.api.nvim_set_hl(0, "WeaveTraceBad", { link = "DiagnosticError", default = true })
end

--- answers picks the records that are answers out of a trace: for each bare
--- chain in the file, the record on the last line it reaches, which is the
--- value the whole chain comes to. A chain written over several lines has a
--- record on each, and so does a definition, so the lines themselves are what
--- say which record is an answer. `out[1]` is part one, `out[2]` part two,
--- and either is missing when its chain did not finish.
---@param records table[]
---@param lines string[] the program
---@return table<integer, table>
function M.answers(records, lines)
  local out = {}
  for k, chain in ipairs(require("weave.aoc").chains(lines)) do
    for _, rec in ipairs(records) do
      if rec.name == "" and rec.lnum >= chain.first and rec.lnum <= chain.last
          and (not out[k] or rec.lnum > out[k].lnum) then
        out[k] = rec
      end
    end
  end
  return out
end

local function mark(rec, text, ok)
  rec.marks = rec.marks or {}
  rec.marks[#rec.marks + 1] = { text, ok and "WeaveTraceOk" or "WeaveTraceBad" }
end

--- mark_examples puts the answer an example should give beside the answer the
--- program gave, when the program is reading that example. The bare chains are
--- the answers, in order — the first is part one — and `expect` is what
--- :AocProblem read out of the problem, so with the sample on screen each part
--- reads `= 142 ✓` or `= 140 ✗ 142`, and a wrong part one is seen on the save
--- that made it wrong rather than on a submission. Part two is checked against
--- `test2` when it has its own sample, and so is not marked while `test` is
--- the one being read.
---@param dir string
---@param input string|nil the file the program read
---@param records table[] each answer gains `marks`
---@return integer[] the parts that were marked
function M.mark_examples(dir, input, records, lines)
  local marked = {}
  if not input then
    return marked
  end
  local aoc = require("weave.aoc")
  local expect = aoc.read_expect(dir)
  local answers = M.answers(records, lines)
  for part = 1, 2 do
    local rec, want = answers[part], expect[part]
    if rec and want and aoc.example_input_for(dir, part) == input then
      marked[#marked + 1] = part
      if rec.value == want.answer then
        mark(rec, " ✓", true)
      else
        mark(rec, (" ✗ %s%s"):format(want.answer, want.sure and "" or "?"), false)
      end
    end
  end
  return marked
end

--- mark_accepted says, on the real input, whether a part already solved still
--- gives the answer that solved it: `★` when it does, and the old answer when
--- it does not — which is the thing to watch while making a solution faster.
---@param dir string
---@param input string|nil
---@param records table[]
function M.mark_accepted(dir, input, records, lines)
  if not input or input ~= M.real_input_for(dir) then
    return
  end
  local aoc = require("weave.aoc")
  local p = aoc.puzzle_of(dir .. "/x")
  if not p then
    return
  end
  local accepted = aoc.accepted(p)
  local answers = M.answers(records, lines)
  for part = 1, 2 do
    local rec, known = answers[part], accepted[part]
    if rec and known then
      if rec.value == known then
        mark(rec, " ★", true)
      else
        mark(rec, (" ✗ solved with %s"):format(known), false)
      end
    end
  end
end

--- mark_example_runs puts each part's verdict on its example beside its
--- answer on the real input, from what aoc.run_examples found.
---@param records table[]
---@param results table<integer, { got: string|nil, err: string|nil }>
---@param expect table<integer, { answer: string, sure: boolean }>
function M.mark_example_runs(records, lines, results, expect)
  local answers = M.answers(records, lines)
  for part = 1, 2 do
    local rec, r, want = answers[part], results[part], expect[part]
    -- A program that does not compile has its errors on the lines that
    -- caused them; saying so again beside each answer is noise.
    if rec and r and want and not r.compile then
      if r.err then
        mark(rec, "  ex ⊠ " .. r.err, false)
      elseif r.got == want.answer then
        mark(rec, "  ex ✓", true)
      else
        mark(rec, ("  ex %s ✗ %s%s"):format(r.got or "nothing", want.answer, want.sure and "" or "?"), false)
      end
    end
  end
end

--- render puts one piece of virtual text at the end of each traced line, and
--- after it whatever marks the checks left: ✓ and ★ in one colour, ✗ in
--- another.
local function render(buf, records)
  M.clear(buf)
  if not vim.api.nvim_buf_is_valid(buf) then
    return
  end
  local cfg = config.get()
  local last = vim.api.nvim_buf_line_count(buf)

  for _, rec in ipairs(records) do
    if rec.lnum >= 1 and rec.lnum <= last then
      local text = rec.value
      if #text > cfg.max_width then
        text = text:sub(1, cfg.max_width - 1) .. "…"
      end
      local chunks = { { cfg.prefix .. text, cfg.highlight } }
      for _, m in ipairs(rec.marks or {}) do
        chunks[#chunks + 1] = m
      end
      vim.api.nvim_buf_set_extmark(buf, ns, rec.lnum - 1, 0, {
        virt_text = chunks,
        virt_text_pos = "eol",
        hl_mode = "combine",
      })
    end
  end
end

--- blocks_in finds the ```weave fences in a Markdown buffer.
---
--- Each is its own program, so each is traced on its own and its records are
--- shifted down to where the block sits. This is the same extraction the
--- language server does, and for the same reason: the file is Markdown, but
--- the code in it is Weave.
---@param buf integer
---@return table[] each { start = 0-based line of the first line of code, src = string }
function M.blocks_in(buf)
  local lines = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
  local out, i = {}, 1
  while i <= #lines do
    if vim.trim(lines[i]) == "```weave" then
      local j = i + 1
      while j <= #lines and vim.trim(lines[j]) ~= "```" do
        j = j + 1
      end
      if j > #lines then
        break
      end
      out[#out + 1] = {
        start = i, -- 0-based line of lines[i + 1]
        src = table.concat(vim.list_slice(lines, i + 1, j - 1), "\n") .. "\n",
      }
      i = j + 1
    else
      i = i + 1
    end
  end
  return out
end

--- source_for reads the input file the program should see, if there is one.
--- Exported because watching a function's calls runs the same program against
--- the same input; see calls.lua.
function M.source_for(dir)
  local input = M.input_for(dir)
  if not input then
    return ""
  end
  local f = io.open(input, "rb")
  if not f then
    return ""
  end
  local data = f:read("*a") or ""
  f:close()
  return data
end

--- trace_file runs `weave trace` over a path and hands the records back.
---
--- The limits are the compiler's, not this one's: `weave trace` marks the
--- definition that ran out of time or memory and traces the rest of the file
--- without it, which is only possible from inside. Killing the process here
--- would throw that away, so the timeout below is a backstop for a compiler
--- that hangs rather than a program that is slow — generous enough that the
--- compiler always gets to finish first.
local function trace_file(path, dir, stdin, offset, done)
  local cfg = config.get()
  local cmd = {
    cfg.cmd,
    "trace",
    "-timeout",
    cfg.timeout_ms .. "ms",
    "-memory",
    tostring(cfg.memory_mb),
    path,
  }
  vim.system(cmd, {
    stdin = stdin,
    cwd = dir,
    timeout = cfg.timeout_ms * 8,
  }, function(res)
    -- Records are read whatever the exit status: a run that stopped part way
    -- through still reported the lines it reached, and those are the ones being
    -- looked at.
    local records = parse(res.stdout or "")
    for _, rec in ipairs(records) do
      rec.lnum = rec.lnum + offset
    end
    done(records, res.stderr or "")
  end)
end

-- gen counts the runs of each buffer, so the answer to an older save that
-- arrives after a newer one is dropped rather than drawn over it.
local gen = {}

--- run_program traces a Weave file and, alongside, checks it: compile errors
--- and the error a run stopped on become diagnostics, and each part's answer
--- on the real input is marked with whether the example still comes out
--- right and whether a solved part still gives the answer that solved it.
---
--- Three processes at most — the trace, `weave check`, and the examples
--- compiled once and run — all at the same time, each drawing what it has as
--- soon as it has it.
function M.run_program(buf, file, dir, stdin)
  local cfg = config.get()
  local aoc = require("weave.aoc")
  local diagnostics = require("weave.diagnostics")
  local input = M.input_for(dir)
  gen[buf] = (gen[buf] or 0) + 1
  local mine = gen[buf]
  local function current()
    return gen[buf] == mine and vim.api.nvim_buf_is_valid(buf)
  end

  local records, results
  local expect = aoc.read_expect(dir)
  local function draw()
    if not records or not current() then
      return
    end
    for _, rec in ipairs(records) do
      rec.marks = nil
    end
    local lines = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
    local marked = M.mark_examples(dir, input, records, lines)
    M.mark_accepted(dir, input, records, lines)
    if results then
      for _, part in ipairs(marked) do
        results[part] = nil
      end
      M.mark_example_runs(records, lines, results, expect)
    end
    render(buf, records)
  end

  -- Diagnostics: compile errors from `weave check` unless a language server
  -- is reporting them, and the runtime error from the trace.
  local compile, runtime = nil, nil
  local want_compile = cfg.diagnostics and not diagnostics.lsp_attached(buf)
  local function show_diags()
    if not cfg.diagnostics or not current() then
      return
    end
    if runtime == nil or (want_compile and compile == nil) then
      return
    end
    local all = vim.list_extend(vim.list_extend({}, compile or {}), runtime)
    diagnostics.set(buf, all)
  end
  if want_compile then
    diagnostics.check(file, function(diags)
      compile = diags
      show_diags()
    end)
  end

  trace_file(file, dir, stdin, 0, function(recs, stderr)
    vim.schedule(function()
      records = recs
      runtime = diagnostics.parse(stderr, file)
      draw()
      show_diags()
    end)
  end)

  -- The examples, when tracing reads something else and there is an answer
  -- to hold them to.
  if cfg.aoc.check_on_save and next(expect) then
    local parts = {}
    for part = 1, 2 do
      if expect[part] and aoc.example_input_for(dir, part)
          and aoc.example_input_for(dir, part) ~= input then
        parts[#parts + 1] = part
      end
    end
    if #parts > 0 then
      aoc.run_examples(file, parts, function(res)
        results = res
        draw()
      end)
    end
  end
end

--- run traces a buffer and shows the result.
---
--- A file being edited does not compile most of the time, and `weave trace`
--- knows it: it leaves out the definitions the mistake reached and reports the
--- rest, at the lines they are on. So the ghost text stays put while a line is
--- being typed rather than blinking out on every keystroke. The error itself is
--- left to the language server, which is already reporting it in this window.
---@param buf integer|nil
function M.run(buf)
  buf = buf or vim.api.nvim_get_current_buf()
  local file = vim.api.nvim_buf_get_name(buf)
  if file == "" then
    return
  end
  local dir = vim.fs.dirname(file)
  local stdin = M.source_for(dir)

  if file:match("%.weave$") then
    M.run_program(buf, file, dir, stdin)
    return
  end

  if not file:match("%.mk?d$") and not file:match("%.markdown$") then
    return
  end

  -- Markdown: one program per fence, each written out and traced on its own.
  local blocks = M.blocks_in(buf)
  if #blocks == 0 then
    M.clear(buf)
    return
  end
  local all, left = {}, #blocks
  for _, b in ipairs(blocks) do
    local path = vim.fn.tempname() .. ".weave"
    local f = io.open(path, "w")
    if not f then
      left = left - 1
    else
      f:write(b.src)
      f:close()
      trace_file(path, dir, stdin, b.start, function(records)
        vim.list_extend(all, records)
        os.remove(path)
        left = left - 1
        if left == 0 then
          vim.schedule(function()
            render(buf, all)
          end)
        end
      end)
    end
  end
  if left == 0 then
    vim.schedule(function()
      render(buf, all)
    end)
  end
end

--- enabled_for reports whether a buffer is showing ghost text.
function M.enabled_for(buf)
  return enabled[buf] == true
end

--- attach turns tracing on for a buffer and runs it once.
function M.attach(buf)
  enabled[buf] = true
  M.run(buf)
end

--- detach turns it off and clears what is there.
function M.detach(buf)
  enabled[buf] = nil
  gen[buf] = (gen[buf] or 0) + 1
  M.clear(buf)
  require("weave.diagnostics").clear(buf)
end

function M.toggle(buf)
  buf = buf or vim.api.nvim_get_current_buf()
  if M.enabled_for(buf) then
    M.detach(buf)
  else
    M.attach(buf)
  end
end

--- rerun_dir traces again every buffer that is showing values and lives in a
--- directory, which is what changing that directory's input calls for: both
--- parts of a day are reading it.
---@param dir string
function M.rerun_dir(dir)
  for buf in pairs(enabled) do
    if vim.api.nvim_buf_is_valid(buf)
      and vim.fs.dirname(vim.api.nvim_buf_get_name(buf)) == dir then
      M.run(buf)
    end
  end
end

--- on_save is the autocommand hook: it only does work for buffers that asked.
function M.on_save(buf)
  if M.enabled_for(buf) then
    M.run(buf)
  end
end

return M
