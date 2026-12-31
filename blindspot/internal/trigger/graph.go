package trigger

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	Failed  Decision = "failed"
	Blocked Decision = "blocked"
)

// Edge records where the consumer declared its prerequisite.
type Edge struct {
	Check    string
	Line     int
	Artifact bool
}

func dependencies(needs, inputs yaml.Node) ([]Edge, error) {
	var edges []Edge
	for _, n := range []yaml.Node{needs, inputs} {
		if n.Kind != 0 && n.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("expected a dependency list at line %d", n.Line)
		}
	}
	for _, name := range needs.Content {
		if name.Kind != yaml.ScalarNode || name.ShortTag() != "!!str" || name.Value == "" {
			return nil, fmt.Errorf("invalid needs entry at line %d", name.Line)
		}
		edges = append(edges, Edge{name.Value, name.Line, false})
	}
	for _, item := range inputs.Content {
		var input struct {
			From *struct {
				Check  string
				Output string
			}
			Git yaml.Node
		}
		if item.Kind != yaml.MappingNode || item.Decode(&input) != nil {
			return nil, fmt.Errorf("invalid input at line %d", item.Line)
		}
		if input.From == nil && input.Git.Kind != 0 {
			continue
		}
		if input.From == nil || input.From.Check == "" || input.From.Output == "" || input.Git.Kind != 0 {
			return nil, fmt.Errorf("invalid input source at line %d", item.Line)
		}
		edges = append(edges, Edge{input.From.Check, item.Line, true})
	}
	return edges, nil
}

// Kahn's algorithm avoids recursion on user-supplied dependency chains.
func order(rules []Rule) ([]int, error) {
	index := map[string]int{}
	for i, r := range rules {
		index[r.Check] = i
	}
	pending := make([]int, len(rules))
	children := make([][]int, len(rules))
	var queue []int
	for i, r := range rules {
		pending[i] = len(r.Dependencies)
		if pending[i] == 0 {
			queue = append(queue, i)
		}
		for _, e := range r.Dependencies {
			j, ok := index[e.Check]
			if !ok {
				return nil, fmt.Errorf("%s:%d: %s depends on missing check %q", r.File, e.Line, r.Check, e.Check)
			}
			children[j] = append(children[j], i)
		}
	}
	for k := 0; k < len(queue); k++ {
		for _, j := range children[queue[k]] {
			pending[j]--
			if pending[j] == 0 {
				queue = append(queue, j)
			}
		}
	}
	for i, n := range pending {
		if n != 0 {
			return nil, fmt.Errorf("%s:%d: dependency cycle affects %s", rules[i].File, rules[i].Line, rules[i].Check)
		}
	}
	return queue, nil
}

// EvaluateFailure assumes a named, selected job fails. No job commands run.
func EvaluateFailure(filename string, data []byte, files []string, failed string) ([]Finding, error) {
	rules, err := ParsePresubmit(filename, data)
	if err != nil {
		return nil, err
	}
	return resolve(rules, files, failed)
}

func resolve(rules []Rule, files []string, failed string) ([]Finding, error) {
	sequence, err := order(rules)
	if err != nil {
		return nil, err
	}
	results := make([]Finding, len(rules))
	done := map[string]Finding{}
	for _, i := range sequence {
		r := rules[i]
		var mask uint8
		for _, path := range files {
			mask |= r.Mask(path)
		}
		f := r.Finding
		f.Decision = r.Decide(mask)
		if f.Decision == Run {
			// A missing input deselects the consumer before runtime. A skipped
			// ordering-only prerequisite counts as success.
			for _, e := range r.Dependencies {
				parent := done[e.Check]
				if parent.Decision == Skip && e.Artifact {
					f.Decision, f.Line = Skip, e.Line
					f.Chain = extend(parent, r.Check)
					f.Reason = "missing input: " + strings.Join(f.Chain, " -> ")
					break
				}
				if parent.Decision == Failed || parent.Decision == Blocked {
					if f.Decision != Blocked || len(parent.Chain)+1 < len(f.Chain) {
						f.Decision, f.Line = Blocked, e.Line
						f.Chain = extend(parent, r.Check)
						f.Reason = "dependency failed: " + strings.Join(f.Chain, " -> ")
					}
				} else if parent.Decision == Unknown && f.Decision == Run {
					f.Decision, f.Reason = Unknown, "unresolved prerequisite "+e.Check
				}
			}
		}
		if failed != "" && r.Check == failed {
			if f.Decision != Run {
				return nil, fmt.Errorf("cannot fail unselected check %q", failed)
			}
			f.Decision, f.Reason, f.Chain = Failed, "assumed failure", []string{failed}
		}
		results[i] = f
		done[r.Check] = f
	}
	if failed != "" && done[failed].Decision != Failed {
		return nil, fmt.Errorf("unknown failed check %q", failed)
	}
	return results, nil
}

func extend(parent Finding, child string) []string {
	if len(parent.Chain) == 0 {
		return []string{parent.Check, child}
	}
	return append(parent.Chain[:len(parent.Chain):len(parent.Chain)], child)
}
