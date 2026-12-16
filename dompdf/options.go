package dompdf

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/font"
)

// reImageLimit is setImageByteSizeLimit's /^(\d+)([KMG])$/i shorthand match.
var reImageLimit = regexp.MustCompile(`(?i)^(\d+)([KMG])$`)

// reNumericString is is_numeric() for strings: optional white space, sign,
// decimal number and exponent (leading space allowed, trailing not).
var reNumericString = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// ErrPhpEnabled is returned when an option would enable or set isPhpEnabled. The
// option is rejected: there is no PHP interpreter to evaluate embedded
// <script type="text/php"> code with (PLAN.md's out-of-scope note), while
// Options::setIsPhpEnabled in PHP only stores the flag.
var ErrPhpEnabled = errors.New("isPhpEnabled is rejected: embedded PHP evaluation is not supported")

// ArtifactPathValidation is Options' artifactPathValidation callable: it
// receives the path and the option name and returns whether the path may be
// used. As in PHP it must return exactly true to accept.
type ArtifactPathValidation func(path string, option string) bool

// HttpContext is a stream context as Options::getHttpContext returns it: the
// options per wrapper ("http" => [...]), as stream_context_get_options gives.
type HttpContext map[string]map[string]any

// Options is dompdf's Options.php: the engine settings and their defaults.
type Options struct {
	rootDir                 string
	tempDir                 string
	fontDir                 string
	fontCache               string
	chroot                  []string
	allowedProtocols        map[string][]font.ProtocolRule
	artifactPathValidation  ArtifactPathValidation
	logOutputFile           string
	defaultMediaType        string
	defaultPaperSize        any
	defaultPaperOrientation string
	defaultFont             string
	dpi                     int
	fontHeightRatio         float64
	imageByteSizeLimit      any  // int64, float64 or string, as setImageByteSizeLimit stores it
	isPhpEnabled            bool // always false: the option is rejected
	isRemoteEnabled         bool
	allowedRemoteHosts      []string
	isPdfAEnabled           bool
	isJavascriptEnabled     bool
	isHtml5ParserEnabled    bool
	isFontSubsettingEnabled bool
	debugPng                bool
	debugKeepTemp           bool
	debugCss                bool
	debugLayout             bool
	debugLayoutLines        bool
	debugLayoutBlocks       bool
	debugLayoutInline       bool
	debugLayoutPaddingBox   bool
	pdfBackend              string
	pdflibLicense           string
	httpContext             HttpContext
}

// NewOptions sets the Options::__construct defaults: the dompdf installation as root directory,
// its lib/fonts as font directory and cache, the system temp directory, "serif" as default font,
// font_height_ratio 1.1, font subsetting on, remote files off, and the data, file, http and https
// protocols with their validation rules. rootDir is the dompdf installation directory
// (the reference/vendor/dompdf/dompdf copy for the harness).
//
// The PHP constructor derives the image byte size limit from the memory_limit
// ini setting via setImageByteSizeLimit; a Go host has no ini table, so the
// limit stays at its -1 default and SetImageByteSizeLimit mirrors the
// constructor's call when the host knows its memory limit.
func NewOptions(rootDir string) *Options {
	o := &Options{
		rootDir:                 rootDir,
		defaultMediaType:        "screen",
		defaultPaperSize:        "letter",
		defaultPaperOrientation: "portrait",
		defaultFont:             "serif",
		dpi:                     96,
		fontHeightRatio:         1.1,
		imageByteSizeLimit:      int64(-1),
		isJavascriptEnabled:     true,
		isHtml5ParserEnabled:    true,
		isFontSubsettingEnabled: true,
		debugLayoutLines:        true,
		debugLayoutBlocks:       true,
		debugLayoutInline:       true,
		debugLayoutPaddingBox:   true,
		pdfBackend:              "CPDF",
	}
	o.SetChroot([]string{rootDir})
	o.SetTempDir(os.TempDir())
	o.SetFontDir(rootDir + "/lib/fonts")
	o.SetFontCache(o.FontDir())

	version := ""
	if data, err := os.ReadFile(filepath.Join(rootDir, "VERSION")); err == nil {
		if v := strings.TrimSpace(string(data)); v != "" && v != "$Format:<%h>$" {
			version = "/" + v
		}
	}
	o.httpContext = HttpContext{
		"http": {
			"follow_location": false,
			"user_agent":      "Dompdf" + version + " https://github.com/dompdf/dompdf",
		},
	}

	o.SetAllowedProtocols(map[string][]font.ProtocolRule{
		"data://":  nil,
		"file://":  nil,
		"http://":  nil,
		"https://": nil,
	})

	o.artifactPathValidation = o.ValidateArtifactPath

	return o
}

