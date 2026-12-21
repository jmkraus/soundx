package cli

import (
	"archive/zip"
	"bytes"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"soundx/internal/soundx"
)

func mustRead(t *testing.T, source fs.FS, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(source, name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixture(t *testing.T) map[string][]byte {
	t.Helper()
	return map[string][]byte{
		"metainfo.xml": mustRead(t, os.DirFS("testdata"), "metainfo.xml"),
		"program.xml":  mustRead(t, os.DirFS("testdata"), "program.xml"),
		"sample.flac":  {0, 1, 0xff, 0x80},
	}
}

// Generate inputs independently of the production archive writer.
func writeInput(t *testing.T, name string, directory bool, files map[string][]byte) []byte {
	t.Helper()
	if directory {
		if err := os.MkdirAll(name, 0o755); err != nil {
			t.Fatal(err)
		}
		for path, data := range files {
			if err := os.WriteFile(filepath.Join(name, path), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for path, data := range files {
		out, err := writer.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestDefaultOutputNames(t *testing.T) {
	files := fixture(t)
	for _, tc := range []struct {
		name, input, want, explicit  string
		directory, absolute, current bool
	}{
		{name: "filename", input: "dance1.soundx", want: "dance1_Impact.soundx"},
		{name: "relative path", input: "myfiles/timpani.soundx", want: "myfiles/timpani_Impact.soundx"},
		{name: "dots spaces uppercase", input: "myfiles/Drums v2.SOUNDX", want: "myfiles/Drums v2_Impact.SOUNDX"},
		{name: "multiple dots", input: "Drums.v2.soundx", want: "Drums.v2_Impact.soundx"},
		{name: "absolute path", input: "kit.soundx", want: "kit_Impact.soundx", absolute: true},
		{name: "directory", input: "myfiles/kit.v1", want: "myfiles/kit.v1_Impact", directory: true},
		{name: "directory archive suffix", input: "kit.soundx", want: "kit.soundx_Impact", directory: true},
		{name: "current directory", input: "kit", want: "kit_Impact", directory: true, current: true},
		{name: "explicit output", input: "kit.soundx", want: "elsewhere/Custom.soundx", explicit: "elsewhere/Custom.soundx"},
		{name: "archive to directory", input: "kit.soundx", want: "output", explicit: "output"},
		{name: "directory to archive", input: "kit", want: "output.soundx", directory: true, explicit: "output.soundx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			original := writeInput(t, tc.input, tc.directory, files)
			input, want := tc.input, tc.want
			if tc.absolute {
				var err error
				input, err = filepath.Abs(input)
				if err != nil {
					t.Fatal(err)
				}
				want = filepath.Join(filepath.Dir(input), want)
			}
			if tc.current {
				t.Chdir(input)
				input, want = ".", filepath.Join("..", want)
			}
			args := []string{"-in", input}
			if tc.explicit != "" {
				if err := os.MkdirAll(filepath.Dir(tc.explicit), 0o755); err != nil {
					t.Fatal(err)
				}
				args = append(args, "-out", tc.explicit)
			}
			var stdout, stderr bytes.Buffer
			if err := Run(args, &stdout, &stderr); err != nil {
				t.Fatal(err)
			}
			if stderr.Len() != 0 || !strings.Contains(stdout.String(), "1 zones on 1 pads, 1 samples") || !strings.Contains(stdout.String(), "Package:ID:") {
				t.Fatalf("unexpected CLI output: %s / %s", &stdout, &stderr)
			}
			converted, closeOutput, err := soundx.OpenSource(want)
			if err != nil {
				t.Fatalf("expected %s: %v", want, err)
			}
			defer closeOutput()
			before := mustRead(t, converted, "program.xml")
			if !bytes.Contains(mustRead(t, converted, "metainfo.xml"), []byte(`id="Class:Name" value="Impact"`)) {
				t.Fatal("output is not Impact")
			}
			if !bytes.Equal(mustRead(t, converted, "sample.flac"), files["sample.flac"]) {
				t.Fatal("sample changed")
			}
			if err := Run(args, io.Discard, io.Discard); !errors.Is(err, fs.ErrExist) {
				t.Fatal("existing output overwritten", err)
			}
			if !bytes.Equal(before, mustRead(t, converted, "program.xml")) {
				t.Fatal("existing program changed")
			}
			if !tc.directory && !bytes.Equal(original, mustRead(t, os.DirFS("."), tc.input)) {
				t.Fatal("input archive changed")
			}
			if tc.directory {
				for name, data := range files {
					if !bytes.Equal(mustRead(t, os.DirFS(input), name), data) {
						t.Fatal("input directory changed")
					}
				}
			}
			if tc.explicit != "" {
				automatic, err := defaultOutputName(input)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(automatic); !errors.Is(err, fs.ErrNotExist) {
					t.Fatal("explicit output did not suppress automatic name", err)
				}
			}
		})
	}
}

func TestGainPreservationCLI(t *testing.T) {
	files := fixture(t)
	const offsets = `<List x:id="param-offsets"><Attributes param.path="wave-amp" param.name="dbOffset" value="-2.9500000476837158203125"/></List>`
	files["program.xml"] = bytes.ReplaceAll(files["program.xml"], []byte("</Zone>"), []byte(offsets+"</Zone>"))
	input := filepath.Join(t.TempDir(), "input.soundx")
	writeInput(t, input, false, files)
	for _, deprecated := range []bool{false, true} {
		output := filepath.Join(t.TempDir(), "output.soundx")
		args := []string{"-in", input, "-out", output}
		if deprecated {
			args = append(args, "-ignore-zone-gain")
		}
		var stderr bytes.Buffer
		if err := Run(args, io.Discard, &stderr); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(stderr.String(), "deprecated and has no effect") != deprecated {
			t.Fatal("wrong deprecation warning", stderr.String())
		}
		result, closeResult, err := soundx.OpenSource(output)
		if err != nil {
			t.Fatal(err)
		}
		data := mustRead(t, result, "program.xml")
		closeResult()
		if bytes.Count(data, []byte(`value="-2.9500000476837158203125"`)) != 1 {
			t.Fatal("gain lost or duplicated")
		}
	}
}

func TestCLIArgumentsAndErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.soundx")
	for _, args := range [][]string{nil, {"-out", "unused"}, {"-in", missing}, {"-in", missing, "-out", "unused"}, {"-in", "input", "extra"}, {"-unknown"}} {
		if err := Run(args, io.Discard, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	var help bytes.Buffer
	if err := Run([]string{"-h"}, io.Discard, &help); !errors.Is(err, flag.ErrHelp) || !strings.Contains(help.String(), "-in") {
		t.Fatal("missing help", err)
	}
	files := fixture(t)
	files["program.xml"] = []byte("<invalid/>")
	input, output := filepath.Join(t.TempDir(), "input.soundx"), filepath.Join(t.TempDir(), "output.soundx")
	writeInput(t, input, false, files)
	if err := Run([]string{"-in", input, "-out", output}, io.Discard, io.Discard); err == nil {
		t.Fatal("accepted invalid program")
	}
	if _, err := os.Stat(output); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("validation failure created output", err)
	}
}

func TestConversionWarnings(t *testing.T) {
	files := fixture(t)
	program, err := soundx.ParseXML(files["program.xml"])
	if err != nil {
		t.Fatal(err)
	}
	zones := program.Child("List", "layers").Children[0].Child("List", "zones")
	zones.Children = append(zones.Children, zones.Children[0])
	files["program.xml"], err = soundx.EncodeXML(program)
	if err != nil {
		t.Fatal(err)
	}
	input, output := filepath.Join(t.TempDir(), "input"), filepath.Join(t.TempDir(), "output")
	writeInput(t, input, true, files)
	var warnings bytes.Buffer
	if err := Run([]string{"-in", input, "-out", output}, io.Discard, &warnings); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), "Warning: corrected 1 overlapping velocity boundaries on MIDI key 36") {
		t.Fatal("conversion warning not forwarded", warnings.String())
	}
}
