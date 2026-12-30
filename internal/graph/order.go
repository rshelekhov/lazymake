package graph

import "errors"

const (
	maxCycles    = 256
	maxPathBytes = 256 << 10
)

type frame struct {
	name      string
	remaining []string
}

// DependencyOrder walks only declared prerequisites reachable from root.
// DFS postorder respects source order between siblings. Lookup can stop the
// walk before expanding an unreasonably large set of shared prerequisites.
func DependencyOrder(root string, lookup func(string) ([]string, bool, error)) ([]string, [][]string, error) {
	children, ok, err := lookup(root)
	if err != nil || !ok {
		return nil, nil, err
	}
	var order []string
	var cycles [][]string
	pathBudget := maxPathBytes
	stack := []frame{{name: root, remaining: children}}
	// Active nodes store their stack index. Completed nodes use -1.
	position := map[string]int{root: 0}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if len(top.remaining) == 0 {
			order = append(order, top.name)
			position[top.name] = -1
			stack = stack[:len(stack)-1]
			continue
		}
		child := top.remaining[0]
		top.remaining = top.remaining[1:]
		if start, seen := position[child]; seen {
			if start >= 0 {
				path := cyclePath(stack[start:], &pathBudget)
				if path == nil || len(cycles) >= maxCycles {
					return nil, nil, errors.New("dependency cycle reporting limit exceeded")
				}
				cycles = append(cycles, path)
			}
			continue
		}
		children, declared, err := lookup(child)
		if err != nil {
			return nil, nil, err
		}
		if declared {
			position[child] = len(stack)
			stack = append(stack, frame{name: child, remaining: children})
		}
	}
	return order, cycles, nil
}

// A short multi-target rule can encode a dense graph. Charge for the entire
// path, including separators and the closing name, before copying it.
func cyclePath(branch []frame, remaining *int) []string {
	*remaining -= len(branch[0].name)
	for _, f := range branch {
		*remaining -= len(f.name) + len(" -> ")
		if *remaining < 0 {
			return nil
		}
	}
	path := make([]string, len(branch)+1)
	for i, f := range branch {
		path[i] = f.name
	}
	path[len(branch)] = path[0]
	return path
}
