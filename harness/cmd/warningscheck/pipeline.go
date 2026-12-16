// The Go pipeline of warningscheck: the same document flow as dompdf's
// render() (processHtml's stylesheet loading, apply_styles, frame decoration,
// reflow and rendering), with every Helpers::record_warnings site appending to
// one shared $_dompdf_warnings sink in PHP's recording order.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/image"
	"github.com/onpaysb/dompdf-go/layout"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/render"
	"github.com/onpaysb/dompdf-go/style"
)

var (
	root     string
	rootDir  string
	fontDir  string
	memLimit = "1G" // fixtures.PHPArgs' memory_limit
)

// phpRealpath is PHP's realpath on this platform: the absolute path with its
// on-disk case, which differs from the working directory's typed case on
// Windows.
func phpRealpath(p string) string {
	args := append(append([]string{}, fixtures.PHPArgs...), "-r", "echo realpath($argv[1]);", p)
	out, err := exec.Command("php", args...).Output()
	if err != nil {
		panic(err)
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		return s
	}
	return p
}

// loadOptions reads the <fixture>.json render.php reads: dompdf option names,
// plus "paper" and "canvas".
func loadOptions(fixture string) map[string]any {
	path := strings.TrimSuffix(strings.TrimSuffix(fixture, ".html"), ".htm") + ".json"
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		panic(err)
	}
	delete(raw, "paper")
	delete(raw, "canvas")
	return raw
}

// paperPair reads the ["size", "orientation"] pair of a fixture's json.
func paperPair(fixture string) []any {
	path := strings.TrimSuffix(strings.TrimSuffix(fixture, ".html"), ".htm") + ".json"
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	paper, _ := raw["paper"].([]any)
	return paper
}

// goWarnings runs the Go pipeline on a fixture and returns the collected
// $_dompdf_warnings messages in recording order.
func goWarnings(fixture string) []string {
	return runPipeline(fixture, nil)
}

