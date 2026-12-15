// This file ports LineBox.php: the line boxes block layout fills, with the
// float offset machinery (WIP code of dompdf, kept verbatim).

package layout

import (
	"github.com/onpaysb/dompdf-go/frame"
)

// maxFloatReflows is LineBox::$max_float_reflows.
const maxFloatReflows = 10000

// LineBox is one line box of a block container (Dompdf\LineBox).
type LineBox struct {
	// _block_frame: the Block frame this line belongs to.
	blockFrame int32

	// _frames and list_markers: the frames placed on this line.
	frames      []int32
	listMarkers []int32

	// The public fields of LineBox.php.
	wc           int
	y            float64
	w            float64
	h            float64
	left         float64
	right        float64
	tallestFrame int32
	br           bool
	inline       bool

	// floating_blocks: the float ids this line is shifted by.
	floatingBlocks map[int32]bool
}

// newLineBox is LineBox::__construct.
func (c *Context) newLineBox(block int32, y float64) *LineBox {
	l := &LineBox{
		blockFrame:     block,
		y:              y,
		tallestFrame:   -1,
		floatingBlocks: map[int32]bool{},
	}
	l.getFloatOffsets(c)
	return l
}

// getFloatsInside is LineBox::get_floats_inside. The keys match the root's
// floating frame keys where the raw list is returned, and are positional
// where the (odd) ancestor list of the float-wrapped case is returned.
func (l *LineBox) getFloatsInside(c *Context) (keys []int, frames []int32) {
	fk, floatingFrames := c.floatingFrameList()
	if len(floatingFrames) == 0 {
		return fk, floatingFrames
	}

	// Find nearest floating element
	p := l.blockFrame
	for strProp(c.styleOf(p), "float") == "none" {
		parent := c.parentOf(p)
		if parent < 0 {
			break
		}
		p = parent
	}

	if p == c.Tree.Root {
		return fk, floatingFrames
	}

	parent := p

	childs := []int32{}
	for _, floating := range floatingFrames {
		p := c.parentOf(floating)
		for {
			p = c.parentOf(p)
			if p < 0 || p == parent {
				break
			}
		}
		if p >= 0 {
			childs = append(childs, p)
		}
	}
	return nil, childs
}

// getFloatOffsets is LineBox::get_float_offsets (the smelly hack included).
func (l *LineBox) getFloatOffsets(c *Context) {
	block := l.blockFrame
	if c.frame(block).Reflower == frame.ReflowerNone {
		return
	}

	var cbW float64

	root := c.frame(block).Root
	if root < 0 {
		return
	}

	style := c.styleOf(block)
	keys, floatingFrames := l.getFloatsInside(c)
	insideLeftFloatingWidth := 0.0
	insideRightFloatingWidth := 0.0
	outsideLeftFloatingWidth := 0.0
	outsideRightFloatingWidth := 0.0

	for idx, floatingFrame := range floatingFrames {
		key := idx
		if keys != nil {
			key = keys[idx]
		}
		floatingFrameParent := c.parentOf(floatingFrame)
		id := c.frame(floatingFrame).ID

		if l.floatingBlocks[id] {
			continue
		}

		float := strProp(c.styleOf(floatingFrame), "float")
		floatingWidth := c.marginWidth(floatingFrame)

		if cbW == 0 {
			cbW, _ = c.frame(floatingFrame).GetContainingBlock(2)
		}

		lineW := l.getWidth()

		if !c.frame(floatingFrame).FloatNextLine && (cbW <= lineW+floatingWidth) && (cbW > lineW) {
			c.frame(floatingFrame).FloatNextLine = true
			continue
		}

		// If the child is still shifted by the floating element
		budgetOK := c.floatOffsetBudget > 0
		c.floatOffsetBudget--
		y, _ := c.frame(floatingFrame).GetPosition(1)
		bx, _ := c.frame(block).GetPosition(0)
		if budgetOK &&
			y+c.marginHeight(floatingFrame) >= l.y &&
			bx+c.marginWidth(block) >= mustPos(c, floatingFrame, 0) {
			if float == "left" {
				if floatingFrameParent == l.blockFrame {
					insideLeftFloatingWidth += floatingWidth
				} else {
					outsideLeftFloatingWidth += floatingWidth
				}
			} else if float == "right" {
				if floatingFrameParent == l.blockFrame {
					insideRightFloatingWidth += floatingWidth
				} else {
					outsideRightFloatingWidth += floatingWidth
				}
			}

			l.floatingBlocks[id] = true
		} else {
			// the floating element won't shift anymore
			c.removeFloatingFrame(key)
		}
	}

	l.left += insideLeftFloatingWidth
	if outsideLeftFloatingWidth > 0 && outsideLeftFloatingWidth > (phpFloat(style.LengthInPt(stGet(style, "margin_left"), nil))+phpFloat(style.LengthInPt(stGet(style, "padding_left"), nil))) {
		l.left += outsideLeftFloatingWidth - phpFloat(style.LengthInPt(stGet(style, "margin_left"), nil)) - phpFloat(style.LengthInPt(stGet(style, "padding_left"), nil))
	}
	l.right += insideRightFloatingWidth
	if outsideRightFloatingWidth > 0 && outsideRightFloatingWidth > (phpFloat(style.LengthInPt(stGet(style, "margin_left"), nil))+phpFloat(style.LengthInPt(stGet(style, "padding_right"), nil))) {
		l.right += outsideRightFloatingWidth - phpFloat(style.LengthInPt(stGet(style, "margin_right"), nil)) - phpFloat(style.LengthInPt(stGet(style, "padding_right"), nil))
	}
}

