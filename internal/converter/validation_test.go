package converter

import (
	"strings"
	"testing"
)

func TestUnsupportedMappings(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement, message string }{
		{"reversed key range", `highKey="36"`, `highKey="35"`, "reversed key range"},
		{"missing low key", `lowKey="36"`, "", "Zone.lowKey must be an integer"},
		{"missing high key", `highKey="36"`, "", "Zone.highKey must be an integer"},
		{"invalid high key", `highKey="36"`, `highKey="bad"`, "Zone.highKey must be an integer"},
		{"negative low key", `lowKey="36"`, `lowKey="-1"`, "0..127"},
		{"high key overflow", `highKey="36"`, `highKey="128"`, "0..127"},
		{"missing root", `rootNote="36"`, "", "Zone.rootNote must be an integer"},
		{"invalid root", `rootNote="36"`, `rootNote="invalid"`, "Zone.rootNote must be an integer"},
		{"negative root", `rootNote="36"`, `rootNote="-1"`, "0..127"},
		{"root overflow", `rootNote="36"`, `rootNote="128"`, "0..127"},
		{"invalid tune", `tune="0"`, `tune="invalid"`, "Zone.tune must be a finite number"},
		{"missing tune", `tune="0"`, "", "Zone.tune must be a finite number"},
		{"NaN tune", `tune="0"`, `tune="NaN"`, "Zone.tune must be a finite number"},
		{"infinite tune", `tune="0"`, `tune="+Inf"`, "Zone.tune must be a finite number"},
		{"negative infinite tune", `tune="0"`, `tune="-Inf"`, "Zone.tune must be a finite number"},
		{"overflow tune", `tune="0"`, `tune="1e999"`, "Zone.tune must be a finite number"},
		{"invalid loop start", `loopStart="0"`, `loopStart="invalid"`, "Zone.loopStart must be a non-negative integer"},
		{"invalid loop end", `loopEnd="0"`, `loopEnd="invalid"`, "Zone.loopEnd must be a non-negative integer"},
		{"negative loop start", `loopStart="0"`, `loopStart="-1"`, "Zone.loopStart must be a non-negative integer"},
		{"negative loop end", `loopEnd="0"`, `loopEnd="-1"`, "Zone.loopEnd must be a non-negative integer"},
		{"missing loop start", `loopStart="0"`, "", "Zone.loopStart must be a non-negative integer"},
		{"missing loop end", `loopEnd="0"`, "", "Zone.loopEnd must be a non-negative integer"},
		{"fractional loop", `loopStart="0"`, `loopStart="0.5"`, "Zone.loopStart must be a non-negative integer"},
		{"overflow loop", `loopEnd="0"`, `loopEnd="9223372036854775808"`, "Zone.loopEnd must be a non-negative integer"},
		{"bad key", `lowKey="36"`, `lowKey="128"`, "0..127"},
		{"bad velocity", `lowVelo="1"`, `lowVelo="-1"`, "0..127"},
		{"reversed", `lowVelo="1"`, `lowVelo="20"`, "reversed"},
		{"nested velocities", `highVelo="14"`, `highVelo="127"`, "nested ranges"},
		{"keyswitch", `activeKeySwitch="-1"`, `activeKeySwitch="1"`, "key switches"},
		{"start", `startSample="0"`, `startSample="-1"`, "startSample"},
		{"end", `endSample="44122"`, `endSample="0"`, "endSample"},
		{"unknown", `tune="0"`, `tune="0" reverse="1"`, "unsupported Zone attribute"},
		{"duplicate attribute", `tune="0"`, `tune="0" tune="1"`, "duplicate attribute"},
		{"missing sample", "csnr_on_01.flac", "missing.flac", "sample"},
		{"traversal", "csnr_on_01.flac", "../outside.flac", "unsafe sample path"},
		{"absolute", "csnr_on_01.flac", "/outside.flac", "unsafe sample path"},
		{"encoded", "csnr_on_01.flac", "%2e%2e/outside.flac", "unsafe sample path"},
		{"collision", "csnr_on_01.flac", "program.xml", "conflicts"},
		{"external", "package://", "file://", "source Package:ID"},
		{"wrong ID", "5FA7636B36D3A84C87F9CA080B6CACDB/", "00000000000000000000000000000000/", "source Package:ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := fixture(t)
			replaceXML(t, source, "program.xml", tc.old, tc.replacement)
			if _, err := Convert(source); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("expected %q, got %v", tc.message, err)
			}
		})
	}
	source := fixture(t)
	replaceXML(t, source, "metainfo.xml", "5FA7636B36D3A84C87F9CA080B6CACDB", "invalid")
	if _, err := Convert(source); err == nil {
		t.Fatal("accepted invalid ID")
	}
	source["metainfo.xml"].Data = reference(t, "impact-metainfo.xml")
	if _, err := Convert(source); err == nil {
		t.Fatal("accepted Impact as SampleOne")
	}
}

