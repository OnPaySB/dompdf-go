// This file ports Renderer/AbstractRenderer.php: backgrounds, borders and
// outlines, the border line styles and the dash patterns.

package render

import (
	"math"

	"github.com/onpaysb/dompdf-go/style"
)

// renderBackground is AbstractRenderer::_render_background.
func (r *Renderer) renderBackground(f int32, box [4]float64) {
	st := r.styleOf(f)
	color := get(st, "background_color")
	image := get(st, "background_image")
	x, y, w, h := box[0], box[1], box[2], box[3]

	if color == "transparent" && image == "none" {
		return
	}

	if st.HasBorderRadius() {
		rad := st.ResolveBorderRadius(box, nil)
		r.canvas.ClippingRoundRectangle(x, y, w, h, rad[0], rad[1], rad[2], rad[3])
	}

	if color != "transparent" {
		r.canvas.FilledRectangle(x, y, w, h, canvasColor(color))
	}

	if image != "none" {
		r.backgroundImage(image, x, y, w, h, st)
	}

	if st.HasBorderRadius() {
		r.canvas.ClippingEnd()
	}
}

// borderSide is one side of Style::get_border_properties.
type borderSide struct {
	name  string
	width any
	style string
	color any
}

// borderProps is Style::get_border_properties, in its key order: top,
// bottom, right, left.
func borderProps(st *style.Style) []borderSide {
	bp := st.GetBorderProperties()
	out := make([]borderSide, 0, 4)
	for _, side := range []string{"top", "bottom", "right", "left"} {
		p := bp[side]
		s, _ := p["style"].(string)
		out = append(out, borderSide{name: side, width: p["width"], style: s, color: p["color"]})
	}
	return out
}

// sameSide is PHP's === on two border property arrays.
func sameSide(a, b borderSide) bool {
	return a.style == b.style && phpIdentical(a.width, b.width) && phpIdentical(a.color, b.color)
}

// phpIdentical is === on style values: numbers of the same type and value,
// equal strings, or colors with identical entries.
func phpIdentical(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case int:
		y, ok := b.(int)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *style.Color:
		y, ok := b.(*style.Color)
		if !ok || x == nil || y == nil {
			return ok && x == y
		}
		return phpIdentical(*x, *y)
	case style.Color:
		y, ok := b.(style.Color)
		if !ok || x.CMYK != y.CMYK || x.Valid != y.Valid || x.Alpha != y.Alpha || !phpIdentical(x.Hex, y.Hex) {
			return false
		}
		for i := range x.Comp {
			if !phpIdentical(x.Comp[i], y.Comp[i]) {
				return false
			}
		}
		return true
	case nil:
		return b == nil
	}
	return false
}

// renderBorder is AbstractRenderer::_render_border.
func (r *Renderer) renderBorder(f int32, box [4]float64, cornerStyle string) {
	st := r.styleOf(f)
	bp := borderProps(st)
	x, y, w, h := box[0], box[1], box[2], box[3]
	rad := st.ResolveBorderRadius(box, nil)
	tl, tr, br, bl := rad[0], rad[1], rad[2], rad[3]

	top, bottom, right, left := bp[0], bp[1], bp[2], bp[3]

	// Short-cut: If all the borders are "solid" with the same color and
	// style, and no radius, we'd better draw a rectangle
	if top.style == "solid" &&
		sameSide(top, right) &&
		sameSide(right, bottom) &&
		sameSide(bottom, left) &&
		!st.HasBorderRadius() {
		if top.color == "transparent" || num(top.width) <= 0 {
			return
		}

		width := num(st.LengthInPt(top.width, nil))
		r.canvas.Rectangle(x+width/2, y+width/2, w-width, h-width, canvasColor(top.color), width, []float64{}, "butt")
		return
	}

	// Do it the long way
	widths := [4]float64{
		num(st.LengthInPt(top.width, nil)),
		num(st.LengthInPt(right.width, nil)),
		num(st.LengthInPt(bottom.width, nil)),
		num(st.LengthInPt(left.width, nil)),
	}

	for _, props := range bp {
		if props.style == "none" ||
			props.style == "hidden" ||
			props.color == "transparent" ||
			num(props.width) <= 0 {
			continue
		}

		x, y, w, h := box[0], box[1], box[2], box[3]
		var length, r1, r2 float64

		switch props.name {
		case "top":
			length = w
			r1, r2 = tl, tr
		case "bottom":
			length = w
			y += h
			r1, r2 = bl, br
		case "left":
			length = h
			r1, r2 = tl, bl
		case "right":
			length = h
			x += w
			r1, r2 = tr, br
		}

		r.borderStyle(props.style, x, y, length, props.color, widths, props.name, cornerStyle, r1, r2)
	}
}