// mustPos returns the frame position, unset slots as 0 (PHP's null in
// arithmetic).
func mustPos(c *Context, f int32, i int) float64 {
	v, _ := c.frame(f).GetPosition(i)
	return v
}

// getWidth is LineBox::get_width.
func (l *LineBox) getWidth() float64 { return l.left + l.w + l.right }

// getBlockFrame is LineBox::get_block_frame.
func (l *LineBox) getBlockFrame() int32 { return l.blockFrame }

// getFrames is LineBox::get_frames.
func (l *LineBox) getFrames() []int32 { return l.frames }

// isEmpty is LineBox::is_empty.
func (l *LineBox) isEmpty() bool { return len(l.frames) == 0 }

// addFrame is LineBox::add_frame.
func (l *LineBox) addFrame(c *Context, f int32) {
	l.frames = append(l.frames, f)
	if c.frame(f).Positioner == frame.PositionerInline {
		l.inline = true
	}
}

// removeFrames is LineBox::remove_frames.
func (l *LineBox) removeFrames(c *Context, index int) {
	lastIndex := len(l.frames) - 1
	if index < 0 || index > lastIndex {
		return
	}

	for i := lastIndex; i >= index; i-- {
		f := l.frames[i]
		l.frames = append(l.frames[:i], l.frames[i+1:]...)
		l.w -= c.marginWidth(f)
	}

	// Recalculate the height of the line
	h := 0.0
	l.inline = false
	for _, f := range l.frames {
		mh := c.marginHeight(f)
		if mh > h {
			h = mh
		}
		if c.frame(f).Positioner == frame.PositionerInline {
			l.inline = true
		}
	}
	l.h = h
}

// getListMarkers is LineBox::get_list_markers.
func (l *LineBox) getListMarkers() []int32 { return l.listMarkers }

// addListMarker is LineBox::add_list_marker.
func (l *LineBox) addListMarker(marker int32) {
	l.listMarkers = append(l.listMarkers, marker)
}

// framesToAlign is LineBox::frames_to_align: the list markers and the
// inline-positioned frames.
func (l *LineBox) framesToAlign(c *Context) []int32 {
	out := append([]int32(nil), l.listMarkers...)
	for _, f := range l.frames {
		if c.frame(f).Positioner == frame.PositionerInline {
			out = append(out, f)
		}
	}
	return out
}

// trimTrailingWs is LineBox::trim_trailing_ws.
func (l *LineBox) trimTrailingWs(c *Context) {
	lastIndex := len(l.frames) - 1
	if lastIndex < 0 {
		return
	}
	lastFrame := l.frames[lastIndex]
	if c.frame(lastFrame).Reflower == frame.ReflowerText && !c.frame(lastFrame).IsPre() {
		c.textTrimTrailingWs(lastFrame)
		l.recalculateWidth(c)
	}
}

// recalculateWidth is LineBox::recalculate_width.
func (l *LineBox) recalculateWidth(c *Context) float64 {
	width := 0.0
	for _, f := range l.frames {
		width += c.marginWidth(f)
	}
	l.w = width
	return width
}
