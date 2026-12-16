// The Go pipeline of layoutcheck: the fixture's options, the computed styles
// and the frame tree of computedcheck/framecheck, then the layout reflow.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/layout"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/style"
)

// fixtureOptions is the <fixture>.json file render.php reads (dompdf option
// names, plus "paper" and "canvas").
type fixtureOptions struct {
	Paper            []any    `json:"paper"`
	FontHeightRatio  *float64 `json:"fontHeightRatio"`
	DPI              *float64 `json:"dpi"`
	DefaultFont      *string  `json:"defaultFont"`
	DefaultMediaType *string  `json:"defaultMediaType"`
	Subsetting       *bool    `json:"isFontSubsettingEnabled"`
	Raw              map[string]any
}

func loadOptions(fixture string) fixtureOptions {
	var opts fixtureOptions
	path := strings.TrimSuffix(strings.TrimSuffix(fixture, ".html"), ".htm") + ".json"
	data, err := os.ReadFile(path)
	if err != nil {
		return opts
	}
	if err := json.Unmarshal(data, &opts.Raw); err != nil {
		panic(err)
	}
	json.Unmarshal(data, &opts)
	return opts
}

// goDump runs the Go pipeline and dumps the same tree as reference/layout.php.
func goDump(fixture string) string {
	src, err := os.ReadFile(fixture)
	if err != nil {
		panic(err)
	}
	opts := loadOptions(fixture)

	doc := html.Load(src, "")
	frame.PrepareDOM(doc)

	// Options and font metrics, as the document's (render.php's Options)
	fhRatio := 1.1
	if opts.FontHeightRatio != nil {
		fhRatio = *opts.FontHeightRatio
	}
	dpi := 96.0
	if opts.DPI != nil {
		dpi = *opts.DPI
	}
	defaultFont := "serif"
	if opts.DefaultFont != nil {
		defaultFont = *opts.DefaultFont
	}
	mediaType := "screen"
	if opts.DefaultMediaType != nil {
		mediaType = *opts.DefaultMediaType
	}
	subsetting := true
	if opts.Subsetting != nil {
		subsetting = *opts.Subsetting
	}

	paper := [4]float64{0, 0, 612, 792}
	if opts.Paper != nil {
		paper = paperSize(opts.Paper)
	}

	pdompdf := dompdf.NewOptions(rootDir)
	pdompdf.SetFontDir(fontDir)
	pdompdf.SetFontCache(fontDir)
	pdompdf.SetChroot([]string{chroot})
	pdompdf.SetDefaultFont(defaultFont)
	pdompdf.SetFontHeightRatio(fhRatio)
	pdompdf.SetIsFontSubsettingEnabled(subsetting)
	canvas := pdf.NewCanvas(paper, pdf.CanvasOptions{
		FontCache:       fontDir,
		TempDir:         os.TempDir(),
		FontSubsetting:  subsetting,
		FontHeightRatio: fhRatio,
	})
	fm := font.NewMetrics(canvas, pdompdf)

	// The stylesheet and image context of the document: Dompdf::setBasePath
	// sets the base path to the fixture's directory (and a <base href>
	// overrides protocol, host and path in processHtml)
	absFixture, _ := filepath.Abs(fixture)
	protocol, host, basePath := "", "", filepath.Dir(absFixture)+string(os.PathSeparator)
	if base := doc.BaseHref(); base != "" {
		protocol, host, basePath, _ = css.ExplodeURL(base)
	}
	cfg := css.Config{
		Protocol:         protocol,
		Host:             host,
		BasePath:         basePath,
		Chroot:           []string{chroot},
		RootDir:          rootDir,
		DefaultMediaType: mediaType,
		DPI:              dpi,
		PaperWidth:       paper[2],
		PaperHeight:      paper[3],
		AllowedProtocols: allowedProtocols(pdompdf),
	}

	scfg := &style.Config{
		DPI:         dpi,
		DefaultFont: defaultFont,
		FontMetrics: fm,
		PaperSizes:  pdf.PaperSizes,
		PaperSize:   paper,
		Protocol:    protocol,
		Host:        host,
		BasePath:    basePath,
		Chroot:      []string{chroot},
	}
	scfg.AllowedProtocols = map[string][]style.ProtocolRule{}
	for proto, rules := range pdompdf.AllowedProtocols() {
		for _, r := range rules {
			r := r
			scfg.AllowedProtocols[proto] = append(scfg.AllowedProtocols[proto], style.ProtocolRule(r))
		}
	}

	cfg.RegisterFont = func(ff css.FontFace, src css.FontSource) bool {
		// _parse_font_face's $style: the raw family and the computed weight and style
		st := style.New(scfg, int(css.OrigAuthor))
		familyRaw := ""
		for _, d := range ff.Descriptors {
			st.SetProp(d.Property, d.Value, d.Important, false)
			if strings.HasPrefix(d.Property, "font-family") || d.Property == "font_family" {
				familyRaw = strings.Trim(d.Value, " \t\n\r\x0B\"'")
			}
		}
		weight, _ := st.Get("font_weight")
		fstyle, _ := st.Get("font_style")
		return fm.RegisterFont(font.FontStyle{
			Family: familyRaw,
			Weight: fmt.Sprint(weight),
			Style:  fmt.Sprint(fstyle),
		}, src.Path)
	}
	sheet := css.New(cfg)

	// processHtml re-syncs the stylesheet's URL context before every
	// stylesheet load (load_css_file leaves the base path at the loaded
	// file's directory)
	syncContext := func() {
		sheet.SetProtocol(protocol)
		sheet.SetHost(host)
		sheet.SetBasePath(basePath)
	}

	// UA stylesheet first, then the document's stylesheets in order (processHtml)
	sheet.LoadCSSFile(rootDir+"/lib/res/html.css", css.OrigUA)
	syncContext()
	accepted := append(append([]string{}, css.AcceptedGenericMediaType...), mediaType)
	for _, ss := range doc.Stylesheets() {
		syncContext()
		if ss.Link {
			if !linkAccepted(ss, accepted) {
				continue
			}
			if url := css.BuildURL(protocol, host, basePath, ss.Href, []string{chroot}); url != nil {
				sheet.LoadCSSFile(*url, css.OrigAuthor)
			}
		} else {
			if ss.Media != "" && !containsString(accepted, ss.Media) {
				continue
			}
			sheet.LoadCSS(ss.Content, css.OrigAuthor)
		}
		syncContext()
	}

	scfg.Blobs = blobsOf(sheet)

	var styles map[int32]*style.Style
	scfg.RootStyle = func() *style.Style {
		order := css.ElementOrder(doc)
		if len(order) == 0 {
			return nil
		}
		return styles[order[0]]
	}

	styles = sheet.ApplyStyles(doc, scfg, paper[2], paper[3])

	// @page style rules as render() prepares them
	order := css.ElementOrder(doc)
	rootStyle := (*style.Style)(nil)
	if len(order) > 0 {
		rootStyle = styles[order[0]]
	}
	pageStyles := layout.BuildPageStyles(sheet.PageRules(), rootStyle, scfg)

	// Set paper size if defined via CSS
	if size, ok := rootStyle.Computed("size").([2]float64); ok {
		if size[0] != paper[2] || size[1] != paper[3] {
			paper = [4]float64{0, 0, size[0], size[1]}
			canvas = pdf.NewCanvas(paper, pdf.CanvasOptions{
				FontCache:       fontDir,
				TempDir:         os.TempDir(),
				FontSubsetting:  subsetting,
				FontHeightRatio: fhRatio,
			})
			fm.SetCanvas(canvas)
		}
	}

	// Frame construction and the Factory decoration (render()'s frame work)
	tree, err := frame.Build(doc)
	if err != nil {
		panic(err)
	}
	tree.StyleCfg = scfg
	tree.Metrics = fm
	imgCache := newImageCache(pdompdf)
	tree.ResolveImage = imageResolver(imgCache, protocol, host, basePath)
	tree.AssignStyles(styles)
	tree.DecorateAll()

	// The reflow: $root->set_containing_block(0, 0, canvas w, canvas h) and
	// $root->reflow(); OnRender stands in at each page's render step and
	// dumps the tree there, as reference/layout.php's renderer stub does.
	r := layout.New(tree, fm)
	r.SetPageStyles(pageStyles)
	w, h := paper[2], paper[3]
	tree.Frames[tree.Root].SetContainingBlock(nil, nil, &w, &h)
	if renderMode {
		return goRender(r, canvas, fm, protocol, host, basePath, opts.Raw, imgCache)
	}
	var out strings.Builder
	pageNum := 0
	r.OnRender = func(page int32) bool {
		pageNum++
		out.WriteString("page " + strconv.Itoa(pageNum) + "\n")
		out.WriteString(r.Dump())
		return true
	}
	r.Reflow()

	return out.String()
}

