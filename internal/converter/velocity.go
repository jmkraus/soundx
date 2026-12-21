package converter

import (
	"errors"
	"fmt"
	"sort"
)

// repairVelocityOverlaps sorts zones without detaching them from their samples.
// Inclusive ranges are split at the floor of the conflicting endpoints' mean.
// Reserve at least one velocity for each later zone when overlaps are dense.
func repairVelocityOverlaps(zones []mappedZone) (int, error) {
	sort.SliceStable(zones, func(i, j int) bool { return zones[i].low < zones[j].low })
	for i := 1; i < len(zones); i++ {
		if zones[i].high < zones[i-1].high {
			return 0, fmt.Errorf("nested ranges %d..%d and %d..%d cannot be split in this order without losing velocity coverage", zones[i-1].low, zones[i-1].high, zones[i].low, zones[i].high)
		}
	}
	latest := make([]int, len(zones))
	for i := len(zones) - 1; i >= 0; i-- {
		latest[i] = zones[i].high
		if i+1 < len(zones) && latest[i] >= latest[i+1] {
			latest[i] = latest[i+1] - 1
		}
		if latest[i] < zones[i].low {
			return 0, errors.New("not enough distinct velocity values to keep every zone nonempty")
		}
	}
	corrected := 0
	for i := 1; i < len(zones); i++ {
		previous, next := &zones[i-1], &zones[i]
		if next.low > previous.high {
			continue
		}
		boundary := (previous.high + next.low) / 2
		boundary = max(boundary, previous.low)
		if boundary >= latest[i] {
			boundary = latest[i] - 1
		}
		previous.high = boundary
		next.low = boundary + 1
		corrected++
	}
	return corrected, nil
}
