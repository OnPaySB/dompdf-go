// This file ports FrameReflower/Block.php (block formatting: widths, auto
// margins, min/max width and height, margin collapsing, text alignment and
// vertical alignment) and FrameDecorator/Block.php (the line box operations).

package layout

import (
	"errors"
	"github.com/onpaysb/dompdf-go/frame"
	"math"
)

// minJustifyWidth is Block::MIN_JUSTIFY_WIDTH.
const minJustifyWidth = 0.80

// lineBox returns the current line box of a block frame (the decorator state).
func (c *Context) lineBox(f int32) *LineBox {
	st := c.blockState(f)
	return st.lineBoxes[st.cl]
}

// lineBoxes is FrameDecorator\Block::get_line_boxes.
func (c *Context) lineBoxes(f int32) []*LineBox {
	return c.blockState(f).lineBoxes
}

// currentLineNumber is FrameDecorator\Block::get_current_line_number.
func (c *Context) currentLineNumber(f int32) int {
	return c.blockState(f).cl
}

// setCurrentLineNumber is FrameDecorator\Block::set_current_line_number.
func (c *Context) setCurrentLineNumber(f int32, n int) int {
	st := c.blockState(f)
	cl := n
	if cl > len(st.lineBoxes) {
		cl = len(st.lineBoxes)
	}
	if cl < 0 {
		cl = 0
	}
	st.cl = cl
	return cl
}

// addLine is FrameDecorator\Block::add_line.
func (c *Context) addLine(f int32, br bool) {
	st := c.blockState(f)
	line := st.lineBoxes[st.cl]
	line.br = br
	y := line.y + line.h

	newLine := c.newLineBox(f, y)
	st.cl++
	if st.cl < len(st.lineBoxes) {
		st.lineBoxes[st.cl] = newLine
	} else {
		st.lineBoxes = append(st.lineBoxes, newLine)
	}
}

// addFrameToLine is FrameDecorator\Block::add_frame_to_line.
func (c *Context) addFrameToLine(block, f int32) *LineBox {
	st := c.blockState(block)
	currentLine := st.lineBoxes[st.cl]
	c.setContainingLine(f, currentLine)

	// Inline frames are currently treated as wrappers, and are not actually
	// added to the line
	if c.frame(f).Decorator == frame.DecoratorInline {
		return nil
	}

	currentLine.addFrame(c, f)

	c.increaseLineWidth(block, c.marginWidth(f))
	c.maximizeLineHeight(block, c.marginHeight(f), f)

	// Add any dangling list markers to the first line box if it is inline
	if st.cl == 0 && currentLine.inline && len(st.dangling) != 0 {
		for _, marker := range st.dangling {
			currentLine.addListMarker(marker)
			c.maximizeLineHeight(block, c.marginHeight(marker), marker)
		}
		st.dangling = nil
	}

	return currentLine
}

// removeFramesFromLine is FrameDecorator\Block::remove_frames_from_line.
func (c *Context) removeFramesFromLine(block, f int32) {
	// Inline frames are not added to line boxes themselves, only their
	// text frame children
	actualFrame := f
	for actualFrame >= 0 && c.frame(actualFrame).Decorator == frame.DecoratorInline {
		actualFrame = c.frame(actualFrame).FirstChild
	}
	if actualFrame < 0 {
		return
	}

	// Search backwards through the lines for the frame
	target := actualFrame
	st := c.blockState(block)
	i := st.cl
	j := -1
	found := false

	for i >= 0 && !found {
		line := st.lineBoxes[i]
		for idx, fr := range line.frames {
			if target == fr {
				j = idx
				found = true
				break
			}
		}
		i--
	}
	if !found {
		return
	}
	// i was decremented past the found line
	lineIdx := i + 1

	// Remove all lines that follow
	for k := st.cl; k > lineIdx; k-- {
		st.lineBoxes = append(st.lineBoxes[:k], st.lineBoxes[k+1:]...)
	}

	line := st.lineBoxes[lineIdx]
	// Remove the line, if it is empty
	if j > 0 {
		line.removeFrames(c, j)
	} else {
		st.lineBoxes = append(st.lineBoxes[:lineIdx], st.lineBoxes[lineIdx+1:]...)
	}

	// Reset array indices
	st.cl = len(st.lineBoxes) - 1
}

