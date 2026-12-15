package pdfnorm

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/pdfread"
)

// font decodes shown strings to text for one font resource.
type font struct {
	name     string // BaseFont without the subset prefix
	twoByte  bool
	toUni    map[uint32]string
	encoding [256]rune
	desc     string // stable description of the font object, for the font list
}

// winAnsi maps WinAnsiEncoding bytes 0x80–0x9F; the rest is Latin-1.
var winAnsi = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x88: 'ˆ',
	0x89: '‰', 0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž', 0x91: '‘', 0x92: '’', 0x93: '“',
	0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—', 0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›',
	0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ',
}

// glyphNames covers glyph names that Cpdf writes in /Differences.
var glyphNames = map[string]rune{
	"space": ' ', "bullet": '•', "Euro": '€', "quotesinglbase": '‚', "florin": 'ƒ',
	"quotedblbase": '„', "ellipsis": '…', "dagger": '†', "daggerdbl": '‡', "circumflex": 'ˆ',
	"perthousand": '‰', "Scaron": 'Š', "guilsinglleft": '‹', "OE": 'Œ', "Zcaron": 'Ž',
	"quoteleft": '‘', "quoteright": '’', "quotedblleft": '“', "quotedblright": '”',
	"endash": '–', "emdash": '—', "tilde": '˜', "trademark": '™', "scaron": 'š',
	"guilsinglright": '›', "oe": 'œ', "zcaron": 'ž', "Ydieresis": 'Ÿ', "dotlessi": 'ı',
	"lslash": 'ł', "Lslash": 'Ł', "fi": 'ﬁ', "fl": 'ﬂ',
}

func stripSubset(s string) string {
	if len(s) > 7 && s[6] == '+' && strings.ToUpper(s[:6]) == s[:6] {
		return s[7:]
	}
	return s
}

func loadFont(doc *pdfread.Document, o pdfread.Object) *font {
	d := doc.Dict(o)
	f := &font{toUni: map[uint32]string{}}
	for i := range f.encoding {
		f.encoding[i] = rune(i)
	}
	for b, r := range winAnsi {
		f.encoding[b] = r
	}
	base, _ := doc.Resolve(d["BaseFont"]).(pdfread.Name)
	f.name = stripSubset(string(base))
	subtype, _ := doc.Resolve(d["Subtype"]).(pdfread.Name)
	f.twoByte = subtype == "Type0"

	switch e := doc.Resolve(d["Encoding"]).(type) {
	case pdfread.Dict:
		if diffs, ok := doc.Resolve(e["Differences"]).(pdfread.Array); ok {
			code := 0
			for _, x := range diffs {
				switch v := doc.Resolve(x).(type) {
				case int64:
					code = int(v)
				case pdfread.Name:
					if code >= 0 && code < 256 {
						if r, ok := glyphNames[string(v)]; ok {
							f.encoding[code] = r
						} else if len(v) == 7 && strings.HasPrefix(string(v), "uni") {
							var u uint32
							fmt.Sscanf(string(v[3:]), "%04X", &u)
							f.encoding[code] = rune(u)
						}
					}
					code++
				}
			}
		}
	}
	if s, ok := doc.Resolve(d["ToUnicode"]).(*pdfread.Stream); ok {
		if data, err := doc.Decode(s); err == nil {
			parseCMap(data, f.toUni)
		}
	}
	f.desc = describeFont(doc, d, subtype)
	return f
}

// decode turns a shown string into text.
func (f *font) decode(s []byte) string {
	var b strings.Builder
	if f.twoByte {
		for i := 0; i+1 < len(s); i += 2 {
			code := uint32(s[i])<<8 | uint32(s[i+1])
			if u, ok := f.toUni[code]; ok {
				b.WriteString(u)
			} else {
				fmt.Fprintf(&b, "<%04X>", code)
			}
		}
		return b.String()
	}
	for _, c := range s {
		if u, ok := f.toUni[uint32(c)]; ok {
			b.WriteString(u)
		} else {
			b.WriteRune(f.encoding[c])
		}
	}
	return b.String()
}

