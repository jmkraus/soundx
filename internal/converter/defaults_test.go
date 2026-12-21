package converter

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func TestConversionMatchesImpactReference(t *testing.T) {
	source := fixture(t)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if result.Zones != 9 || result.Pads != 1 || len(result.Contents.Samples) != 9 || len(result.Warnings) != 0 {
		t.Fatalf("unexpected conversion counts: %+v", result)
	}
	if id, err := hex.DecodeString(result.ID); err != nil || len(id) != 16 || result.ID != strings.ToUpper(result.ID) {
		t.Fatalf("invalid generated ID %q", result.ID)
	}
	if !bytes.Equal(result.Contents.XML["parameters.xml"], reference(t, "parameters.xml")) {
		t.Fatal("Impact parameters changed")
	}
	input := mustParse(t, source["program.xml"].Data)
	want := mustParse(t, reference(t, "impact-reference.xml"))
	for _, name := range []string{"name", "category", "creator", "description", "keywords"} {
		want.Set(name, input.Get(name))
	}
	layers := want.Child("List", "layers")
	populated, unchoked, other := layers.Children[0], layers.Children[1], layers.Children[2]
	for i, zone := range populated.Child("List", "zones").Children {
		zone.Set("lowVelo", sourceZones(input)[i].Get("lowVelo"))
		zone.Set("highVelo", sourceZones(input)[i].Get("highVelo"))
		file := zone.Child("Attributes", "file")
		file.Set("url", strings.Replace(file.Get("url"), "AAEDDD53D280E44DADF4978064CDC4AC", result.ID, 1))
	}
	layers.Children = []*soundx.Element{populated}
	// Expand golden empty-pad examples independently of production constructors.
	for key := 37; len(layers.Children) < 128; key = (key + 1) % 128 {
		ref := other
		if key >= 36 && key <= 40 {
			ref = unchoked
		}
		pad := clone(t, ref)
		pad.Child("Attributes", "attributes").Set("triggerKey1", fmt.Sprint(key))
		layers.Children = append(layers.Children, pad)
	}
	equalXML(t, mustParse(t, result.Contents.XML["program.xml"]), want)
	wantMeta := mustParse(t, reference(t, "impact-metainfo.xml"))
	metaAttribute(wantMeta, "Package:ID").Set("value", result.ID)
	sourceMeta := mustParse(t, source["metainfo.xml"].Data)
	for _, name := range []string{"Document:Title", "Document:Creator", "Document:Description"} {
		metaAttribute(wantMeta, name).Set("value", metaValue(sourceMeta, name))
	}
	equalXML(t, mustParse(t, result.Contents.XML["metainfo.xml"]), wantMeta)
	if result.ID == metaValue(sourceMeta, "Package:ID") || result.ID == "AAEDDD53D280E44DADF4978064CDC4AC" {
		t.Fatal("reused a fixture package ID")
	}
	if !bytes.Contains(result.Contents.XML["program.xml"], []byte(`x:id="layers"`)) || bytes.Contains(result.Contents.XML["program.xml"], []byte("xmlns")) {
		t.Fatal("Studio One x:id spelling changed")
	}
	second, err := Convert(source)
	if err != nil || second.ID == result.ID {
		t.Fatal("second conversion needs fresh identity", err)
	}
	// Constructors must not share mutable trees across conversions.
	first := newImpactProgram()
	first.Child("List", "layers").Children[0].Set("title", "mutated")
	if newImpactProgram().Child("List", "layers").Children[0].Get("title") != "" {
		t.Fatal("defaults share mutable state")
	}
}

func TestMetadataDefaultsAndEmptyPads(t *testing.T) {
	want := mustParse(t, reference(t, "impact-metainfo.xml"))
	equalXML(t, newImpactMetadata("AAEDDD53D280E44DADF4978064CDC4AC"), want)
	program := newImpactProgram()
	pads := program.Child("List", "layers").Children
	if len(pads) != 128 {
		t.Fatal("expected 128 pads")
	}
	refs := mustParse(t, reference(t, "impact-reference.xml")).Child("List", "layers").Children
	for i, pad := range pads {
		key := (i + 36) % 128
		ref := refs[2]
		if key >= 36 && key <= 40 {
			ref = refs[1]
		}
		expected := clone(t, ref)
		expected.Child("Attributes", "attributes").Set("triggerKey1", fmt.Sprint(key))
		equalXML(t, pad, expected)
	}
}
