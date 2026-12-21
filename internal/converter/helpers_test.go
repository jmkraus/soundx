package converter

import (
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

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

func reference(t *testing.T, name string) []byte {
	t.Helper()
	return mustRead(t, os.DirFS("testdata"), name)
}

func mustParse(t *testing.T, data []byte) *soundx.Element {
	t.Helper()
	e, err := soundx.ParseXML(data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func mustEncode(t *testing.T, e *soundx.Element) []byte {
	t.Helper()
	data, err := soundx.EncodeXML(e)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func clone(t *testing.T, e *soundx.Element) *soundx.Element {
	t.Helper()
	return mustParse(t, mustEncode(t, e))
}

func fixture(t *testing.T) fstest.MapFS {
	t.Helper()
	result := fstest.MapFS{
		"metainfo.xml": {Data: reference(t, "metainfo.xml")},
		"program.xml":  {Data: reference(t, "sampleone.xml")},
	}
	// Opaque bytes are sufficient: audio is copied, never decoded.
	for i := 1; i <= 9; i++ {
		result[fmt.Sprintf("csnr_on_%02d.flac", i)] = &fstest.MapFile{Data: []byte{0, byte(i), 0xff, 0x80}}
	}
	return result
}

func replaceXML(t *testing.T, source fstest.MapFS, name, old, replacement string) {
	t.Helper()
	text := string(source[name].Data)
	if !strings.Contains(text, old) {
		t.Fatalf("fixture does not contain %q", old)
	}
	source[name].Data = []byte(strings.ReplaceAll(text, old, replacement))
}

func sourceZones(program *soundx.Element) []*soundx.Element {
	return program.Child("List", "layers").Children[0].Child("List", "zones").Children
}

func canonical(e *soundx.Element) {
	sort.Slice(e.Attrs, func(i, j int) bool { return e.Attrs[i].Name.Local < e.Attrs[j].Name.Local })
	for _, child := range e.Children {
		canonical(child)
	}
}

func equalXML(t *testing.T, got, want *soundx.Element) {
	t.Helper()
	canonical(got)
	canonical(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("XML differs\ngot: %s\nwant: %s", mustEncode(t, got), mustEncode(t, want))
	}
}

func gainValue(t *testing.T, node *soundx.Element) string {
	t.Helper()
	offsets := node.Child("List", "param-offsets")
	if offsets == nil {
		return ""
	}
	if len(offsets.Children) != 1 || offsets.Children[0].Get("param.path") != "wave-amp" || offsets.Children[0].Get("param.name") != "dbOffset" {
		t.Fatal("unexpected gain offset structure")
	}
	return offsets.Children[0].Get("value")
}
