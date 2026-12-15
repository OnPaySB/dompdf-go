// This file ports the frame renderers: Renderer/Block.php, Inline.php,
// Text.php, Image.php, TableCell.php, TableRow.php, TableRowGroup.php and
// ListBullet.php.

package render

import (
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/layout"
)

// renderBlock is Renderer\Block::render.
func (r *Renderer) renderBlock(f int32) {
	st := r.styleOf(f)

	r.setOpacity(f)

	// Avoid rendering the body's background and border twice
	box := r.frame(f).GetBorderBox()
	if r.nodeName(f) == "body" {
		// Margins are resolved at this point
		h, _ := r.frame(f).GetContainingBlock(3)
		box[3] = h - num(get(st, "margin_top")) - num(get(st, "margin_bottom"))
	}

	r.renderBackground(f, box)
	r.renderBorder(f, box, "bevel")
	r.renderOutline(f, box, "bevel")

	r.addNamedDest(f)
	r.addHyperlink(f, box)

	r.debugBlockLayout(f, "red", false)
}

// renderInline is Renderer\Inline::render.
func (r *Renderer) renderInline(f int32) {
	child := r.frame(f).FirstChild
	for child >= 0 && !r.frame(child).IsInFlow() {
		child = r.frame(child).NextSibling
	}
	if child < 0 {
		return // No children, no service
	}

	st := r.styleOf(f)

	r.setOpacity(f)

	x, _ := r.frame(child).GetPosition(0)
	y, _ := r.frame(child).GetPosition(1)
	w, h := r.childSize(f)

	cbw, cbwOK := r.frame(f).GetContainingBlock(2)
	var cbwRef *float64
	if cbwOK {
		cbwRef = &cbw
	}
	marginLeft := num(st.LengthInPt(get(st, "margin_left"), cbwRef))
	pt := num(st.LengthInPt(get(st, "padding_top"), cbwRef))
	pb := num(st.LengthInPt(get(st, "padding_bottom"), cbwRef))

	// Make sure that border and background start inside the left margin
	// Extend the drawn box by border and padding in vertical direction, as
	// these do not affect layout
	// FIXME: Using a small vertical offset of a fraction of the height here
	// to work around the vertical position being slightly off in general
	x += marginLeft
	btw := num(get(st, "border_top_width"))
	bbw := num(get(st, "border_bottom_width"))
	y -= btw + pt - (h * 0.1)
	h += btw + pt + bbw + pb

	box := [4]float64{x, y, w, h}
	r.renderBackground(f, box)
	r.renderBorder(f, box, "bevel")
	r.renderOutline(f, box, "bevel")

	r.addNamedDest(f)
	r.addHyperlink(f, box)

	if r.opts.DebugLayout && r.opts.DebugLayoutInline {
		r.debugLayout(box, "blue", nil)

		if r.opts.DebugLayoutPaddingBox {
			blw := num(get(st, "border_left_width"))
			brw := num(get(st, "border_right_width"))
			padding := [4]float64{x + blw, y + btw, w - blw - brw, h - btw - bbw}
			r.debugLayout(padding, "blue", []float64{0.5, 0.5})
		}
	}
}

// childSize is Renderer\Inline::get_child_size: the summed width and the
// maximum height of the in-flow children's border boxes.
func (r *Renderer) childSize(f int32) (float64, float64) {
	w, h := 0.0, 0.0

	for ch := r.frame(f).FirstChild; ch >= 0; ch = r.frame(ch).NextSibling {
		if !r.frame(ch).IsInFlow() {
			continue
		}

		// Skip trailing white space
		if r.nodeValue(ch) == " " && r.frame(ch).PrevSibling >= 0 && r.frame(ch).NextSibling < 0 {
			break
		}

		cs := r.styleOf(ch)
		autoWidth := get(cs, "width") == "auto"
		autoHeight := get(cs, "height") == "auto"
		bb := r.frame(ch).GetBorderBox()
		childW, childH := bb[2], bb[3]

		if autoWidth || autoHeight {
			w2, h2 := r.childSize(ch)

			if autoWidth {
				childW = w2
			}

			if autoHeight {
				childH = h2
			}
		}

		w += childW
		if childH > h {
			h = childH
		}
	}

	return w, h
}

// nodeValue is DOMNode::$nodeValue.
func (r *Renderer) nodeValue(f int32) string {
	return r.tree.Doc.TextContent(r.frame(f).Node)
}

// Renderer\Text constants.
const (
	decoThickness     = 0.02 // Thickness of underline. Screen: 0.08, print: better less, e.g. 0.04
	underlineOffset   = 0.0  // Relative to bottom of text, as fraction of height
	overlineOffset    = 0.0  // Relative to top of text
	linethroughOffset = 0.0  // Relative to centre of text
	decoExtension     = 0.0  // How far to extend lines past either end, in pt
)

