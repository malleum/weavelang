package regex

import (
	"strings"
	"testing"
)

// TestGroupsAreCounted is the number the type of a match is built from, so
// getting it wrong means a Twine of the wrong width.
func TestGroupsAreCounted(t *testing.T) {
	cases := []struct {
		pattern string
		want    int
	}{
		{`abc`, 0},
		{`\d+`, 0},
		{`(\d+)`, 1},
		{`(\d+)-(\d+)`, 2},
		{`(a(b)c)`, 2},
		{`(?:no)(yes)`, 1},
		{`(?:a)(?:b)`, 0},
		{`(a)|(b)`, 2},
		// A `(` inside a class is a character, and an escaped one is a literal.
		{`[(]`, 0},
		{`\(\)`, 0},
		{`mul\((\d+),(\d+)\)`, 2},
	}
	for _, tc := range cases {
		t.Run(tc.pattern, func(t *testing.T) {
			got, err := Groups(tc.pattern)
			if err != nil {
				t.Fatalf("%s: %v", tc.pattern, err)
			}
			if got != tc.want {
				t.Errorf("%s: got %d groups, want %d", tc.pattern, got, tc.want)
			}
		})
	}
}

// A pattern is parsed where it is written, so what is wrong with one is a
// compile error with a position in it rather than something a run finds.
func TestBadPatternsAreRefused(t *testing.T) {
	cases := []struct{ pattern, says string }{
		{`(`, "never closed"},
		{`)`, "never opened"},
		{`[a-`, "never closed"},
		{`[]`, "closed"},
		{`[z-a]`, "backwards"},
		{`*a`, "nothing before"},
		{`a**`, "on top of another"},
		{`\`, "escapes nothing"},
		{`\q`, "not an escape"},
		{`(?i)a`, "with a flag"},
		{`a{3,1}`, "wrong way round"},
		{`a{1,99999}`, "would not fit"},
		{`[\D]`, "only part of the class"},
	}
	for _, tc := range cases {
		t.Run(tc.pattern, func(t *testing.T) {
			_, err := Compile(tc.pattern)
			if err == nil {
				t.Fatalf("%s: expected a refusal", tc.pattern)
			}
			if !strings.Contains(err.Error(), tc.says) {
				t.Errorf("%s: got %q, want it to mention %q", tc.pattern, err, tc.says)
			}
		})
	}
}

// The shapes that have to compile, because they are what anyone writes.
func TestOrdinaryPatternsCompile(t *testing.T) {
	for _, pattern := range []string{
		`^abc$`, `a|b|c`, `[^a-z0-9_]+`, `a{2}`, `a{2,}`, `a{2,4}`, `a+?`, `.*?`,
		`(\w+)=(\w+)`, `\s*,\s*`, `[\d]`, `[]]`, `[a-]`, `x{`, `\.\*\+`,
		`(a*)*b`, `(|a)*`, `\n\t\r`,
	} {
		if _, err := Compile(pattern); err != nil {
			t.Errorf("%s: %v", pattern, err)
		}
	}
}

// Every jump in the program has to land on an instruction, or the machine walks
// into the middle of one. The header shifts them all, which is the one place
// that could go wrong quietly.
func TestJumpsLandOnInstructions(t *testing.T) {
	for _, pattern := range []string{
		`a|b`, `a*`, `a+`, `a?`, `(a|b)*c`, `a{2,4}`, `(a*)*b`, `[a-z]*|\d+`, `[^,]+x`, `\w+é`, `[é-ü]*`,
	} {
		prog, err := Compile(pattern)
		if err != nil {
			t.Fatalf("%s: %v", pattern, err)
		}
		starts := map[int]bool{}
		for pc := Header; pc < len(prog.Code); {
			starts[pc] = true
			pc += width(prog.Code, pc)
		}
		for pc := Header; pc < len(prog.Code); pc += width(prog.Code, pc) {
			var targets []int64
			switch prog.Code[pc] {
			case opSplit:
				targets = []int64{prog.Code[pc+1], prog.Code[pc+2]}
			case opJmp:
				targets = []int64{prog.Code[pc+1]}
			}
			for _, to := range targets {
				if !starts[int(to)] && int(to) != len(prog.Code) {
					t.Errorf("%s: a jump to %d lands mid-instruction", pattern, to)
				}
			}
		}
	}
}

// width is how many words the instruction at pc occupies, which the test needs
// to walk the program the way the machine does.
func width(code []int64, pc int) int {
	switch code[pc] {
	case opChar, opSplit:
		if code[pc] == opSplit {
			return 3
		}
		return 2
	case opJmp, opSave, opMark, opGuard:
		return 2
	case opClass:
		return 3 + 2*int(code[pc+2])
	case opAscii:
		return 4
	default:
		return 1
	}
}
