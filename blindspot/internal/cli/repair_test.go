package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestVerifiedPatch(t *testing.T) {
	git, write := newFixture(t)
	git("config", "core.autocrlf", "false")
	const file = ".chainguard/ci.yaml"
	const base = "version: 1\nchecks:\n  tests:\n    when:\n      changed: ['*.go']\n    cmd: echo original\n"
	const veto = "      expr: '!changed([\"LICENSE\"])'\n"
	write("LICENSE", "text")
	write("main.go", "package main")
	write(file, base)
	git("add", "-A")
	git("commit", "-qm", "baseline")
	git("tag", "base")
	check := func(format string, code int) string {
		t.Helper()
		var out, stderr bytes.Buffer
		got := Run(os.DirFS("."), []string{"check", "--base", "base", "--format", format}, &out, &stderr)
		if got != code {
			t.Fatalf("want %d, got %d %s %s", code, got, out.String(), stderr.String())
		}
		return out.String()
	}
	fixed := strings.Replace(base, "echo original", "echo updated # preserve", 1)
	broken := strings.Replace(fixed, "    cmd:", veto+"    cmd:", 1)
	write(file, broken)
	git("commit", "-qam", "broken")
	patch := check("patch", 1)
	if patch != check("patch", 1) || !strings.Contains(patch, "-"+veto) {
		t.Fatal(patch)
	}
	if data, _ := os.ReadFile(file); string(data) != broken {
		t.Fatal("changed working tree")
	}
	var r result
	if json.Unmarshal([]byte(check("json", 1)), &r) != nil || r.Repair == nil || r.Repair.Count != 1 || r.Repair.First != 6 || r.Repair.Restored != 1 || r.Repair.Patch != "" {
		t.Fatal(r)
	}
	write(".git/fix.diff", patch)
	git("apply", "--check", ".git/fix.diff")
	git("apply", ".git/fix.diff")
	if data, _ := os.ReadFile(file); string(data) != fixed {
		t.Fatal(string(data))
	}
	if exec.Command("git", "apply", "--check", ".git/fix.diff").Run() == nil {
		t.Fatal("reapplied stale patch")
	}
	git("commit", "-qam", "fixed")
	if check("patch", 0) != "" || check("text", 0) != "" {
		t.Fatal("expected silent pass")
	}
	for _, bad := range []string{
		strings.Replace(broken, "*.go", "main.go", 1),
		strings.Replace(broken, "    cmd:", "    advisory: true\n    cmd:", 1),
		strings.Replace(broken, veto, strings.TrimSuffix(veto, "\n")+" # policy\n", 1),
	} {
		write(file, bad)
		git("commit", "-qam", "review")
		if check("patch", 2) != "" {
			t.Fatal("unsafe suggestion")
		}
	}
}
