package cli

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

func TestEvaluate(t *testing.T) {
	root := fstest.MapFS{".chainguard/ci.yaml": {Data: []byte(`version: 1
checks:
  payments:
    cmd: go test ./...
    when:
      expr: '!changed(["docs/**"])'
`)}, "manual.yaml": {Data: []byte("version: 1\nchecks:\n  db:\n    when: {requested: true}\n")}}
	for _, tc := range []struct {
		args string
		code int
		want string
	}{
		{"evaluate -- code.go", 0, ".chainguard/ci.yaml:6 payments run"},
		{"evaluate --format json -- code.go docs/a", 0, "\"decision\":\"skip\""},
		{"evaluate --config manual.yaml -- a", 2, "unknown"},
		{"evaluate --config missing -- a", 2, "missing"},
		{"evaluate -- ../file", 2, "invalid path"},
		{"evaluate --format xml -- a", 2, "usage"},
		{"evaluate", 2, "usage"},
		{"evaluate --help", 0, "Usage"},
	} {
		var output bytes.Buffer
		if code := Run(root, strings.Fields(tc.args), &output, &output); code != tc.code || !strings.Contains(output.String(), tc.want) {
			t.Errorf("%q: %d %s", tc.args, code, output.String())
		}
	}
}
