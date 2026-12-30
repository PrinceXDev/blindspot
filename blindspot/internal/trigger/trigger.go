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
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Check    string   `json:"check"`
	Decision Decision `json:"decision"`
	Reason   string   `json:"reason,omitempty"`
}

// Rule holds the two path predicates supported by the preview.
// Their per-file match bits combine by OR across any set of files.
type Rule struct {
	Finding
	changed, expr []string
	negated       bool
	Advisory      bool
}

// HasPositiveFilter separates narrowed allowlists from first-time scoping.
func (r Rule) HasPositiveFilter() bool { return len(r.changed) > 0 || len(r.expr) > 0 && !r.negated }

func (r Rule) Mask(file string) uint8 {
	var mask uint8
	for i, patterns := range [][]string{r.changed, r.expr} {
		for _, p := range patterns {
			if matchPath(strings.Split(p, "/"), strings.Split(file, "/")) {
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

type condition struct {
	Changed []string       `yaml:"changed"`
	Expr    string         `yaml:"expr"`
	Extra   map[string]any `yaml:",inline"`
}

var expression = regexp.MustCompile(`^\s*(!?)\s*changed\s*\(\s*(\[.*\])\s*\)\s*$`)

// Evaluate reports trigger decisions in declaration order. Unknown means that
// the file contains a policy outside the supported expression subset.
func Evaluate(filename string, data []byte, files []string) ([]Finding, error) {
	rules, err := Parse(filename, data)
	if err != nil {
		return nil, err
	}
	results := make([]Finding, 0, len(rules))
	for _, r := range rules {
		var mask uint8
		for _, file := range files {
			mask |= r.Mask(file)
		}
		f := r.Finding
		f.Decision = r.Decide(mask)
		results = append(results, f)
	}
	return results, nil
}

// Parse validates supported workflow conditions once for repeated simulation.
func Parse(filename string, data []byte) ([]Rule, error) {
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
			Advisory bool      `yaml:"advisory"`
			When     yaml.Node `yaml:"when"`
			Trigger  yaml.Node `yaml:"trigger"`
			Triggers yaml.Node `yaml:"triggers"`
		}
		if err := body.Decode(&check); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", filename, name.Line, err)
		}
		f.Advisory = check.Advisory
		if check.Trigger.Kind != 0 || check.Triggers.Kind != 0 {
			f.Decision, f.Reason = Unknown, "explicit trigger requires event context"
		} else if check.When.Kind != 0 {
			f.Line = check.When.Line
			f.compile(check.When)
		}
		results = append(results, f)
	}
	return results, nil
}

func (r *Rule) compile(node yaml.Node) {
	var c condition
	if node.Kind != yaml.MappingNode || node.Decode(&c) != nil || len(c.Extra) > 0 || (len(c.Changed) == 0 && c.Expr == "") || c.Changed != nil && len(c.Changed) == 0 {
		r.Reason = "unsupported or empty condition"
		return
	}
	r.changed = c.Changed
	if c.Expr != "" {
		parts := expression.FindStringSubmatch(c.Expr)
		if parts == nil || json.Unmarshal([]byte(parts[2]), &r.expr) != nil || len(r.expr) == 0 {
			r.Reason = "expected changed() with a nonempty JSON string array, optionally negated"
			return
		}
		r.negated = parts[1] == "!"
	}
	for _, patterns := range [][]string{r.changed, r.expr} {
		for _, pattern := range patterns {
			for _, s := range strings.Split(pattern, "/") {
				if _, err := path.Match(s, ""); err != nil || s == "" || s == "." || s == ".." || strings.Contains(s, "\\") {
					r.Reason = fmt.Sprintf("unsupported pattern %q", pattern)
					return
				}
			}
		}
	}
}

// Dynamic programming avoids recursive backtracking for adjacent globstars.
func matchPath(pattern, parts []string) bool {
	reachable := make([]bool, len(parts)+1)
	reachable[0] = true
	for _, segment := range pattern {
		if segment == "**" {
			for i := 1; i < len(reachable); i++ {
				reachable[i] = reachable[i] || reachable[i-1]
			}
			continue
		}
		for i := len(parts); i > 0; i-- {
			ok, _ := path.Match(segment, parts[i-1])
			reachable[i] = reachable[i-1] && ok
		}
		reachable[0] = false
	}
	return reachable[len(parts)]
}
