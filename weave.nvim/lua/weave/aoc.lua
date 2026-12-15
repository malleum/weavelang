-- Advent of Code, from inside the editor.
--
-- Four things, and they are all the same shape: work out which puzzle this
-- file is, find the session cookie, ask the site, and put the answer where it
-- belongs.
--
--   :AocInput     fetch the input beside the program, once
--   :AocProblem   fetch the problem into a local Markdown file and show it
--   :AocSubmit    submit the chain the cursor is in
--   :AocTime      how long until another answer may be sent
--
-- The year and the day come from the directory the file is in, so a tree laid
-- out `.../2017/5/day5.weave` needs no configuration at all. The session
-- cookie is read from a file rather than a setting, because a setting ends up
-- committed and a cookie is a credential.
--
-- Every request goes through `curl` in the background. Nothing here blocks the
-- editor, and nothing here writes to a buffer other than the one it made.

local config = require("weave.config")

require("weave.compat")

local M = {}

-- ------------------------------------------------------------------ puzzle

--- puzzle_of works out which puzzle a path belongs to, by looking for a year
--- and a day among the directories above it.
---
--- A year is a four-digit number that could be one; a day is one or two digits
--- between 1 and 25. The nearest day wins, and the nearest year above it, so
--- `.../aoc/2017/05/pt2.weave` and `.../2017/day05/x.weave` both work.
---@param path string
---@return table|nil { year = integer, day = integer, dir = string }
function M.puzzle_of(path)
  if path == nil or path == "" then
    return nil
  end
  local dir = vim.fs.dirname(path)
  local parts = vim.split(vim.fs.normalize(dir), "/", { plain = true })

  local day, year
  for i = #parts, 1, -1 do
    local part = parts[i]
    if day == nil then
      local d = tonumber(part:match("^d?a?y?%-?_?(%d%d?)$") or part:match("^(%d%d?)$"))
      if d and d >= 1 and d <= 25 then
        day = d
      end
    end
    if day ~= nil and year == nil then
      local y = tonumber(part:match("^(%d%d%d%d)$"))
      if y and y >= 2015 and y <= 2100 then
        year = y
      end
    end
  end
  if day == nil or year == nil then
    return nil
  end
  return { year = year, day = day, dir = dir }
end

-- ------------------------------------------------------------------ session

--- session_file finds the file holding the session cookie: the configured
--- path if it is set, else `advent_of_code/.session` at the top of the
--- repository the file is in.
---@param from string
---@return string|nil
function M.session_file(from)
  local cfg = config.get().aoc
  if cfg.session_file and cfg.session_file ~= "" then
    return vim.fn.expand(cfg.session_file)
  end
  local git = vim.fs.find(".git", { path = from, upward = true, type = "directory" })[1]
    or vim.fs.find(".git", { path = from, upward = true, type = "file" })[1]
  if not git then
    return nil
  end
  return vim.fs.dirname(git) .. "/advent_of_code/.session"
end

--- session reads the cookie, or reports why it could not.
---@param from string
---@return string|nil, string|nil
function M.session(from)
  local path = M.session_file(from)
  if not path then
    return nil, "no .git above this file, so there is nowhere to look for a session cookie"
  end
  local f = io.open(path, "r")
  if not f then
    return nil, "no session cookie at " .. path
  end
  local text = f:read("*a") or ""
  f:close()
  text = vim.trim(text)
  if text == "" then
    return nil, path .. " is empty"
  end
  return text, nil
end

-- --------------------------------------------------------------------- http

--- request runs curl in the background and hands the body back.
---
--- The user agent names a person, because the site asks that automated
--- requests do; it is a setting for that reason and not for any other.
---@param opts table { url, session, post, from }
---@param done fun(body: string|nil, err: string|nil)
local function request(opts, done)
  local cfg = config.get().aoc
  local args = {
    "curl", "--silent", "--show-error", "--fail-with-body",
    "--max-time", tostring(math.floor(cfg.timeout_ms / 1000)),
    "--cookie", "session=" .. opts.session,
    "--user-agent", cfg.user_agent,
  }
  if opts.post then
    vim.list_extend(args, { "--data", opts.post })
  end
  table.insert(args, opts.url)

  vim.system(args, { text = true }, function(res)
    vim.schedule(function()
      if res.code ~= 0 then
        done(nil, vim.trim((res.stderr or "") .. " " .. (res.stdout or "")))
        return
      end
      done(res.stdout or "", nil)
    end)
  end)
end

local function url_for(p, tail)
  return string.format("%s/%d/day/%d%s", config.get().aoc.host, p.year, p.day, tail or "")
end

local function say(msg, level)
  vim.notify("aoc: " .. msg, level or vim.log.levels.INFO)
end

-- -------------------------------------------------------------------- input