// Set applies an attributes array as Options::set: the keys are normalised to
// setter names (underscores and spaces to camel case, the enable* aliases
// mapped to their setIs* setters) and keys without a setter are ignored.
// Keys are applied in sorted order; SetValue applies a single attribute in
// caller order, like the two-argument set($key, $value) form.
func (o *Options) Set(attributes map[string]any) error {
	keys := make([]string, 0, len(attributes))
	for k := range attributes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var firstErr error
	for _, k := range keys {
		if err := o.SetValue(k, attributes[k]); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SetValue applies one attribute as Options::set($key, $value). Unknown keys
// and keys without a matching setter are ignored (returning nil, as PHP's
// method_exists check silently skips them); the rejected isPhpEnabled keys
// return ErrPhpEnabled.
func (o *Options) SetValue(key string, value any) error {
	switch optionMethod(key) {
	case "rootDir":
		o.SetRootDir(phpStringValue(value))
	case "tempDir":
		o.SetTempDir(phpStringValue(value))
	case "fontDir":
		o.SetFontDir(phpStringValue(value))
	case "fontCache":
		o.SetFontCache(phpStringValue(value))
	case "chroot":
		switch v := value.(type) {
		case string:
			o.SetChroot(explodeComma(v))
		case []string:
			o.SetChroot(v)
		case []any:
			paths := make([]string, 0, len(v))
			for _, item := range v {
				paths = append(paths, phpStringValue(item))
			}
			o.SetChroot(paths)
		}
	case "allowedProtocols":
		o.setAllowedProtocolsAttr(value)
	case "artifactPathValidation":
		if v, ok := value.(ArtifactPathValidation); ok {
			o.SetArtifactPathValidation(v)
		} else if value == nil {
			o.SetArtifactPathValidation(nil)
		}
	case "logOutputFile":
		o.SetLogOutputFile(phpStringValue(value))
	case "defaultMediaType":
		o.SetDefaultMediaType(phpStringValue(value))
	case "defaultPaperSize":
		o.SetDefaultPaperSize(paperSizeValue(value))
	case "defaultPaperOrientation":
		o.SetDefaultPaperOrientation(phpStringValue(value))
	case "defaultFont":
		o.SetDefaultFont(phpStringValue(value))
	case "dpi":
		o.SetDpi(phpIntValue(value))
	case "fontHeightRatio":
		o.SetFontHeightRatio(phpFloatValue(value))
	case "imageByteSizeLimit":
		o.SetImageByteSizeLimit(value)
	case "isPhpEnabled", "enablePhp":
		return ErrPhpEnabled
	case "isRemoteEnabled", "enableRemote":
		o.SetIsRemoteEnabled(phpBoolValue(value))
	case "allowedRemoteHosts":
		if value == nil {
			o.SetAllowedRemoteHosts(nil)
			break
		}
		hosts := phpStringList(value)
		o.SetAllowedRemoteHosts(hosts)
	case "isPdfAEnabled", "enablePdfA":
		o.SetIsPdfAEnabled(phpBoolValue(value))
	case "isJavascriptEnabled", "enableJavascript":
		o.SetIsJavascriptEnabled(phpBoolValue(value))
	case "isHtml5ParserEnabled", "enableHtml5Parser":
		o.SetIsHtml5ParserEnabled(phpBoolValue(value))
	case "isFontSubsettingEnabled", "enableFontSubsetting":
		o.SetIsFontSubsettingEnabled(phpBoolValue(value))
	case "debugPng":
		o.SetDebugPng(phpBoolValue(value))
	case "debugKeepTemp":
		o.SetDebugKeepTemp(phpBoolValue(value))
	case "debugCss":
		o.SetDebugCss(phpBoolValue(value))
	case "debugLayout":
		o.SetDebugLayout(phpBoolValue(value))
	case "debugLayoutLines":
		o.SetDebugLayoutLines(phpBoolValue(value))
	case "debugLayoutBlocks":
		o.SetDebugLayoutBlocks(phpBoolValue(value))
	case "debugLayoutInline":
		o.SetDebugLayoutInline(phpBoolValue(value))
	case "debugLayoutPaddingBox":
		o.SetDebugLayoutPaddingBox(phpBoolValue(value))
	case "pdfBackend":
		o.SetPdfBackend(phpStringValue(value))
	case "pdflibLicense":
		o.SetPdflibLicense(phpStringValue(value))
	case "httpContext":
		if v, ok := value.(HttpContext); ok {
			o.SetHttpContext(v)
		} else if v, ok := value.(map[string]map[string]any); ok {
			o.SetHttpContext(HttpContext(v))
		}
	}
	return nil
}

// Get reads one option as Options::get: the key is normalised like set()'s and
// keys without a getter return nil.
func (o *Options) Get(key string) any {
	switch optionMethod(key) {
	case "rootDir":
		return o.RootDir()
	case "tempDir":
		return o.TempDir()
	case "fontDir":
		return o.FontDir()
	case "fontCache":
		return o.FontCache()
	case "chroot":
		return o.Chroot()
	case "allowedProtocols":
		return o.AllowedProtocols()
	case "artifactPathValidation":
		return o.GetArtifactPathValidation()
	case "logOutputFile":
		return o.GetLogOutputFile()
	case "defaultMediaType":
		return o.DefaultMediaType()
	case "defaultPaperSize":
		return o.DefaultPaperSize()
	case "defaultPaperOrientation":
		return o.DefaultPaperOrientation()
	case "defaultFont":
		return o.DefaultFont()
	case "dpi":
		return o.Dpi()
	case "fontHeightRatio":
		return o.FontHeightRatio()
	case "imageByteSizeLimit":
		return o.GetImageByteSizeLimit()
	case "isPhpEnabled", "enablePhp":
		return o.GetIsPhpEnabled()
	case "isRemoteEnabled", "enableRemote":
		return o.IsRemoteEnabled()
	case "allowedRemoteHosts":
		return o.AllowedRemoteHosts()
	case "isPdfAEnabled", "enablePdfA":
		return o.IsPdfAEnabled()
	case "isJavascriptEnabled", "enableJavascript":
		return o.IsJavascriptEnabled()
	case "isHtml5ParserEnabled", "enableHtml5Parser":
		return o.IsHtml5ParserEnabled()
	case "isFontSubsettingEnabled", "enableFontSubsetting":
		return o.IsFontSubsettingEnabled()
	case "debugPng":
		return o.DebugPng()
	case "debugKeepTemp":
		return o.DebugKeepTemp()
	case "debugCss":
		return o.DebugCss()
	case "debugLayout":
		return o.DebugLayout()
	case "debugLayoutLines":
		return o.DebugLayoutLines()
	case "debugLayoutBlocks":
		return o.DebugLayoutBlocks()
	case "debugLayoutInline":
		return o.DebugLayoutInline()
	case "debugLayoutPaddingBox":
		return o.DebugLayoutPaddingBox()
	case "pdfBackend":
		return o.PdfBackend()
	case "pdflibLicense":
		return o.PdflibLicense()
	case "httpContext":
		return o.GetHttpContext()
	}
	return nil
}

// optionMethod is Options::set and Options::get's key mapping:
// lcfirst(str_replace(' ', ”, ucwords(str_replace('_', ' ', $key)))), with the
// enable* aliases folded onto their is* names. The aliases match exactly (PHP
// compares ===), while the setter lookup that follows is case-insensitive (PHP's
// method_exists), so "DEFAULT_FONT" works but "ENABLE_PHP" does not.
func optionMethod(key string) string {
	name := lcfirst(phpUcwords(strings.ReplaceAll(key, "_", " ")))
	name = strings.ReplaceAll(name, " ", "")
	switch name {
	case "enablePhp":
		return "isPhpEnabled"
	case "enableRemote":
		return "isRemoteEnabled"
	case "enablePdfA":
		return "isPdfAEnabled"
	case "enableJavascript":
		return "isJavascriptEnabled"
	case "enableHtml5Parser":
		return "isHtml5ParserEnabled"
	case "enableFontSubsetting":
		return "isFontSubsettingEnabled"
	}
	if canonical, ok := canonicalOptionMethods[strings.ToLower(name)]; ok {
		return canonical
	}
	return name
}

// canonicalOptionMethods maps the lower-cased setter names to their canonical
// spelling, as PHP's case-insensitive method_exists finds setDefaultFont for
// "setDEFAULTFONT".
var canonicalOptionMethods = map[string]string{
	"rootdir":                 "rootDir",
	"tempdir":                 "tempDir",
	"fontdir":                 "fontDir",
	"fontcache":               "fontCache",
	"chroot":                  "chroot",
	"allowedprotocols":        "allowedProtocols",
	"artifactpathvalidation":  "artifactPathValidation",
	"logoutputfile":           "logOutputFile",
	"defaultmediatype":        "defaultMediaType",
	"defaultpapersize":        "defaultPaperSize",
	"defaultpaperorientation": "defaultPaperOrientation",
	"defaultfont":             "defaultFont",
	"dpi":                     "dpi",
	"fontheightratio":         "fontHeightRatio",
	"imagebytesizelimit":      "imageByteSizeLimit",
	"isphpenabled":            "isPhpEnabled",
	"isremoteenabled":         "isRemoteEnabled",
	"allowedremotehosts":      "allowedRemoteHosts",
	"ispdfaenabled":           "isPdfAEnabled",
	"isjavascriptenabled":     "isJavascriptEnabled",
	"ishtml5parserenabled":    "isHtml5ParserEnabled",
	"isfontsubsettingenabled": "isFontSubsettingEnabled",
	"debugpng":                "debugPng",
	"debugkeeptemp":           "debugKeepTemp",
	"debugcss":                "debugCss",
	"debuglayout":             "debugLayout",
	"debuglayoutlines":        "debugLayoutLines",
	"debuglayoutblocks":       "debugLayoutBlocks",
	"debuglayoutinline":       "debugLayoutInline",
	"debuglayoutpaddingbox":   "debugLayoutPaddingBox",
	"pdfbackend":              "pdfBackend",
	"pdfliblicense":           "pdflibLicense",
	"httpcontext":             "httpContext",
}

// phpUcwords is ucwords() with its default word separators: the first
// character of the string and of every run following a separator is
// upper-cased (ASCII only, as PHP without mbstring overload).
func phpUcwords(s string) string {
	b := []byte(s)
	prevSep := true
	for i, c := range b {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' {
			prevSep = true
			continue
		}
		if prevSep && c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
		prevSep = false
	}
	return string(b)
}

// lcfirst is lcfirst(): the first character lower-cased (ASCII only).
func lcfirst(s string) string {
	if s == "" {
		return s
	}
	b := []byte(s)
	if b[0] >= 'A' && b[0] <= 'Z' {
		b[0] = b[0] - 'A' + 'a'
	}
	return string(b)
}

// SetAllowedProtocols sets the protocol whitelist, as Options::setAllowedProtocols: protocols
// without rules get their default rule (local file and phar validation, remote host validation).
func (o *Options) SetAllowedProtocols(protocols map[string][]font.ProtocolRule) {
	o.allowedProtocols = map[string][]font.ProtocolRule{}
	for protocol, rules := range protocols {
		o.AddAllowedProtocol(protocol, rules...)
	}
}

// setAllowedProtocolsAttr is setAllowedProtocols for Options::set values:
// ["protocol://", ...] or ["protocol://" => ["rules" => [rule names]]], where a
// rule name is one of validateLocalUri, validateRemoteUri, validatePharUri.
func (o *Options) setAllowedProtocolsAttr(value any) {
	protocols := map[string][]font.ProtocolRule{}
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				protocols[s] = nil
			}
		}
	case []string:
		for _, s := range v {
			protocols[s] = nil
		}
	case map[string]any:
		for protocol, config := range v {
			rules := []font.ProtocolRule(nil)
			if cfg, ok := config.(map[string]any); ok {
				if list, ok := cfg["rules"].([]any); ok {
					for _, item := range list {
						switch rule := item.(type) {
						case font.ProtocolRule:
							rules = append(rules, rule)
						case func(string) (bool, string):
							rules = append(rules, font.ProtocolRule(rule))
						case string:
							if named := o.protocolRuleByName(rule); named != nil {
								rules = append(rules, named)
							}
						}
					}
				}
			}
			protocols[protocol] = rules
		}
	case map[string][]font.ProtocolRule:
		for protocol, rules := range v {
			protocols[protocol] = rules
		}
	default:
		return
	}
	o.allowedProtocols = map[string][]font.ProtocolRule{}
	keys := make([]string, 0, len(protocols))
	for k := range protocols {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, protocol := range keys {
		o.AddAllowedProtocol(protocol, protocols[protocol]...)
	}
}

