// Package dompdf is the public API: options, loading, rendering and output.
//
// It ports src/Dompdf.php, src/Options.php, src/Helpers.php from dompdf 3.1.6.
// The Dompdf type here mirrors src/Dompdf.php method by method; the render
// pipeline follows the same order the harness pipelines use
// (harness/cmd/warningscheck/pipeline.go).
package dompdf

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/image"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/style"
)

// allowedLocalFileExtensions is Dompdf::$allowedLocalFileExtensions: the file
// extensions loadHtmlFile accepts for file:// URLs.
var allowedLocalFileExtensions = []string{"htm", "html"}

// validDefaultViews is the list parseDefaultView accepts.
var validDefaultViews = []string{"XYZ", "Fit", "FitH", "FitV", "FitR", "FitB", "FitBH", "FitBV"}

// Dompdf is the dompdf engine: it loads HTML and renders it to PDF. It is the
// port of src/Dompdf.php; the public methods mirror that class one to one.
type Dompdf struct {
	options *Options

	// paperSize is the string name or float list of Dompdf::$paperSize; the
	// resolved four-element media box is GetPaperSize().
	paperSize        any
	paperOrientation string

	baseHost string
	basePath string
	protocol string

	dom         *html.Document
	tree        *frame.Tree
	css         *css.Stylesheet
	canvas      *pdf.Canvas
	fontMetrics *font.Metrics
	imageCache  *image.Cache

	// styleCfg is the style system's environment, built with the stylesheet.
	styleCfg *style.Config

	// defaultView is the meta dompdf.view destination (Dompdf::$defaultView)
	// and its parsed options.
	defaultView        string
	defaultViewOptions []float64

	// warnings is the document's $_dompdf_warnings.
	warnings []string

	// resolved holds the Cache::resolve_url results by resolved URL: the image
	// reflower and the list bullets call the hook again with the resolved URL,
	// where PHP only measures it (FrameDecorator\Image::
	// get_intrinsic_dimensions calls dompdf_getimagesize) and records no
	// warnings. Only a call with a raw URL runs the full resolution.
	resolved map[string]frame.ImageInfo

	// fetcher serves resources for the worker's resource callbacks.
	fetcher ResourceFetcher

	// quirksmode is the document's quirks mode flag (Dompdf::$quirksmode).
	quirksmode bool

	// rendered reports whether render() already ran.
	rendered bool
}

// New is Dompdf::__construct. The options may be nil for the defaults.
func New(options *Options) *Dompdf {
	if options == nil {
		options = NewOptions(defaultRootDir())
	}
	// Options::__construct fills imageByteSizeLimit from the ini memory limit.
	if options.ImageByteSizeLimitNum() < 0 {
		options.SetImageByteSizeLimit(MemoryLimit)
	}
	d := &Dompdf{
		options:          options,
		paperSize:        options.DefaultPaperSize(),
		paperOrientation: options.DefaultPaperOrientation(),
		resolved:         map[string]frame.ImageInfo{},
	}
	size := d.GetPaperSize()
	d.imageCache = image.NewCache(options)
	d.imageCache.WarnSink = &d.warnings
	d.canvas = pdf.NewCanvas(size, d.canvasOptions())
	d.canvas.Images = image.NewGDImages(d.imageCache)
	d.fontMetrics = font.NewMetrics(d.canvas, options)
	d.fontMetrics.WarnSink = &d.warnings
	cfg := d.stylesheetConfig("", "", "", size)
	d.css = css.New(cfg)
	return d
}

// defaultRootDir is the dompdf installation of Options::__construct
// (realpath(__DIR__ . "/../")): the directory holding lib/res/html.css. It is
// found next to the executable (release layout) or from the DOMPDF_GO_ROOT
// environment variable.
func defaultRootDir() string {
	if dir := os.Getenv("DOMPDF_GO_ROOT"); dir != "" {
		return dir
	}
	if exe, err := os.Executable(); err == nil {
		if dir := assetRoot(filepath.Dir(exe)); dir != "" {
			return dir
		}
	}
	return "."
}

// assetRoot returns dir when it holds a dompdf installation (lib/res/html.css).
func assetRoot(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "lib", "res", "html.css")); err == nil {
		return dir
	}
	return ""
}

// GetOptions returns the engine options (Dompdf::getOptions).
func (d *Dompdf) GetOptions() *Options { return d.options }

// SetOption sets one option (Dompdf::set_option).
func (d *Dompdf) SetOption(key string, value any) error {
	return d.options.SetValue(key, value)
}

// SetOptions sets options (Dompdf::set_options).
func (d *Dompdf) SetOptions(attributes map[string]any) error {
	return d.options.Set(attributes)
}

// AddInfo adds a document information entry (Dompdf::addInfo) to the
// current canvas. Render may replace the canvas when the paper size changes,
// and sets Title and the meta entries itself, as dompdf does.
func (d *Dompdf) AddInfo(label, value string) { d.canvas.AddInfo(label, value) }

