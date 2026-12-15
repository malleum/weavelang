-- Settings for weave.nvim. Everything has a default that works, so
-- `require("weave").setup()` with no arguments is a complete configuration.

local M = {}

local defaults = {
  --- The compiler. A bare name is looked up on PATH.
  cmd = "weave",

  --- Show each definition's value at the end of its line, from the moment a
  --- Weave file is opened. Off means nothing happens until `:WeaveTrace`.
  auto = true,

  --- Re-run on write. Tracing compiles and runs the program, so this is tied
  --- to saving rather than to typing.
  on_save = true,

  --- Where the input comes from: the file of this name in the program's own
  --- directory. `in` is what `:AocInput` saves the puzzle input as.
  input = "in",

  --- The sample you pasted in to check your answer. `:WeaveInputToggle` swaps
  --- between this and the real input; the first of these names that exists in
  --- the program's directory is the one used.
  test_inputs = { "test", "test.txt", "example", "example.txt", "small", "small.txt" },

  --- Only when there is no `in`: the largest file in the program's directory
  --- matching one of these, and failing that the largest file there that is
  --- not Weave source. A test input is never picked this way.
  input_patterns = { "*.txt", "*.in", "*.input", "input*" },

  --- Give up on a definition that will not finish. Tracing evaluates every
  --- definition, including ones the answer does not depend on. One that runs
  --- past this shows an hourglass instead of a value, and the rest of the file
  --- is traced without it — so a slow part two costs its own ghost text and
  --- nobody else's.
  timeout_ms = 5000,

  --- The same bargain for memory: a definition that asks for more than this
  --- many megabytes is stopped and shows `⊘`. A half-written definition is as
  --- likely to allocate the whole machine as it is to loop for ever, and this
  --- is running on every save.
  memory_mb = 6144,

  --- How wide one cell of the call window may be. A recursion is read by
  --- comparing calls, which wants columns that line up more than it wants any
  --- one value in full. See :WeaveCalls.
  call_width = 28,

  --- What the ghost text looks like.
  prefix = "  = ",
  highlight = "WeaveTrace",
  max_width = 120,

  --- Advent of Code, from inside the editor. See lua/weave/aoc.lua.
  aoc = {
    --- Fetch the input on opening a Weave file that sits in a `.../YEAR/DAY/`
    --- directory, if it is not already there. It is fetched once and never
    --- again: the input does not change.
    auto_input = true,

    --- Where the session cookie is. Empty means `advent_of_code/.session` at
    --- the top of the repository the file is in — a file rather than a
    --- setting, because a setting ends up committed and a cookie is a
    --- credential.
    session_file = "",

    --- What the fetched files are called, in the program's own directory.
    input_name = "in",
    problem_name = "problem.md",

    --- What fetching the problem saves of its worked example, beside the
    --- program: part one's sample goes in the first of `test_inputs` (unless
    --- one is there already), part two's in this when it has its own, and the
    --- answers the text gives for them in `expect`. :AocCheck runs the program
    --- against them, and :AocSubmit does too before it sends anything.
    test2_name = "test2",
    expect_name = "expect",

    --- Run the program on the example before submitting, and hold the answer
    --- back if the example comes out wrong. `:AocSubmit!` sends it anyway.
    check_before_submit = true,

    --- Run the examples on every save as well, and put each part's verdict
    --- beside its answer on the real input: `= 1195  ex 3 ✓`. It costs one
    --- extra compile per save, and nothing at all on a day with no `expect`.
    check_on_save = true,

    --- Where `:AocDay` puts a new day. Empty means the folder the years sit
    --- in, worked out from the file being edited, or `advent_of_code` at the
    --- top of the repository.
    root = "",

    --- How a day's folder is named under the root: `{year}`, `{day}`, and
    --- `{day2}` for the day with a leading zero.
    layout = "{year}/{day}",

    --- What `:AocDay` calls the program it makes.
    file_name = "w.weave",

    --- The program a new day starts with: lines, with `{year}` and `{day}`
    --- filled in, or a function of the year and the day that returns them.
    --- The first bare chain is part one and the second part two.
    template = {
      "# {year} day {day}",
      "",
      "input is Source through lines",
      "",
      "input through len",
      "",
      "input through len",
    },

    --- Named in every request, because the site asks that automated ones name
    --- a person. Put your own contact here.
    user_agent = "github.com/malleum/weave nvim plugin",

    host = "https://adventofcode.com",
    timeout_ms = 20000,
  },

  --- Show compile errors, and the runtime error that stopped a run, as
  --- diagnostics after each save. Compile errors are left to the language
  --- server when one is attached to the buffer.
  diagnostics = true,

  --- Buffer-local mappings in Weave files. `true` sets the ones below;
  --- a table of `{ lhs = "Command args" }` sets those instead.
  ---
  ---   <localleader>s  :AocSubmit        <localleader>c  :AocCheck
  ---   <localleader>p  :AocProblem       <localleader>t  :WeaveInputToggle
  ---   <localleader>n  :AocDay next      <localleader>N  :AocDay prev
  ---   <localleader>w  :AocTime          <localleader>v  :WeaveCalls
  keymaps = false,

  --- Start the language server for Weave buffers. Leave this off if your
  --- configuration already starts it — two clients on one buffer is twice the
  --- diagnostics.
  lsp = false,
}

local current = vim.deepcopy(defaults)

function M.setup(opts)
  current = vim.tbl_deep_extend("force", vim.deepcopy(defaults), opts or {})
  return current
end

function M.get()
  return current
end

M.defaults = defaults

return M
