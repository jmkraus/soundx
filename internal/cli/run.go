// Package cli handles soundx's command-line arguments and user-facing output.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"soundx/internal/converter"
	"soundx/internal/soundx"
)

func Run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("soundx", flag.ContinueOnError)
	flags.SetOutput(stderr)
	input := flags.String("in", "", "SampleOne .soundx file or unpacked directory")
	output := flags.String("out", "", "new .soundx file or unpacked directory (default: input name with _Impact before suffix; must not exist)")
	ignoreZoneGain := flags.Bool("ignore-zone-gain", false, "deprecated no-op: wave-amp/dbOffset gains are always preserved")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || flags.NArg() != 0 {
		return errors.New("usage: soundx -in <SampleOne.soundx or directory> [-out <Impact.soundx or new directory>]")
	}
	if *output == "" {
		name, err := defaultOutputName(*input)
		if err != nil {
			return err
		}
		*output = name
	}
	source, closeSource, err := soundx.OpenSource(*input)
	if err != nil {
		return err
	}
	defer closeSource()
	result, err := converter.Convert(source)
	if err != nil {
		return err
	}
	if *ignoreZoneGain {
		fmt.Fprintln(stderr, "Warning: -ignore-zone-gain is deprecated and has no effect; wave-amp/dbOffset gains are preserved.")
	}
	for _, hint := range result.Hints {
		fmt.Fprintln(stderr, "Hint:", hint)
	}
	for _, warning := range result.Warnings {
		fmt.Fprintln(stderr, "Warning:", warning)
	}
	if err := soundx.Write(source, result.Contents, *output); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Created %s: %d zones on %d pads, %d samples\nPackage:ID: %s\n", *output, result.Zones, result.Pads, len(result.Contents.Samples), result.ID)
	fmt.Fprintln(stdout, "Velocity bounds retained except for reported overlap corrections. Impact parameter defaults applied; SampleOne effects/envelopes are not converted.")
	return nil
}

func defaultOutputName(input string) (string, error) {
	info, err := os.Stat(input)
	if err != nil {
		return "", err
	}
	name := filepath.Clean(input)
	ext := filepath.Ext(name)
	if info.IsDir() {
		// Resolve . and .. so output is a sibling, not inside input.
		name, err = filepath.Abs(name)
		if err != nil {
			return "", err
		}
		ext = ""
	}
	return strings.TrimSuffix(name, ext) + "_Impact" + ext, nil
}