// renderOutline is AbstractRenderer::_render_outline.
func (r *Renderer) renderOutline(f int32, box [4]float64, cornerStyle string) {
	st := r.styleOf(f)
	width := num(get(st, "outline_width"))
	outlineStyle := str(st, "outline_style")
	color := get(st, "outline_color")

	if outlineStyle == "none" || color == "transparent" || width <= 0 {
		return
	}

	offset := num(get(st, "outline_offset"))

	x, y, w, h := box[0], box[1], box[2], box[3]
	d := width + offset
	outlineBox := [4]float64{x - d, y - d, w + d*2, h + d*2}
	rad := st.ResolveBorderRadius(box, &outlineBox)
	tl, tr, br, bl := rad[0], rad[1], rad[2], rad[3]

	x -= offset
	y -= offset
	w += offset * 2
	h += offset * 2

	// For a simple outline, we can draw a rectangle
	if outlineStyle == "solid" && !st.HasBorderRadius() {
		x -= width / 2
		y -= width / 2
		w += width
		h += width

		r.canvas.Rectangle(x, y, w, h, canvasColor(color), width, []float64{}, "butt")
		return
	}

	x -= width
	y -= width
	w += width * 2
	h += width * 2

	widths := [4]float64{width, width, width, width}

	for _, side := range []string{"top", "right", "left", "bottom"} {
		var length, sideX, sideY, r1, r2 float64
		switch side {
		case "top":
			length = w
			sideX, sideY = x, y
			r1, r2 = tl, tr
		case "bottom":
			length = w
			sideX, sideY = x, y+h
			r1, r2 = bl, br
		case "left":
			length = h
			sideX, sideY = x, y
			r1, r2 = tl, bl
		case "right":
			length = h
			sideX, sideY = x+w, y
			r1, r2 = tr, br
		}

		r.borderStyle(outlineStyle, sideX, sideY, length, color, widths, side, cornerStyle, r1, r2)
	}
}

// borderStyle is the $this->{"_border_$style"}(...) dispatch.
func (r *Renderer) borderStyle(name string, x, y, length float64, color any, widths [4]float64, side, cornerStyle string, r1, r2 float64) {
	switch name {
	case "dotted", "dashed", "solid":
		r.borderLine(x, y, length, color, widths, side, cornerStyle, name, r1, r2)
	case "double":
		r.borderDouble(x, y, length, color, widths, side, cornerStyle, r1, r2)
	case "groove":
		r.borderGroove(x, y, length, color, widths, side, cornerStyle, r1, r2)
	case "ridge":
		r.borderRidge(x, y, length, color, widths, side, cornerStyle, r1, r2)
	case "inset":
		r.borderInset(x, y, length, color, widths, side, cornerStyle, r1, r2)
	case "outset":
		r.borderOutset(x, y, length, color, widths, side, cornerStyle, r1, r2)
	default:
		// PHP calls an undefined method here and fails
		panic("Call to undefined method _border_" + name + "()")
	}
}

// applyRatio is AbstractRenderer::_apply_ratio.
func applyRatio(side string, ratio, top, right, bottom, left float64, x, y, length, r1, r2 *float64) {
	switch side {
	case "top":
		*r1 -= left * ratio
		*r2 -= right * ratio
		*x += left * ratio
		*y += top * ratio
		*length -= left*ratio + right*ratio
	case "bottom":
		*r1 -= right * ratio
		*r2 -= left * ratio
		*x += left * ratio
		*y -= bottom * ratio
		*length -= left*ratio + right*ratio
	case "left":
		*r1 -= top * ratio
		*r2 -= bottom * ratio
		*x += left * ratio
		*y += top * ratio
		*length -= top*ratio + bottom*ratio
	case "right":
		*r1 -= bottom * ratio
		*r2 -= top * ratio
		*x -= right * ratio
		*y += top * ratio
		*length -= top*ratio + bottom*ratio
	}
}

func (r *Renderer) borderDouble(x, y, length float64, color any, widths [4]float64, side, cornerStyle string, r1, r2 float64) {
	top, right, bottom, left := widths[0], widths[1], widths[2], widths[3]
	third := [4]float64{top / 3, right / 3, bottom / 3, left / 3}

	// draw the outer border
	r.borderLine(x, y, length, color, third, side, cornerStyle, "solid", r1, r2)

	applyRatio(side, 2.0/3.0, top, right, bottom, left, &x, &y, &length, &r1, &r2)

	r.borderLine(x, y, length, color, third, side, cornerStyle, "solid", r1, r2)
}

