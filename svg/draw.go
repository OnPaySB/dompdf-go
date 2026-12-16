package svg

import (
	"bytes"
	"math"
	"strings"

	"github.com/boxesandglue/svgreader"

	"github.com/onpaysb/dompdf-go/pdf"
)

// Draw draws an SVG image in the box x, y, w, h, and reports false when it can't. name identifies the image:
// it's written to the PDF once, and data is only called for the first time. fontDir holds the fonts dompdf
// comes with.
func Draw(c *pdf.Cpdf, name, fontDir string, data func() []byte, x, y, w, h float64) bool {
	// Opacity applies to the image as a whole, which takes a group
	group := c.FillOpacity() != 1
	key := "svg:" + name
	if group {
		key += ":group"
	}
	if c.PlaceNamedForm(key, x, y, w, h) {
		return true
	}
	id, ok := form(c, data(), fontDir, group)
	if !ok {
		return false
	}
	c.NameForm(key, id)
	return c.PlaceNamedForm(key, x, y, w, h)
}

// form writes an image as a form XObject that fills the unit square.
func form(c *pdf.Cpdf, data []byte, fontDir string, group bool) (id int, ok bool) {
	// A file that svgreader can't cope with must not take down the process
	defer func() {
		if recover() != nil {
			id, ok = 0, false
		}
	}()

	doc, box, w, h, err := clean(data)
	if err != nil {
		return 0, false
	}
	image, err := svgreader.Parse(bytes.NewReader(doc))
	if err != nil {
		return 0, false
	}
	image.ViewBox = svgreader.ViewBox{MinX: box[0], MinY: box[1], Width: box[2], Height: box[3]}
	w, h = w*svgreader.PointsPerUserUnit, h*svgreader.PointsPerUserUnit

	host := &host{pdf: c, fontDir: fontDir, resources: &pdf.Resources{}, shadings: map[*svgreader.Gradient]int{}}
	content := image.RenderPDF(svgreader.RenderOptions{
		Width: w, Height: h, TextRenderer: host, ShadingRegistrar: host, OpacityRegistrar: host,
	})
	return c.AddFormXObject(pdf.Form{
		// A form inherits the line style of the page, and SVG has its own default for the miter limit
		Content:   append([]byte("1 w 0 J 0 j 4 M [] 0 d\n"), cleanNumbers(content)...),
		BBox:      [4]float64{0, -h, w, 0},
		Matrix:    [6]float64{1 / w, 0, 0, 1 / h, 0, 1},
		Resources: host.resources,
		Group:     group,
	}), true
}

// host supplies what the content stream of an image refers to.
type host struct {
	pdf       *pdf.Cpdf
	fontDir   string
	resources *pdf.Resources // of the form being drawn
	outer     []*pdf.Resources
	shadings  map[*svgreader.Gradient]int
}

// RegisterShading implements svgreader.ShadingRegistrar.
func (o *host) RegisterShading(req svgreader.ShadingRequest) string {
	g := req.Gradient
	if len(g.Stops) == 0 {
		return ""
	}
	id, ok := o.shadings[g]
	if !ok {
		stops := make([]pdf.ColorStop, len(g.Stops))
		for i, s := range g.Stops {
			stops[i] = pdf.ColorStop{Offset: s.Offset, Color: []float64{s.Color.R, s.Color.G, s.Color.B}}
		}
		typ, coords := g.Shading()
		id = o.pdf.AddShading(typ, coords, stops)
		o.shadings[g] = id
	}
	matrix := req.CTM.Multiply(g.GradientTransform)
	return o.resources.Use(pdf.PatternResource, o.pdf.AddPattern(id, matrix))
}

// RegisterAlpha implements svgreader.OpacityRegistrar.
func (o *host) RegisterAlpha(fill, stroke float64) string {
	return o.resources.Use(pdf.StateResource, o.pdf.AddAlphaState(fill, stroke))
}

// BeginGroup implements svgreader.OpacityRegistrar.
func (o *host) BeginGroup() bool {
	o.outer = append(o.outer, o.resources)
	o.resources = &pdf.Resources{}
	return true
}

// EndGroup implements svgreader.OpacityRegistrar.
func (o *host) EndGroup(content string, bbox [4]float64) string {
	id := o.pdf.AddFormXObject(pdf.Form{Content: cleanNumbers(content), BBox: bbox, Resources: o.resources, Group: true})
	o.resources = o.outer[len(o.outer)-1]
	o.outer = o.outer[:len(o.outer)-1]
	return o.resources.Use(pdf.FormResource, id)
}

// RegisterGradientMask implements svgreader.OpacityRegistrar.
func (o *host) RegisterGradientMask(mask svgreader.GradientMask) string {
	g := mask.Gradient
	stops := make([]pdf.ColorStop, len(g.Stops))
	for i, s := range g.Stops {
		stops[i] = pdf.ColorStop{Offset: s.Offset, Color: []float64{s.StopOpacity * mask.Opacity}}
	}
	typ, coords := g.Shading()
	res := &pdf.Resources{}
	name := res.Use(pdf.ShadingResource, o.pdf.AddShading(typ, coords, stops))
	content := mask.Matrix.Multiply(g.GradientTransform).PDFOperator() + "\n/" + name + " sh"
	id := o.pdf.AddFormXObject(pdf.Form{
		Content: cleanNumbers(content), BBox: mask.BBox, Resources: res, Group: true, Gray: true,
	})
	return o.resources.Use(pdf.StateResource, o.pdf.AddMaskState(id))
}

