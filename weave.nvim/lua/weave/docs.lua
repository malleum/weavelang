-- The docs window: Weave's reference, one word at a time, without leaving the
-- editor.
--
-- `weave doc` draws a card for any of Weave's own words — a verb, a keyword
-- like `through` or `ward`, a hole like `this`, a type, a constructor — with
-- its type, a short example that runs, and the kinds of puzzle it is reached
-- for. With no word it prints the puzzle cheat sheet: the shape a puzzle has,
-- and the verbs for it. This puts either in one window below the code, and
-- keeps a history, so following a word from one card to the next and back is
-- `<CR>` and `<BS>`.
--
--   :WeaveDoc            the puzzle cheat sheet
--   :WeaveDoc through    one word's card
--   :WeaveDoc!           the word under the cursor
--   :WeaveDocToggle      open the window on the word under the cursor, or
--                        the last page; close it if it is open
--
-- In the window: <CR> or K opens the word under the cursor, <BS> goes back,
-- gs shows the cheat sheet, s searches the verbs, q closes.

require("weave.compat")

local M = {}

local config = require("weave.config")

--- title is what the window's status line calls a page.
---@param page { kind: string, arg: string|nil }
---@return string
function M.title(page)
  if page.kind == "sheet" then
    return "weave: puzzle cheat sheet"
  elseif page.kind == "verbs" then
    return page.arg == "" and "weave verbs" or ("weave verbs: " .. page.arg)
  end
  return "weave doc: " .. page.arg
end

