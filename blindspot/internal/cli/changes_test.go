package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestChanges(t *testing.T) {
	t.Chdir(t.TempDir())
	run := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, output)
		}
	}
	run("init", "-q")
	if err := os.WriteFile("app.go", []byte("package app"), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "app.go")
	run("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "first")
	for _, tc := range []struct {
		args, env string
		code      int
		want      string
	}{
		{"changes", "", 0, "added \"app.go\""},
		{"changes --format json", "HEAD", 0, "\"changes\":[]"},
		{"changes --base HEAD", "missing", 0, ""},
		{"changes", "missing", 2, "cannot resolve"},
		{"changes --base=", "", 2, "invalid"},
		{"changes --format bad", "", 2, "invalid"},
		{"changes --help", "", 0, "Usage"},
		{"changes --unknown", "", 2, "flag"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			t.Setenv("CHAINGUARD_BASE_REVISION", tc.env)
			var output bytes.Buffer
			code := Run(os.DirFS("."), strings.Fields(tc.args), &output, &output)
			if code != tc.code || !strings.Contains(output.String(), tc.want) || (tc.want == "" && output.Len() != 0) {
				t.Fatal(code, output.String())
			}
			if strings.HasSuffix(tc.args, " json") && !json.Valid(output.Bytes()) {
				t.Fatal(output.String())
			}
		})
	}
}
