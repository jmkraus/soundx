package converter

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

func TestRepairVelocityOverlaps(t *testing.T) {
	for _, tc := range []struct {
		name      string
		input     [][2]int
		want      [][2]int
		corrected int
		wantError string
	}{
		{name: "empty"},
		{name: "single", input: [][2]int{{1, 127}}, want: [][2]int{{1, 127}}},
		{name: "adjacent", input: [][2]int{{1, 14}, {15, 28}}, want: [][2]int{{1, 14}, {15, 28}}},
		{name: "gap", input: [][2]int{{1, 10}, {20, 30}}, want: [][2]int{{1, 10}, {20, 30}}},
		{name: "shared endpoint", input: [][2]int{{1, 14}, {14, 28}}, want: [][2]int{{1, 14}, {15, 28}}, corrected: 1},
		{name: "even mean", input: [][2]int{{1, 50}, {40, 80}}, want: [][2]int{{1, 45}, {46, 80}}, corrected: 1},
		{name: "fractional mean", input: [][2]int{{1, 51}, {40, 80}}, want: [][2]int{{1, 45}, {46, 80}}, corrected: 1},
		{name: "unsorted", input: [][2]int{{40, 80}, {1, 50}}, want: [][2]int{{1, 45}, {46, 80}}, corrected: 1},
		{name: "chain", input: [][2]int{{1, 50}, {40, 90}, {80, 127}}, want: [][2]int{{1, 45}, {46, 85}, {86, 127}}, corrected: 2},
		{name: "gap after overlap", input: [][2]int{{1, 20}, {15, 30}, {50, 80}}, want: [][2]int{{1, 17}, {18, 30}, {50, 80}}, corrected: 1},
		{name: "identical", input: [][2]int{{1, 127}, {1, 127}, {1, 127}}, want: [][2]int{{1, 64}, {65, 65}, {66, 127}}, corrected: 2},
		{name: "reserve future", input: [][2]int{{1, 3}, {1, 3}, {1, 3}}, want: [][2]int{{1, 1}, {2, 2}, {3, 3}}, corrected: 2},
		{name: "singleton first", input: [][2]int{{40, 40}, {40, 50}}, want: [][2]int{{40, 40}, {41, 50}}, corrected: 1},
		{name: "singleton last", input: [][2]int{{1, 50}, {50, 50}}, want: [][2]int{{1, 49}, {50, 50}}, corrected: 1},
		{name: "velocity zero", input: [][2]int{{0, 10}, {8, 127}}, want: [][2]int{{0, 9}, {10, 127}}, corrected: 1},
		{name: "velocity 127", input: [][2]int{{126, 127}, {127, 127}}, want: [][2]int{{126, 126}, {127, 127}}, corrected: 1},
		{name: "nested", input: [][2]int{{1, 127}, {40, 60}}, wantError: "nested ranges"},
		{name: "impossible", input: [][2]int{{40, 40}, {40, 40}}, wantError: "not enough distinct velocity values"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zones := make([]mappedZone, len(tc.input))
			var before, after [128]bool
			for i, bounds := range tc.input {
				zones[i] = mappedZone{file: fmt.Sprint(i), low: bounds[0], high: bounds[1]}
				for v := bounds[0]; v <= bounds[1]; v++ {
					before[v] = true
				}
			}
			ordered := append([]mappedZone(nil), zones...)
			sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].low < ordered[j].low })
			corrected, err := repairVelocityOverlaps(zones)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("expected %q, got %v", tc.wantError, err)
				}
				return
			}
			if err != nil || corrected != tc.corrected {
				t.Fatalf("got %d corrections, %v; want %d", corrected, err, tc.corrected)
			}
			for i, zone := range zones {
				if zone.low != tc.want[i][0] || zone.high != tc.want[i][1] || zone.file != ordered[i].file {
					t.Fatalf("zone %d: got %+v, want %v", i, zone, tc.want[i])
				}
				if zone.low < 0 || zone.high > 127 || zone.low > zone.high || (i > 0 && zones[i-1].high >= zone.low) {
					t.Fatal("invalid repaired ranges")
				}
				for v := zone.low; v <= zone.high; v++ {
					after[v] = true
				}
			}
			if before != after {
				t.Fatal("repair changed coverage or gaps")
			}
			if corrected, err := repairVelocityOverlaps(zones); err != nil || corrected != 0 {
				t.Fatal("repair is not idempotent")
			}
		})
	}
	for _, count := range []int{128, 129} {
		zones := make([]mappedZone, count)
		for i := range zones {
			zones[i] = mappedZone{low: 0, high: 127}
		}
		corrected, err := repairVelocityOverlaps(zones)
		if count == 129 {
			if err == nil {
				t.Fatal("accepted more zones than velocities")
			}
			continue
		}
		if err != nil || corrected != 127 {
			t.Fatal("failed to divide full velocity range", err)
		}
		for i, zone := range zones {
			if zone.low != i || zone.high != i {
				t.Fatal("zone did not receive unique velocity")
			}
		}
	}
}
