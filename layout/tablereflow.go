// This file ports the table reflowers, FrameReflower/Table.php,
// TableRowGroup.php, TableRow.php and TableCell.php, with the table parts of
// the decorators: FrameDecorator/Table.php (the cellmap, headers and footers,
// split and copy), TableRowGroup.php (split) and TableCell.php (the content
// height and set_cell_height).

package layout

// tableData is the per-table state of FrameDecorator\Table and its reflower.
type tableData struct {
	cm      *cellmap
	headers []int32
	footers []int32
	state   *tableState
}

// tableState is FrameReflower\Table::$_state.
type tableState struct {
	minWidth     float64
	maxWidth     float64
	percentUsed  float64
	absoluteUsed float64
	autoMin      float64
	absolute     []int
	percent      []int
	auto         []int
	widthDelta   float64
}

// tableData returns the table decorator's state, created as the decorator's
// constructor does: a cellmap, fixed when the table has a fixed layout and a
// width.
func (c *Context) tableData(f int32) *tableData {
	if c.tables == nil {
		c.tables = map[int32]*tableData{}
	}
	td, ok := c.tables[f]
	if !ok {
		td = &tableData{cm: newCellmap(f)}
		style := c.styleOf(f)
		if strProp(style, "table_layout") == "fixed" && stGet(style, "width") != "auto" {
			td.cm.fixedLayout = true
		}
		c.tables[f] = td
	}
	return td
}

// tableReset is the table part of FrameDecorator\Table::reset and
// FrameReflower\Table::reset.
func (c *Context) tableReset(f int32) {
	td := c.tableData(f)
	td.cm.reset()
	td.headers = nil
	td.footers = nil
	td.state = nil
}

// tableCopy is FrameDecorator\Table::copy: the copy shares the column widths,
// locked.
func (c *Context) tableCopy(f, deco int32) {
	src := c.tableData(f).cm
	dst := c.tableData(deco).cm
	dst.setColumns(src.colKeys, src.columns)
	dst.columnsLocked = true
}

// cellmapOf is find_parent_table($frame)->get_cellmap().
func (c *Context) cellmapOf(f int32, what string) *cellmap {
	table := findParentTable(c, f)
	if table < 0 {
		panic("Parent table not found for " + what)
	}
	return c.tableData(table).cm
}

// optPtr is a containing block value as PHP passes it: null when unset.
func optPtr(v float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return &v
}

// tableMinMax is FrameReflower\Table::get_min_max_width: it normalizes the
// table, builds the cellmap and sums the column constraints.
func (c *Context) tableMinMax(f int32) (float64, float64) {
	st := c.state(f)
	if st.minMaxOK {
		return st.minMax[0], st.minMax[1]
	}

	style := c.styleOf(f)
	td := c.tableData(f)
	cm := td.cm

	c.tableNormalize(f)

	// Add the cells to the cellmap (this will calculate column widths as
	// frames are added)
	c.cmAddFrame(cm, f)

	// Determine the min/max width of each column
	s := &tableState{}
	td.state = s

	for _, i := range append([]int(nil), cm.colKeys...) {
		col := cm.columns[i]
		s.minWidth += col.minWidth
		s.maxWidth += col.maxWidth

		if col.absolute > 0 {
			s.absolute = append(s.absolute, i)
			s.absoluteUsed += col.minWidth
		} else if col.percent > 0 {
			s.percent = append(s.percent, i)
			s.percentUsed += col.percent
		} else {
			s.auto = append(s.auto, i)
			s.autoMin += col.minWidth
		}
	}

	// Account for margins, borders, padding, and border spacing
	cbw := optPtr(c.frame(f).GetContainingBlock(2))
	lm := phpFloat(style.LengthInPt(stGet(style, "margin_left"), cbw))
	rm := phpFloat(style.LengthInPt(stGet(style, "margin_right"), cbw))

	dims := []any{
		stGet(style, "border_left_width"),
		stGet(style, "border_right_width"),
		stGet(style, "padding_left"),
		stGet(style, "padding_right"),
	}

	if strProp(style, "border_collapse") != "collapse" {
		sp, _ := stGet(style, "border_spacing").([2]float64)
		dims = append(dims, sp[0])
	}

	delta := phpFloat(style.LengthInPt(dims, cbw))

	s.widthDelta = delta

	minWidth := s.minWidth + delta + lm + rm
	maxWidth := s.maxWidth + delta + lm + rm

	st.minMax = [2]float64{minWidth, maxWidth}
	st.minMaxOK = true
	return minWidth, maxWidth
}

