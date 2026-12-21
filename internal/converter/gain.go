package converter

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"soundx/internal/soundx"
)

// readGain retains the exact source text, including explicit zero. Other
// parameter offsets are not silently carried into an unverified target format.
func readGain(offsets *soundx.Element) (string, error) {
	if offsets == nil {
		return "", nil
	}
	if err := allowedAttrs(offsets, "x:id"); err != nil {
		return "", err
	}
	gain := ""
	seenGain := false
	for _, offset := range offsets.Children {
		if offset.XMLName.Local != "Attributes" || len(offset.Children) != 0 {
			return "", errors.New("param-offsets must contain only Attributes without nested elements")
		}
		if err := allowedAttrs(offset, "param.path param.name value"); err != nil {
			return "", err
		}
		if offset.Get("param.path") != "wave-amp" || offset.Get("param.name") != "dbOffset" {
			return "", fmt.Errorf("unsupported parameter offset %q/%q", offset.Get("param.path"), offset.Get("param.name"))
		}
		if seenGain {
			return "", errors.New("duplicate wave-amp/dbOffset parameter offset")
		}
		seenGain = true
		value, err := strconv.ParseFloat(offset.Get("value"), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return "", fmt.Errorf("invalid wave-amp/dbOffset value %q: expected finite dB number", offset.Get("value"))
		}
		gain = offset.Get("value")
	}
	return gain, nil
}

// commonGain identifies identical explicit values, not merely equal floats.
// Shared gains go on the Layer as in the Impact export; mixed gains remain on
// individual Zones with a warning because their playback is not yet verified.
func commonGain(zones []mappedZone) string {
	if len(zones) == 0 {
		return ""
	}
	gain := zones[0].gain
	for _, zone := range zones[1:] {
		if zone.gain != gain {
			return ""
		}
	}
	return gain
}

func gainOffsets(value string) *soundx.Element {
	offsets := soundx.NewElement("List", [2]string{"x:id", "param-offsets"})
	gain := soundx.NewElement("Attributes", [2]string{"param.path", "wave-amp"},
		[2]string{"param.name", "dbOffset"}, [2]string{"value", value})
	offsets.Children = []*soundx.Element{gain}
	return offsets
}
