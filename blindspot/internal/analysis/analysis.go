// Package analysis finds changes in path eligibility using tracked filenames only.
package analysis

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/PrinceXDev/blindspot/internal/git"
	"github.com/PrinceXDev/blindspot/internal/trigger"
)

type Issue struct {
	Rule     string   `json:"rule"`
	Severity string   `json:"severity"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Check    string   `json:"check"`
	Witness  []string `json:"witness,omitempty"`
	Message  string   `json:"message"`
}

func config(name string) bool {
	dir := path.Dir(name)
	return (dir == ".chainguard" || dir == ".chainguard/ci") && name != ".chainguard/develop.yaml" && (strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml"))
}

func Inspect(ctx context.Context, repo git.Repository, base, head string) ([]Issue, error) {
	diff, err := repo.Compare(ctx, base, head)
	if err != nil || diff.Base == "" {
		return nil, err
	}
	var moves []git.Change
	changed := map[string]bool{}
	for _, item := range diff.Changes {
		if config(item.Path) || config(item.OldPath) {
			changed[item.Path] = true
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
	var issues []Issue
	for _, file := range files {
		if !config(file) || (!changed[file] && len(moves) == 0) || !slices.Contains(previous, file) {
			continue
		}
		load := func(ref string) ([]trigger.Rule, error) {
			data, err := repo.ReadFile(ctx, ref, file)
			if err != nil {
				return nil, err
			}
			return trigger.Parse(file, data)
		}
		old, err := load(diff.Base)
		if err != nil {
			return nil, err
		}
		current, err := load(diff.Head)
		if err != nil {
			return nil, err
		}
		byName := map[string]trigger.Rule{}
		for _, r := range old {
			byName[r.Check] = r
		}
		for _, r := range current {
			before, ok := byName[r.Check]
			if !ok {
				continue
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
		issues = append(issues, Issue{id, severity, next.File, next.Line, next.Check, witness, message})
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
	anyRun, previouslyRan := false, false
	for i, file := range files {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if strings.HasPrefix(file, ".chainguard/") {
			continue
		}
		a, b := old.Mask(file), next.Mask(file)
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
	for i, first := range representatives {
		if first == "" || old.Decide(uint8(i)>>2) != trigger.Run || next.Decide(uint8(i)&3) != trigger.Run {
			continue
		}
		for j, second := range representatives {
			if second == "" || i == j {
				continue
			}
			union := uint8(i | j)
			if old.Decide(union>>2) == trigger.Run && next.Decide(union&3) == trigger.Skip {
				severity := "error"
				if next.Advisory || old.Advisory {
					severity = "warning"
				}
				add("BS001", severity, "Adding the second path suppresses a previously eligible check. Use positive source paths under when.changed.", first, second)
				return issues, nil
			}
		}
	}
	return issues, nil
}
