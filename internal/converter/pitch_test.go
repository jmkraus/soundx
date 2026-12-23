package converter

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func TestRootNotePitchMapping(t *testing.T) {
	for _, tc := range []struct{ root, key, pitch int }{
		{45, 43, -2}, // Root above trigger: transpose down.
		{41, 43, 2},
		{64, 36, -28},
		{36, 64, 28},
		{36, 36, 0},
		{127, 0, -127},
		{0, 127, 127},
		// Differing notes observed in Root-Note-Example; no archive dependency.
		{48, 45, -3}, {50, 47, -3}, {45, 48, 3}, {47, 50, 3},
		{56, 54, -2}, {54, 55, 1}, {55, 56, 1}, {80, 79, -1}, {79, 80, 1},
	} {
		t.Run(fmt.Sprintf("root%d_key%d", tc.root, tc.key), func(t *testing.T) {
			source := fixture(t)
			program := mustParse(t, source["program.xml"].Data)
			list := program.Child("List", "layers").Children[0].Child("List", "zones")
			list.Children = list.Children[:1]
			zone := list.Children[0]
			zone.Set("rootNote", strconv.Itoa(tc.root))
			zone.Set("lowKey", strconv.Itoa(tc.key))
			zone.Set("highKey", strconv.Itoa(tc.key))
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
			if tc.pitch == 0 {
				if len(result.Hints) != 0 {
					t.Fatal("unchanged pitch should not produce hints")
				}
			} else {
				want := fmt.Sprintf("sample %q: source rootNote=%d, lowKey=highKey=%d -> Layer wave/transpose=\"%d\" (%+d semitones); sole trigger MIDI key %d", "csnr_on_01.flac", tc.root, tc.key, tc.pitch, tc.pitch, tc.key)
				if len(result.Hints) != 1 || result.Hints[0] != want {
					t.Fatalf("unexpected hints: %v", result.Hints)
				}
			}
			pads := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children
			for i, pad := range pads {
				attrs := pad.Child("Attributes", "attributes")
				if attrs.Get("triggerKey1") != strconv.Itoa((i+36)%128) || attrs.Get("triggerKey2") != "-1" {
					t.Fatal("pad triggers changed")
				}
				zones := pad.Child("List", "zones")
				if (i+36)%128 != tc.key {
					if zones != nil {
						t.Fatal("sample also assigned to another trigger")
					}
					continue
				}
				if zones == nil || len(zones.Children) != 1 || offsetValue(t, pad, "wave-amp", "dbOffset") != "-2.9500000476837158203125" {
					t.Fatal("sample or gain lost")
				}
				wantTranspose, wantOffsets := "", 1
				if tc.pitch != 0 {
					wantTranspose, wantOffsets = strconv.Itoa(tc.pitch), 2
				}
				if offsetValue(t, pad, "wave", "transpose") != wantTranspose || len(pad.Child("List", "param-offsets").Children) != wantOffsets {
					t.Fatal("incorrect Layer offsets")
				}
				out := zones.Children[0]
				if out.Child("List", "param-offsets") != nil {
					t.Fatal("shared offsets must not be duplicated on zones")
				}
				if out.Get("fixPitch") != "0" || out.Get("rootNote") != "0" || out.Get("lowKey") != strconv.Itoa(tc.key) || out.Get("highKey") != "-1" || out.Get("singleKeyMode") != "1" {
					t.Fatal("incorrect pitch or single-key mapping")
				}
				for _, attr := range []string{"tune", "loopStart", "loopEnd", "startSample", "endSample", "lowVelo", "highVelo"} {
					if out.Get(attr) != zone.Get(attr) {
						t.Fatal("pitch migration changed", attr)
					}
				}
			}
			output := filepath.Join(t.TempDir(), "output.soundx")
			if err := soundx.Write(source, result.Contents, output); err != nil {
				t.Fatal(err)
			}
			written, closeOutput, err := soundx.OpenSource(output)
			if err != nil {
				t.Fatal(err)
			}
			defer closeOutput()
			if !bytes.Equal(mustRead(t, written, "csnr_on_01.flac"), source["csnr_on_01.flac"].Data) || !bytes.Equal(result.Contents.XML["parameters.xml"], reference(t, "parameters.xml")) || !bytes.Equal(original, source["program.xml"].Data) {
				t.Fatal("sample, default parameters or source bytes changed")
			}
		})
	}
}

func TestSharedPitchThroughVelocityRepair(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	list := program.Child("List", "layers").Children[0].Child("List", "zones")
	list.Children = list.Children[:3]
	gains := []string{"-3.3", "0.1", "-0.0"}
	for i, zone := range list.Children {
		zone.Set("rootNote", "38")
		zone.Children = append(zone.Children, gainOffsets(gains[i]))
	}
	list.Children[0].Set("highVelo", "50")
	list.Children[1].Set("lowVelo", "40")
	list.Children[1].Set("highVelo", "80")
	list.Children[2].Set("lowVelo", "81")
	list.Children[2].Set("highVelo", "127")
	list.Children[0], list.Children[2] = list.Children[2], list.Children[0]
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if result.Pads != 1 || len(result.Hints) != 3 || len(result.Warnings) != 2 {
		t.Fatal("wrong pad count or diagnostics")
	}
	output := mustParse(t, result.Contents.XML["program.xml"])
	pad := output.Child("List", "layers").Children[0]
	if offsetValue(t, pad, "wave", "transpose") != "-2" || len(pad.Child("List", "param-offsets").Children) != 1 {
		t.Fatal("shared transpose must be written once on the Layer")
	}
	zones := sourceZones(output)
	for i := range zones {
		if zones[i].Get("fixPitch") != "0" || gainValue(t, zones[i]) != gains[i] || !strings.HasSuffix(zones[i].Child("Attributes", "file").Get("url"), fmt.Sprintf("/csnr_on_%02d.flac", i+1)) {
			t.Fatal("sorting detached pitch/gain/sample association")
		}
		if !strings.Contains(result.Hints[i], fmt.Sprintf("csnr_on_%02d.flac", i+1)) {
			t.Fatal("hint order differs from sorted zones")
		}
	}
	if zones[0].Get("highVelo") != "45" || zones[1].Get("lowVelo") != "46" {
		t.Fatal("pitch interfered with overlap repair")
	}
}
