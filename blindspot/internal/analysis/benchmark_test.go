package analysis

import (
	"fmt"
	"testing"
)

// BenchmarkPathInventory measures the detector alone, excluding Git and YAML I/O.
func BenchmarkPathInventory(b *testing.B) {
	for _, size := range []int{1000, 10000, 100000} {
		b.Run(fmt.Sprintf("paths-%d", size), func(b *testing.B) {
			files := make([]string, size)
			files[0] = "docs/guide.md"
			for i := 1; i < size; i++ {
				files[i] = fmt.Sprintf("services/team%d/pkg%d/worker.go", i%24, i)
			}
			old := rule(b, "    when: {changed: ['services/**/*.go','lib/**/*.go']}")
			next := rule(b, "    when:\n      changed: ['services/**/*.go','lib/**/*.go']\n      expr: '!changed([\"docs/**\"])'")
			b.ReportAllocs()
			for b.Loop() {
				found, err := compare(b.Context(), old, next, files, nil, true)
				if err != nil || len(found) != 1 || found[0].Rule != "BS001" {
					b.Fatal(found, err)
				}
			}
		})
	}
}
