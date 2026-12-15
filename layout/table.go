// This file ports FrameDecorator/Table.php's reflow-time table fix-up
// (normalize, normalizeRowGroup and normalizeRow: the anonymous tbody/tr/td
// boxes) and stubs the table reflowers, whose cellmap layout is M11.

package layout

import (
	"github.com/onpaysb/dompdf-go/frame"
)

// tableReflow is FrameReflower\Table::reflow up to the cellmap work (M11):
// the structural fix-up runs, table layout itself does not yet.
func (c *Context) tableReflow(f int32, _ BlockFrame) {
	if c.frame(f).Decorator == frameDecTable {
		c.tableNormalize(f)
	}
	// Cellmap column widths, row heights and cell positions are M11.
}

// tableNormalize is FrameDecorator\Table::normalize.
func (c *Context) tableNormalize(f int32) {
	columnCaption := []string{"table-column-group", "table-column", "table-caption"}
	children := c.childrenOf(f)
	tbody := int32(-1)

	for _, child := range children {
		display := strProp(c.styleOf(child), "display")

		if containsStr(tableRowGroups, display) {
			// Reset anonymous tbody
			tbody = -1

			// Add headers and footers
			// (kept on the decorator for the repeated headers of M11)
			continue
		}

		if containsStr(columnCaption, display) {
			continue
		}

		// Remove empty text nodes between valid children
		if c.tableIsEmptyTextNode(child) {
			c.Tree.RemoveChild(f, child, true)
			continue
		}

		// Catch consecutive misplaced frames within a single anonymous group
		if tbody < 0 {
			tbody = c.Tree.CreateAnonymousChild(f, "tbody", "table-row-group")
			c.Tree.InsertChildBefore(f, tbody, child, true)
		}

		c.Tree.AppendChild(tbody, child, true)
	}

	// Handle empty table: Make sure there is at least one row group
	if c.frame(f).FirstChild < 0 {
		tbody := c.Tree.CreateAnonymousChild(f, "tbody", "table-row-group")
		c.Tree.AppendChild(f, tbody, true)
	}

	for _, child := range c.childrenOf(f) {
		display := strProp(c.styleOf(child), "display")

		if containsStr(tableRowGroups, display) {
			c.tableNormalizeRowGroup(f, child)
		}
	}
}

// tableNormalizeRowGroup is FrameDecorator\Table::normalizeRowGroup.
func (c *Context) tableNormalizeRowGroup(f int32, frame int32) {
	children := c.childrenOf(frame)
	tr := int32(-1)

	for _, child := range children {
		display := strProp(c.styleOf(child), "display")

		if display == "table-row" {
			// Reset anonymous tr
			tr = -1
			continue
		}

		// Remove empty text nodes between valid children
		if c.tableIsEmptyTextNode(child) {
			c.Tree.RemoveChild(frame, child, true)
			continue
		}

		// Catch consecutive misplaced frames within a single anonymous row
		if tr < 0 {
			tr = c.Tree.CreateAnonymousChild(frame, "tr", "table-row")
			c.Tree.InsertChildBefore(frame, tr, child, true)
		}

		c.Tree.AppendChild(tr, child, true)
	}

	// Handle empty row group: Make sure there is at least one row
	if c.frame(frame).FirstChild < 0 {
		tr := c.Tree.CreateAnonymousChild(frame, "tr", "table-row")
		c.Tree.AppendChild(frame, tr, true)
	}

	for _, child := range c.childrenOf(frame) {
		c.tableNormalizeRow(f, child)
	}
}

// tableNormalizeRow is FrameDecorator\Table::normalizeRow.
func (c *Context) tableNormalizeRow(f int32, frame int32) {
	children := c.childrenOf(frame)
	td := int32(-1)

	for _, child := range children {
		display := strProp(c.styleOf(child), "display")

		if display == "table-cell" {
			// Reset anonymous td
			td = -1
			continue
		}

		// Remove empty text nodes between valid children
		if c.tableIsEmptyTextNode(child) {
			c.Tree.RemoveChild(frame, child, true)
			continue
		}

		// Catch consecutive misplaced frames within a single anonymous cell
		if td < 0 {
			td = c.Tree.CreateAnonymousChild(frame, "td", "table-cell")
			c.Tree.InsertChildBefore(frame, td, child, true)
		}

		c.Tree.AppendChild(td, child, true)
	}

	// Handle empty row: Make sure there is at least one cell
	if c.frame(frame).FirstChild < 0 {
		td := c.Tree.CreateAnonymousChild(frame, "td", "table-cell")
		c.Tree.AppendChild(frame, td, true)
	}
}

// tableIsEmptyTextNode is Table::isEmptyTextNode: text nodes between valid
// table children that only contain collapsible white space.
func (c *Context) tableIsEmptyTextNode(f int32) bool {
	validChildOrNull := func(fr int32) bool {
		if fr < 0 {
			return true
		}
		return containsStr(tableInternalTypes, strProp(c.styleOf(fr), "display"))
	}

	if c.frame(f).Decorator != frame.DecoratorText ||
		c.frame(f).IsPre() ||
		!isCollapsibleWhitespaceOnly(c.getText(f)) ||
		!validChildOrNull(c.frame(f).PrevSibling) ||
		!validChildOrNull(c.frame(f).NextSibling) {
		return false
	}
	return true
}

// isCollapsibleWhitespaceOnly is the `^[^\S\xA0\x{202F}\x{2007}]*$` match of
// Table::isEmptyTextNode's white-space pattern.
func isCollapsibleWhitespaceOnly(s string) bool {
	for _, r := range s {
		if !isPatternSpaceNoNbsp(r) {
			return false
		}
	}
	return true
}

// tableMinMaxContentWidth is FrameReflower\Table::get_min_max_content_width
// (the cellmap is M11; a placeholder keeps the min/max machinery running).
func (c *Context) tableMinMaxContentWidth(f int32) (float64, float64) {
	return c.minMaxChildWidth(f)
}

// tableInternalTypes is Style::TABLE_INTERNAL_TYPES.
var tableInternalTypes = []string{
	"table-row-group",
	"table-header-group",
	"table-footer-group",
	"table-row",
	"table-cell",
	"table-column-group",
	"table-column",
	"table-caption",
}
