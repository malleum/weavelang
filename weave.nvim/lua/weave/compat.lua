-- The two pieces of Neovim 0.10 the plugin leans on, for a 0.9 that lacks them.
--
-- `vim.uv` is only a new name for `vim.loop`, and `vim.system` is a friendlier
-- `jobstart`. Everything else the plugin calls is in 0.9 already, so filling in
-- these two is the difference between a plugin that works on the Neovim a
-- distribution ships and one that fails on the first save. Nothing is replaced
-- where it exists: on 0.10 and later this file does nothing at all.

if not vim.uv then
  vim.uv = vim.loop
end

if vim.system or not (vim.fn and vim.fn.jobstart) then
  return {}
end

--- system runs a command the way `vim.system` does, as far as this plugin
--- asks of it: `cwd`, `stdin` as a string, `timeout`, and a callback with
--- `code`, `stdout` and `stderr`. `:wait()` blocks for the result.
---@diagnostic disable-next-line: duplicate-set-field
vim.system = function(cmd, opts, on_exit)
  opts = opts or {}
  local result
  local out, err = { "" }, { "" }
  local timer
  local function finish(code)
    if timer then
      timer:stop()
      timer:close()
      timer = nil
    end
    result = {
      code = code,
      signal = 0,
      stdout = table.concat(out, "\n"),
      stderr = table.concat(err, "\n"),
    }
    if on_exit then
      on_exit(result)
    end
  end

  local ok, id = pcall(vim.fn.jobstart, cmd, {
    cwd = opts.cwd,
    stdout_buffered = true,
    stderr_buffered = true,
    on_stdout = function(_, data) out = data end,
    on_stderr = function(_, data) err = data end,
    on_exit = function(_, code) finish(code) end,
  })
  if not ok or id <= 0 then
    err = { "could not start " .. tostring(cmd[1]) }
    finish(127)
    return { wait = function() return result end, kill = function() end }
  end
  if opts.stdin and opts.stdin ~= true then
    vim.fn.chansend(id, opts.stdin)
  end
  vim.fn.chanclose(id, "stdin")
  if opts.timeout then
    timer = vim.uv.new_timer()
    timer:start(opts.timeout, 0, vim.schedule_wrap(function()
      vim.fn.jobstop(id)
    end))
  end

  return {
    pid = vim.fn.jobpid(id),
    kill = function() vim.fn.jobstop(id) end,
    wait = function()
      vim.fn.jobwait({ id })
      return result
    end,
  }
end

return {}
