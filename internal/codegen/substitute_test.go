package codegen

import (
	"strings"
	"testing"
)

// `twist to (twist vals (weld [x])) xs` used to build `weld [x]` as a closure
// and call it through w_call for every element; the field update it is handed
// to now says `weld` directly.
func TestAPartlyAppliedVerbHandedToAnInlinedUpdateIsNotAClosure(t *testing.T) {
	src := "Rec is Rec (vals (Thread Earth)) (n Earth)\n\n" +
		"grow xs i is twist (mod i 3) (twist vals (weld [i])) xs\n\n" +
		"under 20 through braid grow (copies 3 (Rec [] 0)) as vals as len through sum\n"
	c := generate(t, src)
	if strings.Contains(c, "wrap_weld") {
		t.Errorf("weld was built as a closure:\n%s", c)
	}
	if !strings.Contains(c, "wp_weld(") {
		t.Errorf("weld is not called directly:\n%s", c)
	}
}
