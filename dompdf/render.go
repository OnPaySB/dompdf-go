// Loading and rendering: the Go port of Dompdf::loadHtml, loadHtmlFile,
// processHtml, render and output. The pipeline order follows
// harness/cmd/warningscheck/pipeline.go, which is the verified port of
// Dompdf::render.

package dompdf

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/image"
	"github.com/onpaysb/dompdf-go/layout"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/render"
	"github.com/onpaysb/dompdf-go/style"
)

// reContentTypeCharset matches the Content-Type header charset parameter of
// Dompdf::loadHtmlFile.
var reContentTypeCharset = regexp.MustCompile(`(?i)Content-Type:\s*[\w/]+;\s*?charset=([^\s]+)`)

// LoadHTML loads an HTML document from a string (Dompdf::loadHtml). The
// encoding may be "" for the document's own encoding.
func (d *Dompdf) LoadHTML(src []byte, encoding string) {
	d.dom = html.Load(src, encoding)
	frame.PrepareDOM(d.dom)
}

// LoadHTMLFile loads an HTML file or URL (Dompdf::loadHtmlFile). When no URL
// context is set yet, the file's own URL sets it; local files are restricted
// to the allowed extensions and the configured protocols.
func (d *Dompdf) LoadHTMLFile(file, encoding string) error {
	if d.protocol == "" && d.baseHost == "" && d.basePath == "" {
		d.protocol, d.baseHost, d.basePath, _ = css.ExplodeURL(file)
	}
	protocol := strings.ToLower(d.protocol)
	uri := css.BuildURL(d.protocol, d.baseHost, d.basePath, file, d.options.Chroot())
	if uri == nil {
		return &WarningError{Message: "Unable to parse URL " + file}
	}

	allowed := d.options.AllowedProtocols()
	if _, ok := allowed[protocol]; !ok {
		return &WarningError{Message: "Permission denied on " + file + ". The communication protocol is not supported."}
	}
	if protocol == "file://" {
		ext := ""
		if i := strings.LastIndexByte(*uri, '.'); i >= 0 {
			ext = strings.ToLower((*uri)[i+1:])
		}
		if !containsStr(allowedLocalFileExtensions, ext) {
			return &WarningError{Message: "Permission denied on " + file + ": The file extension is forbidden."}
		}
	}
	for _, rule := range allowed[protocol] {
		if ok, message := rule(*uri); !ok {
			return &WarningError{Message: "Error loading " + file + ": " + message}
		}
	}

	contents, headers := d.getFileContent(*uri)
	if contents == nil {
		return &WarningError{Message: "File '" + file + "' not found."}
	}
	for _, h := range headers {
		if m := reContentTypeCharset.FindStringSubmatch(h); m != nil {
			encoding = strings.ToUpper(m[1])
			break
		}
	}

	d.LoadHTML(contents, encoding)
	return nil
}

// getFileContent is Helpers::getFileContent for loadHtmlFile: the file or URL
// contents and the HTTP response headers (for the charset sniffing above).
func getFileContent(uri, rootDir string) ([]byte, []string) {
	protocol, _, _, _ := css.ExplodeURL(uri)
	switch strings.ToLower(protocol) {
	case "", "file://", "phar://":
		path := uri
		if i := strings.Index(path, "://"); i >= 0 {
			path = path[i+3:]
		}
		if len(path) >= 3 && path[0] == '/' && isAlpha(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil
		}
		return data, nil
	case "data://":
		if _, _, data, ok := image.ParseDataURI(uri); ok {
			return data, nil
		}
		return nil, nil
	}
	return fetchRemote(uri, rootDir)
}

func isAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// fetchRemote downloads a URL as Helpers::getFileContent's curl path: no
// redirects, and the dompdf user agent. The response headers are returned for
// loadHtmlFile's charset sniffing.
func fetchRemote(uri, rootDir string) ([]byte, []string) {
	req, err := http.NewRequest("GET", uri, nil)
	if err != nil {
		return nil, nil
	}
	req.Header.Set("User-Agent", "Dompdf https://github.com/dompdf/dompdf")
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil
	}
	var headers []string
	for _, h := range resp.Header.Values("Content-Type") {
		headers = append(headers, "Content-Type: "+h)
	}
	return data, headers
}

