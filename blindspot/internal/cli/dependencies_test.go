package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestDependencyReplay(t *testing.T) {
	data, err := os.ReadFile("../../testdata/dependencies.yaml")
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.ReplaceAll(string(data), "\r\n", "\n")
	fixed := strings.Replace(broken, "    when:\n      expr: '!changed([\"LICENSE\"])'\n", "", 1)
	git, write := newFixture(t)
	const config = ".chainguard/ci.yaml"
	const file = "blindspot/main.go"
	if err := os.Mkdir("blindspot", 0700); err != nil {
		t.Fatal(err)
	}
	write(file, "package main")
	write("LICENSE", "fixture")
	commit := func(workflow string) {
		write(config, workflow)
		git("add", "-A")
		git("commit", "-qm", "fixture")
	}
	run := func(code int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if got := Run(os.DirFS("."), args, &out, &out); got != code {
			t.Fatalf("%v got %d: %s", args, got, out.String())
		}
		return out.String()
	}
	commit("version: 1\nchecks:\n  cli-tests:\n    when: {changed: ['blindspot/**']}\n    cmd: echo test\n")
	git("tag", "base")
	commit(broken)
	report := run(1, "check", "--base", "base", "--format", "json")
	t.Log(report)
	var r result
	if json.Unmarshal([]byte(report), &r) != nil || len(r.Issues) != 1 {
		t.Fatal(report)
	}
	i := r.Issues[0]
	if i.Rule != "BS007" || i.Line != 32 || !slices.Equal(i.Witness, []string{"LICENSE", file}) || !slices.Equal(i.Chain, []string{"phase11-build", "phase11-package", "cli-tests"}) {
		t.Fatal(i)
	}
	if !strings.Contains(run(0, "evaluate", "--", file, "LICENSE"), "cli-tests skip missing input:") {
		t.Fatal("missing skip")
	}
	if !strings.Contains(run(0, "evaluate", "--failed", "phase11-build", "--", file), "cli-tests blocked dependency failed:") {
		t.Fatal("missing failure propagation")
	}
	run(2, "evaluate", "--failed", "phase11-build", "--", file, "LICENSE")
	commit(fixed)
	if out := run(0, "check", "--base", "base", "--strict"); out != "" {
		t.Fatal(out)
	}
	if !strings.Contains(run(0, "evaluate", "--", file, "LICENSE"), "cli-tests run") {
		t.Fatal("repair failed")
	}
}
