package css

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Stylesheet is Dompdf\Css\Stylesheet: the parsed rule store of one document's
// stylesheets. The parse functions port _parse_css, _parse_sections,
// _parse_properties, _parse_import and _parse_font_face; selectorToXpath,
// specificity, parse_string and resolve_url are on Stylesheet as in PHP.
//
// Declarations are kept as parsed (property, raw value, important) triples: the
// value texts (including var() and calc()) are stored exactly as written, since
// their resolution belongs to Style.php (the style package).
type Stylesheet struct {
	cfg Config

	styles    map[string][]*Rule // PHP _styles: selector key to its rules
	keyOrder  []string           // selector keys in first-use order (PHP array order)
	order     int                // add_style counter
	pageRules []PageRule         // @page blocks in parse order
	fontFaces []FontFace         // @font-face blocks in parse order
	blobs     map[string]string  // data: URIs replaced by blob:// (PHP _blobs)
	blobOrder []string
	loaded    map[string]bool // PHP _loaded_files

	protocol string
	host     string
	basePath string

	currentOrigin Origin

	// dry parses for the sheet cache: @import and @font-face only set external
	dry, external bool
}

// Origin is the stylesheet origin (Stylesheet::ORIG_*).
type Origin int

const (
	OrigUA     Origin = 1 // ORIG_UA
	OrigUser   Origin = 2 // ORIG_USER
	OrigAuthor Origin = 3 // ORIG_AUTHOR
)

// stylesheetOrigins is Stylesheet::$_stylesheet_origins: the origin part of a
// specificity value.
var stylesheetOrigins = map[Origin]int64{
	OrigUA:     0x00000000,
	OrigUser:   0x10000000,
	OrigAuthor: 0x30000000,
}

// SpecNonCss is Stylesheet::SPEC_NON_CSS, the specificity of HTML presentational
// hints (added by the style system, not by parsing).
const SpecNonCss = 0x20000000

// Declaration is one parsed declaration: the (property, raw value, important)
// triple _parse_properties feeds to Style::set_prop.
type Declaration struct {
	Property  string
	Value     string
	Important bool
}

// Rule is one selector's share of a ruleset, as add_style stores it in _styles.
// The declarations are shared between the selectors of one ruleset (PHP adds the
// same Style object under each selector key).
type Rule struct {
	Selector    string
	Origin      Origin
	Specificity int64             // specificity(): origin multiples of 0x10000000 + a<<24|b<<16|c<<8|d
	Media       []MediaQueryGroup // the @media context, nil outside @media
	Decls       *[]Declaration    // ordered declarations of the ruleset block
	// Seq is the add_style call order; cascade order is Styles() key order first,
	// then the order inside each key, as apply_styles walks _styles.
	Seq int
}

// MediaQueryGroup is one comma-separated media query: the conjunction of its
// (feature, value, operator) triples, as _parse_css stores them on the style.
// Value is nil where PHP's parsed condition is null (a feature without `:`).
type MediaQueryGroup []MediaQuery

// MediaQuery is one (feature, value, operator) triple of a parsed media query.
type MediaQuery struct {
	Feature  string // "type", "width", "min-width", "orientation", or the raw feature
	Value    *string
	Operator string // "only", "not" or ""
}

// PageRule is one @page block as parsed (Stylesheet::_page_styles gets these
// merged per key later, at use time).
type PageRule struct {
	Key   string // "base", ":left", ":right", ":odd", ":even" or ":first"
	Decls []Declaration
}

// FontFace is one @font-face block as parsed by _parse_font_face.
type FontFace struct {
	Descriptors []Declaration
	Sources     []FontSource // the sources _parse_font_face accepts (truetype)
}

// FontSource is one source of a @font-face rule after resolve_url.
type FontSource struct {
	URI    string // the raw url(...) text as matched
	Format string // "truetype" (the only format _parse_font_face keeps)
	Path   string // the resolved path (resolve_url output)
}

// ProtocolRule validates a URI for one protocol, as Options::getAllowedProtocols
// rules do. It returns ok and a failure message.
type ProtocolRule func(uri string) (bool, string)

// Config is the environment Stylesheet.php reads from Dompdf and Options.
type Config struct {
	Protocol, Host, BasePath string   // the document's base URL (set_protocol/set_host/set_base_path)
	Chroot                   []string // Options::getChroot
	RootDir                  string   // Options::getRootDir (the dompdf installation)
	DefaultMediaType         string   // Options::getDefaultMediaType ("print")
	DPI                      float64  // Options::getDpi (96)
	PaperWidth, PaperHeight  float64  // the canvas size, for @import media queries
	AllowedProtocols         map[string][]ProtocolRule
	// RegisterFont is FontMetrics::registerFont, called by _parse_font_face for
	// each accepted source until one returns true. nil skips registration.
	RegisterFont func(ff FontFace, src FontSource) bool
	// Warnings collects Helpers::record_warnings messages (the global
	// $_dompdf_warnings) when non-nil.
	Warnings *[]string
}

