package analysis

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/PrinceXDev/blindspot/internal/trigger"
)

type source struct {
	rule   trigger.Rule
	parent int
	line   int
}

// Input availability propagates through artifact edges only. An ordering
// edge waits for selected jobs but does not require a filtered job's output.
func sources(root trigger.Rule, index map[string]trigger.Rule) []source {
	nodes := []source{{root, -1, root.Line}}
	seen := map[string]bool{root.Check: true}
	for i := 0; i < len(nodes); i++ {
		for _, e := range nodes[i].rule.Dependencies {
			if !e.Artifact || seen[e.Check] {
				continue
			}
			seen[e.Check] = true
			nodes = append(nodes, source{index[e.Check], i, e.Line})
		}
	}
	return nodes
}

func indirect(ctx context.Context, old []trigger.Rule, next map[string]trigger.Rule, files []string) ([]Issue, error) {
	prior := map[string]trigger.Rule{}
	for _, r := range old {
		prior[r.Check] = r
	}
	var issues []Issue
	for _, before := range old {
		after, ok := next[before.Check]
		if !ok || len(after.Dependencies) == 0 {
			continue
		}
		head := sources(after, next)
		if len(head) == 1 {
			continue
		}
		base := sources(before, prior)
		issue, err := inputLoss(ctx, base, head, files)
		if err != nil {
			return nil, err
		}
		if issue != nil {
			issues = append(issues, *issue)
		}
	}
	return issues, nil
}

// Each path contributes two bits per condition. Equal states are equivalent
// under any future extension, so BFS gives a shortest nonempty witness.
// Bound both the state space and transition work on large dependency graphs.
func inputLoss(ctx context.Context, base, head []source, files []string) (*Issue, error) {
	root := head[0].rule
	finding := func(reason string) *Issue {
		return &Issue{Rule: "incomplete", Severity: "warning", File: root.File, Line: root.Line, Check: root.Check, Message: reason}
	}
	all := slices.Concat(base, head)
	if len(all) > 128 {
		return finding("Input graph exceeds 128 combined nodes"), nil
	}
	for _, n := range all {
		if n.rule.Reason != "" {
			return finding("Cannot establish input eligibility through " + n.rule.Check), nil
		}
	}
	type state struct {
		mask  string
		paths []string
	}
	var reps []state
	unique := map[string]bool{}
	buf := make([]byte, len(all))
	for k, path := range files {
		if k%128 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if strings.HasPrefix(path, ".chainguard/") {
			continue
		}
		for i, n := range all {
			buf[i] = n.rule.Mask(path)
		}
		key := string(buf)
		if !unique[key] {
			if len(unique) >= 4096 {
				return finding("Input inventory exceeds 4096 path classes"), nil
			}
			unique[key] = true
			reps = append(reps, state{key, []string{path}})
		}
	}
	queue := []state{{string(make([]byte, len(all))), nil}}
	seen := map[string]bool{}
	attempts := 0
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, r := range reps {
			attempts++
			if attempts%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempts > 65536 || len(seen) >= 4096 {
				return finding("Input search budget exceeded"), nil
			}
			for i := range buf {
				buf[i] = s.mask[i] | r.mask[i]
			}
			key := string(buf)
			if seen[key] {
				continue
			}
			seen[key] = true
			paths := append(s.paths[:len(s.paths):len(s.paths)], r.paths[0])
			// The base must actually run and the consumer's own new filter must
			// still match. Otherwise the loss is pre-existing or a direct skip.
			eligible := true
			for i, n := range all[:len(base)+1] {
				if n.rule.Decide(buf[i]) != trigger.Run {
					eligible = false
					break
				}
			}
			if eligible {
				for i := 1; i < len(head); i++ {
					if head[i].rule.Decide(buf[len(base)+i]) != trigger.Skip {
						continue
					}
					return missingInput(base[0].rule, head, i, paths), nil
				}
			}
			queue = append(queue, state{key, paths})
		}
	}
	return nil, nil
}

func missingInput(before trigger.Rule, head []source, i int, paths []string) *Issue {
	root := head[0].rule
	chain := []string{}
	line := 0
	for j := i; j >= 0; j = head[j].parent {
		chain = append(chain, head[j].rule.Check)
		if head[j].parent == 0 {
			line = head[j].line
		}
	}
	severity := "error"
	if root.Advisory || before.Advisory {
		severity = "warning"
	}
	return &Issue{Rule: "BS007", Severity: severity, File: root.File, Line: line, Check: root.Check, Chain: chain, Witness: paths,
		Message: fmt.Sprintf("Missing required input via %s. Align producer %s at %s:%d with the consumer's paths.", strings.Join(chain, " -> "), chain[0], root.File, head[i].rule.Line)}
}
