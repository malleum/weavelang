package build_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/malleum/weave/internal/build"
)

// TestMain compiles the runtime once for the whole run. Without it every test
// program recompiles all of the runtime's C at -O3, which is most of what the
// tests would otherwise spend their time on.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "weave-test-cache-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	build.SetTestCache(dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
