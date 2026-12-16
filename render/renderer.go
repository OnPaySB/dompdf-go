package render

import (
	"sort"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/layout"
	"github.com/onpaysb/dompdf-go/style"
)

// Options are the dompdf options and document state the renderers read.
type Options struct {
	DebugLayout           bool
	DebugLayoutLines      bool
	DebugLayoutBlocks     bool
	DebugLayoutInline     bool
	DebugLayoutPaddingBox bool
	JavascriptEnabled     bool

	// The document's URL context and chroot, for links (Helpers::build_url)
	Protocol, Host, BasePath string
	Chroot                   []string

	// BrokenImage is Cache::$broken_image.
	BrokenImage string

	// Background images: Options::getDpi, getTempDir and
	// getImageByteSizeLimit, and Cache::resolve_url in the stylesheet's
	// URL context
	DPI                int
	TempDir            string
	ImageByteSizeLimit int
	ResolveImage       func(url string) ImageSource

	// Warnings collects Helpers::record_warnings messages (the global
	// $_dompdf_warnings) when non-nil.
	Warnings *[]string

	// Callbacks are Dompdf::setCallbacks' begin_frame and end_frame
	// events, called with the frame and the canvas
	BeginFrame []FrameCallback
	EndFrame   []FrameCallback
}

// FrameCallback is a begin_frame or end_frame callback.
type FrameCallback func(frame int32, canvas Canvas)

// Javascripter is implemented by canvases that embed JavaScript
// (Canvas::javascript).
type Javascripter interface {
	Javascript(code string)
}

// Renderer is dompdf's Renderer: it paints the frames of a page onto the
// canvas, in dompdf's order.
type Renderer struct {
	canvas  Canvas
	layout  *layout.Context
	tree    *frame.Tree
	metrics layout.Metrics
	opts    Options

	// Cache::getTempImage: background tiles written to temp files, by image
	// and key
	tempImages map[string]string

	// TempFiles are the files written while rendering (Cache::clear removes them)
	TempFiles []string
}

// New returns a renderer for a laid-out tree.
func New(canvas Canvas, lc *layout.Context, metrics layout.Metrics, opts Options) *Renderer {
	return &Renderer{canvas: canvas, layout: lc, tree: lc.Tree, metrics: metrics, opts: opts, tempImages: map[string]string{}}
}

func (r *Renderer) frame(f int32) *frame.Frame   { return &r.tree.Frames[f] }
func (r *Renderer) styleOf(f int32) *style.Style { return r.tree.Frames[f].Style }

func get(s *style.Style, prop string) any {
	v, _ := s.Get(prop)
	return v
}

func str(s *style.Style, prop string) string {
	v, _ := get(s, prop).(string)
	return v
}

func (r *Renderer) nodeName(f int32) string {
	n := &r.tree.Doc.Nodes[r.frame(f).Node]
	return n.Name
}

