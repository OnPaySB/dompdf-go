// This file ports FrameReflower/Page.php (the reflow driver: apply_page_style
// and the per-page loop of reflow) and FrameDecorator/Page.php's page break
// logic (check_forced_page_break, check_page_break, _page_break_allowed,
// hasGap) and floating frame registry. Rendering, callbacks and dispose run
// outside this driver (M12/M13); OnRender observes each page at the point
// where dompdf renders it.

package layout

// Reflow runs the document reflow, from the root page frame as
// Dompdf::render()'s $root->reflow() does (LineBox's statics are reset by New).
func (c *Context) Reflow() {
	c.reflow(c.Tree.Root, -1)
}

// isFull is Page::is_full.
func (c *Context) isFull() bool { return c.pageFull }

// nextPage is Page::next_page (the renderer's new_page is a canvas call).
func (c *Context) nextPage() {
	c.floatingFrames = nil
	if c.OnNewPage != nil {
		c.OnNewPage()
	}
	c.pageFull = false
}

// calculateBottomPageEdge is Page::calculate_bottom_page_edge.
func (c *Context) calculateBottomPageEdge(root int32) {
	cb, _ := c.containingBlock(root)
	style := c.styleOf(root)
	marginBottom := phpFloat(style.LengthInPt(stGet(style, "margin_bottom"), &cb[3]))

	c.bottomPageEdge = cb[3] - marginBottom
	c.bottomPageSet = true
}

// applyPageStyle is Page::apply_page_style.
func (c *Context) applyPageStyle(root int32, pageNumber int) {
	// http://www.w3.org/TR/CSS21/page.html#page-selectors
	if len(c.pageStyles) > 1 {
		odd := pageNumber%2 == 1
		first := pageNumber == 1

		st := c.pageStyles["base"].Clone()

		// FIXME RTL
		if odd {
			if ps := c.pageStyles[":right"]; ps != nil {
				st.Merge(ps)
			}
		}
		if odd {
			if ps := c.pageStyles[":odd"]; ps != nil {
				st.Merge(ps)
			}
		}
		if !odd {
			if ps := c.pageStyles[":left"]; ps != nil {
				st.Merge(ps)
			}
		}
		if !odd {
			if ps := c.pageStyles[":even"]; ps != nil {
				st.Merge(ps)
			}
		}
		if first {
			if ps := c.pageStyles[":first"]; ps != nil {
				st.Merge(ps)
			}
		}

		c.frame(root).SetStyle(st)
	}

	c.calculateBottomPageEdge(root)
}

// pageReflow is FrameReflower\Page::reflow: the paged layout driver. The
// render step calls OnRender with each page's root child after its reflow;
// returning false stops the driver there. Frame disposal after each page is
// deferred to M12 (it frees the rendered frames only).
func (c *Context) pageReflow(root int32, _ BlockFrame) {
	child := c.frame(root).FirstChild
	var fixedChildren []int32
	prevChild := int32(-1)
	currentPage := 0

	// Only if it's the first page, we save the nodes with a fixed position
	if child >= 0 {
		for _, onechild := range c.childrenOf(child) {
			if strProp(c.styleOf(onechild), "position") == "fixed" {
				fixedChildren = append(fixedChildren, c.deepCopy(onechild))
				c.Tree.RemoveChild(child, onechild, true)
			}
		}
		reverseInt32(fixedChildren)
	}

	for child >= 0 {
		c.applyPageStyle(root, currentPage+1)

		style := c.styleOf(root)
		cb, _ := c.containingBlock(root)

		// Pages are only concerned with margins
		left := phpFloat(style.LengthInPt(stGet(style, "margin_left"), &cb[2]))
		right := phpFloat(style.LengthInPt(stGet(style, "margin_right"), &cb[2]))
		top := phpFloat(style.LengthInPt(stGet(style, "margin_top"), &cb[3]))
		bottom := phpFloat(style.LengthInPt(stGet(style, "margin_bottom"), &cb[3]))

		contentX := cb[0] + left
		contentY := cb[1] + top
		contentWidth := cb[2] - left - right
		contentHeight := cb[3] - top - bottom

		c.frame(child).SetContainingBlock(&contentX, &contentY, &contentWidth, &contentHeight)

		// Insert a copy of each node which have a fixed position
		for _, fixedChild := range fixedChildren {
			c.Tree.PrependChild(child, c.deepCopy(fixedChild), true)
		}

		// Check for begin reflow callback (none registered)

		c.reflow(child, -1)
		nextChild := c.frame(child).NextSibling

		// Check for begin render callback (none registered)

		// Render the page
		if c.OnRender != nil && !c.OnRender(child) {
			return
		}

		if nextChild >= 0 {
			c.nextPage()
		}

		// Wait to dispose of all frames on the previous page
		// so callback will have access to them
		if prevChild >= 0 {
			c.dispose(prevChild)
		}
		prevChild = child
		child = nextChild
		currentPage++
	}

	if prevChild >= 0 {
		c.dispose(prevChild)
	}
}

