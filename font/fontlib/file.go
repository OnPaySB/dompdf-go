package fontlib

import (
	"errors"
	"math"
	"sort"
	"unicode/utf16"
)

// entry is a table directory entry.
type entry struct {
	tag                      string
	checksum, offset, length int
}

// GlyphMap maps character codes to glyph IDs, keeping the order PHP's array had.
type GlyphMap struct {
	Keys []int
	Vals map[int]int
}

func newGlyphMap() *GlyphMap { return &GlyphMap{Vals: map[int]int{}} }

func (m *GlyphMap) set(k, v int) {
	if _, ok := m.Vals[k]; !ok {
		m.Keys = append(m.Keys, k)
	}
	m.Vals[k] = v
}

type cmapSubtable struct {
	platformID, specificID, offset, format int
	glyphs                                 *GlyphMap
}

type nameRecord struct {
	platformID, specificID, languageID, nameID int
	str                                        []rune
}

type component struct {
	glyphIndex                    int
	a, b, c, d, e, f              float64
	pointCompound, pointComponent int
	hasPoints                     bool
	instructions                  []byte
}

type glyph struct {
	offset, size int
	composite    bool
	parsed       bool
	xMin, yMin   int
	xMax, yMax   int
	components   []component
	raw          []byte
}

// File is a parsed TrueType font.
type File struct {
	r      reader
	format int
	dir    []entry
	dirIdx map[string]int

	unitsPerEm       int
	indexToLocFormat int
	numGlyphs        int
	numLongHorMetric int

	hmtx      [][2]int
	loca      []int
	glyphs    []glyph
	cmap      []cmapSubtable
	nameFmt   int
	nameIDs   []int
	names     map[int]nameRecord
	subset    []int
	glyphsAll []int

	// Set while encoding: maxp.numGlyphs and the loca offsets of the new file
	numGlyphsOut int
	locaOut      []int
}

// Parse reads a TrueType font as Font::load and File::parse do.
func Parse(data []byte) (*File, error) {
	if len(data) < 12 {
		return nil, errors.New("fontlib: file too short")
	}
	switch string(data[:4]) {
	case "\x00\x01\x00\x00", "true", "typ1":
	default:
		return nil, errors.New("fontlib: not a TrueType font")
	}
	f := &File{r: reader{data: data}, dirIdx: map[string]int{}, numGlyphsOut: -1}
	r := &f.r
	f.format = r.u32()
	numTables := r.u16()
	r.u16()
	r.u16()
	r.u16()
	for range numTables {
		e := entry{tag: string(r.read(4))}
		e.checksum = r.u32()
		e.offset = r.u32()
		e.length = r.u32()
		if i, ok := f.dirIdx[e.tag]; ok {
			f.dir[i] = e
		} else {
			f.dirIdx[e.tag] = len(f.dir)
			f.dir = append(f.dir, e)
		}
	}

	if e, ok := f.table("head"); ok {
		r.seek(e.offset + 18)
		f.unitsPerEm = r.u16()
		r.seek(e.offset + 50)
		f.indexToLocFormat = r.i16()
	}
	if e, ok := f.table("hhea"); ok {
		r.seek(e.offset + 34)
		f.numLongHorMetric = r.u16()
	}
	if e, ok := f.table("maxp"); ok {
		r.seek(e.offset + 4)
		f.numGlyphs = r.u16()
	}
	if e, ok := f.table("hmtx"); ok {
		f.parseHmtx(e)
	}
	if e, ok := f.table("loca"); ok {
		f.parseLoca(e)
	}
	if e, ok := f.table("glyf"); ok {
		f.parseGlyf(e)
	}
	if e, ok := f.table("cmap"); ok {
		f.parseCmap(e)
	}
	if e, ok := f.table("name"); ok {
		f.parseName(e)
	}
	return f, nil
}

func (f *File) table(tag string) (entry, bool) {
	i, ok := f.dirIdx[tag]
	if !ok {
		return entry{}, false
	}
	return f.dir[i], true
}

// UnitsPerEm returns head.unitsPerEm.
func (f *File) UnitsPerEm() int { return f.unitsPerEm }

// NormalizeFUnit is File::normalizeFUnit with the default base of 1000.
func (f *File) NormalizeFUnit(v int) float64 {
	return math.Round(float64(v) * (1000 / float64(f.unitsPerEm)))
}

// AdvanceWidth returns the hmtx advance of a glyph, and whether the glyph has metrics.
func (f *File) AdvanceWidth(gid int) (int, bool) {
	if gid < 0 || gid >= len(f.hmtx) {
		return 0, false
	}
	return f.hmtx[gid][0], true
}

