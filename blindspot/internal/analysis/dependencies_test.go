package analysis

import (
	"context"
	"math/bits"
	"slices"
	"strings"
	"testing"

	"github.com/PrinceXDev/blindspot/internal/trigger"
)

const consumer = `  test:
    when: {changed: ["src/**"]}
    inputs: [{path: pkg, from: {check: pack, output: bin}}]
  pack:
    inputs: [{path: file, from: {check: build, output: bin}}]
  build:
    cmd: echo build
`

func TestInputLoss(t *testing.T) {
	prefix := "version: 1\nchecks:\n"
	old := prefix + consumer
	broken := old + "    when: {expr: '!changed([\"docs/**\"])'}\n"
	for _, tc := range []struct{ base, head, rule, level string }{
		{old, broken, "BS007", "error"},
		{broken, broken, "", ""},
		{broken, old, "", ""},
		{old, strings.Replace(broken, "  test:", "  test:\n    advisory: true", 1), "BS007", "warning"},
		{old, old + "    when: {requested: true}\n", "incomplete", "warning"},
		{old, strings.Replace(broken, "    inputs: [{path: pkg, from: {check: pack, output: bin}}]", "    needs: [pack]", 1), "", ""},
		{old, strings.Replace(broken, "changed: [\"src/**\"]", "changed: [\"src/**\"], expr: '!changed([\"docs/**\"])'", 1), "", ""},
	} {
		parse := func(src string) []trigger.Rule {
			rules, err := trigger.ParsePresubmit("ci.yaml", []byte(src))
			if err != nil {
				t.Fatal(err)
			}
			return rules
		}
		next := map[string]trigger.Rule{}
		for _, r := range parse(tc.head) {
			next[r.Check] = r
		}
		// Restrict assertions to the leaf. The intermediate may also lose coverage.
		issues, err := indirect(t.Context(), parse(tc.base), next, []string{".chainguard/ci.yaml", "docs/a", "src/x"})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, i := range issues {
			if i.Check != "test" {
				continue
			}
			if found || i.Rule != tc.rule || i.Severity != tc.level {
				t.Fatal(tc, issues)
			}
			found = true
			if i.Rule == "BS007" && (!slices.Equal(i.Chain, []string{"build", "pack", "test"}) || !slices.Equal(i.Witness, []string{"docs/a", "src/x"}) || i.Line != 5+strings.Count(tc.head, "advisory:")) {
				t.Fatal(i)
			}
		}
		if found != (tc.rule != "") {
			t.Fatal(tc, issues)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := indirect(ctx, parse(old), next, []string{"a"}); err != context.Canceled && tc.rule == "BS007" {
			t.Fatal(err)
		}
	}
}

// The oracle uses literal membership sets, independent of the YAML matcher,
// graph traversal and compressed search. Each bit names a tracked file.
func TestArtifactOracle(t *testing.T) {
	filters := []string{"", "changed: ['a']", "changed: ['b']", "expr: '!changed([\"c\"])'", "changed: ['a'], expr: '!changed([\"b\"])'"}
	runs := func(k, set int) bool {
		return []bool{true, set&1 != 0, set&2 != 0, set&4 == 0, set&1 != 0 && set&2 == 0}[k]
	}
	var rules []trigger.Rule
	for _, f := range filters {
		suffix := ""
		if f != "" {
			suffix = "    when: {" + f + "}"
		}
		rules = append(rules, rule(t, suffix))
	}
	cases := 0
	for a := range rules {
		for b := range rules {
			for c := range rules {
				for d := range rules {
					for inventory := 1; inventory < 8; inventory++ {
						cases++
						var files []string
						for i, path := range []string{"a", "b", "c"} {
							if inventory&(1<<i) != 0 {
								files = append(files, path)
							}
						}
						best := 4
						for set := inventory; set > 0; set = (set - 1) & inventory {
							if runs(a, set) && runs(b, set) && runs(c, set) && !runs(d, set) {
								best = min(best, bits.OnesCount(uint(set)))
							}
						}
						base := []source{{rules[a], -1, 1}, {rules[b], 0, 2}}
						head := []source{{rules[c], -1, 1}, {rules[d], 0, 2}}
						got, err := inputLoss(t.Context(), base, head, files)
						if err != nil || (got == nil) != (best == 4) {
							t.Fatal(a, b, c, d, inventory, got, err)
						}
						if got != nil {
							set := 0
							for _, p := range got.Witness {
								set |= 1 << strings.Index("abc", p)
							}
							if len(got.Witness) != best || !runs(a, set) || !runs(b, set) || !runs(c, set) || runs(d, set) {
								t.Fatal(a, b, c, d, inventory, got)
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d artifact comparisons", cases)
}