--- args is the command line a page is drawn by.
---@param page { kind: string, arg: string|nil }
---@return string[]
function M.args(page)
  local cmd = config.get().cmd
  if page.kind == "sheet" then
    return { cmd, "doc" }
  elseif page.kind == "verbs" then
    local out = { cmd, "verbs" }
    for word in (page.arg or ""):gmatch("%S+") do
      out[#out + 1] = word
    end
    return out
  end
  return { cmd, "doc", page.arg }
end

--- word_at picks the word a key was pressed on out of a line: Weave's names
--- are letters, digits and `_`, and the symbols that have cards (`..`, `::`,
--- `|`) are taken whole.
---@param line string
---@param col integer 0-based
---@return string
function M.word_at(line, col)
  local i = col + 1
  local function grab(class)
    local s, e = i, i
    while s > 1 and line:sub(s - 1, s - 1):match(class) do
      s = s - 1
    end
    while e < #line and line:sub(e + 1, e + 1):match(class) do
      e = e + 1
    end
    return line:sub(s, e)
  end
  local c = line:sub(i, i)
  if c:match("[%w_]") then
    return grab("[%w_]")
  elseif c:match("[%.:|]") then
    return grab("[%.:|]")
  end
  return ""
end

-- Everything below talks to the editor.

local history, at = {}, 0 -- the pages shown, and which of them is on screen
local names -- every word with a card, asked for once

--- known reports whether a word has a card of its own.
---@param word string
---@return boolean
function M.known(word)
  if not names then
    names = {}
    local res = vim.system({ config.get().cmd, "doc", "-names" }, { text = true }):wait()
    if res.code == 0 then
      for n in vim.gsplit(res.stdout or "", "\n", { plain = true }) do
        if n ~= "" then
          names[n] = true
        end
      end
    end
  end
  return names[word] == true
end

--- complete is :WeaveDoc's completion.
function M.complete(arglead)
  M.known("")
  local out = {}
  for n in pairs(names) do
    if arglead == "" or n:sub(1, #arglead) == arglead then
      out[#out + 1] = n
    end
  end
  table.sort(out)
  return out
end

local function window()
  for _, win in ipairs(vim.api.nvim_list_wins()) do
    local b = vim.api.nvim_win_get_buf(win)
    if vim.b[b].weave_doc then
      return win, b
    end
  end
  return nil, nil
end

--- is_open reports whether the docs window is showing.
function M.is_open()
  return window() ~= nil
end

local function syntax(buf)
  vim.api.nvim_buf_call(buf, function()
    vim.cmd([[syntax clear]])
    -- `code` reads as code, with the backticks hidden.
    vim.cmd([[syntax region WeaveDocCode matchgroup=WeaveDocTick start=/`/ end=/`/ oneline concealends]])
    if vim.b.weave_doc_kind == "card" then
      vim.cmd([[syntax match WeaveDocName /\%1l^\S\+/]])
      vim.cmd([[syntax match WeaveDocType /\%1l ::\zs.*$/]])
      vim.cmd([[syntax match WeaveDocType /^  where .*$/]])
      vim.cmd([[syntax match WeaveDocTag /\%2l^  .*$/ contains=WeaveDocCode]])
      vim.cmd([[syntax match WeaveDocHead /^\(For puzzles like\|Built with\)$/]])
      vim.cmd([[syntax match WeaveDocAnswer /   # .*$/]])
      vim.cmd([[syntax match WeaveDocAnswer /^  # .*$/]])
      vim.cmd([[syntax match WeaveDocNote /^nothing is called.*$/]])
    elseif vim.b.weave_doc_kind == "sheet" then
      vim.cmd([[syntax match WeaveDocHead /^\S.*$/]])
      vim.cmd([[syntax match WeaveDocKey /\%>1l\%<12l^  \zs\%(space \)\?\S\+\ze   /]])
    else
      vim.cmd([[syntax match WeaveDocHead /^\S.*$/]])
      vim.cmd([[syntax match WeaveDocName /^  \zs\S\+\ze ::/]])
      vim.cmd([[syntax match WeaveDocType /^  \S\+ :: \zs.*$/]])
      vim.cmd([[syntax match WeaveDocTag /^    \zs.\{-}\ze — /]])
    end
    vim.cmd([[highlight default link WeaveDocCode Identifier]])
    vim.cmd([[highlight default link WeaveDocTick Comment]])
    vim.cmd([[highlight default link WeaveDocName Function]])
    vim.cmd([[highlight default link WeaveDocType Type]])
    vim.cmd([[highlight default link WeaveDocTag Special]])
    vim.cmd([[highlight default link WeaveDocHead Title]])
    vim.cmd([[highlight default link WeaveDocAnswer Comment]])
    vim.cmd([[highlight default link WeaveDocNote WarningMsg]])
    vim.cmd([[highlight default link WeaveDocKey Special]])
  end)
end

local function keys(buf)
  local function map(lhs, fn, desc)
    vim.keymap.set("n", lhs, fn, { buffer = buf, nowait = true, desc = desc })
  end
  map("q", M.close, "Close the docs window")
  map("<CR>", M.follow, "Open the card for the word under the cursor")
  map("K", M.follow, "Open the card for the word under the cursor")
  map("<BS>", M.back, "Back to the last page")
  map("<C-o>", M.back, "Back to the last page")
  map("<C-i>", M.forward, "Forward again")
  map("gs", function() M.open({ kind = "sheet" }, { focus = true }) end, "The puzzle cheat sheet")
  map("s", function()
    vim.ui.input({ prompt = "weave verbs: " }, function(q)
      if q and vim.trim(q) ~= "" then
        M.open({ kind = "verbs", arg = vim.trim(q) }, { focus = true })
      end
    end)
  end, "Search the verbs")
  -- The toggle key closes the window from inside it too.
  local cfg = config.get().keymaps
  if type(cfg) == "table" then
    for lhs, command in pairs(cfg) do
      if command == "WeaveDocToggle" then
        map(lhs, M.close, "Close the docs window")
      end
    end
  elseif cfg == true then
    map("<localleader>k", M.close, "Close the docs window")
  end
end

--- show draws a page into the docs window, opening one if need be.
---@param page { kind: string, arg: string|nil }
---@param lines string[]
---@param focus boolean whether the cursor goes to the window
local function show(page, lines, focus)
  local came_from = vim.api.nvim_get_current_win()
  local win, buf = window()
  if not win then
    buf = vim.api.nvim_create_buf(false, true)
    vim.b[buf].weave_doc = true
    vim.bo[buf].buftype = "nofile"
    vim.bo[buf].bufhidden = "wipe"
    vim.bo[buf].swapfile = false
    pcall(vim.api.nvim_buf_set_name, buf, "weave://doc")
    vim.cmd("botright split")
    win = vim.api.nvim_get_current_win()
    vim.api.nvim_win_set_buf(win, buf)
    keys(buf)
  end
  vim.b[buf].weave_doc_kind = page.kind
  vim.bo[buf].modifiable = true
  vim.api.nvim_buf_set_lines(buf, 0, -1, false, lines)
  vim.bo[buf].modifiable = false
  syntax(buf)

  vim.wo[win].wrap = true
  vim.wo[win].linebreak = true
  vim.wo[win].breakindent = true
  vim.wo[win].number = false
  vim.wo[win].relativenumber = false
  vim.wo[win].signcolumn = "no"
  vim.wo[win].conceallevel = 2
  vim.wo[win].concealcursor = "nc"
  local back = at > 1 and "  <BS> back" or ""
  vim.wo[win].statusline = " " .. M.title(page) .. "   (<CR> opens a word" .. back .. "  gs cheat sheet  s search  q close)"
  vim.api.nvim_win_set_cursor(win, { 1, 0 })

  local tall = math.floor(vim.o.lines / 2)
  if page.kind == "card" then
    vim.api.nvim_win_set_height(win, math.max(6, math.min(#lines + 1, tall)))
  else
    vim.api.nvim_win_set_height(win, math.max(10, tall))
  end
  if focus then
    vim.api.nvim_set_current_win(win)
  elseif vim.api.nvim_win_is_valid(came_from) and came_from ~= win then
    vim.api.nvim_set_current_win(came_from)
  end
end

--- render runs the command a page is drawn by.
---@return string[]|nil lines, string|nil why it could not be drawn
local function render(page)
  local res = vim.system(M.args(page), { text = true }):wait()
  local out = vim.trim(res.stdout or "")
  if res.code ~= 0 then
    local why = out ~= "" and out or vim.trim(res.stderr or "")
    return nil, why ~= "" and why or ("weave exited " .. tostring(res.code))
  end
  local lines = vim.split(out, "\n", { plain = true })
  if page.kind == "sheet" then
    -- The keys come first, so the window that teaches the verbs also
    -- answers "what was the key for submit".
    local top = require("weave.keys").lines(config.get().keymaps, vim.g.maplocalleader)
    for i = #top, 1, -1 do
      table.insert(lines, 1, top[i])
    end
  end
  return lines, nil
end

--- open draws a page and puts it on the history.
---@param page { kind: string, arg: string|nil }
---@param opts { focus: boolean|nil, keep: boolean|nil }|nil keep: moving through the history, not adding to it
---@return boolean drawn
function M.open(page, opts)
  opts = opts or {}
  page.arg = page.arg or ""
  local lines, why = render(page)
  if not lines then
    vim.notify("weave: " .. why, vim.log.levels.INFO)
    return false
  end
  if not opts.keep then
    local top = history[at]
    if not (top and top.kind == page.kind and top.arg == page.arg) then
      for i = #history, at + 1, -1 do
        history[i] = nil
      end
      history[#history + 1] = { kind = page.kind, arg = page.arg }
      at = #history
    end
  end
  local focus = opts.focus
  if focus == nil then
    -- A card answers one question and the cursor stays where it was asked;
    -- a page to read through gets the cursor.
    focus = page.kind ~= "card" or (window() and vim.b[vim.api.nvim_get_current_buf()].weave_doc) or false
  end
  show(page, lines, focus and true or false)
  return true
end

--- lookup opens a word's card: what K and :WeaveDoc! do. With no word, the
--- cheat sheet.
---@param word string|nil
function M.lookup(word)
  word = vim.trim(word or "")
  if word == "" then
    return M.open({ kind = "sheet" })
  end
  return M.open({ kind = "card", arg = word })
end

--- lookup_cursor looks up the word under the cursor.
function M.lookup_cursor()
  local line = vim.api.nvim_get_current_line()
  local col = vim.api.nvim_win_get_cursor(0)[2]
  return M.lookup(M.word_at(line, col))
end

--- follow, in the docs window, opens the word under the cursor: its card if
--- it has one, and the verbs that mention it if not.
function M.follow()
  local word = M.word_at(vim.api.nvim_get_current_line(), vim.api.nvim_win_get_cursor(0)[2])
  if word == "" then
    return
  end
  if M.known(word) then
    M.open({ kind = "card", arg = word }, { focus = true })
  else
    M.open({ kind = "verbs", arg = word }, { focus = true })
  end
end

--- back goes to the page before this one.
function M.back()
  if at > 1 then
    at = at - 1
    M.open(history[at], { keep = true, focus = true })
  end
end

--- forward undoes a back.
function M.forward()
  if at < #history then
    at = at + 1
    M.open(history[at], { keep = true, focus = true })
  end
end

--- close closes the docs window.
function M.close()
  local win = window()
  if win then
    if #vim.api.nvim_list_wins() > 1 then
      vim.api.nvim_win_close(win, true)
    else
      vim.cmd("enew")
    end
  end
end

--- toggle is the one key for the whole window: closed, it opens on the word
--- under the cursor when that word has a card, or else where it was last
--- left, or else on the cheat sheet; open, it closes.
function M.toggle()
  if M.is_open() then
    return M.close()
  end
  local word = M.word_at(vim.api.nvim_get_current_line(), vim.api.nvim_win_get_cursor(0)[2])
  if word ~= "" and M.known(word) then
    return M.open({ kind = "card", arg = word })
  end
  if history[at] then
    return M.open(history[at], { keep = true })
  end
  return M.open({ kind = "sheet" })
end

return M