// processHtml is Dompdf::processHtml: load the default stylesheet, then the
// document's stylesheets in document order. (The Go port applies styles to the
// DOM before building the frame tree, so frame.Build runs in Render.)
func (d *Dompdf) processHtml() {
	d.css.LoadCSSFile(d.css.DefaultStylesheet(), css.OrigUA)

	accepted := append(append([]string{}, css.AcceptedGenericMediaType...), d.options.DefaultMediaType())

	// <base href="" />
	baseHref := d.dom.BaseHref()
	if baseHref != "" {
		d.protocol, d.baseHost, d.basePath, _ = css.ExplodeURL(baseHref)
	}

	syncContext := func() {
		d.css.SetProtocol(d.protocol)
		d.css.SetHost(d.baseHost)
		d.css.SetBasePath(d.basePath)
		d.styleCfg.Protocol = d.protocol
		d.styleCfg.Host = d.baseHost
		d.styleCfg.BasePath = d.basePath
	}
	syncContext()

	for _, ss := range d.dom.Stylesheets() {
		syncContext()
		if ss.Link {
			if !linkAccepted(ss, accepted) {
				continue
			}
			if url := css.BuildURL(d.protocol, d.baseHost, d.basePath, ss.Href, d.options.Chroot()); url != nil {
				if data, ok := d.fetch(*url); ok {
					// Resource callback: the client served the stylesheet.
					d.css.LoadCSS(string(data), css.OrigAuthor)
				} else {
					d.css.LoadCSSFile(*url, css.OrigAuthor)
				}
			}
		} else {
			if ss.Media != "" && !containsStr(accepted, ss.Media) {
				continue
			}
			d.css.LoadCSS(ss.Content, css.OrigAuthor)
		}
		syncContext()
	}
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
			if containsStr(accepted, strings.ToLower(strings.TrimSpace(m))) {
				return true
			}
		}
		return false
	}
	return true
}