// protocolRuleByName resolves a rule name as the Options::setAllowedProtocols
// rules would name the validate methods.
func (o *Options) protocolRuleByName(name string) font.ProtocolRule {
	switch name {
	case "validateLocalUri":
		return o.ValidateLocalUri
	case "validateRemoteUri":
		return o.ValidateRemoteUri
	case "validatePharUri":
		return o.ValidatePharUri
	}
	return nil
}

// AddAllowedProtocol adds a protocol to the whitelist, as Options::addAllowedProtocol.
func (o *Options) AddAllowedProtocol(protocol string, rules ...font.ProtocolRule) {
	if o.allowedProtocols == nil {
		o.allowedProtocols = map[string][]font.ProtocolRule{}
	}
	protocol = strings.ToLower(protocol)
	if len(rules) == 0 {
		switch protocol {
		case "data://":
		case "file://":
			rules = []font.ProtocolRule{o.ValidateLocalUri}
		case "http://", "https://":
			rules = []font.ProtocolRule{o.ValidateRemoteUri}
		case "phar://":
			rules = []font.ProtocolRule{o.ValidatePharUri}
		}
	}
	o.allowedProtocols[protocol] = rules
}

// AllowedProtocols returns the protocol whitelist with its rules, as Options::getAllowedProtocols.
func (o *Options) AllowedProtocols() map[string][]font.ProtocolRule { return o.allowedProtocols }

