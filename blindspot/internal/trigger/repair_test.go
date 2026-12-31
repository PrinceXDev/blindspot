package trigger

import (
	"strings"
	"testing"
)

func TestVetoSourceBoundaries(t *testing.T) {
	const prefix = "version: 1\nchecks:\n  tests:\n    cmd: echo ok\n"
	const veto = "    when:\n      expr: '!changed([\"docs/**\"])'"
	for _, sep := range []string{"\n", "\r\n"} {
		data := strings.ReplaceAll(prefix+veto, "\n", sep)
		edit, ok := RemoveVeto([]byte(data), "tests")
		if !ok || edit.Count != 2 || string(edit.Candidate) != strings.ReplaceAll(prefix, "\n", sep) {
			t.Fatal(edit)
		}
	}
	for _, condition := range []string{veto + " # keep", strings.Replace(veto, "!changed", "changed", 1),
		"    when: {expr: '!changed([\"a\"])'}", "    when: &guard\n      expr: '!changed([\"a\"])'",
		"    when:\n      expr: >-\n        !changed([\"a\"])", "    when:\n      requested: true"} {
		if _, ok := RemoveVeto([]byte(prefix+condition), "tests"); ok {
			t.Fatal(condition)
		}
	}
}
