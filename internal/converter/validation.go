package converter

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strconv"
	"strings"

	"soundx/internal/soundx"
)

func allowedAttrs(e *soundx.Element, names string) error {
	allowed := strings.Fields(names)
	for _, a := range e.Attrs {
		found := false
		for _, name := range allowed {
			found = found || name == a.Name.Local
		}
		if !found {
			return fmt.Errorf("unsupported %s attribute %q", e.XMLName.Local, a.Name.Local)
		}
	}
	return nil
}

func integer(e *soundx.Element, name string, min, max int) (int, error) {
	v, err := strconv.Atoi(e.Get(name))
	if err != nil || v < min || v > max {
		return 0, fmt.Errorf("%s.%s must be an integer in %d..%d, got %q", e.XMLName.Local, name, min, max, e.Get(name))
	}
	return v, nil
}

func samplePath(rawURL, packageID string) (string, error) {
	prefix := "package://" + packageID + "/"
	if !strings.HasPrefix(rawURL, prefix) {
		return "", fmt.Errorf("sample URL must reference source Package:ID: %q", rawURL)
	}
	name := strings.TrimPrefix(rawURL, prefix)
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:%?#") {
		return "", fmt.Errorf("unsupported or unsafe sample path %q", name)
	}
	if name == "program.xml" || name == "parameters.xml" || name == "metainfo.xml" {
		return "", fmt.Errorf("sample path conflicts with package XML: %q", name)
	}
	return name, nil
}

func validateZone(source fs.FS, z *soundx.Element, packageID string) (int, mappedZone, error) {
	var result mappedZone
	if z.XMLName.Local != "Zone" {
		return 0, result, fmt.Errorf("unexpected zone element %q", z.XMLName.Local)
	}
	if err := allowedAttrs(z, "rootNote tune startSample endSample loopStart loopEnd lowKey highKey lowVelo highVelo"); err != nil {
		return 0, result, err
	}
	values := make(map[string]int)
	for _, name := range []string{"rootNote", "lowKey", "highKey", "lowVelo", "highVelo"} {
		v, err := integer(z, name, 0, 127)
		if err != nil {
			return 0, result, err
		}
		values[name] = v
	}
	if values["lowKey"] > values["highKey"] {
		return 0, result, errors.New("reversed key range: lowKey must not exceed highKey")
	}
	// MIDI keys are non-negative integers, so +1 implements ceiling exactly.
	key := (values["lowKey"] + values["highKey"] + 1) / 2
	if values["lowVelo"] > values["highVelo"] {
		return 0, result, errors.New("reversed velocity range")
	}
	tune, err := strconv.ParseFloat(z.Get("tune"), 64)
	if err != nil || math.IsNaN(tune) || math.IsInf(tune, 0) {
		return 0, result, fmt.Errorf("Zone.tune must be a finite number, got %q", z.Get("tune"))
	}
	for _, name := range []string{"loopStart", "loopEnd"} {
		point, err := strconv.ParseInt(z.Get(name), 10, 64)
		if err != nil || point < 0 {
			return 0, result, fmt.Errorf("Zone.%s must be a non-negative integer sample position, got %q", name, z.Get(name))
		}
	}
	start, err := strconv.ParseInt(z.Get("startSample"), 10, 64)
	if err != nil || start < 0 {
		return 0, result, errors.New("invalid startSample")
	}
	end, err := strconv.ParseInt(z.Get("endSample"), 10, 64)
	if err != nil || end <= start {
		return 0, result, errors.New("endSample must be greater than startSample")
	}
	file, gain, err := validateZoneChildren(z)
	if err != nil {
		return 0, result, err
	}
	name, err := samplePath(file.Get("url"), packageID)
	if err != nil {
		return 0, result, err
	}
	info, err := fs.Stat(source, name)
	if err != nil {
		return 0, result, fmt.Errorf("sample %q: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return 0, result, fmt.Errorf("sample %q is not a regular file", name)
	}
	return key, mappedZone{source: z, file: name, low: values["lowVelo"], high: values["highVelo"], pitch: key - values["rootNote"], gain: gain, keyRange: values["lowKey"] != values["highKey"]}, nil
}

func validateZoneChildren(z *soundx.Element) (*soundx.Element, string, error) {
	var file, offsets *soundx.Element
	for _, child := range z.Children {
		switch {
		case child.XMLName.Local == "Attributes" && child.Get("x:id") == "file":
			if file != nil {
				return nil, "", errors.New("duplicate file reference; expected exactly one type=1 file reference")
			}
			file = child
		case child.XMLName.Local == "List" && child.Get("x:id") == "param-offsets":
			if offsets != nil {
				return nil, "", errors.New("duplicate param-offsets list")
			}
			offsets = child
		default:
			return nil, "", fmt.Errorf("unsupported Zone child %s with x:id=%q", child.XMLName.Local, child.Get("x:id"))
		}
	}
	if file == nil || file.Get("type") != "1" || len(file.Children) != 0 {
		return nil, "", errors.New("expected exactly one type=1 file reference without nested elements")
	}
	if err := allowedAttrs(file, "x:id type url"); err != nil {
		return nil, "", err
	}
	gain, err := readGain(offsets)
	return file, gain, err
}
