// The -render mode of layoutcheck: the M13 done condition. Each page is
// rendered through the render package into a recording canvas, and the
// drawing calls are compared with the canvas calls of the PHP trace
// (harness/out/trace/<fixture>/trace.json), normalised by canonCall.

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/font"
	img "github.com/onpaysb/dompdf-go/image"
	"github.com/onpaysb/dompdf-go/layout"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/render"
)

var renderMode bool

// skippedMethods are trace calls outside the renderers: queries, document
// info and page scripts (M15).
var skippedMethods = map[string]bool{
	"font_supports_char": true, "get_text_width": true, "get_font_height": true, "get_font_baseline": true,
	"add_info": true, "cpdf": true, "page_text": true, "page_line": true, "page_script": true,
	"get_width": true, "get_height": true, "get_page_number": true, "get_page_count": true,
}

// goRender renders every page and returns the canonical drawing calls.
func goRender(r *layout.Context, canvas *pdf.Canvas, fm *font.Metrics, protocol, host, basePath string, raw map[string]any, imgCache *img.Cache) string {
	// Options defaults as dompdf's Options
	flag := func(name string, def bool) bool {
		if v, ok := raw[name].(bool); ok {
			return v
		}
		return def
	}
	dpi := 96
	if v, ok := raw["dpi"].(float64); ok {
		dpi = int(v)
	}
	rec := &recorder{Canvas: canvas, gd: map[string][]byte{}, gdImages: img.NewGDImages(imgCache)}
	canvas.Images = rec.gdImages
	rend := render.New(rec, r, fm, render.Options{
		DebugLayout:           flag("debugLayout", false),
		DebugLayoutLines:      flag("debugLayoutLines", true),
		DebugLayoutBlocks:     flag("debugLayoutBlocks", true),
		DebugLayoutInline:     flag("debugLayoutInline", true),
		DebugLayoutPaddingBox: flag("debugLayoutPaddingBox", true),
		JavascriptEnabled:     flag("isJavascriptEnabled", true),
		Protocol:              protocol,
		Host:                  host,
		BasePath:              basePath,
		Chroot:                []string{chroot},
		BrokenImage:           brokenImage(),
		DPI:                   dpi,
		TempDir:               os.TempDir(),
		ImageByteSizeLimit:    -1,
		ResolveImage: func(url string) render.ImageSource {
			resolved, typ, message := imgCache.ResolveURL(url, protocol, host, basePath)
			if message != "" {
				return render.ImageSource{URL: resolved, Broken: true}
			}
			return render.ImageSource{URL: resolved, Type: typ, Width: imgCache.Size(resolved).Width, Height: imgCache.Size(resolved).Height, Data: readImageURL(resolved)}
		},
	})
	r.OnRender = func(page int32) bool {
		rend.Render(page)
		return true
	}
	r.OnNewPage = func() { rec.add("new_page") }
	r.Reflow()
	for _, f := range rend.TempFiles {
		os.Remove(f)
	}
	return strings.Join(rec.lines, "\n") + "\n"
}

// phpRenderCalls reads the canonical drawing calls of a fixture's trace.
func phpRenderCalls(fixture string) string {
	rel, _ := filepath.Rel(filepath.Join(repoRoot, "fixtures"), fixture)
	rel = strings.TrimSuffix(strings.TrimSuffix(rel, ".html"), ".htm")
	traceDir = filepath.Join(repoRoot, "harness", "out", "trace", rel)
	data, err := os.ReadFile(filepath.Join(traceDir, "trace.json"))
	if err != nil {
		return "__no trace__\n"
	}
	var tr struct {
		Canvas []json.RawMessage `json:"canvas"`
	}
	if err := json.Unmarshal(data, &tr); err != nil {
		panic(err)
	}
	var lines []string
	for _, raw := range tr.Canvas {
		var call []json.RawMessage
		json.Unmarshal(raw, &call)
		var method string
		json.Unmarshal(call[0], &method)
		if method == "cpdf" && len(call) > 1 {
			var inner []any
			json.Unmarshal(call[1], &inner)
			if len(inner) == 2 && inner[0] == "addImagePng" {
				a, _ := inner[1].([]any)
				f := func(i int) float64 { v, _ := a[i].(float64); return v }
				key, _ := a[1].(string)
				png, _ := a[0].(string)
				lines = append(lines, "cpdf addImagePng "+imageKey(key)+" "+fnums([]float64{f(2), f(3), f(4), f(5)})+" "+pixelHash(readTraceFile(traceDir, png)))
			}
			continue
		}
		if skippedMethods[method] {
			continue
		}
		var args []any
		if len(call) > 1 {
			json.Unmarshal(call[1], &args)
		}
		lines = append(lines, canonPHP(method, args))
	}
	return strings.Join(lines, "\n") + "\n"
}

