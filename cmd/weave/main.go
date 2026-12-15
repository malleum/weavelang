// Command weave is the compiler and toolchain for the Weave language.
//
// Usage:
//
//	weave check  file.weave    parse and check a program
//	weave lex    file.weave    print the token stream
//	weave parse  file.weave    print the syntax tree
//	weave build  file.weave    compile to a native executable
//	weave run    file.weave    compile and run, with stdin as Source
//	weave version
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	weave "github.com/malleum/weave"
	"github.com/malleum/weave/internal/build"

	"github.com/malleum/weave/internal/ast"
	"github.com/malleum/weave/internal/check"
	"github.com/malleum/weave/internal/codegen"
	"github.com/malleum/weave/internal/diag"
	"github.com/malleum/weave/internal/docs"
	"github.com/malleum/weave/internal/format"
	"github.com/malleum/weave/internal/lexer"
	"github.com/malleum/weave/internal/lsp"
	"github.com/malleum/weave/internal/parser"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/style"
	"github.com/malleum/weave/internal/token"
	"github.com/malleum/weave/internal/types"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

// cmd is shorthand for one row of the table below, and gap is the blank line
// between groups of them.
func cmd(name, args, doc string) style.Command {
	return style.Command{Name: name, Args: args, Doc: doc}
}

func gap() style.Command { return style.Command{} }

// commands is the help screen, and the only place the command list lives.
var commands = []style.Command{
	cmd("run", "file.weave", "compile and run, feeding stdin to Source"),
	cmd("build", "file.weave", "compile to a native executable"),
	cmd("check", "file.weave", "parse and check, reporting any errors"),
	cmd("fmt", "file.weave", "print in canonical form (-w rewrites; - reads stdin)"),
	cmd("repl", "[input]", "evaluate definitions and expressions as you type them"),
	cmd("test", "file.weave", "run a program against the .in/.out files beside it"),
	cmd("trace", "file.weave", "print every definition's value, one record per line"),
	gap(),
	cmd("doc", "[word]", "one word's card: type, an example, what puzzles it is for; alone, the puzzle cheat sheet"),
	cmd("verbs", "[search]", "the built-in vocabulary, with types"),
	cmd("docs", "[search]", "the docs site, with live examples; docs tutorial|spec|puzzles prints those"),
	cmd("lsp", "", "run the language server on stdin and stdout"),
	cmd("version", "", "print the compiler version"),
	gap(),
	cmd("parse", "file.weave", "print the syntax tree (for debugging the compiler)"),
	cmd("lex", "file.weave", "print the token stream (for debugging the compiler)"),
}

// help prints the title, the commands, and the one shorthand worth knowing.
func help(w io.Writer) {
	st := style.For(w)
	fmt.Fprint(w, st.Banner(version))
	fmt.Fprint(w, st.Help("commands", commands))
	fmt.Fprintf(w, "\n  %s is short for %s\n\n",
		st.Bold("weave file.weave"), st.Bold("weave run file.weave"))
}

// shortUsage is what an unrecognised command gets: the list, without the
// ceremony.
func shortUsage(w io.Writer) {
	st := style.For(w)
	fmt.Fprintf(w, "usage: %s\n\n", st.Bold("weave <command> [arguments]"))
	for _, c := range commands {
		if c.Name != "" {
			fmt.Fprintf(w, "  %s\n", c.Name)
		}
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		if !errors.Is(err, errReported) {
			fmt.Fprintf(os.Stderr, "weave: %v\n", err)
		}
		os.Exit(1)
	}
}

// errReported signals that diagnostics have already been printed, so main
// should exit non-zero without adding another message.
var errReported = errors.New("compilation failed")