// tableAssignWidths is FrameReflower\Table::_assign_widths.
func (c *Context) tableAssignWidths(f int32) {
	style := c.styleOf(f)
	td := c.tableData(f)
	s := td.state
	cm := td.cm

	// Find the min/max width of the table and sort the columns into
	// absolute/percent/auto arrays
	delta := s.widthDelta
	minWidth := s.minWidth
	maxWidth := s.maxWidth
	percentUsed := s.percentUsed
	absoluteUsed := s.absoluteUsed
	autoMin := s.autoMin

	absolute := s.absolute
	percent := s.percent
	auto := s.auto

	// Determine the actual width of the table (excluding borders and
	// padding)
	cbx, cbok := c.frame(f).GetContainingBlock(2)
	cbw := optPtr(cbx, cbok)

	width := stGet(style, "width")
	minTableWidth := c.resolveMinWidth(f, cbw) - delta

	var w float64
	if width != "auto" {
		preferredWidth := phpFloat(style.LengthInPt(width, cbw)) - delta

		if preferredWidth < minTableWidth {
			preferredWidth = minTableWidth
		}

		if preferredWidth > minWidth {
			w = preferredWidth
		} else {
			w = minWidth
		}
	} else {
		if maxWidth+delta < cbx {
			w = maxWidth
		} else if cbx-delta > minWidth {
			w = cbx - delta
		} else {
			w = minWidth
		}

		if w < minTableWidth {
			w = minTableWidth
		}
	}

	// Store our resolved width
	setAny(style, "width", w)

	if cm.columnsLocked {
		return
	}

	// If the whole table fits on the page, then assign each column it's max
	// width
	if w == maxWidth {
		for _, i := range append([]int(nil), cm.colKeys...) {
			cm.setColumnWidth(i, cm.columns[i].maxWidth)
		}
		return
	}

	// Determine leftover and assign it evenly to all columns
	if w > minWidth {
		// We have three cases to deal with:
		//
		// 1. All columns are auto or absolute width.  In this case we
		// distribute extra space across all auto columns weighted by the
		// difference between their max and min width, or by max width only
		// if the width of the table is larger than the max width for all
		// columns.
		//
		// 2. Only absolute widths have been specified, no auto columns.  In
		// this case we distribute extra space across all columns weighted
		// by their absolute width.
		//
		// 3. Percentage widths have been specified.  In this case we normalize
		// the percentage values and try to assign widths as fractions of
		// the table width. Absolute column widths are fully satisfied and
		// any remaining space is evenly distributed among all auto columns.

		// Case 1:
		if percentUsed == 0 && len(auto) > 0 {
			for _, i := range absolute {
				cm.setColumnWidth(i, cm.columns[i].minWidth)
			}

			if w < maxWidth {
				increment := w - minWidth
				tableDelta := maxWidth - minWidth

				for _, i := range auto {
					min := cm.columns[i].minWidth
					max := cm.columns[i].maxWidth
					colDelta := max - min
					cm.setColumnWidth(i, min+increment*(colDelta/tableDelta))
				}
			} else {
				increment := w - maxWidth
				autoMax := maxWidth - absoluteUsed

				for _, i := range auto {
					max := cm.columns[i].maxWidth
					var fr float64
					if autoMax > 0 {
						fr = max / autoMax
					} else {
						fr = 1 / float64(len(auto))
					}
					cm.setColumnWidth(i, max+increment*fr)
				}
			}
			return
		}

		// Case 2:
		if percentUsed == 0 && len(auto) == 0 {
			increment := w - absoluteUsed

			for _, i := range absolute {
				abs := cm.columns[i].minWidth
				var fr float64
				if absoluteUsed > 0 {
					fr = abs / absoluteUsed
				} else {
					fr = 1 / float64(len(absolute))
				}
				cm.setColumnWidth(i, abs+increment*fr)
			}
			return
		}

		// Case 3:
		if percentUsed > 0 {
			// Scale percent values if the total percentage is > 100 or
			// there are no auto values to take up slack
			scale := 1.0
			if percentUsed > 100 || len(auto) == 0 {
				scale = 100 / percentUsed
			}

			// Account for the minimum space used by the unassigned auto
			// columns, by the columns with absolute widths, and the
			// percentage columns following the current one
			usedWidth := autoMin + absoluteUsed

			for _, i := range absolute {
				cm.setColumnWidth(i, cm.columns[i].minWidth)
			}

			percentMin := 0.0

			for _, i := range percent {
				percentMin += cm.columns[i].minWidth
			}

			// First-come, first served
			for _, i := range percent {
				min := cm.columns[i].minWidth
				percentMin -= min
				slack := w - usedWidth - percentMin

				cm.columns[i].percent *= scale
				cw := cm.columns[i].percent * w / 100
				if slack < cw {
					cw = slack
				}

				if cw < min {
					cw = min
				}

				cm.setColumnWidth(i, cw)
				usedWidth += cw
			}

			// This works because $used_width includes the min-width of each
			// unassigned column
			if len(auto) > 0 {
				increment := (w - usedWidth) / float64(len(auto))

				for _, i := range auto {
					cm.setColumnWidth(i, cm.columns[i].minWidth+increment)
				}
			}
			return
		}
	} else {
		// We are over-constrained:
		// Each column gets its minimum width
		for _, i := range append([]int(nil), cm.colKeys...) {
			cm.setColumnWidth(i, cm.columns[i].minWidth)
		}
	}
}

