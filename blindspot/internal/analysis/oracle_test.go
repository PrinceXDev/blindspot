package analysis

import (
	"fmt"
	"math/bits"
	"testing"

	"github.com/PrinceXDev/blindspot/internal/trigger"
)

// Enumerate actual file sets independently of the compressed state search.
func TestShortestEvidenceAgainstExhaustiveSearch(t *testing.T) {
	files := []string{"payments/pay.go", "ledger/post.go", "docs/help.md", "misc.txt"}
	filters := []string{"", "    when: {changed: ['payments/**']}", "    when: {changed: ['**/*.go']}", "    when: {changed: ['payments/**'], expr: 'changed([\"ledger/**\"])'}"}
	for _, prefix := range []string{"", "      changed: ['payments/**']\n"} {
		for _, dir := range []string{"payments", "ledger", "docs"} {
			filters = append(filters, fmt.Sprintf("    when:\n%s      expr: '!changed([\"%s/**\"])'", prefix, dir))
		}
	}
	for _, a := range filters {
		for _, b := range filters {
			old, next := rule(t, a), rule(t, b)
			for inventory := 1; inventory < 1<<len(files); inventory++ {
				var reps [16]string
				for i, p := range files {
					if inventory&(1<<i) != 0 {
						reps[old.Mask(p)<<2|next.Mask(p)] = p
					}
				}
				run := func(r trigger.Rule, set int) bool {
					var mask uint8
					for i, p := range files {
						if set&(1<<i) != 0 {
							mask |= r.Mask(p)
						}
					}
					return r.Decide(mask) == trigger.Run
				}
				want := 0
				for set := inventory; set > 0; set = (set - 1) & inventory {
					if !run(old, set) || !run(next, set) {
						continue
					}
					for i := range files {
						enlarged := set | 1<<i
						if enlarged&inventory != enlarged || !run(old, enlarged) || run(next, enlarged) {
							continue
						}
						if size := bits.OnesCount(uint(enlarged)); want == 0 || size < want {
							want = size
						}
					}
				}
				got := suppression(old, next, reps)
				size := 0
				if len(got) > 0 {
					size = len(got[1].Paths)
				}
				if size != want {
					t.Fatalf("base=%q head=%q files=%b got %d want %d", a, b, inventory, size, want)
				}
			}
		}
	}
}