// increaseLineWidth is FrameDecorator\Block::increase_line_width.
func (c *Context) increaseLineWidth(f int32, w float64) {
	st := c.blockState(f)
	st.lineBoxes[st.cl].w += w
}

// maximizeLineHeight is FrameDecorator\Block::maximize_line_height.
func (c *Context) maximizeLineHeight(f int32, val float64, frame int32) {
	st := c.blockState(f)
	if val > st.lineBoxes[st.cl].h {
		st.lineBoxes[st.cl].tallestFrame = frame
		st.lineBoxes[st.cl].h = val
	}
}

// addDanglingMarker is FrameDecorator\Block::add_dangling_marker.
func (c *Context) addDanglingMarker(f int32, marker int32) {
	st := c.blockState(f)
	st.dangling = append(st.dangling, marker)
}

// inheritDanglingMarkers is FrameDecorator\Block::inherit_dangling_markers.
func (c *Context) inheritDanglingMarkers(f int32, block int32) {
	st := c.state(f)
	bs := c.state(block)
	if len(bs.dangling) != 0 {
		st.dangling = bs.dangling
		bs.dangling = nil
	}
}

// setContainingLine is Frame::set_containing_line.
func (c *Context) setContainingLine(f int32, line *LineBox) {
	for i, l := range c.lines {
		if l == line {
			c.frame(f).ContainingLine = int32(i)
			return
		}
	}
	c.lines = append(c.lines, line)
	c.frame(f).ContainingLine = int32(len(c.lines) - 1)
}

