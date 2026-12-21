package converter

import (
	"strconv"

	"soundx/internal/soundx"
)

// These are application-owned defaults extracted from the original Studio One
// exports. They are not a complete specification of Impact's proprietary format.
// Keep changes deliberate: golden tests cover pad order, choke groups, metadata,
// and the exact parameter bytes. No example files are read or embedded.
const (
	sampleOneClassID = "{C37BC9D1-6BD1-46A7-A60C-B13438666448}"
	impactClassID    = "{3713E26C-2FCA-4024-9F25-17E9D2BE2B9B}"
	populatedColor   = "-4894401"
)

// Preserve the original UTF-8 BOM, whitespace and trailing newline byte for byte.
const defaultParameters = "\xef\xbb\xbf" + `<?xml version="1.0" encoding="UTF-8"?>
<parameters voiceLimit="32">
	<Attributes x:id="midi-cc" bendRange="2"/>
	<Attributes x:id="pitchAdsr" attack="0" hold="0" decay="20" sustain="1" release="0" operation_mode="1"/>
	<Attributes x:id="filterAdsr" attack="0" hold="0" decay="20" sustain="1" release="0" operation_mode="1"/>
	<Attributes x:id="adsrMain" attack="0" hold="0" decay="20" sustain="1" release="0" operation_mode="1"/>
	<Attributes x:id="wave" transpose="0" tune="0"/>
	<Attributes x:id="filter" active="0" type="0" clip="0" drive="0" cutoff="20000" resonance="0" keyscaling="0"
	            velo_to_cutoff="0" compress="0"/>
	<Attributes x:id="voiceAmp" velo_amount="1" velo_curve="0"/>
	<Attributes x:id="modulation" pitchVeloAmount="0" pitchAdsrAmount="0" filterAdsrAmount="0"/>
	<Attributes x:id="gui" skincolor="2"/>
</parameters>
`

func newImpactProgram() *soundx.Element {
	program := soundx.NewElement("program", [2]string{"name", "Ohne Titel"},
		[2]string{"preset", ""}, [2]string{"generator", "Studio One"},
		[2]string{"category", ""}, [2]string{"creator", ""},
		[2]string{"description", ""}, [2]string{"keywords", ""}, [2]string{"activeKeySwitch", "-1"})
	layers := soundx.NewElement("List", [2]string{"x:id", "layers"})
	for i := 0; i < 128; i++ {
		layers.Children = append(layers.Children, newImpactPad((i+36)%128))
	}
	program.Children = []*soundx.Element{layers}
	return program
}

func newImpactPad(key int) *soundx.Element {
	pad := soundx.NewElement("Layer", [2]string{"name", ""},
		[2]string{"variation", "2"}, [2]string{"enabled", "1"})
	// Preserve the fixture's intentional/as-yet-unexplained per-pad difference.
	chokeGroup := "0"
	if key >= 36 && key <= 40 {
		chokeGroup = "-1"
	}
	attributes := soundx.NewElement("Attributes",
		[2]string{"x:id", "attributes"}, [2]string{"solo", "0"}, [2]string{"color", "0"},
		[2]string{"triggerKey1", strconv.Itoa(key)}, [2]string{"triggerKey2", "-1"},
		[2]string{"output", "0"}, [2]string{"playMode", "0"}, [2]string{"toggle", "0"},
		[2]string{"chokeGroup", chokeGroup}, [2]string{"layerMode", "0"},
		[2]string{"rasterMode", "0"}, [2]string{"followSongTempo", "0"})
	pad.Children = []*soundx.Element{attributes}
	return pad
}

func newImpactMetadata(id string) *soundx.Element {
	meta := soundx.NewElement("MetaInformation")
	for _, attr := range [][2]string{
		{"Package:ID", id}, {"Document:MimeType", "audio/x-presonus-samplerdata"},
		{"Class:ID", impactClassID}, {"Class:Name", "Impact"}, {"Class:Category", "AudioSynth"},
		{"Class:Vendor", "PreSonus"}, {"Document:Generator", "Studio One"},
		{"Document:Creator", ""}, {"Document:Title", "Ohne Titel"},
		{"Document:Description", ""}, {"Class:SubCategory", ""},
	} {
		meta.Children = append(meta.Children, soundx.NewElement("Attribute",
			[2]string{"id", attr[0]}, [2]string{"value", attr[1]}))
	}
	return meta
}
