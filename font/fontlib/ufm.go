package fontlib

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// nameIDCodes are name::$nameIdCodes, the UFM keys of the name records.
var nameIDCodes = map[int]string{
	0: "Copyright", 1: "FontName", 2: "FontSubfamily", 3: "UniqueID", 4: "FullName", 5: "Version",
	6: "PostScriptName", 7: "Trademark", 8: "Manufacturer", 9: "Designer", 10: "Description",
	11: "FontVendorURL", 12: "FontDesignerURL", 13: "LicenseDescription", 14: "LicenseURL",
	16: "PreferredFamily", 17: "PreferredSubfamily", 18: "CompatibleFullName", 19: "SampleText",
}

// phpNum formats a float as PHP's string conversion does for the values a UFM holds.
func phpNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		if v == 0 && math.Signbit(v) {
			return "-0"
		}
		return strconv.FormatInt(int64(v), 10)
	}
	s := strconv.FormatFloat(v, 'g', 14, 64)
	f, _ := strconv.ParseFloat(s, 64)
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// postNames returns the glyph names of the post table (formats 1 and 2), in PHP's key order.
func (f *File) postNames() (map[int]string, bool) {
	e, ok := f.table("post")
	if !ok {
		return nil, false
	}
	r := &f.r
	r.seek(e.offset)
	format := r.fixed()
	names := map[int]string{}
	switch format {
	case 1:
		for i, n := range macCharNames {
			names[i] = n
		}
	case 2:
		r.seek(e.offset + 32)
		n := r.u16()
		index := r.u16s(n)
		var pascal []string
		for range n {
			l := r.u8()
			pascal = append(pascal, string(r.read(l)))
		}
		for g, idx := range index {
			if idx < 258 {
				names[g] = macCharNames[idx]
			} else if idx-258 < len(pascal) {
				names[g] = pascal[idx-258]
			}
		}
	}
	return names, true
}

// kernTree is the format 0 kern subtable as php-font-lib keeps it: left glyph, then right glyph, to the value.
type kernTree struct {
	lefts  []int
	rights map[int][]int
	values map[[2]int]int
}

func (f *File) kern() *kernTree {
	e, ok := f.table("kern")
	if !ok {
		return nil
	}
	r := &f.r
	r.seek(e.offset)
	r.u16()
	r.u16()
	r.u16()
	r.u16()
	coverage := r.u16()
	if coverage>>8 != 0 {
		return nil
	}
	nPairs := r.u16()
	r.u16()
	r.u16()
	r.u16()
	t := &kernTree{rights: map[int][]int{}, values: map[[2]int]int{}}
	for range nPairs {
		left, right, value := r.u16(), r.u16(), r.u16()
		if value >= 0x8000 {
			value -= 0x10000
		}
		if _, ok := t.rights[left]; !ok {
			t.lefts = append(t.lefts, left)
			t.rights[left] = nil
		}
		if _, ok := t.values[[2]int{left, right}]; !ok {
			t.rights[left] = append(t.rights[left], right)
		}
		t.values[[2]int{left, right}] = value
	}
	return t
}