// tableCalculateHeight is FrameReflower\Table::_calculate_height: the table
// height from its style and the row heights.
func (c *Context) tableCalculateHeight(f int32) float64 {
	style := c.styleOf(f)
	cbh := optPtr(c.frame(f).GetContainingBlock(3))

	height := style.LengthInPt(stGet(style, "height"), cbh)

	cm := c.tableData(f).cm
	c.cmAssignFrameHeights(cm)

	// Determine the content height
	contentHeight := 0.0
	for _, k := range cm.rowKeys {
		if r := cm.rows[k]; r.height != nil {
			contentHeight += *r.height
		}
	}

	var h float64
	if height == "auto" {
		h = contentHeight
	} else {
		h = phpFloat(height)
	}

	// Handle min/max height
	// https://www.w3.org/TR/CSS21/visudet.html#min-max-heights
	minHeight := c.resolveMinHeight(f, cbh)
	maxHeight := c.resolveMaxHeight(f, cbh)
	h = clamp(h, minHeight, maxHeight)

	// Use the content height or the height value, whichever is greater
	if h <= contentHeight {
		h = contentHeight
	}
	// FIXME: Stretch the rows to fill the table height (set_frame_heights
	// is never called)

	return h
}

// tableReflow is FrameReflower\Table::reflow.
func (c *Context) tableReflow(f int32, block BlockFrame) {
	// Check if a page break is forced
	c.checkForcedPageBreak(f)

	// Bail if the page is full
	if c.isFull() {
		return
	}

	// Let the page know that we're reflowing a table so that splits are
	// suppressed (simply setting page-break-inside: avoid won't work because
	// we may have an arbitrary number of block elements inside tds.)
	c.inTable++

	c.determineAbsoluteContainingBlock(f)

	// Counters and generated content
	c.setContent(f)

	// Collapse vertical margins, if required
	c.collapseMargins(f)

	td := c.tableData(f)
	if td.state == nil {
		c.tableMinMax(f)
	}

	cb, cbok := c.containingBlock(f)
	style := c.styleOf(f)

	// If the border model is separate, we need to add half the border
	// spacing to the outside table
	if strProp(style, "border_collapse") == "separate" {
		sp, _ := stGet(style, "border_spacing").([2]float64)
		v := sp[1] / 2
		h := sp[0] / 2

		setAny(style, "padding_left", phpFloat(style.LengthInPt(stGet(style, "padding_left"), &cb[2]))+h)
		setAny(style, "padding_right", phpFloat(style.LengthInPt(stGet(style, "padding_right"), &cb[2]))+h)
		setAny(style, "padding_top", phpFloat(style.LengthInPt(stGet(style, "padding_top"), &cb[2]))+v)
		setAny(style, "padding_bottom", phpFloat(style.LengthInPt(stGet(style, "padding_bottom"), &cb[2]))+v)
	}

	c.tableAssignWidths(f)

	// Adjust left & right margins, if they are auto
	delta := td.state.widthDelta
	width := phpFloat(stGet(style, "width"))
	left := style.LengthInPt(stGet(style, "margin_left"), &cb[2])
	right := style.LengthInPt(stGet(style, "margin_right"), &cb[2])

	diff := cb[2] - width - delta

	if left == "auto" && right == "auto" {
		if diff < 0 {
			left = 0.0
			right = diff
		} else {
			left = diff / 2
			right = left
		}
	} else {
		if left == "auto" {
			left = phpMax0(diff - phpFloat(right))
		}
		if right == "auto" {
			right = phpMax0(diff - phpFloat(left))
		}
	}

	setAny(style, "margin_left", left)
	setAny(style, "margin_right", right)

	c.position(f)
	x, _ := c.frame(f).GetPosition(0)
	y, _ := c.frame(f).GetPosition(1)

	// Determine the content edge
	offsetX := phpFloat(left) + phpFloat(style.LengthInPt([]any{
		stGet(style, "padding_left"),
		stGet(style, "border_left_width"),
	}, &cb[2]))
	offsetY := phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_top"),
		stGet(style, "border_top_width"),
		stGet(style, "padding_top"),
	}, &cb[2]))
	contentX := x + offsetX
	contentY := y + offsetY

	h := optPtr(cb[3], cbok[3])

	cm := td.cm
	cm.column(0).x = offsetX
	cm.rowAt(0).y = offsetY

	cm.assignXPositions()

	// Set the containing block of each child & reflow
	iter := c.children(f)
	for iter.Valid() {
		child := iter.Current()
		xx, yy, ww := contentX, contentY, width
		c.frame(child).SetContainingBlock(&xx, &yy, &ww, h)
		c.reflow(child, -1)

		if c.inTable <= 1 {
			c.checkPageBreak(child)

			if c.isFull() {
				break
			}
		}
		iter.Next()
	}

	// Stop reflow if a page break has occurred before the frame, in which
	// case it has been reset, including its position
	if _, ok := c.frame(f).GetPosition(0); c.isFull() && !ok {
		c.inTable--
		return
	}

	// Assign heights to our cells:
	setAny(style, "height", c.tableCalculateHeight(f))

	c.inTable--

	if block >= 0 && c.frame(f).IsInFlow() {
		c.addFrameToLine(block, f)

		if c.frame(f).IsBlockLevel() {
			c.addLine(block, false)
		}
	}
}