func run(args []string) error {
	if len(args) == 0 {
		// Asking for help is not an error, so this goes to stdout and exits
		// zero. Getting a command wrong, below, does not.
		help(os.Stdout)
		return nil
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "check":
		return cmdCheck(rest)
	case "lex":
		return cmdLex(rest)
	case "parse":
		return cmdParse(rest)
	case "build":
		return cmdBuild(rest)
	case "run":
		return cmdRun(rest)
	case "trace":
		return cmdTrace(rest)
	case "repl":
		return cmdRepl(rest)
	case "test":
		return cmdTest(rest)
	case "fmt":
		return cmdFmt(rest)
	case "lsp":
		return lsp.Serve(os.Stdin, os.Stdout)
	case "version", "--version", "-v":
		fmt.Printf("weave %s\n", version)
		return nil
	case "doc":
		return cmdDoc(rest)
	case "verbs":
		return cmdVerbs(rest)
	case "docs":
		return cmdDocs(rest)
	case "help", "--help", "-h":
		help(os.Stdout)
		return nil
	default:
		// `weave file.weave` is `weave run file.weave`, since running a
		// program is the thing you want nine times out of ten.
		if looksLikeSource(cmd) {
			return cmdRun(args)
		}
		shortUsage(os.Stderr)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// looksLikeSource reports whether an argument names a Weave program rather
// than mistyping a command.
func looksLikeSource(arg string) bool {
	if strings.HasPrefix(arg, "-") {
		return false
	}
	if filepath.Ext(arg) == ".weave" {
		return true
	}
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir()
}

// source reads the single .weave file named by args.
func source(args []string, cmd string) (path, src string, err error) {
	return sourceWith(flag.NewFlagSet(cmd, flag.ContinueOnError), args, cmd)
}

// sourceWith is source for commands that take flags of their own.
func sourceWith(fs *flag.FlagSet, args []string, cmd string) (path, src string, err error) {
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return "", "", errReported
	}
	if fs.NArg() != 1 {
		return "", "", fmt.Errorf("usage: weave %s file.weave", cmd)
	}
	path = fs.Arg(0)
	if ext := filepath.Ext(path); ext != ".weave" && ext != "" {
		fmt.Fprintf(os.Stderr, "weave: warning: %s does not end in .weave\n", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	return path, string(b), nil
}

func cmdLex(args []string) error {
	path, src, err := source(args, "lex")
	if err != nil {
		return err
	}
	bag := diag.New(path, src)
	toks := lexer.Lex(src, bag)

	var sb strings.Builder
	depth := 0
	for _, t := range toks {
		switch t.Kind {
		case token.Indent:
			depth++
		case token.Dedent:
			depth--
		}
		fmt.Fprintf(&sb, "%-8s %s%s\n", t.Pos.String(), strings.Repeat("  ", max(depth, 0)), t)
	}
	fmt.Print(sb.String())
	return report(bag)
}

func cmdParse(args []string) error {
	path, src, err := source(args, "parse")
	if err != nil {
		return err
	}
	bag := diag.New(path, src)
	file := parser.Parse(src, bag)
	fmt.Println(ast.DumpFile(file))
	return report(bag)
}

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	showTypes := fs.Bool("types", false, "print the inferred type of each definition")
	path, src, err := sourceWith(fs, args, "check")
	if err != nil {
		return err
	}

	bag := diag.New(path, src)
	file := parser.Parse(src, bag)
	if err := report(bag); err != nil {
		return err
	}

	info := check.File(file, bag)
	if err := report(bag); err != nil {
		return err
	}

	// Code generation catches what the type system cannot: an endless `flow`
	// with nothing to stop it, a verb the runtime has no implementation for.
	// Running it here is what makes `weave check` mean "this compiles".
	codegen.Generate(file, info, bag, codegen.Options{})
	if err := report(bag); err != nil {
		return err
	}
	warn(bag)

	if *showTypes || os.Getenv("WEAVE_TYPES") != "" {
		printTypes(file, info)
	}
	st := style.For(os.Stdout)
	if file.Output() == nil {
		fmt.Fprintf(os.Stderr, "%s %s has no output expression, so it prints nothing\n",
			style.For(os.Stderr).Yellow("warning:"), path)
	}
	fmt.Printf("%s %s\n", st.Green("ok"), st.Dim(path))
	return nil
}

// printTypes lists each definition's inferred type, in source order.
func printTypes(file *ast.File, info *check.Info) {
	st := style.For(os.Stdout)
	for _, d := range file.Decls {
		if sch, ok := info.Decls[d.Name]; ok {
			fmt.Printf("%s %s\n", st.Bold(d.Name), st.Cyan(":: "+types.SchemeString(sch)))
		}
	}
	if info.Output != nil {
		fmt.Printf("%s %s\n", st.Dim("(output)"), st.Cyan(":: "+types.String(info.Output)))
	}
}

// cmdFmt prints a program in canonical form. There are no options beyond where
// the result goes: one program, one layout.
func cmdFmt(args []string) error {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	write := fs.Bool("w", false, "rewrite the file in place")
	check := fs.Bool("check", false, "exit non-zero if the file is not formatted")
	terse := fs.Bool("terse", false, "print `=`, `:` and `|` rather than `is`, `gives` and `through`")
	if err := fs.Parse(args); err != nil {
		return errReported
	}
	style := format.Wordy
	if *terse {
		style = format.Terse
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: weave fmt [-w] [-check] file.weave... (or `-` for stdin)")
	}

	changed := false
	for _, path := range fs.Args() {
		// `-` formats standard input to standard output, so an editor can
		// format a buffer it has not written to disk.
		if path == "-" {
			src, err := io.ReadAll(os.Stdin)
			if err != nil {
				return err
			}
			out, err := format.SourceStyle(string(src), "<stdin>", style)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return errReported
			}
			if *check && out != string(src) {
				fmt.Fprintln(os.Stderr, "stdin is not formatted")
				changed = true
				continue
			}
			if !*check {
				fmt.Print(out)
			}
			continue
		}

		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out, err := format.SourceStyle(string(src), path, style)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return errReported
		}
		switch {
		case *check:
			if out != string(src) {
				fmt.Fprintf(os.Stderr, "%s is not formatted\n", path)
				changed = true
			}
		case *write:
			if out == string(src) {
				continue
			}
			if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
				return err
			}
			fmt.Println(path)
		default:
			fmt.Print(out)
		}
	}
	if changed {
		return errReported
	}
	return nil
}

func cmdBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	opts := buildFlags(fs)
	path, src, err := sourceWith(fs, args, "build")
	if err != nil {
		return err
	}

	bag := diag.New(path, src)
	res, err := build.Compile(path, src, *opts, bag)
	if err != nil {
		if !bag.Empty() {
			return report(bag)
		}
		return err
	}
	warn(bag)
	printKeptC(opts, res)
	printWhy(res)
	fmt.Println(res.Executable)
	return nil
}

// printKeptC says where `-keep-c` kept the generated C. It goes to stderr, so
// that `weave build` still prints only the executable's path on stdout.
func printKeptC(opts *build.Options, res *build.Result) {
	if opts.KeepC && res != nil && res.CFile != "" {
		fmt.Fprintf(os.Stderr, "weave: the generated C is in %s\n", res.CFile)
	}
}

// printWhy prints the in-place report `-why` asked for.
//
// It goes to stderr beside the diagnostics, in the same shape, because it is
// the same kind of thing to read — a position, the line, and a caret under the
// mention that matters — and because the executable's path goes to stdout and a
// script piping one should not be handed the other. It is not an error and does
// not say it is: a program with nothing to explain prints nothing.
func printWhy(res *build.Result) {
	if res == nil || res.Why == "" {
		return
	}
	fmt.Fprintln(os.Stderr, res.Why)
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	opts := buildFlags(fs)
	path, src, err := sourceWith(fs, args, "run")
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp("", "weave-run-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	opts.Output = filepath.Join(work, "program")

	bag := diag.New(path, src)
	res, err := build.Compile(path, src, *opts, bag)
	if err != nil {
		if !bag.Empty() {
			return report(bag)
		}
		return err
	}

	warn(bag)
	printKeptC(opts, res)
	printWhy(res)

	// The program reads Source from stdin and writes its output expression to
	// stdout, so it inherits this process's streams directly.
	cmd := exec.Command(res.Executable)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		return err
	}
	return nil
}