// dispose is Frame::dispose(true): remove the frame and its subtree from the
// tree.
func (c *Context) dispose(f int32) {
	if p := c.parentOf(f); p >= 0 {
		c.Tree.RemoveChild(p, f, true)
	}
}

// checkForcedPageBreak is Page::check_forced_page_break.
func (c *Context) checkForcedPageBreak(f int32) bool {
	// Skip check if page is already split and for the body
	if c.pageFull || c.Tree.Doc.Nodes[c.frame(f).Node].Name == "body" {
		return false
	}

	// If the frame is fixed-position or has a fixed-position parent
	// ignore the forced page break
	if c.frame(f).IsAbsolute() {
		return false
	}
	p := c.parentOf(f)
	for p >= 0 {
		if strProp(c.styleOf(p), "position") == "fixed" {
			return false
		}
		p = c.parentOf(p)
	}

	pageBreaks := []string{"always", "left", "right"}
	style := c.styleOf(f)

	if (c.frame(f).IsBlockLevel() || strProp(style, "display") == "table-row") &&
		containsStr(pageBreaks, strProp(style, "page_break_before")) {
		// Prevent cascading splits
		c.split(f, -1, true, true)
		setStr(style, "page_break_before", "auto")
		c.pageFull = true
		c.frame(f).AlreadyPushed = true

		return true
	}

	// Find the preceding block-level sibling (or table row). Inline
	// elements are treated as if wrapped in an anonymous block container
	// here. See https://www.w3.org/TR/CSS21/visuren.html#anonymous-block-level
	prev := c.frame(f).PrevSibling
	for prev >= 0 && ((c.frame(prev).IsTextNode() && c.Tree.Doc.Nodes[c.frame(prev).Node].Data == "") ||
		c.Tree.Doc.Nodes[c.frame(prev).Node].Name == "bullet") {
		prev = c.frame(prev).PrevSibling
	}

	if prev >= 0 && (c.frame(prev).IsBlockLevel() || strProp(c.styleOf(prev), "display") == "table-row") &&
		!c.frame(prev).IsAbsolute() {
		if containsStr(pageBreaks, strProp(c.styleOf(prev), "page_break_after")) {
			// Prevent cascading splits
			c.split(f, -1, true, true)
			setStr(c.styleOf(prev), "page_break_after", "auto")
			c.pageFull = true
			c.frame(f).AlreadyPushed = true

			return true
		}

		prevLastChild := c.frame(prev).LastChild
		for prevLastChild >= 0 && ((c.frame(prevLastChild).IsTextNode() && c.Tree.Doc.Nodes[c.frame(prevLastChild).Node].Data == "") ||
			c.Tree.Doc.Nodes[c.frame(prevLastChild).Node].Name == "bullet") {
			prevLastChild = c.frame(prevLastChild).PrevSibling
		}

		if prevLastChild >= 0 && c.frame(prevLastChild).IsBlockLevel() &&
			containsStr(pageBreaks, strProp(c.styleOf(prevLastChild), "page_break_after")) {
			c.split(f, -1, true, true)
			setStr(c.styleOf(prevLastChild), "page_break_after", "auto")
			c.pageFull = true
			c.frame(f).AlreadyPushed = true

			return true
		}
	}

	return false
}

// hasGap is Page::has_gap.
func (c *Context) hasGap(childPos float64, f int32) bool {
	style := c.styleOf(f)
	cbw, _ := c.frame(f).GetContainingBlock(2)
	px, _ := c.frame(f).GetPosition(1)
	contentEdge := px + phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_top"),
		stGet(style, "border_top_width"),
		stGet(style, "padding_top"),
	}, &cbw))

	return lengthGreater(childPos, contentEdge) &&
		lengthLessOrEqual(contentEdge, c.bottomPageEdge)
}

