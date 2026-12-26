package pdf

import (
	"sort"

	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/onpaysb/dompdf-go/font/fontlib"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// FontCacheVersion is Cpdf::$fontcacheVersion: JSON caches with another version are rebuilt.
const FontCacheVersion = 6

// cEntry is one entry of a font's C (width) table, keyed by character code or, for unencoded glyphs, by name.
type cEntry struct {
	code   int
	name   string
	byName bool
	w      float64
}

type cidWidth struct {
	cid int
	w   float64
}

// Font holds a font's metrics as Cpdf keeps them in $this->fonts[$name]: what openFont reads from the AFM or UFM
// file (or its JSON cache), plus what selectFont and processFont add.
type Font struct {
	// String fields of the metrics file (FontName, Ascender, IsFixedPitch, ...), in file order
	props    kvList
	FontBBox []string

	c       []cEntry
	cByCode map[int]int // index into c
	cByName map[string]int

	codeToName map[int]string

	IsUnicode          bool
	MissingWidth       float64
	hasMissingWidth    bool
	CIDtoGID           string // base64
	CIDtoGIDCompressed bool

	// Set by selectFont and processFont
	fileSuffix   string
	FontNum      int
	isSubsetting bool
	cidWidths    []cidWidth
}

// Prop returns a string field of the metrics file.
func (f *Font) Prop(k string) (string, bool) { return f.props.get(k) }

// Width returns the width of a character code, as $font['C'][$code].
func (f *Font) Width(code int) (float64, bool) {
	if i, ok := f.cByCode[code]; ok {
		return f.c[i].w, true
	}
	return 0, false
}

// HasChar reports whether the C table has the code, as array_key_exists($code, $font['C']).
func (f *Font) HasChar(code int) bool {
	_, ok := f.cByCode[code]
	return ok
}

func (f *Font) setC(e cEntry) {
	if e.byName {
		// PHP turns numeric string keys into integers
		if n, err := strconv.Atoi(e.name); err == nil && strconv.Itoa(n) == e.name {
			e = cEntry{code: n, w: e.w}
		}
	}
	if e.byName {
		if i, ok := f.cByName[e.name]; ok {
			f.c[i].w = e.w
			return
		}
		f.cByName[e.name] = len(f.c)
	} else {
		if i, ok := f.cByCode[e.code]; ok {
			f.c[i].w = e.w
			return
		}
		f.cByCode[e.code] = len(f.c)
	}
	f.c = append(f.c, e)
}

func newFont() *Font {
	return &Font{cByCode: map[int]int{}, cByName: map[string]int{}, codeToName: map[int]string{}}
}

var coreFonts = map[string]bool{
	"courier": true, "courier-bold": true, "courier-oblique": true, "courier-boldoblique": true,
	"helvetica": true, "helvetica-bold": true, "helvetica-oblique": true, "helvetica-boldoblique": true,
	"times-roman": true, "times-bold": true, "times-italic": true, "times-bolditalic": true,
	"symbol": true, "zapfdingbats": true,
}

// phpBasename is basename() for both separators, as PHP on Windows.
func phpBasename(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	return p
}

func phpDirname(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	if i < 0 {
		return "."
	}
	if i == 0 {
		return p[:1]
	}
	return p[:i]
}

var fontCacheMem sync.Map // cache path -> *Font, parsed metrics shared by documents

func (c *Cpdf) openFont(font string) {
	name := phpBasename(font)
	dir := phpDirname(font)
	fontcache := c.fontcache
	if fontcache == "" {
		fontcache = dir
	}
	c.addMessage("openFont: " + font + " - " + name)

	metricsName := name + ".ufm"
	if !c.isUnicode || coreFonts[strings.ToLower(name)] {
		metricsName = name + ".afm"
	}
	cacheName := metricsName + ".json"
	cachePath := fontcache + "/" + cacheName
	c.addMessage("metrics: " + metricsName + ", cache: " + cacheName)

	if f, ok := fontCacheMem.Load(cachePath); ok {
		c.fonts[font] = f.(*Font).clone()
		return
	}

	if data, err := os.ReadFile(cachePath); err == nil {
		c.addMessage("openFont: json metrics file exists " + cachePath)
		if f, version, err := decodeFontCache(data); err == nil && version == FontCacheVersion {
			fontCacheMem.Store(cachePath, f)
			c.fonts[font] = f.clone()
			return
		}
		c.addMessage("openFont: font cache is out of date, regenerating")
	}

	src, err := os.ReadFile(dir + "/" + metricsName)
	if err != nil {
		c.addMessage("openFont: no font file found for " + font + ".")
		return
	}
	c.addMessage("openFont: build php file from " + dir + "/" + metricsName)
	f, cidtogid := parseMetrics(src, !strings.EqualFold(metricsName[len(metricsName)-3:], "afm"))
	if c.compression {
		f.CIDtoGIDCompressed = true
		cidtogid = gzcompress(cidtogid)
	}
	f.CIDtoGID = base64.StdEncoding.EncodeToString(cidtogid)
	fontCacheMem.Store(cachePath, f)
	c.fonts[font] = f.clone()
	if st, err := os.Stat(fontcache); err == nil && st.IsDir() {
		os.WriteFile(cachePath, encodeFontCache(f), 0o666)
	}
}

func (f *Font) clone() *Font {
	g := *f
	g.cidWidths = nil
	return &g
}

func isXDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F') {
			return false
		}
	}
	return true
}

