package analysis

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/PrinceXDev/blindspot/internal/git"
	"github.com/PrinceXDev/blindspot/internal/trigger"
)

type Repair struct {
	File        string `json:"file"`
	Check       string `json:"check"`
	First       int    `json:"first_line"`
	Count       int    `json:"line_count"`
	Base        string `json:"base"`
	Head        string `json:"head"`
	Restored    int    `json:"restored"`
	NewProducer bool   `json:"new_producer,omitempty"`
	Patch       string `json:"-"`
}

// Review pins both revisions once. A failed suggestion never hides an issue.
func Review(ctx context.Context, repo git.Repository, base, head string) ([]Issue, *Repair, error) {
	diff, err := comparison(ctx, repo, base, head)
	if err != nil || diff.Base == "" {
		return nil, nil, err
	}
	issues, err := inspect(ctx, repo, diff, nil)
	if err != nil || len(issues) == 0 {
		return issues, nil, err
	}
	return issues, suggest(ctx, repo, diff, issues), nil
}

var safePath = regexp.MustCompile(`^\.chainguard/(ci/)?[a-zA-Z0-9_-][a-zA-Z0-9_.-]*\.yaml$`)

func suggest(ctx context.Context, repo git.Repository, diff git.Comparison, issues []Issue) *Repair {
	file := issues[0].File
	if !safePath.MatchString(file) {
		return nil
	}
	target := ""
	for _, i := range issues {
		if i.File != file {
			return nil
		}
		name := i.Check
		switch i.Rule {
		case "BS001":
		case "BS007":
			if len(i.Chain) < 2 {
				return nil
			}
			name = i.Chain[0]
		default:
			return nil
		}
		if target != "" && target != name {
			return nil
		}
		target = name
	}
	data, err := repo.ReadFile(ctx, diff.Head, file)
	if err != nil || len(data) > 1<<20 {
		return nil
	}
	edit, ok := trigger.RemoveVeto(data, target)
	if !ok {
		return nil
	}
	original, err := repo.ReadFile(ctx, diff.Base, file)
	if err != nil {
		return nil
	}
	prior, err := trigger.ParsePresubmit(file, original)
	if err != nil {
		return nil
	}
	revised, err := trigger.ParsePresubmit(file, edit.Candidate)
	if err != nil {
		return nil
	}
	newProducer := true
	for _, r := range revised {
		if r.Reason != "" {
			return nil
		}
		if r.Check != target {
			continue
		}
		for _, old := range prior {
			if old.Check == target {
				if !trigger.SameFilter(old, r) {
					return nil
				}
				newProducer = false
			}
		}
	}
	// Re-evaluate all affected checks against both the PR base and the
	// unmodified head. A newly visible warning also vetoes the suggestion.
	overlay := map[string][]byte{file: edit.Candidate}
	againstHead := git.Comparison{Base: diff.Head, Head: diff.Head, Changes: []git.Change{{Status: "modified", Path: file}}}
	for _, comparison := range []git.Comparison{diff, againstHead} {
		remaining, err := inspect(ctx, repo, comparison, overlay)
		if err != nil || len(remaining) != 0 {
			return nil
		}
	}
	for _, issue := range issues {
		if ctx.Err() != nil || !restores(file, data, edit.Candidate, issue) {
			return nil
		}
	}
	return &Repair{File: file, Check: target, First: edit.First, Count: edit.Count, Base: diff.Base, Head: diff.Head, Restored: len(issues), NewProducer: newProducer, Patch: patch(file, data, edit)}
}

func restores(file string, before, after []byte, issue Issue) bool {
	for _, version := range []struct {
		data []byte
		want trigger.Decision
	}{{before, trigger.Skip}, {after, trigger.Run}} {
		results, err := trigger.EvaluateFailure(file, version.data, issue.Witness, "")
		if err != nil {
			return false
		}
		matched := false
		for _, result := range results {
			if result.Check == issue.Check && result.Decision == version.want {
				matched = true
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// Generate one deletion hunk with three context lines on either side.
// Retain the original line endings, including a missing final newline.
func patch(file string, data []byte, edit trigger.Deletion) string {
	lines := bytes.SplitAfter(data, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	first := edit.First - 1
	start, end := max(0, first-3), min(len(lines), first+edit.Count+3)
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n@@ -%d,%d +%d,%d @@\n", file, file, start+1, end-start, start+1, end-start-edit.Count)
	for i := start; i < end; i++ {
		if i >= first && i < first+edit.Count {
			b.WriteByte('-')
		} else {
			b.WriteByte(' ')
		}
		b.Write(lines[i])
		if !bytes.HasSuffix(lines[i], []byte("\n")) {
			b.WriteString("\n\\ No newline at end of file\n")
		}
	}
	return b.String()
}