// renderText is Renderer\Text::render.
func (r *Renderer) renderText(f int32) {
	st := r.styleOf(f)
	text := r.layout.Text(f)

	if text == "" {
		return
	}

	r.setOpacity(f)

	x, _ := r.frame(f).GetPosition(0)
	y, _ := r.frame(f).GetPosition(1)
	cbw, cbwOK := r.frame(f).GetContainingBlock(2)
	var cbwRef *float64
	if cbwOK {
		cbwRef = &cbw
	}

	x += num(st.LengthInPt([]any{get(st, "margin_left"), get(st, "padding_left"), get(st, "border_left_width")}, cbwRef))

	fontName := str(st, "font_family")
	size := num(get(st, "font_size"))
	frameFontSize := r.metrics.FontHeight(fontName, size)
	wordSpacing := r.frame(f).TextSpacing + num(get(st, "word_spacing"))
	letterSpacing := num(get(st, "letter_spacing"))
	width := num(get(st, "width"))

	r.canvas.Text(x, y, text, fontName, size, canvasColor(get(st, "color")), wordSpacing, letterSpacing, 0)

	// Handle text decoration:
	// http://www.w3.org/TR/CSS21/text.html#propdef-text-decoration

	// Draw all applicable text-decorations.  Start with the root and work our
	// way down.
	lineThickness := size * decoThickness
	underlineOff := size * underlineOffset
	overlineOff := size * overlineOffset
	linethroughOff := size * linethroughOffset
	underlinePosition := -0.08

	if font := r.canvas.PDF().Fonts(fontName); font != nil {
		if v, ok := font.Prop("UnderlinePosition"); ok {
			underlinePosition = phpNumericString(v) / 1000
		}
		if v, ok := font.Prop("UnderlineThickness"); ok {
			lineThickness = size * (phpNumericString(v) / 1000)
		}
	}

	descent := size * underlinePosition
	base := frameFontSize

	// Handle the last child properly
	var stack []int32
	for p := r.frame(f).Parent; p >= 0; p = r.frame(p).Parent {
		stack = append(stack, p)
	}

	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		textDeco := get(r.styleOf(p), "text_decoration")
		if textDeco == "none" {
			continue
		}

		decoY := y
		color := get(r.styleOf(p), "color")

		switch textDeco {
		case "underline":
			decoY += base - descent + underlineOff + lineThickness/2
		case "overline":
			decoY += overlineOff + lineThickness/2
		case "line-through":
			decoY += base*0.7 + linethroughOff
		default:
			continue
		}

		dx := 0.0
		x1 := x - decoExtension
		x2 := x + width + dx + decoExtension
		r.canvas.Line(x1, decoY, x2, decoY, canvasColor(color), lineThickness, []float64{}, "butt")
	}

	if r.opts.DebugLayout && r.opts.DebugLayoutLines {
		textWidth := r.metrics.TextWidth(text, fontName, size, wordSpacing, letterSpacing)
		r.debugLayout([4]float64{x, y, textWidth, frameFontSize}, "orange", []float64{0.5, 0.5})
	}
}

// phpNumericString is a numeric string as PHP's arithmetic reads it.
func phpNumericString(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v
}

// renderImage is Renderer\Image::render.
func (r *Renderer) renderImage(f int32) {
	st := r.styleOf(f)
	box := r.frame(f).GetBorderBox()

	r.setOpacity(f)

	// Render background & borders
	r.renderBackground(f, box)
	r.renderBorder(f, box, "bevel")
	r.renderOutline(f, box, "bevel")

	content := r.frame(f).GetContentBox()
	x, y, w, h := content[0], content[1], content[2], content[3]

	src := r.frame(f).ImageURL
	alt, _ := r.attr(f, "alt")

	if src == r.opts.BrokenImage && alt != "" {
		fontName := str(st, "font_family")
		size := num(get(st, "font_size"))
		r.canvas.Text(x, y, alt, fontName, size, canvasColor(get(st, "color")),
			num(get(st, "word_spacing")), num(get(st, "letter_spacing")), 0)
	} else if w > 0 && h > 0 {
		if st.HasBorderRadius() {
			rad := st.ResolveBorderRadius(box, &content)
			r.canvas.ClippingRoundRectangle(x, y, w, h, rad[0], rad[1], rad[2], rad[3])
		}

		r.canvas.Image(src, x, y, w, h)

		if st.HasBorderRadius() {
			r.canvas.ClippingEnd()
		}
	}

	r.addNamedDest(f)

	r.debugBlockLayout(f, "blue", false)
}

