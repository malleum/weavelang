package codegen

import (
	"strings"
	"testing"
)

// `twist` with a function the compiler can see is compiled as read, apply,
// mend: no closure is built for a partly applied verb, and the runtime's
// `twist` is not called. A closure per turn was what made a sieve written with
// `twist` take 4 GB.
func TestTwistAppliesItsFunctionInline(t *testing.T) {
	for _, fn := range []string{"(add (mul 10 e))", "(x : add x e)"} {
		t.Run(fn, func(t *testing.T) {
			src := "limit is 100\n\n" +
				"houses is span 1 limit | braid (h e : span 1 (div limit e) | braid (g k : twist (mul k e) " + fn + " g) h) (copies (inc limit) 0)\n\n" +
				"houses | sum\n"
			c := generate(t, src)
			if strings.Contains(c, "wp_twist") {
				t.Errorf("expected twist to be written out, not called:\n%s", c)
			}
			if strings.Contains(c, "w_closure_value") {
				t.Errorf("expected no closure for the function twist applies:\n%s", c)
			}
			if !strings.Contains(c, "wp_mend_owned") {
				t.Errorf("expected the fold's twist to write through:\n%s", c)
			}
		})
	}
}
