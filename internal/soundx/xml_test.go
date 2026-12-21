package soundx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestXMLRoundTrip(t *testing.T) {
	input := []byte("\xef\xbb\xbf" + `<program name="A &amp; B"><List x:id="layers"><Layer name=""/></List></program>`)
	root, err := ParseXML(input)
	if err != nil {
		t.Fatal(err)
	}
	if root.Get("name") != "A & B" || root.Get("missing") != "" || root.Child("List", "layers") == nil || root.Child("List", "missing") != nil {
		t.Fatal("attribute/child lookup failed")
	}
	root.Set("name", "new name")
	root.Set("description", "text")
	if len(root.Attrs) != 2 || root.Get("name") != "new name" {
		t.Fatal("Set should replace existing attributes")
	}
	data, err := EncodeXML(root)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("\xef\xbb\xbf"+xml.Header)) || !bytes.Contains(data, []byte(`x:id="layers"`)) || bytes.Contains(data, []byte("xmlns")) {
		t.Fatal("BOM, declaration or x:id changed")
	}
	decoded, err := ParseXML(data)
	if err != nil || !reflect.DeepEqual(root, decoded) {
		t.Fatal("round trip changed tree", err)
	}
	constructed := NewElement("Layer", [2]string{"name", "one"}, [2]string{"name", "two"})
	if constructed.Get("name") != "two" || len(constructed.Attrs) != 1 {
		t.Fatal("constructor duplicated attribute")
	}
}

func TestRejectUnsupportedXML(t *testing.T) {
	for _, input := range []string{
		`<program>`, `<program>text</program>`, `<ns:program/>`,
		`<program ns:attr="value"/>`, `<program a="1" a="2"/>`,
		`<program><List x:id="a" x:id="b"/></program>`,
		`<program><Layer>unsupported text</Layer></program>`,
	} {
		if _, err := ParseXML([]byte(input)); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}

func TestReadXML(t *testing.T) {
	source := fstest.MapFS{
		"valid.xml":   {Data: []byte("<program/>")},
		"invalid.xml": {Data: []byte("<program>")},
		"large.xml":   {Data: bytes.Repeat([]byte(" "), maxXMLSize+1)},
	}
	if _, err := ReadXML(source, "valid.xml"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadXML(source, "missing.xml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if _, err := ReadXML(source, "invalid.xml"); err == nil || !strings.Contains(err.Error(), "invalid.xml:") {
		t.Fatal("missing filename context", err)
	}
	if _, err := ReadXML(source, "large.xml"); err == nil || !strings.Contains(err.Error(), "exceeds XML size limit") {
		t.Fatal("XML size limit not applied", err)
	}
}