// renderTableRow is Renderer\TableRow::render and TableRowGroup::render.
func (r *Renderer) renderTableRow(f int32) {
	r.setOpacity(f)

	box := r.frame(f).GetBorderBox()

	// FIXME: Render background with the row background color
	r.renderOutline(f, box, "bevel")

	r.addNamedDest(f)
	r.addHyperlink(f, box)
}

// renderTableCell is Renderer\TableCell::render.
func (r *Renderer) renderTableCell(f int32) {
	st := r.styleOf(f)

	if trimPHP(r.nodeValue(f)) == "" && str(st, "empty_cells") == "hide" {
		return
	}

	r.setOpacity(f)

	box := r.frame(f).GetBorderBox()

	table := r.layout.FindParentTable(f)
	if table < 0 {
		panic("Parent table not found for table cell")
	}

	if str(r.styleOf(table), "border_collapse") != "collapse" {
		r.renderBackground(f, box)
		r.renderBorder(f, box, "bevel")
		r.renderOutline(f, box, "bevel")
	} else {
		// The collapsed case is slightly complicated...
		cm := r.layout.Cellmap(table)
		if _, _, ok := cm.SpannedCells(f); !ok {
			return
		}

		// Draw our background, border and content
		r.renderBackground(f, r.frame(f).GetPaddingBox())
		r.renderCollapsedBorder(f, table)
		r.renderOutline(f, box, "bevel")
	}

	r.addNamedDest(f)
	r.addHyperlink(f, box)
	r.debugBlockLayout(f, "red", false)
}

// renderCollapsedBorder is Renderer\TableCell::_render_collapsed_border.
func (r *Renderer) renderCollapsedBorder(f, table int32) {
	cm := r.layout.Cellmap(table)
	columns, rows, _ := cm.SpannedCells(f)
	numRows := cm.NumRows()
	numCols := cm.NumCols()

	tableX, _ := r.frame(table).GetPosition(0)
	tableY, _ := r.frame(table).GetPosition(1)

	// Determine the top row spanned by this cell
	i, _ := cm.FirstSpannedRow(f)
	topRowY, _ := cm.Row(i)

	// Determine if this cell borders on the bottom of the table.  If so,
	// then we draw its bottom border.  Otherwise the next row down will
	// draw its top border instead.
	drawBottom := containsInt(rows, numRows-1)
	var bottomRowY, bottomRowH float64
	if drawBottom {
		bottomRowY, bottomRowH = cm.Row(numRows - 1)
	}

	widthsOf := func(bp [4]borderSpec) [4]float64 {
		return [4]float64{bp[0].width, bp[1].width, bp[2].width, bp[3].width}
	}

	// Draw the horizontal borders
	for _, j := range columns {
		bp := cellBorders(cm.BorderProperties(i, j))
		colX, colW := cm.Column(j)

		x := tableX + colX - bp[3].width/2
		y := tableY + topRowY - bp[0].width/2
		w := colW + (bp[3].width+bp[1].width)/2

		if bp[0].width > 0 {
			r.borderStyle(bp[0].style, x, y, w, bp[0].color, widthsOf(bp), "top", "square", 0, 0)
		}

		if drawBottom {
			bp = cellBorders(cm.BorderProperties(numRows-1, j))
			if bp[2].width <= 0 {
				continue
			}

			y = tableY + bottomRowY + bottomRowH + bp[2].width/2
			r.borderStyle(bp[2].style, x, y, w, bp[2].color, widthsOf(bp), "bottom", "square", 0, 0)
		}
	}

	j, _ := cm.FirstSpannedColumn(f)

	leftColX, _ := cm.Column(j)

	drawRight := containsInt(columns, numCols-1)
	var rightColX, rightColW float64
	if drawRight {
		rightColX, rightColW = cm.Column(numCols - 1)
	}

	// Draw the vertical borders
	for _, i := range rows {
		bp := cellBorders(cm.BorderProperties(i, j))
		rowY, rowH := cm.Row(i)

		x := tableX + leftColX - bp[3].width/2
		y := tableY + rowY - bp[0].width/2
		h := rowH + (bp[0].width+bp[2].width)/2

		if bp[3].width > 0 {
			r.borderStyle(bp[3].style, x, y, h, bp[3].color, widthsOf(bp), "left", "square", 0, 0)
		}

		if drawRight {
			bp = cellBorders(cm.BorderProperties(i, numCols-1))
			if bp[1].width <= 0 {
				continue
			}

			x = tableX + rightColX + rightColW + bp[1].width/2
			r.borderStyle(bp[1].style, x, y, h, bp[1].color, widthsOf(bp), "right", "square", 0, 0)
		}
	}
}

