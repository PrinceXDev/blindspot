package analysis

import (
	"math/bits"
	"slices"
	"testing"
)

// Membership is hand-labelled, independent of the production glob matcher.
// Each bit denotes one file. A policy requires any include, any second
// prerequisite, and no veto. Zero means the predicate is absent.
type policy struct {
	yaml                   string
	include, require, veto int
}

func (p policy) runs(set int) bool {
	return (p.include == 0 || set&p.include != 0) && (p.require == 0 || set&p.require != 0) && set&p.veto == 0
}

func minimum(old, next policy, inventory int) int {
	best := 0
	for set := inventory; set != 0; set = (set - 1) & inventory {
		if !old.runs(set) || !next.runs(set) {
			continue
		}
		for remaining := inventory &^ set; remaining != 0; remaining &= remaining - 1 {
			mixed := set | (remaining & -remaining)
			if old.runs(mixed) && !next.runs(mixed) {
				n := bits.OnesCount(uint(mixed))
				if best == 0 || n < best {
					best = n
				}
			}
		}
	}
	return best
}

func TestAdversarialMatrix(t *testing.T) {
	paths := []string{"src/main.go", "src/.hidden/x.go", "docs/a,b.md", "docs-old/a.md", "ledger/é.go", "LICENSE"}
	const (
		main = 1 << iota
		hidden
		docs
		sibling
		ledger
		license
		src = main | hidden
	)
	cases := []policy{
		{},
		{"changed: ['src/**']", src, 0, 0},
		{"changed: ['src/*']", main, 0, 0},
		{"changed: ['**/*.go']", src | ledger, 0, 0},
		{"changed: ['docs/**','docs-old/**','docs/**']", docs | sibling, 0, 0},
		{"changed: ['src/**'], expr: 'changed([\"ledger/**\"])'", src, ledger, 0},
		{"expr: '!changed([\"docs/**\"])'", 0, 0, docs},
		{"expr: '!changed([\"docs*/**\"])'", 0, 0, docs | sibling},
		{"expr: '!changed([\"LICENSE\"])'", 0, 0, license},
		{"changed: ['src/**'], expr: '!changed([\"docs/a,b.md\"])'", src, 0, docs},
		{"changed: ['**/*.go'], expr: '!changed([\"src/**\"])'", src | ledger, 0, src},
		{"expr: '!changed([\"ledger/?.go\"])'", 0, 0, ledger},
		{"changed: ['missing/**']", 64, 0, 0},
	}
	parse := func(p policy) string {
		if p.yaml == "" {
			return ""
		}
		return "    when: {" + p.yaml + "}\n"
	}
	var tp, tn, fp, fn int
	for _, a := range cases {
		for _, b := range cases {
			old, next := rule(t, parse(a)), rule(t, parse(b))
			for inventory := 1; inventory < 1<<len(paths); inventory++ {
				var files []string
				for i, path := range paths {
					if inventory&(1<<i) != 0 {
						files = append(files, path)
					}
				}
				issues, err := compare(t.Context(), old, next, files, nil, true)
				if err != nil {
					t.Fatal(err)
				}
				want := minimum(a, b, inventory)
				got := false
				for _, issue := range issues {
					if issue.Rule == "incomplete" {
						t.Fatal(a, b, issue)
					}
					if issue.Rule != "BS001" {
						continue
					}
					if got || issue.Severity != "error" || len(issue.Evidence) != 2 || len(issue.Witness) < 2 {
						t.Fatal(issue)
					}
					got = true
					var set, before int
					for _, path := range issue.Witness {
						i := slices.Index(paths, path)
						if i < 0 || inventory&(1<<i) == 0 || set&(1<<i) != 0 {
							t.Fatal(issue)
						}
						before, set = set, set|1<<i
					}
					e := issue.Evidence
					if !slices.Equal(e[0].Paths, issue.Witness[:len(issue.Witness)-1]) || !slices.Equal(e[1].Paths, issue.Witness) || e[0].Before != "run" || e[0].After != "run" || e[1].Before != "run" || e[1].After != "skip" || !a.runs(before) || !b.runs(before) || !a.runs(set) || b.runs(set) || len(issue.Witness) != want {
						t.Errorf("invalid evidence %v -> %v %v: %+v", a, b, files, issue)
					}
				}
				switch {
				case got && want > 0:
					tp++
				case got:
					fp++
				case want > 0:
					fn++
					t.Errorf("missed %v -> %v %v", a, b, files)
				default:
					tn++
				}
			}
		}
	}
	t.Logf("BS001 cases=%d TP=%d TN=%d FP=%d FN=%d", tp+tn+fp+fn, tp, tn, fp, fn)
	if fp+fn != 0 || tp == 0 || tn == 0 {
		t.Fail()
	}
}