// localPath normalizes a resolved image URL to the plain path the frozen
// svg/image layers read: Cache::resolve_url returns file:// URLs, which
// svg.Load's os.ReadFile cannot open (the M14/M15 seam).
func localPath(resolved string) string {
	if len(resolved) >= 7 && strings.HasPrefix(strings.ToLower(resolved), "file://") {
		path := resolved[7:]
		if len(path) >= 3 && path[0] == '/' && isAlpha(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		return filepath.FromSlash(path)
	}
	return resolved
}

// resolveImage is the Image/Cache::resolve_url hook the frame tree measures
// images with. Calls with an already-resolved URL only measure (the M14 seam
// of the verified pipelines).
func (d *Dompdf) resolveImage(url string) frame.ImageInfo {
	if info, ok := d.resolved[url]; ok {
		return info
	}
	var info frame.ImageInfo
	if d.imageCache.IsBroken(url) {
		size := d.imageCache.Size(url)
		info = frame.ImageInfo{URL: url, Width: size.Width, Height: size.Height, Broken: true}
	} else if path, ok := d.fetchFile(url); ok {
		// Resource callback: the client served the bytes; measure the temp file.
		size := d.imageCache.Size(path)
		info = frame.ImageInfo{URL: path, Width: size.Width, Height: size.Height, Broken: size.Width == 0}
	} else {
		res, _, message := d.imageCache.ResolveURL(url, d.protocol, d.baseHost, d.basePath)
		res = localPath(res)
		size := d.imageCache.Size(res)
		info = frame.ImageInfo{URL: res, Width: size.Width, Height: size.Height, Broken: message != ""}
	}
	d.resolved[info.URL] = info
	return info
}

// renderImage is the renderer's background image resolution
// (Image/Cache::resolve_url plus dompdf_getimagesize).
func (d *Dompdf) renderImage(url string) render.ImageSource {
	if path, ok := d.fetchFile(url); ok {
		info := d.imageCache.Size(path)
		return render.ImageSource{
			URL:    path,
			Type:   info.Type,
			Width:  info.Width,
			Height: info.Height,
			Data:   image.ReadURL(path),
			Broken: info.Width == 0,
		}
	}
	resolved, typ, message := d.imageCache.ResolveURL(url, d.protocol, d.baseHost, d.basePath)
	if message != "" {
		return render.ImageSource{URL: resolved, Broken: true}
	}
	resolved = localPath(resolved)
	info := d.imageCache.Size(resolved)
	return render.ImageSource{
		URL:    resolved,
		Type:   typ,
		Width:  info.Width,
		Height: info.Height,
		Data:   image.ReadURL(resolved),
	}
}

// blobMap returns the stylesheet's data: URI blobs (the style system resolves
// blob:// URLs through them).
func blobMap(sheet *css.Stylesheet) map[string]string {
	blobs, _ := sheet.Blobs()
	return blobs
}

// Render renders the document to the canvas (Dompdf::render).
func (d *Dompdf) Render() {
	d.processHtml()

	size := d.GetPaperSize()
	d.styleCfg.Blobs = blobMap(d.css)
	order := css.ElementOrder(d.dom)
	var styles map[int32]*style.Style
	d.styleCfg.RootStyle = func() *style.Style {
		if len(order) == 0 {
			return nil
		}
		return styles[order[0]]
	}
	styles = d.css.ApplyStyles(d.dom, d.styleCfg, size[2], size[3])

	// The frame tree is built after apply_styles: the generated content pass
	// inserts the dompdf_generated nodes first.
	tree, err := frame.Build(d.dom)
	if err != nil {
		panic(err)
	}
	d.tree = tree

	// @page style rules: size, margins
	var rootStyle *style.Style
	if len(order) > 0 {
		rootStyle = styles[order[0]]
	}
	pageStyles := layout.BuildPageStyles(d.css.PageRules(), rootStyle, d.styleCfg)

	// Set paper size if defined via CSS
	if rootStyle != nil {
		if s, ok := rootStyle.Computed("size").([2]float64); ok {
			if s[0] != size[2] || s[1] != size[3] {
				d.SetPaper([]float64{0, 0, s[0], s[1]}, "portrait")
			}
		}
	}

	// Create a new canvas when the current one does not match the paper size
	size = d.GetPaperSize()
	if !lengthEqual(d.canvas.Width(), size[2]) || !lengthEqual(d.canvas.Height(), size[3]) {
		d.canvas = pdf.NewCanvas(size, d.canvasOptions())
		d.canvas.Images = image.NewGDImages(d.imageCache)
		d.fontMetrics.SetCanvas(d.canvas)
	}

	d.tree.StyleCfg = d.styleCfg
	d.tree.Metrics = d.fontMetrics
	d.tree.ResolveImage = d.resolveImage
	d.tree.AssignStyles(styles)
	d.tree.DecorateAll()

	// Add meta information
	meta := d.dom.MetaInfo()
	if meta.Title != "" {
		d.canvas.AddInfo("Title", meta.Title)
	}
	for _, e := range [][2]string{
		{"Author", meta.Author},
		{"Keywords", meta.Keywords},
		{"Subject", meta.Subject},
	} {
		if e[1] != "" {
			d.canvas.AddInfo(e[0], e[1])
		}
	}
	if meta.DefaultView != "" && d.ParseDefaultView(meta.DefaultView) {
		d.SetDefaultView()
	}

	r := layout.New(d.tree, d.fontMetrics)
	r.Warnings = &d.warnings
	r.SetPageStyles(pageStyles)
	w, h := size[2], size[3]
	d.tree.Frames[d.tree.Root].SetContainingBlock(nil, nil, &w, &h)

	rend := render.New(d.canvas, r, d.fontMetrics, d.renderOptions())
	r.OnRender = func(page int32) bool {
		rend.Render(page)
		return true
	}
	r.OnNewPage = func() { d.canvas.NewPage() }
	r.Reflow()

	for _, f := range rend.TempFiles {
		os.Remove(f)
	}
	if !d.options.DebugKeepTemp() {
		d.imageCache.Clear()
	}
	d.rendered = true
}

// renderOptions builds the renderer's environment (Renderer::__construct's
// arguments from Dompdf and Options).
func (d *Dompdf) renderOptions() render.Options {
	return render.Options{
		DebugLayout:           d.options.DebugLayout(),
		DebugLayoutLines:      d.options.DebugLayoutLines(),
		DebugLayoutBlocks:     d.options.DebugLayoutBlocks(),
		DebugLayoutInline:     d.options.DebugLayoutInline(),
		DebugLayoutPaddingBox: d.options.DebugLayoutPaddingBox(),
		JavascriptEnabled:     d.options.IsJavascriptEnabled(),
		Protocol:              d.protocol,
		Host:                  d.baseHost,
		BasePath:              d.basePath,
		Chroot:                d.options.Chroot(),
		BrokenImage:           d.imageCache.BrokenImage(),
		DPI:                   d.options.Dpi(),
		TempDir:               d.options.TempDir(),
		ImageByteSizeLimit:    int(d.options.ImageByteSizeLimitNum()),
		Warnings:              &d.warnings,
		ResolveImage:          d.renderImage,
	}
}

// Output returns the PDF document (Dompdf::output).
func (d *Dompdf) Output(compress bool) []byte {
	return d.canvas.Output(compress)
}