// borderSpec is a cellmap border (top, right, bottom, left order).
type borderSpec struct {
	width float64
	style string
	color any
}

func cellBorders(in [4]layout.CellBorder) [4]borderSpec {
	var out [4]borderSpec
	for i, b := range in {
		out[i] = borderSpec{width: b.Width, style: b.Style, color: b.Color}
	}
	return out
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// renderListBullet is Renderer\ListBullet::render.
func (r *Renderer) renderListBullet(f int32) {
	li := r.frame(f).Parent
	st := r.styleOf(f)

	r.setOpacity(f)

	// Don't render bullets twice if the list item was split
	if r.frame(li).IsSplitOff {
		return
	}

	fontFamily := str(st, "font_family")
	fontSize := num(get(st, "font_size"))
	baseline := r.canvas.FontBaseline(fontFamily, fontSize)

	// Handle list-style-image
	// If list style image is requested but missing, fall back to predefined types
	if r.frame(f).Decorator == frame.DecoratorListBulletImage && r.frame(f).ImageURL != r.opts.BrokenImage {
		x, _ := r.frame(f).GetPosition(0)
		y, _ := r.frame(f).GetPosition(1)
		w := r.frame(f).ImageWidth
		h := r.frame(f).ImageHeight

		y += baseline - h

		r.canvas.Image(r.frame(f).ImageURL, x, y, w, h)
		return
	}

	bulletStyle := str(st, "list_style_type")

	switch bulletStyle {
	case "disc", "circle":
		x, _ := r.frame(f).GetPosition(0)
		y, _ := r.frame(f).GetPosition(1)
		offset := fontSize * frame.BulletOffset
		rr := (fontSize * frame.BulletSize) / 2
		x += rr
		y += baseline - rr - offset
		o := fontSize * frame.BulletThickness
		r.canvas.Circle(x, y, rr, canvasColor(get(st, "color")), &o, nil, bulletStyle != "circle")

	case "square":
		x, _ := r.frame(f).GetPosition(0)
		y, _ := r.frame(f).GetPosition(1)
		offset := fontSize * frame.BulletOffset
		w := fontSize * frame.BulletSize
		y += baseline - w - offset
		r.canvas.FilledRectangle(x, y, w, w, canvasColor(get(st, "color")))

	case "none":

	default:
		pad := 0
		if bulletStyle == "decimal-leading-zero" {
			list := r.frame(li).Parent
			count, _ := r.attrOfNode(r.frame(list).Node, "dompdf-children-count")
			pad = len(count)
		}

		counter, ok := r.attr(f, "dompdf-counter")
		if !ok {
			return
		}

		index := frame.PHPIntval(counter)
		text := makeCounter(index, bulletStyle, pad)

		wordSpacing := num(get(st, "word_spacing"))
		letterSpacing := num(get(st, "letter_spacing"))
		textWidth := r.metrics.TextWidth(text, fontFamily, fontSize, wordSpacing, letterSpacing)

		x, _ := r.frame(f).GetPosition(0)
		y, _ := r.frame(f).GetPosition(1)

		// Correct for static frame width applied by positioner
		x += r.bulletWidth(f) - textWidth

		r.canvas.Text(x, y, text, fontFamily, fontSize, canvasColor(get(st, "color")), wordSpacing, letterSpacing, 0)
	}
}

func (r *Renderer) attrOfNode(node int32, name string) (string, bool) {
	for _, a := range r.tree.Doc.Nodes[node].Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// bulletWidth is FrameDecorator\ListBullet::get_width (ListBulletImage keeps
// its resampled width).
func (r *Renderer) bulletWidth(f int32) float64 {
	if r.frame(f).Decorator == frame.DecoratorListBulletImage {
		return r.frame(f).ImageWidth
	}
	st := r.styleOf(f)
	if str(st, "list_style_type") == "none" {
		return 0
	}
	return num(get(st, "font_size")) * frame.BulletSize
}

// makeCounter is Renderer\ListBullet::make_counter.
func makeCounter(n int, typ string, pad int) string {
	var text string

	switch typ {
	case "upper-alpha", "upper-latin":
		text = strings.ToUpper(frame.Dec2Base26(n))
	case "lower-alpha", "lower-latin":
		text = frame.Dec2Base26(n)
	case "upper-roman":
		text = strings.ToUpper(frame.Dec2Roman(n))
	case "lower-roman":
		text = frame.Dec2Roman(n)
	case "lower-greek":
		text = string(rune(n + 944))
	default: // decimal, decimal-leading-zero
		text = strconv.Itoa(n)
		if pad > 0 {
			for len(text) < pad {
				text = "0" + text
			}
		}
	}

	return text + "."
}
