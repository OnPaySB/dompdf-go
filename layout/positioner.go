// This file ports Positioner/*.php: the position assignment of reflowed
// frames (Block, Inline, ListBullet, TableCell, TableRow, Absolute, Fixed and
// NullPositioner) and AbstractPositioner::move.

package layout

import (
	"github.com/onpaysb/dompdf-go/frame"
)

// positionerBlock is Positioner\Block::position.
func positionerBlock(c *Context, f int32) {
	style := c.styleOf(f)
	cb, ok := c.containingBlock(f)
	p := c.findBlockParent(f)

	var y float64
	ySet := true
	if p >= 0 {
		float := strProp(style, "float")
		if float == "" || float == "none" {
			c.addLine(p, true)
		}
		y = c.lineBox(p).y
	} else {
		y = cb[1]
		ySet = ok[1]
	}

	x := cb[0]
	setPos(c.frame(f), x, ok[0], y, ySet)
}

// positionerInline is Positioner\Inline::position.
func positionerInline(c *Context, f int32) {
	// Find our nearest block level parent and access its lines property
	block := c.findBlockParent(f)
	cb, _ := c.containingBlock(f)

	if block < 0 {
		// FIXME: An inline frame without block parent should not be
		// possible, but this can occur currently when the body is styled
		// with `display: inline !important;` or `display: inline-block !important;`
		x, y := cb[0], cb[1]
		c.frame(f).SetPosition(&x, &y)
		return
	}

	line := c.lineBox(block)

	if !c.frame(f).IsTextNode() && c.frame(f).Decorator != frame.DecoratorInline {
		// Atomic inline boxes and replaced inline elements
		// (inline-block, inline-table, img etc.)
		width := c.marginWidth(f)
		availableWidth := cb[2] - line.left - line.w - line.right

		if lengthGreater(width, availableWidth) {
			c.addLine(block, false)
			line = c.lineBox(block)
		}
	}

	x := cb[0] + line.w
	y := line.y
	c.frame(f).SetPosition(&x, &y)
}

// positionerListBullet is Positioner\ListBullet::position.
func positionerListBullet(c *Context, f int32) {
	// List markers are positioned to the left of the border edge of their
	// parent element (FIXME: right for RTL)
	parent := c.parentOf(f)
	style := c.styleOf(parent)
	cbw, _ := c.frame(parent).GetContainingBlock(2)
	marginLeft := phpFloat(style.LengthInPt(stGet(style, "margin_left"), &cbw))
	px, _ := c.frame(parent).GetPosition(0)
	borderEdge := px + marginLeft

	// This includes the marker indentation
	x := borderEdge - c.marginWidth(f)

	// The marker is later vertically aligned with the corresponding line
	// box and its vertical position is fine-tuned in the renderer
	p := c.findBlockParent(f)
	y := c.lineBox(p).y

	c.frame(f).SetPosition(&x, &y)
}

// positionerTableCell is Positioner\TableCell::position (the cellmap is M11).
func positionerTableCell(c *Context, f int32) {
	// Ported in M11 (Cellmap::get_frame_position); tables cannot lay out
	// before then.
}

// positionerTableRow is Positioner\TableRow::position.
func positionerTableRow(c *Context, f int32) {
	cb, _ := c.containingBlock(f)
	p := c.frame(f).PrevSibling

	var y float64
	if p >= 0 {
		py, _ := c.frame(p).GetPosition(1)
		y = py + c.marginHeight(p)
	} else {
		y = cb[1]
	}
	x := cb[0]
	c.frame(f).SetPosition(&x, &y)
}