// RootDir returns the dompdf installation directory, as Options::getRootDir.
func (o *Options) RootDir() string { return o.rootDir }

// SetRootDir sets the dompdf installation directory, as Options::setRootDir.
func (o *Options) SetRootDir(dir string) {
	if o.artifactPathValidation == nil || o.artifactPathValidation(dir, "rootDir") {
		o.rootDir = dir
	}
}

// TempDir returns the temporary directory, as Options::getTempDir.
func (o *Options) TempDir() string { return o.tempDir }

// SetTempDir sets the temporary directory, as Options::setTempDir.
func (o *Options) SetTempDir(dir string) {
	if o.artifactPathValidation == nil || o.artifactPathValidation(dir, "tempDir") {
		o.tempDir = dir
	}
}

// FontDir returns the user font directory, as Options::getFontDir.
func (o *Options) FontDir() string { return o.fontDir }

// SetFontDir sets the user font directory, as Options::setFontDir.
func (o *Options) SetFontDir(dir string) {
	if o.artifactPathValidation == nil || o.artifactPathValidation(dir, "fontDir") {
		o.fontDir = dir
	}
}

// FontCache returns the font metrics cache directory, as Options::getFontCache.
func (o *Options) FontCache() string { return o.fontCache }

// SetFontCache sets the font metrics cache directory, as Options::setFontCache.
func (o *Options) SetFontCache(dir string) {
	if o.artifactPathValidation == nil || o.artifactPathValidation(dir, "fontCache") {
		o.fontCache = dir
	}
}

// Chroot returns the local file whitelist directories, as Options::getChroot.
func (o *Options) Chroot() []string { return o.chroot }

// SetChroot sets the local file whitelist directories, as Options::setChroot.
func (o *Options) SetChroot(chroot []string) {
	o.chroot = append([]string(nil), chroot...)
}

// GetArtifactPathValidation returns the artifact path validator, as Options::getArtifactPathValidation.
func (o *Options) GetArtifactPathValidation() ArtifactPathValidation {
	return o.artifactPathValidation
}

