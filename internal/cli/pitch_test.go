package cli

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func TestPitchHints(t *testing.T) {
	files := fixture(t)
	files["program.xml"] = bytes.ReplaceAll(files["program.xml"], []byte(`rootNote="36"`), []byte(`rootNote="38"`))
	input, output := filepath.Join(t.TempDir(), "input"), filepath.Join(t.TempDir(), "output.soundx")
	writeInput(t, input, true, files)
	var stderr bytes.Buffer
	if err := Run([]string{"-in", input, "-out", output}, io.Discard, &stderr); err != nil {
		t.Fatal(err)
	}
	const hint = "Hint: sample \"sample.flac\": source rootNote=38, lowKey=highKey=36 -> Layer wave/transpose=\"-2\" (-2 semitones); sole trigger MIDI key 36\n"
	if stderr.String() != hint {
		t.Fatalf("expected hint, not a warning: %s", &stderr)
	}
	result, closeResult, err := soundx.OpenSource(output)
	if err != nil {
		t.Fatal(err)
	}
	defer closeResult()
	program, err := soundx.ParseXML(mustRead(t, result, "program.xml"))
	if err != nil {
		t.Fatal(err)
	}
	pad := program.Child("List", "layers").Children[0]
	offsets := pad.Child("List", "param-offsets")
	if offsets == nil || len(offsets.Children) != 1 {
		t.Fatal("missing Layer transpose")
	}
	attr := offsets.Children[0]
	if attr.Get("param.path") != "wave" || attr.Get("param.name") != "transpose" || attr.Get("value") != "-2" {
		t.Fatal("incorrect Layer transpose")
	}
	zones := pad.Child("List", "zones").Children
	if len(zones) != 1 || zones[0].Get("fixPitch") != "0" || zones[0].Child("List", "param-offsets") != nil {
		t.Fatal("pitch must be Layer-only, without duplicate zones")
	}
}

func TestConflictingTransposeProducesNoOutput(t *testing.T) {
	files := fixture(t)
	program, err := soundx.ParseXML(files["program.xml"])
	if err != nil {
		t.Fatal(err)
	}
	second, err := soundx.ParseXML(files["program.xml"])
	if err != nil {
		t.Fatal(err)
	}
	zones := program.Child("List", "layers").Children[0].Child("List", "zones")
	other := second.Child("List", "layers").Children[0].Child("List", "zones").Children[0]
	other.Set("rootNote", "38")
	zones.Children = append(zones.Children, other)
	files["program.xml"], err = soundx.EncodeXML(program)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "input.soundx")
	writeInput(t, input, false, files)
	for _, name := range []string{"output", "output.soundx"} {
		output := filepath.Join(t.TempDir(), name)
		var stdout, stderr bytes.Buffer
		err := Run([]string{"-in", input, "-out", output}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "MIDI key 36 has conflicting transpose offsets") {
			t.Fatal("expected actionable transpose conflict", err)
		}
		if stdout.Len() != 0 || stderr.Len() != 0 {
			t.Fatal("rejected conversion emitted success or partial hints")
		}
		if _, err := os.Stat(output); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("rejected conversion created output", err)
		}
	}
}