func TestZoneChildrenValidation(t *testing.T) {
	const file = `<Attributes x:id="file" type="1" url="package://id/sample.flac"/>`
	const gain = `<Attributes param.path="wave-amp" param.name="dbOffset" value="-3.2999999523162841796875"/>`
	const offsets = `<List x:id="param-offsets">` + gain + `</List>`
	for _, tc := range []struct{ name, children, wantGain, wantError string }{
		{"file only", file, "", ""},
		{"gain after file", file + offsets, "-3.2999999523162841796875", ""},
		{"gain before file", offsets + file, "-3.2999999523162841796875", ""},
		{"empty offsets", file + `<List x:id="param-offsets"/>`, "", ""},
		{"zero gain", file + strings.Replace(offsets, "-3.2999999523162841796875", "0", 1), "0", ""},
		{"missing file", offsets, "", "expected exactly one type=1"},
		{"duplicate file", file + file + offsets, "", "duplicate file reference"},
		{"wrong type", strings.Replace(file, `type="1"`, `type="2"`, 1), "", "expected exactly one type=1"},
		{"nested file", strings.Replace(file, "/>", "><List/></Attributes>", 1), "", "without nested elements"},
		{"file attribute", strings.Replace(file, `type="1"`, `type="1" extra="1"`, 1), "", "unsupported Attributes attribute"},
		{"duplicate list", file + offsets + offsets, "", "duplicate param-offsets"},
		{"unknown child", file + `<List x:id="unknown"/>`, "", "unsupported Zone child"},
		{"unknown path", file + strings.Replace(offsets, "wave-amp", "filter", 1), "", "unsupported parameter offset"},
		{"unknown parameter", file + strings.Replace(offsets, "dbOffset", "pan", 1), "", "unsupported parameter offset"},
		{"missing value", file + strings.Replace(offsets, `value="-3.2999999523162841796875"`, "", 1), "", "expected finite dB number"},
		{"bad value", file + strings.Replace(offsets, "-3.2999999523162841796875", "bad", 1), "", "expected finite dB number"},
		{"NaN", file + strings.Replace(offsets, "-3.2999999523162841796875", "NaN", 1), "", "expected finite dB number"},
		{"infinity", file + strings.Replace(offsets, "-3.2999999523162841796875", "+Inf", 1), "", "expected finite dB number"},
		{"overflow", file + strings.Replace(offsets, "-3.2999999523162841796875", "1e999", 1), "", "expected finite dB number"},
		{"duplicate gain", file + `<List x:id="param-offsets">` + gain + gain + `</List>`, "", "duplicate wave-amp/dbOffset"},
		{"list attribute", file + strings.Replace(offsets, `x:id="param-offsets"`, `x:id="param-offsets" extra="1"`, 1), "", "unsupported List attribute"},
		{"offset attribute", file + strings.Replace(offsets, `param.name="dbOffset"`, `param.name="dbOffset" extra="1"`, 1), "", "unsupported Attributes attribute"},
		{"nested offset", file + strings.Replace(offsets, "/>", "><List/></Attributes>", 1), "", "without nested elements"},
		{"unknown offset element", file + `<List x:id="param-offsets"><Unknown/></List>`, "", "only Attributes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zone := mustParse(t, []byte("<Zone>"+tc.children+"</Zone>"))
			gotFile, gotGain, err := validateZoneChildren(zone)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("expected %q, got %v", tc.wantError, err)
				}
				return
			}
			if err != nil || gotGain != tc.wantGain || gotFile == nil || gotFile.Get("type") != "1" {
				t.Fatalf("unexpected file/gain validation: %v, %q, %v", gotFile, gotGain, err)
			}
		})
	}
}