// New creates a Stylesheet, like Stylesheet::__construct without the Dompdf
// instance: no stylesheet is loaded and the page style has no declarations yet.
func New(cfg Config) *Stylesheet {
	if cfg.DefaultMediaType == "" {
		cfg.DefaultMediaType = "print"
	}
	if cfg.DPI == 0 {
		cfg.DPI = 96
	}
	return &Stylesheet{
		cfg:           cfg,
		styles:        map[string][]*Rule{},
		blobs:         map[string]string{},
		loaded:        map[string]bool{},
		protocol:      cfg.Protocol,
		host:          cfg.Host,
		basePath:      cfg.BasePath,
		currentOrigin: OrigUA,
	}
}

// SetProtocol sets the base protocol (Stylesheet::set_protocol).
func (s *Stylesheet) SetProtocol(p string) { s.protocol = p }

// SetHost sets the base host (Stylesheet::set_host).
func (s *Stylesheet) SetHost(h string) { s.host = h }

// SetBasePath sets the base path (Stylesheet::set_base_path).
func (s *Stylesheet) SetBasePath(p string) { s.basePath = p }

// Styles returns the rules by selector key (Stylesheet::get_styles).
func (s *Stylesheet) Styles() map[string][]*Rule { return s.styles }

// StyleOrder returns the selector keys in first-use order, i.e. the order
// apply_styles walks _styles in.
func (s *Stylesheet) StyleOrder() []string { return s.keyOrder }

// PageRules returns the parsed @page blocks (Stylesheet::get_page_styles is the
// merged view; merging is left to the style system).
func (s *Stylesheet) PageRules() []PageRule { return s.pageRules }

// FontFaces returns the parsed @font-face blocks.
func (s *Stylesheet) FontFaces() []FontFace { return s.fontFaces }

// Blobs returns the blob:// replacements of data: URIs in parse order.
func (s *Stylesheet) Blobs() (map[string]string, []string) { return s.blobs, s.blobOrder }

// LoadCSS parses a CSS string (Stylesheet::load_css).
func (s *Stylesheet) LoadCSS(css string, origin Origin) {
	if origin != 0 {
		s.currentOrigin = origin
	}
	s.ParseCSS(css, nil)
}

// LoadCSSFile loads and parses a stylesheet file (Stylesheet::load_css_file),
// including the protocol checks and the circular-import guard.
func (s *Stylesheet) LoadCSSFile(file string, origin Origin) {
	if origin != 0 {
		s.currentOrigin = origin
	}
	if s.loaded[file] {
		return
	}
	s.loaded[file] = true

	protocol := explodeURLProtocol(file)
	if file != s.DefaultStylesheet() {
		rules, ok := s.cfg.AllowedProtocols[protocol]
		if !ok {
			s.warn("Permission denied on " + file + ". The communication protocol is not supported.")
			return
		}
		for _, rule := range rules {
			if result, message := rule(file); !result {
				s.warn("Error loading " + file + ": " + message)
				return
			}
		}
	}

	var css string
	if strings.HasPrefix(file, "data:") {
		data, ok := decodeDataURILoose(file)
		if !ok {
			return
		}
		css = string(data)
	} else {
		data, ok := getFileContentLoose(file)
		if !ok {
			// Helpers::getFileContent records the file_get_contents failure
			// through its error handler, then load_css_file records this one
			s.warn(fileGetContentsWarning(file))
			s.warn("Unable to load css file " + file)
			return
		}
		css = string(data)
		s.protocol, s.host, s.basePath, _ = explodeURL(file)
	}
	if file == s.DefaultStylesheet() {
		s.parseShared(css)
		return
	}
	s.ParseCSS(css, nil)
}

// fileGetContentsWarning is the PHP warning Helpers::getFileContent's error
// handler records when file_get_contents fails on a local path.
func fileGetContentsWarning(file string) string {
	reason := "No such file or directory"
	if _, err := os.Stat(file); err == nil {
		reason = "Permission denied"
	}
	return "file_get_contents(" + file + "): Failed to open stream: " + reason
}

// substrBytes is substr($s, $start, $len) for the non-negative offsets the
// warnings use: a byte slice, shorter when the string ends first.
func substrBytes(s string, start, length int) string {
	if start >= len(s) {
		return ""
	}
	if start+length > len(s) {
		return s[start:]
	}
	return s[start : start+length]
}