// GetCanvas returns the PDF canvas (Dompdf::getCanvas), for page text and
// scripts after rendering.
func (d *Dompdf) GetCanvas() *pdf.Canvas { return d.canvas }

// GetCss returns the document's stylesheet (Dompdf::getCss).
func (d *Dompdf) GetCss() *css.Stylesheet { return d.css }

// GetFontMetrics returns the font metrics (Dompdf::getFontMetrics).
func (d *Dompdf) GetFontMetrics() *font.Metrics { return d.fontMetrics }

// GetTree returns the document's frame tree (Dompdf::getTree).
func (d *Dompdf) GetTree() *frame.Tree { return d.tree }

// GetDom returns the parsed HTML document (the Go stand-in for the DOMDocument
// of Dompdf::$dom).
func (d *Dompdf) GetDom() *html.Document { return d.dom }

// Warnings returns the document's $_dompdf_warnings messages.
func (d *Dompdf) Warnings() []string { return d.warnings }

// GetProtocol returns the protocol in use (Dompdf::getProtocol).
func (d *Dompdf) GetProtocol() string { return d.protocol }

// SetProtocol sets the protocol to use (Dompdf::setProtocol).
func (d *Dompdf) SetProtocol(protocol string) { d.protocol = protocol }

// GetBaseHost returns the base host name (Dompdf::getBaseHost).
func (d *Dompdf) GetBaseHost() string { return d.baseHost }

// SetBaseHost sets the base host name (Dompdf::setBaseHost).
func (d *Dompdf) SetBaseHost(baseHost string) { d.baseHost = baseHost }

// GetBasePath returns the base path (Dompdf::getBasePath).
func (d *Dompdf) GetBasePath() string { return d.basePath }

// SetBasePath sets the base path (Dompdf::setBasePath).
func (d *Dompdf) SetBasePath(basePath string) { d.basePath = basePath }

// GetPaperOrientation returns the paper orientation (Dompdf::getPaperOrientation).
func (d *Dompdf) GetPaperOrientation() string { return d.paperOrientation }

// GetPaperSize resolves the paper size to a four-element media box, as
// Dompdf::getPaperSize: a name is looked up in CPDF::$PAPER_SIZES (letter when
// unknown), a list is used as given, and landscape swaps width and height.
func (d *Dompdf) GetPaperSize() [4]float64 {
	size := pdf.PaperSizes["letter"]
	switch p := d.paperSize.(type) {
	case string:
		if s, ok := pdf.PaperSizes[strings.ToLower(p)]; ok {
			size = s
		}
	case []float64:
		for i := 0; i < 4 && i < len(p); i++ {
			size[i] = p[i]
		}
	case [4]float64:
		size = p
	case []any:
		for i := 0; i < 4 && i < len(p); i++ {
			switch v := p[i].(type) {
			case float64:
				size[i] = v
			case int:
				size[i] = float64(v)
			}
		}
	}
	if strings.ToLower(d.paperOrientation) == "landscape" {
		size[2], size[3] = size[3], size[2]
	}
	return size
}

// SetPaper sets the paper size and orientation (Dompdf::setPaper): the canvas
// is rebuilt when the resolved size changes.
func (d *Dompdf) SetPaper(size any, orientation string) {
	current := d.GetPaperSize()
	d.paperSize = size
	d.paperOrientation = orientation
	next := d.GetPaperSize()
	if !lengthEqual(current[2], next[2]) || !lengthEqual(current[3], next[3]) {
		d.canvas = pdf.NewCanvas(next, d.canvasOptions())
		d.canvas.Images = image.NewGDImages(d.imageCache)
		if d.fontMetrics != nil {
			d.fontMetrics.SetCanvas(d.canvas)
		}
	}
}

// ParseDefaultView parses a meta dompdf.view value (Dompdf::parseDefaultView).
func (d *Dompdf) ParseDefaultView(value string) bool {
	parts := strings.Split(strings.TrimSpace(value), ",")
	view := ""
	options := []float64{}
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i == 0 {
			view = p
			continue
		}
		options = append(options, phpFloatval(p))
	}
	for _, v := range validDefaultViews {
		if v == view {
			d.defaultView = view
			d.defaultViewOptions = options
			return true
		}
	}
	return false
}

// SetDefaultView opens the document at a destination (Dompdf's set_default_view).
func (d *Dompdf) SetDefaultView() {
	a, b, c := 0.0, 0.0, 0.0
	if len(d.defaultViewOptions) > 0 {
		a = d.defaultViewOptions[0]
	}
	if len(d.defaultViewOptions) > 1 {
		b = d.defaultViewOptions[1]
	}
	if len(d.defaultViewOptions) > 2 {
		c = d.defaultViewOptions[2]
	}
	d.canvas.SetDefaultView(d.defaultView, a, b, c)
}