// cmdTrace compiles the program so that it reports every top-level
// definition's value rather than its output expression, then runs it. One
// tab-separated record per definition:
//
//	LINE<TAB>NAME<TAB>VALUE
//
// A definition with arguments has no value, so its inferred type is reported
// instead; the output expression is reported with an empty name. This is what
// the editor plugin shows as ghost text, and it is deliberately dull to parse.
//
// With -timeout, a definition that will not finish reports the hourglass
// instead of a value and the rest of the file is traced without it. See
// traceUnderLimit.
func cmdTrace(args []string) error {
	fs := flag.NewFlagSet("trace", flag.ContinueOnError)
	opts := buildFlags(fs)
	// Start at the bottom of traceOptLadder: a traced program is run once and
	// thrown away, so for the small file this is for, the C compiler's own
	// optimiser is time that buys nothing. A file that turns out to do real
	// work climbs — see traceUnderLimit.
	opts.Opt = traceOptLadder[0]
	opts.Trace = true
	limit := fs.Duration("timeout", 0,
		"give up on a definition that runs longer than this and trace the rest without it")
	memory := fs.Int64("memory", 6144,
		"give up on a definition that wants more than this many megabytes; 0 for no ceiling")
	fs.StringVar(&opts.Watch, "watch", "",
		"also record what this function's names held on each call")
	path, src, err := sourceWith(fs, args, "trace")
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp("", "weave-trace-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	opts.Output = filepath.Join(work, "program")

	// A file being edited does not compile most of the time. Reporting nothing
	// for that second would blink the editor's ghost text out on every
	// keystroke — exactly when the values are being looked at — so the
	// definitions the mistake did not reach are traced anyway. See
	// internal/build/salvage.go.
	kept, dropped := build.Salvage(path, src)

	bag := diag.New(path, kept)
	res, err := build.Compile(path, kept, *opts, bag)
	if err != nil {
		if !bag.Empty() {
			// Report against the file as written, not the salvaged copy, so
			// the caret lands where the mistake is.
			whole := diag.New(path, src)
			build.Compile(path, src, *opts, whole)
			if !whole.Empty() {
				return report(whole)
			}
			return report(bag)
		}
		return err
	}
	if dropped > 0 {
		// On stderr, so a plugin reading records on stdout is unaffected and a
		// person running this by hand still learns why some lines are quiet.
		fmt.Fprintf(os.Stderr, "weave trace: %d definition(s) left out; the rest is below\n", dropped)
	}

	if *limit > 0 || *memory > 0 {
		return traceUnderLimit(path, kept, *opts, res.Executable, *limit, *memory<<20)
	}

	cmd := exec.Command(res.Executable)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		return err
	}
	return nil
}

// What a line that was cut short reports instead of a value: the hourglass for
// one that ran out of time, the slashed circle for one that asked for more
// memory than it was going to get, and the crossed square for one the
// operating system ended outright — a stack overflow past what SPEC promises a
// tail call is not, most often, since nothing else in a checked program has a
// signal to send.
//
// None of the three is an emoji. An editor that renders one double-width
// pushes every other line's ghost text out of alignment, which rules out the
// stopwatch, the alarm clock and everything in that block.
const (
	traceTimedOut   = "⧖"
	traceOverMemory = "⊘"
	traceCrashed    = "⊠"
)

// traceTurns is how many times the program may be run. The first go plus three
// more: a file with more slow definitions than that is one where the answer is
// to look at the program, not to spend the afternoon waiting on it.
const traceTurns = 4

// traceOptLadder is the optimisation levels a traced run climbs before it gives
// up on a line, and it exists because `-O0` is the right choice for the program
// trace was built for and the wrong one for any program that does work.
//
// Measured on Advent of Code 2025 day 12, cold, compiling and running:
//
//	                a trivial file   day 12
//	-O0                    0.49 s   23.75 s
//	-O1                    2.94 s    4.21 s
//	-O3                    3.66 s    4.90 s
//
// So `-O0` saves two and a half seconds of compiling and can cost twenty-two
// seconds of running, and nothing can say which of those a file is without
// trying it. Trying it is what this loop already does for a line that will not
// finish, so a timeout climbs a rung and runs again before it blames anybody:
// the fast compile is kept for the files it suits, and a file that does real
// work stops paying for it after one timeout.
//
// Only a *timeout* climbs. Running out of memory is the arena's business and
// the optimiser has no say in it, so escalating there would spend the compile
// and cut at the same place.
var traceOptLadder = []string{"-O0", "-O1", "-O3"}