// calculateWidth is Block::_calculate_width. The width parameter is the
// resolved `width` property (float or "auto"); the result holds the resolved
// width, margins, left and right.
func (c *Context) calculateWidth(f int32, width any) (out [5]any) {
	style := c.styleOf(f)
	absolute := c.frame(f).IsAbsolute()

	cb, _ := c.containingBlock(f)
	w := cb[2]

	rm := style.LengthInPt(stGet(style, "margin_right"), &w)
	lm := style.LengthInPt(stGet(style, "margin_left"), &w)

	left := style.LengthInPt(stGet(style, "left"), &w)
	right := style.LengthInPt(stGet(style, "right"), &w)

	// Handle 'auto' values
	widthDim := any(0.0)
	if width != "auto" {
		widthDim = width
	}
	rmDim := any(0.0)
	if rm != "auto" {
		rmDim = rm
	}
	lmDim := any(0.0)
	if lm != "auto" {
		lmDim = lm
	}
	dims := []any{
		stGet(style, "border_left_width"),
		stGet(style, "border_right_width"),
		stGet(style, "padding_left"),
		stGet(style, "padding_right"),
		widthDim,
		rmDim,
		lmDim,
	}

	// absolutely positioned boxes take the 'left' and 'right' properties into account
	if absolute {
		leftDim := any(0.0)
		if left != "auto" {
			leftDim = left
		}
		rightDim := any(0.0)
		if right != "auto" {
			rightDim = right
		}
		dims = append(dims, leftDim, rightDim)
	}

	sum := phpFloat(style.LengthInPt(dims, &w))

	// Compare to the containing block
	diff := w - sum

	if absolute {
		// Absolutely positioned
		// http://www.w3.org/TR/CSS21/visudet.html#abs-non-replaced-width

		if width == "auto" || left == "auto" || right == "auto" {
			// "all of the three are 'auto'" logic + otherwise case
			if lm == "auto" {
				lm = 0.0
			}
			if rm == "auto" {
				rm = 0.0
			}

			blockParent := c.findBlockParent(f)
			parentContent := c.Tree.Frames[blockParent].GetContentBox()
			line := c.lineBox(blockParent)

			// TODO: This is the in-flow inline position. Use the in-flow
			// block position if the original display type is block-level
			inflowX := parentContent[0] - cb[0] + line.left + line.w

			if width == "auto" && left == "auto" && right == "auto" {
				// rule 3, per instruction preceding rule set
				// shrink-to-fit width
				left = inflowX
				min, max := c.minMaxChildWidth(f)
				width = math.Min(math.Max(min, diff-phpFloat(left)), max)
				right = diff - phpFloat(left) - phpFloat(width)
			} else if width == "auto" && left == "auto" {
				// rule 1
				// shrink-to-fit width
				min, max := c.minMaxChildWidth(f)
				width = math.Min(math.Max(min, diff), max)
				left = diff - phpFloat(width)
			} else if width == "auto" && right == "auto" {
				// rule 3
				// shrink-to-fit width
				min, max := c.minMaxChildWidth(f)
				width = math.Min(math.Max(min, diff), max)
				right = diff - phpFloat(width)
			} else if left == "auto" && right == "auto" {
				// rule 2
				left = inflowX
				right = diff - phpFloat(left)
			} else if left == "auto" {
				// rule 4
				left = diff
			} else if width == "auto" {
				// rule 5
				width = math.Max(diff, 0)
			} else {
				// $right === "auto"
				// rule 6
				right = diff
			}
		} else {
			// "none of the three are 'auto'" logic described in paragraph preceding the rules
			if diff >= 0 {
				if lm == "auto" && rm == "auto" {
					lm = diff / 2
					rm = diff / 2
				} else if lm == "auto" {
					lm = diff
				} else if rm == "auto" {
					rm = diff
				}
			} else {
				// over-constrained, solve for right
				right = phpFloat(right) + diff

				if lm == "auto" {
					lm = 0.0
				}
				if rm == "auto" {
					rm = 0.0
				}
			}
		}
	} else if strProp(style, "float") != "none" || strProp(style, "display") == "inline-block" {
		// Shrink-to-fit width for float and inline block
		// https://www.w3.org/TR/CSS21/visudet.html#float-width
		// https://www.w3.org/TR/CSS21/visudet.html#inlineblock-width

		if width == "auto" {
			min, max := c.minMaxChildWidth(f)
			width = math.Min(math.Max(min, diff), max)
		}
		if lm == "auto" {
			lm = 0.0
		}
		if rm == "auto" {
			rm = 0.0
		}
	} else {
		// Block-level, normal flow
		// https://www.w3.org/TR/CSS21/visudet.html#blockwidth

		if diff >= 0 {
			// Find auto properties and get them to take up the slack
			if width == "auto" {
				width = diff

				if lm == "auto" {
					lm = 0.0
				}
				if rm == "auto" {
					rm = 0.0
				}
			} else if lm == "auto" && rm == "auto" {
				lm = diff / 2
				rm = diff / 2
			} else if lm == "auto" {
				lm = diff
			} else if rm == "auto" {
				rm = diff
			}
		} else {
			// We are over constrained--set margin-right to the difference
			rm = phpFloat(rm) + diff

			if width == "auto" {
				width = 0.0
			}
			if lm == "auto" {
				lm = 0.0
			}
		}
	}

	out[0] = width
	out[1] = lm
	out[2] = rm
	out[3] = left
	out[4] = right
	return out
}

// calculateRestrictedWidth is Block::_calculate_restricted_width.
func (c *Context) calculateRestrictedWidth(f int32) (width, marginLeft, marginRight, left, right any) {
	style := c.styleOf(f)
	cb, ok := c.containingBlock(f)

	if !ok[2] {
		panic(errors.New("Box property calculation requires containing block width"))
	}
	_ = cb

	cbw := cb[2]
	w := stGet(style, "width")
	resolved := style.LengthInPt(w, &cbw)

	values := c.calculateWidth(f, resolved)
	marginLeft = values[1]
	marginRight = values[2]
	width = values[0]
	left = values[3]
	right = values[4]

	// Handle min/max width
	// https://www.w3.org/TR/CSS21/visudet.html#min-max-widths
	minWidth := c.resolveMinWidth(f, &cbw)
	maxWidth := c.resolveMaxWidth(f, &cbw)

	if phpFloat(width) > maxWidth {
		values = c.calculateWidth(f, maxWidth)
		marginLeft = values[1]
		marginRight = values[2]
		width = values[0]
		left = values[3]
		right = values[4]
	}

	if phpFloat(width) < minWidth {
		values = c.calculateWidth(f, minWidth)
		marginLeft = values[1]
		marginRight = values[2]
		width = values[0]
		left = values[3]
		right = values[4]
	}

	return width, marginLeft, marginRight, left, right
}

