-- Buffer options for Weave source.
--
-- `commentstring` is what `gcc` and every other comment mapping reads, so
-- without it nothing knows how to comment a line out. Weave has one comment
-- form, `#` to end of line, and no block comment.
vim.bo.commentstring = "# %s"
vim.bo.comments = ":#"

-- The layout rule counts columns, so a tab would mean one thing to the editor
-- and another to the compiler. `weave fmt` indents with two spaces.
vim.bo.expandtab = true
vim.bo.shiftwidth = 2
vim.bo.tabstop = 2
vim.bo.softtabstop = 2

-- `K` looks a word up, and in a Weave buffer the thing to look it up in is
-- the reference: `:WeaveDoc` draws the word's card — a verb's type and an
-- example, or what a keyword like `through` or `ward` does. A language server
-- that provides hover takes `K` for itself when it attaches, and its hover
-- carries the same example; `:WeaveDoc!` and the toggle key reach the window
-- either way.
vim.bo.keywordprg = ":WeaveDoc"

-- `:make` checks the file and fills the quickfix list with what it finds, in
-- the same `file:line:col: message` shape every Weave error takes, a runtime
-- overflow included.
vim.bo.makeprg = vim.fn.escape(require("weave.config").get().cmd, " \\") .. " check %:S"
vim.bo.errorformat = "%f:%l:%c: %tarning: %m,%f:%l:%c: %m,%-G%.%#"