// traceUnderLimit runs the traced program under limits, and keeps going when
// one of them stops it. Everything that reported is kept, the first item that
// did not gets the mark saying why, and then — exactly as Salvage does with the
// item an error is in — that item is blanked out of the source and the program
// is compiled and run again, so the lines below it report too.
//
// Time and memory are the same problem and get the same answer. A file being
// edited is full of definitions that are half written, and a half-written
// definition is as likely to ask for every byte in the machine as it is to loop
// for ever. Neither should cost more than its own line's ghost text: the tracer
// runs a program nobody asked to run.
//
// Each turn re-runs the lines above the blanked item, which is work already
// done; they reported inside the limits the first time, so it is cheap work,
// and it buys a program that needs no way of being resumed part way through.
func traceUnderLimit(path, src string, opts build.Options, exe string, limit time.Duration, memory int64) error {
	// The program is run more than once and reads Source from stdin, so stdin
	// has to be held rather than handed over.
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}

	var out strings.Builder
	reported := map[int]bool{}
	after := 0
	rung := 0 // how far up traceOptLadder this program has been compiled
	for turn := 0; ; {
		stdout, cut, err := runFor(exe, in, limit, memory)
		if err != nil {
			return err
		}
		// A record for a line already reported is the same record, from the
		// same program on the same input. The first one is the one to keep.
		var seen []int
		for _, rec := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
			if strings.HasPrefix(rec, "@") {
				// A watched call's records carry their own call number and
				// belong to no line, so there is nothing to keep them in step
				// with. Only the first turn's are kept; a later turn would
				// repeat the same calls under the same numbers.
				if turn == 0 {
					out.WriteString(rec)
					out.WriteByte('\n')
				}
				continue
			}
			line, ok := recordLine(rec)
			if !ok {
				continue
			}
			seen = append(seen, line)
			if !reported[line] {
				out.WriteString(rec)
				out.WriteByte('\n')
			}
		}
		// Marked after the whole run, so a line that legitimately reports twice
		// is not silenced the second time by its own first record.
		for _, line := range seen {
			reported[line] = true
		}

		if cut == "" {
			break
		}

		// Out of time, and there is a faster build to be had: take it and run
		// the same program again rather than giving up on a line. This does not
		// spend a turn — a turn is a definition abandoned, and nothing has been
		// abandoned yet.
		if cut == traceTimedOut && rung+1 < len(traceOptLadder) {
			rung++
			next := opts
			next.Opt = traceOptLadder[rung]
			trimmed, _ := build.Salvage(path, src)
			bag := diag.New(path, trimmed)
			res, err := build.Compile(path, trimmed, next, bag)
			if err == nil {
				opts, exe = next, res.Executable
				continue
			}
			// It compiled at the level below, so this is the C compiler having
			// an opinion about the harder one. Carry on with what works.
			rung = len(traceOptLadder)
		}

		turn++
		item, found := build.Unreported(build.Items(src), reported, after)
		if !found {
			// The program was cut short with every item accounted for, so there
			// is no line to blame and nothing a further turn would add.
			break
		}
		fmt.Fprintf(&out, "%d\t%s\t%s\n", item.Line, item.Name, cut)
		after = item.Line
		if turn >= traceTurns {
			break
		}

		src = build.Blank(src, item.Line)
		// Whatever needed the blanked item cannot compile without it, and
		// Salvage is what takes those out.
		trimmed, _ := build.Salvage(path, src)
		bag := diag.New(path, trimmed)
		res, err := build.Compile(path, trimmed, opts, bag)
		if err != nil {
			// Nothing left that compiles. What has reported still stands.
			break
		}
		src, exe = trimmed, res.Executable
	}

	fmt.Print(out.String())
	return nil
}

// recordLine reads the line number off a trace record, and reports whether the
// text was one.
func recordLine(rec string) (int, bool) {
	tab := strings.IndexByte(rec, '\t')
	if tab <= 0 {
		return 0, false
	}
	line, err := strconv.Atoi(rec[:tab])
	if err != nil || line <= 0 {
		return 0, false
	}
	return line, true
}