// UFM writes the font's metrics as AdobeFontMetrics::write does without an encoding: the .ufm file dompdf
// saves when it installs a TrueType font.
func (f *File) UFM() []byte {
	var b strings.Builder
	line := func(s string) { b.WriteString(s); b.WriteByte('\n') }
	pair := func(k, v string) { line(k + " " + v) }
	norm := func(v int) string { return phpNum(f.NormalizeFUnit(v)) }
	r := &f.r

	line("StartFontMetrics 4.1")
	pair("Notice", "Converted by PHP-font-lib")
	pair("Comment", "https://github.com/dompdf/php-font-lib")
	pair("EncodingScheme", "FontSpecific")
	for _, id := range f.nameIDs {
		code, ok := nameIDCodes[id]
		s := string(decodeUTF16(f.names[id].str))
		if !ok || strings.ContainsAny(s, "\r\n") {
			continue
		}
		pair(code, s)
	}

	var weight, typoAscender, typoDescender, typoLineGap int
	if e, ok := f.table("OS/2"); ok {
		r.seek(e.offset + 4)
		weight = r.u16()
		r.seek(e.offset + 68)
		typoAscender, typoDescender, typoLineGap = r.i16(), r.i16(), r.i16()
	}
	if weight > 400 {
		pair("Weight", "Bold")
	} else {
		pair("Weight", "Medium")
	}
	if e, ok := f.table("post"); ok {
		r.seek(e.offset + 4)
		italic := r.fixed()
		underlinePos, underlineThick := r.i16(), r.i16()
		fixed := r.u32()
		pair("ItalicAngle", phpNum(italic))
		if fixed != 0 {
			pair("IsFixedPitch", "true")
		} else {
			pair("IsFixedPitch", "false")
		}
		pair("UnderlineThickness", norm(underlineThick))
		pair("UnderlinePosition", norm(underlinePos))
	} else {
		pair("ItalicAngle", "")
		pair("IsFixedPitch", "false")
		pair("UnderlineThickness", "0")
		pair("UnderlinePosition", "0")
	}
	hhea, hasHhea := f.table("hhea")
	var ascent, descent, lineGap int
	if hasHhea {
		r.seek(hhea.offset + 4)
		ascent, descent, lineGap = r.i16(), r.i16(), r.i16()
		pair("FontHeightOffset", norm(lineGap))
	} else {
		pair("FontHeightOffset", norm(typoLineGap))
	}

	// php-font-lib checks getData("glyf") (the glyph array) with instanceof glyf, which never holds: CapHeight and
	// XHeight are never written, and the ascender and descender come from hhea
	m := f.UnicodeCharMap()
	if hasHhea {
		pair("Ascender", norm(ascent))
		pair("Descender", norm(descent))
	} else {
		pair("Ascender", norm(typoAscender))
		pair("Descender", phpNum(-math.Abs(f.NormalizeFUnit(typoDescender))))
	}
	if e, ok := f.table("head"); ok {
		r.seek(e.offset + 36)
		x0, y0, x1, y1 := r.i16(), r.i16(), r.i16(), r.i16()
		line("FontBBox " + norm(x0) + " " + norm(y0) + " " + norm(x1) + " " + norm(y1))
	}

	if m != nil && len(m.Keys) > 0 {
		names, _ := f.postNames()
		line("StartCharMetrics " + strconv.Itoa(len(f.hmtx)))
		for _, c := range m.Keys {
			g := m.Vals[c]
			w, ok := f.AdvanceWidth(g)
			if !ok {
				w, _ = f.AdvanceWidth(0)
			}
			name, ok := names[g]
			if !ok {
				name = fmt.Sprintf("uni%04x", c)
			}
			line("U " + strconv.Itoa(c) + " ; WX " + norm(w) + " ; N " + name + " ; G " + strconv.Itoa(g))
		}
		line("EndCharMetrics")

		if t := f.kern(); t != nil {
			total := 0
			for _, l := range t.lefts {
				total += len(t.rights[l])
			}
			line("StartKernData ")
			line("StartKernPairs " + strconv.Itoa(total))
			// The tree is keyed by glyph IDs but looked up as character codes, as php-font-lib does
			for _, left := range t.lefts {
				lg, ok := m.Vals[left]
				if !ok {
					continue
				}
				leftName, ok := names[lg]
				if !ok {
					continue
				}
				line("")
				for _, right := range t.rights[left] {
					rg, ok := m.Vals[right]
					if !ok {
						continue
					}
					rightName, ok := names[rg]
					if !ok {
						continue
					}
					pair("KPX", leftName+" "+rightName+" "+strconv.Itoa(t.values[[2]int{left, right}]))
				}
			}
			line("EndKernPairs")
			line("EndKernData")
		}
	}
	line("EndFontMetrics")
	return []byte(b.String())
}
