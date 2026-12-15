package render

import (
	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/style"
)

// Canvas is the part of dompdf's Canvas (Adapter\CPDF) the renderers draw
// with. pdf.Canvas implements it.
type Canvas interface {
	SetOpacity(opacity float64, mode string)
	Line(x1, y1, x2, y2 float64, col pdf.CanvasColor, width float64, style []float64, cap string)
	Arc(x, y, r1, r2, astart, aend float64, col pdf.CanvasColor, width float64, style []float64, cap string)
	Rectangle(x1, y1, w, h float64, col pdf.CanvasColor, width float64, style []float64, cap string)
	FilledRectangle(x1, y1, w, h float64, col pdf.CanvasColor)
	ClippingRectangle(x1, y1, w, h float64)
	ClippingRoundRectangle(x1, y1, w, h, rTL, rTR, rBR, rBL float64)
	ClippingPolygon(points []float64)
	ClippingEnd()
	Save()
	Restore()
	Rotate(angle, x, y float64)
	Skew(ax, ay, x, y float64)
	Scale(sx, sy, x, y float64)
	Translate(tx, ty float64)
	Transform(a, b, c, d, e, f float64)
	Circle(x, y, r float64, col pdf.CanvasColor, width *float64, style []float64, fill bool)
	Image(img string, x, y, w, h float64)
	Text(x, y float64, text, font string, size float64, col pdf.CanvasColor, wordSpace, charSpace, angle float64)
	AddNamedDest(name string)
	AddLink(url string, x, y, width, height float64)
	FontBaseline(font string, size float64) float64
	Height() float64
	CpdfAddImagePng(png []byte, key string, x, y, w, h float64)
	PDF() *pdf.Cpdf
}

// canvasColor converts a computed color (Color::getArray, or a string such
// as "transparent") to the canvas color the adapter reads: components 0-2,
// CMYK when component 3 is set, and the "alpha" key.
func canvasColor(v any) pdf.CanvasColor {
	switch c := v.(type) {
	case style.Color:
		var out pdf.CanvasColor
		n := 3
		if c.Comp[3] != nil {
			n = 4
		}
		out.N = n
		for i := 0; i < n; i++ {
			out.V[i] = num(c.Comp[i])
		}
		out.Alpha = c.Alpha
		out.HasAlpha = true
		return out
	case *style.Color:
		if c == nil {
			return pdf.CanvasColor{Color: pdf.RGB(0, 0, 0)}
		}
		return canvasColor(*c)
	case string:
		return pdf.CanvasColor{Color: pdf.StringColor(c)}
	}
	return pdf.CanvasColor{Color: pdf.RGB(0, 0, 0)}
}

// num is PHP's numeric read of a value (null and strings are 0).
func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	return 0
}

// mapColor is array_map($fn, $color) over a color array: the components and
// the alpha, while non-numeric entries (null components) stay as they are.
func mapColor(v any, fn func(float64) float64) any {
	switch c := v.(type) {
	case style.Color:
		out := c
		for i, comp := range c.Comp {
			switch comp.(type) {
			case float64, int, int64:
				out.Comp[i] = fn(num(comp))
			}
		}
		out.Alpha = fn(c.Alpha)
		return out
	case *style.Color:
		if c == nil {
			return v
		}
		return mapColor(*c, fn)
	}
	// A string is not an array: array_map fails in PHP; keep it
	return v
}