// runFor runs the traced program with the given Source, and reports what it
// printed along with the mark for whatever cut it short — empty when nothing
// did. The runtime flushes every record as it writes it, so what arrived before
// the axe fell is what comes back.
//
// The two ceilings are enforced from different sides, because they have to be.
// Time is the tracer's to keep: a program that will not finish cannot be asked
// to notice. Memory is the program's own, since only it knows what it has
// taken — every byte it gets from the operating system goes through one place
// in the runtime, and that place counts. It comes in through the environment so
// that a traced program and a run one are the same program.
func runFor(exe string, in []byte, limit time.Duration, memory int64) (string, string, error) {
	ctx := context.Background()
	if limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}

	var stdout strings.Builder
	cmd := exec.CommandContext(ctx, exe)
	cmd.Stdin = bytes.NewReader(in)
	cmd.Stdout = &stdout
	cmd.Stderr = os.Stderr
	if memory > 0 {
		cmd.Env = append(os.Environ(), fmt.Sprintf("WEAVE_MEM_CAP=%d", memory))
	}
	// Without this the wait sits on the pipe until whatever the killed program
	// left behind closes it.
	cmd.WaitDelay = time.Second

	err := cmd.Run()
	if ctx.Err() != nil {
		return stdout.String(), traceTimedOut, nil
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if exit.ExitCode() == wOverMemory {
				return stdout.String(), traceOverMemory, nil
			}
			if exit.ExitCode() == wStack {
				// A recursion that ran out of stack. The runtime has said so on
				// stderr; this line is the one that needed it.
				return stdout.String(), traceCrashed, nil
			}
			if exit.ExitCode() == -1 {
				// Killed by a signal rather than an exit call of its own.
				// Running out of stack used to be the usual reason and now
				// says so itself (see wStack), so this is what is left: a
				// crash nothing in the runtime got to explain. Without this the
				// line that needed the crashed definition reported nothing at
				// all, with nothing anywhere to say a crash was why.
				fmt.Fprintf(os.Stderr, "weave trace: %s\n", exit)
				return stdout.String(), traceCrashed, nil
			}
			// A program that stopped for a reason of its own has said why on
			// stderr, and what it reported before stopping is still worth
			// showing. It is not a line anybody can mark.
			return stdout.String(), "", nil
		}
		return "", "", err
	}
	return stdout.String(), "", nil
}

// wOverMemory is W_EXIT_OVER_MEMORY from the runtime: what a program exits with
// when it has gone past WEAVE_MEM_CAP. Kept in step by a test.
const wOverMemory = 9

// wStack is W_EXIT_STACK: what a program exits with when a recursion ran out
// of stack, after saying so. Kept in step by the same test.
const wStack = 10

// defaultCacheDir is where the compiled runtime is kept between runs. The
// cache is keyed by the runtime's contents and the flags it was built with, so
// a stale entry is impossible; WEAVE_CACHE overrides the location and an empty
// value turns caching off.
func defaultCacheDir() string {
	if dir, set := os.LookupEnv("WEAVE_CACHE"); set {
		return dir
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "weave")
}

// buildFlags registers the flags shared by build, run and repl.
func buildFlags(fs *flag.FlagSet) *build.Options {
	opts := &build.Options{CacheDir: defaultCacheDir()}
	fs.StringVar(&opts.Output, "o", "", "write the executable here")
	fs.StringVar(&opts.CC, "cc", "", "C compiler to use (default: clang)")
	fs.StringVar(&opts.Opt, "opt", "-O3", "optimisation level passed to the C compiler")
	fs.BoolVar(&opts.KeepC, "keep-c", false, "keep the generated C")
	fs.BoolVar(&opts.Verbose, "v", false, "print the C compiler command")
	fs.BoolVar(&opts.DisableFusion, "no-fuse", false,
		"compile Thread chains one runtime call per stage")
	fs.BoolVar(&opts.DisableSpecialize, "no-specialize", false,
		"use the general prelude verbs instead of typed primitive helpers")
	fs.BoolVar(&opts.WrapOverflow, "wrap", false,
		"let Earth arithmetic wrap round on overflow instead of stopping the program (faster in tight arithmetic loops)")
	// Checking is the default now; the old flag that asked for it still works.
	fs.Bool("overflow", true, "stop the program when Earth arithmetic overflows (the default; see -wrap)")
	fs.BoolVar(&opts.DisableRegions, "no-regions", false,
		"keep a fused loop turn's storage instead of handing it back when the turn ends")
	fs.BoolVar(&opts.DisableInPlace, "no-in-place", false,
		"copy on every grid update instead of writing through when unshared")
	fs.BoolVar(&opts.DisableRelease, "no-release", false,
		"keep every Thread a function builds instead of freeing the dead ones")
	fs.BoolVar(&opts.Tally, "tally", false,
		"report, on exit, what was holding the heap at its largest and where it came from")
	fs.BoolVar(&opts.Why, "why", false,
		"report, while compiling, every collection that has to be copied every turn rather than written through, and what lost it")
	return opts
}