// phpMax0 is max($v, 0).
func phpMax0(v float64) any {
	if v < 0 {
		return 0.0
	}
	return v
}

// rowGroupReflow is FrameReflower\TableRowGroup::reflow.
func (c *Context) rowGroupReflow(f int32) {
	parent := c.parentOf(f)
	dompdfGenerated := parent >= 0 && c.Tree.Doc.Nodes[c.frame(parent).Node].Name == "dompdf_generated"

	// Counters and generated content
	c.setContent(f)

	style := c.styleOf(f)
	cbx, xok := c.frame(f).GetContainingBlock(0)
	cby, yok := c.frame(f).GetContainingBlock(1)
	cbw, wok := c.frame(f).GetContainingBlock(2)
	cbh, hok := c.frame(f).GetContainingBlock(3)

	iter := c.children(f)
	for iter.Valid() {
		child := iter.Current()
		c.frame(child).SetContainingBlock(optPtr(cbx, xok), optPtr(cby, yok), optPtr(cbw, wok), optPtr(cbh, hok))
		c.reflow(child, -1)

		// Check if a split has occurred
		c.checkPageBreak(child)

		if c.isFull() {
			break
		}
		iter.Next()
	}

	// Check if a split has occurred
	if c.isFull() && dompdfGenerated && c.parentOf(f) < 0 {
		return
	}

	cm := c.cellmapOf(f, "table row group")

	// Stop reflow if a page break has occurred before the frame, in which
	// case it is not part of its parent table's cellmap yet
	if c.isFull() && !cm.frameExists(f) {
		return
	}

	setAny(style, "width", cm.frameWidth(f))
	setAny(style, "height", cm.frameHeight(f))

	x, y := c.cmFramePosition(cm, f)
	c.frame(f).SetPosition(&x, &y)
}