// SetArtifactPathValidation sets the artifact path validator, as Options::setArtifactPathValidation.
func (o *Options) SetArtifactPathValidation(validator ArtifactPathValidation) {
	o.artifactPathValidation = validator
}

// GetLogOutputFile returns the render log file, as Options::getLogOutputFile.
func (o *Options) GetLogOutputFile() string { return o.logOutputFile }

// SetLogOutputFile sets the render log file, as Options::setLogOutputFile.
func (o *Options) SetLogOutputFile(file string) {
	if o.artifactPathValidation == nil || o.artifactPathValidation(file, "logOutputFile") {
		o.logOutputFile = file
	}
}

// DefaultMediaType returns the applied media type, as Options::getDefaultMediaType.
func (o *Options) DefaultMediaType() string { return o.defaultMediaType }

// SetDefaultMediaType sets the applied media type, as Options::setDefaultMediaType.
func (o *Options) SetDefaultMediaType(mediaType string) { o.defaultMediaType = mediaType }

// DefaultPaperSize returns the default paper size, as Options::getDefaultPaperSize.
func (o *Options) DefaultPaperSize() any { return o.defaultPaperSize }

// SetDefaultPaperSize sets the default paper size, as Options::setDefaultPaperSize.
func (o *Options) SetDefaultPaperSize(size any) { o.defaultPaperSize = paperSizeValue(size) }

// DefaultPaperOrientation returns the default paper orientation, as Options::getDefaultPaperOrientation.
func (o *Options) DefaultPaperOrientation() string { return o.defaultPaperOrientation }

// SetDefaultPaperOrientation sets the default paper orientation, as Options::setDefaultPaperOrientation.
func (o *Options) SetDefaultPaperOrientation(orientation string) {
	o.defaultPaperOrientation = orientation
}

// DefaultFont returns the default font family, as Options::getDefaultFont.
func (o *Options) DefaultFont() string { return o.defaultFont }

// SetDefaultFont sets the default font family, as Options::setDefaultFont: empty resets to "serif".
func (o *Options) SetDefaultFont(font string) {
	if s := strings.Trim(font, " \t\n\r\x00\x0B"); font != "" && s != "" {
		o.defaultFont = font
	} else {
		o.defaultFont = "serif"
	}
}

// Dpi returns the image and font DPI, as Options::getDpi.
func (o *Options) Dpi() int { return o.dpi }

// SetDpi sets the image and font DPI, as Options::setDpi.
func (o *Options) SetDpi(dpi int) { o.dpi = dpi }

// FontHeightRatio returns the font height ratio, as Options::getFontHeightRatio.
func (o *Options) FontHeightRatio() float64 { return o.fontHeightRatio }

// SetFontHeightRatio sets the font height ratio, as Options::setFontHeightRatio.
func (o *Options) SetFontHeightRatio(ratio float64) { o.fontHeightRatio = ratio }

// GetImageByteSizeLimit returns the image byte size limit as stored, as
// Options::getImageByteSizeLimit: an int, a float or a numeric string
// depending on what setImageByteSizeLimit was given.
func (o *Options) GetImageByteSizeLimit() any { return o.imageByteSizeLimit }

// ImageByteSizeLimitNum returns the image byte size limit as a number, for the
// loose numeric comparisons Options' consumers make.
func (o *Options) ImageByteSizeLimitNum() float64 { return phpNumberValue(o.imageByteSizeLimit) }

// SetImageByteSizeLimit sets the maximum in-memory image size, as
// Options::setImageByteSizeLimit: "128M"-style shorthand is converted to
// bytes, other values are kept as-is (including numeric strings) when they are
// numeric and positive, -1 otherwise.
func (o *Options) SetImageByteSizeLimit(v any) {
	// Convert shorthand notation to bytes
	s := phpStringValue(v)
	if m := reImageLimit.FindStringSubmatch(s); m != nil {
		n := any(phpIntCast(m[1]))
		n = phpMul(n, 1024)
		if strings.EqualFold(m[2], "M") || strings.EqualFold(m[2], "G") {
			n = phpMul(n, 1024)
		}
		if strings.EqualFold(m[2], "G") {
			n = phpMul(n, 1024)
		}
		v = n
	}
	if phpIsNumeric(v) {
		if phpNumberValue(v) > 0 {
			o.imageByteSizeLimit = v
		} else {
			o.imageByteSizeLimit = int64(-1)
		}
	}
}

// IsFontSubsettingEnabled reports whether font subsetting is on, as Options::getIsFontSubsettingEnabled.
func (o *Options) IsFontSubsettingEnabled() bool { return o.isFontSubsettingEnabled }

// SetIsFontSubsettingEnabled turns font subsetting on or off, as Options::setIsFontSubsettingEnabled.
func (o *Options) SetIsFontSubsettingEnabled(enabled bool) { o.isFontSubsettingEnabled = enabled }

// GetIsPhpEnabled reports whether embedded PHP is on, as Options::getIsPhpEnabled.
// The option is rejected, so it is always false.
func (o *Options) GetIsPhpEnabled() bool { return false }

// SetIsPhpEnabled rejects the option, as documented in PLAN.md's out-of-scope
// note: there is no PHP interpreter, so embedded PHP cannot be evaluated. PHP's
// Options::setIsPhpEnabled stores the flag; this port returns ErrPhpEnabled and
// leaves the option off.
func (o *Options) SetIsPhpEnabled(enabled bool) error { return ErrPhpEnabled }