// report prints any diagnostics and returns errReported if there were errors.
func report(bag *diag.Bag) error {
	if bag.Empty() {
		return nil
	}
	st := style.For(os.Stderr)
	fmt.Fprintln(os.Stderr, bag.Rendered(st))
	n := bag.Len()
	fmt.Fprintf(os.Stderr, "\n%s\n", st.Red(fmt.Sprintf("%d error%s", n, plural(n))))
	return errReported
}

// warn prints the warnings of a compilation that succeeded. They go to stderr,
// like the diagnostics, so that a program's own output is untouched.
func warn(bag *diag.Bag) {
	if len(bag.Warnings()) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, bag.RenderedWarnings(style.For(os.Stderr)))
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// cmdVerbs prints the built-in vocabulary. With an argument it filters by name,
// type or description, so `weave verbs Knot` answers "what works on
// coordinates" and `weave verbs Web` answers it for maps.
// cmdDocs serves the documentation site on localhost, where every example
// runs, or writes it out as static pages. See docsrun.go.
func cmdDocs(args []string) error {
	fs := flag.NewFlagSet("docs", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	port := fs.Int("port", 7373, "port to serve on; 0 chooses a free one")
	out := fs.String("o", "", "write the site into this directory instead of serving it")
	if err := fs.Parse(args); err != nil {
		return errReported
	}
	if fs.NArg() > 0 {
		return docsBooks(fs.Args())
	}

	if *out != "" {
		if strings.HasSuffix(*out, ".html") {
			return fmt.Errorf("weave docs -o now writes a whole site: give it a directory, not %s", *out)
		}
		if err := docs.NewSite().Export(*out); err != nil {
			return err
		}
		st := style.For(os.Stdout)
		fmt.Printf("%s %s\n", st.Accent("wrote the docs to"), filepath.Join(*out, "index.html"))
		fmt.Println(st.Dim("examples there show what they print; `weave docs` serves the same pages with every example live"))
		return nil
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	return serveDocs(ln)
}

// docsBooks prints the tutorial or the specification the compiler was built
// with, whole or the sections a search names. They are the answer to anything
// about the language that is not one verb, and a compiler installed from a
// package has no other copy of either.
//
//	weave docs tutorial              the whole tutorial
//	weave docs spec guards           the spec's sections titled with "guards"
//	weave docs puzzles grid          the puzzle index's section on grids
//	weave docs named fields          all three, searched
func docsBooks(args []string) error {
	type book struct{ name, text string }
	books := []book{{"tutorial", weave.Tutorial}, {"spec", weave.Spec}, {"puzzles", weave.Puzzles}}
	switch strings.ToLower(args[0]) {
	case "tutorial":
		books, args = books[:1], args[1:]
	case "spec", "specification":
		books, args = books[1:2], args[1:]
	case "puzzles", "puzzle", "shapes":
		books, args = books[2:], args[1:]
	}
	query := strings.Join(args, " ")
	if query == "" {
		fmt.Print(books[0].text)
		return nil
	}

	st := style.For(os.Stdout)
	shown := 0
	var mentions []string
	hintBook := ""
	for _, b := range books {
		titled, mentioned := docs.Lookup(b.text, query)
		for _, s := range titled {
			if shown > 0 {
				fmt.Println()
			}
			if len(books) > 1 {
				fmt.Println(st.Dim("── from the " + b.name))
			}
			fmt.Print(s.Text)
			shown++
		}
		for _, s := range mentioned {
			if hintBook == "" {
				hintBook = b.name
			}
			mentions = append(mentions, fmt.Sprintf("  %s  %s", st.Dim(fmt.Sprintf("%-8s", b.name)), s.Title))
		}
	}
	if shown > 0 {
		return nil
	}
	if len(mentions) == 0 {
		where := "tutorial, the spec or the puzzle index"
		if len(books) == 1 {
			where = books[0].name
		}
		fmt.Printf("nothing in the %s mentions %q\n", where, query)
		fmt.Println(st.Dim(fmt.Sprintf("`weave verbs %s` searches the built-in verbs", query)))
		return errReported
	}
	fmt.Printf("no heading names %q; it is mentioned under:\n", query)
	const most = 25
	for i, m := range mentions {
		if i == most {
			fmt.Printf("  %s\n", st.Dim(fmt.Sprintf("and %d more", len(mentions)-most)))
			break
		}
		fmt.Println(m)
	}
	fmt.Println(st.Dim("print one with `weave docs " + hintBook + " <words from its heading>`"))
	return nil
}

func cmdVerbs(args []string) error {
	fs := flag.NewFlagSet("verbs", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	asMarkdown := fs.Bool("md", false, "write the reference as Markdown")
	if err := fs.Parse(args); err != nil {
		return errReported
	}
	query := strings.Join(fs.Args(), " ")

	if *asMarkdown {
		fmt.Print(prelude.Markdown(referenceTitle, referencePreamble))
		return nil
	}

	st := style.For(os.Stdout)
	shown := 0
	// A module's verbs are searched too. They are not in scope until a file
	// says `daes daemar`, but somebody asking `weave verbs` what draws a screen
	// is asking exactly so they can find that out.
	groups := append(prelude.Groups(), prelude.ModuleGroups()...)
	for _, g := range groups {
		var lines []prelude.Entry
		for _, e := range g.Entries {
			if prelude.Matches(e, query) {
				lines = append(lines, e)
			}
		}
		if len(lines) == 0 {
			continue
		}
		fmt.Printf("\n%s\n", st.Accent(g.Name))
		for _, e := range lines {
			shown++
			// What it is called elsewhere leads, since that is the word most
			// people arrive knowing.
			desc := st.Dim(e.Doc)
			if aka := prelude.Elsewhere[e.Name]; aka != "" {
				desc = st.Accent(aka) + st.Dim(" — "+e.Doc)
			}
			fmt.Printf("  %s %s\n    %s\n",
				st.Bold(e.Name),
				st.Cyan(":: "+withWhere(e)),
				desc)
		}
	}
	if shown == 0 {
		fmt.Printf("no built-in matches %q\n", query)
		return errReported
	}
	fmt.Printf("\n%s\n", st.Dim(fmt.Sprintf("%d of %d built-ins", shown, len(prelude.AllValues()))))
	return nil
}

func withWhere(e prelude.Entry) string {
	if e.Where == "" {
		return e.Sig
	}
	return e.Sig + "  where " + e.Where
}

const referenceTitle = "The Weave vocabulary"

const referencePreamble = `Every built-in, with its type. This file is generated — ` +
	"`weave verbs -md`" + ` — from
` + "`internal/prelude/prelude.go`" + `, which the compiler parses at start-up, so the
signatures here are the signatures the type checker uses and cannot drift from
them.

At a terminal, ` + "`weave verbs`" + ` prints the same thing, and ` + "`weave verbs Knot`" + ` filters
it — by name, by type, or by description, so searching for a type answers
"what works on one of these".

Two conventions run through the whole table, and the difference is deliberate.
**Sequence transforms are data-last**, so partial application composes with the
pipeline: ` + "`sift even`" + ` is a function still waiting for its Thread. **Keyed
collections take the collection first**, because a grid or a map is usually the
fixed thing being consulted rather than the thing flowing through. ` + "`_`" + ` bridges
the two when you want the second form in a chain: ` + "`w | get _ \"a\"`" + `.`
