package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxFileSize = 16 << 20 // bytes of the file, and of the document after <use> is resolved
	maxLength   = 1e6      // width or height in pixels
)

// node is an element, or text when the name is empty.
type node struct {
	name  string
	attrs map[string]string
	order []string // attribute names in document order
	kids  []*node
	text  string
}

func (n *node) attr(name string) string { return n.attrs[name] }

func newDecoder(data []byte) *xml.Decoder {
	if !bytes.Contains(data[:min(len(data), 200)], []byte("encoding")) && !utf8.Valid(data) {
		data = bytes.ToValidUTF8(data, []byte("\uFFFD"))
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "us-ascii", "ascii", "iso-8859-1", "latin1", "windows-1252":
			raw, err := io.ReadAll(input)
			if err != nil {
				return nil, err
			}
			out := make([]rune, len(raw))
			for i, b := range raw {
				out[i] = rune(b)
			}
			return strings.NewReader(string(out)), nil
		}
		return nil, errors.New("svg: unknown encoding " + charset)
	}
	return dec
}

func newNode(t xml.StartElement) *node {
	n := &node{name: t.Name.Local, attrs: make(map[string]string, len(t.Attr))}
	for _, a := range t.Attr {
		name := a.Name.Local
		if a.Name.Space != "" {
			if name != "href" {
				continue // namespace declarations and the attributes of drawing programs
			}
			name = "xlink:href"
		}
		if _, ok := n.attrs[name]; !ok {
			n.order = append(n.order, name)
		}
		n.attrs[name] = a.Value
	}
	return n
}

// readRoot reads up to the start tag of the root element, which has to be <svg>.
func readRoot(dec *xml.Decoder) *node {
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil
		}
		if t, ok := tok.(xml.StartElement); ok {
			if t.Name.Local != "svg" {
				return nil
			}
			return newNode(t)
		}
	}
}

// viewBox is a viewBox attribute: min-x, min-y, width, height.
type viewBox [4]float64

func parseViewBox(s string) (viewBox, bool) {
	var vb viewBox
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r <= ' ' })
	if len(f) != 4 {
		return vb, false
	}
	for i := range f {
		v, ok := number(f[i])
		if !ok {
			return vb, false
		}
		vb[i] = v
	}
	return vb, vb[2] > 0 && vb[3] > 0
}

// number parses a finite number of a size that makes sense in a drawing.
func number(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && math.Abs(v) <= 1e9
}

var lengthUnits = map[string]float64{
	"": 1, "px": 1, "pt": 96.0 / 72, "pc": 16, "in": 96, "cm": 96 / 2.54, "mm": 96 / 25.4, "q": 96 / 101.6,
	"em": 16, "rem": 16, "ex": 8, "ch": 8,
}

// length reads a length in pixels. One that depends on the surroundings, such as a percentage, isn't set.
func length(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	num := strings.TrimRight(strings.ToLower(s), "abcdefghijklmnopqrstuvwxyz%")
	factor, ok := lengthUnits[strings.ToLower(s[len(num):])]
	v, valid := number(strings.TrimSpace(num))
	return v * factor, ok && valid
}

// size returns the width and height of the document in pixels, as a browser sizes an image: a side that isn't
// given follows from the viewBox.
func (n *node) size() (w, h float64) {
	w, okW := length(n.attr("width"))
	h, okH := length(n.attr("height"))
	okW, okH = okW && w > 0, okH && h > 0
	vb, okBox := parseViewBox(n.attr("viewBox"))
	switch {
	case okW && okH:
	case okBox && okW:
		h = w * vb[3] / vb[2]
	case okBox && okH:
		w = h * vb[2] / vb[3]
	case okBox:
		w, h = vb[2], vb[3]
	default:
		if !okW {
			w = 300
		}
		if !okH {
			h = 150
		}
	}
	return min(w, maxLength), min(h, maxLength)
}

// Dimensions returns the width and height of an SVG image in pixels, or zeros when data isn't one.
func Dimensions(data []byte) (width, height float64) {
	if len(data) > maxFileSize {
		return 0, 0
	}
	root := readRoot(newDecoder(data))
	if root == nil {
		return 0, 0
	}
	return root.size()
}