// DefaultStylesheet is Stylesheet::getDefaultStylesheet: the UA stylesheet path under the root
// directory (load_css_file skips its protocol checks).
func (s *Stylesheet) DefaultStylesheet() string {
	if s.cfg.RootDir == "" {
		return ""
	}
	return s.cfg.RootDir + DefaultStylesheetPath
}

// DefaultStylesheetPath is Stylesheet::DEFAULT_STYLESHEET.
const DefaultStylesheetPath = "/lib/res/html.css"

// ParseCSS is _parse_css: the regex parser over one stylesheet text. mediaQueries
// is the enclosing @media context (nil at top level).
func (s *Stylesheet) ParseCSS(str string, mediaQueries []MediaQueryGroup) {
	str = phpTrim(str)

	// Destroy comments and remove HTML comments
	css := destroyComments(str)

	css = s.replaceDataURIs(css)

	segs, ok := matchSegments(css)
	if !ok || len(segs) == 0 {
		s.warn("Unable to parse CSS that starts with: " + substrBytes(str, 0, 100))
		return
	}

	for _, seg := range segs {
		if seg.ident != "" {
			switch strToLower(seg.ident) {
			case "import":
				s.parseImport(seg.importURL, seg.importMQ)
			case "media":
				s.parseMedia(seg.mediaRule, seg.mediaBody, mediaQueries)
			case "page":
				s.parsePage(seg.pageRule, seg.pageBody)
			case "font-face":
				s.parseFontFace(seg.fontBody)
			}
			continue
		}
		if seg.ruleset != "" {
			s.parseSections(seg.ruleset, mediaQueries)
		}
	}
}

// destroyComments is the comment removal of _parse_css: comments first (the /s
// flag lets one comment span lines), then a leading "<!--" and a trailing "-->"
// (PCRE's $ also matches before a final newline).
func destroyComments(str string) string {
	str = commentRe.ReplaceAllString(str, "")
	str = strings.TrimPrefix(str, "<!--")
	if i := strings.LastIndex(str, "-->"); i >= 0 && phpDollarAt(str, i+3) {
		str = str[:i] + str[i+3:]
	}
	return str
}

var commentRe = regexp.MustCompile(`(?is)/\*.*?\*/`)

// phpDollarAt reports whether PCRE's $ matches at offset i: at the end of the
// subject or right before a final newline.
func phpDollarAt(s string, i int) bool {
	return i == len(s) || (i == len(s)-1 && s[i] == '\n')
}

// replaceDataURIs is the blob replacement loop of _parse_css: data: URIs are cut
// out and referred to as blob://<md5>, collected in _blobs.
func (s *Stylesheet) replaceDataURIs(css string) string {
	offset := 0
	for offset < len(css) {
		start := strings.Index(css[offset:], "data:")
		if start < 0 {
			break
		}
		start += offset
		length := 0
		// PHP reads $css[$start - 1], which at $start == 0 wraps to the last byte.
		prev := css[(start-1+len(css))%len(css)]
		pattern := "'\")" // one of ', ", )
		switch prev {
		case '\'':
			pattern = "'"
		case '"':
			pattern = "\""
		case '(':
			pattern = ")"
		default:
			offset = start + 5
			continue
		}
		// preg_match from $start finds the first unescaped quote or ")".
		for i := start; i < len(css); i++ {
			if byteIn(css[i], pattern) && (i == 0 || css[i-1] != '\\') {
				length = i - start
				break
			}
		}
		if length <= 0 {
			offset = start + 5
			continue
		}
		dataURI := css[start : start+length]
		sum := md5.Sum([]byte(dataURI))
		hash := hex.EncodeToString(sum[:])
		if _, seen := s.blobs[hash]; !seen {
			s.blobOrder = append(s.blobOrder, hash)
		}
		s.blobs[hash] = dataURI
		css = css[:start] + "blob://" + hash + css[start+length:]
		offset = start + 7 + len(hash)
	}
	return css
}

// parseMedia is the "media" case of _parse_css: split the query list, parse each
// query and recurse into the body with the merged context.
func (s *Stylesheet) parseMedia(rule, body string, mediaQueries []MediaQueryGroup) {
	parsed := parseMediaQueryList(rule)
	var sub []MediaQueryGroup
	if len(mediaQueries) > 0 {
		for _, outer := range mediaQueries {
			for _, inner := range parsed {
				sub = append(sub, append(append(MediaQueryGroup{}, outer...), inner...))
			}
		}
	} else {
		sub = parsed
	}
	s.ParseCSS(body, sub)
}

