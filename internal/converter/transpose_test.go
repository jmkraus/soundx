package converter

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func offsetValue(t *testing.T, node *soundx.Element, path, name string) string {
	t.Helper()
	value, count, lists := "", 0, 0
	for _, child := range node.Children {
		if child.XMLName.Local != "List" || child.Get("x:id") != "param-offsets" {
			continue
		}
		lists++
		for _, attr := range child.Children {
			if attr.Get("param.path") == path && attr.Get("param.name") == name {
				count++
				value = attr.Get("value")
			}
		}
	}
	if lists > 1 || count > 1 {
		t.Fatal("duplicate offset list or entry")
	}
	return value
}

func TestAddTransposePreservesOffsets(t *testing.T) {
	for _, input := range []string{
		`<Layer><Attributes x:id="attributes"/></Layer>`,
		`<Layer><List x:id="param-offsets"/><Attributes x:id="attributes"/></Layer>`,
		`<Layer><List x:id="param-offsets"><Attributes param.path="wave-amp" param.name="dbOffset" value="4.780000209808349609375"/><Attributes param.path="filter" param.name="cutoff" value="123.00"/></List><Attributes x:id="attributes"/></Layer>`,
	} {
		pad := mustParse(t, []byte(input))
		before := clone(t, pad)
		var existing []*soundx.Element
		list := pad.Child("List", "param-offsets")
		if list != nil {
			existing = append(existing, list.Children...)
		}
		addTranspose(pad, 0)
		equalXML(t, pad, before)
		addTranspose(pad, -24)
		if offsetValue(t, pad, "wave", "transpose") != "-24" {
			t.Fatal("missing transpose")
		}
		out := pad.Child("List", "param-offsets")
		if list != nil && out != list {
			t.Fatal("existing list was replaced")
		}
		if len(out.Children) != len(existing)+1 {
			t.Fatal("existing entries were lost")
		}
		for i, entry := range existing {
			if out.Children[i] != entry {
				t.Fatal("existing entry or order changed")
			}
			equalXML(t, out.Children[i], before.Child("List", "param-offsets").Children[i])
		}
		if pad.Children[0] != out || pad.Child("Attributes", "attributes") == nil {
			t.Fatal("incorrect Layer child structure")
		}
	}
	// Independent expectation from the user-provided Impact excerpt.
	pad := soundx.NewElement("Layer")
	pad.Children = append(pad.Children, gainOffsets("4.780000209808349609375"))
	addTranspose(pad, -24)
	want := mustParse(t, []byte(`<List x:id="param-offsets"><Attributes param.path="wave-amp" param.name="dbOffset" value="4.780000209808349609375"/><Attributes param.path="wave" param.name="transpose" value="-24"/></List>`))
	equalXML(t, pad.Child("List", "param-offsets"), want)
}

func TestAddTransposeKeepsCalculatedSign(t *testing.T) {
	for _, pitch := range []int{-28, 0, 28} {
		pad := soundx.NewElement("Layer")
		addTranspose(pad, pitch)
		want := ""
		if pitch != 0 {
			want = strconv.Itoa(pitch)
		}
		if got := offsetValue(t, pad, "wave", "transpose"); got != want {
			t.Fatalf("addTranspose(%d) wrote %q, want %q", pitch, got, want)
		}
	}
}

func TestRejectConflictingPadTranspose(t *testing.T) {
	for _, roots := range [][2]int{{38, 35}, {36, 38}, {38, 36}, {38, 39}} {
		for _, separateLayers := range []bool{false, true} {
			t.Run(fmt.Sprintf("roots%v_separateLayers%v", roots, separateLayers), func(t *testing.T) {
				source := fixture(t)
				program := mustParse(t, source["program.xml"].Data)
				layers := program.Child("List", "layers")
				list := layers.Children[0].Child("List", "zones")
				list.Children = list.Children[:2]
				for i, zone := range list.Children {
					zone.Set("rootNote", strconv.Itoa(roots[i]))
				}
				if separateLayers {
					second := clone(t, layers.Children[0])
					second.Child("List", "zones").Children = second.Child("List", "zones").Children[1:]
					list.Children = list.Children[:1]
					layers.Children = append(layers.Children, second)
				}
				source["program.xml"].Data = mustEncode(t, program)
				original := append([]byte(nil), source["program.xml"].Data...)
				result, err := Convert(source)
				if err == nil || result != nil {
					t.Fatal("conflicting pitches must fail without a partial result")
				}
				for _, detail := range []string{"MIDI key 36", "conflicting transpose offsets", "csnr_on_01.flac", "csnr_on_02.flac", fmt.Sprintf("%+d semitones", 36-roots[0]), fmt.Sprintf("%+d", 36-roots[1]), "one shared offset"} {
					if !strings.Contains(err.Error(), detail) {
						t.Fatalf("error missing %q: %v", detail, err)
					}
				}
				if !bytes.Equal(original, source["program.xml"].Data) {
					t.Fatal("source mutated during rejection")
				}
			})
		}
	}
}

func TestDifferentPadsCanTransposeIndependently(t *testing.T) {
	source := fixture(t)
	program := mustParse(t, source["program.xml"].Data)
	list := program.Child("List", "layers").Children[0].Child("List", "zones")
	list.Children = list.Children[:3]
	for i, zone := range list.Children {
		key := 36 + i
		zone.Set("rootNote", strconv.Itoa(key+[]int{2, -3, 0}[i]))
		zone.Set("lowKey", strconv.Itoa(key))
		zone.Set("highKey", strconv.Itoa(key))
		// Same sample on three pads with different pitch requirements.
		zone.Child("Attributes", "file").Set("url", list.Children[0].Child("Attributes", "file").Get("url"))
	}
	source["program.xml"].Data = mustEncode(t, program)
	result, err := Convert(source)
	if err != nil {
		t.Fatal(err)
	}
	if result.Pads != 3 || len(result.Hints) != 2 || len(result.Contents.Samples) != 1 {
		t.Fatal("incorrect counts")
	}
	pads := mustParse(t, result.Contents.XML["program.xml"]).Child("List", "layers").Children
	for i, want := range []string{"-2", "3", ""} {
		if offsetValue(t, pads[i], "wave", "transpose") != want {
			t.Fatal("transpose leaked between pads")
		}
		zone := pads[i].Child("List", "zones").Children[0]
		if zone.Get("fixPitch") != "0" || zone.Child("List", "param-offsets") != nil {
			t.Fatal("pitch must be Layer-only")
		}
		if want == "" && pads[i].Child("List", "param-offsets") != nil {
			t.Fatal("unpitched pad gained an unnecessary offset list")
		}
	}
}
