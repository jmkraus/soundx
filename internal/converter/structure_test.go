package converter

import (
	"io/fs"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func TestProgramStructureValidation(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		modify        func(*soundx.Element)
	}{
		{"root", "expected program", func(p *soundx.Element) { p.XMLName.Local = "other" }},
		{"program attribute", "unsupported program attribute", func(p *soundx.Element) { p.Set("unknown", "1") }},
		{"missing layers", "single layers list", func(p *soundx.Element) { p.Children = nil }},
		{"extra program child", "single layers list", func(p *soundx.Element) { p.Children = append(p.Children, soundx.NewElement("Extra")) }},
		{"layers attribute", "unsupported List attribute", func(p *soundx.Element) { p.Children[0].Set("unknown", "1") }},
		{"layer tag", "unexpected layers element", func(p *soundx.Element) { p.Children[0].Children[0].XMLName.Local = "Other" }},
		{"layer attribute", "unsupported Layer attribute", func(p *soundx.Element) { p.Children[0].Children[0].Set("unknown", "1") }},
		{"missing zones", "only a zones list", func(p *soundx.Element) { p.Children[0].Children[0].Children = nil }},
		{"zones attribute", "unsupported List attribute", func(p *soundx.Element) { p.Children[0].Children[0].Children[0].Set("unknown", "1") }},
		{"no zones", "no sample zones", func(p *soundx.Element) { p.Children[0].Children[0].Children[0].Children = nil }},
		{"zone tag", "unexpected zone element", func(p *soundx.Element) { sourceZones(p)[0].XMLName.Local = "Other" }},
		{"missing file", "expected exactly one type=1", func(p *soundx.Element) { sourceZones(p)[0].Children = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := fixture(t)
			program := mustParse(t, source["program.xml"].Data)
			tc.modify(program)
			source["program.xml"].Data = mustEncode(t, program)
			if _, err := Convert(source); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("expected %q, got %v", tc.message, err)
			}
		})
	}
	for _, missing := range []string{"metainfo.xml", "program.xml"} {
		source := fixture(t)
		delete(source, missing)
		if _, err := Convert(source); err == nil {
			t.Fatal("accepted missing", missing)
		}
	}
	source := fixture(t)
	source["csnr_on_01.flac"].Mode = fs.ModeDir | 0o755
	if _, err := Convert(source); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatal("accepted directory as sample", err)
	}
}

func TestDanceStyleGainsAcrossLayers(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	layers := program.Child("List", "layers")
	zones := sourceZones(program)
	// The two key-36 and three key-38 gains reported for DANCE1. Synthetic
	// samples and ranges make the regression independent of that package.
	values := []string{"-2.9500000476837158203125", "-4.159999847412109375", "-4.05000019073486328125", "-4.05000019073486328125", "0.189999997615814208984375"}
	for i, value := range values {
		zone := zones[i]
		zone.Children = append(zone.Children, gainOffsets(value))
		if i >= 2 {
			for _, attr := range []string{"rootNote", "lowKey", "highKey"} {
				zone.Set(attr, "38")
			}
		}
	}
	// Split a single pad's zones between source layers; pad grouping must
	// retain both values instead of treating layers as separate Impact pads.
	layers.Children[0].Child("List", "zones").Children = zones[:1]
	second := soundx.NewElement("Layer", [2]string{"name", "Second"})
	list := soundx.NewElement("List", [2]string{"x:id", "zones"})
	list.Children = zones[1:5]
	second.Children = []*soundx.Element{list}
	layers.Children = append(layers.Children, second)
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if result.Zones != 5 || result.Pads != 2 || len(result.Warnings) != 2 {
		t.Fatal("unexpected counts or warnings")
	}
	pads := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children
	index := 0
	for _, padIndex := range []int{0, 2} {
		pad := pads[padIndex]
		if gainValue(t, pad) != "" {
			t.Fatal("mixed gains hoisted onto pad")
		}
		for _, zone := range pad.Child("List", "zones").Children {
			if gainValue(t, zone) != values[index] {
				t.Fatal("exact gain lost", index)
			}
			wantFile := zones[index].Child("Attributes", "file").Get("url")
			wantFile = strings.Replace(wantFile, "5FA7636B36D3A84C87F9CA080B6CACDB", result.ID, 1)
			if zone.Child("Attributes", "file").Get("url") != wantFile {
				t.Fatal("gain/sample association changed")
			}
			index++
		}
	}
	if index != len(values) {
		t.Fatal("lost zones")
	}
}
