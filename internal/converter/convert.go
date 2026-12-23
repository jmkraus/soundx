// Package converter translates SampleOne documents into Impact documents.
// It accepts an fs.FS and returns generated documents without writing output.
package converter

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"

	"soundx/internal/soundx"
)

type mappedZone struct {
	source   *soundx.Element
	file     string
	low      int
	high     int
	pitch    int    // Semitones: the single trigger key minus source rootNote.
	gain     string // Exact source value; empty means no explicit offset.
	keyRange bool   // Source key range was collapsed to its ceiling midpoint.
}

// Result contains the package contents and a summary for callers such as the CLI.
type Result struct {
	Contents soundx.Contents
	ID       string
	Zones    int
	Pads     int
	Warnings []string
	Hints    []string
}

// Convert collapses key ranges to ceiling-midpoint triggers, preserves zone
// tuning, loop points and gain metadata, and repairs velocity overlaps.
// Unsupported semantics fail rather than silently changing the sound.
// Source files are never modified.
func Convert(source fs.FS) (*Result, error) {
	meta, err := soundx.ReadXML(source, "metainfo.xml")
	if err != nil {
		return nil, err
	}
	if meta.XMLName.Local != "MetaInformation" || metaValue(meta, "Class:Name") != "SampleOne" ||
		metaValue(meta, "Class:ID") != sampleOneClassID {
		return nil, errors.New("input is not a supported SampleOne package")
	}
	oldID := metaValue(meta, "Package:ID")
	idBytes, err := hex.DecodeString(oldID)
	if err != nil || len(idBytes) != 16 {
		return nil, errors.New("Package:ID must contain exactly 32 hexadecimal characters")
	}
	program, err := soundx.ReadXML(source, "program.xml")
	if err != nil {
		return nil, err
	}
	byKey, samples, zoneCount, err := readZones(source, program, oldID)
	if err != nil {
		return nil, err
	}
	var warnings, hints []string
	for key := 0; key <= 127; key++ {
		zones := byKey[key]
		for i := 1; i < len(zones); i++ {
			if zones[i].pitch != zones[0].pitch {
				return nil, fmt.Errorf("MIDI key %d has conflicting transpose offsets: sample %q requires %+d semitones, sample %q requires %+d; Impact Layer wave/transpose requires one shared offset for all zones on a pad", key, zones[0].file, zones[0].pitch, zones[i].file, zones[i].pitch)
			}
		}
		corrected, err := repairVelocityOverlaps(zones)
		if err != nil {
			return nil, fmt.Errorf("velocity zones on MIDI key %d: %w", key, err)
		}
		if corrected > 0 {
			warnings = append(warnings, fmt.Sprintf("corrected %d overlapping velocity boundaries on MIDI key %d using midpoint splits; sample selection within overlaps has changed", corrected, key))
		}
		for _, zone := range byKey[key] {
			if zone.keyRange {
				hints = append(hints, fmt.Sprintf("sample %q: source rootNote=%s, key range %s..%s collapsed to ceiling midpoint %d -> Layer wave/transpose=\"%d\" (%+d semitones); sole trigger MIDI key %d", zone.file, zone.source.Get("rootNote"), zone.source.Get("lowKey"), zone.source.Get("highKey"), key, zone.pitch, zone.pitch, key))
			} else if zone.pitch != 0 {
				hints = append(hints, fmt.Sprintf("sample %q: source rootNote=%s, lowKey=highKey=%d -> Layer wave/transpose=\"%d\" (%+d semitones); sole trigger MIDI key %d", zone.file, zone.source.Get("rootNote"), key, zone.pitch, zone.pitch, key))
			}
		}
	}
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%X", randomID)
	target, gainWarnings := buildImpactProgram(program, byKey, id)
	targetMeta := newImpactMetadata(id)
	for _, name := range []string{"Document:Creator", "Document:Title", "Document:Description"} {
		if a := metaAttribute(meta, name); a != nil {
			metaAttribute(targetMeta, name).Set("value", a.Get("value"))
		}
	}
	result := &Result{
		Contents: soundx.Contents{XML: map[string][]byte{"parameters.xml": []byte(defaultParameters)}},
		ID:       id, Zones: zoneCount, Pads: len(byKey), Warnings: append(warnings, gainWarnings...), Hints: hints,
	}
	for name, tree := range map[string]*soundx.Element{"program.xml": target, "metainfo.xml": targetMeta} {
		data, err := soundx.EncodeXML(tree)
		if err != nil {
			return nil, err
		}
		result.Contents.XML[name] = data
	}
	for name := range samples {
		result.Contents.Samples = append(result.Contents.Samples, name)
	}
	sort.Strings(result.Contents.Samples)
	return result, nil
}

func readZones(source fs.FS, program *soundx.Element, id string) (map[int][]mappedZone, map[string]bool, int, error) {
	if program.XMLName.Local != "program" {
		return nil, nil, 0, errors.New("expected program XML root")
	}
	if err := allowedAttrs(program, "name preset generator category creator description keywords activeKeySwitch"); err != nil {
		return nil, nil, 0, err
	}
	if v := program.Get("activeKeySwitch"); v != "" && v != "-1" {
		return nil, nil, 0, errors.New("key switches are not supported")
	}
	layers := program.Child("List", "layers")
	if layers == nil || len(program.Children) != 1 {
		return nil, nil, 0, errors.New("expected a single layers list")
	}
	if err := allowedAttrs(layers, "x:id"); err != nil {
		return nil, nil, 0, err
	}
	byKey := make(map[int][]mappedZone)
	samples := make(map[string]bool)
	count := 0
	for li, layer := range layers.Children {
		if layer.XMLName.Local != "Layer" {
			return nil, nil, 0, fmt.Errorf("unexpected layers element %q", layer.XMLName.Local)
		}
		if err := allowedAttrs(layer, "name"); err != nil {
			return nil, nil, 0, err
		}
		zones := layer.Child("List", "zones")
		if zones == nil || len(layer.Children) != 1 {
			return nil, nil, 0, fmt.Errorf("layer %d must contain only a zones list", li+1)
		}
		if err := allowedAttrs(zones, "x:id"); err != nil {
			return nil, nil, 0, err
		}
		for zi, zone := range zones.Children {
			key, mapped, err := validateZone(source, zone, id)
			if err != nil {
				return nil, nil, 0, fmt.Errorf("layer %d zone %d: %w", li+1, zi+1, err)
			}
			byKey[key] = append(byKey[key], mapped)
			samples[mapped.file] = true
			count++
		}
	}
	if count == 0 {
		return nil, nil, 0, errors.New("source has no sample zones")
	}
	return byKey, samples, count, nil
}

func metaAttribute(meta *soundx.Element, id string) *soundx.Element {
	for _, a := range meta.Children {
		if a.XMLName.Local == "Attribute" && a.Get("id") == id {
			return a
		}
	}
	return nil
}

func metaValue(meta *soundx.Element, id string) string {
	if a := metaAttribute(meta, id); a != nil {
		return a.Get("value")
	}
	return ""
}