// calculateContentHeight is Block::_calculate_content_height.
func (c *Context) calculateContentHeight(f int32) float64 {
	height := 0.0
	lines := c.lineBoxes(f)
	if len(lines) > 0 {
		lastLine := lines[len(lines)-1]
		contentBox := c.Tree.Frames[f].GetContentBox()
		height = lastLine.y + lastLine.h - contentBox[1]
	}
	return height
}

// blockReflow is FrameReflower\Block::reflow.
func (c *Context) blockReflow(f int32, block BlockFrame) {
	// Check if a page break is forced
	_ = c.frame(f).Root
	c.checkForcedPageBreak(f)

	// Bail if the page is full
	if c.isFull() {
		return
	}

	c.determineAbsoluteContainingBlock(f)

	// Counters and generated content
	c.setContent(f)

	// Inherit any dangling list markers
	if block >= 0 && c.frame(f).IsInFlow() {
		c.inheritDanglingMarkers(f, block)
	}

	// Collapse margins if required
	c.collapseMargins(f)

	style := c.styleOf(f)
	cb, _ := c.containingBlock(f)

	// Determine the constraints imposed by this frame: calculate the width
	// of the content area:
	width, marginLeft, marginRight, left, right := c.calculateRestrictedWidth(f)

	// Store the calculated properties
	setAny(style, "width", width)
	setAny(style, "margin_left", marginLeft)
	setAny(style, "margin_right", marginRight)
	setAny(style, "left", left)
	setAny(style, "right", right)

	marginTop := style.LengthInPt(stGet(style, "margin_top"), &cb[2])
	marginBottom := style.LengthInPt(stGet(style, "margin_bottom"), &cb[2])

	autoTop := stGet(style, "top") == "auto"
	autoMarginTop := marginTop == "auto"

	// Update the position
	c.position(f)
	x, _ := c.frame(f).GetPosition(0)
	y, _ := c.frame(f).GetPosition(1)

	// Adjust the first line based on the text-indent property
	indent := phpFloat(style.LengthInPt(stGet(style, "text_indent"), &cb[2]))
	c.increaseLineWidth(f, indent)

	// Determine the content edge
	topDim := any(0.0)
	if marginTop != "auto" {
		topDim = marginTop
	}
	top := phpFloat(style.LengthInPt([]any{
		topDim,
		stGet(style, "border_top_width"),
		stGet(style, "padding_top"),
	}, &cb[2]))
	bottomDim := any(0.0)
	if marginBottom != "auto" {
		bottomDim = marginBottom
	}
	bottom := phpFloat(style.LengthInPt([]any{
		bottomDim,
		stGet(style, "border_bottom_width"),
		stGet(style, "padding_bottom"),
	}, &cb[2]))

	cbX := x + phpFloat(marginLeft) + phpFloat(style.LengthInPt([]any{
		stGet(style, "border_left_width"),
		stGet(style, "padding_left"),
	}, &cb[2]))

	cbY := y + top

	height := style.LengthInPt(stGet(style, "height"), &cb[3])
	if height == "auto" {
		height = (cb[3] + cb[1]) - bottom - cbY
	}

	// Set the y position of the first line in this block
	lineBox := c.lineBox(f)
	lineBox.y = cbY
	lineBox.getFloatOffsets(c)

	// Set the containing blocks and reflow each child
	iter := c.children(f)
	for iter.Valid() {
		child := iter.Current()
		xx, yy, ww, hh := cbX, cbY, phpFloat(width), phpFloat(height)
		c.frame(child).SetContainingBlock(&xx, &yy, &ww, &hh)
		c.processClear(f, child)
		c.reflow(child, f)

		// Check for a page break before the child
		c.checkPageBreak(child)

		// Don't add the child to the line if a page break has occurred
		// before it (possibly via a descendant), in which case it has been
		// reset, including its position
		if _, pxok := c.frame(child).GetPosition(0); c.isFull() && !pxok {
			break
		}

		c.processFloat(f, child, cbX, phpFloat(width))
		iter.Next()
	}

	// Stop reflow if a page break has occurred before the frame, in which
	// case it has been reset, including its position
	if _, ok := c.frame(f).GetPosition(0); c.isFull() && !ok {
		return
	}

	// Determine our height
	height2, marginTop2, marginBottom2, top2, bottom2 := c.calculateRestrictedHeight(f)

	setAny(style, "height", height2)
	setAny(style, "margin_top", marginTop2)
	setAny(style, "margin_bottom", marginBottom2)
	setAny(style, "top", top2)
	setAny(style, "bottom", bottom2)

	if c.frame(f).IsAbsolute() {
		if autoTop {
			c.move(f, 0, phpFloat(top2), false)
		}
		if autoMarginTop {
			c.move(f, 0, phpFloat(marginTop2), true)
		}
	}

	c.textAlign(f)
	c.verticalAlign(f)

	// Handle relative positioning
	relIter := c.children(f)
	for relIter.Valid() {
		c.positionRelative(relIter.Current())
		relIter.Next()
	}

	if block >= 0 && c.frame(f).IsInFlow() {
		c.addFrameToLine(block, f)

		if c.frame(f).IsBlockLevel() {
			c.addLine(block, false)
		}
	}
}

