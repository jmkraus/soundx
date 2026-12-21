package soundx

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func mustRead(t *testing.T, source fs.FS, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(source, name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func archiveBytes(t *testing.T, names []string, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		out, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestInputOutputFormats(t *testing.T) {
	files := map[string][]byte{
		"metainfo.xml":             []byte("\xef\xbb\xbf<MetaInformation/>"),
		"program.xml":              []byte("<program/>"),
		"parameters.xml":           []byte("\xef\xbb\xbf<Parameters/>\r\n"),
		"samples/soft & loud.flac": {0, 1, 0xff, 0x80, 0},
		"unused.flac":              []byte("not referenced"),
	}
	names := []string{"metainfo.xml", "program.xml", "parameters.xml", "samples/", "samples/soft & loud.flac", "unused.flac"}
	contents := Contents{XML: files, Samples: []string{"samples/soft & loud.flac"}}
	for _, inputName := range []string{"input", "input.soundx"} {
		t.Run(inputName, func(t *testing.T) {
			input := filepath.Join(t.TempDir(), inputName)
			if strings.HasSuffix(input, ".soundx") {
				if err := os.WriteFile(input, archiveBytes(t, names, files), 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				for name, data := range files {
					full := filepath.Join(input, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			source, closeSource, err := OpenSource(input)
			if err != nil {
				t.Fatal(err)
			}
			defer closeSource()
			for _, outputName := range []string{"output", "output.SOUNDX"} {
				output := filepath.Join(t.TempDir(), outputName)
				if err := Write(source, contents, output); err != nil {
					t.Fatal(err)
				}
				result, closeResult, err := OpenSource(output)
				if err != nil {
					t.Fatal(err)
				}
				defer closeResult()
				for _, name := range []string{"parameters.xml", "program.xml", "metainfo.xml", "samples/soft & loud.flac"} {
					if !bytes.Equal(mustRead(t, result, name), files[name]) {
						t.Fatal("bytes changed for", name)
					}
				}
				if _, err := fs.Stat(result, "unused.flac"); !errors.Is(err, fs.ErrNotExist) {
					t.Fatal("copied unreferenced sample", err)
				}
				if err := Write(source, contents, output); !errors.Is(err, fs.ErrExist) {
					t.Fatal("output overwrite allowed", err)
				}
				if !bytes.Equal(mustRead(t, result, "program.xml"), files["program.xml"]) {
					t.Fatal("existing output changed")
				}
				if strings.HasSuffix(output, ".SOUNDX") {
					reader, err := zip.OpenReader(output)
					if err != nil {
						t.Fatal(err)
					}
					if len(reader.File) != 4 {
						t.Fatal("wrong archive entry count")
					}
					for i, name := range []string{"parameters.xml", "program.xml", "metainfo.xml", "samples/soft & loud.flac"} {
						if reader.File[i].Name != name || reader.File[i].Method != zip.Store {
							t.Fatal("archive order or storage method changed")
						}
					}
					reader.Close()
				}
			}
		})
	}
}

func TestRejectUnsafeArchives(t *testing.T) {
	for _, names := range [][]string{{"../outside"}, {"/absolute"}, {"a\\b"}, {"duplicate", "duplicate"}, {"a", "a/"}, {"a//b"}} {
		t.Run(strings.Join(names, ","), func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "unsafe.soundx")
			if err := os.WriteFile(name, archiveBytes(t, names, nil), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, closeSource, err := OpenSource(name); err == nil {
				closeSource()
				t.Fatal("unsafe archive accepted")
			}
		})
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if _, _, err := OpenSource(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.WriteFile(missing, []byte("not a ZIP"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenSource(missing); err == nil {
		t.Fatal("non-ZIP accepted")
	}
}

func TestDirectoryConfinement(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.flac")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.flac")); err != nil {
		t.Fatal(err)
	}
	source, closeSource, err := OpenSource(root)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSource()
	if _, err := fs.ReadFile(source, "escape.flac"); err == nil {
		t.Fatal("symlink escaped input root")
	}
}

func TestWriteFailureCleanup(t *testing.T) {
	for _, outputName := range []string{"output", "output.soundx"} {
		output := filepath.Join(t.TempDir(), outputName)
		source := fstest.MapFS{"present.flac": {Data: []byte("present")}}
		contents := Contents{XML: map[string][]byte{"program.xml": []byte("<program/>")}, Samples: []string{"present.flac", "missing.flac"}}
		if err := Write(source, contents, output); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("expected missing sample failure", err)
		}
		if _, err := os.Stat(output); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("incomplete output retained", err)
		}
		if err := Write(source, contents, filepath.Join(t.TempDir(), "missing-parent", outputName)); err == nil {
			t.Fatal("missing parent accepted")
		}
	}
}

func TestCopySampleErrors(t *testing.T) {
	source := fstest.MapFS{"sample": {Data: []byte("sample")}}
	sentinel := errors.New("injected failure")
	if err := copySample(source, "sample", func(string) (io.WriteCloser, error) { return nil, sentinel }); !errors.Is(err, sentinel) {
		t.Fatal("create failure lost", err)
	}
	out := &failingWriter{err: sentinel}
	if err := copySample(source, "sample", func(string) (io.WriteCloser, error) { return out, nil }); !errors.Is(err, sentinel) || !out.closed {
		t.Fatal("write failure lost or output not closed", err)
	}
}

type failingWriter struct {
	err    error
	closed bool
}

func (w *failingWriter) Write([]byte) (int, error) { return 0, w.err }
func (w *failingWriter) Close() error              { w.closed = true; return w.err }
