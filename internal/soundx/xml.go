// Package soundx provides XML and archive I/O for Studio One sound packages.
package soundx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

const maxXMLSize = 8 << 20

// Element represents Studio One's attribute-only XML. Attributes retain their
// order and literal x:id spelling, even without an xmlns:x declaration.
type Element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []*Element `xml:",any"`
	Text     string     `xml:",chardata"`
}

// NewElement constructs an element with ordered attribute name/value pairs.
func NewElement(tag string, attrs ...[2]string) *Element {
	e := &Element{XMLName: xml.Name{Local: tag}}
	for _, attr := range attrs {
		e.Set(attr[0], attr[1])
	}
	return e
}

func (e *Element) Get(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (e *Element) Set(name, value string) {
	for i := range e.Attrs {
		if e.Attrs[i].Name.Local == name {
			e.Attrs[i].Value = value
			return
		}
	}
	e.Attrs = append(e.Attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

// Child finds a direct child by tag and, when nonempty, x:id.
func (e *Element) Child(tag, id string) *Element {
	for _, c := range e.Children {
		if c.XMLName.Local == tag && (id == "" || c.Get("x:id") == id) {
			return c
		}
	}
	return nil
}

func ParseXML(data []byte) (*Element, error) {
	var e Element
	if err := xml.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &e); err != nil {
		return nil, err
	}
	return &e, normalizeXML(&e)
}

func normalizeXML(n *Element) error {
	if n.XMLName.Space != "" || strings.TrimSpace(n.Text) != "" {
		return errors.New("unsupported XML namespace or text content")
	}
	n.Text = ""
	seen := make(map[string]bool)
	for i := range n.Attrs {
		a := &n.Attrs[i]
		if a.Name.Space == "x" && a.Name.Local == "id" {
			a.Name = xml.Name{Local: "x:id"}
		} else if a.Name.Space != "" {
			return fmt.Errorf("unsupported attribute namespace %q", a.Name.Space)
		}
		if seen[a.Name.Local] {
			return fmt.Errorf("duplicate attribute %q", a.Name.Local)
		}
		seen[a.Name.Local] = true
	}
	for _, c := range n.Children {
		if err := normalizeXML(c); err != nil {
			return err
		}
	}
	return nil
}

func EncodeXML(e *Element) ([]byte, error) {
	data, err := xml.MarshalIndent(e, "", "\t")
	if err != nil {
		return nil, err
	}
	return append([]byte("\xef\xbb\xbf"+xml.Header), append(data, '\n')...), nil
}

func ReadXML(fsys fs.FS, name string) (*Element, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxXMLSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxXMLSize {
		return nil, fmt.Errorf("%s exceeds XML size limit", name)
	}
	e, err := ParseXML(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return e, nil
}
