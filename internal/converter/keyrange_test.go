package converter

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestKeyRangeCeilingMidpoint(t *testing.T) {
	for _, tc := range []struct{ low, high, root, key, pitch int }{
		{36, 56, 60, 46, -14},
		{36, 57, 36, 47, 11},
		{36, 37, 37, 37, 0},
		{0, 127, 60, 64, 4},
		{0, 1, 2, 1, -1},
		{126, 127, 125, 127, 2},
		{0, 2, 127, 1, -126},
	} {
		t.Run(fmt.Sprintf("%d..%d_root%d", tc.low, tc.high, tc.root), func(t *testing.T) {
			source := fixture(t)
			program := mustParse(t, source["program.xml"].Data)
			list := program.Child("List", "layers").Children[0].Child("List", "zones")
			list.Children = list.Children[:1]
			zone := list.Children[0]
			zone.Set("lowKey", strconv.Itoa(tc.low))
			zone.Set("highKey", strconv.Itoa(tc.high))
			zone.Set("rootNote", strconv.Itoa(tc.root))
			zone.Set("tune", "0.151199996471405029296875")
			zone.Set("loopStart", "000100")
			zone.Set("loopEnd", "200")
			zone.Children = append(zone.Children, gainOffsets("-2.9500000476837158203125"))
			source["program.xml"].Data = mustEncode(t, program)
			original := append([]byte(nil), source["program.xml"].Data...)
			result, err := Convert(source)
			if err != nil {
				t.Fatal(err)
			}
			if result.Zones != 1 || result.Pads != 1 || len(result.Warnings) != 0 {
				t.Fatal("unexpected counts or warnings")
			}
			wantHint := fmt.Sprintf("sample %q: source rootNote=%d, key range %d..%d collapsed to ceiling midpoint %d -> Layer wave/transpose=\"%d\" (%+d semitones); sole trigger MIDI key %d", "csnr_on_01.flac", tc.root, tc.low, tc.high, tc.key, tc.pitch, tc.pitch, tc.key)
			if len(result.Hints) != 1 || result.Hints[0] != wantHint {
				t.Fatalf("expected range hint even for zero pitch: %v", result.Hints)
			}
			pads := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children
			for _, pad := range pads {
				attrs := pad.Child("Attributes", "attributes")
				zones := pad.Child("List", "zones")
				if attrs.Get("triggerKey1") != strconv.Itoa(tc.key) {
					if zones != nil {
						t.Fatal("range expanded onto extra pads")
					}
					continue
				}
				if zones == nil || len(zones.Children) != 1 || attrs.Get("triggerKey2") != "-1" {
					t.Fatal("missing midpoint zone or second trigger enabled")
				}
				out := zones.Children[0]
				if out.Get("lowKey") != strconv.Itoa(tc.key) || out.Get("highKey") != "-1" || out.Get("rootNote") != "0" || out.Get("fixPitch") != "0" || out.Get("singleKeyMode") != "1" {
					t.Fatal("incorrect single-trigger mapping")
				}
				wantTranspose := ""
				if tc.pitch != 0 {
					wantTranspose = strconv.Itoa(tc.pitch)
				}
				if offsetValue(t, pad, "wave", "transpose") != wantTranspose {
					t.Fatal("incorrect midpoint transpose")
				}
			}
			if !bytes.Equal(source["program.xml"].Data, original) {
				t.Fatal("source range modified")
			}
			// A range must produce the same documents as an explicit single-key
			// zone at the expected midpoint, apart from fresh package identity.
			zone.Set("lowKey", strconv.Itoa(tc.key))
			zone.Set("highKey", strconv.Itoa(tc.key))
			source["program.xml"].Data = mustEncode(t, program)
			baseline, err := Convert(source)
			if err != nil {
				t.Fatal(err)
			}
			for name, data := range result.Contents.XML {
				if !bytes.Equal(bytes.ReplaceAll(data, []byte(result.ID), []byte(baseline.ID)), baseline.Contents.XML[name]) {
					t.Fatal("range handling changed unrelated output", name)
				}
			}
			if len(result.Contents.Samples) != 1 || result.Contents.Samples[0] != "csnr_on_01.flac" {
				t.Fatal("sample association changed")
			}
		})
	}
}

func TestMidpointPadGrouping(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		source := fixture(t)
		program := mustParse(t, source["program.xml"].Data)
		layers := program.Child("List", "layers")
		list := layers.Children[0].Child("List", "zones")
		list.Children = list.Children[:2]
		list.Children[0].Set("lowKey", "36")
		list.Children[0].Set("highKey", "56")
		list.Children[0].Set("rootNote", "60")
		list.Children[0].Set("highVelo", "20")
		// A single-key zone from another source layer lands on the same pad.
		list.Children[1].Set("lowKey", "46")
		list.Children[1].Set("highKey", "46")
		list.Children[1].Set("rootNote", "60")
		if conflict {
			list.Children[1].Set("rootNote", "59")
		}
		second := clone(t, layers.Children[0])
		second.Child("List", "zones").Children = second.Child("List", "zones").Children[1:]
		list.Children = list.Children[:1]
		layers.Children = append(layers.Children, second)
		source["program.xml"].Data = mustEncode(t, program)
		result, err := Convert(source)
		if conflict {
			if err == nil || result != nil || !strings.Contains(err.Error(), "MIDI key 46 has conflicting transpose offsets") {
				t.Fatal("expected midpoint pad transpose conflict", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if result.Pads != 1 || result.Zones != 2 || len(result.Warnings) != 1 || len(result.Hints) != 2 {
			t.Fatal("wrong grouping or diagnostics")
		}
		pad := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children[10]
		if offsetValue(t, pad, "wave", "transpose") != "-14" {
			t.Fatal("missing shared midpoint transpose")
		}
		zones := pad.Child("List", "zones").Children
		if len(zones) != 2 || zones[0].Get("highVelo") != "17" || zones[1].Get("lowVelo") != "18" {
			t.Fatal("midpoint grouping bypassed velocity repair")
		}
	}
}
