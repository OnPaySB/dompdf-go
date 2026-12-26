package fontlib

import (
	"math"
	"sort"
	"unicode/utf16"
)

// Encode is File::encode on a new file: the tables Cpdf keeps, in php-font-lib's order, plus extra tags (Cpdf
// passes "OS/2").
func (f *File) Encode(extra ...string) []byte {
	tags := append([]string{"head", "hhea", "cmap", "hmtx", "maxp", "glyf", "loca", "name", "post", "cvt ", "fpgm", "prep"}, extra...)
	var entries []entry
	seen := map[string]bool{}
	for _, t := range tags {
		if e, ok := f.table(t); ok {
			if seen[t] {
				continue
			}
			seen[t] = true
			entries = append(entries, e)
		}
	}
	w := &writer{}
	n := len(entries)
	exponent := math.Floor(math.Log2(float64(n)))
	if n == 0 {
		exponent = math.Inf(-1)
	}
	power := math.Pow(2, exponent)
	searchRange := int(power * 16)
	w.u32(f.format)
	w.u16(n)
	w.u16(searchRange)
	w.u16(int(math.Log2(power)))
	w.u16(n*16 - searchRange)

	dirOffset := w.pos
	w.seek(dirOffset + n*16)
	for i, e := range entries {
		entryOffset := dirOffset + i*16
		tableOffset := w.pos
		length := f.encodeTable(w, e)
		w.seek(tableOffset + length)
		pad := 0
		if m := length % 4; m != 0 {
			pad = 4 - m
			w.write(make([]byte, pad))
		}
		w.seek(tableOffset)
		data := w.read(length)
		w.seek(entryOffset)
		w.write([]byte(e.tag))
		w.u32(checksum(data))
		w.u32(tableOffset)
		w.u32(length)
		w.seek(tableOffset + length + pad)
	}
	return w.buf
}

// checksum is DirectoryEntry::computeChecksum: the sum of the big-endian words, zero-padded.
func checksum(b []byte) int {
	sum := 0
	for i := 0; i < len(b); i += 4 {
		var v int
		for j := range 4 {
			v <<= 8
			if i+j < len(b) {
				v |= int(b[i+j])
			}
		}
		sum += v
	}
	return sum
}

func (f *File) encodeTable(w *writer, e entry) int {
	r := &f.r
	switch e.tag {
	case "head":
		r.seek(e.offset)
		l := w.fixed(r.fixed()) + w.fixed(r.fixed())
		r.u32()
		l += w.u32(0) // checkSumAdjustment
		l += w.write(pad(r.read(8), 8))
		for range 2 { // created, modified: the high word is dropped
			r.u32()
			l += w.u32(0) + w.u32(r.u32())
		}
		return l + w.write(pad(r.read(18), 18))
	case "hhea":
		r.seek(e.offset)
		l := w.fixed(r.fixed())
		l += w.write(pad(r.read(30), 30))
		return l + w.u16(len(f.getSubset()))
	case "maxp":
		r.seek(e.offset)
		l := w.fixed(r.fixed())
		r.u16()
		l += w.u16(len(f.getSubset()))
		f.numGlyphsOut = len(f.getSubset())
		return l + w.write(pad(r.read(26), 26))
	case "OS/2":
		r.seek(e.offset)
		return w.write(pad(r.read(78), 78))
	case "post":
		r.seek(e.offset)
		r.fixed()
		l := w.fixed(3)
		l += w.fixed(r.fixed())
		return l + w.write(pad(r.read(24), 24))
	case "cvt ", "fpgm", "prep":
		r.seek(e.offset)
		return w.write(r.read(e.length))
	case "hmtx":
		l := 0
		for _, gid := range f.getSubset() {
			var m [2]int
			if gid >= 0 && gid < len(f.hmtx) {
				m = f.hmtx[gid]
			}
			l += w.u16(m[0]) + w.u16(m[1])
		}
		return l
	case "glyf":
		return f.encodeGlyf(w)
	case "loca":
		l := 0
		n := f.numGlyphs
		if f.numGlyphsOut >= 0 {
			n = f.numGlyphsOut
		}
		for i := 0; i <= n; i++ {
			loca := f.locaOut
			if loca == nil {
				loca = f.loca
			}
			v := 0
			if i < len(loca) {
				v = loca[i]
			}
			switch f.indexToLocFormat {
			case 0:
				l += w.u16(v / 2)
			case 1:
				l += w.u32(v)
			}
		}
		return l
	case "name":
		return f.encodeName(w)
	case "cmap":
		return f.encodeCmap(w)
	}
	return 0
}

// pad returns b with zeros up to n bytes, for fields read past the end of the file.
func pad(b []byte, n int) []byte {
	if len(b) >= n {
		return b
	}
	return append(append([]byte(nil), b...), make([]byte, n-len(b))...)
}

func (f *File) encodeGlyf(w *writer) int {
	subset := f.getSubset()
	newGID := make(map[int]int, len(subset))
	for i := len(subset) - 1; i >= 0; i-- {
		newGID[subset[i]] = i
	}
	f.locaOut = []int{}
	length := 0
	for _, gid := range subset {
		f.locaOut = append(f.locaOut, length)
		var bytes int
		if gid >= 0 && gid < len(f.glyphs) {
			g := &f.glyphs[gid]
			if g.composite && g.parsed {
				bytes = encodeComposite(w, g, newGID)
			} else if length <= 4*len(f.r.data) {
				// Padding adds a little to the size of the font, only overlapping glyphs add this much
				bytes = w.write(g.raw)
			}
		}
		p := 0
		if m := bytes % 4; m != 0 {
			p = 4 - m
			w.write(make([]byte, p))
		}
		length += bytes + p
	}
	f.locaOut = append(f.locaOut, length)
	return length
}

