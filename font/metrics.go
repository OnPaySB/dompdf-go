// Package font loads font metrics and embeds fonts.
//
// It ports src/FontMetrics.php, lib/fonts/*.afm, dompdf/php-font-lib from dompdf 3.1.6.
// This file ports FontMetrics.php: the font registry (installed-fonts.dist.json and
// installed-fonts.json, family and variant lookup) and the text metrics it delegates to
// the canvas. Cpdf's own font handling (openFont, the AFM/UFM caches) is in the pdf
// package; the TrueType parsing, UFM generation and subsetting are in font/fontlib.
package font

import (
	"os"
	"strings"
)

// UserFontsFile is FontMetrics::USER_FONTS_FILE, the user font families lookup cache file.
const UserFontsFile = "installed-fonts.json"

// ProtocolRule is one of Options::$allowedProtocols["rules"]: it reports whether a URI may be
// loaded, with a message when it may not (Options::validateLocalUri and friends).
type ProtocolRule func(uri string) (bool, string)

// Options is the part of dompdf's Options.php that FontMetrics uses.
type Options interface {
	RootDir() string
	FontDir() string
	TempDir() string
	DefaultFont() string
	AllowedProtocols() map[string][]ProtocolRule
}

// Canvas is the part of dompdf's Canvas interface (Adapter\CPDF) that FontMetrics uses: the
// text size calculations, which read the font's metrics.
type Canvas interface {
	TextWidth(text, font string, size, wordSpacing, charSpacing float64) float64
	FontHeight(font string, size float64) float64
	FontBaseline(font string, size float64) float64
	FontSupportsChar(font, char string) bool
}

// Metrics is dompdf's FontMetrics: it resolves font families and subtypes into font files and
// measures text. One is built per document with the document's canvas and options.
type Metrics struct {
	canvas  Canvas
	options Options

	bundledFonts familyMap  // installed-fonts.dist.json
	userFonts    familyMap  // installed-fonts.json
	fontFamilies *familyMap // combined lookup table; nil until built, as PHP's unset($this->fontFamilies)

	fontCache map[fontKey]string             // getFont's static $cache, positive results only
	textCache map[textKey]map[string]float64 // getTextWidth's static $cache

	// Warnings collects Helpers::record_warnings messages (the global $_dompdf_warnings).
	Warnings []string

	// WarnSink is the shared $_dompdf_warnings list of one document: warnings
	// are appended there too when set.
	WarnSink *[]string
}

// fontKey is a getFont cache entry: the family (after PHP's falsy handling, so "" means PHP's
// $familyRaw = 0 from a nil family) and the raw subtype.
type fontKey struct {
	family  string
	subtype string
}

// textKey is a getTextWidth cache entry, keyed as PHP's "$canvasClass/$font/$size/$wordSpacing/$charSpacing".
type textKey struct {
	font        string
	size        float64
	wordSpacing float64
	charSpacing float64
}

// NewMetrics loads the font families, as FontMetrics::__construct.
func NewMetrics(canvas Canvas, options Options) *Metrics {
	m := &Metrics{
		canvas:    canvas,
		options:   options,
		fontCache: map[fontKey]string{},
		textCache: map[textKey]map[string]float64{},
	}
	m.LoadFontFamilies()
	return m
}

// SetCanvas is FontMetrics::setCanvas: measure against another canvas (render()
// swaps the canvas when @page changes the paper size; PHP's text width cache is
// keyed by canvas class only and stays).
func (m *Metrics) SetCanvas(canvas Canvas) { m.canvas = canvas }

// familyMap is a PHP associative array of font families to variant maps: order matters, both for
// the variant fallbacks and for the JSON cache, so keys are kept in insertion order. Keys that are
// decimal integers are treated like PHP's numeric string keys (they become JSON lists).
type familyMap struct {
	keys []string
	vals map[string]*variantMap
}

// variantMap is a PHP associative array of variant name to font path (or font file name).
type variantMap struct {
	keys []string
	vals map[string]string
}

func (m *familyMap) get(k string) (*variantMap, bool) {
	v, ok := m.vals[k]
	return v, ok
}