// pageBreakAllowed is Page::_page_break_allowed.
func (c *Context) pageBreakAllowed(f int32) bool {
	display := strProp(c.styleOf(f), "display")

	// Block Frames (1):
	if c.frame(f).IsBlockLevel() || display == "-dompdf-image" {

		// Avoid breaks within table-cells
		tableExtra := 0
		if display == "table" {
			tableExtra = 1
		}
		if c.inTable > tableExtra {
			return false
		}

		// Rule A
		if strProp(c.styleOf(f), "page_break_before") == "avoid" {
			return false
		}

		// Find the preceding block-level sibling. Inline elements are
		// treated as if wrapped in an anonymous block container here. See
		// https://www.w3.org/TR/CSS21/visuren.html#anonymous-block-level
		prev := c.frame(f).PrevSibling
		for prev >= 0 && ((c.frame(prev).IsTextNode() && c.Tree.Doc.Nodes[c.frame(prev).Node].Data == "") ||
			c.Tree.Doc.Nodes[c.frame(prev).Node].Name == "bullet") {
			prev = c.frame(prev).PrevSibling
		}

		// Does the previous element allow a page break after?
		if prev >= 0 && (c.frame(prev).IsBlockLevel() || strProp(c.styleOf(prev), "display") == "-dompdf-image") &&
			strProp(c.styleOf(prev), "page_break_after") == "avoid" {
			return false
		}

		// Rules B & D
		parent := c.parentOf(f)
		p := parent
		for p >= 0 {
			if strProp(c.styleOf(p), "page_break_inside") == "avoid" {
				return false
			}
			p = c.findBlockParent(p)
		}

		// To prevent cascading page breaks when a top-level element has
		// page-break-inside: avoid, ensure that at least one frame is
		// on the page before splitting.
		if parent >= 0 && c.Tree.Doc.Nodes[c.frame(parent).Node].Name == "body" && prev < 0 {
			// We are the body's first child
			return false
		}

		// Check for a possible type (3) break
		fy, _ := c.frame(f).GetPosition(1)
		if prev < 0 && parent >= 0 && !c.hasGap(fy, parent) {
			// First block-level frame, no gap
			return false
		}

		// block: break allowed
		return true

	} // Inline frames (2):
	if c.frame(f).IsInlineLevel() {

		// Avoid breaks within table-cells
		if c.inTable != 0 {
			return false
		}

		// Rule C
		blockParent := c.findBlockParent(f)
		parentStyle := c.styleOf(blockParent)
		line := c.lineBox(blockParent)
		lineCount := len(c.lineBoxes(blockParent))
		lineNumber := lineCount
		if c.frame(f).ContainingLine >= 0 && line.isEmpty() {
			lineNumber = lineCount - 1
		}

		// The line number of the frame can be less than the current
		// number of line boxes, in case we are backtracking. As long as
		// we are not checking for widows yet, just checking against the
		// number of line boxes is sufficient in most cases, though.
		if float64(lineNumber) <= phpFloat(stGet(parentStyle, "orphans")) {
			return false
		}

		// FIXME: Checking widows is tricky without having laid out the
		// remaining line boxes.  Just ignore it for now...

		// Rule D
		p := blockParent
		for p >= 0 {
			if strProp(c.styleOf(p), "page_break_inside") == "avoid" {
				return false
			}
			p = c.findBlockParent(p)
		}

		// To prevent cascading page breaks when a top-level element has
		// page-break-inside: avoid, ensure that at least one frame with
		// some content is on the page before splitting.
		prev := c.frame(f).PrevSibling
		for prev >= 0 && c.frame(prev).IsTextNode() && trimPHP(c.Tree.Doc.Nodes[c.frame(prev).Node].Data) == "" {
			prev = c.frame(prev).PrevSibling
		}

		if c.Tree.Doc.Nodes[c.frame(blockParent).Node].Name == "body" && prev < 0 {
			// We are the body's first child
			return false
		}

		// inline: break allowed
		return true

	} // Table-rows
	if display == "table-row" {

		// If this is a nested table, prevent the page from breaking
		if c.inTable > 1 {
			return false
		}

		// Rule A (table row)
		if strProp(c.styleOf(f), "page_break_before") == "avoid" {
			return false
		}

		// Find the preceding row
		prev := c.frame(f).PrevSibling

		if prev < 0 {
			prevGroup := int32(-1)
			if p := c.parentOf(f); p >= 0 {
				prevGroup = c.frame(p).PrevSibling
			}
			if prevGroup >= 0 && containsStr(tableRowGroups, strProp(c.styleOf(prevGroup), "display")) {
				prev = c.frame(prevGroup).LastChild
			}
		}

		// Check if a page break is allowed after the preceding row
		if prev >= 0 && strProp(c.styleOf(prev), "page_break_after") == "avoid" {
			return false
		}

		// Avoid breaking before the first row of a table
		if prev < 0 {
			return false
		}

		// Rule B (table row)
		// Check if the page_break_inside property is not 'avoid'
		// for the parent table or any of its ancestors
		table := findParentTable(c, f)
		if table < 0 {
			panic("Parent table not found for table row")
		}

		p := table
		for p >= 0 {
			if strProp(c.styleOf(p), "page_break_inside") == "avoid" {
				return false
			}
			p = c.findBlockParent(p)
		}

		// table-row: break allowed
		return true
	}

	if containsStr(tableRowGroups, display) {
		// Disallow breaks at row-groups: only split at row boundaries
		return false
	}
	return false
}

