-- Errors as diagnostics, for a buffer the language server is not attached to.
--
-- `weave trace` leaves out the definitions a compile error reached and traces
-- the rest, which keeps the ghost text steady while a line is being typed —
-- but on its own it means a mistake shows as nothing at all: a line with no
-- value and no reason. So each save also runs `weave check`, and reads the
-- runtime error a run stopped on out of the tracer's stderr, and puts both on
-- the lines they name, where `]d`, `:lua vim.diagnostic.setqflist()` and every
-- statusline already know how to find them.

require("weave.compat")

local M = {}

local config = require("weave.config")

M.ns = vim.api.nvim_create_namespace("weave-errors")

--- parse reads the compiler's messages out of its output: a
--- `file:line:col: message` line, optionally `warning: ` first, with the
--- `hint:` line under it folded into the message. Lines naming another file
--- are left out, since they are not this buffer's.
---@param text string
---@param file string|nil the buffer's path, to keep only its messages
---@return table[] diagnostics, 0-based as vim.diagnostic wants them
function M.parse(text, file)
  local base = file and vim.fs.basename(file)
  local out, last = {}, nil
  for line in vim.gsplit(text or "", "\n", { plain = true }) do
    local path, lnum, col, msg = line:match("^(.-):(%d+):(%d+): (.*)$")
    if path and (not base or vim.fs.basename(path) == base) then
      local severity = vim.diagnostic.severity.ERROR
      local warn = msg:match("^warning: (.*)$")
      if warn then
        severity, msg = vim.diagnostic.severity.WARN, warn
      end
      last = {
        lnum = tonumber(lnum) - 1,
        col = tonumber(col) - 1,
        message = msg,
        severity = severity,
        source = "weave",
      }
      out[#out + 1] = last
    elseif path then
      last = nil
    else
      local hint = line:match("^%s*hint: (.*)$")
      if hint and last then
        last.message = last.message .. "\nhint: " .. hint
        last = nil
      end
    end
  end
  return out
end

--- lsp_attached reports whether the language server is reporting on a buffer
--- already, in which case its compile errors are the ones to show.
---@param buf integer
---@return boolean
function M.lsp_attached(buf)
  local get = vim.lsp.get_clients or vim.lsp.get_active_clients
  return #get({ bufnr = buf, name = "weave" }) > 0
end

--- check runs `weave check` over a file and hands back its diagnostics.
---@param file string
---@param done fun(diags: table[])
function M.check(file, done)
  local cfg = config.get()
  vim.system({ cfg.cmd, "check", file }, {
    cwd = vim.fs.dirname(file),
    timeout = cfg.timeout_ms * 2,
  }, function(res)
    vim.schedule(function()
      done(M.parse((res.stdout or "") .. "\n" .. (res.stderr or ""), file))
    end)
  end)
end

--- set shows a buffer's diagnostics, replacing the last lot.
---@param buf integer
---@param diags table[]
function M.set(buf, diags)
  if vim.api.nvim_buf_is_valid(buf) then
    vim.diagnostic.set(M.ns, buf, diags)
  end
end

--- clear takes them away.
---@param buf integer
function M.clear(buf)
  if vim.api.nvim_buf_is_valid(buf) then
    vim.diagnostic.reset(M.ns, buf)
  end
end

return M
