-- The keys weave.nvim maps in a Weave buffer when `keymaps` is set, and the
-- plain words each one is shown with: in `:map`, and at the top of the
-- puzzle cheat sheet in the docs window, so nobody has to learn them by heart.

local M = {}

--- defaults is what `keymaps = true` maps.
M.defaults = {
  ["<localleader>s"] = "AocSubmit",
  ["<localleader>c"] = "AocCheck",
  ["<localleader>p"] = "AocProblem",
  ["<localleader>t"] = "WeaveInputToggle",
  ["<localleader>n"] = "AocDay next",
  ["<localleader>N"] = "AocDay prev",
  ["<localleader>w"] = "AocTime",
  ["<localleader>v"] = "WeaveCalls",
  ["<localleader>k"] = "WeaveDocToggle",
}

-- In the order they are listed: the day's loop first, the rest after.
local order = {
  "AocProblem", "AocCheck", "AocSubmit", "AocTime", "AocDay next", "AocDay prev",
  "WeaveInputToggle", "WeaveCalls", "WeaveDocToggle",
}

M.labels = {
  AocProblem = "show the day's problem",
  AocCheck = "run on the example and compare",
  AocSubmit = "submit the answer for this part",
  AocTime = "time until another answer may be sent",
  ["AocDay next"] = "next day",
  ["AocDay prev"] = "previous day",
  WeaveInputToggle = "swap the real input and the sample",
  WeaveCalls = "what a function's names held on each call",
  WeaveDocToggle = "open or close these docs",
}

--- resolve turns the `keymaps` setting into a table of lhs → command, or nil.
---@param setting boolean|table|nil
---@return table|nil
function M.resolve(setting)
  if setting == true then
    return M.defaults
  end
  if type(setting) == "table" and next(setting) ~= nil then
    return setting
  end
  return nil
end

--- label is the plain words for a command.
---@param command string
---@return string
function M.label(command)
  return M.labels[command] or (":" .. command)
end

--- spell writes an lhs the way it is typed: <localleader>s as `space s`
--- when the local leader is a space.
---@param lhs string
---@param localleader string|nil
---@return string
function M.spell(lhs, localleader)
  local function name(k)
    if k == nil or k == "" or k == "\\" then
      return "\\"
    end
    if k == " " then
      return "space "
    end
    return k
  end
  local out = lhs:gsub("<[Ll]ocal[Ll]eader>", function() return name(localleader) end)
  return out
end

--- lines is the block shown at the top of the cheat sheet, or an empty list
--- when no keys are mapped.
---@param setting boolean|table|nil the `keymaps` setting
---@param localleader string|nil vim.g.maplocalleader
---@return string[]
function M.lines(setting, localleader)
  local keys = M.resolve(setting)
  if not keys then
    return {}
  end
  local rank = {}
  for i, c in ipairs(order) do
    rank[c] = i
  end
  local rows = {}
  for lhs, command in pairs(keys) do
    rows[#rows + 1] = { key = M.spell(lhs, localleader), command = command }
  end
  table.sort(rows, function(a, b)
    local ra, rb = rank[a.command] or #order + 1, rank[b.command] or #order + 1
    if ra ~= rb then
      return ra < rb
    end
    return a.key < b.key
  end)
  local width = 0
  for _, r in ipairs(rows) do
    width = math.max(width, #r.key)
  end
  local out = { "Keys in a Weave file" }
  for _, r in ipairs(rows) do
    out[#out + 1] = "  " .. r.key .. string.rep(" ", width - #r.key + 3) .. M.label(r.command)
  end
  out[#out + 1] = ""
  return out
end

return M