func fnum(v float64) string {
	if v == 0 {
		v = 0 // -0
	}
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		r = 0
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

func fnums(vs []float64) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fnum(v)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func canonColor(c pdf.CanvasColor) string {
	if c.Str != "" {
		return strconv.Quote(c.Str)
	}
	s := fnums(c.V[:c.N])
	if c.HasAlpha {
		s += "/" + fnum(c.Alpha)
	}
	return s
}

// canonPHP formats a trace call as the recorder formats the Go call.
func canonPHP(method string, a []any) string {
	n := func(i int) float64 {
		if i < len(a) {
			switch v := a[i].(type) {
			case float64:
				return v
			case bool:
				if v {
					return 1
				}
			}
		}
		return 0
	}
	s := func(i int) string {
		if i < len(a) {
			if v, ok := a[i].(string); ok {
				return v
			}
		}
		return ""
	}
	arr := func(i int, def []float64) []float64 {
		if i >= len(a) || a[i] == nil {
			return def
		}
		var out []float64
		switch v := a[i].(type) {
		case []any:
			for _, x := range v {
				f, _ := x.(float64)
				out = append(out, f)
			}
		case map[string]any:
			for k := 0; ; k++ {
				x, ok := v[strconv.Itoa(k)]
				if !ok {
					break
				}
				f, _ := x.(float64)
				out = append(out, f)
			}
		}
		if out == nil {
			out = []float64{}
		}
		return out
	}
	col := func(i int) string {
		var c pdf.CanvasColor
		if i >= len(a) {
			return canonColor(c)
		}
		switch v := a[i].(type) {
		case string:
			c.Color = pdf.StringColor(v)
		case map[string]any:
			for k := 0; k < 4; k++ {
				x, ok := v[strconv.Itoa(k)]
				if !ok || x == nil {
					break
				}
				f, _ := x.(float64)
				c.V[k] = f
				c.N = k + 1
			}
			if al, ok := v["alpha"]; ok && al != nil {
				c.Alpha, _ = al.(float64)
				c.HasAlpha = true
			}
		case []any:
			for k, x := range v {
				if k < 4 {
					f, _ := x.(float64)
					c.V[k] = f
					c.N = k + 1
				}
			}
		}
		return canonColor(c)
	}
	str := func(i int, def string) string {
		if i < len(a) {
			if v, ok := a[i].(string); ok {
				return v
			}
		}
		return def
	}
	switch method {
	case "set_opacity":
		return "set_opacity " + fnum(n(0)) + " " + str(1, "Normal")
	case "line":
		return fmt.Sprintf("line %s %s %s %s %s %s %s %s", fnum(n(0)), fnum(n(1)), fnum(n(2)), fnum(n(3)), col(4), fnum(n(5)), fnums(arr(6, []float64{})), str(7, "butt"))
	case "arc":
		return fmt.Sprintf("arc %s %s %s %s %s %s %s %s %s %s", fnum(n(0)), fnum(n(1)), fnum(n(2)), fnum(n(3)), fnum(n(4)), fnum(n(5)), col(6), fnum(n(7)), fnums(arr(8, []float64{})), str(9, "butt"))
	case "rectangle":
		return fmt.Sprintf("rectangle %s %s %s %s %s %s %s %s", fnum(n(0)), fnum(n(1)), fnum(n(2)), fnum(n(3)), col(4), fnum(n(5)), fnums(arr(6, []float64{})), str(7, "butt"))
	case "filled_rectangle":
		return fmt.Sprintf("filled_rectangle %s %s %s %s %s", fnum(n(0)), fnum(n(1)), fnum(n(2)), fnum(n(3)), col(4))
	case "clipping_rectangle":
		return "clipping_rectangle " + fnums([]float64{n(0), n(1), n(2), n(3)})
	case "clipping_roundrectangle":
		return "clipping_roundrectangle " + fnums([]float64{n(0), n(1), n(2), n(3), n(4), n(5), n(6), n(7)})
	case "clipping_polygon":
		return "clipping_polygon " + fnums(arr(0, nil))
	case "rotate":
		return "rotate " + fnums([]float64{n(0), n(1), n(2)})
	case "skew", "scale":
		return method + " " + fnums([]float64{n(0), n(1), n(2), n(3)})
	case "translate":
		return "translate " + fnums([]float64{n(0), n(1)})
	case "transform":
		return "transform " + fnums([]float64{n(0), n(1), n(2), n(3), n(4), n(5)})
	case "circle":
		w := "null"
		if len(a) > 4 && a[4] != nil {
			w = fnum(n(4))
		}
		fill := len(a) > 6 && a[6] == true
		return fmt.Sprintf("circle %s %s %s %s %s %s %v", fnum(n(0)), fnum(n(1)), fnum(n(2)), col(3), w, fnums(arr(5, []float64{})), fill)
	case "image":
		conv := "-"
		if s(7) != "" {
			conv = pixelHash(readTraceFile(traceDir, s(7)))
		}
		return "image " + fnums([]float64{n(1), n(2), n(3), n(4)}) + " " + pixelHash(readTraceFile(traceDir, s(0))) + " " + conv
	case "text":
		return fmt.Sprintf("text %s %s %q %s %s %s %s %s %s", fnum(n(0)), fnum(n(1)), s(2), fontBase(s(3)), fnum(n(4)), col(5), fnum(n(6)), fnum(n(7)), fnum(n(8)))
	case "clipping_end", "new_page", "save", "restore":
		return method
	case "add_named_dest":
		return "add_named_dest " + strconv.Quote(s(0))
	case "add_link":
		return "add_link " + strconv.Quote(s(0)) + " " + fnums([]float64{n(1), n(2), n(3), n(4)})
	case "javascript":
		return "javascript " + strconv.Quote(s(0))
	}
	b, _ := json.Marshal(a)
	return method + " " + string(b)
}

// tempImageName matches the temporary file name of a data: or remote image:
// PHP's tempnam on Windows (73D5.tmp), or Go's dompdf_img_ followed by one
// random number (os.CreateTemp) or two (<pid>_<n>)
var tempImageName = regexp.MustCompile(`^(?:[0-9A-Fa-f]+\.tmp|dompdf_img_\d+(?:_\d+)?)$`)

// imageKey is a background image key without its directory and with the
// temporary file name of a data: or remote image replaced by TMP. The key is
// ca_<file>_ followed by dompdf's seven parts (bg_width, bg_height, img_w,
// img_h, bg_x, bg_y, repeat), so only the file part between them is masked.
func imageKey(key string) string {
	base := fontBase(key)
	parts := strings.Split(base, "_")
	if len(parts) < 9 || parts[0] != "ca" {
		return base
	}
	if !tempImageName.MatchString(strings.Join(parts[1:len(parts)-7], "_")) {
		return base
	}
	return "ca_TMP_" + strings.Join(parts[len(parts)-7:], "_")
}

func fontBase(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return strings.TrimSuffix(strings.TrimSuffix(p, ".afm"), ".ufm")
}

// recorder is a render.Canvas that records the drawing calls; queries go to
// the real canvas.
type recorder struct {
	*pdf.Canvas
	lines    []string
	gd       map[string][]byte
	gdImages *img.GDImages
}

func (r *recorder) add(s string) { r.lines = append(r.lines, s) }

func (r *recorder) SetOpacity(opacity float64, mode string) {
	r.add("set_opacity " + fnum(opacity) + " " + mode)
}

func (r *recorder) Line(x1, y1, x2, y2 float64, col pdf.CanvasColor, width float64, style []float64, cap string) {
	r.add(fmt.Sprintf("line %s %s %s %s %s %s %s %s", fnum(x1), fnum(y1), fnum(x2), fnum(y2), canonColor(col), fnum(width), fnums(style), cap))
}

func (r *recorder) Arc(x, y, r1, r2, astart, aend float64, col pdf.CanvasColor, width float64, style []float64, cap string) {
	r.add(fmt.Sprintf("arc %s %s %s %s %s %s %s %s %s %s", fnum(x), fnum(y), fnum(r1), fnum(r2), fnum(astart), fnum(aend), canonColor(col), fnum(width), fnums(style), cap))
}

func (r *recorder) Rectangle(x1, y1, w, h float64, col pdf.CanvasColor, width float64, style []float64, cap string) {
	r.add(fmt.Sprintf("rectangle %s %s %s %s %s %s %s %s", fnum(x1), fnum(y1), fnum(w), fnum(h), canonColor(col), fnum(width), fnums(style), cap))
}

func (r *recorder) FilledRectangle(x1, y1, w, h float64, col pdf.CanvasColor) {
	r.add(fmt.Sprintf("filled_rectangle %s %s %s %s %s", fnum(x1), fnum(y1), fnum(w), fnum(h), canonColor(col)))
}

func (r *recorder) ClippingRectangle(x1, y1, w, h float64) {
	r.add("clipping_rectangle " + fnums([]float64{x1, y1, w, h}))
}

func (r *recorder) ClippingRoundRectangle(x1, y1, w, h, tl, tr, br, bl float64) {
	r.add("clipping_roundrectangle " + fnums([]float64{x1, y1, w, h, tl, tr, br, bl}))
}

func (r *recorder) ClippingPolygon(points []float64) { r.add("clipping_polygon " + fnums(points)) }
func (r *recorder) ClippingEnd()                     { r.add("clipping_end") }
func (r *recorder) Save()                            { r.add("save") }
func (r *recorder) Restore()                         { r.add("restore") }
func (r *recorder) Rotate(angle, x, y float64)       { r.add("rotate " + fnums([]float64{angle, x, y})) }
func (r *recorder) Skew(ax, ay, x, y float64)        { r.add("skew " + fnums([]float64{ax, ay, x, y})) }
func (r *recorder) Scale(sx, sy, x, y float64)       { r.add("scale " + fnums([]float64{sx, sy, x, y})) }
func (r *recorder) Translate(tx, ty float64)         { r.add("translate " + fnums([]float64{tx, ty})) }
func (r *recorder) Transform(a, b, c, d, e, f float64) {
	r.add("transform " + fnums([]float64{a, b, c, d, e, f}))
}

func (r *recorder) Circle(x, y, rad float64, col pdf.CanvasColor, width *float64, style []float64, fill bool) {
	w := "null"
	if width != nil {
		w = fnum(*width)
	}
	if style == nil {
		style = []float64{}
	}
	r.add(fmt.Sprintf("circle %s %s %s %s %s %s %v", fnum(x), fnum(y), fnum(rad), canonColor(col), w, fnums(style), fill))
}

func (r *recorder) Image(img string, x, y, w, h float64) {
	// Run the production dispatch (Canvas.Image), which converts GIF, BMP and
	// WebP images to PNG through the image package
	r.Canvas.Image(img, x, y, w, h)
	conv := "-"
	if tmp := r.gdImages.Cache.GetTempImage(img, "default"); tmp != "" {
		if data, err := os.ReadFile(tmp); err == nil {
			conv = pixelHash(data)
		}
	}
	var data []byte
	if strings.Contains(img, "://") || strings.HasPrefix(img, "data:") {
		data = readImageURL(img)
	} else {
		data, _ = os.ReadFile(img)
	}
	r.add("image " + fnums([]float64{x, y, w, h}) + " " + pixelHash(data) + " " + conv)
}

func (r *recorder) Text(x, y float64, text, fnt string, size float64, col pdf.CanvasColor, wordSpace, charSpace, angle float64) {
	r.add(fmt.Sprintf("text %s %s %q %s %s %s %s %s %s", fnum(x), fnum(y), text, fontBase(fnt), fnum(size), canonColor(col), fnum(wordSpace), fnum(charSpace), fnum(angle)))
}

func (r *recorder) AddNamedDest(name string) { r.add("add_named_dest " + strconv.Quote(name)) }
func (r *recorder) AddLink(url string, x, y, w, h float64) {
	r.add("add_link " + strconv.Quote(url) + " " + fnums([]float64{x, y, w, h}))
}
func (r *recorder) Javascript(code string) { r.add("javascript " + strconv.Quote(code)) }
func (r *recorder) CpdfAddImagePng(png []byte, key string, x, y, w, h float64) {
	if png == nil {
		png = r.gd[key]
	}
	r.gd[key] = png
	r.add("cpdf addImagePng " + imageKey(key) + " " + fnums([]float64{x, y, w, h}) + " " + pixelHash(png))
}

// traceDir is the trace directory of the fixture being compared.
var traceDir string

// readTraceFile reads a file the trace stored ("@name" in the trace directory).
func readTraceFile(dir, name string) []byte {
	if !strings.HasPrefix(name, "@") {
		return nil
	}
	data, _ := os.ReadFile(filepath.Join(dir, name[1:]))
	return data
}

// pixelHash hashes an image's decoded NRGBA pixels (raw bytes when it can't
// be decoded), so that differently encoded files of the same image are equal.
func pixelHash(data []byte) string {
	h := fnv.New64a()
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		b := img.Bounds()
		fmt.Fprintf(h, "%dx%d:", b.Dx(), b.Dy())
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				h.Write([]byte{c.R, c.G, c.B, c.A})
			}
		}
	} else {
		h.Write(data)
	}
	return fmt.Sprintf("#%016x", h.Sum64())
}
