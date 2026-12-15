// This file exports the layout state the render package reads: the text of a
// frame, the parent table and its cellmap (for collapsed borders).

package layout

import "github.com/onpaysb/dompdf-go/frame"

// Text is FrameDecorator\Text::get_text: the frame's text.
func (c *Context) Text(f int32) string { return c.getText(f) }

// FindParentTable is Table::find_parent_table (-1 when there is none).
func (c *Context) FindParentTable(f int32) int32 { return findParentTable(c, f) }

// IsBlockDecorator reports whether a frame is `instanceof FrameDecorator\Block`.
func IsBlockDecorator(d frame.Decorator) bool { return isBlockDecorator(d) }

// LineBoxGeometry is the public geometry of a LineBox.
type LineBoxGeometry struct {
	Y, W, H, Left, Right float64
}

// LineBoxes returns a block frame's line boxes (FrameDecorator\Block::get_line_boxes).
func (c *Context) LineBoxes(f int32) []LineBoxGeometry {
	var out []LineBoxGeometry
	for _, l := range c.lineBoxes(f) {
		out = append(out, LineBoxGeometry{Y: l.y, W: l.w, H: l.h, Left: l.left, Right: l.right})
	}
	return out
}

// Cellmap is a read view of a table's Cellmap, as the TableCell renderer uses
// it.
type Cellmap struct {
	cm *cellmap
	c  *Context
}

// CellBorder is a Cellmap border spec.
type CellBorder struct {
	Width float64
	Style string
	Color any
}

// Cellmap returns the cellmap of a table frame.
func (c *Context) Cellmap(table int32) *Cellmap {
	return &Cellmap{cm: c.tableData(table).cm, c: c}
}

// SpannedCells is Cellmap::get_spanned_cells: the frame's columns and rows,
// ok false when the frame is not in the cellmap (PHP's null).
func (m *Cellmap) SpannedCells(f int32) (columns, rows []int, ok bool) {
	fi, ok := m.cm.frames[f]
	if !ok {
		return nil, nil, false
	}
	return fi.columns.each(), fi.rows.each(), true
}

// FirstSpannedRow is $cells["rows"][0].
func (m *Cellmap) FirstSpannedRow(f int32) (int, bool) {
	fi, ok := m.cm.frames[f]
	if !ok {
		return 0, false
	}
	return fi.rows.first()
}

// FirstSpannedColumn is $cells["columns"][0].
func (m *Cellmap) FirstSpannedColumn(f int32) (int, bool) {
	fi, ok := m.cm.frames[f]
	if !ok {
		return 0, false
	}
	return fi.columns.first()
}

// NumRows is Cellmap::get_num_rows.
func (m *Cellmap) NumRows() int { return m.cm.numRows }

// NumCols is Cellmap::get_num_cols.
func (m *Cellmap) NumCols() int { return m.cm.numCols }

// Row is Cellmap::get_row (the row is created when missing); a null height is
// 0.
func (m *Cellmap) Row(i int) (y, height float64) {
	r := m.cm.rowAt(i)
	if r.height != nil {
		height = *r.height
	}
	return r.y, height
}

// Column is Cellmap::get_column (created when missing); a null used width is
// 0.
func (m *Cellmap) Column(j int) (x, usedWidth float64) {
	col := m.cm.column(j)
	if col.usedWidth != nil {
		usedWidth = *col.usedWidth
	}
	return col.x, usedWidth
}

// BorderProperties is Cellmap::get_border_properties: top, right, bottom and
// left (missing borders are stored as width 0, solid, black).
func (m *Cellmap) BorderProperties(i, j int) [4]CellBorder {
	conv := func(b *cmBorder) CellBorder { return CellBorder{Width: b.width, Style: b.style, Color: b.color} }
	return [4]CellBorder{
		conv(m.cm.border(i, j, true)),
		conv(m.cm.border(i, j+1, false)),
		conv(m.cm.border(i+1, j, true)),
		conv(m.cm.border(i, j, false)),
	}
}