// phpFloatval is PHP's float coercion of a string: the leading number, 0 when
// there is none.
func phpFloatval(s string) float64 {
	s = strings.TrimSpace(s)
	sign := 1.0
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		if s[i] == '-' {
			sign = -1
		}
		i++
	}
	digits := false
	dot := false
	start := i
	for i < len(s) {
		c := s[i]
		if c >= '0' && c <= '9' {
			digits = true
			i++
		} else if c == '.' && !dot {
			dot = true
			i++
		} else {
			break
		}
	}
	if !digits {
		return 0
	}
	out, err := strconv.ParseFloat(s[start:i], 64)
	if err != nil {
		return 0
	}
	return sign * out
}

// lengthEqual is Dompdf\Helpers::lengthEqual.
func lengthEqual(a, b float64) bool {
	const epsilon = 1e-8
	const almostZero = 1e-12
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	if a == b || diff < almostZero {
		return true
	}
	max := a
	if b > a {
		max = b
	}
	if max < 0 {
		max = -max
	}
	return diff < epsilon*max
}

// canvasOptions builds the adapter options from the engine options.
func (d *Dompdf) canvasOptions() pdf.CanvasOptions {
	return pdf.CanvasOptions{
		Version:         d.version(),
		FontCache:       d.options.FontCache(),
		TempDir:         d.options.TempDir(),
		FontSubsetting:  d.options.IsFontSubsettingEnabled(),
		FontHeightRatio: d.options.FontHeightRatio(),
	}
}

// version is Dompdf::$version: "dompdf <version>" from the installation's
// VERSION file.
func (d *Dompdf) version() string {
	data, err := os.ReadFile(filepath.Join(d.options.RootDir(), "VERSION"))
	if err != nil {
		return "dompdf"
	}
	v := strings.TrimSpace(string(data))
	if v == "$Format:<%h>$" {
		return "dompdf"
	}
	return "dompdf " + v
}

// stylesheetConfig builds the stylesheet's environment: the document's URL
// context and the Options it reads.
func (d *Dompdf) stylesheetConfig(protocol, host, basePath string, size [4]float64) css.Config {
	d.styleCfg = &style.Config{
		DPI:         float64(d.options.Dpi()),
		DefaultFont: d.options.DefaultFont(),
		FontMetrics: d.fontMetrics,
		PaperSizes:  pdf.PaperSizes,
		PaperSize:   size,
		Protocol:    protocol,
		Host:        host,
		BasePath:    basePath,
		Chroot:      d.options.Chroot(),
		Warnings:    &d.warnings,
	}
	d.styleCfg.AllowedProtocols = d.options.StyleProtocols()
	cfg := css.Config{
		Protocol:         protocol,
		Host:             host,
		BasePath:         basePath,
		Chroot:           d.options.Chroot(),
		RootDir:          d.options.RootDir(),
		DefaultMediaType: d.options.DefaultMediaType(),
		DPI:              float64(d.options.Dpi()),
		PaperWidth:       size[2],
		PaperHeight:      size[3],
		AllowedProtocols: d.options.CSSProtocols(),
		Warnings:         &d.warnings,
	}
	cfg.RegisterFont = d.registerFont
	return cfg
}

// CSSProtocols is AllowedProtocols for the stylesheet and image loaders. Every
// allowed protocol has a key, even one without rules (data:// by default).
func (o *Options) CSSProtocols() map[string][]css.ProtocolRule {
	out := map[string][]css.ProtocolRule{}
	for proto, rules := range o.AllowedProtocols() {
		out[proto] = make([]css.ProtocolRule, 0, len(rules))
		for _, r := range rules {
			out[proto] = append(out[proto], css.ProtocolRule(r))
		}
	}
	return out
}

// StyleProtocols is AllowedProtocols for the style layer's url() resolution,
// keyed like CSSProtocols.
func (o *Options) StyleProtocols() map[string][]style.ProtocolRule {
	out := map[string][]style.ProtocolRule{}
	for proto, rules := range o.AllowedProtocols() {
		out[proto] = make([]style.ProtocolRule, 0, len(rules))
		for _, r := range rules {
			out[proto] = append(out[proto], style.ProtocolRule(r))
		}
	}
	return out
}

// registerFont is FontMetrics::registerFont as the stylesheet's @font-face
// callback (Stylesheet::_parse_font_face calls it for each accepted source).
func (d *Dompdf) registerFont(ff css.FontFace, src css.FontSource) bool {
	// _parse_font_face's $style: the raw family and the computed weight and style
	st := style.New(d.styleCfg, int(css.OrigAuthor))
	familyRaw := ""
	for _, decl := range ff.Descriptors {
		st.SetProp(decl.Property, decl.Value, decl.Important, false)
		if strings.HasPrefix(decl.Property, "font-family") || decl.Property == "font_family" {
			familyRaw = strings.Trim(decl.Value, " \t\n\r\x0B\"'")
		}
	}
	weight, _ := st.Get("font_weight")
	fstyle, _ := st.Get("font_style")
	return d.fontMetrics.RegisterFont(font.FontStyle{
		Family: familyRaw,
		Weight: fmt.Sprint(weight),
		Style:  fmt.Sprint(fstyle),
	}, src.Path)
}
