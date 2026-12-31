// Package trigger evaluates a conservative subset of Chainguard path conditions.
// It never executes the commands contained in workflow files.
package trigger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Decision string

const (
	Run     Decision = "run"
	Skip    Decision = "skip"
	Unknown Decision = "unknown"
)

type Finding struct {
	Chain    []string `json:"chain,omitempty"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Check    string   `json:"check"`
	Decision Decision `json:"decision"`
	Reason   string   `json:"reason,omitempty"`
}

// Rule holds the two path predicates supported by the preview.
// Their per-file match bits combine by OR across any set of files.
type Rule struct {
	Dependencies []Edge
	Finding
	changed, expr [][]string
	negated       bool
	Advisory      bool
}

// HasPositiveFilter separates narrowed allowlists from first-time scoping.
func (r Rule) HasPositiveFilter() bool { return len(r.changed) > 0 || len(r.expr) > 0 && !r.negated }

func (r Rule) Mask(file string) uint8 {
	var mask uint8
	for i, patterns := range [][][]string{r.changed, r.expr} {
		for _, p := range patterns {
			if matchPath(p, file) {
				mask |= 1 << i
				break
			}
		}
	}
	return mask
}

func (r Rule) Decide(mask uint8) Decision {
	if r.Reason != "" {
		return Unknown
	}
	if len(r.changed) > 0 && mask&1 == 0 {
		return Skip
	}
	if len(r.expr) > 0 && (mask&2 != 0) == r.negated {
		return Skip
	}
	return Run
}

// Read tags before decoding. YAML decoding into []string can discard nulls
// and coerce numbers and booleans into plausible filenames.
func predicates(node yaml.Node) (changed []string, expr string, ok bool) {
	if node.Kind != yaml.MappingNode || len(node.Content) == 0 {
		return nil, "", false
	}
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		switch key.Value {
		case "changed":
			if changed != nil || value.Kind != yaml.SequenceNode || len(value.Content) == 0 {
				return nil, "", false
			}
			for _, item := range value.Content {
				if item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" {
					return nil, "", false
				}
				changed = append(changed, item.Value)
			}
		case "expr":
			if expr != "" || value.Kind != yaml.ScalarNode || value.ShortTag() != "!!str" || value.Value == "" {
				return nil, "", false
			}
			expr = value.Value
		default:
			return nil, "", false
		}
	}
	return changed, expr, true
}

var expression = regexp.MustCompile(`^\s*(!?)\s*changed\s*\(\s*(\[.*\])\s*\)\s*$`)

// Evaluate reports trigger decisions in declaration order. Unknown means that
// the file contains a policy outside the supported expression subset.
func Evaluate(filename string, data []byte, files []string) ([]Finding, error) {
	rules, err := Parse(filename, data)
	if err != nil {
		return nil, err
	}
	return resolve(rules, files, "")
}

// Parse validates supported workflow conditions once for repeated simulation.
func Parse(filename string, data []byte) ([]Rule, error) {
	return parse(filename, data, false)
}

// ParsePresubmit scopes the comparison to a pull request. The standalone
// evaluator has no event context and deliberately keeps explicit triggers unknown.
func ParsePresubmit(filename string, data []byte) ([]Rule, error) {
	return parse(filename, data, true)
}

// Only accept the documented literal forms we can prove include pull requests.
// Reject mixed unknown entries, duplicate events, mappings and empty lists.
func includesPresubmit(node yaml.Node) bool {
	events := node.Content
	if node.Kind == yaml.ScalarNode {
		events = []*yaml.Node{&node}
	} else if node.Kind != yaml.SequenceNode {
		return false
	}
	seen := make(map[string]bool)
	for _, event := range events {
		if event.Kind != yaml.ScalarNode || event.ShortTag() != "!!str" || seen[event.Value] {
			return false
		}
		switch event.Value {
		case "presubmit", "postsubmit", "merge_queue":
			seen[event.Value] = true
		default:
			return false
		}
	}
	return seen["presubmit"]
}

func parse(filename string, data []byte, presubmit bool) ([]Rule, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc struct {
		Version int       `yaml:"version"`
		Checks  yaml.Node `yaml:"checks"`
	}
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	if doc.Version != 1 || doc.Checks.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: expected version 1 and a checks mapping", filename)
	}
	if decoder.Decode(new(yaml.Node)) != io.EOF {
		return nil, fmt.Errorf("%s: expected one document", filename)
	}
	nodes := doc.Checks.Content
	seen := map[string]bool{}
	results := make([]Rule, 0, len(nodes)/2)
	for i := 0; i < len(nodes); i += 2 {
		name, body := nodes[i], nodes[i+1]
		if name.Tag != "!!str" || seen[name.Value] || body.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s:%d: invalid or duplicate check %q", filename, name.Line, name.Value)
		}
		seen[name.Value] = true
		f := Rule{Finding: Finding{File: filename, Line: name.Line, Check: name.Value}}
		var check struct {
			Needs    yaml.Node `yaml:"needs"`
			Inputs   yaml.Node `yaml:"inputs"`
			Advisory bool      `yaml:"advisory"`
			When     yaml.Node `yaml:"when"`
			Trigger  yaml.Node `yaml:"trigger"`
			Triggers yaml.Node `yaml:"triggers"`
		}
		if err := body.Decode(&check); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", filename, name.Line, err)
		}
		edges, err := dependencies(check.Needs, check.Inputs)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %s: %w", filename, name.Line, name.Value, err)
		}
		f.Dependencies = edges
		f.Advisory = check.Advisory
		explicit := check.Trigger.Kind != 0
		if check.Triggers.Kind != 0 || (explicit && (!presubmit || !includesPresubmit(check.Trigger))) {
			f.Decision, f.Reason = Unknown, "cannot establish presubmit eligibility for explicit trigger"
		} else if check.When.Kind != 0 {
			f.Line = check.When.Line
			f.compile(check.When)
		}
		results = append(results, f)
	}
	_, err := order(results)
	return results, err
}

func (r *Rule) compile(node yaml.Node) {
	changed, raw, ok := predicates(node)
	if !ok {
		r.Reason = "unsupported or empty condition"
		return
	}
	var expr []string
	if raw != "" {
		parts := expression.FindStringSubmatch(raw)
		if parts == nil || json.Unmarshal([]byte(parts[2]), &expr) != nil || len(expr) == 0 {
			r.Reason = "expected changed() with a nonempty JSON string array, optionally negated"
			return
		}
		r.negated = parts[1] == "!"
	}
	for i, patterns := range [][]string{changed, expr} {
		for _, pattern := range patterns {
			segments := strings.Split(pattern, "/")
			if i == 0 {
				r.changed = append(r.changed, segments)
			} else {
				r.expr = append(r.expr, segments)
			}
			for _, s := range segments {
				if _, err := path.Match(s, ""); err != nil || s == "" || s == "." || s == ".." || strings.Contains(s, "\\") {
					r.Reason = fmt.Sprintf("unsupported pattern %q", pattern)
					return
				}
			}
		}
	}
}

// matchPath streams file segments over a compiled pattern. reachable[i] means
// the first i pattern segments match the file prefix consumed so far.
// A globstar may consume nothing (left) or one more segment (previous row).
func matchPath(pattern []string, file string) bool {
	var small [32]bool
	reachable := small[:]
	if len(pattern) >= len(small) {
		reachable = make([]bool, len(pattern)+1)
	}
	reachable[0] = true
	for i, s := range pattern {
		if s != "**" {
			break
		}
		reachable[i+1] = true
	}
	for part := range strings.SplitSeq(file, "/") {
		diagonal := reachable[0]
		reachable[0] = false
		live := false
		for i, s := range pattern {
			previous := reachable[i+1]
			switch {
			case s == "**":
				reachable[i+1] = reachable[i] || previous
			case diagonal:
				reachable[i+1], _ = path.Match(s, part)
			default:
				reachable[i+1] = false
			}
			diagonal = previous
			live = live || reachable[i+1]
		}
		if !live {
			return false
		}
	}
	return reachable[len(pattern)]
}
