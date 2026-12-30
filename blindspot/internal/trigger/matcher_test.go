package trigger

import (
	"path"
	"strings"
	"testing"
)

// Enumerate how many directories each globstar consumes independently of the
// streaming matcher. Keep generated cases small to bound the reference cost.
func reference(pattern, parts []string) bool {
	if len(pattern) == 0 {
		return len(parts) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(parts); i++ {
			if reference(pattern[1:], parts[i:]) {
				return true
			}
		}
		return false
	}
	if len(parts) == 0 {
		return false
	}
	ok, _ := path.Match(pattern[0], parts[0])
	return ok && reference(pattern[1:], parts[1:])
}

func TestStreamingMatchesReference(t *testing.T) {
	segments := []string{"a", "b", "*", "**", "?", "[a-b]"}
	files := []string{"a", "b", "x", "a/b", "a/b/c", "a/a/a/a", "a/\u03bb", "b/a b", "a/.test", "a/b/a/b/b"}
	for _, a := range segments {
		for _, b := range segments {
			for _, c := range segments {
				pattern := []string{a, b, c}
				for _, file := range files {
					want := reference(pattern, strings.Split(file, "/"))
					if got := matchPath(pattern, file); got != want {
						t.Fatalf("%q on %q: got %t want %t", pattern, file, got, want)
					}
				}
			}
		}
	}
}

func TestDeepPatterns(t *testing.T) {
	for _, depth := range []int{30, 31, 32, 100} {
		prefix := strings.Repeat("nested/", depth)
		pattern := strings.Split(prefix+"**/test?.go", "/")
		if !matchPath(pattern, prefix+"test1.go") || !matchPath(pattern, prefix+"a/b/test2.go") || matchPath(pattern, prefix+"test12.go") {
			t.Fatal(depth)
		}
	}
}

func FuzzMatchPath(f *testing.F) {
	f.Add("**/*.go", "src/main.go")
	f.Add("**/**/a", "a")
	f.Add("*/[a-z]?", "src/a1")
	f.Fuzz(func(t *testing.T, glob, file string) {
		if len(glob) > 80 || len(file) > 120 || strings.Count(glob, "/") > 5 || strings.Count(file, "/") > 6 {
			return
		}
		parts := strings.Split(glob, "/")
		if matchPath(parts, file) != reference(parts, strings.Split(file, "/")) {
			t.Fatalf("mismatch %q %q", glob, file)
		}
	})
}
