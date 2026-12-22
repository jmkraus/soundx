package cli

import (
	"bytes"
	"io"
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
	const hint = "Hint: sample \"sample.flac\": source rootNote=38, lowKey=highKey=36 -> fixPitch=\"2\" (+2 semitones); sole trigger MIDI key 36\n"
	if stderr.String() != hint {
		t.Fatalf("expected hint, not a warning: %s", &stderr)
	}
	result, closeResult, err := soundx.OpenSource(output)
	if err != nil {
		t.Fatal(err)
	}
	defer closeResult()
	if program := string(mustRead(t, result, "program.xml")); !strings.Contains(program, `fixPitch="2"`) || strings.Count(program, "<Zone ") != 1 {
		t.Fatal("pitch not emitted or zone duplicated")
	}
}