// rowReflow is FrameReflower\TableRow::reflow.
func (c *Context) rowReflow(f int32) {
	// Check if a page break is forced
	c.checkForcedPageBreak(f)

	// Bail if the page is full
	if c.isFull() {
		return
	}

	// Counters and generated content
	c.setContent(f)

	c.position(f)
	style := c.styleOf(f)
	cbx, xok := c.frame(f).GetContainingBlock(0)
	cby, yok := c.frame(f).GetContainingBlock(1)
	cbw, wok := c.frame(f).GetContainingBlock(2)
	cbh, hok := c.frame(f).GetContainingBlock(3)

	iter := c.children(f)
	for iter.Valid() {
		child := iter.Current()
		c.frame(child).SetContainingBlock(optPtr(cbx, xok), optPtr(cby, yok), optPtr(cbw, wok), optPtr(cbh, hok))
		c.reflow(child, -1)

		if c.isFull() {
			break
		}
		iter.Next()
	}

	if c.isFull() {
		return
	}

	cm := c.cellmapOf(f, "table row")
	setAny(style, "width", cm.frameWidth(f))
	setAny(style, "height", cm.frameHeight(f))

	x, y := c.cmFramePosition(cm, f)
	c.frame(f).SetPosition(&x, &y)
}

// cellReflow is FrameReflower\TableCell::reflow.
func (c *Context) cellReflow(f int32, _ BlockFrame) {
	cm := c.cellmapOf(f, "table cell")

	// Counters and generated content
	c.setContent(f)

	style := c.styleOf(f)

	x, y := c.cmFramePosition(cm, f)
	c.frame(f).SetPosition(&x, &y)

	cells, ok := cm.frames[f]
	if !ok {
		panic("count(): Argument #1 ($value) must be of type Countable|array, null given")
	}

	w := 0.0
	for _, i := range cells.columns.each() {
		if col := cm.column(i); col.usedWidth != nil {
			w += *col.usedWidth
		}
	}

	// Set the containing block of each child & reflow
	h := optPtr(c.frame(f).GetContainingBlock(3))

	leftSpace := phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_left"),
		stGet(style, "padding_left"),
		stGet(style, "border_left_width"),
	}, &w))

	rightSpace := phpFloat(style.LengthInPt([]any{
		stGet(style, "padding_right"),
		stGet(style, "margin_right"),
		stGet(style, "border_right_width"),
	}, &w))

	topSpace := phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_top"),
		stGet(style, "padding_top"),
		stGet(style, "border_top_width"),
	}, h))
	bottomSpace := phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_bottom"),
		stGet(style, "padding_bottom"),
		stGet(style, "border_bottom_width"),
	}, h))

	cbW := w - leftSpace - rightSpace
	setAny(style, "width", cbW)

	contentX := x + leftSpace
	contentY := y + topSpace
	lineY := contentY

	// Adjust the first line based on the text-indent property
	indent := phpFloat(style.LengthInPt(stGet(style, "text_indent"), &w))
	c.increaseLineWidth(f, indent)

	lineBox := c.lineBox(f)
	lineBox.y = lineY

	// Set the containing blocks and reflow each child
	iter := c.children(f)
	for iter.Valid() {
		child := iter.Current()
		xx, yy, ww := contentX, contentY, cbW
		c.frame(child).SetContainingBlock(&xx, &yy, &ww, h)
		c.processClear(f, child)
		c.reflow(child, f)
		c.processFloat(f, child, contentX, cbW)

		if c.isFull() {
			break
		}
		iter.Next()
	}

	// Determine our height
	styleHeight := phpFloat(style.LengthInPt(stGet(style, "height"), h))

	contentHeight := c.calculateContentHeight(f)

	height := styleHeight
	if contentHeight > height {
		height = contentHeight
	}

	// Let the cellmap know our height
	c.cellContentHeight[f] = contentHeight
	cellHeight := height / float64(cells.rows.count())

	if styleHeight <= height {
		cellHeight += topSpace + bottomSpace
	}

	for _, i := range cells.rows.each() {
		cm.setRowHeight(i, cellHeight)
	}

	setAny(style, "height", height)
	c.textAlign(f)
	c.verticalAlign(f)

	// Handle relative positioning
	relIter := c.children(f)
	for relIter.Valid() {
		c.positionRelative(relIter.Current())
		relIter.Next()
	}
}

// cellMinMaxContentWidth is FrameReflower\TableCell::get_min_max_content_width.
func (c *Context) cellMinMaxContentWidth(f int32) (float64, float64) {
	// Ignore percentage values for a specified width here, as they are
	// relative to the table width, which is not determined yet
	style := c.styleOf(f)
	width := stGet(style, "width")
	fixedWidth := width != "auto" && !isPercent(width)

	min, max := c.minMaxChildWidth(f)

	// For table cells: Use specified width if it is greater than the
	// minimum defined by the content
	if fixedWidth {
		zero := 0.0
		wv := phpFloat(style.LengthInPt(width, &zero))
		if wv > min {
			min = wv
		}
		max = min
	}

	// Handle min/max width style properties
	minWidth := c.resolveMinWidth(f, nil)
	maxWidth := c.resolveMaxWidth(f, nil)
	min = clamp(min, minWidth, maxWidth)
	max = clamp(max, minWidth, maxWidth)

	return min, max
}