// parseCMap reads bfchar and bfrange entries of a ToUnicode CMap.
func parseCMap(data []byte, out map[uint32]string) {
	ops, _ := pdfread.ParseContent(data)
	// ParseContent treats the CMap's keywords as operators; operands carry the entries
	for _, op := range ops {
		switch op.Operator {
		case "endbfchar":
			for i := 0; i+1 < len(op.Operands); i += 2 {
				src, _ := op.Operands[i].(pdfread.String)
				dst, _ := op.Operands[i+1].(pdfread.String)
				out[codeOf(src)] = utf16Text(dst)
			}
		case "endbfrange":
			for i := 0; i+2 < len(op.Operands); i += 3 {
				lo, _ := op.Operands[i].(pdfread.String)
				hi, _ := op.Operands[i+1].(pdfread.String)
				a, b := codeOf(lo), codeOf(hi)
				switch dst := op.Operands[i+2].(type) {
				case pdfread.String:
					base := []rune(utf16Text(dst))
					for c := a; c <= b && c-a < 65536; c++ {
						if len(base) > 0 {
							r := append([]rune(nil), base...)
							r[len(r)-1] += rune(c - a)
							out[c] = string(r)
						}
					}
				case pdfread.Array:
					for j, x := range dst {
						if s, ok := x.(pdfread.String); ok {
							out[a+uint32(j)] = utf16Text(s)
						}
					}
				}
			}
		}
	}
}

func codeOf(s []byte) uint32 {
	var c uint32
	for _, b := range s {
		c = c<<8 | uint32(b)
	}
	return c
}

func utf16Text(s []byte) string {
	var rs []rune
	for i := 0; i+1 < len(s); i += 2 {
		u := rune(s[i])<<8 | rune(s[i+1])
		if u >= 0xD800 && u < 0xDC00 && i+3 < len(s) {
			lo := rune(s[i+2])<<8 | rune(s[i+3])
			u = 0x10000 + (u-0xD800)<<10 + (lo - 0xDC00)
			i += 2
		}
		rs = append(rs, u)
	}
	return string(rs)
}

// describeFont lists what parity cares about in a font: type, encoding, metrics, widths and the
// set of embedded glyphs. Subset tags, object numbers and the font file bytes are left out.
func describeFont(doc *pdfread.Document, d pdfread.Dict, subtype pdfread.Name) string {
	var b strings.Builder
	base, _ := doc.Resolve(d["BaseFont"]).(pdfread.Name)
	fmt.Fprintf(&b, "%s %s", stripSubset(string(base)), subtype)
	if e, ok := doc.Resolve(d["Encoding"]).(pdfread.Name); ok {
		fmt.Fprintf(&b, " enc=%s", e)
	} else if e, ok := doc.Resolve(d["Encoding"]).(pdfread.Dict); ok {
		fmt.Fprintf(&b, " enc=%s", pdfread.Format(resolveDeep(doc, e, 0)))
	}
	for _, k := range []pdfread.Name{"FirstChar", "LastChar", "Widths"} {
		if v, ok := d[k]; ok {
			fmt.Fprintf(&b, " %s=%s", k, pdfread.Format(resolveDeep(doc, v, 0)))
		}
	}
	fd := doc.Dict(d["FontDescriptor"])
	if subtype == "Type0" {
		if kids, ok := doc.Resolve(d["DescendantFonts"]).(pdfread.Array); ok && len(kids) > 0 {
			cid := doc.Dict(kids[0])
			st, _ := doc.Resolve(cid["Subtype"]).(pdfread.Name)
			fmt.Fprintf(&b, " cid=%s", st)
			for _, k := range []pdfread.Name{"DW", "W", "CIDSystemInfo"} {
				if v, ok := cid[k]; ok {
					fmt.Fprintf(&b, " %s=%s", k, pdfread.Format(resolveDeep(doc, v, 0)))
				}
			}
			if s, ok := doc.Resolve(cid["CIDToGIDMap"]).(*pdfread.Stream); ok {
				if data, err := doc.Decode(s); err == nil {
					fmt.Fprintf(&b, " CIDToGIDMap=%s", shortHash(data))
				}
			}
			fd = doc.Dict(cid["FontDescriptor"])
		}
	}
	if fd != nil {
		for _, k := range []pdfread.Name{"Flags", "FontBBox", "ItalicAngle", "Ascent", "Descent", "CapHeight", "StemV", "MissingWidth", "XHeight", "Leading", "AvgWidth", "MaxWidth"} {
			if v, ok := fd[k]; ok {
				fmt.Fprintf(&b, " %s=%s", k, pdfread.Format(resolveDeep(doc, v, 0)))
			}
		}
		for _, k := range []pdfread.Name{"FontFile", "FontFile2", "FontFile3"} {
			if s, ok := doc.Resolve(fd[k]).(*pdfread.Stream); ok {
				data, err := doc.Decode(s)
				if err != nil {
					fmt.Fprintf(&b, " %s=undecodable", k)
					continue
				}
				if k == "FontFile2" {
					fmt.Fprintf(&b, " %s=%s", k, glyphSet(data))
				} else {
					fmt.Fprintf(&b, " %s=%d bytes", k, len(data))
				}
			}
		}
	}
	return b.String()
}

