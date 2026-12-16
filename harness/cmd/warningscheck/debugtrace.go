// The debug options render comparison: features/options-debug-layout is
// rendered with each debugLayout* flag combination through the render package
// into a recording canvas, and the drawing calls are compared with the canvas
// calls of PHP's trace (reference/trace.php), in the normalisation of
// layoutcheck -render (canonCall).

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/fixtures"
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/render"
)

// debugCombos are the debugLayout* flag combinations the fixture renders with.
var debugCombos = []struct {
	name  string
	flags map[string]any
}{
	{"all-on", map[string]any{"debugLayout": true, "debugLayoutLines": true, "debugLayoutBlocks": true, "debugLayoutInline": true, "debugLayoutPaddingBox": true}},
	{"all-off", map[string]any{"debugLayout": true, "debugLayoutLines": false, "debugLayoutBlocks": false, "debugLayoutInline": false, "debugLayoutPaddingBox": false}},
	{"no-debug", map[string]any{"debugLayout": false}},
	{"lines-only", map[string]any{"debugLayout": true, "debugLayoutLines": true, "debugLayoutBlocks": false, "debugLayoutInline": false, "debugLayoutPaddingBox": false}},
	{"blocks-only", map[string]any{"debugLayout": true, "debugLayoutLines": false, "debugLayoutBlocks": true, "debugLayoutInline": false, "debugLayoutPaddingBox": false}},
	{"inline-only", map[string]any{"debugLayout": true, "debugLayoutLines": false, "debugLayoutBlocks": false, "debugLayoutInline": true, "debugLayoutPaddingBox": false}},
	{"padding-only", map[string]any{"debugLayout": true, "debugLayoutLines": false, "debugLayoutBlocks": false, "debugLayoutInline": false, "debugLayoutPaddingBox": true}},
}

// debugRender runs the comparison: every combo's Go drawing calls must equal
// PHP's trace for the same flags.
func debugRender() {
	src, err := os.ReadFile(filepath.Join(root, "fixtures", "features", "options-debug-layout.html"))
	if err != nil {
		panic(err)
	}
	tmp, err := os.MkdirTemp("", "dompdf-debugrender")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	ok, failed := 0, 0
	for _, combo := range debugCombos {
		caseHTML := filepath.Join(tmp, combo.name+".html")
		caseJSON := filepath.Join(tmp, combo.name+".json")
		if err := os.WriteFile(caseHTML, src, 0o644); err != nil {
			panic(err)
		}
		data, _ := json.Marshal(combo.flags)
		if err := os.WriteFile(caseJSON, data, 0o644); err != nil {
			panic(err)
		}

		traceDir := filepath.Join(tmp, combo.name+"-trace")
		args := append(append([]string{}, fixtures.PHPArgs...), filepath.Join(root, "reference", "trace.php"), caseHTML, traceDir)
		cmd := exec.Command("php", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Printf("%s: php trace.php failed: %v\n%s\n", combo.name, err, out)
			failed++
			continue
		}
		want := phpTraceCalls(filepath.Join(traceDir, "trace.json"))

		rec := &recorder{Canvas: pdf.NewCanvas([4]float64{0, 0, 612, 792}, pdf.CanvasOptions{
			FontCache: fontDir, TempDir: os.TempDir(), FontSubsetting: true, FontHeightRatio: 1.1,
		}), gd: map[string][]byte{}}
		runPipeline(caseHTML, rec)
		got := strings.Join(rec.lines, "\n") + "\n"

		if got == want {
			ok++
			fmt.Printf("debug combo %s: %d calls identical\n", combo.name, len(rec.lines))
			continue
		}
		failed++
		fmt.Printf("debug combo %s: traces differ\n", combo.name)
		wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
		diffs := 0
		for i := 0; i < len(wl) || i < len(gl); i++ {
			var a, b string
			if i < len(wl) {
				a = wl[i]
			}
			if i < len(gl) {
				b = gl[i]
			}
			if a != b && diffs < 8 {
				fmt.Printf("  line %d:\n    PHP: %.200q\n    Go:  %.200q\n", i+1, a, b)
				diffs++
			}
		}
	}
	fmt.Printf("debug render: %d/%d combos identical\n", ok, ok+failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// phpTraceCalls reads the canonical drawing calls of a PHP trace.
func phpTraceCalls(traceFile string) string {
	data, err := os.ReadFile(traceFile)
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
		if method == "cpdf" {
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

// skippedMethods are trace calls outside the renderers: queries, document info
// and page scripts.
var skippedMethods = map[string]bool{
	"font_supports_char": true, "get_text_width": true, "get_font_height": true, "get_font_baseline": true,
	"add_info": true, "cpdf": true, "page_text": true, "page_line": true, "page_script": true,
	"get_width": true, "get_height": true, "get_page_number": true, "get_page_count": true,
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
		return "image " + fnums([]float64{n(1), n(2), n(3), n(4)}) + " " + s(0)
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
	lines []string
	gd    map[string][]byte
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
	r.add("image " + fnums([]float64{x, y, w, h}) + " " + img)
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
	r.add("cpdf addImagePng " + fontBase(key) + " " + fnums([]float64{x, y, w, h}))
}

var _ render.Canvas = (*recorder)(nil)