// runPipeline runs the Go pipeline on a fixture: with a recorder the drawing
// calls land in it (the debug options render comparison) instead of the canvas.
func runPipeline(fixture string, rec *recorder) []string {
	src, err := os.ReadFile(fixture)
	if err != nil {
		panic(err)
	}
	absFixture, _ := filepath.Abs(fixture)
	chroot := filepath.Dir(absFixture)
	for d := chroot; filepath.Dir(d) != d; d = filepath.Dir(d) {
		if filepath.Base(d) == "fixtures" {
			chroot = d
			break
		}
	}

	var warnings []string

	// Options as render.php builds them: the fixture's json over the
	// harness's font directory, chroot and memory limit
	attrs := loadOptions(fixture)
	if _, ok := attrs["fontDir"]; !ok {
		attrs["fontDir"] = fontDir
	}
	if _, ok := attrs["fontCache"]; !ok {
		attrs["fontCache"] = fontDir
	}
	if _, ok := attrs["chroot"]; !ok {
		attrs["chroot"] = []any{chroot}
	}
	o := dompdf.NewOptions(rootDir)
	o.SetImageByteSizeLimit(memLimit)
	if err := o.Set(attrs); err != nil {
		panic(err)
	}

	fhRatio := o.FontHeightRatio()
	dpi := float64(o.Dpi())
	subsetting := o.IsFontSubsettingEnabled()
	mediaType := o.DefaultMediaType()

	paper := [4]float64{0, 0, 612, 792}
	if pair := paperPair(fixture); pair != nil {
		paper = paperSize(pair)
	} else {
		paper = paperSize([]any{o.DefaultPaperSize(), o.DefaultPaperOrientation()})
	}

	doc := html.Load(src, "")
	frame.PrepareDOM(doc)

	canvas := pdf.NewCanvas(paper, pdf.CanvasOptions{
		FontCache:       fontDir,
		TempDir:         o.TempDir(),
		FontSubsetting:  subsetting,
		FontHeightRatio: fhRatio,
	})
	if rec != nil {
		rec.Canvas = canvas
	}
	fm := font.NewMetrics(canvas, o)
	fm.WarnSink = &warnings

	cache := image.NewCache(o)
	synced := 0
	syncCache := func() {
		seen := cache.Warnings()
		for ; synced < len(seen); synced++ {
			warnings = append(warnings, seen[synced])
		}
	}

	// resolved holds the Cache::resolve_url results by resolved URL: the image
	// reflower and the list bullets call the hook again with the resolved URL,
	// where PHP only measures it (FrameDecorator\Image::
	// get_intrinsic_dimensions calls dompdf_getimagesize) and records no
	// warnings. Only a call with a raw URL runs the full resolution.
	resolved := map[string]frame.ImageInfo{}

	// The stylesheet and image context of the document (Dompdf::setBasePath,
	// overridden by a <base href> in processHtml)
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
		AllowedProtocols: allowedProtocols(o),
		Warnings:         &warnings,
	}

	scfg := &style.Config{
		DPI:         dpi,
		DefaultFont: o.DefaultFont(),
		FontMetrics: fm,
		PaperSizes:  pdf.PaperSizes,
		PaperSize:   paper,
		Protocol:    protocol,
		Host:        host,
		BasePath:    basePath,
		Chroot:      []string{chroot},
		Warnings:    &warnings,
	}
	scfg.AllowedProtocols = map[string][]style.ProtocolRule{}
	for proto, rules := range o.AllowedProtocols() {
		for _, r := range rules {
			r := r
			scfg.AllowedProtocols[proto] = append(scfg.AllowedProtocols[proto], style.ProtocolRule(r))
		}
	}

	cfg.RegisterFont = func(ff css.FontFace, src css.FontSource) bool {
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
	// stylesheet load
	syncContext := func() {
		sheet.SetProtocol(protocol)
		sheet.SetHost(host)
		sheet.SetBasePath(basePath)
	}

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

	scfg.Blobs, _ = sheet.Blobs()

	var styles map[int32]*style.Style
	scfg.RootStyle = func() *style.Style {
		order := css.ElementOrder(doc)
		if len(order) == 0 {
			return nil
		}
		return styles[order[0]]
	}

	// apply_styles
	styles = sheet.ApplyStyles(doc, scfg, paper[2], paper[3])

	// @page style rules as render() prepares them (their declarations warned
	// at parse time, so the re-parse here is silent)
	order := css.ElementOrder(doc)
	rootStyle := (*style.Style)(nil)
	if len(order) > 0 {
		rootStyle = styles[order[0]]
	}
	silentScfg := *scfg
	silentScfg.Silent = true
	pageStyles := layout.BuildPageStyles(sheet.PageRules(), rootStyle, &silentScfg)

	// Set paper size if defined via CSS
	if size, ok := rootStyle.Computed("size").([2]float64); ok {
		if size[0] != paper[2] || size[1] != paper[3] {
			paper = [4]float64{0, 0, size[0], size[1]}
			canvas = pdf.NewCanvas(paper, pdf.CanvasOptions{
				FontCache:       fontDir,
				TempDir:         o.TempDir(),
				FontSubsetting:  subsetting,
				FontHeightRatio: fhRatio,
			})
			fm.SetCanvas(canvas)
		}
	}

	// Frame construction and the Factory decoration: the image warnings of
	// Cache::resolve_url are recorded here, in tree order
	tree, err := frame.Build(doc)
	if err != nil {
		panic(err)
	}
	tree.StyleCfg = scfg
	tree.Metrics = fm
	tree.ResolveImage = func(url string) frame.ImageInfo {
		if info, ok := resolved[url]; ok {
			return info
		}
		var info frame.ImageInfo
		if cache.IsBroken(url) {
			size := cache.Size(url)
			info = frame.ImageInfo{URL: url, Width: size.Width, Height: size.Height, Broken: true}
		} else {
			res, _, message := cache.ResolveURL(url, protocol, host, basePath)
			size := cache.Size(res)
			info = frame.ImageInfo{URL: res, Width: size.Width, Height: size.Height, Broken: message != ""}
		}
		syncCache()
		resolved[info.URL] = info
		return info
	}
	tree.AssignStyles(styles)
	tree.DecorateAll()

	// The reflow and rendering: the layout and renderer warnings
	r := layout.New(tree, fm)
	r.Warnings = &warnings
	r.SetPageStyles(pageStyles)
	w, h := paper[2], paper[3]
	tree.Frames[tree.Root].SetContainingBlock(nil, nil, &w, &h)

	rend := render.New(canvasForRender(rec, canvas), r, fm, render.Options{
		DebugLayout:           o.DebugLayout(),
		DebugLayoutLines:      o.DebugLayoutLines(),
		DebugLayoutBlocks:     o.DebugLayoutBlocks(),
		DebugLayoutInline:     o.DebugLayoutInline(),
		DebugLayoutPaddingBox: o.DebugLayoutPaddingBox(),
		JavascriptEnabled:     o.IsJavascriptEnabled(),
		Protocol:              protocol,
		Host:                  host,
		BasePath:              basePath,
		Chroot:                []string{chroot},
		BrokenImage:           cache.BrokenImage(),
		DPI:                   o.Dpi(),
		TempDir:               o.TempDir(),
		ImageByteSizeLimit:    int(o.ImageByteSizeLimitNum()),
		Warnings:              &warnings,
		ResolveImage: func(url string) render.ImageSource {
			resolved, typ, message := cache.ResolveURL(url, protocol, host, basePath)
			syncCache()
			if message != "" {
				return render.ImageSource{URL: resolved, Broken: true}
			}
			info := cache.Size(resolved)
			return render.ImageSource{
				URL:    resolved,
				Type:   typ,
				Width:  info.Width,
				Height: info.Height,
				Data:   image.ReadURL(resolved),
			}
		},
	})
	r.OnRender = func(page int32) bool {
		rend.Render(page)
		return true
	}
	r.Reflow()
	syncCache()

	for _, f := range rend.TempFiles {
		os.Remove(f)
	}
	cache.Clear()

	return warnings
}

// canvasForRender is the canvas the renderer draws on: the recorder in the
// debug render comparison, the real canvas otherwise.
func canvasForRender(rec *recorder, canvas *pdf.Canvas) render.Canvas {
	if rec != nil {
		return rec
	}
	return canvas
}

// paperSize resolves a ["size", "orientation"] pair as Dompdf::getPaperSize:
// the size is a paper name or an [x1, y1, x2, y2] array, and landscape swaps
// the width and height.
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