// parsePage is the "page" case of _parse_css. Only the base, :left, :right,
// :odd, :even and :first selectors are kept; a named page skips the block (the
// PHP `break 2` lands after the at-rule switch, continuing with the next match).
func (s *Stylesheet) parsePage(rule, body string) {
	key := ""
	switch phpTrim(rule) {
	case "":
		key = "base"
	case ":left", ":right", ":odd", ":even", ":first":
		key = phpTrim(rule)
	default:
		return
	}
	decls := ParseProperties(body)
	s.warnUnknownProps(decls)
	s.pageRules = append(s.pageRules, PageRule{Key: key, Decls: decls})
}

// parseFontFace is _parse_font_face: parse the descriptors, extract the truetype
// sources and register them in order until one succeeds.
func (s *Stylesheet) parseFontFace(body string) {
	if s.dry {
		s.external = true
		return
	}
	descriptors := ParseProperties(body)
	s.warnUnknownProps(descriptors)
	sources := s.extractFontSources(effectiveValue(descriptors, "src"))
	ff := FontFace{Descriptors: descriptors, Sources: sources}
	s.fontFaces = append(s.fontFaces, ff)
	if s.cfg.RegisterFont == nil || len(sources) == 0 {
		return
	}
	for _, source := range sources {
		if s.cfg.RegisterFont(ff, source) {
			break
		}
	}
}

// parseImport is _parse_import: resolve the imported URL (wrapping a bare string
// in url()), evaluate its media query list against the paper size and load the
// file when a query admits it. The base URL is restored afterwards.
func (s *Stylesheet) parseImport(url, importMediaQuery string) {
	if s.dry {
		s.external = true
		return
	}
	if !strings.Contains(url, "url(") {
		url = "url(" + url + ")"
	}
	resolved := s.ResolveURL(url, true)
	if resolved == "none" {
		return
	}

	protocol, host, path := s.protocol, s.host, s.basePath

	acceptedMedia := append([]string{}, AcceptedGenericMediaTypes...)
	acceptedMedia = append(acceptedMedia, s.cfg.DefaultMediaType)

	paperWidth, paperHeight := s.cfg.PaperWidth, s.cfg.PaperHeight
	paperOrientation := "portrait"
	if paperWidth > paperHeight {
		paperOrientation = "landscape"
	}

	for _, mediaQuery := range splitMediaQueries(mbStrToLower(phpTrim(importMediaQuery))) {
		matches := mediaQueryRe.FindAllStringSubmatchIndex(mediaQuery, -1)
		loads := true
		for _, m := range matches {
			get := func(name string) (string, bool) {
				i := mediaQueryRe.SubexpIndex(name)
				if i < 0 || m[2*i] < 0 {
					return "", false
				}
				return mediaQuery[m[2*i]:m[2*i+1]], true
			}
			typ, hasType := get("CSS_MEDIA_QUERY_TYPE")
			feature, hasFeature := get("CSS_MEDIA_QUERY_FEATURE")
			cond, hasCond := get("CSS_MEDIA_QUERY_CONDITION")
			op, _ := get("CSS_MEDIA_QUERY_OP")

			var featureName, featureValue, operator string
			switch {
			case hasType && typ != "":
				featureName, featureValue, operator = "type", strToLower(typ), strToLower(op)
			case hasFeature && feature != "":
				featureName, operator = strToLower(feature), strToLower(op)
				if hasCond {
					featureValue = strToLower(cond)
				}
			default:
				featureName, featureValue, operator = "type", "all", "not"
			}

			var featureMatch bool
			switch featureName {
			case "height":
				featureMatch = paperHeight == s.lengthInPt(featureValue)
			case "min-height":
				featureMatch = paperHeight >= s.lengthInPt(featureValue)
			case "max-height":
				featureMatch = paperHeight <= s.lengthInPt(featureValue)
			case "width":
				featureMatch = paperWidth == s.lengthInPt(featureValue)
			case "min-width":
				featureMatch = paperWidth >= s.lengthInPt(featureValue)
			case "max-width":
				featureMatch = paperWidth <= s.lengthInPt(featureValue)
			case "orientation":
				featureMatch = paperOrientation == featureValue
			case "type":
				for _, t := range acceptedMedia {
					if featureValue == t {
						featureMatch = true
						break
					}
				}
			default:
				// unknown query: move to the next query list entry
				s.warn("Unknown media query: " + featureName)
				loads = false
			}
			if !loads {
				break
			}
			negate := operator == "not"
			if negate != !featureMatch {
				// failed query match: move to the next query list entry
				loads = false
				break
			}
		}
		if loads {
			s.LoadCSSFile(resolved, s.currentOrigin)
			break
		}
	}

	s.protocol, s.host, s.basePath = protocol, host, path
}

// AcceptedGenericMediaTypes is Stylesheet::$ACCEPTED_GENERIC_MEDIA_TYPES.
var AcceptedGenericMediaTypes = []string{"all", "static", "visual", "bitmap", "paged", "dompdf"}

