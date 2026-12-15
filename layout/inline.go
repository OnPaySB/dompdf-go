// This file ports FrameReflower/Inline.php (inline reflow: empty inline
// frames, line breaks and the first/last child decoration).

package layout

import (
	"github.com/onpaysb/dompdf-go/frame"
)

// reflowEmpty is Inline::reflow_empty.
func (c *Context) reflowEmpty(f int32, block BlockFrame) {
	style := c.styleOf(f)

	// Resolve width, so the margin width can be checked
	setAny(style, "width", 0.0)

	cb, _ := c.containingBlock(f)
	line := c.lineBox(block)
	width := c.marginWidth(f)

	if width > (cb[2] - line.left - line.w - line.right) {
		c.addLine(block, false)

		// Find the appropriate inline ancestor to split
		child := f
		p := c.parentOf(child)
		for p >= 0 && c.frame(p).Decorator == frame.DecoratorInline && c.frame(child).PrevSibling < 0 {
			child = p
			p = c.parentOf(p)
		}

		if p >= 0 && c.frame(p).Decorator == frame.DecoratorInline {
			// Split parent and stop current reflow. Reflow continues
			// via child-reflow loop of split parent
			c.inlineSplit(p, child)
			return
		}
	}

	c.position(f)
	c.addFrameToLine(block, f)
}

// inlineReflow is FrameReflower\Inline::reflow.
func (c *Context) inlineReflow(f int32, block BlockFrame) {
	// Check if a page break is forced
	c.checkForcedPageBreak(f)

	if c.isFull() {
		return
	}

	// Counters and generated content
	c.setContent(f)

	style := c.styleOf(f)

	// Resolve auto margins
	// https://www.w3.org/TR/CSS21/visudet.html#inline-width
	// https://www.w3.org/TR/CSS21/visudet.html#inline-non-replaced
	if stGet(style, "margin_left") == "auto" {
		setAny(style, "margin_left", 0.0)
	}
	if stGet(style, "margin_right") == "auto" {
		setAny(style, "margin_right", 0.0)
	}
	if stGet(style, "margin_top") == "auto" {
		setAny(style, "margin_top", 0.0)
	}
	if stGet(style, "margin_bottom") == "auto" {
		setAny(style, "margin_bottom", 0.0)
	}

	// Handle line breaks
	if c.Tree.Doc.Nodes[c.frame(f).Node].Name == "br" {
		if block >= 0 {
			line := c.lineBox(block)
			c.setContainingLine(f, line)
			c.maximizeLineHeight(block, c.marginHeight(f), f)
			c.addLine(block, true)

			next := c.frame(f).NextSibling
			p := c.parentOf(f)

			if next >= 0 && p >= 0 && c.frame(p).Decorator == frame.DecoratorInline {
				c.inlineSplit(p, next)
			}
		}
		return
	}

	// Handle empty inline frames
	if c.frame(f).FirstChild < 0 {
		if block >= 0 {
			c.reflowEmpty(f, block)
		}
		return
	}

	// Add margin, padding & border width to the first and last children,
	// so they are accounted for during text layout
	if fr := c.frame(f).FirstChild; fr >= 0 && c.frame(fr).Decorator == frame.DecoratorText {
		fStyle := c.styleOf(fr)
		setVal(fStyle, "margin_left", stGet(style, "margin_left"))
		setVal(fStyle, "padding_left", stGet(style, "padding_left"))
		setVal(fStyle, "border_left_width", stGet(style, "border_left_width"))
	}

	if l := c.frame(f).LastChild; l >= 0 && c.frame(l).Decorator == frame.DecoratorText {
		lStyle := c.styleOf(l)
		setVal(lStyle, "margin_right", stGet(style, "margin_right"))
		setVal(lStyle, "padding_right", stGet(style, "padding_right"))
		setVal(lStyle, "border_right_width", stGet(style, "border_right_width"))
	}

	c.position(f)

	cb, _ := c.containingBlock(f)

	// Set the containing blocks and reflow each child.  The containing
	// block is not changed by line boxes.
	iter := c.children(f)
	for iter.Valid() {
		child := iter.Current()
		c.setContainingBlockAll(child, cb)
		c.reflow(child, block)

		// Stop reflow if the frame has been reset by a line or page break
		// due to child reflow
		if !c.frame(f).ContentSet {
			return
		}
		iter.Next()
	}

	// Assume the position of the first in-flow child, otherwise use the
	// fallback position that was set before child reflow
	child := c.frame(f).FirstChild
	for child >= 0 && !c.frame(child).IsInFlow() {
		child = c.frame(child).NextSibling
	}

	if child >= 0 {
		x, xok := c.frame(child).GetPosition(0)
		y, yok := c.frame(child).GetPosition(1)
		var px, py *float64
		if xok {
			px = &x
		}
		if yok {
			py = &y
		}
		c.frame(f).SetPosition(px, py)
	}

	// Handle relative positioning
	relIter := c.children(f)
	for relIter.Valid() {
		c.positionRelative(relIter.Current())
		relIter.Next()
	}

	if block >= 0 {
		c.addFrameToLine(block, f)
	}
}