// IsRemoteEnabled reports whether remote files may be loaded, as Options::isRemoteEnabled.
func (o *Options) IsRemoteEnabled() bool { return o.isRemoteEnabled }

// SetIsRemoteEnabled turns remote file loading on or off, as Options::setIsRemoteEnabled.
func (o *Options) SetIsRemoteEnabled(enabled bool) { o.isRemoteEnabled = enabled }

// AllowedRemoteHosts returns the remote host whitelist, as Options::getAllowedRemoteHosts.
func (o *Options) AllowedRemoteHosts() []string { return o.allowedRemoteHosts }

// SetAllowedRemoteHosts sets the remote host whitelist, as Options::setAllowedRemoteHosts.
func (o *Options) SetAllowedRemoteHosts(hosts []string) {
	if hosts == nil {
		o.allowedRemoteHosts = nil
		return
	}
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, mbStrToLower(host))
	}
	o.allowedRemoteHosts = out
}

// IsPdfAEnabled reports whether PDF/A mode is on, as Options::getIsPdfAEnabled.
func (o *Options) IsPdfAEnabled() bool { return o.isPdfAEnabled }

// SetIsPdfAEnabled turns PDF/A mode on or off, as Options::setIsPdfAEnabled.
func (o *Options) SetIsPdfAEnabled(enabled bool) { o.isPdfAEnabled = enabled }

// IsJavascriptEnabled reports whether inline PDF JavaScript is embedded, as Options::getIsJavascriptEnabled.
func (o *Options) IsJavascriptEnabled() bool { return o.isJavascriptEnabled }

// SetIsJavascriptEnabled turns inline PDF JavaScript on or off, as Options::setIsJavascriptEnabled.
func (o *Options) SetIsJavascriptEnabled(enabled bool) { o.isJavascriptEnabled = enabled }

// IsHtml5ParserEnabled reports the deprecated HTML5 parser flag, as Options::getIsHtml5ParserEnabled.
func (o *Options) IsHtml5ParserEnabled() bool { return o.isHtml5ParserEnabled }

// SetIsHtml5ParserEnabled sets the deprecated HTML5 parser flag, as Options::setIsHtml5ParserEnabled.
func (o *Options) SetIsHtml5ParserEnabled(enabled bool) { o.isHtml5ParserEnabled = enabled }

// DebugPng reports the debug PNG flag, as Options::getDebugPng.
func (o *Options) DebugPng() bool { return o.debugPng }

// SetDebugPng sets the debug PNG flag, as Options::setDebugPng.
func (o *Options) SetDebugPng(debugPng bool) { o.debugPng = debugPng }

// DebugKeepTemp reports whether temporary files are kept, as Options::getDebugKeepTemp.
func (o *Options) DebugKeepTemp() bool { return o.debugKeepTemp }

// SetDebugKeepTemp sets whether temporary files are kept, as Options::setDebugKeepTemp.
func (o *Options) SetDebugKeepTemp(debugKeepTemp bool) { o.debugKeepTemp = debugKeepTemp }

// DebugCss reports the debug CSS flag, as Options::getDebugCss.
func (o *Options) DebugCss() bool { return o.debugCss }

// SetDebugCss sets the debug CSS flag, as Options::setDebugCss.
func (o *Options) SetDebugCss(debugCss bool) { o.debugCss = debugCss }

// DebugLayout reports the debug layout flag, as Options::getDebugLayout.
func (o *Options) DebugLayout() bool { return o.debugLayout }

// SetDebugLayout sets the debug layout flag, as Options::setDebugLayout.
func (o *Options) SetDebugLayout(debugLayout bool) { o.debugLayout = debugLayout }

// DebugLayoutBlocks reports the debug block boxes flag, as Options::getDebugLayoutBlocks.
func (o *Options) DebugLayoutBlocks() bool { return o.debugLayoutBlocks }

// SetDebugLayoutBlocks sets the debug block boxes flag, as Options::setDebugLayoutBlocks.
func (o *Options) SetDebugLayoutBlocks(debugLayoutBlocks bool) {
	o.debugLayoutBlocks = debugLayoutBlocks
}

// DebugLayoutInline reports the debug inline boxes flag, as Options::getDebugLayoutInline.
func (o *Options) DebugLayoutInline() bool { return o.debugLayoutInline }

// SetDebugLayoutInline sets the debug inline boxes flag, as Options::setDebugLayoutInline.
func (o *Options) SetDebugLayoutInline(debugLayoutInline bool) {
	o.debugLayoutInline = debugLayoutInline
}

// DebugLayoutLines reports the debug line boxes flag, as Options::getDebugLayoutLines.
func (o *Options) DebugLayoutLines() bool { return o.debugLayoutLines }

// SetDebugLayoutLines sets the debug line boxes flag, as Options::setDebugLayoutLines.
func (o *Options) SetDebugLayoutLines(debugLayoutLines bool) {
	o.debugLayoutLines = debugLayoutLines
}

// DebugLayoutPaddingBox reports the debug padding boxes flag, as Options::getDebugLayoutPaddingBox.
func (o *Options) DebugLayoutPaddingBox() bool { return o.debugLayoutPaddingBox }