func (r *Renderer) borderGroove(x, y, length float64, color any, widths [4]float64, side, cornerStyle string, r1, r2 float64) {
	top, right, bottom, left := widths[0], widths[1], widths[2], widths[3]
	half := [4]float64{top / 2, right / 2, bottom / 2, left / 2}

	r.borderInset(x, y, length, color, half, side, cornerStyle, r1, r2)

	applyRatio(side, 0.5, top, right, bottom, left, &x, &y, &length, &r1, &r2)

	r.borderOutset(x, y, length, color, half, side, cornerStyle, r1, r2)
}

func (r *Renderer) borderRidge(x, y, length float64, color any, widths [4]float64, side, cornerStyle string, r1, r2 float64) {
	top, right, bottom, left := widths[0], widths[1], widths[2], widths[3]
	half := [4]float64{top / 2, right / 2, bottom / 2, left / 2}

	r.borderOutset(x, y, length, color, half, side, cornerStyle, r1, r2)

	applyRatio(side, 0.5, top, right, bottom, left, &x, &y, &length, &r1, &r2)

	r.borderInset(x, y, length, color, half, side, cornerStyle, r1, r2)
}

// tint is AbstractRenderer::_tint.
func tint(c float64) float64 { return math.Min(1, c+0.16) }

// shade is AbstractRenderer::_shade.
func shade(c float64) float64 { return math.Max(0, c-0.33) }

func (r *Renderer) borderInset(x, y, length float64, color any, widths [4]float64, side, cornerStyle string, r1, r2 float64) {
	switch side {
	case "top", "left":
		r.borderLine(x, y, length, mapColor(color, shade), widths, side, cornerStyle, "solid", r1, r2)
	case "bottom", "right":
		r.borderLine(x, y, length, mapColor(color, tint), widths, side, cornerStyle, "solid", r1, r2)
	}
}

func (r *Renderer) borderOutset(x, y, length float64, color any, widths [4]float64, side, cornerStyle string, r1, r2 float64) {
	switch side {
	case "top", "left":
		r.borderLine(x, y, length, mapColor(color, tint), widths, side, cornerStyle, "solid", r1, r2)
	case "bottom", "right":
		r.borderLine(x, y, length, mapColor(color, shade), widths, side, cornerStyle, "solid", r1, r2)
	}
}

// phpRound is PHP's round(): half away from zero.
func phpRound(v float64) float64 {
	if v < 0 {
		return -math.Floor(-v + 0.5)
	}
	return math.Floor(v + 0.5)
}

// dashPattern is AbstractRenderer::dashPattern: the dash pattern and line cap
// for a border style.
func dashPattern(styleName string, width, length float64) ([]float64, string) {
	if styleName == "dashed" {
		w := 3 * width

		var s float64
		if length < w {
			s = w
		} else {
			// Scale dashes and gaps
			rr := phpRound(length / w)
			if math.Mod(rr, 2) == 0 {
				rr++
			}
			s = length / rr
		}

		return []float64{s}, "butt"
	}

	if styleName == "dotted" {
		// Draw circles along the line
		// Round caps extend outwards by half line width, so a zero dash
		// width results in a circle
		gap := 1.0
		if width <= 1 {
			gap = 2
		}
		w := (gap + 1) * width

		var s float64
		if length < w {
			s = w
		} else {
			// Only scale gaps
			l := length - width
			rr := math.Max(phpRound(l/w), 1)
			s = l / rr
		}

		return []float64{0, s}, "round"
	}

	return []float64{}, "butt"
}

