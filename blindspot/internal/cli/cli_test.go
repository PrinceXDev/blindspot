package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCommands(t *testing.T) {
	t.Setenv("CHAINGUARD_BASE_REVISION", "")
	for _, tc := range []struct {
		args string
		code int
		want string
	}{
		{"", 2, "Usage:"}, {"help", 0, "Usage:"}, {"version", 0, "0.1.0-dev"}, {"version extra", 2, "unexpected"},
		{"unknown", 2, "unknown command"}, {"check", 0, ""}, {"check --help", 0, "Usage"},
		{"check --format xml", 2, "unsupported"}, {"check --files x", 2, "flag"},
		{"check --base= --head HEAD", 2, "nonempty"}, {"simulate", 2, "--files"},
		{"simulate --files ../secret", 2, "relative"}, {"simulate --files a,", 2, "relative"},
		{"simulate --files payments/checkout.go", 0, "tests run"},
		{"simulate --files docs/guide.md", 0, "documentation-only"},
		{"simulate --files docs/a,docs/b", 0, "documentation-only"},
		{"simulate --files docs2/a", 0, "tests run"},
		{"simulate --files code.go,docs/a", 1, "mixed change"},
		{"simulate --files docs/a,code.go --format json", 1, "regression"},
		{"check --format json", 0, "empty"},
		{"check --base main", 2, "Git history"},
		{"check --head other", 2, "Git history"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := Run(fstest.MapFS{}, strings.Fields(tc.args), &out, &stderr)
			got := out.String() + stderr.String()
			if code != tc.code || !strings.Contains(got, tc.want) || (tc.want == "" && got != "") {
				t.Fatalf("code %d, output %q", code, got)
			}
			if strings.HasSuffix(tc.args, " json") && !json.Valid(out.Bytes()) {
				t.Fatal("invalid JSON")
			}
		})
	}
}

func TestConfiguredRepositoryCannotPass(t *testing.T) {
	for _, name := range []string{".chainguard/ci.yaml", ".chainguard/ci/api.yaml"} {
		var out bytes.Buffer
		code := Run(fstest.MapFS{name: {}}, []string{"check", "--format", "json"}, &out, &out)
		if code != 2 || !strings.Contains(out.String(), "repository root") || !json.Valid(out.Bytes()) {
			t.Fatal(code, out.String())
		}
	}
}
