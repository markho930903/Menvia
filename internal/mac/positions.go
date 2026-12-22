//go:build darwin

package mac

import (
	"cmp"
	"slices"
	"strings"
)

// MenuPositions records just the affected status items, [original, temporary].
// The system measures these offsets from the right edge of the menu bar.
type MenuPositions map[string][2]float64

func LeftPositions(id string) MenuPositions {
	var state struct {
		Positions map[string]float64
		Owners    []string
	}
	if perform("menuPositions", id, &state) != nil {
		return nil
	}
	return leftPositions(state.Positions, state.Owners)
}

func leftPositions(positions map[string]float64, owners []string) MenuPositions {
	var keys []string
	var left float64
	for key, position := range positions {
		item, status := strings.CutPrefix(key, "status:")
		owner, _, ok := strings.Cut(item, "::")
		if status && ok && slices.Contains(owners, owner) {
			keys = append(keys, key)
		} else {
			left = max(left, position)
		}
	}
	// Keep an application's own items in their existing relative order.
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(positions[a], positions[b]), cmp.Compare(a, b))
	})
	moves := make(MenuPositions)
	for _, key := range keys {
		if positions[key] > left {
			left = positions[key]
			continue
		}
		// Reserve one menu bar slot beyond the current leftmost item.
		left += 32
		moves[key] = [2]float64{positions[key], left}
	}
	return moves
}

func SetPositions(moves MenuPositions, restore bool) error {
	if len(moves) == 0 {
		return nil
	}
	return perform("setPositions", map[string]any{"moves": moves, "restore": restore}, nil)
}
