// Package analysis finds changes in path eligibility using tracked filenames only.
package analysis

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/PrinceXDev/blindspot/internal/git"
	"github.com/PrinceXDev/blindspot/internal/trigger"
)

type Issue struct {
	Chain    []string   `json:"chain,omitempty"`
	Evidence []Scenario `json:"evidence,omitempty"`
	Revision string     `json:"revision,omitempty"`
	Rule     string     `json:"rule"`
	Severity string     `json:"severity"`
	File     string     `json:"file"`
	Line     int        `json:"line"`
	Check    string     `json:"check"`
	Witness  []string   `json:"witness,omitempty"`
	Message  string     `json:"message"`
}

func config(name string) bool {
	// Identity definitions and repository policies are not executable workflows.
	switch name {
	case ".chainguard/develop.yaml", ".chainguard/deps.yaml", ".chainguard/actions.yaml",
		".chainguard/images.yaml", ".chainguard/source.yaml", ".chainguard/ci/identities.yaml":
		return false
	}
	dir := path.Dir(name)
	return (dir == ".chainguard" || dir == ".chainguard/ci") && strings.HasSuffix(name, ".yaml")
}

func Inspect(ctx context.Context, repo git.Repository, base, head string) ([]Issue, error) {
	diff, err := comparison(ctx, repo, base, head)
	if err != nil || diff.Base == "" {
		return nil, err
	}
	return inspect(ctx, repo, diff, nil)
}

func comparison(ctx context.Context, repo git.Repository, base, head string) (git.Comparison, error) {
	diff, err := repo.Compare(ctx, base, head)
	if err != nil && base == "" && head == "HEAD" && diff.Head == "" {
		if present, probeErr := repo.HasCommits(ctx); probeErr == nil && !present {
			return git.Comparison{}, nil
		}
	}
	return diff, err
}

func inspect(ctx context.Context, repo git.Repository, diff git.Comparison, overlay map[string][]byte) ([]Issue, error) {
	var moves []git.Change
	changed := map[string]bool{}
	renames := map[string]string{}
	for _, item := range diff.Changes {
		if config(item.Path) || config(item.OldPath) {
			changed[item.Path] = true
			if config(item.OldPath) {
				changed[item.OldPath] = true
			}
			if config(item.Path) && config(item.OldPath) {
				renames[item.OldPath] = item.Path
			}
			continue
		}
		if item.Status == "renamed" {
			moves = append(moves, item)
		}
	}
	if len(changed) == 0 && len(moves) == 0 {
		return nil, nil
	}
	files, err := repo.Files(ctx, diff.Head)
	if err != nil {
		return nil, err
	}
	previous, err := repo.Files(ctx, diff.Base)
	if err != nil {
		return nil, err
	}
	load := func(ref, file string, proposed bool) ([]trigger.Rule, error) {
		if data, ok := overlay[file]; proposed && ok {
			return trigger.ParsePresubmit(file, data)
		}
		data, err := repo.ReadFile(ctx, ref, file)
		if err != nil {
			return nil, err
		}
		return trigger.ParsePresubmit(file, data)
	}
	var issues []Issue
	for _, file := range previous {
		if !config(file) || (!changed[file] && len(moves) == 0) {
			continue
		}
		old, err := load(diff.Base, file, false)
		if err != nil {
			return nil, err
		}
		target := file
		if renamed, ok := renames[file]; ok {
			target = renamed
		}
		byName := map[string]trigger.Rule{}
		if i := sort.SearchStrings(files, target); i < len(files) && files[i] == target {
			current, err := load(diff.Head, target, true)
			if err != nil {
				return nil, err
			}
			for _, r := range current {
				byName[r.Check] = r
			}
		}
		if changed[file] {
			inherited, err := indirect(ctx, old, byName, files)
			if err != nil {
				return nil, err
			}
			issues = append(issues, inherited...)
		}
		for _, before := range old {
			r, ok := byName[before.Check]
			if !ok {
				issues = append(issues, Issue{Rule: "BS006", Severity: "warning", File: file, Line: before.Line, Check: before.Check, Revision: diff.Base, Message: "Check missing from the proposed workflow. Confirm removal or restore its definition."})
				continue
			}
			if !before.Advisory && r.Advisory {
				issues = append(issues, Issue{Rule: "BS005", Severity: "warning", File: target, Line: r.Line, Check: r.Check, Message: "This check became advisory. Remove advisory: true if failures must block merging."})
			}
			found, err := compare(ctx, before, r, files, moves, changed[file])
			if err != nil {
				return nil, err
			}
			issues = append(issues, found...)
		}
	}
	return issues, nil
}

func compare(ctx context.Context, old, next trigger.Rule, files []string, moves []git.Change, changed bool) ([]Issue, error) {
	var issues []Issue
	add := func(id, severity, message string, witness ...string) {
		issues = append(issues, Issue{Rule: id, Severity: severity, File: next.File, Line: next.Line, Check: next.Check, Witness: witness, Message: message})
	}
	if old.Reason != "" || next.Reason != "" {
		add("incomplete", "warning", fmt.Sprintf("Cannot compare condition (base %q, head %q)", old.Reason, next.Reason))
		return issues, nil
	}
	for _, move := range moves {
		if old.Decide(old.Mask(move.OldPath)) == trigger.Run && next.Decide(next.Mask(move.Path)) == trigger.Skip {
			add("BS002", "warning", "Rename lost path coverage. Include the new location in the trigger.", move.OldPath, move.Path)
		}
	}
	if !changed {
		return issues, nil
	}
	// Two independent bits per revision give at most 16 equivalence classes.
	// Any two paths in a class have identical behavior in every mixed scenario.
	var representatives [16]string
	var lost []string
	anyRun, previouslyRan := false, false
	for i, file := range files {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if strings.HasPrefix(file, ".chainguard/") {
			continue
		}
		a, b := old.Mask(file), next.Mask(file)
		if len(lost) < 3 && old.HasPositiveFilter() && old.Decide(a) == trigger.Run && next.Decide(b) == trigger.Skip {
			lost = append(lost, file)
		}
		key := a<<2 | b
		if representatives[key] == "" {
			representatives[key] = file
		}
		anyRun = anyRun || next.Decide(b) == trigger.Run
		previouslyRan = previouslyRan || old.Decide(a) == trigger.Run
	}
	if !anyRun && previouslyRan {
		add("BS003", "warning", "No tracked project file now triggers this check alone. Review path filters.")
	}
	if evidence := suppression(old, next, representatives); evidence != nil {
		severity := "error"
		if next.Advisory || old.Advisory {
			severity = "warning"
		}
		add("BS001", severity, "Adding the last path suppresses a previously eligible check. Use positive source paths under when.changed.", evidence[1].Paths...)
		issues[len(issues)-1].Evidence = evidence
	} else if anyRun && len(lost) > 0 {
		add("BS004", "warning", "Previously included paths no longer trigger this check. Review the narrowed filter.", lost...)
	}
	return issues, nil
}