// SetDebugLayoutPaddingBox sets the debug padding boxes flag, as Options::setDebugLayoutPaddingBox.
func (o *Options) SetDebugLayoutPaddingBox(debugLayoutPaddingBox bool) {
	o.debugLayoutPaddingBox = debugLayoutPaddingBox
}

// PdfBackend returns the PDF backend name, as Options::getPdfBackend.
func (o *Options) PdfBackend() string { return o.pdfBackend }

// SetPdfBackend sets the PDF backend name, as Options::setPdfBackend.
func (o *Options) SetPdfBackend(pdfBackend string) { o.pdfBackend = pdfBackend }

// PdflibLicense returns the PDFlib license key, as Options::getPdflibLicense.
func (o *Options) PdflibLicense() string { return o.pdflibLicense }

// SetPdflibLicense sets the PDFlib license key, as Options::setPdflibLicense.
func (o *Options) SetPdflibLicense(pdflibLicense string) { o.pdflibLicense = pdflibLicense }

// GetHttpContext returns the HTTP context, as Options::getHttpContext.
func (o *Options) GetHttpContext() HttpContext { return o.httpContext }

// SetHttpContext sets the HTTP context, as Options::setHttpContext: an array of
// wrapper options is stored as the stream context's options.
func (o *Options) SetHttpContext(httpContext HttpContext) { o.httpContext = httpContext }

// ValidateArtifactPath checks an operational artifact path, as
// Options::validateArtifactPath: null (an empty path here) is accepted,
// unparseable URLs and phar schemes are rejected.
func (o *Options) ValidateArtifactPath(path string, option string) bool {
	parsed, ok := parseURL(path)
	if !ok {
		return false
	}
	if scheme, has := parsed["scheme"]; has && strings.ToLower(scheme) == "phar" {
		return false
	}
	return true
}

// ValidateLocalUri checks a local URI against the chroot whitelist, as Options::validateLocalUri.
func (o *Options) ValidateLocalUri(uri string) (bool, string) {
	if uri == "" {
		return false, "The URI must not be empty."
	}

	realfile := realpath(strings.ReplaceAll(uri, "file://", ""))
	if realfile == "" {
		return false, "File not found."
	}

	dirs := append(append([]string(nil), o.chroot...), o.rootDir)
	for _, chrootPath := range dirs {
		chrootPath = realpath(chrootPath)
		if chrootPath == "" {
			continue
		}

		normalizedChrootPath := strings.TrimRight(chrootPath, string(os.PathSeparator)) + string(os.PathSeparator)
		if realfile == chrootPath || strings.HasPrefix(realfile, normalizedChrootPath) {
			return true, ""
		}
	}
	return false, "Permission denied. The file could not be found under the paths specified by Options::chroot."
}

// ValidatePharUri checks a phar URI, as Options::validatePharUri. phar is out of scope.
func (o *Options) ValidatePharUri(uri string) (bool, string) {
	if uri == "" {
		return false, "The URI must not be empty."
	}
	file := ""
	if i := strings.Index(uri, ".phar"); i >= 0 {
		file = uri[:i+5]
		if len(file) > 7 {
			file = file[7:]
		} else {
			file = ""
		}
	}
	return o.ValidateLocalUri(file)
}

// ValidateRemoteUri checks a remote URI, as Options::validateRemoteUri.
func (o *Options) ValidateRemoteUri(uri string) (bool, string) {
	if uri == "" {
		return false, "The URI must not be empty."
	}

	if !o.isRemoteEnabled {
		return false, "Remote file requested, but remote file download is disabled."
	}

	if len(o.allowedRemoteHosts) > 0 {
		host := mbStrToLower(urlHost(uri))
		allowed := false
		for _, h := range o.allowedRemoteHosts {
			if h == host {
				allowed = true
				break
			}
		}
		if !allowed {
			return false, "Remote host is not in allowed list: " + host
		}
	}

	return true, ""
}

// realpath is PHP's realpath: the absolute, symlink-resolved path, or "" when it does not exist.
func realpath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ""
	}
	return resolved
}

