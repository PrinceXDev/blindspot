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

type condition struct {
	Changed []string       `yaml:"changed"`
	Expr    string         `yaml:"expr"`
	Extra   map[string]any `yaml:",inline"`
}

var expression = regexp.MustCompile(`^\s*(!?)\s*changed\s*\(\s*(\[.*\])\s*\)\s*$`)

// Evaluate reports trigger decisions in declaration order. Unknown means that
// the file contains a policy outside the supported expression subset.
func Evaluate(filename string, data []byte, files []string) ([]Finding, error) {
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
	results := make([]Finding, 0, len(nodes)/2)
	for i := 0; i < len(nodes); i += 2 {
		name, body := nodes[i], nodes[i+1]
		if name.Tag != "!!str" || seen[name.Value] || body.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s:%d: invalid or duplicate check %q", filename, name.Line, name.Value)
		}
		seen[name.Value] = true
		f := Finding{File: filename, Line: name.Line, Check: name.Value, Decision: Run}
		var check struct {
			When     yaml.Node `yaml:"when"`
			Trigger  yaml.Node `yaml:"trigger"`
			Triggers yaml.Node `yaml:"triggers"`
		}
		if err := body.Decode(&check); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", filename, name.Line, err)
		}
		if check.Trigger.Kind != 0 || check.Triggers.Kind != 0 {
			f.Decision, f.Reason = Unknown, "explicit trigger requires event context"
		} else if check.When.Kind != 0 {
			f.Line = check.When.Line
			f.Decision, f.Reason = evaluateWhen(check.When, files)
		}
		results = append(results, f)
	}
	return results, nil
}

func evaluateWhen(node yaml.Node, files []string) (Decision, string) {
	var c condition
	if node.Kind != yaml.MappingNode || node.Decode(&c) != nil || len(c.Extra) > 0 || (len(c.Changed) == 0 && c.Expr == "") {
		return Unknown, "unsupported or empty condition"
	}
	enabled := true
	if c.Changed != nil {
		ok, err := matches(c.Changed, files)
		if err != nil {
			return Unknown, err.Error()
		}
		enabled = ok
	}
	if c.Expr != "" {
		parts := expression.FindStringSubmatch(c.Expr)
		var patterns []string
		if parts == nil || json.Unmarshal([]byte(parts[2]), &patterns) != nil {
			return Unknown, "expected changed() with a JSON string array, optionally negated"
		}
		ok, err := matches(patterns, files)
		if err != nil {
			return Unknown, err.Error()
		}
		if parts[1] == "!" {
			ok = !ok
		}
		enabled = enabled && ok
	}
	if enabled {
		return Run, ""
	}
	return Skip, ""
}

func matches(patterns, files []string) (bool, error) {
	if len(patterns) == 0 {
		return false, fmt.Errorf("empty path list")
	}
	found := false
	for _, pattern := range patterns {
		segments := strings.Split(pattern, "/")
		for _, s := range segments {
			if _, err := path.Match(s, ""); err != nil || s == "" || s == "." || s == ".." || strings.Contains(s, "\\") {
				return false, fmt.Errorf("unsupported pattern %q", pattern)
			}
		}
		for _, file := range files {
			if matchPath(segments, strings.Split(file, "/")) {
				found = true
				break
			}
		}
	}
	return found, nil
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