--- input fetches the puzzle input into the program's own directory, once.
--- A file that is already there is left alone: the input never changes, and
--- asking twice is asking the site for something it already gave.
---@param path string|nil
---@param opts table|nil { quiet = boolean }
function M.input(path, opts)
  opts = opts or {}
  path = path or vim.api.nvim_buf_get_name(0)
  local p = M.puzzle_of(path)
  if not p then
    if not opts.quiet then
      say("cannot tell which puzzle this is: no year and day in the path", vim.log.levels.WARN)
    end
    return
  end
  local out = p.dir .. "/" .. config.get().aoc.input_name
  if vim.uv.fs_stat(out) then
    if not opts.quiet then
      say("the input is already at " .. vim.fs.basename(out))
    end
    return
  end

  local left = M.locked_for(p)
  if left > 0 then
    if not opts.quiet then
      say(("%d day %d opens in %s"):format(p.year, p.day, M.clock(left)), vim.log.levels.WARN)
    end
    return
  end

  local cookie, err = M.session(p.dir)
  if not cookie then
    if not opts.quiet then
      say(err, vim.log.levels.WARN)
    end
    return
  end

  say(string.format("fetching %d day %d…", p.year, p.day))
  request({ url = url_for(p, "/input"), session = cookie }, function(body, rerr)
    if not body then
      say("could not fetch the input: " .. rerr, vim.log.levels.ERROR)
      return
    end
    local f = io.open(out, "w")
    if not f then
      say("could not write " .. out, vim.log.levels.ERROR)
      return
    end
    f:write(body)
    f:close()
    say(string.format("%d day %d: %d bytes into %s", p.year, p.day, #body, vim.fs.basename(out)))
  end)
end

-- ------------------------------------------------------------------ problem

--- problem opens the day's text in a split on the right, without taking the
--- cursor out of the file being edited.
---
--- The first call fetches and saves it; every call after that reads the saved
--- copy, so the site is asked once however often the window is closed. Part two
--- only appears once part one is answered, so `force` fetches it again — which
--- is what a correct submission does for you.
---
--- opts:
---   force        fetch again even though the file is already there
---   only_if_open leave the window alone unless one is already showing it,
---                which is what a refetch after a correct answer wants: the
---                file is brought up to date either way, but nothing appears
---                on screen that was not there before
---   jump         a line to scroll the window to, if it holds one
---   quiet        say nothing on the way
---@param path string|nil
---@param opts table|boolean|nil  a boolean is read as `force`, as the command passes
function M.problem(path, opts)
  if type(opts) == "boolean" or opts == nil then
    opts = { force = opts or false }
  end
  path = path or vim.api.nvim_buf_get_name(0)
  local p = M.puzzle_of(path)
  if not p then
    if not opts.quiet then
      say("cannot tell which puzzle this is: no year and day in the path", vim.log.levels.WARN)
    end
    return
  end
  local out = p.dir .. "/" .. config.get().aoc.problem_name

  if vim.uv.fs_stat(out) and not opts.force then
    -- A copy saved before the fence was fixed is mended as it is opened, and
    -- the example in it saved, so the days already done get both too.
    local f = io.open(out, "r")
    local md = f and f:read("*a")
    if f then
      f:close()
    end
    if md then
      local mended = M.unwrap_fences(md)
      if mended ~= md then
        local w = io.open(out, "w")
        if w then
          w:write(mended)
          w:close()
        end
      end
      M.save_examples(p.dir, mended)
    end
    M.show(out, opts)
    return
  end

  local left = M.locked_for(p)
  if left > 0 then
    if not opts.quiet then
      say(("%d day %d opens in %s"):format(p.year, p.day, M.clock(left)), vim.log.levels.WARN)
    end
    return
  end

  local cookie, err = M.session(p.dir)
  if not cookie then
    -- The problem is readable without a cookie; only part two needs one.
    cookie = ""
    if not opts.quiet then
      say(err .. " — fetching part one only", vim.log.levels.WARN)
    end
  end

  request({ url = url_for(p), session = cookie }, function(body, rerr)
    if not body then
      say("could not fetch the problem: " .. rerr, vim.log.levels.ERROR)
      return
    end
    local md = M.to_markdown(body, p)
    local f = io.open(out, "w")
    if not f then
      say("could not write " .. out, vim.log.levels.ERROR)
      return
    end
    f:write(md)
    f:close()
    local wrote = M.save_examples(p.dir, md)
    if #wrote > 0 and not opts.quiet then
      say("from the example: " .. table.concat(wrote, ", "))
    end
    M.show(out, opts)
  end)
end

--- to_markdown pulls the article out of the page and renders it as text.
---
--- This is not a general HTML reader and does not try to be. Advent of Code
--- serves the same handful of tags every year, and the shape of them is stable
--- enough that a dozen substitutions read better than a dependency would.
---@param html string
---@param p table
---@return string
function M.to_markdown(html, p)
  -- Each part is an <article>, and a part already answered is followed by
  -- "Your puzzle answer was <code>…</code>" outside it. That line is kept:
  -- it is what tells a later save which answers are known to be right.
  local parts = {}
  local from = 1
  while true do
    local s, e = html:find("<article.-</article>", from)
    if not s then
      break
    end
    parts[#parts + 1] = html:sub(s, e)
    local upto = html:find("<article", e, true) or #html
    local known = html:sub(e, upto):match("Your puzzle answer was%s*<code>(.-)</code>")
    if known then
      parts[#parts + 1] = "<p>Your puzzle answer was <code>" .. known .. "</code>.</p>"
    end
    from = e + 1
  end
  local body = table.concat(parts, "\n")
  if body == "" then
    body = html
  end

  local entities = {
    ["&gt;"] = ">", ["&lt;"] = "<", ["&amp;"] = "&", ["&quot;"] = '"',
    ["&apos;"] = "'", ["&#39;"] = "'", ["&hellip;"] = "…", ["&mdash;"] = "—",
    ["&ndash;"] = "–", ["&nbsp;"] = " ", ["&eacute;"] = "é",
  }
  local function unescape(s)
    return (s:gsub("&[#%w]+;", function(e) return entities[e] or e end))
  end

  -- A block of sample input is `<pre><code>…</code></pre>`, and it has to be
  -- taken out whole before anything else touches it. Reading `<code>` first
  -- turned it into an inline span inside the fence, so the first line of every
  -- example began with a backtick and the last one was a lone backtick — and a
  -- `<em>` inside one, which the site uses to point at part of an example,
  -- would have become asterisks in what is meant to be pasted as input.
  -- So each block is set aside behind a placeholder (a control character no
  -- page holds), its tags stripped and its entities read, and put back last.
  local blocks = {}
  local function keep(inner)
    inner = inner:gsub("<[^>]+>", "")
    inner = unescape(inner):gsub("^\n+", ""):gsub("\n+$", "")
    blocks[#blocks + 1] = inner
    return "\n\1" .. #blocks .. "\1\n"
  end
  body = body:gsub("<pre[^>]*>%s*<code[^>]*>(.-)</code>%s*</pre>", keep)
  body = body:gsub("<pre[^>]*>(.-)</pre>", keep)

  body = body:gsub("<h2[^>]*>(.-)</h2>", "\n## %1\n")
  body = body:gsub("<em[^>]*class=\"star\"[^>]*>(.-)</em>", "**%1**")
  -- An answer in the text is a code span that is emphasised, written either
  -- way round. Both come out as bold code, which is what examples() looks for.
  body = body:gsub("<code><em>(.-)</em></code>", "**`%1`**")
  body = body:gsub("<em><code>(.-)</code></em>", "**`%1`**")
  body = body:gsub("<code>(.-)</code>", "`%1`")
  body = body:gsub("<em>(.-)</em>", "**%1**")
  body = body:gsub("<li>(.-)</li>", "\n- %1")
  body = body:gsub("<p>", "\n\n")
  body = body:gsub("<span[^>]*>", "")
  body = body:gsub("<a[^>]*>(.-)</a>", "%1")
  body = body:gsub("<[^>]+>", "")
  body = unescape(body)
  body = body:gsub("\n\1(%d+)\1\n", function(i)
    return "\n```\n" .. blocks[tonumber(i)] .. "\n```\n"
  end)

  body = body:gsub("\n\n\n+", "\n\n")
  return string.format("# Advent of Code %d, day %d\n\n%s\n\n---\n\n%s\n",
    p.year, p.day, vim.trim(body), url_for(p))
end

-- ----------------------------------------------------------------- examples

--- fenced lists the fenced blocks in a stretch of Markdown, each with where
--- it starts and ends and its text. A problem saved before the fence was fixed
--- has every block wrapped in a stray pair of backticks, the first on the
--- first line and the last on a line of its own; those are taken off here, so
--- the days already on disk read the same as the ones fetched from now on.
---@param md string
---@return table[] { at = integer, stop = integer, text = string }
local function fenced(md)
  local out = {}
  local from = 1
  while true do
    local s, e, text = md:find("\n```\n(.-)\n```", from)
    if not s then
      break
    end
    if text:sub(1, 1) == "`" and text:sub(-1) == "`" then
      text = text:sub(2, -2):gsub("\n$", "")
    end
    out[#out + 1] = { at = s, stop = e, text = text }
    from = e + 1
  end
  return out
end

--- unwrap_fences takes the stray backticks out of the blocks of a problem
--- saved before the fence was fixed, so the copy on disk reads as it should.
--- A problem saved since has none, and comes back unchanged.
---@param md string
---@return string
function M.unwrap_fences(md)
  return (md:gsub("\n```\n(.-)\n```", function(text)
    if text:sub(1, 1) == "`" and text:sub(-1) == "`" then
      text = text:sub(2, -2):gsub("\n$", "")
    end
    return "\n```\n" .. text .. "\n```"
  end))
end

--- answer_in finds the answer a part's text gives for its example: the last
--- code span set in bold, written either way round, before the question that
--- ends the part. An older year often does not set it in bold, and then it is
--- the last code span that is a single word, since an answer is one number or
--- one word and the spans around it are often whole states of the example.
--- The second result says which: true when the site set it in bold, which it
--- does to mean "this is the answer", false when it is a guess from position.
---@param text string
---@return string|nil, boolean
local function answer_in(text)
  -- The question is the last paragraph; the answer is above it.
  local cut = text:find("\n[^\n]*%?[^\n]*%s*$")
  if cut then
    text = text:sub(1, cut)
  end
  -- Code spans are walked in order so that each opening backtick is paired
  -- with its own closing one; matching a pattern across the whole text would
  -- pair the end of one span with the start of the next.
  local bold
  local from = 1
  while true do
    local s, e, span = text:find("`([^`\n]+)`", from)
    if not s then
      break
    end
    if text:sub(s - 2, s - 1) == "**" and text:sub(e + 1, e + 2) == "**" then
      bold = span
    else
      -- And emphasis inside a span counts too: the site writes a worked sum
      -- as `0*3 + 6*4 = <em>24</em>`, bolding the part that is the answer.
      local inner = span:match("%*%*([^*]+)%*%*%s*$")
      if inner then
        bold = inner
      end
    end
    from = e + 1
  end
  if bold then
    return vim.trim(bold), true
  end
  -- Without bold, the answer is the first one-word code span in the last
  -- paragraph that has any: "a total of `6` programs are in this group; all
  -- but program `1`", "the process now takes `10` steps, and the offset values
  -- … are left as `2 3 2 3 -1`".
  local found
  for para in (text .. "\n\n"):gmatch("(.-)\n\n") do
    for a in para:gmatch("`([^`\n]+)`") do
      a = vim.trim((a:gsub("%*%*", "")))
      -- A sum written out, `0*3 + 6*4 = 24`, ends in its answer.
      a = a:match("=%s*([^%s=]+)$") or a
      if not a:find("%s") then
        found = a
        break
      end
    end
  end
  return found, false
end

--- introduces_input says whether the paragraph that ends a stretch of text is
--- the site handing over a sample input: "For example, suppose you've recorded
--- the following:", "For example, consider the following list of jump
--- offsets:", or a bare "For example:". The wording has held since 2015. A
--- paragraph that points back at "the example above" is about to show what
--- the old example does, not give a new one.
---@param before string the text up to the block
---@return boolean
function M.introduces_input(before)
  local para = before:match("([^\n]+)\n*$")
  if not para then
    return false
  end
  local low = para:lower()
  if not low:find("example") or low:find("above") or low:find("earlier") then
    return false
  end
  for _, says in ipairs({ "following", "these", "here is", "example input" }) do
    if low:find(says, 1, true) then
      return true
    end
  end
  return low:find("^%s*for example[,:]?%s*$") ~= nil
end

--- examples reads the worked example out of a problem: for each part, the
--- sample input the text walks through and the answer it says that input
--- gives. Either may be missing — some days have no block of input, and part
--- two usually reuses part one's, which is left nil rather than repeated.
---
--- The sample input is the first block that introduces_input says is one. Most
--- blocks in a problem are not: they are a grid drawn to explain the rules, a
--- log of the example being worked, a table of states. Picking one of those
--- would write a `test` that does not parse, so a day with no block clearly
--- introduced as input gets no `test` at all, and no answers either, since an
--- answer with nothing to check it against is no use.
---@param md string the Markdown to_markdown made, or an older problem.md
---@return table[] { [1] = { input, answer, sure }, [2] = { input, answer, sure } }
function M.examples(md)
  -- The answers to the real puzzle are not the example's, and in a year
  -- that does not set the example's answer in bold they would be taken for it.
  md = "\n" .. md:gsub("\nYour puzzle answer was `[^`\n]*`%.?", "")
  local two = md:find("\n## %-%-%- Part Two %-%-%-")
  local texts = { two and md:sub(1, two) or md, two and md:sub(two) or nil }
  local parts = {}
  for i, text in ipairs(texts) do
    local input, after
    for _, b in ipairs(fenced(text)) do
      if M.introduces_input(text:sub(1, b.at)) then
        input, after = b.text, b.stop
        break
      end
    end
    -- The answer comes after the input it is the answer for, and is only
    -- worth having when there is an input to check it on: part two's own, or
    -- part one's.
    local answer, sure
    if input or (i == 2 and parts[1].input) then
      answer, sure = answer_in(after and text:sub(after) or text)
    end
    parts[i] = { input = input, answer = answer, sure = sure or false }
  end
  return parts
end

--- read_expect reads the answers the examples give, as `save_examples` wrote
--- them: one line per part, `1: 142` for an answer the site set in bold and
--- `1?: 142` for one guessed from where it stood in the text. Edit the file to
--- correct a guess, and drop the `?` to say you are sure of it.
---@param dir string
---@return table<integer, { answer: string, sure: boolean }>
function M.read_expect(dir)
  local out = {}
  local f = io.open(dir .. "/" .. config.get().aoc.expect_name, "r")
  if not f then
    return out
  end
  for line in f:lines() do
    local part, guess, answer = line:match("^%s*(%d)%s*(%??)%s*:%s*(.-)%s*$")
    if part and answer ~= "" then
      out[tonumber(part)] = { answer = answer, sure = guess == "" }
    end
  end
  f:close()
  return out
end

local function write_file(path, text)
  local f = io.open(path, "w")
  if not f then
    return false
  end
  f:write(text)
  f:close()
  return true
end

local function exists(path)
  return vim.uv.fs_stat(path) ~= nil
end

--- save_examples writes what `examples` found beside the program: part one's
--- sample as `test`, part two's as `test2` when it has one of its own, and the
--- answers they should give as `expect`. A sample already there is yours and
--- is never overwritten; `expect` is the site's and is brought up to date, so
--- part two's answer arrives with part two.
---@param dir string
---@param md string
---@return string[] the files written
function M.save_examples(dir, md)
  local cfg = config.get()
  local ex = M.examples(md)
  local wrote = {}
  local test = (cfg.test_inputs or { "test" })[1]
  local has_test = false
  for _, name in ipairs(cfg.test_inputs or {}) do
    has_test = has_test or exists(dir .. "/" .. name)
  end
  if ex[1] and ex[1].input and not has_test then
    if write_file(dir .. "/" .. test, ex[1].input .. "\n") then
      wrote[#wrote + 1] = test
    end
  end
  local test2 = cfg.aoc.test2_name
  if ex[2] and ex[2].input and (not ex[1] or ex[2].input ~= ex[1].input)
      and not exists(dir .. "/" .. test2) then
    if write_file(dir .. "/" .. test2, ex[2].input .. "\n") then
      wrote[#wrote + 1] = test2
    end
  end
  -- An answer you have settled yourself, by dropping the `?` or with
  -- :AocExpect, stays: the text is only read again to fill in what is
  -- missing or to replace a guess with an answer the site set in bold.
  local have = M.read_expect(dir)
  local want = {}
  for part = 1, 2 do
    local new = ex[part] and ex[part].answer and { answer = ex[part].answer, sure = ex[part].sure }
    local old = have[part]
    if old and (old.sure or not (new and new.sure)) then
      want[part] = old
    else
      want[part] = new
    end
  end
  if want[1] or want[2] then
    if M.write_expect(dir, want) then
      wrote[#wrote + 1] = cfg.aoc.expect_name
    end
  end
  return wrote
end

--- write_expect writes the example answers back in the form read_expect
--- reads, and reports whether the file changed.
---@param dir string
---@param want table<integer, { answer: string, sure: boolean }>
---@return boolean
function M.write_expect(dir, want)
  local lines = {}
  for part = 1, 2 do
    if want[part] then
      lines[#lines + 1] = ("%d%s: %s"):format(part, want[part].sure and "" or "?", want[part].answer)
    end
  end
  local text = table.concat(lines, "\n") .. "\n"
  local path = dir .. "/" .. config.get().aoc.expect_name
  local f = io.open(path, "r")
  local old = f and f:read("*a")
  if f then
    f:close()
  end
  return old ~= text and write_file(path, text)
end

--- show opens a file in a vertical split on the right and puts the cursor
--- back where it was. Reusing a window that already holds the file means
--- running the command twice does not stack splits.
---
--- `opts.only_if_open` stops it opening one at all, and `opts.jump` scrolls a
--- window that is already there to the first line holding that text — which is
--- how part two lands in view the moment part one is answered.
---@param file string
---@param opts table|nil
function M.show(file, opts)
  opts = opts or {}
  local here = vim.api.nvim_get_current_win()
  for _, win in ipairs(vim.api.nvim_list_wins()) do
    local name = vim.api.nvim_buf_get_name(vim.api.nvim_win_get_buf(win))
    if name == file then
      vim.api.nvim_win_call(win, function() vim.cmd("edit!") end)
      if opts.jump then
        M.jump_to(win, opts.jump)
      end
      vim.api.nvim_set_current_win(here)
      return
    end
  end
  if opts.only_if_open then
    return
  end
  vim.cmd("botright vsplit " .. vim.fn.fnameescape(file))
  vim.wo.wrap = true
  vim.wo.linebreak = true
  vim.bo.filetype = "markdown"
  if opts.jump then
    M.jump_to(vim.api.nvim_get_current_win(), opts.jump)
  end
  vim.api.nvim_set_current_win(here)
end

--- jump_to puts a window's cursor on the first line holding `text`, and that
--- line at the top, so what has just appeared is what you are looking at.
---@param win integer
---@param text string
function M.jump_to(win, text)
  local buf = vim.api.nvim_win_get_buf(win)
  local lnum = M.line_holding(vim.api.nvim_buf_get_lines(buf, 0, -1, false), text)
  if not lnum then
    return
  end
  vim.api.nvim_win_set_cursor(win, { lnum, 0 })
  vim.api.nvim_win_call(win, function() vim.cmd("normal! zt") end)
end

--- line_holding is the 1-based line number of the first line containing text,
--- or nil. Split out so the search is testable without an editor.
---@param lines string[]
---@param text string
---@return integer|nil
function M.line_holding(lines, text)
  for i, line in ipairs(lines) do
    if line:find(text, 1, true) then
      return i
    end
  end
  return nil
end

-- ------------------------------------------------------------------- submit

--- part_at decides which part the cursor is in, by counting the bare
--- expressions above it.
---
--- A Weave file for a day is one binding for the input and one bare chain per
--- part, so the first bare chain is part one and the second is part two.
--- Anything past the second is part two as well, since there are only two.
---@param buf integer
---@param lnum integer 1-based
---@return integer
function M.part_at(buf, lnum)
  local lines = vim.api.nvim_buf_get_lines(buf, 0, lnum, false)
  return math.min(math.max(#M.chains(lines), 1), 2)
end

--- chains finds the bare chains in a Weave file — the answers — as the lines
--- each spans: from its first line in column zero down through the indented
--- lines that continue it. The first is part one and the second part two.
---@param lines string[]
---@return table[] each { first = integer, last = integer }, 1-based
function M.chains(lines)
  local out, cur = {}, nil
  for i, line in ipairs(lines) do
    if line ~= "" and not line:match("^%s") then
      cur = nil
      -- A definition has an `is` or a `::` at the top level; anything else
      -- starting in column zero is an answer, `Source through …` included.
      if not line:match("^#") and not line:match("%f[%w]is%f[%W]")
          and not line:match("::") then
        cur = { first = i, last = i }
        out[#out + 1] = cur
      end
    elseif cur and line:match("^%s+%S") and not line:match("^%s*#") then
      cur.last = i
    end
  end
  return out
end

--- answer_at runs the program and takes the answer belonging to the part the
--- cursor is in. `weave run` prints one line per bare chain, in order.
---@param buf integer
---@param part integer
---@param done fun(answer: string|nil, err: string|nil)
local function answer_at(buf, part, done)
  local cfg = config.get()
  local file = vim.api.nvim_buf_get_name(buf)
  local trace = require("weave.trace")
  -- The real input, whatever the buffer is being traced against: an answer
  -- worked out from the sample is not one to send.
  local input = trace.real_input_for(vim.fs.dirname(file))
  local stdin = input and table.concat(vim.fn.readfile(input, "b"), "\n") or nil

  vim.system({ cfg.cmd, "run", file }, {
    stdin = stdin,
    cwd = vim.fs.dirname(file),
    timeout = cfg.timeout_ms,
  }, function(res)
    vim.schedule(function()
      if res.code ~= 0 then
        done(nil, vim.trim(res.stderr or "the program did not run"))
        return
      end
      local out = {}
      for line in vim.gsplit(res.stdout or "", "\n", { plain = true }) do
        if vim.trim(line) ~= "" then
          out[#out + 1] = vim.trim(line)
        end
      end
      if #out < part then
        done(nil, string.format("the program printed %d answer(s), so there is no part %d", #out, part))
        return
      end
      done(out[part], nil)
    end)
  end)
end

-- -------------------------------------------------------------------- check

--- example_input_for finds the sample a part is checked on: part two's own
--- when it has one, and part one's otherwise.
---@param dir string
---@param part integer
---@return string|nil
function M.example_input_for(dir, part)
  if part == 2 then
    local own = dir .. "/" .. config.get().aoc.test2_name
    if vim.uv.fs_stat(own) then
      return own
    end
  end
  return require("weave.trace").test_input_for(dir)
end

--- answers_in reads a program's output as answers: one per bare chain, in
--- order, with blank lines dropped.
---@param stdout string|nil
---@return string[]
function M.answers_in(stdout)
  local out = {}
  for line in vim.gsplit(stdout or "", "\n", { plain = true }) do
    if vim.trim(line) ~= "" then
      out[#out + 1] = vim.trim(line)
    end
  end
  return out
end

--- why_failed says in one line why a run did not finish: the first line of
--- what it printed on stderr, or that it ran out of time.
local function why_failed(res, limit_ms)
  if res.code == 124 or (res.signal and res.signal ~= 0) then
    return ("still running after %s"):format(M.clock(math.floor(limit_ms / 1000)))
  end
  local first = vim.trim(res.stderr or ""):match("^[^\n]*")
  if not first or first == "" then
    return "the program did not run"
  end
  -- `/long/path/to/w.weave:5:1: …` reads as `w.weave:5:1: …`.
  return (first:gsub("^[^:]*/([^/:]+:%d+:%d+:)", "%1"))
end

--- run_examples compiles the program once and runs it on the example input
--- of each part asked for, so checking both parts costs one compile, not two.
--- Each result is `{ got = answer }` or `{ err = why }`, with `compile` set
--- when the program did not build.
---@param path string
---@param parts integer[]
---@param done fun(results: table<integer, { got: string|nil, err: string|nil }>)
function M.run_examples(path, parts, done)
  local cfg = config.get()
  local dir = vim.fs.dirname(path)
  local results = {}
  if #parts == 0 then
    done(results)
    return
  end
  local exe = vim.fn.tempname()
  vim.system({ cfg.cmd, "build", "-o", exe, path }, {
    cwd = dir,
    timeout = cfg.timeout_ms * 4,
  }, function(built)
    vim.schedule(function()
      if built.code ~= 0 then
        local why = why_failed(built, cfg.timeout_ms * 4)
        for _, part in ipairs(parts) do
          results[part] = { err = why, compile = true }
        end
        done(results)
        return
      end
      -- Part one and part two usually share a sample, and then it is run once.
      local by_input, order = {}, {}
      for _, part in ipairs(parts) do
        local input = M.example_input_for(dir, part)
        if not by_input[input] then
          by_input[input] = {}
          order[#order + 1] = input
        end
        table.insert(by_input[input], part)
      end
      local left = #order
      for _, input in ipairs(order) do
        vim.system({ exe }, {
          stdin = table.concat(vim.fn.readfile(input, "b"), "\n"),
          cwd = dir,
          timeout = cfg.timeout_ms,
        }, function(res)
          vim.schedule(function()
            local out = res.code == 0 and M.answers_in(res.stdout) or nil
            for _, part in ipairs(by_input[input]) do
              if out then
                results[part] = { got = out[part] }
              else
                results[part] = { err = why_failed(res, cfg.timeout_ms) }
              end
            end
            left = left - 1
            if left == 0 then
              os.remove(exe)
              done(results)
            end
          end)
        end)
      end
    end)
  end)
end

--- verdict_line says how one part came out on its example.
---@param part integer
---@param got string|nil
---@param want table { answer, sure }
---@return string, boolean
function M.verdict_line(part, got, want)
  local guessed = want.sure and "" or " (read from the text, so it may be wrong: see ./expect)"
  if got == nil then
    return ("part %d: printed nothing, the example says %s%s"):format(part, want.answer, guessed), false
  end
  if got == want.answer then
    return ("part %d: %s ✓"):format(part, got), true
  end
  return ("part %d: %s, the example says %s ✗%s"):format(part, got, want.answer, guessed), false
end

--- check runs the program on the examples :AocProblem saved and compares what
--- it prints with the answers the text gives. `only` limits it to one part;
--- `done`, when given, is told whether every part checked came out right and
--- the report is left to it.
---@param path string|nil
---@param only integer|nil
---@param done fun(ok: boolean, lines: string[], checked: integer)|nil
function M.check(path, only, done)
  path = path or vim.api.nvim_buf_get_name(0)
  local dir = vim.fs.dirname(path)
  local expect = M.read_expect(dir)
  local parts = {}
  for part = 1, 2 do
    if expect[part] and (not only or only == part) and M.example_input_for(dir, part) then
      parts[#parts + 1] = part
    end
  end
  if #parts == 0 then
    if done then
      done(true, {}, 0)
    else
      say("no example to check against: :AocProblem! saves one when the problem has it", vim.log.levels.WARN)
    end
    return
  end

  M.run_examples(path, parts, function(results)
    local lines, ok = {}, true
    for _, part in ipairs(parts) do
      local r = results[part]
      if r.err then
        lines[#lines + 1] = ("part %d: %s"):format(part, r.err)
        ok = false
      else
        local line, right = M.verdict_line(part, r.got, expect[part])
        lines[#lines + 1] = line
        ok = ok and right
      end
    end
    if done then
      done(ok, lines, #parts)
    else
      say(table.concat(lines, "\n"), ok and vim.log.levels.INFO or vim.log.levels.WARN)
    end
  end)
end

-- ------------------------------------------------------------------ cooldown

-- Both halves of what is known about a puzzle's answers live in the day's
-- `.aoc` (JSON, shared with rfx, Point and the `aoc` command, so a git push
-- carries them to another machine): `wait` says when another answer may go,
-- `answers` what was sent and what came back. An older tool may still have
-- left the separate `.aoc-submitted` and `.aoc-answers`; they are read too,
-- and the next submission folds them in and takes them away. Everything else
-- in the file belongs to other tools and is kept as it was.
local function meta_file(p)
  return p.dir .. "/.aoc"
end

local function legacy_stamp(p)
  return p.dir .. "/.aoc-submitted"
end

local function legacy_history(p)
  return p.dir .. "/.aoc-answers"
end

local function read_file(path)
  local f = io.open(path, "r")
  if not f then
    return nil
  end
  local text = f:read("*a")
  f:close()
  return text
end

--- meta reads the day's `.aoc`, or an empty record.
---@param p table
---@return table
local function read_meta(p)
  local text = read_file(meta_file(p))
  if not text or text == "" then
    return {}
  end
  local ok, meta = pcall(vim.json.decode, text, { luanil = { object = true, array = true } })
  if ok and type(meta) == "table" then
    return meta
  end
  return {}
end

--- cooldown_left reports how many seconds are left before another answer may
--- be sent, and what the site said last time.
---@param p table
---@return integer, string
function M.cooldown_left(p)
  local at, wait, note
  local legacy = read_file(legacy_stamp(p))
  if legacy then
    at, wait, note = legacy:match("^(%d+)%s+(%d+)%s*(.*)$")
  else
    local w = read_meta(p).wait
    if type(w) == "table" then
      at, wait, note = w.at, w.secs, w.verdict or ""
    end
  end
  if not tonumber(at) or not tonumber(wait) then
    return 0, ""
  end
  local left = (tonumber(at) + tonumber(wait)) - os.time()
  if left < 0 then
    left = 0
  end
  return left, vim.trim(note or "")
end

--- history reads back every answer sent for this puzzle, oldest first.
---
--- "Wrong" is not the useful part of a wrong answer; *which* answer was wrong
--- is, because the next one has to be a different one, and because a too-high
--- and a too-low between them say where the answer is.
---@param p table
---@return table[] each { at = integer, part = integer, answer = string, verdict = string }
function M.history(p)
  local out, seen = {}, {}
  local function add(at, part, answer, verdict)
    at, part = tonumber(at), tonumber(part)
    if not at or not part then
      return
    end
    local key = table.concat({ at, part, answer, verdict }, "\t")
    if not seen[key] then
      seen[key] = true
      out[#out + 1] = { at = at, part = part, answer = tostring(answer), verdict = verdict or "" }
    end
  end
  for _, e in ipairs(read_meta(p).answers or {}) do
    add(e.at, e.part, e.answer, e.verdict)
  end
  local legacy = read_file(legacy_history(p))
  for line in (legacy or ""):gmatch("[^\n]+") do
    local at, part, answer, verdict = line:match("^(%d+)\t(%d+)\t([^\t]*)\t(.*)$")
    add(at, part, answer, verdict)
  end
  table.sort(out, function(x, y)
    return x.at < y.at
  end)
  return out
end

--- bracket reads the bounds out of the answers already sent for a part: every
--- "too low" is below the answer and every "too high" is above it.
---
--- This is the whole reason the site bothers to say which way you were wrong,
--- and it is thrown away if nobody writes it down. Only answers that are whole
--- numbers count, since nothing else can be compared.
---@param entries table[]
---@param part integer
---@return integer|nil low, integer|nil high
function M.bracket(entries, part)
  local low, high
  for _, e in ipairs(entries) do
    local n = tonumber(e.answer)
    if e.part == part and n and n == math.floor(n) then
      if e.verdict == "too low" and (not low or n > low) then
        low = n
      elseif e.verdict == "too high" and (not high or n < high) then
        high = n
      end
    end
  end
  return low, high
end

--- tried lists the answers already sent for a part, newest last, without
--- repeating one that was sent twice.
---@param entries table[]
---@param part integer
---@return string[]
function M.tried(entries, part)
  local out, seen = {}, {}
  for _, e in ipairs(entries) do
    if e.part == part and not seen[e.answer] then
      seen[e.answer] = true
      out[#out + 1] = ("%s (%s)"):format(e.answer, e.verdict)
    end
  end
  return out
end

--- members splits a JSON object's text into its top-level members, in
--- order, each { key = string, raw = the value's own text }, so the ones
--- other tools keep go back exactly as they were (a decode and encode would
--- turn an empty object into an empty list). Nil when it isn't an object.
---@param text string
---@return table[]|nil
local function members(text)
  local i, n = text:find("^%s*{"), #text
  if not i then
    return nil
  end
  i = select(2, text:find("^%s*{")) + 1
  local out = {}
  while true do
    local ks, ke, key = text:find('^%s*"([^"\\]*)"%s*:%s*', i)
    if not ks then
      return text:find("^%s*}", i) and out or nil
    end
    local j, depth, instr = ke + 1, 0, false
    local start = j
    while j <= n do
      local c = text:sub(j, j)
      if instr then
        if c == "\\" then
          j = j + 1
        elseif c == '"' then
          instr = false
        end
      elseif c == '"' then
        instr = true
      elseif c == "{" or c == "[" then
        depth = depth + 1
      elseif c == "}" or c == "]" then
        if depth == 0 then
          break
        end
        depth = depth - 1
      elseif c == "," and depth == 0 then
        break
      end
      j = j + 1
    end
    out[#out + 1] = { key = key, raw = vim.trim(text:sub(start, j - 1)) }
    if text:sub(j, j) == "," then
      i = j + 1
    else
      return out
    end
  end
end

local function remember_submission(p, wait, note, part, answer)
  local now = os.time()
  -- Appended, never rewritten: the point of it is what came before.
  local answers = {}
  for _, e in ipairs(M.history(p)) do
    answers[#answers + 1] = e
  end
  answers[#answers + 1] = {
    at = now,
    part = part or 0,
    answer = (answer or ""):gsub("[\t\n]", " "),
    verdict = note,
  }
  local mine = {
    answers = vim.json.encode(answers),
    wait = vim.json.encode({ at = now, secs = wait, verdict = note }),
  }
  local parts = {}
  for _, m in ipairs(members(read_file(meta_file(p)) or "{}") or {}) do
    if not mine[m.key] then
      parts[#parts + 1] = vim.json.encode(m.key) .. ": " .. m.raw
    end
  end
  parts[#parts + 1] = '"answers": ' .. mine.answers
  parts[#parts + 1] = '"wait": ' .. mine.wait
  local path = meta_file(p)
  local tmp = path .. ".tmp"
  local f = io.open(tmp, "w")
  if not f then
    return
  end
  f:write("{\n  " .. table.concat(parts, ",\n  ") .. "\n}\n")
  f:close()
  os.rename(tmp, path)
  os.remove(legacy_stamp(p))
  os.remove(legacy_history(p))
end

--- clock renders a number of seconds the way a person reads one.
---@param secs integer
---@return string
function M.clock(secs)
  if secs <= 0 then
    return "now"
  end
  if secs < 60 then
    return string.format("%ds", secs)
  end
  if secs < 3600 then
    return string.format("%dm %ds", math.floor(secs / 60), secs % 60)
  end
  if secs < 86400 then
    return string.format("%dh %dm", math.floor(secs / 3600), math.floor(secs % 3600 / 60))
  end
  return string.format("%dd %dh", math.floor(secs / 86400), math.floor(secs % 86400 / 3600))
end

--- verdict reads what the site said. The wording has been the same for years,
--- and every branch of it matters: too high and too low are the useful ones.
---@param body string
---@return string, integer  a message, and how long to wait
function M.verdict(body)
  local text = body:gsub("<[^>]+>", " "):gsub("%s+", " ")

  local wait = 60
  local mins = text:match("wait (%d+) minute") or text:match("have (%d+)m")
  if mins then
    wait = tonumber(mins) * 60
  elseif text:match("wait one minute") or text:match("have 1m") then
    wait = 60
  end
  local secs = text:match("(%d+)s left to wait")
  if secs then
    wait = tonumber(secs)
  end

  if text:match("That's the right answer") then
    return "right", 0
  end
  if text:match("answer is too high") then
    return "too high", wait
  end
  if text:match("answer is too low") then
    return "too low", wait
  end
  if text:match("That's not the right answer") then
    return "wrong", wait
  end
  if text:match("You gave an answer too recently") then
    return "too soon", wait
  end
  if text:match("Did you already complete it") then
    return "already answered", 0
  end
  return "unclear — read the reply", wait
end

--- submit sends the answer for the part the cursor is in.
---@param path string|nil
---@param bang boolean|nil skip the cooldown check
function M.submit(path, bang)
  local buf = vim.api.nvim_get_current_buf()
  path = path or vim.api.nvim_buf_get_name(buf)
  local p = M.puzzle_of(path)
  if not p then
    say("cannot tell which puzzle this is: no year and day in the path", vim.log.levels.WARN)
    return
  end

  local left = M.cooldown_left(p)
  if left > 0 and not bang then
    -- The whole report, not just the clock: a submission held back is exactly
    -- when what has already been sent is worth reading.
    say(table.concat(M.report(p), "\n"), vim.log.levels.WARN)
    return
  end

  local cookie, err = M.session(p.dir)
  if not cookie then
    say(err, vim.log.levels.WARN)
    return
  end

  local part = M.part_at(buf, vim.api.nvim_win_get_cursor(0)[1])
  say(string.format("running for part %d…", part))

  answer_at(buf, part, function(answer, aerr)
    if not answer then
      say(aerr, vim.log.levels.ERROR)
      return
    end
    local ruled_out = M.known_false(M.history(p), part, answer)
    if ruled_out and not bang then
      -- The answer is wrong on the evidence already in hand, and sending it
      -- costs a submission and the cooldown that follows one. The bang is
      -- already "send it anyway", so it overrides this as it does the wait.
      say(string.format("part %d: %s — %s. :AocSubmit! to send it anyway",
        part, answer, ruled_out), vim.log.levels.WARN)
      return
    end
    local function send()
      say(string.format("part %d: %s — sending", part, answer))
      request({
        url = url_for(p, "/answer"),
        session = cookie,
        post = string.format("level=%d&answer=%s", part, vim.uri_encode(answer)),
      }, function(body, rerr)
        if not body then
          say("could not submit: " .. rerr, vim.log.levels.ERROR)
          return
        end
        local msg, wait = M.verdict(body)
        remember_submission(p, wait, msg, part, answer)
        local level = vim.log.levels.INFO
        if msg ~= "right" then
          level = vim.log.levels.WARN
        end
        say(string.format("part %d: %s (%s) — %s", part, answer, msg,
          wait > 0 and (M.clock(wait) .. " to wait") or "go on"), level)

        -- A right answer changes the page: part two appears, or the day is
        -- recorded as finished. The saved copy is brought up to date either way,
        -- and a window already showing it is scrolled to what has just arrived —
        -- but none is opened, because a submission is not a request to read.
        if msg == "right" then
          M.problem(path, {
            force = true,
            only_if_open = true,
            quiet = true,
            jump = part == 1 and "Part Two" or nil,
          })
        end
      end)
    end

    -- An answer the example gets wrong is almost always wrong for the real
    -- input too, and sending it costs a minute or more of cooldown. So when
    -- the site said in bold what the example gives, the program is run on it
    -- first. A guess from the text is not held against you: it is only shown.
    local want = M.read_expect(p.dir)[part]
    if bang or not config.get().aoc.check_before_submit or not want
        or not M.example_input_for(p.dir, part) then
      send()
      return
    end
    M.check(path, part, function(ok, lines)
      if ok or not want.sure then
        if not ok then
          say(table.concat(lines, "\n"), vim.log.levels.WARN)
        end
        send()
        return
      end
      say(table.concat(lines, "\n") .. "\nnot sent. :AocSubmit! to send it anyway", vim.log.levels.WARN)
    end)
  end)
end

--- judged reports whether a verdict is one the site actually reached. "Too
--- soon" means the answer was never graded, and an answer nobody graded says
--- nothing about whether it is right.
local function judged(verdict)
  return verdict == "wrong" or verdict == "too high" or verdict == "too low"
    or verdict == "right"
end

--- known_false says why the answers already sent rule this one out, or nothing
--- if they do not.
---
--- Two ways they can. The same answer graded before is graded the same way now,
--- and a bound already found puts everything past it out of reach: an answer at
--- or below a `too low` is too low, whatever else is true of it.
---@param entries table[]
---@param part integer
---@param answer string
---@return string|nil
function M.known_false(entries, part, answer)
  for _, e in ipairs(entries) do
    if e.part == part and e.answer == answer and judged(e.verdict) then
      return ("already sent, and it was %s"):format(e.verdict)
    end
  end

  local n = tonumber(answer)
  if not n or n ~= math.floor(n) then
    return nil
  end
  local low, high = M.bracket(entries, part)
  if low and n <= low then
    return ("%d is not above %d, which came back too low"):format(n, low)
  end
  if high and n >= high then
    return ("%d is not below %d, which came back too high"):format(n, high)
  end
  return nil
end

--- report lays out what is known about a puzzle: when another answer may go,
--- and every answer already sent with what the site said about it.
---
--- Knowing an answer was too high is worth nothing on its own. Knowing *which*
--- answer was too high is worth the next submission, and knowing both bounds is
--- worth all of them — so the bracket is stated outright rather than left to be
--- worked out from a list.
---@param p table
---@return string[]
function M.report(p)
  local left, note = M.cooldown_left(p)
  local lines = {}
  if left == 0 then
    lines[1] = "you may answer now"
  else
    lines[1] = ("%s to wait"):format(M.clock(left))
  end
  if note ~= "" then
    lines[1] = lines[1] .. " — last: " .. note
  end

  local entries = M.history(p)
  for part = 1, 2 do
    local tried = M.tried(entries, part)
    if #tried > 0 then
      lines[#lines + 1] = ("part %d: %s"):format(part, table.concat(tried, ", "))
      local low, high = M.bracket(entries, part)
      if low and high then
        lines[#lines + 1] = ("  between %d and %d"):format(low, high)
      elseif low then
        lines[#lines + 1] = ("  above %d"):format(low)
      elseif high then
        lines[#lines + 1] = ("  below %d"):format(high)
      end
    end
  end
  return lines
end

--- time reports how long until another answer may be sent, and what has already
--- been sent.
---@param path string|nil
function M.time(path)
  local p = M.puzzle_of(path or vim.api.nvim_buf_get_name(0))
  if not p then
    say("cannot tell which puzzle this is: no year and day in the path", vim.log.levels.WARN)
    return
  end
  say(table.concat(M.report(p), "\n"))
end

-- ------------------------------------------------------------------ answers

--- accepted is what the site has already said is right for each part: the
--- "Your puzzle answer was" lines a saved problem keeps, and any answer the
--- ledger records as right. With these the ghost text can say whether a
--- solved part still gives the answer that solved it — which is the thing to
--- know while making it faster.
---@param p table
---@return table<integer, string>
function M.accepted(p)
  local out = {}
  local f = io.open(p.dir .. "/" .. config.get().aoc.problem_name, "r")
  if f then
    local md = f:read("*a") or ""
    f:close()
    local part = 0
    for known in md:gmatch("\nYour puzzle answer was `([^`\n]*)`") do
      part = part + 1
      out[part] = known
    end
  end
  for _, e in ipairs(M.history(p)) do
    if e.verdict == "right" and (e.part == 1 or e.part == 2) then
      out[e.part] = e.answer
    end
  end
  return out
end

--- stars counts the parts already solved: those with an accepted answer, and
--- those the site said were already answered.
---@param p table
---@return integer
function M.stars(p)
  local done = {}
  for part in pairs(M.accepted(p)) do
    done[part] = true
  end
  for _, e in ipairs(M.history(p)) do
    if e.verdict == "already answered" and (e.part == 1 or e.part == 2) then
      done[e.part] = true
    end
  end
  return (done[1] and 1 or 0) + (done[2] and 1 or 0)
end

-- ------------------------------------------------------------------- unlock

--- days_from_civil counts the days from 1970-01-01 to a date, so an instant
--- can be had in UTC whatever time zone the editor is in.
local function days_from_civil(y, m, d)
  y = m <= 2 and y - 1 or y
  local era = math.floor(y / 400)
  local yoe = y - era * 400
  local mp = (m + 9) % 12
  local doy = math.floor((153 * mp + 2) / 5) + d - 1
  local doe = yoe * 365 + math.floor(yoe / 4) - math.floor(yoe / 100) + doy
  return era * 146097 + doe - 719468
end

--- days_in is how many puzzles a year has: twenty-five, and twelve from 2025.
---@param year integer
---@return integer
function M.days_in(year)
  return year >= 2025 and 12 or 25
end

--- unlock_at is the instant a puzzle opens: midnight in New York, which the
--- site keeps at UTC-5 all through December.
---@param year integer
---@param day integer
---@return integer seconds since the epoch
function M.unlock_at(year, day)
  return days_from_civil(year, 12, day) * 86400 + 5 * 3600
end

--- locked_for says how many seconds are left before a puzzle opens, or 0.
---@param p table
---@param now integer|nil
---@return integer
function M.locked_for(p, now)
  local left = M.unlock_at(p.year, p.day) - (now or os.time())
  return left > 0 and left or 0
end

--- today is the puzzle that is out now, or about to be: in December, the
--- day it is in New York, and on the last day of November, day one.
---@param now integer|nil
---@return table|nil { year, day }
function M.today(now)
  now = now or os.time()
  local t = os.date("!*t", now - 5 * 3600)
  if t.month == 12 and t.day <= M.days_in(t.year) then
    return { year = t.year, day = t.day }
  end
  if t.month == 11 and t.day == 30 then
    return { year = t.year, day = 1 }
  end
  return nil
end

-- ---------------------------------------------------------------------- day

--- root finds the folder the years sit in: the configured one, else the one
--- above the year the current file is in, else `advent_of_code` at the top
--- of the repository, else the repository, else the working directory.
---@param from string|nil the current file
---@return string
function M.root(from)
  local cfg = config.get().aoc
  if cfg.root and cfg.root ~= "" then
    return vim.fn.expand(cfg.root)
  end
  local p = from and from ~= "" and M.puzzle_of(from)
  if p then
    local parts = vim.split(vim.fs.normalize(p.dir), "/", { plain = true })
    for i = #parts, 1, -1 do
      if parts[i] == tostring(p.year) then
        return table.concat(parts, "/", 1, i - 1)
      end
    end
  end
  local start = (from and from ~= "") and vim.fs.dirname(from) or vim.fn.getcwd()
  local git = vim.fs.find(".git", { path = start, upward = true })[1]
  if git then
    local top = vim.fs.dirname(git)
    if vim.fn.isdirectory(top .. "/advent_of_code") == 1 then
      return top .. "/advent_of_code"
    end
    return top
  end
  return vim.fn.getcwd()
end

--- day_path is where a puzzle's program goes under a root, by the layout
--- setting: `{year}/{day}` makes `2025/3`, `{year}/day{day2}` makes
--- `2025/day03`.
---@param root string
---@param year integer
---@param day integer
---@return string dir, string file
function M.day_path(root, year, day)
  local cfg = config.get().aoc
  local rel = cfg.layout:gsub("{year}", tostring(year))
    :gsub("{day2}", ("%02d"):format(day))
    :gsub("{day}", tostring(day))
  local dir = root .. "/" .. rel
  return dir, dir .. "/" .. cfg.file_name
end

--- template is the program a new day starts with: the input read, and one
--- bare chain for each part, so the ghost text has something to show from
--- the first save and :AocSubmit knows which part is which.
---@param year integer
---@param day integer
---@return string[]
function M.template(year, day)
  local t = config.get().aoc.template
  if type(t) == "function" then
    return t(year, day)
  end
  local out = {}
  for _, line in ipairs(t) do
    out[#out + 1] = (line:gsub("{year}", tostring(year)):gsub("{day}", tostring(day)))
  end
  return out
end

--- which_day reads :AocDay's arguments against the file being edited.
---
---   (none)      today's puzzle in December; the day after this one otherwise
---   next, prev  the day after or before this one
---   5           day 5 of this file's year, or of this December's
---   5 2019      day 5 of 2019
---@param args string
---@param from string|nil the current file
---@param now integer|nil
---@return table|nil { year, day }, string|nil why not
function M.which_day(args, from, now)
  local here = from and from ~= "" and M.puzzle_of(from) or nil
  local words = {}
  for w in (args or ""):gmatch("%S+") do
    words[#words + 1] = w
  end
  local t = os.date("!*t", (now or os.time()) - 5 * 3600)
  local default_year = here and here.year or (t.month == 12 and t.year or t.year - 1)

  local function step(by)
    if not here then
      return nil, "this file is not in a puzzle's folder, so there is no day to go on from"
    end
    local d = here.day + by
    if d < 1 or d > M.days_in(here.year) then
      return nil, ("%d has no day %d"):format(here.year, d)
    end
    return { year = here.year, day = d }
  end

  if #words == 0 then
    local today = M.today(now)
    if today and not (here and here.year == today.year and here.day == today.day) then
      return today
    end
    return step(1)
  end
  if words[1] == "next" or words[1] == "+" then
    return step(1)
  end
  if words[1] == "prev" or words[1] == "-" then
    return step(-1)
  end
  local day, year = tonumber(words[1]), tonumber(words[2] or "") or default_year
  if not day then
    return nil, "say a day, `next` or `prev`"
  end
  if day > 2000 and words[2] then
    day, year = tonumber(words[2]), tonumber(words[1])
  end
  if not day or day < 1 or day > M.days_in(year) then
    return nil, ("%d has no day %s"):format(year, tostring(day))
  end
  return { year = year, day = day }
end

-- One timer at a time: asking for another day replaces the wait.
local waiting

--- waiting_for is the puzzle a timer is set for, and how long is left.
---@return table|nil { year, day, left }
function M.waiting_for()
  if not waiting then
    return nil
  end
  return { year = waiting.year, day = waiting.day, left = M.locked_for(waiting) }
end

--- arrive fetches a puzzle that has just opened: the input, then the problem
--- in its split.
local function arrive(file)
  local _, err = M.session(vim.fs.dirname(file))
  if err then
    -- Said once here rather than once by each fetch below.
    say(err .. " — fetching part one's text only", vim.log.levels.WARN)
  end
  M.input(file, { quiet = err ~= nil })
  M.problem(file, { quiet = err ~= nil })
end

--- day opens the program for a puzzle, making its folder and a first program
--- from the template when they are not there yet, and fetches the input and
--- the problem. A puzzle that has not opened yet is waited for: the files
--- arrive the moment it does, with nothing to type.
---@param args string
function M.day(args)
  local from = vim.api.nvim_buf_get_name(0)
  local which, why = M.which_day(args, from)
  if not which then
    say(why, vim.log.levels.WARN)
    return
  end
  local root = M.root(from)
  local dir, file = M.day_path(root, which.year, which.day)
  vim.fn.mkdir(dir, "p")
  local fresh = not vim.uv.fs_stat(file)
  if fresh then
    vim.fn.writefile(M.template(which.year, which.day), file)
  end
  vim.cmd("edit " .. vim.fn.fnameescape(file))

  local p = M.puzzle_of(file) or { year = which.year, day = which.day, dir = dir }
  if waiting then
    waiting.timer:stop()
    waiting.timer:close()
    waiting = nil
  end
  local left = M.locked_for(p)
  if left == 0 then
    arrive(file)
    return
  end
  -- A second or two past the hour: a request on the stroke of midnight can
  -- reach the site before the puzzle does.
  local timer = vim.uv.new_timer()
  waiting = { year = p.year, day = p.day, timer = timer }
  timer:start((left + 2) * 1000, 0, vim.schedule_wrap(function()
    timer:close()
    if waiting and waiting.timer == timer then
      waiting = nil
    end
    say(("%d day %d is out"):format(p.year, p.day))
    arrive(file)
  end))
  say(("%d day %d opens in %s; the input and the problem will be fetched then")
    :format(p.year, p.day, M.clock(left)))
end

-- ------------------------------------------------------------------ examples

--- block_at finds the fenced block around a line of a Markdown buffer, as the
--- lines between its fences.
---@param lines string[]
---@param lnum integer 1-based
---@return string[]|nil
function M.block_at(lines, lnum)
  local open
  for i = 1, #lines do
    if vim.trim(lines[i]):match("^```") then
      if open then
        if lnum >= open and lnum <= i then
          return vim.list_slice(lines, open + 1, i - 1)
        end
        open = nil
      else
        open = i
      end
    end
  end
  return nil
end

--- sample saves an example as the sample a part is checked on: the lines
--- selected, or the fenced block the cursor is in. For when the problem walks
--- through more than one example and the first was not the one wanted.
---@param part integer
---@param first integer|nil first line of a range
---@param last integer|nil
function M.sample(part, first, last)
  local buf = vim.api.nvim_get_current_buf()
  local dir = vim.fs.dirname(vim.api.nvim_buf_get_name(buf))
  local lines
  if first and last and first ~= last then
    lines = vim.api.nvim_buf_get_lines(buf, first - 1, last, false)
  else
    local all = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
    lines = M.block_at(all, vim.api.nvim_win_get_cursor(0)[1])
  end
  if not lines or #lines == 0 then
    say("put the cursor in an example block, or select the lines", vim.log.levels.WARN)
    return
  end
  local cfg = config.get()
  local name = part == 2 and cfg.aoc.test2_name or (cfg.test_inputs or { "test" })[1]
  vim.fn.writefile(lines, dir .. "/" .. name)
  say(("%d line(s) into %s"):format(#lines, name))
  require("weave.trace").rerun_dir(dir)
end

--- answer_word cleans the word under the cursor into an answer: no bold, no
--- backticks, no full stop after it.
---@param word string
---@return string
function M.answer_word(word)
  word = word:gsub("[*`]", "")
  word = word:gsub("[%.,;:!?%)]+$", ""):gsub("^[%(]+", "")
  return word
end

--- expect sets the answer a part's example should give, from the argument or
--- the word under the cursor, and marks it as settled so fetching the problem
--- again leaves it alone.
---@param part integer
---@param answer string|nil
function M.expect(part, answer)
  local dir = vim.fs.dirname(vim.api.nvim_buf_get_name(0))
  if not answer or answer == "" then
    answer = M.answer_word(vim.fn.expand("<cWORD>"))
  end
  if answer == "" then
    say("no answer given and none under the cursor", vim.log.levels.WARN)
    return
  end
  local want = M.read_expect(dir)
  want[part] = { answer = answer, sure = true }
  M.write_expect(dir, want)
  say(("part %d's example should give %s"):format(part, answer))
  require("weave.trace").rerun_dir(dir)
end

-- ---------------------------------------------------------------- statusline

--- status is a short line for a statusline: the puzzle, its stars, the input
--- being traced, and whatever is being waited for.
---
---   2025·3 ★☆ test
---   2025·4 opens in 2h 13m
---   2025·3 ★☆ in · answer in 42s
---@param path string|nil
---@return string
function M.status(path)
  path = path or vim.api.nvim_buf_get_name(0)
  local w = M.waiting_for()
  local p = M.puzzle_of(path)
  local bits = {}
  if p then
    local stars = M.stars(p)
    bits[#bits + 1] = ("%d·%d %s%s"):format(p.year, p.day, ("★"):rep(stars), ("☆"):rep(2 - stars))
    if w and w.year == p.year and w.day == p.day then
      bits[#bits] = ("%d·%d opens in %s"):format(p.year, p.day, M.clock(w.left))
      return bits[1]
    end
    bits[#bits + 1] = require("weave.trace").input_kind(p.dir)
    local left = M.cooldown_left(p)
    if left > 0 then
      bits[#bits + 1] = "· answer in " .. M.clock(left)
    end
  end
  if w and not (p and w.year == p.year and w.day == p.day) then
    bits[#bits + 1] = ("· %d·%d opens in %s"):format(w.year, w.day, M.clock(w.left))
  end
  return table.concat(bits, " ")
end


return M