func (m *familyMap) set(k string, v *variantMap) {
	if _, ok := m.vals[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.vals[k] = v
}

func newFamilyMap() familyMap {
	return familyMap{vals: map[string]*variantMap{}}
}

func (m *variantMap) get(k string) (string, bool) {
	v, ok := m.vals[k]
	return v, ok
}

// Keys returns the variant names in PHP array order.
func (m *variantMap) Keys() []string { return m.keys }

func (m *variantMap) set(k, v string) {
	if _, ok := m.vals[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.vals[k] = v
}

func (m *variantMap) clone() *variantMap {
	g := &variantMap{vals: map[string]string{}}
	for _, k := range m.keys {
		g.set(k, m.vals[k])
	}
	return g
}

// isList reports whether the keys are PHP's list keys 0..n-1 in order, which json_encode writes
// as a JSON array.
func isList(keys []string) bool {
	for i, k := range keys {
		if k != itoa(i) {
			return false
		}
	}
	return true
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(b[pos:])
}

// LoadFontFamilies loads the stored font family cache, as FontMetrics::loadFontFamilies: the
// bundled families from installed-fonts.dist.json and the user's from <fontDir>/installed-fonts.json.
// The legacy dompdf_font_family_cache.php importer is out of scope: it evaluates a PHP file.
func (m *Metrics) LoadFontFamilies() {
	m.bundledFonts = newFamilyMap()
	m.userFonts = newFamilyMap()

	data, err := os.ReadFile(m.options.RootDir() + "/lib/fonts/installed-fonts.dist.json")
	if err == nil {
		if f, ok := decodeFamilyJSON(data); ok {
			m.bundledFonts = f
		}
	}

	if data, err := os.ReadFile(m.getUserFontsFilePath()); err == nil {
		if f, ok := decodeFamilyJSON(data); ok {
			m.userFonts = f
		}
	}
	m.fontFamilies = nil
}

// SaveFontFamilies saves the stored font family cache, as FontMetrics::saveFontFamilies:
// json_encode($this->userFonts, JSON_PRETTY_PRINT).
func (m *Metrics) SaveFontFamilies() {
	os.WriteFile(m.getUserFontsFilePath(), encodeFamilyJSON(m.userFonts), 0o666)
}

// getUserFontsFilePath returns FontMetrics::getUserFontsFilePath.
func (m *Metrics) getUserFontsFilePath() string {
	return m.options.FontDir() + "/" + UserFontsFile
}

// SetFontFamilies converts the loaded fonts to the font lookup table, as FontMetrics::setFontFamilies:
// bundled variants resolve under <rootDir>/lib/fonts, user variants under <fontDir> when they are bare
// file names, and stay as they are when they are paths.
func (m *Metrics) SetFontFamilies() {
	fontFamilies := newFamilyMap()
	for _, family := range m.bundledFonts.keys {
		if _, ok := fontFamilies.get(family); !ok {
			variants := m.bundledFonts.vals[family]
			out := &variantMap{vals: map[string]string{}}
			for _, v := range variants.keys {
				out.set(v, m.options.RootDir()+"/lib/fonts/"+variants.vals[v])
			}
			fontFamilies.set(family, out)
		}
	}
	for _, family := range m.userFonts.keys {
		variants := m.userFonts.vals[family]
		out := &variantMap{vals: map[string]string{}}
		for _, v := range variants.keys {
			variant := variants.vals[v]
			variantName := phpBasename(variant)
			if variantName == variant {
				out.set(v, m.options.FontDir()+"/"+variant)
			} else {
				out.set(v, variant)
			}
		}
		fontFamilies.set(family, out)
	}
	m.fontFamilies = &fontFamilies
}

// FontFamilies returns the current font lookup table, as FontMetrics::getFontFamilies.
func (m *Metrics) FontFamilies() *familyMap {
	if m.fontFamilies == nil {
		m.SetFontFamilies()
	}
	return m.fontFamilies
}

// SetFontFamily registers a family's variants and saves the cache, as FontMetrics::setFontFamily.
func (m *Metrics) SetFontFamily(fontname string, entry *variantMap) {
	m.userFonts.set(mbStrToLower(fontname), entry)
	m.SaveFontFamilies()
	m.fontFamilies = nil
}

// Family returns a family's variant map, as FontMetrics::getFamily.
func (m *Metrics) Family(family string) *variantMap {
	family = mbStrToLower(family)
	family = strings.ReplaceAll(family, "'", "")
	family = strings.ReplaceAll(family, "\"", "")
	families := m.FontFamilies()
	if v, ok := families.get(family); ok {
		return v
	}
	return nil
}

// Type maps a font weight and style to a variant name ("normal", "bold", "italic", "bold_italic",
// a hundreds weight, or a weight with "_italic"), as FontMetrics::getType.
func (m *Metrics) Type(typ string) string {
	weight := 400
	switch {
	case matchFold(typ, "bold"):
		weight = 700
	case hundredsWeight(typ) != 0:
		weight = hundredsWeight(typ)
	}

	weightName := itoa(weight)
	if weight == 400 {
		weightName = "normal"
	} else if weight == 700 {
		weightName = "bold"
	}

	isItalic := matchFold(typ, "italic") || matchFold(typ, "oblique")

	if weightName == "normal" && isItalic {
		return "italic"
	}
	if !isItalic {
		return weightName
	}
	return weightName + "_italic"
}

// Font resolves a font family and subtype into a font file, as FontMetrics::getFont. A nil family
// triggers dompdf's replacement search (the default font, then "serif"); an empty family resolves
// the default font directly. A nil result means no font was found.
func (m *Metrics) Font(familyRaw *string, subtypeRaw string) *string {
	// As PHP: a falsy family (null, "" or "0") is replaced; only null keeps the value falsy,
	// which sends the lookup to the fallback path.
	family := ""
	fallback := false
	if familyRaw == nil {
		fallback = true
	} else if !isTruthy(*familyRaw) {
		family = m.options.DefaultFont()
	} else {
		family = *familyRaw
	}
	if !isTruthy(subtypeRaw) {
		subtypeRaw = "normal"
	}

	key := fontKey{family: family, subtype: subtypeRaw}
	if fallback {
		key.family = "\x00" // PHP's $cache[0], its integer 0 key
	}
	if f, ok := m.fontCache[key]; ok {
		return &f
	}

	subtype := strings.ToLower(subtypeRaw)

	families := m.FontFamilies()
	if !fallback {
		family = strings.ReplaceAll(strings.ToLower(family), "'", "")
		family = strings.ReplaceAll(family, "\"", "")

		if v, ok := families.get(family); ok {
			if path, ok := v.get(subtype); ok {
				m.fontCache[key] = path
				return &path
			}
		}
		return nil
	}

	fallbackFamilies := []string{strings.ToLower(m.options.DefaultFont()), "serif"}
	for _, family := range fallbackFamilies {
		if v, ok := families.get(family); ok {
			if path, ok := v.get(subtype); ok {
				m.fontCache[key] = path
				return &path
			}
		}

		v, ok := families.get(family)
		if !ok {
			continue
		}

		for _, sub := range v.keys {
			if strings.Contains(subtype, sub) {
				path := v.vals[sub]
				m.fontCache[key] = path
				return &path
			}
		}

		if subtype != "normal" {
			for _, sub := range v.keys {
				if sub != "normal" {
					path := v.vals[sub]
					m.fontCache[key] = path
					return &path
				}
			}
		}

		subtype = "normal"

		if path, ok := v.get(subtype); ok {
			m.fontCache[key] = path
			return &path
		}
	}

	return nil
}

// recordWarning stores a Helpers::record_warnings message.
func (m *Metrics) recordWarning(msg string) {
	m.Warnings = append(m.Warnings, msg)
	if m.WarnSink != nil {
		*m.WarnSink = append(*m.WarnSink, msg)
	}
}

// phpBasename is basename() for both separators, as PHP on Windows.
func phpBasename(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	return p
}

// mbStrToLower is mb_strtolower($s, "UTF-8").
func mbStrToLower(s string) string { return strings.ToLower(s) }

// isTruthy is !$s for a PHP string: only "" and "0" are falsy.
func isTruthy(s string) bool { return s != "" && s != "0" }

// matchFold is preg_match('/'.$needle.'/i', $haystack): a case-insensitive substring search.
func matchFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

// hundredsWeight is preg_match('/([1-9]00)/'): the first digit 1-9 followed by "00", as a number.
func hundredsWeight(s string) int {
	for i := 0; i+2 < len(s); i++ {
		if s[i] >= '1' && s[i] <= '9' && s[i+1] == '0' && s[i+2] == '0' {
			return int(s[i]-'0') * 100
		}
	}
	return 0
}
