package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func newFixture(t *testing.T) (func(...string), func(string, string)) {
	t.Helper()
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
	if err := os.Mkdir(".chainguard", 0700); err != nil {
		t.Fatal(err)
	}
	return git, write
}

func TestCheckRevisionCycle(t *testing.T) {
	git, write := newFixture(t)
	for _, dir := range []string{"payments", "docs"} {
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

func TestLicenseReplay(t *testing.T) {
	git, write := newFixture(t)
	const source = "blindspot/cmd/blindspot/main.go"
	const config = ".chainguard/ci.yaml"
	if err := os.MkdirAll("blindspot/cmd/blindspot", 0700); err != nil {
		t.Fatal(err)
	}
	write(source, "package main")
	write("LICENSE", "fixture")
	const base = `version: 1
environment:
  packages: [go, git]
checks:
  blindspot:
    script: |
      cd blindspot
      go build -mod=vendor -o /tmp/blindspot ./cmd/blindspot
      cd ..
      /tmp/blindspot check
  cli-tests:
    when:
      changed: ["blindspot/**", ".chainguard/ci.yaml"]
    script: |
      cd blindspot
      go vet ./...
      go test -count=1 ./...
      go run ./cmd/blindspot version
`
	commit := func(label, workflow string) {
		write(config, workflow)
		git("add", "-A")
		git("commit", "-qm", label)
		git("tag", label)
	}
	commit("baseline", base)
	write("README.md", "A documentation edit")
	write(source, "package main\n// CLI edit")
	commit("broken", strings.Replace(base, "    script: |\n      cd blindspot\n      go vet", `      expr: '!changed(["LICENSE"])'
    script: |
      cd blindspot
      go vet`, 1))
	commit("repaired", base)
	for _, step := range []struct {
		head string
		code int
	}{{"broken", 1}, {"repaired", 0}} {
		var out bytes.Buffer
		code := Run(os.DirFS("."), []string{"check", "--base", "baseline", "--head", step.head, "--format", "json"}, &out, &out)
		t.Logf("baseline -> %s (exit %d) %s", step.head, code, out.String())
		var report result
		if code != step.code || json.Unmarshal(out.Bytes(), &report) != nil {
			t.Fatal("unexpected verdict")
		}
		if code == 0 {
			if len(report.Issues) != 0 || report.Status != "empty" {
				t.Fatal("repair was not clean")
			}
			continue
		}
		if len(report.Issues) != 1 {
			t.Fatal("expected one finding")
		}
		i := report.Issues[0]
		e := i.Evidence
		if i.Rule != "BS001" || i.Severity != "error" || i.Check != "cli-tests" || i.File != config || i.Line != 13 ||
			!slices.Equal(i.Witness, []string{source, "LICENSE"}) || len(e) != 2 ||
			!slices.Equal(e[0].Paths, []string{source}) || !slices.Equal(e[1].Paths, i.Witness) ||
			e[0].Before != "run" || e[0].After != "run" || e[1].Before != "run" || e[1].After != "skip" {
			t.Fatal("unexpected evidence")
		}
	}
}
