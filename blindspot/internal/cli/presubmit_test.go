package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestPresubmitHistory(t *testing.T) {
	git, write := newFixture(t)
	const workflow = ".chainguard/ci.yaml"
	const prefix = "version: 1\nchecks:\n  suite:\n    cmd: echo ok\n"
	write("source.go", "package source")
	write("LICENSE", "fixture")
	write(workflow, prefix)
	git("add", "-A")
	git("commit", "-qm", "initial")
	for _, file := range []string{"source", "actions", "images", "deps", "develop"} {
		write(".chainguard/"+file+".yaml", "unrelated: true")
	}
	if err := os.Mkdir(".chainguard/ci", 0700); err != nil {
		t.Fatal(err)
	}
	write(".chainguard/ci/identities.yaml", "version: 1")
	write(".chainguard/ci.yml", "ignored: true")
	git("add", "-A")
	git("commit", "-qm", "add metadata")
	git("tag", "with-metadata")
	for _, tc := range []struct {
		trigger, condition, want string
		code                     int
	}{
		{"[presubmit, postsubmit]", "", "", 0},
		{"presubmit", "    when: {expr: '!changed([\"LICENSE\"])'}\n", "BS001", 1},
		{"[postsubmit, presubmit]", "    when: {requested: true}\n", "incomplete", 1},
		{"postsubmit", "", "incomplete", 1},
		{"[presubmit, unsupported]", "", "incomplete", 1},
		{"[presubmit, presubmit]", "", "incomplete", 1},
		{"[presubmit, null]", "", "incomplete", 1},
		{"[presubmit]", "    advisory: true\n", "BS005", 1},
	} {
		write(workflow, prefix+"    trigger: "+tc.trigger+"\n"+tc.condition)
		write(".chainguard/source.yaml", "unrelated: "+tc.trigger)
		git("commit", "-qam", "change workflow")
		var out bytes.Buffer
		code := Run(os.DirFS("."), []string{"check", "--strict", "--base", "with-metadata"}, &out, &out)
		if code != tc.code || !strings.Contains(out.String(), tc.want) || (tc.code == 0 && out.Len() != 0) {
			t.Fatalf("%+v got %d %s", tc, code, out.String())
		}
	}
}

func TestBareMirrorDoesNotSilentlyPass(t *testing.T) {
	git, write := newFixture(t)
	const workflow = ".chainguard/ci.yaml"
	const prefix = "version: 1\nchecks:\n  suite:\n    cmd: echo ok\n"
	write("main.go", "package main")
	write("LICENSE", "fixture")
	write(workflow, prefix)
	git("add", "-A")
	git("commit", "-qm", "initial")
	write(workflow, prefix+"    when: {expr: '!changed([\"LICENSE\"])'}\n")
	git("commit", "-qam", "regression")
	mirror := t.TempDir()
	git("clone", "--bare", "--no-local", ".", mirror)
	t.Chdir(mirror)
	var out bytes.Buffer
	code := Run(os.DirFS("."), []string{"check", "--base", "HEAD^", "--head", "HEAD"}, &out, &out)
	if code != 1 || !strings.Contains(out.String(), "BS001") {
		t.Fatal(code, out.String())
	}
}