// AcceptedMediaTypes is Stylesheet::$VALID_MEDIA_TYPES.
var AcceptedMediaTypes = []string{"all", "aural", "bitmap", "braille", "dompdf", "embossed", "handheld",
	"paged", "print", "projection", "screen", "speech", "static", "tty", "tv", "visual"}

// lengthInPt is Style::length_in_pt for the media query values of _parse_import:
// plain numbers and absolute units, with the default font size (12) as the
// relative reference. calc() and friends evaluate to 0 (the full evaluation
// belongs to the style system).
func (s *Stylesheet) lengthInPt(value string) float64 {
	const fontSize = 12.0
	value = phpTrim(value)
	if value == "auto" || value == "none" {
		return 0
	}
	num, unit, ok := splitNumberUnit(value)
	if !ok {
		return 0
	}
	switch unit {
	case "":
		return num
	case "%":
		return num / 100 * fontSize
	case "px":
		return num * 72 / s.cfg.DPI
	case "pt":
		return num
	case "rem", "em":
		return num * fontSize
	case "cm":
		return num * 72 / 2.54
	case "mm":
		return num * 72 / 25.4
	case "ex":
		return num * fontSize / 2
	case "in":
		return num * 72
	case "pc":
		return num * 12
	}
	return 0
}

// splitNumberUnit splits a length like Style::single_length_in_pt's pattern
// ^(number)([a-zA-Z%]*)?$.
func splitNumberUnit(l string) (float64, string, bool) {
	i := 0
	if i < len(l) && (l[i] == '-' || l[i] == '+') {
		i++
	}
	digits, dot := 0, false
	for i < len(l) {
		c := l[i]
		if c >= '0' && c <= '9' {
			digits++
			i++
		} else if c == '.' && !dot {
			dot = true
			i++
		} else {
			break
		}
	}
	if digits == 0 {
		return 0, "", false
	}
	if i < len(l) && (l[i] == 'e' || l[i] == 'E') {
		// exponent
		j := i + 1
		if j < len(l) && (l[j] == '-' || l[j] == '+') {
			j++
		}
		expDigits := 0
		for j < len(l) && l[j] >= '0' && l[j] <= '9' {
			j++
			expDigits++
		}
		if expDigits > 0 {
			i = j
		}
	}
	num, err := parseFloatPHP(l[:i])
	if err != nil {
		return 0, "", false
	}
	unit := l[i:]
	for j := 0; j < len(unit); j++ {
		c := unit[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '%' {
			continue
		}
		return 0, "", false
	}
	return num, strToLower(unit), true
}

// parseFloatPHP parses a number literal for (float) casts.
func parseFloatPHP(s string) (float64, error) {
	return strconv.ParseFloat(s, 64)
}

// phpBase64Decode decodes like PHP's base64_decode: characters outside the
// alphabet are silently ignored.
func phpBase64Decode(data string) ([]byte, error) {
	var b strings.Builder
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/', c == '=':
			b.WriteByte(c)
		}
	}
	s := b.String()
	if n := len(s) % 4; n != 0 {
		s += strings.Repeat("=", 4-n)
	}
	return base64.StdEncoding.DecodeString(s)
}

// extractFontSources is the source list of _parse_font_face: the url() sources
// with a truetype format, resolved to paths.
func (s *Stylesheet) extractFontSources(src string) []FontSource {
	var out []FontSource
	for _, m := range matchFontSources(src) {
		if m.urlFn == "" {
			continue
		}
		format := "truetype"
		if m.stringSet {
			format = strToLower(m.stringValue)
		} else if m.formatValue != "" {
			format = strToLower(m.formatValue)
		}
		if format != "truetype" {
			continue
		}
		path := s.ResolveURL(m.urlFn, true)
		if path == "none" {
			continue
		}
		out = append(out, FontSource{URI: m.urlFn, Format: format, Path: path})
	}
	return out
}

