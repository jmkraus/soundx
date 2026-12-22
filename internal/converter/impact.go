package converter

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"soundx/internal/soundx"
)

func buildImpactProgram(source *soundx.Element, byKey map[int][]mappedZone, id string) (*soundx.Element, []string) {
	target := newImpactProgram()
	for _, name := range []string{"name", "category", "creator", "description", "keywords"} {
		target.Set(name, source.Get(name))
	}
	var warnings []string
	for i, pad := range target.Child("List", "layers").Children {
		key := (i + 36) % 128
		zones := byKey[key]
		if len(zones) == 0 {
			continue
		}
		pad.Set("title", strings.TrimSuffix(path.Base(zones[0].file), path.Ext(zones[0].file)))
		pad.Child("Attributes", "attributes").Set("color", populatedColor)
		sharedGain := commonGain(zones)
		if sharedGain != "" {
			pad.Children = append([]*soundx.Element{gainOffsets(sharedGain)}, pad.Children...)
		} else {
			for _, zone := range zones {
				if zone.gain != "" {
					warnings = append(warnings, fmt.Sprintf("MIDI key %d has different or partially specified zone gains; exact wave-amp/dbOffset values are retained on zones, but this placement still needs playback verification in Impact", key))
					break
				}
			}
		}
		outZones := soundx.NewElement("List", [2]string{"x:id", "zones"})
		for _, mapped := range zones {
			z := soundx.NewElement("Zone")
			for _, a := range [][2]string{
				{"rootNote", "0"}, {"tune", mapped.source.Get("tune")}, {"fixPitch", strconv.Itoa(mapped.pitch)},
				{"startSample", mapped.source.Get("startSample")}, {"endSample", mapped.source.Get("endSample")},
				{"loopStart", mapped.source.Get("loopStart")}, {"loopEnd", mapped.source.Get("loopEnd")},
				{"lowKey", strconv.Itoa(key)}, {"highKey", "-1"},
				{"lowVelo", strconv.Itoa(mapped.low)}, {"highVelo", strconv.Itoa(mapped.high)},
				{"offMode", "1"}, {"singleKeyMode", "1"},
			} {
				z.Set(a[0], a[1])
			}
			file := soundx.NewElement("Attributes", [2]string{"x:id", "file"},
				[2]string{"type", "1"}, [2]string{"url", "package://" + id + "/" + mapped.file})
			z.Children = []*soundx.Element{file}
			if sharedGain == "" && mapped.gain != "" {
				z.Children = append(z.Children, gainOffsets(mapped.gain))
			}
			outZones.Children = append(outZones.Children, z)
		}
		pad.Children = append(pad.Children, outZones)
	}
	return target, warnings
}
