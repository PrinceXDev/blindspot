package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func fixture(t *testing.T) (Repository, func(...string)) {
	t.Helper()
	r := Repository{Dir: t.TempDir()}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = r.Dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.name", "Fixture")
	run("config", "user.email", "test@example.invalid")
	run("config", "commit.gpgsign", "false")
	run("config", "core.autocrlf", "false")
	return r, run
}

func TestSnapshots(t *testing.T) {
	ctx := t.Context()
	r, run := fixture(t)
	if _, err := r.Compare(ctx, "", "HEAD"); err == nil {
		t.Fatal("unborn branch has no commit")
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.Dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("before name", "same")
	write("config", "old")
	write("removed", "remove")
	run("add", "-A")
	run("commit", "-qm", "first")
	first, err := r.Compare(ctx, "", "HEAD")
	if err != nil || len(first.Changes) != 3 || first.Base != "" {
		t.Fatal(first, err)
	}
	run("mv", "before name", "after \u03bb")
	run("rm", "removed")
	write("config", "new")
	write("-option", "added")
	run("add", "-A")
	run("commit", "-qm", "second")
	write("config", "uncommitted")
	write("untracked", "ignore")
	run("add", "config")
	diff, err := r.Compare(ctx, "", "HEAD")
	if err != nil || diff.Base != first.Head {
		t.Fatal(diff, err)
	}
	want := []Change{{Status: "added", Path: "-option"}, {Status: "renamed", OldPath: "before name", Path: "after \u03bb"}, {Status: "modified", Path: "config"}, {Status: "deleted", Path: "removed"}}
	if !reflect.DeepEqual(diff.Changes, want) {
		t.Fatalf("got %#v", diff.Changes)
	}
	for id, expected := range map[string]string{diff.Base: "old", diff.Head: "new"} {
		data, err := r.ReadFile(ctx, id, "config")
		if err != nil || string(data) != expected {
			t.Fatal(string(data), err)
		}
	}
	paths, err := r.Files(ctx, diff.Head)
	if err != nil || !reflect.DeepEqual(paths, []string{"-option", "after \u03bb", "config"}) {
		t.Fatal(paths, err)
	}
	same, err := r.Compare(ctx, "HEAD", "HEAD")
	if err != nil || len(same.Changes) != 0 || same.Changes == nil {
		t.Fatal(same, err)
	}
	for _, ref := range []string{"--help", "missing", "HEAD..HEAD"} {
		if _, err := r.Compare(ctx, ref, "HEAD"); err == nil {
			t.Errorf("accepted %s", ref)
		}
	}
	if _, err := r.ReadFile(ctx, "HEAD", "../outside"); err == nil {
		t.Fatal("accepted traversal")
	}
	if _, err := r.ReadFile(ctx, "HEAD", "removed"); err == nil {
		t.Fatal("read deleted file")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Compare(ctx, "", "HEAD"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestParseChanges(t *testing.T) {
	for _, s := range []string{"R100\x00old\x00", "A\x00", "M\x00abc", "?\x00file\x00", "D\x00\xff\x00"} {
		if _, err := parseChanges([]byte(s)); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	got, err := parseChanges([]byte("T\x00a\tb\n.go\x00R075\x00old\x00new\x00"))
	if err != nil || got[0].Path != "a\tb\n.go" || got[1].OldPath != "old" {
		t.Fatal(got, err)
	}
}

func TestMergeAndShallowBoundary(t *testing.T) {
	ctx := t.Context()
	r, run := fixture(t)
	run("commit", "--allow-empty", "-qm", "root")
	run("checkout", "-qb", "topic")
	if err := os.WriteFile(filepath.Join(r.Dir, "topic.go"), []byte("package topic"), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "topic.go")
	run("commit", "-qm", "topic")
	run("checkout", "-qb", "integration", "HEAD^")
	run("merge", "--no-ff", "-qm", "merge", "topic")
	merged, err := r.Compare(ctx, "", "HEAD")
	if err != nil || len(merged.Changes) != 1 || merged.Changes[0].Path != "topic.go" {
		t.Fatal(merged, err)
	}
	shallow := Repository{Dir: filepath.Join(r.Dir, "shallow")}
	run("clone", "--bare", "--no-local", "--depth=1", ".", "shallow")
	if _, err := shallow.Compare(ctx, "", "HEAD"); err == nil {
		t.Fatal("shallow boundary treated as root")
	}
}