// parseURL is PHP's parse_url for the parts Options reads: the scheme and host,
// with PHP's false result for malformed URLs (empty or bad authority, a
// non-numeric or out-of-range port). Keys: scheme, host, port, path, query,
// fragment, user, pass. Behaviours pinned against PHP 8.3: ":" is false while
// ":a" and "::" are paths, "a:" keeps no path key, "C:/x" takes "C" as scheme,
// an empty port ("http://x:/y") is dropped, and a bracket host keeps its
// brackets ("[::1]").
func parseURL(rawurl string) (map[string]string, bool) {
	if rawurl == ":" {
		return nil, false
	}
	rest := rawurl
	out := map[string]string{}

	if i := strings.IndexByte(rest, '#'); i >= 0 {
		out["fragment"] = rest[i+1:]
		rest = rest[:i]
	}
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		out["query"] = rest[i+1:]
		rest = rest[:i]
	}

	// scheme: a colon introduces one when the part before it is a valid
	// scheme ([a-zA-Z][a-zA-Z0-9+\-.]*), whatever follows ("C:/x" takes "C")
	if i := strings.IndexByte(rest, ':'); i >= 0 {
		valid := i > 0 && isURLAlpha(rest[0])
		for j := 1; valid && j < i; j++ {
			c := rest[j]
			if !isURLAlpha(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
				valid = false
			}
		}
		if valid {
			out["scheme"] = rest[:i]
			rest = rest[i+1:]
		}
	}

	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		end := strings.IndexByte(rest, '/')
		if end < 0 {
			end = len(rest)
		}
		authority := rest[:end]
		rest = rest[end:]
		if authority == "" {
			return nil, false
		}

		// user and pass: split at the last "@"
		if i := strings.LastIndexByte(authority, '@'); i >= 0 {
			userinfo := authority[:i]
			authority = authority[i+1:]
			if i := strings.IndexByte(userinfo, ':'); i >= 0 {
				out["user"] = userinfo[:i]
				out["pass"] = userinfo[i+1:]
			} else {
				out["user"] = userinfo
			}
		}

		// host and port
		if strings.HasPrefix(authority, "[") {
			end := strings.IndexByte(authority, ']')
			if end >= 0 {
				out["host"] = authority[:end+1]
				authority = authority[end+1:]
				if strings.HasPrefix(authority, ":") {
					out["port"] = authority[1:]
				} else if authority != "" {
					return nil, false
				}
			} else if i := strings.LastIndexByte(authority, ':'); i >= 0 {
				out["host"] = authority[:i]
				out["port"] = authority[i+1:]
			} else {
				out["host"] = authority
			}
		} else if i := strings.IndexByte(authority, ':'); i >= 0 {
			out["host"] = authority[:i]
			out["port"] = authority[i+1:]
		} else {
			out["host"] = authority
		}

		if out["host"] == "" {
			return nil, false
		}
		if port, ok := out["port"]; ok {
			if port == "" {
				delete(out, "port")
			} else {
				n, err := strconv.Atoi(port)
				if err != nil || n > 65535 {
					return nil, false
				}
			}
		}
	}

	if rest != "" {
		out["path"] = rest
	} else if _, hasScheme := out["scheme"]; !hasScheme {
		out["path"] = ""
	}
	return out, true
}

// urlHost is parse_url($uri, PHP_URL_HOST): "" when there is no host.
func urlHost(uri string) string {
	parsed, ok := parseURL(uri)
	if !ok {
		return ""
	}
	return parsed["host"]
}

func isURLAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// explodeComma is setChroot's explode($delimiter, $chroot) with the default
// "," delimiter: every occurrence splits, and an empty string yields [""].
func explodeComma(s string) []string {
	return strings.Split(s, ",")
}

// paperSizeValue normalises setDefaultPaperSize's string|float[] value.
func paperSizeValue(v any) any {
	switch size := v.(type) {
	case []any:
		out := make([]float64, 0, len(size))
		for _, x := range size {
			out = append(out, phpFloatValue(x))
		}
		return out
	case []float64:
		return append([]float64(nil), size...)
	}
	return v
}

func phpStringValue(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	case bool:
		if s {
			return "1"
		}
		return ""
	case int:
		return strconv.Itoa(s)
	case int64:
		return strconv.FormatInt(s, 10)
	case float64:
		return phpFloatString(s)
	}
	return ""
}

func phpFloatString(f float64) string {
	// PHP casts floats to strings with the precision ini setting (14)
	return strconv.FormatFloat(f, 'G', 14, 64)
}

func phpIntValue(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
			return int(f)
		}
	}
	return 0
}

func phpFloatValue(v any) float64 {
	return phpNumberValue(v)
}

func phpBoolValue(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case int:
		return b != 0
	case int64:
		return b != 0
	case float64:
		return b != 0
	case string:
		return b != "" && b != "0"
	}
	return false
}

func phpStringList(v any) []string {
	switch list := v.(type) {
	case []string:
		return append([]string(nil), list...)
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			out = append(out, phpStringValue(item))
		}
		return out
	}
	return nil
}

// phpIsNumeric is is_numeric() for the values setImageByteSizeLimit sees:
// numbers always, and strings of optional white space, sign, decimal number
// and exponent (leading space allowed, trailing not).
func phpIsNumeric(v any) bool {
	switch n := v.(type) {
	case int, int64, float64:
		return true
	case string:
		return reNumericString.MatchString(n)
	}
	return false
}

// phpNumberValue is PHP's numeric coercion of a value.
func phpNumberValue(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f
	}
	return 0
}

// phpIntCast is PHP's (int) cast of a numeric string: it saturates at the
// platform integer range.
func phpIntCast(s string) int64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	if f >= math.MaxInt64 {
		return math.MaxInt64
	}
	if f <= math.MinInt64 {
		return math.MinInt64
	}
	return int64(f)
}

// phpMul multiplies like PHP integer arithmetic: an overflow becomes a float.
func phpMul(a any, b int64) any {
	switch x := a.(type) {
	case int64:
		if x != 0 && (b > math.MaxInt64/x || b < math.MinInt64/x) {
			return float64(x) * float64(b)
		}
		return x * b
	case float64:
		return x * float64(b)
	}
	return int64(0)
}

// mbStrToLower is mb_strtolower($s, "UTF-8"): Unicode simple case folding.
func mbStrToLower(s string) string { return strings.ToLower(s) }