// positionerAbsolute is Positioner\Absolute::position.
func positionerAbsolute(c *Context, f int32) {
	if c.frame(f).Reflower == frame.ReflowerBlock {
		style := c.styleOf(f)
		cbx, cby, cbw, cbh := 0.0, 0.0, 0.0, 0.0
		cbx, _ = c.frame(f).GetContainingBlock(0)
		cby, _ = c.frame(f).GetContainingBlock(1)
		cbw, _ = c.frame(f).GetContainingBlock(2)
		cbh, _ = c.frame(f).GetContainingBlock(3)

		// If the `top` value is `auto`, the frame will be repositioned
		// after its height has been resolved
		left := phpFloat(style.LengthInPt(stGet(style, "left"), &cbw))
		top := phpFloat(style.LengthInPt(stGet(style, "top"), &cbh))

		x, y := cbx+left, cby+top
		c.frame(f).SetPosition(&x, &y)
	} else {
		// Legacy positioning logic for image and table frames
		// TODO: Resolve dimensions, margins, and offsets similar to the
		// block case in the reflowers and use the simplified logic above
		style := c.styleOf(f)
		blockParent := c.findBlockParent(f)
		currentLine := c.lineBox(blockParent)

		x, _ := c.frame(f).GetContainingBlock(0)
		y, _ := c.frame(f).GetContainingBlock(1)
		w, _ := c.frame(f).GetContainingBlock(2)
		h, _ := c.frame(f).GetContainingBlock(3)
		pcb := c.Tree.Frames[blockParent].GetContentBox()
		inflowX := pcb[0] + currentLine.left + currentLine.w
		inflowY := currentLine.y

		top := stGet(style, "top")
		right := stGet(style, "right")
		bottom := stGet(style, "bottom")
		left := stGet(style, "left")
		topV := style.LengthInPt(top, &h)
		rightV := style.LengthInPt(right, &w)
		bottomV := style.LengthInPt(bottom, &h)
		leftV := style.LengthInPt(left, &w)

		width := c.marginWidth(f)
		height := c.marginHeight(f)

		origWidth, _ := style.GetSpecified("width")
		origHeight, _ := style.GetSpecified("height")
		_ = origWidth
		_ = origHeight

		if leftV == "auto" {
			if rightV == "auto" {
				// A or E - Keep the frame at the same position
				x = inflowX
			} else {
				// C or G
				x += w - width - phpFloat(rightV)
			}
		} else {
			if rightV == "auto" {
				// B or F
				x += phpFloat(leftV)
			} else {
				// D or H - left + width win
				x += phpFloat(leftV)
			}
		}

		// The same vertically
		if topV == "auto" {
			if bottomV == "auto" {
				// A or E - Keep the frame at the same position
				y = inflowY
			} else {
				// C or G
				y += h - height - phpFloat(bottomV)
			}
		} else {
			if bottomV == "auto" {
				// B or F
				y += phpFloat(topV)
			} else {
				// D or H - top + height win
				y += phpFloat(topV)
			}
		}

		c.frame(f).SetPosition(&x, &y)
	}
}

// positionerFixed is Positioner\Fixed::position.
func positionerFixed(c *Context, f int32) {
	if c.frame(f).Reflower == frame.ReflowerBlock {
		positionerAbsolute(c, f)
		return
	}

	// Legacy positioning logic for image and table frames
	// TODO: Resolve dimensions, margins, and offsets similar to the
	// block case in the reflowers and use the simplified logic above
	style := c.styleOf(f)
	root := c.frame(f).Root
	initialCb, _ := c.containingBlock(root)
	initialCbStyle := c.styleOf(root)

	p := c.findBlockParent(f)
	if p >= 0 {
		c.addLine(p, false)
	}
	// Compute the margins of the @page style
	marginTop := phpFloat(initialCbStyle.LengthInPt(stGet(initialCbStyle, "margin_top"), &initialCb[3]))
	marginRight := phpFloat(initialCbStyle.LengthInPt(stGet(initialCbStyle, "margin_right"), &initialCb[2]))
	marginBottom := phpFloat(initialCbStyle.LengthInPt(stGet(initialCbStyle, "margin_bottom"), &initialCb[3]))
	marginLeft := phpFloat(initialCbStyle.LengthInPt(stGet(initialCbStyle, "margin_left"), &initialCb[2]))

	// The needed computed style of the element
	heightSpec, _ := style.GetSpecified("height")
	widthSpec, _ := style.GetSpecified("width")
	height := phpFloat(style.LengthInPt(heightSpec, &initialCb[3]))
	width := phpFloat(style.LengthInPt(widthSpec, &initialCb[2]))

	topSpec, _ := style.GetSpecified("top")
	rightSpec, _ := style.GetSpecified("right")
	bottomSpec, _ := style.GetSpecified("bottom")
	leftSpec, _ := style.GetSpecified("left")
	top := style.LengthInPt(topSpec, &initialCb[3])
	right := style.LengthInPt(rightSpec, &initialCb[2])
	bottom := style.LengthInPt(bottomSpec, &initialCb[3])
	left := style.LengthInPt(leftSpec, &initialCb[2])

	y := marginTop
	if topSpec != nil {
		y = phpFloat(top) + marginTop
		if top == "auto" {
			y = marginTop
			if bottomSpec != nil && bottom != "auto" {
				y = initialCb[3] - phpFloat(bottom) - marginBottom
				if c.frame(f).IsAutoHeight() {
					y -= height
				} else {
					y -= c.marginHeight(f)
				}
			}
		}
	}

	x := marginLeft
	if leftSpec != nil {
		x = phpFloat(left) + marginLeft
		if left == "auto" {
			x = marginLeft
			if rightSpec != nil && right != "auto" {
				x = initialCb[2] - phpFloat(right) - marginRight
				if c.frame(f).IsAutoWidth() {
					x -= width
				} else {
					x -= c.marginWidth(f)
				}
			}
		}
	}

	c.frame(f).SetPosition(&x, &y)

	for _, child := range c.childrenOf(f) {
		xx, yy := x, y
		c.frame(child).SetPosition(&xx, &yy)
	}
}