// RenderText implements svgreader.TextRenderer. The text is upside down in the coordinates of SVG.
func (o *host) RenderText(text string, x, y, size float64, family, weight, style, anchor string, fill svgreader.Color) string {
	if text == "" || !(size > 0 && size < 1e5) {
		return ""
	}
	ops := o.pdf.TextOperators(o.resources, o.fontDir+"/"+fontName(text, family, weight, style), size, text)
	if ops == "" {
		return ""
	}
	switch anchor {
	case "middle":
		x -= o.pdf.TextWidth(size, text, 0, 0) / 2
	case "end":
		x -= o.pdf.TextWidth(size, text, 0, 0)
	}
	return fill.PDFNonstroking() + "\nBT " + textMatrix(x, y) + " " + ops + " ET"
}

// fontName picks one of the fonts dompdf comes with: a core font, or DejaVu for text they can't show.
func fontName(text, family, weight, style string) string {
	bold := weight == "bold" || weight == "bolder" || len(weight) == 3 && weight >= "600"
	italic := style == "italic" || style == "oblique"
	pick := func(names [4]string) string {
		i := 0
		if bold {
			i++
		}
		if italic {
			i += 2
		}
		return names[i]
	}

	// Without a family the text is in the default font of a browser
	kind := "sans-serif"
	if strings.TrimSpace(family) == "" {
		kind = "serif"
	}
	for _, name := range strings.Split(strings.ToLower(family), ",") {
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		if k, ok := fontKinds[name]; ok {
			kind = k
			break
		}
	}
	if !pdf.InWindows1252(text) {
		switch kind {
		case "serif":
			return pick([4]string{"DejaVuSerif", "DejaVuSerif-Bold", "DejaVuSerif-Italic", "DejaVuSerif-BoldItalic"})
		case "monospace":
			return pick([4]string{"DejaVuSansMono", "DejaVuSansMono-Bold", "DejaVuSansMono-Oblique", "DejaVuSansMono-BoldOblique"})
		}
		return pick([4]string{"DejaVuSans", "DejaVuSans-Bold", "DejaVuSans-Oblique", "DejaVuSans-BoldOblique"})
	}
	switch kind {
	case "serif":
		return pick([4]string{"Times-Roman", "Times-Bold", "Times-Italic", "Times-BoldItalic"})
	case "monospace":
		return pick([4]string{"Courier", "Courier-Bold", "Courier-Oblique", "Courier-BoldOblique"})
	}
	return pick([4]string{"Helvetica", "Helvetica-Bold", "Helvetica-Oblique", "Helvetica-BoldOblique"})
}

var fontKinds = map[string]string{
	"sans-serif": "sans-serif", "helvetica": "sans-serif", "arial": "sans-serif", "verdana": "sans-serif",
	"dejavu sans": "sans-serif", "serif": "serif", "times": "serif", "times new roman": "serif", "times-roman": "serif",
	"georgia": "serif", "cursive": "serif", "dejavu serif": "serif", "monospace": "monospace", "courier": "monospace",
	"courier new": "monospace", "consolas": "monospace", "dejavu sans mono": "monospace",
}

// cleanNumbers replaces the numbers in a content stream that PDF has no notation for (NaN and infinities) or
// that readers can't hold. The text in the stream is hexadecimal, so it has none of them.
func cleanNumbers(content string) []byte {
	out := make([]byte, 0, len(content))
	for i := 0; i < len(content); {
		ch := content[i]
		if ch == '<' {
			end := strings.IndexByte(content[i:], '>')
			if end < 0 {
				break
			}
			out = append(out, content[i:i+end+1]...)
			i += end + 1
			continue
		}
		if strings.IndexByte(" \n[]", ch) >= 0 {
			out = append(out, ch)
			i++
			continue
		}
		end := i
		for end < len(content) && strings.IndexByte(" \n[]<", content[end]) < 0 {
			end++
		}
		if token := content[i:end]; badNumber(token) {
			out = append(out, '0')
		} else {
			out = append(out, token...)
		}
		i = end
	}
	return out
}

func badNumber(token string) bool {
	t := strings.TrimLeft(token, "+-")
	if t == "NaN" || t == "Inf" {
		return true
	}
	if len(t) < 10 || t[0] < '0' || t[0] > '9' {
		return false
	}
	v, ok := number(t)
	return !ok || math.IsNaN(v)
}

func textMatrix(x, y float64) string {
	return strings.TrimSuffix(svgreader.Matrix{1, 0, 0, -1, x, y}.PDFOperator(), "cm") + "Tm"
}