// setCellHeight is FrameDecorator\TableCell::set_cell_height: the cell height
// from its rows, with the content moved for `vertical-align`.
func (c *Context) setCellHeight(f int32, height float64) {
	style := c.styleOf(f)
	ref := phpFloat(style.LengthInPt(stGet(style, "height"), nil))
	vSpace := phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_top"),
		stGet(style, "padding_top"),
		stGet(style, "border_top_width"),
		stGet(style, "border_bottom_width"),
		stGet(style, "padding_bottom"),
		stGet(style, "margin_bottom"),
	}, &ref))

	newHeight := height - vSpace
	setAny(style, "height", newHeight)

	contentHeight := c.cellContentHeight[f]
	if newHeight > contentHeight {
		yOffset := 0.0

		// Adjust our vertical alignment
		switch strProp(style, "vertical_align") {
		case "middle":
			yOffset = (newHeight - contentHeight) / 2
		case "bottom":
			yOffset = newHeight - contentHeight
		default: // baseline, top
			return
		}

		if yOffset != 0 {
			// Move our children
			for _, line := range c.lineBoxes(f) {
				for _, fr := range line.frames {
					c.move(fr, 0, yOffset, false)
				}
			}
		}
	}
}

// tableSplit is FrameDecorator\Table::split: repeat the table headers on the
// new page, and keep the cellmap in step with the rows moved.
func (c *Context) tableSplit(f int32, child int32, pageBreak, forced bool) {
	if child < 0 {
		c.splitAbstract(f, child, pageBreak, forced)
		return
	}

	td := c.tableData(f)

	// If $child is a header or if it is the first non-header row, do not
	// duplicate headers, simply move the table to the next page.
	if len(td.headers) > 0 &&
		!containsFrame(td.headers, child) &&
		!containsFrame(td.headers, c.frame(child).PrevSibling) {

		firstHeader := int32(-1)

		// Insert copies of the table headers before $child
		for _, header := range td.headers {
			newHeader := c.deepCopy(header)

			if firstHeader < 0 {
				firstHeader = newHeader
			}

			c.Tree.InsertChildBefore(f, newHeader, child, true)
		}

		c.splitAbstract(f, firstHeader, pageBreak, forced)
	} else if containsStr(tableRowGroups, strProp(c.styleOf(child), "display")) {
		// Individual rows should have already been handled
		c.splitAbstract(f, child, pageBreak, forced)
	} else {
		for iter := child; iter >= 0; iter = c.frame(iter).NextSibling {
			c.cmRemoveRow(td.cm, iter)
		}

		c.splitAbstract(f, child, pageBreak, forced)
	}
}

// rowGroupSplit is FrameDecorator\TableRowGroup::split: remove the moved rows
// from the cellmap.
func (c *Context) rowGroupSplit(f int32, child int32, pageBreak, forced bool) {
	if child < 0 {
		c.splitAbstract(f, child, pageBreak, forced)
		return
	}

	parent := c.parentOf(f)
	cm := c.tableData(parent).cm

	// Remove child & all subsequent rows from the cellmap
	for iter := child; iter >= 0; iter = c.frame(iter).NextSibling {
		c.cmRemoveRow(cm, iter)
	}

	// Remove all subsequent row groups from the cellmap
	for iter := c.frame(f).NextSibling; iter >= 0; iter = c.frame(iter).NextSibling {
		c.cmRemoveRowGroup(cm, iter)
	}

	// If we are splitting at the first child remove the
	// table-row-group from the cellmap as well
	if child == c.frame(f).FirstChild {
		c.cmRemoveRowGroup(cm, f)
		c.splitAbstract(f, -1, pageBreak, forced)
		return
	}

	c.cmUpdateRowGroup(cm, f, c.frame(child).PrevSibling)
	c.splitAbstract(f, child, pageBreak, forced)
}

func containsFrame(list []int32, f int32) bool {
	if f < 0 {
		return false
	}
	for _, x := range list {
		if x == f {
			return true
		}
	}
	return false
}