func (f *File) parseHmtx(e entry) {
	r := &f.r
	r.seek(e.offset)
	n := f.numLongHorMetric
	metrics := r.u16s(n * 2)
	data := make([][2]int, 0, max(n, f.numGlyphs))
	for gid := range n {
		data = append(data, [2]int{metrics[gid*2], metrics[gid*2+1]})
	}
	if n < f.numGlyphs {
		last := 0
		if len(data) > 0 {
			last = data[len(data)-1][0]
		}
		left := r.u16s(f.numGlyphs - n)
		for _, lsb := range left {
			data = append(data, [2]int{last, lsb})
		}
	}
	f.hmtx = data
}

func (f *File) parseLoca(e entry) {
	r := &f.r
	r.seek(e.offset)
	n := f.numGlyphs
	switch f.indexToLocFormat {
	case 0:
		f.loca = make([]int, n+1)
		for i := range f.loca {
			f.loca[i] = r.u16() * 2
		}
	case 1:
		f.loca = make([]int, n+1)
		for i := range f.loca {
			f.loca[i] = r.u32()
		}
	}
}

func (f *File) parseGlyf(e entry) {
	r := &f.r
	if len(f.loca) == 0 {
		return
	}
	f.glyphs = make([]glyph, len(f.loca)-1)
	for gid := range f.glyphs {
		g := &f.glyphs[gid]
		g.offset = e.offset + f.loca[gid]
		g.size = f.loca[gid+1] - f.loca[gid]
		r.seek(g.offset)
		if g.size != 0 && r.i16() <= -1 {
			g.composite = true
		}
		r.seek(g.offset)
		g.raw = r.read(g.size)
	}
}

// parseComposite is OutlineComposite::parseData.
func (f *File) parseComposite(g *glyph) {
	r := &f.r
	r.seek(g.offset)
	r.i16()
	g.xMin, g.yMin, g.xMax, g.yMax = r.i16(), r.i16(), r.i16(), r.i16()
	var flags int
	for {
		flags = r.u16()
		c := component{glyphIndex: r.u16(), a: 1, d: 1}
		if flags&0x0001 != 0 {
			if flags&0x0002 != 0 {
				c.e, c.f = float64(r.i16()), float64(r.i16())
			} else {
				c.pointCompound, c.pointComponent, c.hasPoints = r.u16(), r.u16(), true
			}
		} else if flags&0x0002 != 0 {
			c.e, c.f = float64(r.i8()), float64(r.i8())
		} else {
			c.pointCompound, c.pointComponent, c.hasPoints = r.u8(), r.u8(), true
		}
		switch {
		case flags&0x0008 != 0:
			c.a = float64(r.i16())
			c.d = c.a
		case flags&0x0040 != 0:
			c.a, c.d = float64(r.i16()), float64(r.i16())
		case flags&0x0080 != 0:
			c.a, c.b, c.c, c.d = float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
		}
		g.components = append(g.components, c)
		if flags&0x0020 == 0 {
			break
		}
	}
	if flags&0x0100 != 0 {
		n := r.u16()
		instr := append([]byte{byte(n >> 8), byte(n)}, r.read(n)...)
		g.components[len(g.components)-1].instructions = instr
	}
	g.parsed = true
}

// glyphIDs is getGlyphIDs: the components of a composite glyph, recursively.
func (f *File) glyphIDs(gid int, out []int) []int {
	if gid < 0 || gid >= len(f.glyphs) {
		return out
	}
	g := &f.glyphs[gid]
	if !g.composite {
		return out
	}
	if len(g.components) == 0 {
		f.parseComposite(g)
	}
	for _, c := range g.components {
		out = append(out, c.glyphIndex)
		if c.glyphIndex != gid {
			out = f.glyphIDs(c.glyphIndex, out)
		}
	}
	return out
}

func (f *File) parseCmap(e entry) {
	r := &f.r
	r.seek(e.offset)
	r.u16()
	n := r.u16()
	subs := make([]cmapSubtable, n)
	for i := range subs {
		subs[i] = cmapSubtable{platformID: r.u16(), specificID: r.u16(), offset: r.u32()}
	}
	for i := range subs {
		s := &subs[i]
		r.seek(e.offset + s.offset)
		s.format = r.u16()
		switch s.format {
		case 0, 6, 8, 10, 13, 14:
			s.format = -1 // dropped
		case 4:
			f.parseCmap4(s)
		case 12:
			r.u16()
			r.u32()
			r.u32()
			ngroups := r.u32()
			m := newGlyphMap()
			for range ngroups {
				start, end, gid := r.u32(), r.u32(), r.u32()
				for c := start; c <= end; c++ {
					m.set(c, gid)
					gid++
				}
			}
			s.glyphs = m
		}
	}
	for _, s := range subs {
		if s.format != -1 {
			f.cmap = append(f.cmap, s)
		}
	}
}