// textAlign is Block::_text_align.
func (c *Context) textAlign(f int32) {
	style := c.styleOf(f)
	cb, _ := c.containingBlock(f)
	w := cb[2]
	width := phpFloat(style.LengthInPt(stGet(style, "width"), &w))
	textIndent := phpFloat(style.LengthInPt(stGet(style, "text_indent"), &w))

	switch strProp(style, "text_align") {
	case "right":
		for i, line := range c.lineBoxes(f) {
			if !line.inline {
				continue
			}
			line.trimTrailingWs(c)

			indent := 0.0
			if i == 0 {
				indent = textIndent
			}
			dx := width - line.w - line.right - indent

			for _, fr := range line.framesToAlign(c) {
				c.move(fr, dx, 0, false)
			}
		}

	case "justify":
		// We justify all lines except the last one, unless the frame
		// has been split, in which case the actual last line is part of
		// the split-off frame
		lines := c.lineBoxes(f)
		lastLineIndex := len(lines) - 1
		if c.frame(f).IsSplit {
			lastLineIndex = -1 // PHP null
		}

		for i, line := range lines {
			if !line.inline {
				continue
			}
			line.trimTrailingWs(c)

			if line.left != 0 {
				for _, fr := range line.framesToAlign(c) {
					c.move(fr, line.left, 0, false)
				}
			}

			if line.br || i == lastLineIndex {
				continue
			}

			frames := line.getFrames()
			otherFrameCount := 0
			for _, fr := range frames {
				if c.frame(fr).Decorator != frame.DecoratorText {
					otherFrameCount++
				}
			}

			wordCount := line.wc + otherFrameCount

			// Set the spacing for each child
			var spacing float64
			if wordCount > 1 {
				indent := 0.0
				if i == 0 {
					indent = textIndent
				}
				spacing = (width - line.getWidth() - indent) / float64(wordCount-1)
			} else {
				spacing = 0
			}

			dx := 0.0
			for _, fr := range frames {
				if c.frame(fr).Decorator == frame.DecoratorText {
					text := c.getText(fr)
					spaces := mbSubstrCount(text, " ")

					c.move(fr, dx, 0, false)
					c.textSetSpacing(fr, spacing)

					dx += float64(spaces) * spacing
				} else {
					c.move(fr, dx, 0, false)
				}
			}

			// The line (should) now occupy the entire width
			line.w = width
		}

	case "center", "centre":
		for i, line := range c.lineBoxes(f) {
			if !line.inline {
				continue
			}
			line.trimTrailingWs(c)

			indent := 0.0
			if i == 0 {
				indent = textIndent
			}
			dx := (width + line.left - line.w - line.right - indent) / 2

			for _, fr := range line.framesToAlign(c) {
				c.move(fr, dx, 0, false)
			}
		}

	default: // includes "left"
		for _, line := range c.lineBoxes(f) {
			if !line.inline {
				continue
			}
			line.trimTrailingWs(c)

			if line.left != 0 {
				for _, fr := range line.framesToAlign(c) {
					c.move(fr, line.left, 0, false)
				}
			}
		}
	}
}

