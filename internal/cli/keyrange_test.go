package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func TestKeyRangeConversionHints(t *testing.T) {
	for _, root := range []string{"36", "46"} {
		t.Run("root"+root, func(t *testing.T) {
			files := fixture(t)
			files["program.xml"] = bytes.ReplaceAll(files["program.xml"], []byte(`highKey="36"`), []byte(`highKey="56"`))
			files["program.xml"] = bytes.ReplaceAll(files["program.xml"], []byte(`rootNote="36"`), []byte(`rootNote="`+root+`"`))
			input, output := filepath.Join(t.TempDir(), "input.soundx"), filepath.Join(t.TempDir(), "output.soundx")
			writeInput(t, input, false, files)
			var stderr bytes.Buffer
			if err := Run([]string{"-in", input, "-out", output}, io.Discard, &stderr); err != nil {
				t.Fatal(err)
			}
			if strings.Count(stderr.String(), "Hint:") != 1 || !strings.Contains(stderr.String(), "key range 36..56 collapsed to ceiling midpoint 46") || !strings.Contains(stderr.String(), "sole trigger MIDI key 46") {
				t.Fatal("missing midpoint hint", stderr.String())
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
			pad := program.Child("List", "layers").Children[10]
			if pad.Child("Attributes", "attributes").Get("triggerKey1") != "46" || len(pad.Child("List", "zones").Children) != 1 {
				t.Fatal("wrong midpoint trigger")
			}
			offsets := pad.Child("List", "param-offsets")
			if root == "36" {
				if offsets == nil || offsets.Children[0].Get("value") != "10" || !strings.Contains(stderr.String(), `wave/transpose="10"`) {
					t.Fatal("wrong midpoint transpose")
				}
			} else if offsets != nil || !strings.Contains(stderr.String(), `wave/transpose="0"`) {
				t.Fatal("zero pitch must omit transpose but still report range collapse")
			}
			if !bytes.Equal(mustRead(t, result, "sample.flac"), files["sample.flac"]) {
				t.Fatal("sample bytes changed")
			}
		})
	}
}
