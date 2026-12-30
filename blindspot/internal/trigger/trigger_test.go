package trigger

import (
	"fmt"
	"testing"
)

func TestConditions(t *testing.T) {
	for _, tc := range []struct {
		when     string
		paths    []string
		decision Decision
	}{
		{"", []string{"a"}, Run},
		{"changed: ['**/*.go']", []string{"a.go"}, Run},
		{"changed: ['**/*.go']", []string{"a/b/c.go"}, Run},
		{"changed: ['**.go']", []string{"dir/a.go"}, Skip},
		{"changed: ['cmd/*/main.go']", []string{"cmd/a/b/main.go"}, Skip},
		{"changed: ['cmd/**/main.go']", []string{"cmd/main.go"}, Run},
		{"changed: ['a/[a-z]?.go']", []string{"a/ab.go"}, Run},
		{"changed: ['*.go', 'docs/**']", []string{"docs/a"}, Run},
		{"changed: ['[']", []string{"a"}, Unknown},
		{"expr: '!changed([\"docs/**\"])'", []string{"main.go", "docs/a"}, Skip},
		{"expr: '!changed([\"docs/**\"])'", []string{"main.go"}, Run},
		{"expr: 'changed([\"docs/**\"])'", []string{"main.go", "docs/a"}, Run},
		{"changed: ['*.go'], expr: '!changed([\"docs/**\"])'", []string{"docs/a", "a.go"}, Skip},
		{"changed: ['*.go'], expr: '!changed([\"docs/**\"])'", []string{"other.md"}, Skip},
		{"expr: 'context.github.pull_request.draft'", []string{"a"}, Unknown},
		{"requested: true", []string{"a"}, Unknown},
		{"changed: [true]", []string{"true"}, Unknown},
		{"changed: [42]", []string{"42"}, Unknown},
		{"changed: [null, 'src/**']", []string{"src/a"}, Unknown},
		{"changed: ['src/**'], expr: null", []string{"src/a"}, Unknown},
		{"changed: ['src/**'], expr: ''", []string{"src/a"}, Unknown},
		{"changed: ['true', '42']", []string{"true"}, Run},
		{"changed: []", []string{"a"}, Unknown},
	} {
		src := "version: 1\nchecks:\n  test:\n    cmd: false\n"
		if tc.when != "" {
			src += fmt.Sprintf("    when: {%s}\n", tc.when)
		}
		results, err := Evaluate("ci.yaml", []byte(src), tc.paths)
		if err != nil || len(results) != 1 || results[0].Decision != tc.decision || results[0].Line < 3 {
			t.Errorf("%s %v: %#v %v", tc.when, tc.paths, results, err)
		}
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, src := range []string{"", "version: 2", "checks: [", "version: 1\nchecks: {x: {}, x: {}}", "version: 1\nchecks: {}\n---\nchecks: {}"} {
		if _, err := Evaluate("ci.yaml", []byte(src), []string{"a"}); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}