// verticalAlign is Block::vertical_align.
func (c *Context) verticalAlign(f int32) {
	for _, line := range c.lineBoxes(f) {
		height := line.h

		// Move all markers to the top of the line box
		for _, marker := range line.getListMarkers() {
			if x, xok := c.frame(marker).GetPosition(0); xok {
				y := line.y
				c.frame(marker).SetPosition(&x, &y)
			} else {
				y := line.y
				c.frame(marker).SetPosition(nil, &y)
			}
		}

		for _, fr := range line.framesToAlign(c) {
			style := c.styleOf(fr)
			isInlineBlock := strProp(style, "display") != "inline" &&
				strProp(style, "display") != "-dompdf-list-bullet"

			font := strProp(style, "font_family")
			size := phpFloat(stGet(style, "font_size"))
			baseline := c.Metrics.FontBaseline(font, size)
			yOffset := 0.0

			//FIXME: The 0.8 ratio applied to the height is arbitrary (used to accommodate descenders?)
			if isInlineBlock {
				// Workaround: Skip vertical alignment if the frame is the
				// only one one the line, excluding empty text frames, which
				// may be the result of trailing white space
				// FIXME: This special case should be removed once vertical
				// alignment is properly fixed
				skip := true

				for _, other := range line.getFrames() {
					if other != fr &&
						!(c.frame(other).IsTextNode() && c.Tree.Doc.Nodes[c.frame(other).Node].Data == "") {
						skip = false
						break
					}
				}

				if skip {
					continue
				}

				marginHeight := c.marginHeight(fr)
				imageHeightDiff := height*0.8 - marginHeight

				align := strProp(c.styleOf(fr), "vertical_align")
				if containsStr(verticalAlignKeywords, align) {
					switch align {
					case "middle":
						yOffset = imageHeightDiff / 2

					case "sub":
						yOffset = 0.3*height + imageHeightDiff

					case "super":
						yOffset = -0.2*height + imageHeightDiff

					case "text-top": // FIXME: this should be the height of the frame minus the height of the text
						yOffset = height - phpFloat(stGet(style, "line_height"))

					case "top":
						// no offset

					case "text-bottom": // FIXME: align bottom of image with the descender?
						fallthrough
					case "bottom":
						yOffset = 0.3*height + imageHeightDiff

					case "baseline":
						fallthrough
					default:
						yOffset = imageHeightDiff
					}
				} else {
					yOffset = baseline - phpFloat(style.LengthInPt(stGet(style, "vertical_align"), &size)) - marginHeight
				}
			} else {
				parent := c.parentOf(fr)
				var align string
				if c.frame(parent).Decorator == frame.DecoratorTableCell {
					align = "baseline"
				} else {
					align = strProp(c.styleOf(parent), "vertical_align")
				}
				if containsStr(verticalAlignKeywords, align) {
					switch align {
					case "middle":
						yOffset = (height*0.8 - baseline) / 2

					case "sub":
						yOffset = height*0.8 - baseline*0.5

					case "super":
						yOffset = height*0.8 - baseline*1.4

					case "text-top":
						fallthrough
					case "top": // Not strictly accurate, but good enough for now
						// no offset

					case "text-bottom":
						fallthrough
					case "bottom":
						yOffset = height*0.8 - baseline

					case "baseline":
						fallthrough
					default:
						yOffset = height*0.8 - baseline
					}
				} else {
					yOffset = height*0.8 - baseline - phpFloat(style.LengthInPt(align, &size))
				}
			}

			if yOffset != 0 {
				c.move(fr, 0, yOffset, false)
			}
		}
	}
}