// ResolveURL is Stylesheet::resolve_url: resolve the url() of a declaration to an
// absolute URL, replacing blob:// references when resolveBlobs is set. It returns
// "none" for none, invalid or unresolvable values.
func (s *Stylesheet) ResolveURL(val string, resolveBlobs bool) string {
	path := "none"
	if val == "" || strcasecmp(val, "none") {
		return path
	}
	m, ok := matchURLFn(val)
	if !ok {
		return path
	}
	url := m.value
	switch m.quote {
	case "\"":
		url = strings.ReplaceAll(url, `\"`, `"`)
	case "'":
		url = strings.ReplaceAll(url, `\'`, `'`)
	default:
		url = strings.ReplaceAll(strings.ReplaceAll(url, `\(`, "("), `\)`, ")")
	}
	if resolveBlobs && strings.Contains(url, "blob://") {
		// PHP looks up substr($url, 7) whatever the prefix was
		blob := ""
		if len(url) >= 7 {
			blob = s.blobs[url[7:]]
		}
		url = blob
	}
	resolved := buildURL(s.protocol, s.host, s.basePath, url, s.cfg.Chroot)
	if resolved != nil && !strings.HasPrefix(*resolved, "blob:") {
		proto := explodeURLProtocol(*resolved)
		rules, exists := s.cfg.AllowedProtocols[proto]
		path := *resolved
		if !exists {
			s.warn("Permission denied on " + path + ". The communication protocol is not supported.")
			path = ""
		}
		for _, rule := range rules {
			if result, message := rule(path); result != true {
				s.warn("Error loading " + path + ": " + message)
				path = ""
			}
		}
		if path == "" {
			resolved = nil
		} else {
			resolved = &path
		}
	}
	if resolved == nil {
		return "none"
	}
	return *resolved
}

// effectiveValue is the value Style::set_prop leaves for a descriptor: the last
// declaration of the property, ignoring a non-important one after an important
// one. The trimmed value is kept (set_prop trims).
func effectiveValue(decls []Declaration, prop string) string {
	value := ""
	important := false
	found := false
	for _, d := range decls {
		if d.Property != prop {
			continue
		}
		if found && !d.Important && important {
			continue
		}
		value = phpTrim(d.Value)
		important = d.Important
		found = true
	}
	return value
}

// parseSections is _parse_sections: split a matched ruleset on "}", preprocess
// and split the selectors, parse the declarations and store one rule per
// selector (all sharing the same declarations, as the shared Style object does).
func (s *Stylesheet) parseSections(str string, mediaQueries []MediaQueryGroup) {
	sections := strings.Split(str, "}")
	for _, sect := range sections {
		i := mbStrpos(sect, "{", 0)
		if i < 0 {
			continue
		}
		selectorStr := collapseSelectors(mbSubstr(sect, 0, i))
		selectors := splitSelectors(selectorStr)
		decls := ParseProperties(phpTrim(mbSubstrAll(sect, i+1)))
		s.warnUnknownProps(decls)

		for _, selector := range selectors {
			selector = phpTrim(selector)
			if selector == "" {
				continue
			}
			var media []MediaQueryGroup
			if len(mediaQueries) > 0 {
				media = mediaQueries
			}
			s.addStyle(selector, decls, media)
		}
	}
}

// addStyle is Stylesheet::add_style: append a rule under the selector key.
func (s *Stylesheet) addStyle(selector string, decls []Declaration, media []MediaQueryGroup) {
	if _, ok := s.styles[selector]; !ok {
		s.keyOrder = append(s.keyOrder, selector)
	}
	declCopy := decls
	s.styles[selector] = append(s.styles[selector], &Rule{
		Selector:    selector,
		Origin:      s.currentOrigin,
		Specificity: Specificity(selector, s.currentOrigin),
		Media:       media,
		Decls:       &declCopy,
		Seq:         s.order,
	})
	s.order++
}

// collapseSelectors is the selector preprocessing of _parse_sections: collapse
// whitespace runs to one space, then strip the whitespace around single
// delimiters (only when it is on both sides).
func collapseSelectors(s string) string {
	s = collapseSpaceRuns(s)
	return stripAroundDelims(s)
}