// checkPageBreak is Page::check_page_break.
func (c *Context) checkPageBreak(f int32) bool {
	if c.pageFull || c.frame(f).AlreadyPushed ||
		// Never check for breaks on empty text nodes
		(c.frame(f).IsTextNode() && c.Tree.Doc.Nodes[c.frame(f).Node].Data == "") {
		return false
	}

	p := f
	for p >= 0 {
		display := strProp(c.styleOf(p), "display")
		if display == "table-row" {
			if c.frame(p).AlreadyPushed {
				return false
			}
		}
		p = c.parentOf(p)
	}

	// If the frame is absolute or fixed it shouldn't break
	p = f
	for p >= 0 {
		if c.frame(p).IsAbsolute() {
			return false
		}
		p = c.parentOf(p)
	}

	marginHeight := c.marginHeight(f)

	// Determine the frame's maximum y value
	fy, _ := c.frame(f).GetPosition(1)
	maxY := fy + marginHeight

	// If a split is to occur here, then the bottom margins & paddings of all
	// parents of $frame must fit on the page as well:
	p = c.parentOf(f)
	for p >= 0 && p != c.Tree.Root {
		cbw, _ := c.frame(p).GetContainingBlock(2)
		maxY += phpFloat(c.styleOf(p).ComputedBottomSpacing(cbw))
		p = c.parentOf(p)
	}

	// Check if $frame flows off the page
	if lengthLessOrEqual(maxY, c.bottomPageEdge) {
		// no: do nothing
		return false
	}

	// yes: determine page break location
	iter := f
	flg := false
	pushedFlg := false

	inTable := c.inTable

	for iter >= 0 {
		if iter == c.Tree.Root {
			// We've reached the root in our search.  Just split at $frame.
			break
		}

		if c.frame(iter).AlreadyPushed {
			pushedFlg = true
		} else if c.pageBreakAllowed(iter) {
			// break allowed, splitting.
			c.split(iter, -1, true, false)
			c.pageFull = true
			c.inTable = inTable
			c.frame(iter).AlreadyPushed = true
			c.frame(f).AlreadyPushed = true

			return true
		}

		if !flg {
			if next := c.frame(iter).LastChild; next >= 0 {
				// following last child.
				if c.frame(next).IsTable() {
					c.inTable++
				}

				iter = next
				pushedFlg = false
				continue
			}
		}

		if pushedFlg {
			// The frame was already pushed, avoid breaking on a previous page
			break
		}

		next := c.frame(iter).PrevSibling
		// Skip empty text nodes
		for next >= 0 && c.frame(next).IsTextNode() && c.Tree.Doc.Nodes[c.frame(next).Node].Data == "" {
			next = c.frame(next).PrevSibling
		}

		if next >= 0 {
			// following prev sibling.
			if c.frame(next).IsTable() && !c.frame(iter).IsTable() {
				c.inTable++
			} else if !c.frame(next).IsTable() && c.frame(iter).IsTable() {
				c.inTable--
			}

			iter = next
			flg = false
			continue
		}

		if next := c.parentOf(iter); next >= 0 {
			// following parent.
			if c.frame(iter).IsTable() {
				c.inTable--
			}

			iter = next
			flg = true
			continue
		}

		break
	}

	c.inTable = inTable

	// No valid page break found.  Just break at $frame.

	// If we are in a table, backtrack to the nearest top-level table row
	if c.inTable != 0 {
		iter = f
		for iter >= 0 && strProp(c.styleOf(iter), "display") != "table-row" &&
			strProp(c.styleOf(iter), "display") != "table-row-group" && !c.frame(iter).AlreadyPushed {
			iter = c.parentOf(iter)
		}

		if iter >= 0 {
			c.split(iter, -1, true, false)
			c.frame(iter).AlreadyPushed = true
		} else {
			return false
		}
	} else {
		c.split(f, -1, true, false)
	}

	c.pageFull = true
	c.frame(f).AlreadyPushed = true

	return true
}

// tableRowGroups is FrameDecorator\Table::ROW_GROUPS.
var tableRowGroups = []string{"table-row-group", "table-header-group", "table-footer-group"}

// findParentTable is Table::find_parent_table (-1 when there is none).
func findParentTable(c *Context, f int32) int32 {
	p := c.parentOf(f)
	for p >= 0 {
		if c.frame(p).IsTable() {
			return p
		}
		p = c.parentOf(p)
	}
	return -1
}

// reverseInt32 reverses a slice in place (array_reverse).
func reverseInt32(s []int32) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}