// processClear is Block::process_clear.
func (c *Context) processClear(block int32, child int32) {
	childStyle := c.styleOf(child)
	_ = c.frame(child).Root

	// Handle "clear"
	if strProp(childStyle, "clear") != "none" {
		//TODO: this is a WIP for handling clear/float frames that are in between inline frames
		if c.frame(child).PrevSibling >= 0 {
			c.addLine(block, true)
		}
		if strProp(childStyle, "float") != "none" && c.frame(child).NextSibling >= 0 {
			c.setCurrentLineNumber(block, c.currentLineNumber(block)-1)
		}

		lowestY := c.getLowestFloatOffset(child)

		// If a float is still applying, we handle it
		if lowestY != 0 {
			if c.frame(child).IsInFlow() {
				lineBox := c.lineBox(block)
				lineBox.y = lowestY + c.marginHeight(child)
				lineBox.left = 0
				lineBox.right = 0
			}

			cy, _ := c.frame(child).GetPosition(1)
			c.move(child, 0, lowestY-cy, false)
		}
	}
}

// processFloat is Block::process_float.
func (c *Context) processFloat(block int32, child int32, cbX, cbW float64) {
	childStyle := c.styleOf(child)
	_ = c.frame(child).Root

	// Handle "float"
	if strProp(childStyle, "float") != "none" {
		c.addFloatingFrame(child)

		// Remove next frame's beginning whitespace
		next := c.frame(child).NextSibling
		if next >= 0 && c.frame(next).Decorator == frame.DecoratorText {
			c.setText(next, ltrimSpace(c.getText(next)))
		}

		lineBox := c.lineBox(block)
		oldX, _ := c.frame(child).GetPosition(0)
		oldY, _ := c.frame(child).GetPosition(1)

		floatX := cbX
		floatY := oldY
		floatW := c.marginWidth(child)

		if strProp(childStyle, "clear") == "none" {
			switch strProp(childStyle, "float") {
			case "left":
				floatX += lineBox.left
			case "right":
				floatX += cbW - lineBox.right - floatW
			}
		} else {
			if strProp(childStyle, "float") == "right" {
				floatX += cbW - floatW
			}
		}

		if cbW < floatX+floatW-oldX {
			// TODO handle when floating elements don't fit
		}

		lineBox.getFloatOffsets(c)

		if c.frame(child).FloatNextLine {
			floatY += lineBox.h
		}

		x, y := floatX, floatY
		c.frame(child).SetPosition(&x, &y)
		c.move(child, floatX-oldX, floatY-oldY, true)
	}
}