// borderLine is AbstractRenderer::_border_line: draws one side of a border,
// with its rounded corners.
func (r *Renderer) borderLine(x, y, length float64, colorV any, widths [4]float64, side, cornerStyle, patternName string, r1, r2 float64) {
	top, right, bottom, left := widths[0], widths[1], widths[2], widths[3]
	var width float64
	switch side {
	case "top":
		width = top
	case "right":
		width = right
	case "bottom":
		width = bottom
	case "left":
		width = left
	}
	color := canvasColor(colorV)

	// No need to clip corners if border radius is large enough
	cornerClip := cornerStyle == "bevel" && (r1 < width || r2 < width)
	lineLength := length - r1 - r2
	pattern, cap := dashPattern(patternName, width, lineLength)

	// Determine arc border radius for corner arcs
	halfWidth := width / 2
	ar1 := math.Max(r1-halfWidth, 0)
	ar2 := math.Max(r2-halfWidth, 0)

	// Small angle adjustments to prevent the background from shining through
	adj1 := ar1 / 80
	adj2 := ar2 / 80

	// Adjust line width and corner angles to account for the fact that
	// round caps extend outwards. The line is actually only shifted below,
	// not shortened, as otherwise the end dash (circle) will vanish
	// occasionally
	dl := 0.0
	if cap == "round" {
		dl = halfWidth
	}

	if cap == "round" && ar1 > 0 {
		adj1 -= rad2deg(math.Asin(halfWidth / ar1))
	}
	if cap == "round" && ar2 > 0 {
		adj2 -= rad2deg(math.Asin(halfWidth / ar2))
	}

	switch side {
	case "top":
		if cornerClip {
			points := []float64{
				x, y,
				x, y - 1, // Extend outwards to avoid gaps
				x + length, y - 1, // Extend outwards to avoid gaps
				x + length, y,
				x + length - math.Max(right, r2), y + math.Max(width, r2),
				x + math.Max(left, r1), y + math.Max(width, r1),
			}
			r.canvas.ClippingPolygon(points)
		}

		y += halfWidth

		if ar1 > 0 && adj1 > -22.5 {
			r.canvas.Arc(x+r1, y+ar1, ar1, ar1, 90-adj1, 135+adj1, color, width, pattern, cap)
		}

		if lineLength > 0 {
			r.canvas.Line(x+dl+r1, y, x+dl+length-r2, y, color, width, pattern, cap)
		}

		if ar2 > 0 && adj2 > -22.5 {
			r.canvas.Arc(x+length-r2, y+ar2, ar2, ar2, 45-adj2, 90+adj2, color, width, pattern, cap)
		}

	case "bottom":
		if cornerClip {
			points := []float64{
				x, y,
				x, y + 1, // Extend outwards to avoid gaps
				x + length, y + 1, // Extend outwards to avoid gaps
				x + length, y,
				x + length - math.Max(right, r2), y - math.Max(width, r2),
				x + math.Max(left, r1), y - math.Max(width, r1),
			}
			r.canvas.ClippingPolygon(points)
		}

		y -= halfWidth

		if ar1 > 0 && adj1 > -22.5 {
			r.canvas.Arc(x+r1, y-ar1, ar1, ar1, 225-adj1, 270+adj1, color, width, pattern, cap)
		}

		if lineLength > 0 {
			r.canvas.Line(x+dl+r1, y, x+dl+length-r2, y, color, width, pattern, cap)
		}

		if ar2 > 0 && adj2 > -22.5 {
			r.canvas.Arc(x+length-r2, y-ar2, ar2, ar2, 270-adj2, 315+adj2, color, width, pattern, cap)
		}

	case "left":
		if cornerClip {
			points := []float64{
				x, y,
				x - 1, y, // Extend outwards to avoid gaps
				x - 1, y + length, // Extend outwards to avoid gaps
				x, y + length,
				x + math.Max(width, r2), y + length - math.Max(bottom, r2),
				x + math.Max(width, r1), y + math.Max(top, r1),
			}
			r.canvas.ClippingPolygon(points)
		}

		x += halfWidth

		if ar1 > 0 && adj1 > -22.5 {
			r.canvas.Arc(x+ar1, y+r1, ar1, ar1, 135-adj1, 180+adj1, color, width, pattern, cap)
		}

		if lineLength > 0 {
			r.canvas.Line(x, y+dl+r1, x, y+dl+length-r2, color, width, pattern, cap)
		}

		if ar2 > 0 && adj2 > -22.5 {
			r.canvas.Arc(x+ar2, y+length-r2, ar2, ar2, 180-adj2, 225+adj2, color, width, pattern, cap)
		}

	case "right":
		if cornerClip {
			points := []float64{
				x, y,
				x + 1, y, // Extend outwards to avoid gaps
				x + 1, y + length, // Extend outwards to avoid gaps
				x, y + length,
				x - math.Max(width, r2), y + length - math.Max(bottom, r2),
				x - math.Max(width, r1), y + math.Max(top, r1),
			}
			r.canvas.ClippingPolygon(points)
		}

		x -= halfWidth

		if ar1 > 0 && adj1 > -22.5 {
			r.canvas.Arc(x-ar1, y+r1, ar1, ar1, 0-adj1, 45+adj1, color, width, pattern, cap)
		}

		if lineLength > 0 {
			r.canvas.Line(x, y+dl+r1, x, y+dl+length-r2, color, width, pattern, cap)
		}

		if ar2 > 0 && adj2 > -22.5 {
			r.canvas.Arc(x-ar2, y+length-r2, ar2, ar2, 315-adj2, 360+adj2, color, width, pattern, cap)
		}
	}

	if cornerClip {
		r.canvas.ClippingEnd()
	}
}

func rad2deg(v float64) float64 { return v * 180 / math.Pi }
