package trigger

import (
	"slices"
	"strings"
	"testing"
)

const graphFixture = `version: 1
checks:
  leaf:
    needs: [reader, wait]
  reader:
    inputs: [{path: dist, from: {check: build, output: bundle}}]
  wait:
    needs: [build]
  build:
    when: {changed: ["src/**"]}
  independent:
    inputs: [{path: tools, git: {url: example}}]
`

func TestDependencySelection(t *testing.T) {
	for _, tc := range []struct {
		path, fail string
		want       []Decision
	}{
		{"README.md", "", []Decision{Run, Skip, Run, Skip, Run}},
		{"src/main", "", []Decision{Run, Run, Run, Run, Run}},
		{"src/main", "build", []Decision{Blocked, Blocked, Blocked, Failed, Run}},
		{"src/main", "wait", []Decision{Blocked, Run, Failed, Run, Run}},
	} {
		got, err := EvaluateFailure("ci.yaml", []byte(graphFixture), []string{tc.path}, tc.fail)
		if err != nil || len(got) != len(tc.want) {
			t.Fatal(got, err)
		}
		for i, d := range tc.want {
			if got[i].Decision != d {
				t.Fatal(tc, got)
			}
		}
		if tc.fail == "build" && !slices.Equal(got[0].Chain, []string{"build", "reader", "leaf"}) {
			t.Fatal(got)
		}
	}
	for _, name := range []string{"build", "missing"} {
		if _, err := EvaluateFailure("ci.yaml", []byte(graphFixture), []string{"README.md"}, name); err == nil {
			t.Fatal(name)
		}
	}
}

func TestDependencyErrors(t *testing.T) {
	for _, body := range []string{
		"a: {needs: [b]}",
		"a: {needs: [a]}",
		"a: {needs: [b]}\n  b: {inputs: [{from: {check: a, output: bin}}]}",
		"a: {needs: bad}",
		"a: {needs: [null]}",
		"a: {inputs: [{from: {check: a}}]}",
	} {
		if _, err := Parse("ci.yaml", []byte("version: 1\nchecks:\n  "+body)); err == nil || !strings.Contains(err.Error(), "ci.yaml:") {
			t.Fatal(body, err)
		}
	}
}
