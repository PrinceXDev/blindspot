package analysis

import "github.com/PrinceXDev/blindspot/internal/trigger"

type Scenario struct {
	Paths  []string         `json:"paths"`
	Before trigger.Decision `json:"before"`
	After  trigger.Decision `json:"after"`
}

// suppression finds a shortest set that runs under both policies, followed by
// one extra file that suppresses only the proposed check. A state is the OR
// of four predicate bits. Adding a path that changes no bits is redundant.
func suppression(old, next trigger.Rule, representatives [16]string) []Scenario {
	type state struct {
		mask  uint8
		files []string
	}
	scenario := func(s state) Scenario {
		return Scenario{s.files, old.Decide(s.mask >> 2), next.Decide(s.mask & 3)}
	}
	var seen [16]bool
	queue := []state{{}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		start := scenario(current)
		for i, file := range representatives {
			if file == "" {
				continue
			}
			union := current.mask | uint8(i)
			if len(current.files) > 0 && union == current.mask {
				continue
			}
			candidate := state{union, append(current.files[:len(current.files):len(current.files)], file)}
			end := scenario(candidate)
			if len(current.files) > 0 && start.Before == trigger.Run && start.After == trigger.Run && end.Before == trigger.Run && end.After == trigger.Skip {
				return []Scenario{start, end}
			}
			if !seen[union] {
				seen[union] = true
				queue = append(queue, candidate)
			}
		}
	}
	return nil
}
