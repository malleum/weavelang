-- The built-in vocabulary, searched from inside the editor.
--
-- `weave verbs` already answers the question this is for — "what is the verb
-- for filter", "what does `glean` take" — with each verb's type, the name it
-- goes by in other languages, and a line of what it does. This runs it and
-- puts the answer in a window, so that looking a verb up does not mean
-- leaving the file it was wanted in.
--
--   :WeaveVerbs            every verb, in a window to search with `/`
--   :WeaveVerbs filter     the verbs matching a word — a name, or a meaning
--   :WeaveVerbs!           the word under the cursor
--
-- The answer goes in the docs window, the same one `:WeaveDoc` draws cards
-- in, so a search and the cards it leads to share one history.

require("weave.compat")

local M = {}

local config = require("weave.config")

--- parse reads `weave verbs` output into entries. The shape is
---
---     Sequences
---       sift :: (a -> Spirit) -> Thread a -> Thread a
---         filter — sift test xs: the elements test answers Light to, in order
---
--- a heading in column zero, a verb and its type two spaces in, and what it
--- does four spaces in. A value with no arguments has a type with no arrow,
--- which is why the split is on ` :: ` and nothing cleverer.
---@param out string
---@return { name: string, type: string, group: string, doc: string }[]
function M.parse(out)
  local entries, group = {}, ""
  for line in vim.gsplit(out, "\n", { plain = true }) do
    local name, sig = line:match("^  ([^%s]+) :: (.*)$")
    if name then
      entries[#entries + 1] = { name = name, type = sig, group = group, doc = "" }
    elseif line:match("^    %S") and #entries > 0 then
      local doc = line:gsub("^%s+", "")
      local last = entries[#entries]
      last.doc = last.doc == "" and doc or (last.doc .. " " .. doc)
    elseif line:match("^%S") and not line:match("built%-ins$") and not line:match("^no built%-in") then
      group = line
    end
  end
  return entries
end

--- names is every verb's name, for completing an argument.
---@param entries table[]
---@param prefix string|nil
---@return string[]
function M.names(entries, prefix)
  local out, seen = {}, {}
  for _, e in ipairs(entries) do
    if not seen[e.name] and (not prefix or prefix == "" or e.name:sub(1, #prefix) == prefix) then
      seen[e.name] = true
      out[#out + 1] = e.name
    end
  end
  table.sort(out)
  return out
end

--- title is what the window is called: the search, so that two lookups in a
--- row can be told apart in the buffer list.
---@param query string
---@return string
function M.title(query)
  if query == nil or query == "" then
    return "weave verbs"
  end
  return "weave verbs: " .. query
end

-- Everything below talks to the editor.

local everything -- `weave verbs` with no search, kept: the vocabulary is the compiler's

local function run(query)
  local cmd = { config.get().cmd, "verbs" }
  for word in (query or ""):gmatch("%S+") do
    cmd[#cmd + 1] = word
  end
  local res = vim.system(cmd, { text = true }):wait()
  local out = res.stdout or ""
  if out == "" then
    out = vim.trim(res.stderr or "")
  end
  return out, res.code
end

--- all is every verb, asked for once per session.
---@return table[]
function M.all()
  if not everything then
    local out, code = run("")
    everything = code == 0 and M.parse(out) or {}
  end
  return everything
end

--- complete is the command's completion: verb names starting with what has
--- been typed.
function M.complete(arglead)
  return M.names(M.all(), arglead)
end

--- show runs a search and puts the answer in the docs window (see
--- lua/weave/docs.lua), which keeps it on the same history as the cards.
--- With nothing to search for it shows every verb.
---@param query string|nil
function M.show(query)
  query = vim.trim(query or "")
  return require("weave.docs").open({ kind = "verbs", arg = query }, { focus = query == "" or nil })
end

--- show_word looks up the word under the cursor: its card, which says more
--- than a search does.
function M.show_word()
  return require("weave.docs").lookup_cursor()
end

return M
