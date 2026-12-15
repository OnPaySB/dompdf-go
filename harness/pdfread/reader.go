package pdfread

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
)

// Document is a parsed PDF: its objects by number, and the trailer.
type Document struct {
	Objects map[int]Object
	Trailer Dict
	data    []byte
	offsets map[int]int
	parsed  map[int]bool
}

var objHeader = regexp.MustCompile(`(?m)(?:^|[\r\n\s])(\d+)\s+(\d+)\s+obj\b`)

// Open reads and parses a PDF file.
func Open(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse parses PDF bytes. It finds objects by scanning for "n g obj" rather than trusting the
// cross-reference table, so a broken xref doesn't hide what's in the file. Later definitions
// of an object number win, as with incremental updates.
func Parse(data []byte) (*Document, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, fmt.Errorf("not a PDF")
	}
	d := &Document{Objects: map[int]Object{}, data: data, offsets: map[int]int{}, parsed: map[int]bool{}}
	for _, m := range objHeader.FindAllSubmatchIndex(data, -1) {
		num, _ := strconv.Atoi(string(data[m[2]:m[3]]))
		d.offsets[num] = m[1]
	}
	for num := range d.offsets {
		if _, err := d.load(num); err != nil {
			return nil, fmt.Errorf("object %d: %w", num, err)
		}
	}
	// Objects inside object streams
	for _, o := range d.Objects {
		if s, ok := o.(*Stream); ok && s.Dict["Type"] == Name("ObjStm") {
			if err := d.expandObjStm(s); err != nil {
				return nil, err
			}
		}
	}
	// Trailer: the last "trailer" dictionary, or the cross-reference stream's dictionary
	if i := bytes.LastIndex(data, []byte("trailer")); i >= 0 {
		l := &lexer{data: data, pos: i + len("trailer"), length: d.lengthOf}
		if o, err := l.object(); err == nil {
			if t, ok := o.(Dict); ok {
				d.Trailer = t
			}
		}
	}
	if d.Trailer == nil {
		for _, o := range d.Objects {
			if s, ok := o.(*Stream); ok && s.Dict["Type"] == Name("XRef") {
				d.Trailer = s.Dict
			}
		}
	}
	if d.Trailer == nil {
		return nil, fmt.Errorf("no trailer")
	}
	return d, nil
}

func (d *Document) load(num int) (Object, error) {
	if d.parsed[num] {
		return d.Objects[num], nil
	}
	d.parsed[num] = true
	l := &lexer{data: d.data, pos: d.offsets[num], length: d.lengthOf}
	o, err := l.object()
	if err != nil {
		return nil, err
	}
	d.Objects[num] = o
	return o, nil
}

func (d *Document) lengthOf(o Object) (int, bool) {
	r, ok := o.(Ref)
	if !ok {
		return 0, false
	}
	if _, ok := d.offsets[r.Num]; !ok {
		return 0, false
	}
	v, err := d.load(r.Num)
	if err != nil {
		return 0, false
	}
	f, ok := Number(v)
	return int(f), ok
}

func (d *Document) expandObjStm(s *Stream) error {
	data, err := d.Decode(s)
	if err != nil {
		return err
	}
	n, _ := Number(s.Dict["N"])
	first, _ := Number(s.Dict["First"])
	l := &lexer{data: data}
	type pair struct{ num, off int }
	pairs := make([]pair, 0, int(n))
	for i := 0; i < int(n); i++ {
		a, err1 := l.next()
		b, err2 := l.next()
		if err1 != nil || err2 != nil {
			return fmt.Errorf("bad object stream header")
		}
		pairs = append(pairs, pair{int(a.num), int(b.num)})
	}
	for _, p := range pairs {
		if _, exists := d.offsets[p.num]; exists {
			continue // a direct definition wins
		}
		l := &lexer{data: data, pos: int(first) + p.off}
		o, err := l.object()
		if err != nil {
			return err
		}
		d.Objects[p.num] = o
	}
	return nil
}

// Resolve follows references until it reaches a direct object.
func (d *Document) Resolve(o Object) Object {
	for i := 0; i < 32; i++ {
		r, ok := o.(Ref)
		if !ok {
			return o
		}
		o = d.Objects[r.Num]
	}
	return nil
}

// Dict resolves o and returns it as a dictionary (a stream's dictionary for streams).
func (d *Document) Dict(o Object) Dict {
	switch v := d.Resolve(o).(type) {
	case Dict:
		return v
	case *Stream:
		return v.Dict
	}
	return nil
}