// parseCmap4 reads a format 4 subtable; the reader is past the format.
func (f *File) parseCmap4(s *cmapSubtable) {
	r := &f.r
	r.u16() // length
	r.u16() // language
	segCount := r.u16() / 2
	r.u16()
	r.u16()
	r.u16()
	endCode := r.u16s(segCount)
	r.u16()
	startCode := r.u16s(segCount)
	idDelta := r.i16s(segCount)
	roStart := r.pos
	idRangeOffset := r.u16s(segCount)
	m := newGlyphMap()
	for i := range segCount {
		c1, c2, d, ro := startCode[i], endCode[i], idDelta[i], idRangeOffset[i]
		for c := c1; c <= c2; c++ {
			if c == 0xFFFF {
				continue
			}
			var gid int
			if ro == 0 {
				gid = (c + d) & 0xFFFF
			} else {
				r.seek(roStart + 2*i + (c-c1)*2 + ro)
				gid = r.u16()
				if gid != 0 {
					gid = (gid + d) & 0xFFFF
				}
			}
			m.set(c, gid)
		}
	}
	s.glyphs = m
}

// UnicodeCharMap is getUnicodeCharMap: the first Unicode (platform 0) or Windows Unicode BMP (3, 1) subtable.
func (f *File) UnicodeCharMap() *GlyphMap {
	for _, s := range f.cmap {
		if s.platformID == 0 || s.platformID == 3 && s.specificID == 1 {
			if s.glyphs == nil {
				return newGlyphMap()
			}
			return s.glyphs
		}
	}
	return nil
}

func (f *File) parseName(e entry) {
	r := &f.r
	r.seek(e.offset)
	f.nameFmt = r.u16()
	count := r.u16()
	stringOffset := r.u16()
	type rec struct {
		nameRecord
		length, offset int
	}
	recs := make([]rec, count)
	for i := range recs {
		recs[i].platformID, recs[i].specificID, recs[i].languageID = r.u16(), r.u16(), r.u16()
		recs[i].nameID, recs[i].length, recs[i].offset = r.u16(), r.u16(), r.u16()
	}
	f.names = map[int]nameRecord{}
	for _, rc := range recs {
		r.seek(e.offset + stringOffset + rc.offset)
		rc.str = decodeUTF16(r.read(rc.length))
		if _, ok := f.names[rc.nameID]; !ok {
			f.nameIDs = append(f.nameIDs, rc.nameID)
		}
		f.names[rc.nameID] = rc.nameRecord
	}
}

// decodeUTF16 is mb_convert_encoding($s, "UTF-8", "UTF-16") followed by removing NULs: big-endian unless a BOM
// says otherwise, and '?' for unpaired surrogates and a trailing odd byte.
func decodeUTF16(b []byte) []rune {
	le := false
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFE && b[1] == 0xFF:
			b = b[2:]
		case b[0] == 0xFF && b[1] == 0xFE:
			b, le = b[2:], true
		}
	}
	unit := func(i int) uint16 {
		if le {
			return uint16(b[i+1])<<8 | uint16(b[i])
		}
		return uint16(b[i])<<8 | uint16(b[i+1])
	}
	var out []rune
	for i := 0; i < len(b); {
		if i+1 >= len(b) {
			out = append(out, '?')
			break
		}
		u := unit(i)
		i += 2
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+1 < len(b) {
				if l := unit(i); l >= 0xDC00 && l <= 0xDFFF {
					out = append(out, utf16.DecodeRune(rune(u), rune(l)))
					i += 2
					continue
				}
			}
			out = append(out, '?')
		case u >= 0xDC00 && u <= 0xDFFF:
			out = append(out, '?')
		case u == 0:
		default:
			out = append(out, rune(u))
		}
	}
	return out
}

// SetSubset is File::setSubset with an array of code points: the glyphs of the codes, .notdef, .null and the
// components of composite glyphs, sorted.
func (f *File) SetSubset(codes []int) {
	m := f.UnicodeCharMap()
	if m == nil || len(m.Keys) == 0 {
		return
	}
	set := map[int]bool{0: true, 1: true}
	gids := []int{0, 1}
	for _, c := range codes {
		gid, ok := m.Vals[c]
		if !ok || set[gid] {
			continue
		}
		set[gid] = true
		gids = append(gids, gid)
	}
	if len(f.glyphs) > 0 {
		var comps []int
		for _, g := range gids {
			comps = f.glyphIDs(g, comps)
		}
		for _, g := range comps {
			if !set[g] {
				set[g] = true
				gids = append(gids, g)
			}
		}
		sort.Ints(gids)
		f.subset = gids
	}
	f.glyphsAll = f.glyphsAll[:0]
	for _, k := range m.Keys {
		f.glyphsAll = append(f.glyphsAll, m.Vals[k])
	}
}

func (f *File) getSubset() []int {
	if len(f.subset) == 0 {
		return f.glyphsAll
	}
	return f.subset
}

// Reduce is File::reduce: keeps the name records 0 to 6.
func (f *File) Reduce() {
	ids := f.nameIDs[:0:0]
	for _, id := range f.nameIDs {
		if id >= 0 && id <= 6 {
			ids = append(ids, id)
		} else {
			delete(f.names, id)
		}
	}
	f.nameIDs = ids
}