// phpIntval is (int)$s for a numeric-leading string.
func phpIntval(s string) int {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	n, _ := strconv.Atoi(s[:i])
	if i > 0 && (s[0] == '-' || s[0] == '+') && i == 1 {
		return 0
	}
	return n
}

// phpFloatval is floatval($s): the longest numeric prefix.
func phpFloatval(s string) float64 {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	m := numPrefix.FindString(s)
	v, _ := strconv.ParseFloat(m, 64)
	return v
}

var numPrefix = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?`)

var metricsStringKeys = map[string]bool{
	"FontName": true, "FullName": true, "FamilyName": true, "PostScriptName": true, "Weight": true,
	"ItalicAngle": true, "IsFixedPitch": true, "CharacterSet": true, "UnderlinePosition": true,
	"UnderlineThickness": true, "Version": true, "EncodingScheme": true, "CapHeight": true, "XHeight": true,
	"Ascender": true, "Descender": true, "StdHW": true, "StdVW": true, "StartCharMetrics": true,
	"FontHeightOffset": true,
}

// parseMetrics reads an AFM or UFM file as Cpdf::openFont does. It returns the font and its CID-to-GID map.
func parseMetrics(src []byte, isUnicode bool) (*Font, []byte) {
	f := newFont()
	f.IsUnicode = isUnicode
	var cidtogid []byte
	if isUnicode {
		cidtogid = make([]byte, 256*256*2)
	}

	for len(src) > 0 {
		var line []byte
		if i := bytes.IndexByte(src, '\n'); i >= 0 {
			line, src = src[:i], src[i+1:]
		} else {
			line, src = src, nil
		}
		row := phpTrim(string(line))
		pos := strings.IndexByte(row, ' ')
		if pos <= 0 {
			continue
		}
		key := row[:pos]
		switch {
		case metricsStringKeys[key]:
			f.props.set(key, phpTrim(row[pos:]))
		case key == "FontBBox":
			f.FontBBox = strings.Split(phpTrim(row[pos:]), " ")
		case key == "C" || key == "U" && isUnicode:
			fields := map[string]string{}
			for _, bit := range strings.Split(row, ";") {
				bits2 := strings.Split(phpTrim(bit), " ")
				if bits2[0] == "" {
					continue
				}
				if len(bits2) == 2 {
					fields[bits2[0]] = bits2[1]
				} else if len(bits2) > 2 {
					fields[bits2[0]] = "\x00array"
				}
			}
			codeKey := "C"
			if key == "U" {
				codeKey = "U"
			}
			code := phpIntval(fields[codeKey])
			n, hasN := fields["N"]
			width := phpFloatval(fields["WX"])
			if key == "U" && code >= 0 && code < 0xFFFF {
				if glyph := phpIntval(fields["G"]); glyph != 0 {
					cidtogid[code*2] = byte(glyph >> 8)
					cidtogid[code*2+1] = byte(glyph)
				}
			}
			if code >= 0 {
				if !isXDigits(n) || uint64(code) != hexdec(n) {
					f.codeToName[code] = n
				}
				f.setC(cEntry{code: code, w: width})
			} else if hasN {
				f.setC(cEntry{name: n, byName: true, w: width})
			}
			if !f.hasMissingWidth && code == -1 && n == ".notdef" {
				f.MissingWidth, f.hasMissingWidth = width, true
			}
		}
	}
	return f, cidtogid
}

func hexdec(s string) uint64 {
	v, _ := strconv.ParseUint(s, 16, 64)
	return v
}

// phpTrim is trim() with its default characters.
func phpTrim(s string) string { return strings.Trim(s, " \t\n\r\x00\x0B") }

// decodeFontCache reads a <font>.afm.json or .ufm.json cache written by PHP or by encodeFontCache, keeping the
// order of the C table.
func decodeFontCache(data []byte) (*Font, int, error) {
	f := newFont()
	version := 0
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, 0, fmt.Errorf("font cache: not an object")
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, 0, err
		}
		key := t.(string)
		switch key {
		case "codeToName":
			err = decodeOrdered(dec, func(k string, v any) {
				s, _ := v.(string)
				f.codeToName[phpIntval(k)] = s
			})
		case "C":
			err = decodeOrdered(dec, func(k string, v any) {
				w := jsonFloat(v)
				if n, e := strconv.Atoi(k); e == nil && strconv.Itoa(n) == k {
					f.setC(cEntry{code: n, w: w})
				} else {
					f.setC(cEntry{name: k, byName: true, w: w})
				}
			})
		case "FontBBox":
			var bbox []any
			err = dec.Decode(&bbox)
			for _, v := range bbox {
				f.FontBBox = append(f.FontBBox, jsonString(v))
			}
		default:
			var v any
			if err = dec.Decode(&v); err != nil {
				break
			}
			switch key {
			case "isUnicode":
				f.IsUnicode, _ = v.(bool)
			case "MissingWidth":
				f.MissingWidth, f.hasMissingWidth = jsonFloat(v), true
			case "CIDtoGID":
				f.CIDtoGID, _ = v.(string)
			case "CIDtoGID_Compressed":
				f.CIDtoGIDCompressed, _ = v.(bool)
			case "_version_":
				version = int(jsonFloat(v))
			default:
				f.props.set(key, jsonString(v))
			}
		}
		if err != nil {
			return nil, 0, err
		}
	}
	return f, version, nil
}

// decodeOrdered walks a JSON object (or a list, which PHP writes for keys 0..n-1) in order.
func decodeOrdered(dec *json.Decoder, fn func(k string, v any)) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('{'):
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return err
			}
			var v any
			if err := dec.Decode(&v); err != nil {
				return err
			}
			fn(kt.(string), v)
		}
	case json.Delim('['):
		for i := 0; dec.More(); i++ {
			var v any
			if err := dec.Decode(&v); err != nil {
				return err
			}
			fn(strconv.Itoa(i), v)
		}
	default:
		return fmt.Errorf("font cache: unexpected %v", t)
	}
	_, err = dec.Token()
	return err
}

func jsonFloat(v any) float64 {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()
		return f
	case string:
		return phpFloatval(x)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func jsonString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "1"
		}
		return ""
	}
	return ""
}

// encodeFontCache writes the cache in the key order PHP uses, so either side can read the other's cache.
func encodeFontCache(f *Font) []byte {
	var b bytes.Buffer
	str := func(s string) {
		e, _ := json.Marshal(s)
		b.Write(bytes.ReplaceAll(e, []byte("/"), []byte(`\/`)))
	}
	b.WriteString("{\n    \"codeToName\": ")
	if len(f.codeToName) == 0 {
		b.WriteString("[]")
	} else {
		b.WriteString("{")
		first := true
		// codeToName follows the order of the C table, as PHP fills both in file order
		for _, e := range f.c {
			if e.byName {
				continue
			}
			if n, ok := f.codeToName[e.code]; ok {
				if !first {
					b.WriteString(",")
				}
				first = false
				fmt.Fprintf(&b, "\n        \"%d\": ", e.code)
				str(n)
			}
		}
		b.WriteString("\n    }")
	}
	fmt.Fprintf(&b, ",\n    \"isUnicode\": %t", f.IsUnicode)
	for _, p := range f.props {
		b.WriteString(",\n    ")
		str(p.k)
		b.WriteString(": ")
		str(p.v)
	}
	if f.FontBBox != nil {
		b.WriteString(",\n    \"FontBBox\": [")
		for i, v := range f.FontBBox {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n        ")
			str(v)
		}
		b.WriteString("\n    ]")
	}
	b.WriteString(",\n    \"C\": {")
	for i, e := range f.c {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n        ")
		if e.byName {
			str(e.name)
		} else {
			fmt.Fprintf(&b, "\"%d\"", e.code)
		}
		b.WriteString(": ")
		b.WriteString(jsonFloatString(e.w))
	}
	b.WriteString("\n    }")
	if f.hasMissingWidth {
		b.WriteString(",\n    \"MissingWidth\": " + jsonFloatString(f.MissingWidth))
	}
	if f.CIDtoGIDCompressed {
		b.WriteString(",\n    \"CIDtoGID_Compressed\": true")
	}
	b.WriteString(",\n    \"CIDtoGID\": ")
	str(f.CIDtoGID)
	fmt.Fprintf(&b, ",\n    \"_version_\": %d\n}", FontCacheVersion)
	return b.Bytes()
}

// jsonFloatString formats a float as json_encode does with serialize_precision -1.
func jsonFloatString(v float64) string {
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// SelectFont selects a font by its path without extension, opening its metrics the first time. With set false
// the font is only loaded. It returns the current font number.
func (c *Cpdf) SelectFont(fontName string, set, isSubsetting bool) int {
	if ext := fontName[max(0, len(fontName)-4):]; ext == ".afm" || ext == ".ufm" {
		fontName = fontName[:len(fontName)-4]
	}
	if fontName == "" {
		return c.currentFontNum
	}
	if _, ok := c.fonts[fontName]; !ok {
		c.addMessage(fmt.Sprintf("selectFont: selecting - %s - , %v", fontName, set))
		c.openFont(fontName)
		if font, ok := c.fonts[fontName]; ok {
			c.numObj++
			c.numFonts++
			c.oFontNew(c.numObj, phpBasename(fontName), fontName, isSubsetting)

			switch {
			case fileExists(fontName + ".ttf"):
				font.fileSuffix = "ttf"
			case fileExists(fontName + ".TTF"):
				font.fileSuffix = "TTF"
			case fileExists(fontName + ".pfb"):
				font.fileSuffix = "pfb"
			case fileExists(fontName + ".PFB"):
				font.fileSuffix = "PFB"
			}
			font.FontNum = c.numFonts
			font.isSubsetting = isSubsetting && font.IsUnicode && strings.EqualFold(font.fileSuffix, "ttf")
		}
	}
	if font, ok := c.fonts[fontName]; set && ok {
		c.currentBaseFont = fontName
		c.currentFont = fontName
		c.currentFontNum = font.FontNum
	}
	return c.currentFontNum
}

// Fonts returns the metrics of a loaded font, or nil.
func (c *Cpdf) Fonts(name string) *Font { return c.fonts[name] }

// CurrentFont returns the metrics of the current font, or nil.
func (c *Cpdf) CurrentFont() *Font { return c.fonts[c.currentFont] }

var statCache sync.Map // path -> bool

func fileExists(p string) bool {
	if v, ok := statCache.Load(p); ok {
		return v.(bool)
	}
	_, err := os.Stat(p)
	statCache.Store(p, err == nil)
	return err == nil
}

func (c *Cpdf) oFontNew(id int, name, fontFileName string, isSubsetting bool) {
	o := &fontObj{name: name, fontFileName: fontFileName, subType: "Type1", isSubsetting: isSubsetting,
		fontNum: c.numFonts, encoding: "WinAnsiEncoding"}
	c.setObject(id, o)
	if c.fonts[fontFileName].IsUnicode {
		c.numObj++
		o.toUnicode = c.numObj
		c.setObject(c.numObj, &toUnicodeObj{})

		c.numObj++
		o.cidFont = c.numObj
		cid := &fontDescendentCIDObj{name: name, fontFileName: fontFileName}
		c.setObject(c.numObj, cid)
		c.numObj++
		cid.cidSystemInfo = c.numObj
		c.setObject(c.numObj, &cidSystemInfoObj{})
		c.numObj++
		cid.cidToGidMap = c.numObj
		c.setObject(c.numObj, &fontGIDtoCIDMapObj{fontFileName: fontFileName})
	}
	p := c.pagesObj(c.currentNode)
	p.fonts = append(p.fonts, fontRef{objNum: id, fontNum: o.fontNum})
}

type fontOptions struct {
	baseFont       string
	missingWidth   string
	widths         string
	firstChar      string
	lastChar       string
	fontDescriptor string
	subType        string
}

// oFontAdd is o_font($id, 'add'), run on every font when the document is written: it embeds the font file and
// writes the widths and descriptor.
func (c *Cpdf) oFontAdd(id int, o *fontObj) {
	opts, ok := c.processFont(o)
	if !ok {
		return
	}
	o.name = opts.baseFont
	o.firstChar = opts.firstChar
	o.lastChar = opts.lastChar
	o.widths = opts.widths
	o.fontDescriptor = opts.fontDescriptor
	if opts.subType != "" {
		o.subType = opts.subType
	}
	if o.cidFont != 0 {
		cid := c.objects[o.cidFont].(*fontDescendentCIDObj)
		cid.name = opts.baseFont
		cid.missingWidth = opts.missingWidth
		cid.fontDescriptor = opts.fontDescriptor
	}
}

func (c *Cpdf) processFont(o *fontObj) (fontOptions, bool) {
	font, ok := c.fonts[o.fontFileName]
	if !ok {
		return fontOptions{}, false
	}
	fbfile := o.fontFileName + "." + font.fileSuffix
	isTTF := strings.EqualFold(font.fileSuffix, "ttf")
	isPFB := strings.EqualFold(font.fileSuffix, "pfb")
	c.addMessage("selectFont: checking for - " + fbfile)
	if font.fileSuffix == "" {
		c.addMessage("selectFont: pfb or ttf file not found, ok if this is one of the 14 standard fonts")
		return fontOptions{}, false
	}
	adobeFontName, ok := font.Prop("PostScriptName")
	if !ok {
		adobeFontName, _ = font.Prop("FontName")
	}

	// Widths, from the first to the last code
	firstChar, lastChar := -1, 0
	var widths []byte
	var cidWidths []cidWidth
	for _, e := range font.c {
		if e.byName {
			continue
		}
		num := e.code
		if !font.IsUnicode && lastChar > 0 && num > lastChar+1 {
			for i := lastChar + 1; i < num; i++ {
				widths = append(widths, "0 "...)
			}
		}
		widths = appendPHPFloat(widths, e.w)
		widths = append(widths, ' ')
		if font.IsUnicode {
			cidWidths = append(cidWidths, cidWidth{num, e.w})
		}
		if firstChar == -1 {
			firstChar = num
		}
		lastChar = num
	}
	if font.IsUnicode {
		font.cidWidths = cidWidths
	}

	widthID := -1
	if !font.IsUnicode {
		c.numObj++
		w := c.oContentsNew(c.numObj, 0, true)
		w.c = append(w.c, '[')
		w.c = append(w.c, bytes.TrimSuffix(widths, []byte(" "))...)
		w.c = append(w.c, ']')
		widthID = c.numObj
	}

	missingWidth := "500"
	stemV := "70"
	if font.hasMissingWidth {
		missingWidth = PHPFloat(font.MissingWidth)
	} else if fp, ok := font.Prop("IsFixedPitch"); ok && strings.EqualFold(fp, "true") {
		if w, ok := font.Width(32); ok {
			missingWidth = PHPFloat(w)
		}
	}
	if v, ok := font.Prop("StdVW"); ok {
		stemV = v
	} else if wt, ok := font.Prop("Weight"); ok && boldRe.MatchString(wt) {
		stemV = "120"
	}

	data, err := os.ReadFile(fbfile)
	if err != nil {
		data = nil
	}
	if font.isSubsetting {
		adobeFontName = subsettingTag(font.FontNum) + "+" + adobeFontName
		data = c.subsetFont(o.fontFileName, font, data)
	}

	c.numObj++
	fontDescriptorID := c.numObj
	c.numObj++
	pfbID := c.numObj

	flags := 0
	if ia, ok := font.Prop("ItalicAngle"); ok && phpLooseNonZero(ia) {
		flags += 64
	}
	if fp, _ := font.Prop("IsFixedPitch"); fp == "true" {
		flags++
	}
	flags += 32

	var fd kvList
	fd.set("Flags", strconv.Itoa(flags))
	fd.set("FontName", adobeFontName)
	fd.set("StemV", stemV)
	for _, m := range [][2]string{{"Ascent", "Ascender"}, {"CapHeight", "CapHeight"}, {"MissingWidth", "MissingWidth"},
		{"Descent", "Descender"}, {"FontBBox", "FontBBox"}, {"ItalicAngle", "ItalicAngle"}} {
		switch m[1] {
		case "MissingWidth":
			if font.hasMissingWidth {
				fd.set(m[0], PHPFloat(font.MissingWidth))
			}
		case "FontBBox":
			if font.FontBBox != nil {
				fd.set(m[0], bboxString(font.FontBBox))
			}
		default:
			if v, ok := font.Prop(m[1]); ok {
				fd.set(m[0], v)
			}
		}
	}
	if _, ok := fd.get("CapHeight"); !ok {
		if v, ok := fd.get("Ascent"); ok {
			fd.set("CapHeight", v)
		}
	}
	if isPFB {
		fd.set("FontFile", strconv.Itoa(pfbID))
	} else if isTTF {
		fd.set("FontFile2", strconv.Itoa(pfbID))
	}
	c.setObject(fontDescriptorID, &fontDescriptorObj{info: fd})

	ff := c.oContentsNew(pfbID, 0, false)
	ff.c = data
	if isPFB {
		l1 := bytes.Index(data, []byte("eexec")) + 6
		l2 := bytes.Index(data, []byte("00000000")) - l1
		l3 := len(data) - l2 - l1
		ff.info.set("Length1", strconv.Itoa(l1))
		ff.info.set("Length2", strconv.Itoa(l2))
		ff.info.set("Length3", strconv.Itoa(l3))
	} else if isTTF {
		ff.info.set("Length1", strconv.Itoa(len(data)))
	}

	opts := fontOptions{
		baseFont:       adobeFontName,
		missingWidth:   missingWidth,
		widths:         strconv.Itoa(widthID),
		firstChar:      strconv.Itoa(firstChar),
		lastChar:       strconv.Itoa(lastChar),
		fontDescriptor: strconv.Itoa(fontDescriptorID),
	}
	if isTTF {
		opts.subType = "TrueType"
	}
	return opts, true
}

var boldRe = regexp.MustCompile(`(?i)(bold|black)`)

func bboxString(b []string) string {
	get := func(i int) string {
		if i < len(b) {
			return b[i]
		}
		return ""
	}
	return get(0) + " " + get(1) + " " + get(2) + " " + get(3)
}

// phpLooseNonZero is $s != 0 for a numeric string from a metrics file.
func phpLooseNonZero(s string) bool {
	if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return v != 0
	}
	return true
}

// metric returns a numeric field of the current font, as PHP's arithmetic on numeric strings.
func (f *Font) metric(k string) (float64, bool) {
	v, ok := f.props.get(k)
	if !ok {
		return 0, false
	}
	return phpFloatval(v), true
}

// FontHeight returns the height of the current font at a size: (Ascender - Descender + FontHeightOffset) * size
// / 1000, or the bounding box height when the metrics lack them.
func (c *Cpdf) FontHeight(size float64) float64 {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}
	font := c.fonts[c.currentFont]
	var h float64
	asc, ok1 := font.metric("Ascender")
	desc, ok2 := font.metric("Descender")
	if ok1 && ok2 {
		h = asc - desc
	} else if len(font.FontBBox) >= 4 {
		h = phpFloatval(font.FontBBox[3]) - phpFloatval(font.FontBBox[1])
	}
	if v, ok := font.Prop("FontHeightOffset"); ok {
		h += float64(phpIntval(v))
	}
	return size * h / 1000
}

// FontXHeight returns Cpdf::getFontXHeight, which (as in PHP) uses the full height when XHeight is set.
func (c *Cpdf) FontXHeight(size float64) float64 {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}
	font := c.fonts[c.currentFont]
	var xh float64
	if _, ok := font.Prop("XHeight"); ok {
		asc, _ := font.metric("Ascender")
		desc, _ := font.metric("Descender")
		xh = asc - desc
	} else {
		xh = c.FontHeight(size) / 2
	}
	return size * xh / 1000
}

// FontDescender returns the descender of the current font at a size.
func (c *Cpdf) FontDescender(size float64) float64 {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}
	desc, _ := c.fonts[c.currentFont].metric("Descender")
	return size * desc / 1000
}

var _ = io.EOF
var _ = path.Base

// subsettingTag is Cpdf::getFontSubsettingTag: "SUB" and the font number in base 26 written with letters.
func subsettingTag(fontNum int) string {
	b26 := []byte(strings.ToUpper(strconv.FormatInt(int64(fontNum), 26)))
	for i, ch := range b26 {
		if ch <= '9' {
			b26[i] = 'A' + (ch - '0')
		} else {
			b26[i] = ch + 10
		}
	}
	s := string(b26)
	for len(s) < 3 {
		s = "A" + s
	}
	return "SUB" + s
}

// subsetFont subsets a TrueType font to the characters the document used, as processFont does with php-font-lib,
// and sets the font's CID widths and CID to GID map from the subset font. It returns the font file to embed.
func (c *Cpdf) subsetFont(fontFileName string, font *Font, data []byte) []byte {
	subset := append(c.stringSubsets[fontFileName], 32)
	c.stringSubsets[fontFileName] = subset
	codes := append([]int(nil), subset...)
	sort.Ints(codes)

	f, err := fontlib.Parse(data)
	if err != nil {
		return data
	}
	f.SetSubset(codes)
	f.Reduce()
	out := f.Encode("OS/2")

	// Read the widths and the character map back from the new font
	nf, err := fontlib.Parse(out)
	if err != nil {
		return data
	}
	m := nf.UnicodeCharMap()
	if m == nil {
		return data
	}
	maxCID := -1
	for _, cid := range m.Keys {
		if cid != 0xFFFF && cid > maxCID {
			maxCID = cid
		}
	}
	cidtogid := make([]byte, max(maxCID*2+1, 0), maxCID*2+2)
	var widths []cidWidth
	for _, cid := range m.Keys {
		if cid == 0xFFFF {
			continue
		}
		gid := m.Vals[cid]
		if cid >= 0 && cid < 0xFFFF && gid != 0 {
			if cid*2+1 >= len(cidtogid) {
				cidtogid = append(cidtogid, make([]byte, cid*2+2-len(cidtogid))...)
			}
			cidtogid[cid*2] = byte(gid >> 8)
			cidtogid[cid*2+1] = byte(gid)
		}
		w, ok := nf.AdvanceWidth(gid)
		if !ok {
			w, _ = nf.AdvanceWidth(0)
		}
		widths = append(widths, cidWidth{cid, nf.NormalizeFUnit(w)})
	}
	font.cidWidths = widths
	font.CIDtoGID = base64.StdEncoding.EncodeToString(gzcompress(cidtogid))
	font.CIDtoGIDCompressed = true
	return out
}
