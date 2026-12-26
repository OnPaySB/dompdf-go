// This file ports AbstractFrameDecorator.php (the decorator state and
// operations the reflow needs: move, copy, deep_copy, split, reset and the
// counter methods) and the shared helpers of
// FrameReflower/AbstractFrameReflower.php (min_max_width caching, generated
// content resolution) on the frame arena of the frame package.

package layout

import (
	"math"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/font"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// Metrics is the measurement surface the reflowers need
// (FontMetrics::getTextWidth, getFontHeight, getFontBaseline, getType and
// mapTextToFonts).
type Metrics interface {
	frame.FontMetrics
	Type(typ string) string
	MapTextToFonts(text string, fontFamilies []string, subtype string, count int, returnSubstring bool) []font.Mapping
}

// Mapping is one mapTextToFonts run (font.Metrics' Mapping).
type Mapping = font.Mapping

// BlockFrame is the block container a frame is reflowed into
// (FrameDecorator\Block), as the `?Block $block` parameter of every reflow.
// -1 is PHP's null.
type BlockFrame = int32

// frameState is the per-frame reflower and decorator state dompdf keeps on the
// reflower and decorator objects (AbstractFrameReflower's caches and
// FrameDecorator\Block's line boxes).
type frameState struct {
	// AbstractFrameReflower's _min_max_cache and _min_max_child_cache.
	minMax        [2]float64
	minMaxOK      bool
	minMaxChild   [2]float64
	minMaxChildOK bool

	// FrameDecorator\Block: _line_boxes, _cl and dangling_markers.
	lineBoxes []*LineBox
	cl        int
	dangling  []int32
	blockInit bool
}

// Context is one document's reflow: the reflower dispatch of
// AbstractFrameDecorator::reflow over the frame arena, with the per-frame
// state dompdf keeps on the decorator and reflower objects.
type Context struct {
	// Tree is the decorated frame tree to reflow.
	Tree *frame.Tree
	// Metrics measures text and fonts.
	Metrics Metrics

	// OnRender is FrameReflower\Page's render step: called with each page's
	// root child frame after its reflow. Returning false stops the driver
	// there (the parity harness dumps at this point).
	OnRender func(pageFrame int32) bool

	// OnNewPage is the renderer's new_page (Page::next_page advances the canvas)
	OnNewPage func()

	// Warnings collects Helpers::record_warnings messages (the global
	// $_dompdf_warnings) when non-nil.
	Warnings *[]string

	// The per-frame state, indexed by frame index.
	states []frameState

	// All line boxes; Frame.ContainingLine holds the index into this slice.
	lines []*LineBox

	// FrameDecorator\Page state (on the root frame in dompdf).
	pageFull       bool
	inTable        int
	bottomPageEdge float64
	bottomPageSet  bool
	// floatingFrames is _floating_frames: keys are slice indexes (-1 is a
	// removed slot); addFloatingFrame compacts as array_unshift does.
	floatingFrames []int32

	// pageStyles is Stylesheet::get_page_styles as render() prepares them
	// (every @page key merged, non-base keys inherited from the base).
	pageStyles map[string]*style.Style

	// LineBox::$float_offset_anti_infinite_loop.
	floatOffsetBudget int

	// Table decorator and reflower state, and TableCell::$content_height
	tables            map[int32]*tableData
	cellContentHeight map[int32]float64
}

// New creates a reflow context for a decorated tree (LineBox's statics reset
// as LineBox::reset_float_reflow_limit does). The Block decorator constructors
// create the first line box of every block frame, before any reflow runs.
func New(t *frame.Tree, m Metrics) *Context {
	c := &Context{
		Tree:              t,
		Metrics:           m,
		floatOffsetBudget: maxFloatReflows,
		tables:            map[int32]*tableData{},
		cellContentHeight: map[int32]float64{},
	}
	for i := range t.Frames {
		if isBlockDecorator(t.Frames[i].Decorator) {
			c.blockState(int32(i))
		}
	}
	return c
}

// state returns the per-frame state of a frame.
func (c *Context) state(f int32) *frameState {
	for int(f) >= len(c.states) {
		c.states = append(c.states, frameState{})
	}
	return &c.states[f]
}

// frame returns a frame by index.
func (c *Context) frame(f int32) *frame.Frame { return &c.Tree.Frames[f] }

// styleOf returns the frame's style.
func (c *Context) styleOf(f int32) *style.Style { return c.Tree.Frames[f].Style }

// parentOf is Frame::get_parent (the decorator chain collapses to the frame).
func (c *Context) parentOf(f int32) int32 { return c.Tree.Frames[f].Parent }

// childrenOf snapshots the child indexes of a frame.
func (c *Context) childrenOf(f int32) []int32 {
	var out []int32
	for ch := c.Tree.Frames[f].FirstChild; ch >= 0; ch = c.Tree.Frames[ch].NextSibling {
		out = append(out, ch)
	}
	return out
}

// listIter is FrameListIterator: children in order, following the live links
// and continuing from the previous child when the current one is re-parented.
type listIter struct {
	c    *Context
	p    int32
	cur  int32
	prev int32
}

func (c *Context) children(f int32) *listIter {
	return &listIter{c: c, p: f, cur: c.Tree.Frames[f].FirstChild}
}

func (it *listIter) Valid() bool    { return it.cur >= 0 }
func (it *listIter) Current() int32 { return it.cur }

func (it *listIter) Next() {
	if it.cur < 0 {
		return
	}
	if it.c.Tree.Frames[it.cur].Parent == it.p {
		it.prev = it.cur
		it.cur = it.c.Tree.Frames[it.cur].NextSibling
	} else {
		// The current frame has been moved to another parent: continue from
		// the previous child
		if it.prev >= 0 {
			it.cur = it.c.Tree.Frames[it.prev].NextSibling
		} else {
			it.cur = it.c.Tree.Frames[it.p].FirstChild
		}
	}
}

// setPos sets a frame position, skipping unset (PHP null) coordinates as
// Frame::set_position's is_numeric checks do.
func setPos(f *frame.Frame, x float64, xok bool, y float64, yok bool) {
	var px, py *float64
	if xok {
		px = &x
	}
	if yok {
		py = &y
	}
	f.SetPosition(px, py)
}

// setContainingBlockAll is Frame::set_containing_block with a whole box array
// (`$child->set_containing_block($cb)`).
func (c *Context) setContainingBlockAll(f int32, cb [4]float64) {
	x, y, w, h := cb[0], cb[1], cb[2], cb[3]
	c.Tree.Frames[f].SetContainingBlock(&x, &y, &w, &h)
}

// containingBlock is Frame::get_containing_block() as an array; ok is false
// where PHP has null.
func (c *Context) containingBlock(f int32) (cb [4]float64, ok [4]bool) {
	for i := 0; i < 4; i++ {
		cb[i], ok[i] = c.Tree.Frames[f].GetContainingBlock(i)
	}
	return
}

// position is AbstractFrameDecorator::position: run the frame's positioner.
func (c *Context) position(f int32) {
	fr := c.frame(f)
	switch fr.Positioner {
	case frame.PositionerBlock:
		positionerBlock(c, f)
	case frame.PositionerInline:
		positionerInline(c, f)
	case frame.PositionerListBullet:
		positionerListBullet(c, f)
	case frame.PositionerTableCell:
		positionerTableCell(c, f)
	case frame.PositionerTableRow:
		positionerTableRow(c, f)
	case frame.PositionerAbsolute:
		positionerAbsolute(c, f)
	case frame.PositionerFixed:
		positionerFixed(c, f)
	case frame.PositionerNullPositioner, frame.PositionerNone:
		// NullPositioner::position does nothing
	}
}

// move is AbstractPositioner::move: shift the frame and its subtree.
func (c *Context) move(f int32, offsetX, offsetY float64, ignoreSelf bool) {
	fr := c.frame(f)
	if !ignoreSelf {
		x, _ := fr.GetPosition(0)
		y, _ := fr.GetPosition(1)
		xn, yn := x+offsetX, y+offsetY
		fr.SetPosition(&xn, &yn)
	}
	for _, ch := range c.childrenOf(f) {
		c.move(ch, offsetX, offsetY, false)
	}
}

// marginWidth is the decorator's get_margin_width: the ListBullet overrides or
// Frame::get_margin_width.
func (c *Context) marginWidth(f int32) float64 {
	switch c.frame(f).Decorator {
	case frame.DecoratorListBullet, frame.DecoratorListBulletImage:
		return c.Tree.BulletMarginWidth(f)
	}
	return c.Tree.Frames[f].GetMarginWidth()
}

// marginHeight is the decorator's get_margin_height: the Text and Inline
// line-height formula, the ListBullet overrides, or Frame::get_margin_height.
func (c *Context) marginHeight(f int32) float64 {
	switch c.frame(f).Decorator {
	case frame.DecoratorText, frame.DecoratorInline:
		// Text/Inline::get_margin_height
		st := c.styleOf(f)
		font := strProp(st, "font_family")
		size := phpFloat(stGet(st, "font_size"))
		fontHeight := c.Metrics.FontHeight(font, size)
		divisor := size
		if !(size > 0) {
			divisor = 1.0
		}
		lineHeight := phpFloat(stGet(st, "line_height"))
		return (lineHeight / divisor) * fontHeight
	case frame.DecoratorListBullet, frame.DecoratorListBulletImage:
		return c.Tree.BulletMarginHeight(f)
	}
	return c.Tree.Frames[f].GetMarginHeight()
}

// findBlockParent is AbstractFrameDecorator::find_block_parent (with the
// per-frame cache), -1 when there is none.
func (c *Context) findBlockParent(f int32) int32 {
	p := c.parentOf(f)
	for p >= 0 {
		if c.Tree.Frames[p].IsBlock() {
			return p
		}
		p = c.parentOf(p)
	}
	return -1
}

// findPositionedParent is AbstractFrameDecorator::find_positioned_parent: the
// nearest positioned ancestor, the root when there is none.
func (c *Context) findPositionedParent(f int32) int32 {
	p := c.parentOf(f)
	for p >= 0 {
		if c.Tree.Frames[p].IsPositioned() {
			return p
		}
		p = c.parentOf(p)
	}
	return c.Tree.Root
}

// setText is FrameDecorator\Text::set_text (the node's data).
func (c *Context) setText(f int32, text string) {
	c.Tree.Doc.Nodes[c.frame(f).Node].Data = text
}

// getText is FrameDecorator\Text::get_text.
func (c *Context) getText(f int32) string {
	return c.Tree.Doc.Nodes[c.frame(f).Node].Data
}

// reflow is AbstractFrameDecorator::reflow: dispatch on the reflower kind.
func (c *Context) reflow(f int32, block BlockFrame) {
	switch c.frame(f).Reflower {
	case frame.ReflowerBlock:
		c.blockReflow(f, block)
	case frame.ReflowerInline:
		c.inlineReflow(f, block)
	case frame.ReflowerText:
		c.textReflow(f, block)
	case frame.ReflowerImage:
		c.imageReflow(f, block)
	case frame.ReflowerListBullet:
		c.listBulletReflow(f, block)
	case frame.ReflowerPage:
		c.pageReflow(f, block)
	case frame.ReflowerTable:
		c.tableReflow(f, block)
	case frame.ReflowerTableRowGroup:
		c.rowGroupReflow(f)
	case frame.ReflowerTableRow:
		c.rowReflow(f)
	case frame.ReflowerTableCell:
		c.cellReflow(f, block)
	case frame.ReflowerNullFrameReflower, frame.ReflowerNone:
		// NullFrameReflower::reflow does nothing
	}
}

// getMinMaxWidth is AbstractFrameDecorator::get_min_max_width.
func (c *Context) getMinMaxWidth(f int32) (min, max float64) {
	switch c.frame(f).Reflower {
	case frame.ReflowerText:
		return c.textMinMaxWidth(f)
	case frame.ReflowerImage:
		return c.minMaxWidth(f, c.imageMinMaxContentWidth)
	case frame.ReflowerBlock:
		return c.minMaxWidth(f, c.blockMinMaxContentWidth)
	case frame.ReflowerTable:
		return c.tableMinMax(f)
	case frame.ReflowerTableCell:
		return c.minMaxWidth(f, c.cellMinMaxContentWidth)
	default:
		return c.minMaxWidth(f, c.minMaxChildWidth)
	}
}

// minMaxWidth is AbstractFrameReflower::get_min_max_width with its
// _min_max_cache, computing the content min/max with the given function.
func (c *Context) minMaxWidth(f int32, content func(int32) (float64, float64)) (float64, float64) {
	st := c.state(f)
	if st.minMaxOK {
		return st.minMax[0], st.minMax[1]
	}
	s := c.styleOf(f)
	min, max := content(f)

	// Account for margins, borders, and padding
	dims := []any{
		stGet(s, "padding_left"), stGet(s, "padding_right"),
		stGet(s, "border_left_width"), stGet(s, "border_right_width"),
		stGet(s, "margin_left"), stGet(s, "margin_right"),
	}
	// The containing block is not defined yet, treat percentages as 0
	zero := 0.0
	delta := phpFloat(s.LengthInPt(dims, &zero))
	min += delta
	max += delta

	st.minMax = [2]float64{min, max}
	st.minMaxOK = true
	return min, max
}

// minMaxChildWidth is AbstractFrameReflower::get_min_max_child_width with its
// _min_max_child_cache.
func (c *Context) minMaxChildWidth(f int32) (float64, float64) {
	st := c.state(f)
	if st.minMaxChildOK {
		return st.minMaxChild[0], st.minMaxChild[1]
	}

	low := []float64{}
	high := []float64{}

	iter := c.children(f)
	for iter.Valid() {
		inlineMin := 0.0
		inlineMax := 0.0

		// Add all adjacent inline widths together to calculate max width
		for iter.Valid() && (c.Tree.Frames[iter.Current()].IsInlineLevel() ||
			strProp(c.styleOf(iter.Current()), "display") == "-dompdf-image") {
			child := iter.Current()
			c.setContent(child)
			cmin, cmax := c.getMinMaxWidth(child)

			ws := strProp(c.styleOf(child), "white_space")
			if ws == "pre" || ws == "nowrap" {
				inlineMin += cmin
			} else {
				low = append(low, cmin)
			}

			inlineMax += cmax
			iter.Next()
		}

		if inlineMin > 0 {
			low = append(low, inlineMin)
		}
		if inlineMax > 0 {
			high = append(high, inlineMax)
		}

		// Skip children with absolute position
		if iter.Valid() {
			child := iter.Current()
			c.setContent(child)
			if !c.Tree.Frames[child].IsAbsolute() {
				cl, ch := c.getMinMaxWidth(child)
				low = append(low, cl)
				high = append(high, ch)
			}
		}
		iter.Next()
	}

	min, max := 0.0, 0.0
	if len(low) > 0 {
		min = maxOf(low)
	}
	if len(high) > 0 {
		max = maxOf(high)
	}

	st.minMaxChild = [2]float64{min, max}
	st.minMaxChildOK = true
	return min, max
}

// setContent is AbstractFrameReflower::_set_content: handle counters and
// generate the content of a generated-content frame.
func (c *Context) setContent(f int32) {
	fr := c.frame(f)
	if fr.ContentSet {
		return
	}
	s := fr.Style

	if reset := counterDefs(s, "counter_reset"); reset != nil {
		c.Tree.ResetCounters(f, reset)
	}
	if increment := counterDefs(s, "counter_increment"); increment != nil {
		c.Tree.IncrementCounters(f, increment)
	}

	if c.Tree.Doc.Nodes[fr.Node].Name == "dompdf_generated" {
		if content := c.resolveContent(f); content != nil {
			node := c.Tree.Doc.NewText(*content)

			newStyle := style.New(c.Tree.StyleCfg, int(css.OrigAuthor))
			newStyle.Inherit(s)

			newFrame := c.Tree.NewDecoratedFrame(node, newStyle, fr.Root)
			if newFrame >= 0 {
				c.Tree.AppendChild(f, newFrame, true)
			}
		}
	}

	fr.ContentSet = true
}

// resolveContent is AbstractFrameReflower::resolve_content: the generated
// content values (strings, quotes, attr(), counter() and counters()), nil for
// `content: normal|none`.
func (c *Context) resolveContent(f int32) *string {
	s := c.styleOf(f)
	content, _ := s.Get("content")
	if content == "normal" || content == "none" {
		return nil
	}
	parts, ok := content.([]style.ContentPart)
	if !ok {
		return nil
	}

	quotes, _ := s.Get("quotes")
	text := ""
	for _, val := range parts {
		switch x := val.(type) {
		case style.StringPart:
			text += x.String

		case style.OpenQuote:
			// FIXME: Take quotation depth into account
			if q, ok := quotePair(quotes, 0, 0); ok {
				text += q
			}

		case style.CloseQuote:
			// FIXME: Take quotation depth into account
			if q, ok := quotePair(quotes, 0, 1); ok {
				text += q
			}

		case style.NoOpenQuote:
			// FIXME: Increment quotation depth

		case style.NoCloseQuote:
			// FIXME: Decrement quotation depth

		case style.Attr:
			parent := c.parentOf(f)
			node := c.frame(parent).Node
			text += attrOf(c.Tree, node, x.Attribute)

		case style.Counter:
			p := c.Tree.LookupCounterFrame(f, x.Name, true)
			text += c.Tree.CounterValue(p, x.Name, x.Style)

		case style.Counters:
			p := c.Tree.LookupCounterFrame(f, x.Name, true)
			tmp := []string{}
			for p >= 0 {
				tmp = append([]string{c.Tree.CounterValue(p, x.Name, x.Style)}, tmp...)
				p = c.Tree.LookupCounterFrame(p, x.Name, false)
			}
			text += joinPHP(x.String, tmp)
		}
	}
	return &text
}

// reset is AbstractFrameDecorator::reset: clear the frame's layout state,
// generated content and counters, and recurse into the children.
func (c *Context) reset(f int32) {
	fr := c.frame(f)

	// Frame::reset: the layout slots and the style's used values
	fr.Reset()

	// Reflower::reset: the min/max caches
	st := c.state(f)
	st.minMaxOK = false
	st.minMaxChildOK = false

	c.resetGeneratedContent(f)
	c.revertCounterIncrement(f)

	fr.ContentSet = false
	fr.Counters = map[string]int{}

	// Text::reset: the text spacing, mapped font and trailing white space
	if fr.Decorator == frame.DecoratorText {
		c.textReset(f)
	}

	// Table::reset (the cellmap, headers, footers and reflower state) and
	// TableCell::reset (the content height)
	switch fr.Decorator {
	case frame.DecoratorTable:
		c.tableReset(f)
	case frame.DecoratorTableCell:
		c.cellContentHeight[f] = 0
	}

	// Reset all children
	for _, ch := range c.childrenOf(f) {
		c.reset(ch)
	}

	// Block::reset (TableCell inherits it): a fresh first line box
	if isBlockDecorator(fr.Decorator) {
		st := c.state(f)
		st.blockInit = true
		st.lineBoxes = []*LineBox{c.newLineBox(f, 0.0)}
		st.cl = 0
		st.dangling = nil
	}
}

// resetGeneratedContent is AbstractFrameDecorator::reset_generated_content:
// remove the generated children, which are generated again at the next reflow.
func (c *Context) resetGeneratedContent(f int32) {
	fr := c.frame(f)
	if !fr.ContentSet || c.Tree.Doc.Nodes[fr.Node].Name != "dompdf_generated" {
		return
	}
	content, _ := fr.Style.Get("content")
	if content == "normal" || content == "none" {
		return
	}
	for _, ch := range c.childrenOf(f) {
		c.Tree.RemoveChild(f, ch, true)
	}
}

// revertCounterIncrement is AbstractFrameDecorator::revert_counter_increment.
func (c *Context) revertCounterIncrement(f int32) {
	fr := c.frame(f)
	if !fr.ContentSet || c.Tree.Doc.Nodes[fr.Node].Name == "body" {
		return
	}
	if decrement := counterDefs(fr.Style, "counter_increment"); decrement != nil {
		c.Tree.DecrementCounters(f, decrement)
	}
}

// copy is AbstractFrameDecorator::copy: a frame for the given node, with a
// reset clone of this frame's style, decorated like this one.
func (c *Context) copy(f, node int32) int32 {
	st := c.styleOf(f).Clone()
	st.Reset()

	if c.Tree.Doc.Nodes[node].Type == html.ElementNode {
		if id := attrOf(c.Tree, node, "id"); id != "" {
			setAttrOf(c.Tree, node, "data-dompdf-original-id", id)
			removeAttrOf(c.Tree, node, "id")
		}
	}

	deco := c.Tree.NewDecoratedFrame(node, st, c.frame(f).Root)
	if deco < 0 {
		return -1
	}
	if c.frame(f).Decorator == frame.DecoratorText {
		c.frame(deco).TrailingWs = c.frame(f).TrailingWs
	}
	if isBlockDecorator(c.frame(deco).Decorator) {
		// FrameDecorator\Block::__construct: the first line box
		c.blockState(deco)
	}
	if c.frame(f).Decorator == frame.DecoratorTable {
		c.tableCopy(f, deco)
	}
	return deco
}

// deepCopy is AbstractFrameDecorator::deep_copy: copy the node and the whole
// frame subtree.
func (c *Context) deepCopy(f int32) int32 {
	node := frame.CloneNodeShallow(c.Tree.Doc, c.frame(f).Node)
	deco := c.copy(f, node)
	if deco < 0 {
		return -1
	}
	for _, ch := range c.childrenOf(f) {
		c.Tree.AppendChild(deco, c.deepCopy(ch), true)
	}
	return deco
}

// split is AbstractFrameDecorator::split (the page-break split; Inline and
// Text have their own variants). Page frames do not split (Page::split is a
// no-op), which ends the recursion at the root.
func (c *Context) split(f int32, child int32, pageBreak, forced bool) {
	if f < 0 || f == c.Tree.Root {
		return
	}
	switch c.frame(f).Decorator {
	case frame.DecoratorTable:
		c.tableSplit(f, child, pageBreak, forced)
	case frame.DecoratorTableRowGroup:
		c.rowGroupSplit(f, child, pageBreak, forced)
	default:
		c.splitAbstract(f, child, pageBreak, forced)
	}
}

// splitAbstract is AbstractFrameDecorator::split, with Block::split's line
// box clean-up for block decorators.
func (c *Context) splitAbstract(f int32, child int32, pageBreak, forced bool) {
	if f < 0 || f == c.Tree.Root {
		return
	}
	if child < 0 {
		c.split(c.parentOf(f), f, pageBreak, forced)
		return
	}
	if c.parentOf(child) != f {
		panic("Unable to split: frame is not a child of this one.")
	}

	c.revertCounterIncrement(f)

	node := c.frame(f).Node
	split := c.copy(f, frame.CloneNodeShallow(c.Tree.Doc, node))
	splitStyle := c.styleOf(split)

	// Truncate the box decoration at the split, except for the body
	if c.Tree.Doc.Nodes[node].Name != "body" {
		// Clear bottom decoration of original frame
		st := c.styleOf(f)
		setFloat(st, "margin_bottom", 0.0)
		setFloat(st, "padding_bottom", 0.0)
		setFloat(st, "border_bottom_width", 0.0)
		setFloat(st, "border_bottom_left_radius", 0.0)
		setFloat(st, "border_bottom_right_radius", 0.0)

		// Clear top decoration of split frame
		setFloat(splitStyle, "margin_top", 0.0)
		setFloat(splitStyle, "padding_top", 0.0)
		setFloat(splitStyle, "border_top_width", 0.0)
		setFloat(splitStyle, "border_top_left_radius", 0.0)
		setFloat(splitStyle, "border_top_right_radius", 0.0)
		setStr(splitStyle, "page_break_before", "auto")
	}

	setFloat(splitStyle, "text_indent", 0.0)
	setStr(splitStyle, "counter_reset", "none")

	c.frame(f).IsSplit = true
	c.frame(split).IsSplitOff = true
	c.frame(split).AlreadyPushed = true

	c.Tree.InsertChildAfter(c.parentOf(f), split, f, true)

	if isBlockDecorator(c.frame(f).Decorator) {
		// Remove the frames that will be moved to the new split node from
		// the line boxes
		c.removeFramesFromLine(f, child)

		// recalculate the float offsets after paging
		for _, line := range c.blockState(f).lineBoxes {
			line.getFloatOffsets(c)
		}
	}

	if !forced {
		// Reset top margin in case of an unforced page break
		setFloat(c.styleOf(child), "margin_top", 0.0)
	}

	// Add child and all following siblings to the new split node
	iter := child
	for iter >= 0 {
		next := c.frame(iter).NextSibling
		c.reset(iter)
		c.Tree.AppendChild(split, iter, true)
		iter = next
	}

	c.split(c.parentOf(f), split, pageBreak, forced)

	// Preserve the current counter values. This must be done after the
	// parent split, as counters get reset on frame reset
	c.frame(split).Counters = copyCounters(c.frame(f).Counters)
}

// splitText is FrameDecorator\Text::split_text: split the text at the given
// character offset, the remainder becoming a following sibling frame.
// Returns the new frame, or -1 when there is none.
func (c *Context) splitText(f int32, offset int, splitParent bool) int32 {
	if offset == 0 {
		return -1
	}
	splitNode := frame.SplitText(c.Tree.Doc, c.frame(f).Node, offset)

	deco := c.copy(f, splitNode)
	if deco < 0 {
		return -1
	}
	splitStyle := c.styleOf(deco)

	if c.frame(f).MappedFont != "" {
		setStr(splitStyle, "font_family", c.frame(f).MappedFont)
		c.frame(deco).MappedFont = c.frame(f).MappedFont
	}

	// Clear decoration widths at the split point. They might have been
	// copied from the parent frame during inline reflow
	st := c.styleOf(f)
	setFloat(st, "margin_right", 0.0)
	setFloat(st, "padding_right", 0.0)
	setFloat(st, "border_right_width", 0.0)

	setFloat(splitStyle, "margin_left", 0.0)
	setFloat(splitStyle, "padding_left", 0.0)
	setFloat(splitStyle, "border_left_width", 0.0)

	p := c.parentOf(f)
	c.Tree.InsertChildAfter(p, deco, f, false)

	if splitParent && c.frame(p).Decorator == frame.DecoratorInline {
		c.inlineSplit(p, deco)
	}

	return deco
}

// inlineSplit is FrameDecorator\Inline::split: split the inline frame at
// child, moving child and its followers to the clone.
func (c *Context) inlineSplit(f int32, child int32) {
	if child < 0 {
		c.split(c.parentOf(f), f, false, false)
		return
	}
	if c.parentOf(child) != f {
		panic("Unable to split: frame is not a child of this one.")
	}

	c.revertCounterIncrement(f)

	node := c.frame(f).Node
	split := c.copy(f, frame.CloneNodeShallow(c.Tree.Doc, node))

	st := c.styleOf(f)
	splitStyle := c.styleOf(split)

	// Unset the current node's right style properties
	setFloat(st, "margin_right", 0.0)
	setFloat(st, "padding_right", 0.0)
	setFloat(st, "border_right_width", 0.0)
	setFloat(st, "border_top_right_radius", 0.0)
	setFloat(st, "border_bottom_right_radius", 0.0)

	// Unset the split node's left style properties since we don't want them
	// to propagate
	setFloat(splitStyle, "margin_left", 0.0)
	setFloat(splitStyle, "padding_left", 0.0)
	setFloat(splitStyle, "border_left_width", 0.0)
	setFloat(splitStyle, "border_top_left_radius", 0.0)
	setFloat(splitStyle, "border_bottom_left_radius", 0.0)

	// If this is a generated node don't propagate the content style
	if c.Tree.Doc.Nodes[c.frame(split).Node].Name == "dompdf_generated" {
		setStr(splitStyle, "content", "normal")
	}

	// On continuation of inline element on next line, don't repeat
	// non-horizontally repeatable background images
	if url := strProp(st, "background_image"); url != "" && url != "none" {
		if repeat := strProp(st, "background_repeat"); repeat != "" && repeat != "repeat" && repeat != "repeat-x" {
			setStr(splitStyle, "background_image", "none")
		}
	}

	c.Tree.InsertChildAfter(c.parentOf(f), split, f, true)

	// Add child and all following siblings to the new split node
	iter := child
	for iter >= 0 {
		next := c.frame(iter).NextSibling
		c.reset(iter)
		c.Tree.AppendChild(split, iter, true)
		iter = next
	}

	parent := c.parentOf(f)
	if c.frame(parent).Decorator == frame.DecoratorInline {
		c.inlineSplit(parent, split)
	}
}

// blockState returns the FrameDecorator\Block state of a frame, creating the
// initial line box as the decorator constructor does.
func (c *Context) blockState(f int32) *frameState {
	st := c.state(f)
	if !st.blockInit {
		st.blockInit = true
		st.lineBoxes = []*LineBox{c.newLineBox(f, 0.0)}
		st.cl = 0
	}
	return st
}

// addFloatingFrame is Page::add_floating_frame (array_unshift compacts the
// keys).
func (c *Context) addFloatingFrame(f int32) {
	kept := c.floatingFrames[:0]
	for _, x := range c.floatingFrames {
		if x >= 0 {
			kept = append(kept, x)
		}
	}
	c.floatingFrames = append([]int32{f}, kept...)
}

// getFloatingFrames is Page::get_floating_frames.
func (c *Context) getFloatingFrames() []int32 {
	_, frames := c.floatingFrameList()
	return frames
}

// floatingFrameList lists the floating frames with their array keys.
func (c *Context) floatingFrameList() (keys []int, frames []int32) {
	for i, f := range c.floatingFrames {
		if f >= 0 {
			keys = append(keys, i)
			frames = append(frames, f)
		}
	}
	return keys, frames
}

// removeFloatingFrame is Page::remove_floating_frame.
func (c *Context) removeFloatingFrame(key int) {
	if key >= 0 && key < len(c.floatingFrames) {
		c.floatingFrames[key] = -1
	}
}

// getLowestFloatOffset is Page::get_lowest_float_offset.
func (c *Context) getLowestFloatOffset(child int32) float64 {
	style := c.styleOf(child)
	side := strProp(style, "clear")
	float := strProp(style, "float")

	y := 0.0

	if float == "none" {
		for key, f := range c.floatingFrames {
			if f < 0 {
				continue
			}
			if side == "both" || strProp(c.styleOf(f), "float") == side {
				fy, _ := c.frame(f).GetPosition(1)
				if h := fy + c.marginHeight(f); h > y {
					y = h
				}
			}
			c.removeFloatingFrame(key)
		}
	}

	if y > 0 {
		y++ // add 1px buffer from float
	}

	return y
}

// maxOf is PHP's max() over an array of floats.
func maxOf(vals []float64) float64 {
	m := vals[0]
	for _, v := range vals[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

// phpFloat is PHP's (float) cast: numbers pass through, other values become 0.
func phpFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	return 0.0
}

// phpVal is PHP's ($x = $arr["k"]) value read for style properties.
func stGet(s *style.Style, prop string) any {
	v, _ := s.Get(prop)
	return v
}

// strProp reads a computed string property.
func strProp(s *style.Style, prop string) string {
	str, _ := stGet(s, prop).(string)
	return str
}

// setFloat sets a style property to a numeric value (Style::__set).
func setFloat(s *style.Style, prop string, v float64) {
	_ = s.Set(prop, v)
}

// setStr sets a style property to a string value (Style::__set).
func setStr(s *style.Style, prop, v string) {
	_ = s.Set(prop, v)
}

// setAny sets a style property's used value (Style::set_used).
func setAny(s *style.Style, prop string, v any) {
	_ = s.SetUsed(prop, v)
}

// setVal sets a style property to a value (Style::__set).
func setVal(s *style.Style, prop string, v any) {
	_ = s.Set(prop, v)
}

// verticalAlignKeywords is Style::VERTICAL_ALIGN_KEYWORDS.
var verticalAlignKeywords = style.VerticalAlignKeywords

// frameDecTable is FrameDecorator\Table (the table fix-up runs on it).
const frameDecTable = frame.DecoratorTable

// SetPageStyles stores the merged @page styles for apply_page_style.
func (c *Context) SetPageStyles(styles map[string]*style.Style) {
	c.pageStyles = styles
}

// BuildPageStyles merges the parsed @page blocks as Stylesheet::_parse_sections
// stores them (one style per selector key, later blocks merged in), ready for
// render()'s inherit step: every non-base key inherits the base style. The
// base is the root frame's style, which apply_styles merged the root element's
// cascade into.
func BuildPageStyles(rules []css.PageRule, base *style.Style, scfg *style.Config) map[string]*style.Style {
	out := map[string]*style.Style{"base": base}
	for _, r := range rules {
		if r.Key == "base" {
			continue
		}
		block := style.New(scfg, int(css.OrigAuthor))
		for _, d := range r.Decls {
			block.SetProp(d.Property, d.Value, d.Important, false)
		}
		if out[r.Key] == nil {
			out[r.Key] = block
		} else {
			out[r.Key].Merge(block)
		}
	}
	for key, st := range out {
		if key != "base" {
			st.Inherit(base)
		}
	}
	return out
}

// containsStr reports whether list contains s.
func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// mbSubstrCount is mb_substr_count($text, " ") (the needle is one byte).
func mbSubstrCount(text, needle string) int {
	count := 0
	for i := 0; i+len(needle) <= len(text); i++ {
		if text[i:i+len(needle)] == needle {
			count++
		}
	}
	return count
}

// ltrimSpace is ltrim($text, " "): leading ASCII spaces only.
func ltrimSpace(s string) string {
	i := 0
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return s[i:]
}

// counterDefs reads a computed `counter-reset`/`counter-increment` value as a
// name/value map with PHP's duplicate collapse (later declarations win).
func counterDefs(s *style.Style, prop string) map[string]int {
	v, _ := s.Get(prop)
	if v == "none" || v == nil {
		return nil
	}
	defs, ok := v.([]style.CounterDef)
	if !ok {
		return nil
	}
	out := map[string]int{}
	for _, d := range defs {
		out[d.Name] = d.Value
	}
	return out
}

// copyCounters copies the counter map as PHP's array assignment does.
func copyCounters(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// quotePair returns the quote string at (pair, index) of a computed `quotes`
// value.
func quotePair(quotes any, pair, index int) (string, bool) {
	if quotes == "none" || quotes == nil {
		return "", false
	}
	list, ok := quotes.([][2]string)
	if !ok || pair >= len(list) {
		return "", false
	}
	q := list[pair][index]
	if q == "" {
		return "", false
	}
	return q, true
}

// joinPHP joins strings as PHP implode() (string parts with the separator).
func joinPHP(sep string, parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}

// lengthLessOrEqual, lengthGreater and lengthEqual are the Helpers::length*
// comparisons (with their epsilon).
func lengthEqual(a, b float64) bool {
	const epsilon = 1e-8
	const almostZero = 1e-12
	diff := math.Abs(a - b)
	if a == b || diff < almostZero {
		return true
	}
	return diff < epsilon*math.Max(math.Abs(a), math.Abs(b))
}

func lengthLessOrEqual(a, b float64) bool {
	return a <= b || lengthEqual(a, b)
}

func lengthLess(a, b float64) bool {
	return a < b && !lengthEqual(a, b)
}

func lengthGreater(a, b float64) bool {
	return a > b && !lengthEqual(a, b)
}

func lengthGreaterOrEqual(a, b float64) bool {
	return a >= b || lengthEqual(a, b)
}

// clamp is Helpers::clamp: max(min, min(length, max)).
func clamp(length, min, max float64) float64 {
	m := length
	if m > max {
		m = max
	}
	if m < min {
		m = min
	}
	return m
}

// isPercent is Helpers::is_percent: a string with a "%" in it.
func isPercent(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	return containsRune(s, '%')
}

// isBlockDecorator is `instanceof FrameDecorator\Block`: Block and TableCell.
func isBlockDecorator(d frame.Decorator) bool {
	return d == frame.DecoratorBlock || d == frame.DecoratorTableCell
}
