package analysis

import (
	"context"
	"fmt"
	"testing"

	"github.com/PrinceXDev/blindspot/internal/trigger"
)

func rule(t testing.TB, suffix string) trigger.Rule {
	t.Helper()
	rules, err := trigger.Parse("ci.yaml", []byte("version: 1\nchecks:\n  suite:\n    cmd: true\n"+suffix))
	if err != nil {
		t.Fatal(err)
	}
	return rules[0]
}

const negative = "    when:\n      expr: '!changed([\"docs/**\"])'\n"

func TestRegressions(t *testing.T) {
	for _, tc := range []struct{ old, next, id, level string }{
		{"", negative, "BS001", "error"},
		{negative, negative, "", ""},
		{"", "    advisory: true\n" + negative, "BS001", "warning"},
		{"", "    when: {changed: ['src/**']}", "", ""},
		{"", "    when: {changed: ['missing/**']}", "BS003", "warning"},
		{"", "    when: {requested: true}", "incomplete", "warning"},
		{"    when: {changed: ['other/**']}", negative, "", ""},
	} {
		got, err := compare(t.Context(), rule(t, tc.old), rule(t, tc.next), []string{".chainguard/ci.yaml", "docs/a", "src/b", "src/c"}, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if tc.id == "" {
			if len(got) != 0 {
				t.Fatal(got)
			}
			continue
		}
		if len(got) != 1 || got[0].Rule != tc.id || got[0].Severity != tc.level {
			t.Fatal(tc, got)
		}
	}
}

func BenchmarkMixedChange(b *testing.B) {
	files := []string{"docs/a"}
	for i := 0; i < 10000; i++ {
		files = append(files, fmt.Sprintf("src/%d.go", i))
	}
	old, next := rule(b, ""), rule(b, negative)
	b.ResetTimer()
	for b.Loop() {
		issues, err := compare(context.Background(), old, next, files, nil, true)
		if err != nil || len(issues) != 1 {
			b.Fatal(err, issues)
		}
	}
}

func TestThreeFileSuppression(t *testing.T) {
	old := rule(t, "    when: {changed: ['a/**'], expr: 'changed([\"b/**\"])'}")
	next := rule(t, negative)
	got, err := compare(t.Context(), old, next, []string{"a/x", "a/y", "b/z", "docs/readme", "ignore"}, nil, true)
	if err != nil || len(got) != 1 || got[0].Rule != "BS001" {
		t.Fatal(got, err)
	}
	e := got[0].Evidence
	if len(e) != 2 || len(e[0].Paths) != 2 || len(e[1].Paths) != 3 || e[1].Paths[2] != "docs/readme" || e[0].Before != trigger.Run || e[0].After != trigger.Run || e[1].Before != trigger.Run || e[1].After != trigger.Skip {
		t.Fatal(e)
	}
}

func TestNarrowedFilter(t *testing.T) {
	old := rule(t, "    when: {changed: ['a/**','b/**']}")
	next := rule(t, "    when: {changed: ['a/**']}")
	got, err := compare(t.Context(), old, next, []string{"a/x", "b/y", "b/z"}, nil, true)
	if err != nil || len(got) != 1 || got[0].Rule != "BS004" || len(got[0].Witness) != 2 {
		t.Fatal(got, err)
	}
}