func collapseSpaceRuns(s string) string {
	var b strings.Builder
	space := false
	for i := 0; i < len(s); i++ {
		if isSpaceByte(s[i]) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteByte(s[i])
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

func stripAroundDelims(s string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		// \s+([>.:+~#])\s+
		if !isSpaceByte(s[i]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && isSpaceByte(s[j]) {
			j++
		}
		if j < len(s) && byteIn(s[j], ".>:+~#") && (j+1 < len(s) && isSpaceByte(s[j+1])) {
			k := j + 1
			for k < len(s) && isSpaceByte(s[k]) {
				k++
			}
			b.WriteByte(s[j])
			i = k
			continue
		}
		for ; i < j; i++ {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// splitSelectors is preg_split("/,(?![^\(]*\))/", ..., PREG_SPLIT_NO_EMPTY): a
// comma splits unless a ")" can be reached before any "(" after it (the
// lookahead's [^\(] lets ")" pass, so the comma is protected when the next
// parenthesis-ish character is a ")").
func splitSelectors(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != ',' {
			continue
		}
		j := i + 1
		for j < len(s) && s[j] != '(' && s[j] != ')' {
			j++
		}
		if j < len(s) && s[j] == ')' {
			continue
		}
		if i > start {
			out = append(out, s[start:i])
		}
		start = i + 1
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// ParseProperties is the declaration parser of _parse_properties: split on ";"
// (skipping quoted strings and parenthesised groups, and with PHP's off-by-one
// after each split), then each declaration into (property, value, important).
func ParseProperties(str string) []Declaration {
	var props []string
	delim := byte(0)
	var char, prev byte
	s := str
	pos := 0
	for pos < len(s) {
		prev = char
		char = s[pos]
		if delim != 0 {
			if char == closingDelim(delim) && prev != '\\' {
				delim = 0
			}
			pos++
			continue
		}
		if c, ok := openDelim(char); ok && prev != '\\' {
			delim = c
			pos++
			continue
		}
		if char == ';' && prev != '\\' {
			props = append(props, s[:pos])
			s = s[pos+1:]
			// PHP sets $pos = 0 and the for-increment makes the next
			// examined byte the one at index 1: the first byte of the rest
			// is skipped as $char and $prev keeps the ";".
			pos = 1
			continue
		}
		pos++
	}
	props = append(props, s)

	var decls []Declaration
	for _, prop := range props {
		prop = phpTrim(prop)
		if prop == "" {
			continue
		}
		important := false
		if len(prop) >= 9 && prop[len(prop)-9:] == "important" {
			propTmp := phpRTrim(prop[:len(prop)-9])
			if len(propTmp) > 0 && propTmp[len(propTmp)-1] == '!' {
				prop = phpRTrim(propTmp[:len(propTmp)-1])
				important = true
			}
		}
		i := strings.Index(prop, ":")
		if i < 0 {
			continue
		}
		name := phpRTrim(prop[:i])
		value := phpLTrim(prop[i+1:])
		if !strings.HasPrefix(name, "--") {
			name = strToLower(name)
		}
		decls = append(decls, Declaration{Property: name, Value: value, Important: important})
	}
	return decls
}

func openDelim(c byte) (byte, bool) {
	switch c {
	case '"', '\'':
		return c, true
	case '(':
		return ')', true
	}
	return 0, false
}

func closingDelim(c byte) byte {
	if c == '(' {
		return ')'
	}
	return c
}

// parseMediaQueryList is the query parsing of _parse_css and _parse_import:
// split the query list on "," and "\Wor\W", match PATTERN_MEDIA_QUERY in each
// part and turn each match into a (feature, value, operator) triple.
func parseMediaQueryList(rule string) []MediaQueryGroup {
	var groups []MediaQueryGroup
	for _, part := range splitMediaQueries(mbStrToLower(phpTrim(rule))) {
		matches := mediaQueryRe.FindAllStringSubmatchIndex(part, -1)
		var grouping MediaQueryGroup
		for _, m := range matches {
			get := func(name string) (string, bool) {
				i := mediaQueryRe.SubexpIndex(name)
				if i < 0 || m[2*i] < 0 {
					return "", false
				}
				return part[m[2*i]:m[2*i+1]], true
			}
			typ, hasType := get("CSS_MEDIA_QUERY_TYPE")
			feature, hasFeature := get("CSS_MEDIA_QUERY_FEATURE")
			cond, hasCond := get("CSS_MEDIA_QUERY_CONDITION")
			op, _ := get("CSS_MEDIA_QUERY_OP")

			var mq MediaQuery
			switch {
			case hasType && typ != "":
				mq = MediaQuery{Feature: "type", Value: strToLowerPtr(typ), Operator: strToLower(op)}
			case hasFeature && feature != "":
				var value *string
				if hasCond {
					value = strToLowerPtr(cond)
				}
				mq = MediaQuery{Feature: strToLower(feature), Value: value, Operator: strToLower(op)}
			default:
				// error handling per css3-mediaqueries: a query that matched
				// neither becomes "not all"
				not := "not"
				all := "all"
				mq = MediaQuery{Feature: "type", Value: &all, Operator: not}
			}
			grouping = append(grouping, mq)
		}
		if len(grouping) > 0 {
			groups = append(groups, grouping)
		}
	}
	return groups
}

func strToLowerPtr(s string) *string {
	t := strToLower(s)
	return &t
}

// mediaQueryRe is PATTERN_MEDIA_QUERY (the /isx flags; \s is spelled out since
// Go's \s misses VT).
var mediaQueryRe = regexp.MustCompile(`(?is)(?:(?:(?:(?P<CSS_MEDIA_QUERY_OP>only|not)[\t\n\v\f\r ]+)?` +
	`(?P<CSS_MEDIA_QUERY_TYPE>all|aural|bitmap|braille|dompdf|embossed|handheld|paged|print|projection|screen|speech|static|tty|tv|visual))|` +
	`(?:\([\t\n\v\f\r ]*(?P<CSS_MEDIA_QUERY_FEATURE>(?:(?:(?:min|max)-)?(?:width|height))|orientation|[^:]*?)` +
	`[\t\n\v\f\r ]*(?:\:[\t\n\v\f\r ]*(?P<CSS_MEDIA_QUERY_CONDITION>.*?)[\t\n\v\f\r ]*)?\)))`)

// splitMediaQueries is preg_split("/\s*(,|\Wor\W)\s*/"): pieces between the
// separators, empty pieces kept (no PREG_SPLIT_NO_EMPTY).
func splitMediaQueries(s string) []string {
	var out []string
	start := 0
	i := 0
	for i < len(s) {
		end, ok := matchMediaSep(s, i)
		if !ok {
			i++
			continue
		}
		out = append(out, s[start:i])
		start = end
		i = end
	}
	out = append(out, s[start:])
	return out
}

// matchMediaSep matches the separator "\s*(,|\Wor\W)\s*" at i (the two \s* are
// greedy).
func matchMediaSep(s string, i int) (int, bool) {
	for sp := countSpaces(s, i); sp >= 0; sp-- {
		p := i + sp
		if p < len(s) && s[p] == ',' {
			p++
		} else if p+3 < len(s) && isNonWord(s[p]) && s[p+1] == 'o' && s[p+2] == 'r' && isNonWord(s[p+3]) {
			p += 4
		} else {
			continue
		}
		p += countSpaces(s, p)
		return p, true
	}
	return 0, false
}

func countSpaces(s string, i int) int {
	n := 0
	for i+n < len(s) && isSpaceByte(s[i+n]) {
		n++
	}
	return n
}

func isNonWord(c byte) bool {
	return !isWordOrDash(c) || c == '-'
}

// Specificity is Stylesheet::specificity: the origin multiple of 0x10000000 plus
// the a<<24|b<<16|c<<8|d selector specificity.
func Specificity(selector string, origin Origin) int64 {
	var a, b, c, d int64
	if selector == "!attr" {
		a = 1
	}
	b = minInt64(int64(strings.Count(selector, "#")), 255)
	c = minInt64(int64(strings.Count(selector, "."))+
		int64(strings.Count(selector, "["))+
		int64(strings.Count(selector, ":"))-
		2*int64(strings.Count(selector, "::")), 255)
	d = minInt64(int64(strings.Count(selector, " "))+
		int64(strings.Count(selector, ">"))+
		int64(strings.Count(selector, "+"))+
		int64(strings.Count(selector, "~"))-
		int64(strings.Count(selector, "~="))+
		int64(strings.Count(selector, "::")), 255)

	// A leading element name lost its leading space on collapsing and removal.
	first := byte(' ')
	if len(selector) > 0 {
		first = selector[0]
	}
	if !byteIn(first, " >.#+~:[") && selector != "*" {
		d++
	}

	return stylesheetOrigins[origin] + ((a << 24) | (b << 16) | (c << 8) | d)
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// ParseString is Stylesheet::parse_string: strip quotes, unescape backslash
// escapes and convert hex escapes (with one optional trailing whitespace byte).
func ParseString(str string) string {
	// Strip string quotes: preg_replace('/^["\']|["\']$/', ...) removes one quote
	// at the start and one at the end (PCRE's $ also matches before a final
	// newline), scanning past the first match before looking for the second.
	if len(str) > 0 && (str[0] == '"' || str[0] == '\'') {
		str = str[1:]
		for i := 0; i < len(str); i++ {
			if (str[i] == '"' || str[i] == '\'') && phpDollarAt(str, i+1) {
				str = str[:i] + str[i+1:]
				break
			}
		}
	} else {
		for i := 0; i < len(str); i++ {
			if (str[i] == '"' || str[i] == '\'') && phpDollarAt(str, i+1) {
				str = str[:i] + str[i+1:]
				break
			}
		}
	}

	// Strip escapes before non-hex characters
	var b strings.Builder
	for i := 0; i < len(str); i++ {
		if str[i] == '\\' && i+1 < len(str) && !isHexByte(str[i+1]) {
			b.WriteByte(str[i+1])
			i++
			continue
		}
		b.WriteByte(str[i])
	}
	str = b.String()

	// Convert escaped hex characters (\A => newline), eating one optional
	// trailing whitespace character
	b.Reset()
	for i := 0; i < len(str); {
		if str[i] != '\\' {
			b.WriteByte(str[i])
			i++
			continue
		}
		j := i + 1
		for j < len(str) && j < i+7 && isHexByte(str[j]) {
			j++
		}
		if j == i+1 {
			b.WriteByte(str[i])
			i++
			continue
		}
		v, _ := strconv.ParseInt(str[i+1:j], 16, 64)
		b.WriteString(mbChr(int(v)))
		i = j
		if i < len(str) && isSpaceByte(str[i]) {
			i++
		}
	}
	return b.String()
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
