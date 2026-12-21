package converter

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func TestMultipleKeysAndNestedSamples(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	zones := sourceZones(program)
	for i, zone := range zones {
		key := "0"
		if i > 3 {
			key = "127"
		}
		for _, name := range []string{"rootNote", "lowKey", "highKey"} {
			zone.Set(name, key)
		}
	}
	file := zones[0].Child("Attributes", "file")
	file.Set("url", strings.Replace(file.Get("url"), "/csnr_on_01.flac", "/samples/Snare & soft.flac", 1))
	source["samples/Snare & soft.flac"] = source["csnr_on_01.flac"]
	delete(source, "csnr_on_01.flac")
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	pads := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children
	if len(pads) != 128 || result.Pads != 2 {
		t.Fatal("expected two populated pads")
	}
	for i, pad := range pads {
		key := (i + 36) % 128
		if pad.Child("Attributes", "attributes").Get("triggerKey1") != fmt.Sprint(key) {
			t.Fatal("wrong pad order")
		}
		list := pad.Child("List", "zones")
		if key != 0 && key != 127 {
			if list != nil {
				t.Fatal("stale sample assignments")
			}
			continue
		}
		count := 4
		if key == 127 {
			count = 5
		}
		if list == nil || len(list.Children) != count {
			t.Fatal("wrong zone count")
		}
	}
	for _, name := range []string{"nested", "nested.soundx"} {
		output := filepath.Join(t.TempDir(), name)
		if err := soundx.Write(source, result.Contents, output); err != nil {
			t.Fatal(err)
		}
		written, closeOutput, err := soundx.OpenSource(output)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(mustRead(t, written, "samples/Snare & soft.flac"), source["samples/Snare & soft.flac"].Data) {
			t.Fatal("sample bytes changed")
		}
		closeOutput()
	}
}

func TestTuneAndLoopPointsPreserved(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	zones := sourceZones(program)
	values := []string{"0.151199996471405029296875", "-0.151199996471405029296875", "1", "-2", "0", "-0.0", "1.25e-2", "+0.5", "0.000000000000000000000123"}
	for i, zone := range zones {
		zone.Set("tune", values[i])
		zone.Set("loopStart", fmt.Sprint(i*100))
		zone.Set("loopEnd", fmt.Sprint(i*100+50))
	}
	zones[0].Set("loopEnd", "0")
	zones[1].Set("loopStart", "0")
	zones[2].Set("loopStart", "000200")
	source["program.xml"].Data = mustEncode(t, program)
	original := append([]byte(nil), source["program.xml"].Data...)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 0 {
		t.Fatal(result.Warnings)
	}
	outZones := sourceZones(mustParse(t, result.Contents.XML["program.xml"]))
	if len(outZones) != len(zones) {
		t.Fatal("zone count changed")
	}
	for i, zone := range outZones {
		for _, name := range []string{"tune", "loopStart", "loopEnd", "startSample", "endSample", "lowVelo", "highVelo"} {
			if zone.Get(name) != zones[i].Get(name) {
				t.Fatalf("zone %d changed %s", i, name)
			}
		}
	}
	if !bytes.Equal(source["program.xml"].Data, original) || !bytes.Equal(result.Contents.XML["parameters.xml"], reference(t, "parameters.xml")) {
		t.Fatal("source/default parameters changed")
	}
}

func TestOverlappingVelocityConversion(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	zones := sourceZones(program)
	for _, zone := range zones[:2] {
		for _, attr := range []string{"rootNote", "lowKey", "highKey"} {
			zone.Set(attr, "40")
		}
	}
	zones[0].Set("highVelo", "50")
	zones[0].Set("tune", "0.151199996471405029296875")
	zones[0].Set("loopStart", "100")
	zones[0].Set("loopEnd", "200")
	zones[1].Set("lowVelo", "40")
	zones[1].Set("highVelo", "80")
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "corrected 1 overlapping velocity boundaries on MIDI key 40") {
		t.Fatal(result.Warnings)
	}
	pads := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children
	corrected := pads[4].Child("List", "zones").Children
	if corrected[0].Get("highVelo") != "45" || corrected[1].Get("lowVelo") != "46" {
		t.Fatal("wrong midpoint")
	}
	for i, zone := range corrected {
		for _, attr := range []string{"tune", "loopStart", "loopEnd", "startSample", "endSample"} {
			if zone.Get(attr) != zones[i].Get(attr) {
				t.Fatal("repair changed", attr)
			}
		}
		if !strings.HasSuffix(zone.Child("Attributes", "file").Get("url"), fmt.Sprintf("/csnr_on_%02d.flac", i+1)) {
			t.Fatal("sample assignment changed")
		}
	}
	for i, zone := range pads[0].Child("List", "zones").Children {
		for _, attr := range []string{"lowVelo", "highVelo"} {
			if zone.Get(attr) != zones[i+2].Get(attr) {
				t.Fatal("repair changed another key")
			}
		}
	}
}