// Decode returns a stream's decoded data. It supports FlateDecode with PNG and TIFF predictors;
// other filters (DCTDecode, for example) are returned as they are, which is what comparisons need.
func (d *Document) Decode(s *Stream) ([]byte, error) {
	filters := asArray(d.Resolve(s.Dict["Filter"]))
	params := asArray(d.Resolve(s.Dict["DecodeParms"]))
	data := s.Raw
	for i, f := range filters {
		name, _ := d.Resolve(f).(Name)
		var p Dict
		if i < len(params) {
			p, _ = d.Resolve(params[i]).(Dict)
		}
		switch name {
		case "FlateDecode", "Fl":
			r, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, fmt.Errorf("flate: %w", err)
			}
			out, err := io.ReadAll(r)
			if err != nil && len(out) == 0 {
				return nil, fmt.Errorf("flate: %w", err)
			}
			data, err = unpredict(out, p)
			if err != nil {
				return nil, err
			}
		default:
			return data, nil
		}
	}
	return data, nil
}

func asArray(o Object) Array {
	switch v := o.(type) {
	case nil:
		return nil
	case Array:
		return v
	default:
		return Array{v}
	}
}

func intParam(p Dict, key Name, def int) int {
	if p == nil {
		return def
	}
	if f, ok := Number(p[key]); ok {
		return int(f)
	}
	return def
}

// unpredict reverses PNG (10–15) and TIFF (2) predictors.
func unpredict(data []byte, p Dict) ([]byte, error) {
	pred := intParam(p, "Predictor", 1)
	if pred <= 1 {
		return data, nil
	}
	colors := intParam(p, "Colors", 1)
	bpc := intParam(p, "BitsPerComponent", 8)
	columns := intParam(p, "Columns", 1)
	bpp := (colors*bpc + 7) / 8
	rowLen := (colors*bpc*columns + 7) / 8
	if pred == 2 {
		if bpc != 8 {
			return nil, fmt.Errorf("TIFF predictor with %d bits", bpc)
		}
		out := append([]byte(nil), data...)
		for r := 0; r+rowLen <= len(out); r += rowLen {
			for i := bpp; i < rowLen; i++ {
				out[r+i] += out[r+i-bpp]
			}
		}
		return out, nil
	}
	out := make([]byte, 0, len(data)/(rowLen+1)*rowLen)
	prev := make([]byte, rowLen)
	for r := 0; r+rowLen+1 <= len(data); r += rowLen + 1 {
		ft := data[r]
		row := append([]byte(nil), data[r+1:r+1+rowLen]...)
		for i := range row {
			var a, b, c byte
			if i >= bpp {
				a = row[i-bpp]
				c = prev[i-bpp]
			}
			b = prev[i]
			switch ft {
			case 1:
				row[i] += a
			case 2:
				row[i] += b
			case 3:
				row[i] += byte((int(a) + int(b)) / 2)
			case 4:
				row[i] += paeth(a, b, c)
			}
		}
		out = append(out, row...)
		prev = row
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Pages returns the page dictionaries in order, with inherited attributes (MediaBox, Resources,
// CropBox, Rotate) copied down from the page tree.
func (d *Document) Pages() []Dict {
	root := d.Dict(d.Trailer["Root"])
	var pages []Dict
	var walk func(o Object, inherited Dict, depth int)
	walk = func(o Object, inherited Dict, depth int) {
		node := d.Dict(o)
		if node == nil || depth > 64 {
			return
		}
		inh := Dict{}
		for k, v := range inherited {
			inh[k] = v
		}
		for _, k := range []Name{"MediaBox", "Resources", "CropBox", "Rotate"} {
			if v, ok := node[k]; ok {
				inh[k] = v
			}
		}
		if node["Type"] == Name("Pages") || node["Kids"] != nil {
			for _, kid := range asArray(d.Resolve(node["Kids"])) {
				walk(kid, inh, depth+1)
			}
			return
		}
		page := Dict{}
		for k, v := range inh {
			page[k] = v
		}
		for k, v := range node {
			page[k] = v
		}
		pages = append(pages, page)
	}
	walk(root["Pages"], nil, 0)
	return pages
}

// Contents returns a page's content stream data, concatenated if it's an array.
func (d *Document) Contents(page Dict) ([]byte, error) {
	var out []byte
	for _, c := range asArray(d.Resolve(page["Contents"])) {
		s, ok := d.Resolve(c).(*Stream)
		if !ok {
			continue
		}
		data, err := d.Decode(s)
		if err != nil {
			return nil, err
		}
		out = append(out, data...)
		out = append(out, '\n')
	}
	return out, nil
}
