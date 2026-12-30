// Package git compares committed snapshots without checking out either revision.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"unicode/utf8"
)

type Repository struct{ Dir string }

type Change struct {
	Status  string `json:"status"`
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
}

type Comparison struct {
	Base    string   `json:"base"`
	Head    string   `json:"head"`
	Changes []Change `json:"changes"`
}

func (r Repository) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return data, nil
}

func (r Repository) resolve(ctx context.Context, ref string) (string, error) {
	if strings.TrimSpace(ref) == "" || strings.HasPrefix(ref, "-") {
		return "", fmt.Errorf("invalid revision %q", ref)
	}
	data, err := r.run(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("cannot resolve %q (check checkout depth): %w", ref, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// HasCommits distinguishes an empty repository from missing PR history.
// Call only after resolution failed so the common path pays no extra process.
func (r Repository) HasCommits(ctx context.Context) (bool, error) {
	refs, err := r.run(ctx, "rev-list", "--all", "--max-count=1")
	return len(refs) > 0, err
}

// Compare uses the first parent by default. Read the commit header directly:
// shallow boundaries can otherwise appear to be initial commits.
func (r Repository) Compare(ctx context.Context, base, head string) (Comparison, error) {
	var c Comparison
	h, err := r.resolve(ctx, head)
	if err != nil {
		return c, err
	}
	c.Head = h
	if base == "" {
		raw, err := r.run(ctx, "cat-file", "commit", h)
		if err != nil {
			return c, err
		}
		headers, _, _ := strings.Cut(string(raw), "\n\n")
		for _, line := range strings.Split(headers, "\n") {
			if parent, ok := strings.CutPrefix(line, "parent "); ok {
				base = parent
				break
			}
		}
	}
	args := []string{"diff-tree", "--no-commit-id", "-r", "--name-status", "-z", "--no-ext-diff", "--no-textconv", "--find-renames=50%", "--ignore-submodules=none"}
	if base == "" {
		args = append(args, "--root")
	} else {
		c.Base, err = r.resolve(ctx, base)
		if err != nil {
			return c, err
		}
		args = append(args, c.Base)
	}
	raw, err := r.run(ctx, append(args, h, "--")...)
	if err != nil {
		return c, err
	}
	c.Changes, err = parseChanges(raw)
	return c, err
}

// Files lists tracked paths at the selected revision, including deleted-at-head files when called on base.
func (r Repository) Files(ctx context.Context, ref string) ([]string, error) {
	id, err := r.resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	data, err := r.run(ctx, "ls-tree", "--full-tree", "-r", "-z", "--name-only", id)
	if err != nil {
		return nil, err
	}
	return fields(data)
}

// ReadFile returns the stored blob verbatim, without following symlinks or running filters.
func (r Repository) ReadFile(ctx context.Context, ref, path string) ([]byte, error) {
	if !fs.ValidPath(path) || path == "." || strings.ContainsRune(path, 0) {
		return nil, fs.ErrInvalid
	}
	id, err := r.resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	return r.run(ctx, "cat-file", "blob", id+":"+path)
}

func fields(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	if raw[len(raw)-1] != 0 || !utf8.Valid(raw) {
		return nil, errors.New("invalid or truncated Git output: expected NUL-terminated UTF-8 paths")
	}
	return strings.Split(string(raw[:len(raw)-1]), "\x00"), nil
}

func parseChanges(raw []byte) ([]Change, error) {
	tokens, err := fields(raw)
	if err != nil {
		return nil, err
	}
	changes := make([]Change, 0, len(tokens)/2)
	for len(tokens) > 0 {
		if len(tokens) < 2 || tokens[1] == "" {
			return nil, errors.New("missing Git path")
		}
		status := tokens[0]
		item := Change{Path: tokens[1]}
		tokens = tokens[2:]
		switch {
		case status == "A":
			item.Status = "added"
		case status == "D":
			item.Status = "deleted"
		case status == "M":
			item.Status = "modified"
		case status == "T":
			item.Status = "type_changed"
		case strings.HasPrefix(status, "R"):
			if len(tokens) == 0 || tokens[0] == "" {
				return nil, errors.New("missing rename destination")
			}
			item.Status = "renamed"
			item.OldPath, item.Path = item.Path, tokens[0]
			tokens = tokens[1:]
		default:
			return nil, fmt.Errorf("unexpected Git status %q", status)
		}
		changes = append(changes, item)
	}
	return changes, nil
}