// encodeComposite is OutlineComposite::encode: flags rebuilt from the components, glyph IDs mapped to the subset.
func encodeComposite(w *writer, g *glyph, newGID map[int]int) int {
	size := w.u16(-1) + w.u16(g.xMin) + w.u16(g.yMin) + w.u16(g.xMax) + w.u16(g.yMax)
	var last component
	for i, c := range g.components {
		flags := 0
		if !c.hasPoints {
			flags |= 0x0002
			if math.Abs(c.e) > 0x7F || math.Abs(c.f) > 0x7F {
				flags |= 0x0001
			}
		} else if c.pointComponent > 0xFF || c.pointCompound > 0xFF {
			flags |= 0x0001
		}
		if c.b == 0 && c.c == 0 {
			if c.a == c.d {
				if c.a != 1 {
					flags |= 0x0008
				}
			} else {
				flags |= 0x0040
			}
		} else {
			flags |= 0x0080
		}
		if i < len(g.components)-1 {
			flags |= 0x0020
		} else if c.instructions != nil {
			flags |= 0x0100
		}
		size += w.u16(flags)
		size += w.u16(newGID[c.glyphIndex])
		if flags&0x0001 != 0 {
			if flags&0x0002 != 0 {
				size += w.u16(int(c.e)) + w.u16(int(c.f))
			} else {
				size += w.u16(c.pointCompound) + w.u16(c.pointComponent)
			}
		} else if flags&0x0002 != 0 {
			size += w.u8(int(c.e)) + w.u8(int(c.f))
		} else {
			size += w.u8(c.pointCompound) + w.u8(c.pointComponent)
		}
		switch {
		case flags&0x0008 != 0:
			size += w.u16(int(c.a))
		case flags&0x0040 != 0:
			size += w.u16(int(c.a)) + w.u16(int(c.d))
		case flags&0x0080 != 0:
			size += w.u16(int(c.a)) + w.u16(int(c.b)) + w.u16(int(c.c)) + w.u16(int(c.d))
		}
		last = c
	}
	if last.instructions != nil {
		size += w.write(last.instructions)
	}
	return size
}

// encodeUTF16 is mb_convert_encoding($s, "UTF-16", "UTF-8"): big-endian, no BOM.
func encodeUTF16(s []rune) []byte {
	out := make([]byte, 0, len(s)*2)
	for _, u := range utf16.Encode(s) {
		out = append(out, byte(u>>8), byte(u))
	}
	return out
}

func (f *File) encodeName(w *writer) int {
	count := len(f.nameIDs)
	l := w.u16(f.nameFmt) + w.u16(count) + w.u16(6+count*12)
	strs := make([][]byte, count)
	offset := 0
	for i, id := range f.nameIDs {
		rec := f.names[id]
		strs[i] = encodeUTF16(decodeUTF16(rec.str))
		l += w.u16(3) + w.u16(1) + w.u16(rec.languageID) + w.u16(rec.nameID) + w.u16(len(strs[i])) + w.u16(offset)
		offset += len(strs[i])
	}
	for _, s := range strs {
		l += w.write(s)
	}
	return l
}

// encodeCmap is cmap::_encode: one Windows Unicode BMP subtable in format 4, without glyph ranges.
func (f *File) encodeCmap(w *writer) int {
	subset := f.getSubset()
	newGID := make(map[int]int, len(subset))
	for i := len(subset) - 1; i >= 0; i-- {
		newGID[subset[i]] = i
	}
	type pair struct{ code, gid int }
	var codes []pair
	if m := f.UnicodeCharMap(); m != nil {
		for _, c := range m.Keys {
			if g, ok := newGID[m.Vals[c]]; ok {
				codes = append(codes, pair{c, g})
			}
		}
	}
	sort.Slice(codes, func(i, j int) bool { return codes[i].code < codes[j].code })

	var segments [][]pair
	prevCode, prevGid := 0xFFFF, 0xFFFF
	for _, p := range codes {
		if prevCode+1 != p.code || prevGid+1 != p.gid {
			segments = append(segments, nil)
		}
		segments[len(segments)-1] = append(segments[len(segments)-1], p)
		prevCode, prevGid = p.code, p.gid
	}
	segments = append(segments, []pair{{0xFFFF, 0}})
	var startCode, endCode, idDelta []int
	for _, s := range segments {
		startCode = append(startCode, s[0].code)
		endCode = append(endCode, s[len(s)-1].code)
		idDelta = append(idDelta, s[0].gid-s[0].code)
	}
	segCount := len(startCode)
	searchRange, entrySelector := 1, 0
	for searchRange*2 <= segCount {
		searchRange *= 2
		entrySelector++
	}
	searchRange *= 2
	rangeShift := segCount*2 - searchRange

	l := w.u16(0) + w.u16(1)
	headers := w.pos
	l += w.write(make([]byte, 8))
	before := l
	offset := l
	l += w.u16(4)
	subheader := w.pos
	l += w.u16(0) + w.u16(0) + w.u16(segCount*2) + w.u16(searchRange) + w.u16(entrySelector) + w.u16(rangeShift)
	for _, v := range endCode {
		l += w.u16(v)
	}
	l += w.u16(0)
	for _, v := range startCode {
		l += w.u16(v)
	}
	for _, v := range idDelta {
		l += w.u16(v)
	}
	for range segCount {
		l += w.u16(0)
	}
	for i := 0; i < segCount && i < len(codes); i++ {
		l += w.u16(codes[i].gid)
	}
	after := w.pos
	w.seek(subheader)
	w.u16(l - before)
	w.seek(after)
	w.seek(headers)
	w.u16(3)
	w.u16(1)
	w.u32(offset)
	return l
}
