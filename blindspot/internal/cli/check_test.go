package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCheckRevisionCycle(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CHAINGUARD_BASE_REVISION", "")
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "test@example.invalid")
	git("config", "commit.gpgsign", "false")
	for _, dir := range []string{".chainguard", "payments", "docs"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("payments/pay.go", "package pay")
	write("docs/pay.md", "documentation")
	const prefix = "version: 1\nchecks:\n  payment-tests:\n    cmd: false\n"
	commit := func(suffix string) {
		write(".chainguard/ci.yaml", prefix+suffix)
		git("add", "-A")
		git("commit", "-qm", "workflow")
	}
	check := func(code int, want string) {
		t.Helper()
		var out bytes.Buffer
		got := Run(os.DirFS("."), []string{"check", "--format", "json"}, &out, &out)
		if got != code || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), want) {
			t.Fatalf("want %d %s, got %d %s", code, want, got, out.String())
		}
	}
	check(0, "empty")
	t.Setenv("CHAINGUARD_BASE_REVISION", "missing")
	check(2, "cannot resolve")
	t.Setenv("CHAINGUARD_BASE_REVISION", "")
	commit("")
	check(0, "empty")
	git("tag", "baseline")
	t.Setenv("CHAINGUARD_BASE_REVISION", "baseline")
	commit("    when:\n      expr: '!changed([\"docs/**\"])'\n")
	check(1, `"witness":["payments/pay.go","docs/pay.md"]`)
	var text bytes.Buffer
	if code := Run(os.DirFS("."), []string{"check"}, &text, &text); code != 1 || !strings.Contains(text.String(), ".chainguard/ci.yaml:6 [error BS001]") {
		t.Fatal(code, text.String())
	}
	const positive = "    when:\n      changed: ['payments/**']\n"
	commit(positive)
	check(0, "empty")
	git("tag", "fixed")
	t.Setenv("CHAINGUARD_BASE_REVISION", "fixed")
	git("mv", "payments/pay.go", "checkout.go")
	git("commit", "-qm", "move")
	check(0, "BS002")

	t.Setenv("CHAINGUARD_BASE_REVISION", "baseline")
	commit("    advisory: true\n")
	check(0, "BS005")
	var strict bytes.Buffer
	if Run(os.DirFS("."), []string{"check", "--strict"}, &strict, &strict) != 1 || !strings.Contains(strict.String(), "BS005") {
		t.Fatal(strict.String())
	}
	write(".chainguard/ci.yaml", "version: 1\nchecks:\n  other:\n    cmd: true\n")
	git("commit", "-qam", "replace")
	check(0, "BS006")
	git("rm", ".chainguard/ci.yaml")
	git("commit", "-qm", "remove")
	check(0, "BS006")
}