// glyphSet summarises a TrueType font by its glyph count and the IDs of non-empty glyphs.
func glyphSet(data []byte) string {
	tables := map[string][]byte{}
	if len(data) < 12 {
		return "invalid"
	}
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < n; i++ {
		rec := 12 + i*16
		if rec+16 > len(data) {
			return "invalid"
		}
		tag := string(data[rec : rec+4])
		off := int(binary.BigEndian.Uint32(data[rec+8:]))
		length := int(binary.BigEndian.Uint32(data[rec+12:]))
		if off+length <= len(data) {
			tables[tag] = data[off : off+length]
		}
	}
	head, maxp, loca := tables["head"], tables["maxp"], tables["loca"]
	if len(head) < 54 || len(maxp) < 6 {
		return "no head/maxp"
	}
	numGlyphs := int(binary.BigEndian.Uint16(maxp[4:]))
	long := binary.BigEndian.Uint16(head[50:]) == 1
	offset := func(i int) int {
		if long {
			if 4*i+4 > len(loca) {
				return -1
			}
			return int(binary.BigEndian.Uint32(loca[4*i:]))
		}
		if 2*i+2 > len(loca) {
			return -1
		}
		return int(binary.BigEndian.Uint16(loca[2*i:])) * 2
	}
	var ids []string
	for g := 0; g < numGlyphs; g++ {
		a, b := offset(g), offset(g+1)
		if a >= 0 && b > a {
			ids = append(ids, fmt.Sprint(g))
		}
	}
	return fmt.Sprintf("glyphs=%d nonempty=%s", numGlyphs, shortHash([]byte(strings.Join(ids, ","))))
}

func shortHash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:6])
}

// resolveDeep replaces references inside o with their objects, for stable printing.
func resolveDeep(doc *pdfread.Document, o pdfread.Object, depth int) pdfread.Object {
	if depth > 8 {
		return o
	}
	o = doc.Resolve(o)
	switch v := o.(type) {
	case pdfread.Array:
		out := make(pdfread.Array, len(v))
		for i, e := range v {
			out[i] = resolveDeep(doc, e, depth+1)
		}
		return out
	case pdfread.Dict:
		out := pdfread.Dict{}
		for k, e := range v {
			if k == "Parent" || k == "P" {
				continue
			}
			out[k] = resolveDeep(doc, e, depth+1)
		}
		return out
	case *pdfread.Stream:
		data, err := doc.Decode(v)
		if err != nil {
			data = v.Raw
		}
		return pdfread.Name("stream:" + shortHash(data))
	}
	return o
}
