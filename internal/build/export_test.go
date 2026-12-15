package build

// SetTestCache shares one runtime cache across every program the tests build.
func SetTestCache(dir string) { testCache = dir }
