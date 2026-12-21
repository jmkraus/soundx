package converter

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"soundx/internal/soundx"
)

func TestSharedGainPolicy(t *testing.T) {
	for _, value := range []string{"-2.9500000476837158203125", "-3.3", "2.5", "0", "-0.0"} {
		t.Run(value, func(t *testing.T) {
			source := fixture(t)
			offsets := `<List x:id="param-offsets"><Attributes param.path="wave-amp" param.name="dbOffset" value="` + value + `"/></List>`
			replaceXML(t, source, "program.xml", "</Zone>", offsets+"</Zone>")
			original := append([]byte(nil), source["program.xml"].Data...)
			result, err := Convert(source)
			if err != nil || len(result.Warnings) != 0 {
				t.Fatal("shared gain conversion failed", err)
			}
			output := mustParse(t, result.Contents.XML["program.xml"])
			pads := output.Child("List", "layers").Children
			if gainValue(t, pads[0]) != value {
				t.Fatal("lost exact shared gain")
			}
			for _, zone := range pads[0].Child("List", "zones").Children {
				if gainValue(t, zone) != "" {
					t.Fatal("double gain")
				}
			}
			for _, pad := range pads[1:] {
				if gainValue(t, pad) != "" {
					t.Fatal("gain leaked to another pad")
				}
			}
			if !bytes.Equal(original, source["program.xml"].Data) {
				t.Fatal("source mutated")
			}
			replaceXML(t, source, "program.xml", offsets, "")
			baseline, err := Convert(source)
			if err != nil {
				t.Fatal(err)
			}
			pads[0].Children = pads[0].Children[1:]
			program := bytes.ReplaceAll(mustEncode(t, output), []byte(result.ID), []byte(baseline.ID))
			if !bytes.Equal(program, baseline.Contents.XML["program.xml"]) || !bytes.Equal(result.Contents.XML["parameters.xml"], baseline.Contents.XML["parameters.xml"]) {
				t.Fatal("gain migration changed unrelated settings")
			}
		})
	}
	if commonGain(nil) != "" {
		t.Fatal("empty pad has gain")
	}
	want := mustParse(t, reference(t, "impact-gain.xml")).Child("List", "param-offsets")
	equalXML(t, gainOffsets("-7.909806728363037109375"), want)
}

func TestMixedZoneGainsPreserved(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	list := program.Child("List", "layers").Children[0].Child("List", "zones")
	// Includes the distinct DANCE1 note-36 gains and explicit/missing zero cases.
	values := []string{"-2.9500000476837158203125", "-4.159999847412109375", "", "0", "-0.0", "0.189999997615814208984375", "", "-3.3", "1e-2"}
	for i, zone := range list.Children {
		if values[i] != "" {
			zone.Children = append(zone.Children, gainOffsets(values[i]))
		}
	}
	list.Children[1].Child("Attributes", "file").Set("url", list.Children[0].Child("Attributes", "file").Get("url"))
	list.Children[0].Set("highVelo", "19")
	for i, j := 0, len(list.Children)-1; i < j; i, j = i+1, j-1 {
		list.Children[i], list.Children[j] = list.Children[j], list.Children[i]
	}
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Contents.Samples) != 8 || len(result.Warnings) != 2 || !strings.Contains(result.Warnings[1], "retained on zones") {
		t.Fatal("wrong warnings or sample deduplication")
	}
	pad := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children[0]
	if gainValue(t, pad) != "" {
		t.Fatal("different gains averaged onto pad")
	}
	zones := pad.Child("List", "zones").Children
	for i, zone := range zones {
		if gainValue(t, zone) != values[i] {
			t.Fatal("lost exact gain on zone", i)
		}
	}
	if zones[0].Get("highVelo") != "17" || zones[1].Get("lowVelo") != "18" {
		t.Fatal("gain interfered with velocity repair")
	}
	if zones[0].Child("Attributes", "file").Get("url") != zones[1].Child("Attributes", "file").Get("url") {
		t.Fatal("shared sample reference changed")
	}
}

func TestTimpaniStyleMultiPadGains(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	list := program.Child("List", "layers").Children[0].Child("List", "zones")
	prototype := list.Children[0]
	list.Children = nil
	// Original TIMPANI zone counts for keys 41..53, using synthetic sample data.
	counts := []int{13, 6, 13, 10, 11, 12, 16, 10, 13, 11, 11, 14, 11}
	for i, count := range counts {
		key := i + 41
		for j := 0; j < count; j++ {
			zone := clone(t, prototype)
			for _, attr := range []string{"rootNote", "lowKey", "highKey"} {
				zone.Set(attr, fmt.Sprint(key))
			}
			maxVelocity := 127
			if key == 42 || key == 44 || key == 48 || key == 52 {
				maxVelocity = 126
			}
			zone.Set("lowVelo", fmt.Sprint(1+j*maxVelocity/count))
			zone.Set("highVelo", fmt.Sprint((j+1)*maxVelocity/count))
			name := fmt.Sprintf("key%d_%d.flac", key, j)
			zone.Child("Attributes", "file").Set("url", "package://5FA7636B36D3A84C87F9CA080B6CACDB/"+name)
			zone.Children = append(zone.Children, gainOffsets("-3.2999999523162841796875"))
			list.Children = append(list.Children, zone)
			source[name] = &fstest.MapFile{Data: []byte(name)}
		}
	}
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if result.Zones != 151 || result.Pads != 13 || len(result.Contents.Samples) != 151 || len(result.Warnings) != 0 {
		t.Fatal("unexpected multi-pad conversion counts")
	}
	byURL := make(map[string]*soundx.Element)
	for _, zone := range list.Children {
		byURL[strings.Replace(zone.Child("Attributes", "file").Get("url"), "5FA7636B36D3A84C87F9CA080B6CACDB", result.ID, 1)] = zone
	}
	output := mustParse(t, result.Contents.XML["program.xml"])
	for _, pad := range output.Child("List", "layers").Children {
		zones := pad.Child("List", "zones")
		if zones == nil {
			continue
		}
		if gainValue(t, pad) != "-3.2999999523162841796875" {
			t.Fatal("shared gain lost")
		}
		for _, zone := range zones.Children {
			if gainValue(t, zone) != "" {
				t.Fatal("double gain")
			}
			input := byURL[zone.Child("Attributes", "file").Get("url")]
			if input == nil {
				t.Fatal("lost sample")
			}
			for _, attr := range []string{"lowKey", "lowVelo", "highVelo", "startSample", "endSample"} {
				if input.Get(attr) != zone.Get(attr) {
					t.Fatal("changed", attr)
				}
			}
		}
	}
}