func (r *Renderer) attr(f int32, name string) (string, bool) {
	n := &r.tree.Doc.Nodes[r.frame(f).Node]
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// Render is Renderer::render: paint a frame and its descendants.
func (r *Renderer) Render(f int32) {
	for _, cb := range r.opts.BeginFrame {
		cb(f, r.canvas)
	}

	st := r.styleOf(f)

	if vis := str(st, "visibility"); vis == "hidden" || vis == "collapse" {
		return
	}

	display := str(st, "display")
	transforms, _ := get(st, "transform").([]style.Transform)
	hasTransform := len(transforms) > 0

	// Starts the CSS transformation
	if hasTransform {
		r.canvas.Save()
		pb := r.frame(f).GetPaddingBox()
		x, y := pb[0], pb[1]
		origin, _ := get(st, "transform_origin").([3]style.Value)
		zero := 0.0
		w := num(st.LengthInPt(get(st, "width"), &zero))
		h := num(st.LengthInPt(get(st, "height"), &zero))
		_ = zero

		for _, t := range transforms {
			name := t.Name
			values := append([]style.Value(nil), t.Args...)

			if name == "matrix" {
				name = "transform"
			} else if name == "translate" {
				values[0] = st.LengthInPt(values[0], &w)
				values[1] = st.LengthInPt(values[1], &h)
			}

			values = append(values, x+num(st.LengthInPt(origin[0], &w)))
			values = append(values, y+num(st.LengthInPt(origin[1], &h)))

			v := func(i int) float64 {
				if i < len(values) {
					return num(values[i])
				}
				return 0
			}
			switch name {
			case "transform":
				r.canvas.Transform(v(0), v(1), v(2), v(3), v(4), v(5))
			case "translate":
				r.canvas.Translate(v(0), v(1))
			case "rotate":
				r.canvas.Rotate(v(0), v(1), v(2))
			case "scale":
				r.canvas.Scale(v(0), v(1), v(2), v(3))
			case "skew":
				r.canvas.Skew(v(0), v(1), v(2), v(3))
			}
		}
	}

	switch display {
	case "block", "list-item", "inline-block", "table", "inline-table":
		r.renderBlock(f)

	case "inline":
		if r.frame(f).IsTextNode() {
			r.renderText(f)
		} else {
			r.renderInline(f)
		}

	case "table-cell":
		r.renderTableCell(f)

	case "table-row":
		r.renderTableRow(f)

	case "table-row-group", "table-header-group", "table-footer-group":
		r.renderTableRow(f)

	case "-dompdf-list-bullet":
		r.renderListBullet(f)

	case "-dompdf-image":
		r.renderImage(f)

	case "none":
		if r.nodeName(f) == "script" {
			typ, _ := r.attr(f, "type")
			lang, _ := r.attr(f, "language")
			if typ == "text/php" || lang == "php" {
				// PhpEvaluator: isPhpEnabled is not supported (embedded PHP
				// is never evaluated)
			} else if typ == "text/javascript" || lang == "javascript" {
				if r.opts.JavascriptEnabled {
					if js, ok := r.canvas.(Javascripter); ok {
						js.Javascript(r.tree.Doc.TextContent(r.frame(f).Node))
					}
				}
			}
		}
		// Don't render children, so skip to next iter
		return
	}

	// Starts the overflow: hidden box
	if str(st, "overflow") == "hidden" {
		pb := r.frame(f).GetPaddingBox()
		x, y, w, h := pb[0], pb[1], pb[2], pb[3]
		if st.HasBorderRadius() {
			bb := r.frame(f).GetBorderBox()
			rad := st.ResolveBorderRadius(bb, &pb)
			r.canvas.ClippingRoundRectangle(x, y, w, h, rad[0], rad[1], rad[2], rad[3])
		} else {
			r.canvas.ClippingRectangle(x, y, w, h)
		}
	}

	stack := map[int][]int32{}
	for ch := r.frame(f).FirstChild; ch >= 0; ch = r.frame(ch).NextSibling {
		cs := r.styleOf(ch)
		z := 0
		if zi := get(cs, "z_index"); zi != "auto" {
			z = int(num(zi)) + 1
		} else if str(cs, "float") != "none" || r.frame(ch).IsPositioned() {
			z = 1
		}
		stack[z] = append(stack[z], ch)
	}

	keys := make([]int, 0, len(stack))
	for k := range stack {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		for _, ch := range stack[k] {
			r.Render(ch)
		}
	}

	// Ends the overflow: hidden box
	if str(st, "overflow") == "hidden" {
		r.canvas.ClippingEnd()
	}

	if hasTransform {
		r.canvas.Restore()
	}

	// Check for end frame callback
	for _, cb := range r.opts.EndFrame {
		cb(f, r.canvas)
	}
}

// setOpacity is AbstractRenderer::_set_opacity with the frame's opacity.
func (r *Renderer) setOpacity(f int32) {
	op := num(get(r.styleOf(f), "opacity"))
	opacity := r.frame(f).GetOpacity(&op)
	if opacity >= 0.0 && opacity <= 1.0 {
		r.canvas.SetOpacity(opacity, "Normal")
	}
}

// addNamedDest is AbstractRenderer::addNamedDest.
func (r *Renderer) addNamedDest(f int32) {
	if id, _ := r.attr(f, "id"); id != "" {
		r.canvas.AddNamedDest(id)
	}
	if r.nodeName(f) == "a" {
		if name, _ := r.attr(f, "name"); name != "" {
			r.canvas.AddNamedDest(name)
		}
	}
}

// addHyperlink is AbstractRenderer::addHyperlink.
func (r *Renderer) addHyperlink(f int32, box [4]float64) {
	if r.nodeName(f) != "a" {
		return
	}
	href, _ := r.attr(f, "href")
	if href == "" {
		return
	}
	if u := css.BuildURL(r.opts.Protocol, r.opts.Host, r.opts.BasePath, href, r.opts.Chroot); u != nil {
		href = *u
	}
	r.canvas.AddLink(href, box[0], box[1], box[2], box[3])
}

// debugLayout is AbstractRenderer::debugLayout.
func (r *Renderer) debugLayout(box [4]float64, color string, dash []float64) {
	if dash == nil {
		dash = []float64{}
	}
	r.canvas.Rectangle(box[0], box[1], box[2], box[3], canvasColor(style.ColorParse(color)), 0.1, dash, "butt")
}

// debugBlockLayout is Renderer\Block::debugBlockLayout.
func (r *Renderer) debugBlockLayout(f int32, color string, lines bool) {
	if !r.opts.DebugLayout {
		return
	}
	if r.opts.DebugLayoutBlocks {
		r.debugLayout(r.frame(f).GetBorderBox(), color, nil)
		if r.opts.DebugLayoutPaddingBox {
			r.debugLayout(r.frame(f).GetPaddingBox(), color, []float64{0.5, 0.5})
		}
	}
	if lines && r.opts.DebugLayoutLines && layout.IsBlockDecorator(r.frame(f).Decorator) {
		cb := r.frame(f).GetContentBox()
		for _, line := range r.layout.LineBoxes(f) {
			lw := cb[2] - line.Left - line.Right
			r.debugLayout([4]float64{cb[0] + line.Left, line.Y, lw, line.H}, "orange", nil)
		}
	}
}

// trimPHP is PHP's trim() default character set.
func trimPHP(s string) string { return strings.Trim(s, " \t\n\r\x00\x0B") }
