package trigger

import (
	"bytes"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Deletion is a contiguous range of complete source lines, one-based.
type Deletion struct {
	First     int
	Count     int
	Candidate []byte
}

func field(node *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i], node.Content[i+1]
		}
	}
	return nil, nil
}

func plainTree(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode || n.ShortTag() == "!!merge" {
		return false
	}
	for _, child := range n.Content {
		if !plainTree(child) {
			return false
		}
	}
	return true
}

// RemoveVeto permits only a standalone negated changed expression. The
// candidate must decode to exactly the original document minus that field.
func RemoveVeto(data []byte, check string) (Deletion, bool) {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) != 1 || !plainTree(&doc) {
		return Deletion{}, false
	}
	_, checks := field(doc.Content[0], "checks")
	_, job := field(checks, check)
	key, when := field(job, "when")
	expr, value := field(when, "expr")
	if value == nil || when.Style&yaml.FlowStyle != 0 || expr.Line != value.Line ||
		value.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 || strings.Contains(value.Value, "\n") {
		return Deletion{}, false
	}
	var rule Rule
	rule.compile(*when)
	if rule.Reason != "" || !rule.negated {
		return Deletion{}, false
	}
	first := expr.Line
	if len(when.Content) == 2 {
		first = key.Line
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	if expr.Line-first > 1 || first < 1 || expr.Line > len(lines) {
		return Deletion{}, false
	}
	for _, line := range lines[first-1 : expr.Line] {
		if bytes.ContainsRune(line, '#') {
			return Deletion{}, false
		}
	}
	candidate := bytes.Join([][]byte{bytes.Join(lines[:first-1], nil), bytes.Join(lines[expr.Line:], nil)}, nil)
	var original, reparsed map[string]any
	if yaml.Unmarshal(data, &original) != nil || yaml.Unmarshal(candidate, &reparsed) != nil {
		return Deletion{}, false
	}
	jobs, _ := original["checks"].(map[string]any)
	target, _ := jobs[check].(map[string]any)
	conditions, _ := target["when"].(map[string]any)
	if conditions == nil {
		return Deletion{}, false
	}
	delete(conditions, "expr")
	if len(conditions) == 0 {
		delete(target, "when")
	}
	if !reflect.DeepEqual(original, reparsed) {
		return Deletion{}, false
	}
	return Deletion{first, expr.Line - first + 1, candidate}, true
}

// SameFilter compares the supported predicates, independently of source lines.
func SameFilter(a, b Rule) bool {
	return a.Reason == "" && b.Reason == "" && a.negated == b.negated && reflect.DeepEqual(a.changed, b.changed) && reflect.DeepEqual(a.expr, b.expr)
}