// paperSize resolves a ["size", "orientation"] pair as Dompdf::getPaperSize.
// paperSize is Dompdf::getPaperSize for render.php's [size, orientation]: the
// size is a paper name or an [x1, y1, x2, y2] array.
func paperSize(paper []any) [4]float64 {
	size := pdf.PaperSizes["letter"]
	switch p := paper[0].(type) {
	case string:
		if s, ok := pdf.PaperSizes[strings.ToLower(p)]; ok {
			size = s
		}
	case []any:
		for i := 0; i < 4 && i < len(p); i++ {
			v, _ := p[i].(float64)
			size[i] = v
		}
	}
	if len(paper) > 1 {
		if o, _ := paper[1].(string); strings.ToLower(o) == "landscape" {
			size[2], size[3] = size[3], size[2]
		}
	}
	return size
}

func blobsOf(sheet *css.Stylesheet) map[string]string {
	blobs, _ := sheet.Blobs()
	return blobs
}

// allowedProtocols converts the options' protocol rules for the stylesheet loader.
func allowedProtocols(opts *dompdf.Options) map[string][]css.ProtocolRule {
	out := map[string][]css.ProtocolRule{}
	for proto, rules := range opts.AllowedProtocols() {
		for _, r := range rules {
			r := r
			out[proto] = append(out[proto], css.ProtocolRule(r))
		}
	}
	return out
}

// linkAccepted is processHtml's <link rel=stylesheet> acceptance.
func linkAccepted(ss html.Stylesheet, accepted []string) bool {
	rel := strings.ToLower(ss.Rel)
	typ := strings.ToLower(ss.Type)
	if !strings.Contains(rel, "stylesheet") && typ != "text/css" {
		return false
	}
	if strings.Contains(rel, "alternate") {
		return false
	}
	mediaList := strings.FieldsFunc(ss.Media, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == ',' || r == '\r' || r == '\f'
	})
	if len(mediaList) > 0 {
		for _, m := range mediaList {
			if containsString(accepted, strings.ToLower(strings.TrimSpace(m))) {
				return true
			}
		}
		return false
	}
	return true
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