// blockMinMaxContentWidth is Block::get_min_max_content_width.
func (c *Context) blockMinMaxContentWidth(f int32) (float64, float64) {
	// TODO: While the containing block is not set yet on the frame, it can
	// already be determined in some cases due to fixed dimensions on the
	// ancestor forming the containing block. In such cases, percentage
	// values could be resolved here
	style := c.styleOf(f)
	width := stGet(style, "width")
	fixedWidth := width != "auto" && !isPercent(width)

	// If the frame has a specified width, then we don't need to check
	// its children
	var min, max float64
	if fixedWidth {
		zero := 0.0
		min = phpFloat(style.LengthInPt(width, &zero))
		max = min
	} else {
		min, max = c.minMaxChildWidth(f)
	}

	// Handle min/max width style properties
	minWidth := c.resolveMinWidth(f, nil)
	maxWidth := c.resolveMaxWidth(f, nil)
	min = clamp(min, minWidth, maxWidth)
	max = clamp(max, minWidth, maxWidth)

	return min, max
}
func (c *Context) calculateRestrictedHeight(f int32) (height, marginTop, marginBottom, top, bottom any) {
	style := c.styleOf(f)
	contentHeight := c.calculateContentHeight(f)
	cb, _ := c.containingBlock(f)

	hv := stGet(style, "height")
	height = style.LengthInPt(hv, &cb[3])
	marginTop = style.LengthInPt(stGet(style, "margin_top"), &cb[2])
	marginBottom = style.LengthInPt(stGet(style, "margin_bottom"), &cb[2])

	top = style.LengthInPt(stGet(style, "top"), &cb[3])
	bottom = style.LengthInPt(stGet(style, "bottom"), &cb[3])

	if c.frame(f).IsAbsolute() {
		// Absolutely positioned
		// http://www.w3.org/TR/CSS21/visudet.html#abs-non-replaced-height

		topDim := any(0.0)
		if top != "auto" {
			topDim = top
		}
		heightDim := any(0.0)
		if height != "auto" {
			heightDim = height
		}
		bottomDim := any(0.0)
		if bottom != "auto" {
			bottomDim = bottom
		}
		hDims := []any{topDim, heightDim, bottomDim}

		mtDim := stGet(style, "margin_top")
		if mtDim == "auto" {
			mtDim = 0.0
		}
		mbDim := stGet(style, "margin_bottom")
		if mbDim == "auto" {
			mbDim = 0.0
		}
		wDims := []any{
			mtDim,
			stGet(style, "padding_top"),
			stGet(style, "border_top_width"),
			stGet(style, "border_bottom_width"),
			stGet(style, "padding_bottom"),
			mbDim,
		}

		sum := phpFloat(style.LengthInPt(hDims, &cb[3])) +
			phpFloat(style.LengthInPt(wDims, &cb[2]))

		diff := cb[3] - sum

		if height == "auto" || top == "auto" || bottom == "auto" {
			// "all of the three are 'auto'" logic + otherwise case
			if marginTop == "auto" {
				marginTop = 0.0
			}
			if marginBottom == "auto" {
				marginBottom = 0.0
			}

			blockParent := c.findBlockParent(f)
			currentLine := c.lineBox(blockParent)

			// TODO: This is the in-flow inline position. Use the in-flow
			// block position if the original display type is block-level
			inflowY := currentLine.y - cb[1]

			if height == "auto" && top == "auto" && bottom == "auto" {
				// rule 3, per instruction preceding rule set
				top = inflowY
				height = contentHeight
				bottom = diff - phpFloat(top) - phpFloat(height)
			} else if height == "auto" && top == "auto" {
				// rule 1
				height = contentHeight
				top = diff - phpFloat(height)
			} else if height == "auto" && bottom == "auto" {
				// rule 3
				height = contentHeight
				bottom = diff - phpFloat(height)
			} else if top == "auto" && bottom == "auto" {
				// rule 2
				top = inflowY
				bottom = diff - phpFloat(top)
			} else if top == "auto" {
				// rule 4
				top = diff
			} else if height == "auto" {
				// rule 5
				height = math.Max(diff, 0)
			} else {
				// $bottom === "auto"
				// rule 6
				bottom = diff
			}
		} else {
			// "none of the three are 'auto'" logic described in paragraph preceding the rules
			if diff >= 0 {
				if marginTop == "auto" && marginBottom == "auto" {
					marginTop = diff / 2
					marginBottom = diff / 2
				} else if marginTop == "auto" {
					marginTop = diff
				} else if marginBottom == "auto" {
					marginBottom = diff
				}
			} else {
				// over-constrained, solve for bottom
				bottom = phpFloat(bottom) + diff

				if marginTop == "auto" {
					marginTop = 0.0
				}
				if marginBottom == "auto" {
					marginBottom = 0.0
				}
			}
		}
	} else {
		// https://www.w3.org/TR/CSS21/visudet.html#normal-block
		// https://www.w3.org/TR/CSS21/visudet.html#block-root-margin

		if height == "auto" {
			height = contentHeight
		}
		if marginTop == "auto" {
			marginTop = 0.0
		}
		if marginBottom == "auto" {
			marginBottom = 0.0
		}

		// Handle min/max height
		// https://www.w3.org/TR/CSS21/visudet.html#min-max-heights
		minHeight := c.resolveMinHeight(f, &cb[3])
		maxHeight := c.resolveMaxHeight(f, &cb[3])
		height = clamp(phpFloat(height), minHeight, maxHeight)
	}

	// TODO: Need to also take min/max height into account for absolute
	// positioning, using similar logic to the `_calculate_width`/
	// `calculate_restricted_width` split above. The non-absolute case
	// can simply clamp height within min/max, as margins and offsets are
	// not affected

	return height, marginTop, marginBottom, top, bottom
}
