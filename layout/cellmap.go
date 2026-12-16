// This file ports Cellmap.php: the table grid that maps cells to rows and
// columns, collects column width constraints, resolves collapsed borders and
// tracks row heights. PHP's arrays are ordered maps, and several results
// depend on that order (the column x positions, the frame iteration of
// calculate_column_widths), so the columns, rows and frames keep their
// insertion order here.

package layout

import (
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/frame"
)

// borderStyleScore is Cellmap::BORDER_STYLE_SCORE.
var borderStyleScore = map[string]int{
	"double": 8,
	"solid":  7,
	"dashed": 6,
	"dotted": 5,
	"ridge":  4,
	"outset": 3,
	"groove": 2,
	"inset":  1,
	"none":   0,
}

// cmColumn is a Cellmap column entry. usedWidth is nil until set (PHP null).
type cmColumn struct {
	x         float64
	minWidth  float64
	maxWidth  float64
	usedWidth *float64
	absolute  float64
	percent   float64
	auto      bool
}

// cmRow is a Cellmap row entry. height is nil until set (PHP null).
type cmRow struct {
	y           float64
	firstColumn int
	height      *float64
}

// cmBorder is a border spec: the width, style and color of one side.
type cmBorder struct {
	width float64
	style string
	color any
	set   bool
}

type cmBorderKey struct {
	i, j       int
	horizontal bool
}

// intList is a PHP list of ints that can lose elements to unset() without
// being reindexed: index 0 may be gone after remove_row.
type intList struct {
	vals  []int
	alive []bool
}

func newIntList(vals []int) intList {
	alive := make([]bool, len(vals))
	for i := range alive {
		alive[i] = true
	}
	return intList{vals: vals, alive: alive}
}

func (l *intList) push(v int) {
	l.vals = append(l.vals, v)
	l.alive = append(l.alive, true)
}

func (l *intList) count() int {
	n := 0
	for _, a := range l.alive {
		if a {
			n++
		}
	}
	return n
}

// first is $list[0]; ok is false when that key is unset.
func (l *intList) first() (int, bool) {
	if len(l.vals) == 0 || !l.alive[0] {
		return 0, false
	}
	return l.vals[0], true
}

// last is $list[count($list) - 1].
func (l *intList) last() (int, bool) {
	i := l.count() - 1
	if i < 0 || i >= len(l.vals) || !l.alive[i] {
		return 0, false
	}
	return l.vals[i], true
}

func (l *intList) each() []int {
	out := make([]int, 0, len(l.vals))
	for i, v := range l.vals {
		if l.alive[i] {
			out = append(out, v)
		}
	}
	return out
}

// remove is the array_search + unset of remove_row.
func (l *intList) remove(v int) {
	for i, x := range l.vals {
		if l.alive[i] && x == v {
			l.alive[i] = false
			return
		}
	}
}

// cmFrame is a Cellmap::$_frames entry.
type cmFrame struct {
	columns intList
	rows    intList
	frame   int32
}

// cellmap is Cellmap.
type cellmap struct {
	table   int32
	numRows int
	numCols int
	cells   map[[2]int]int32

	colKeys []int
	columns map[int]*cmColumn

	rowKeys []int
	rows    map[int]*cmRow

	borders map[cmBorderKey]*cmBorder

	frameKeys []int32
	frames    map[int32]*cmFrame

	col, row int

	columnsLocked bool
	fixedLayout   bool
}

func newCellmap(table int32) *cellmap {
	cm := &cellmap{table: table}
	cm.reset()
	return cm
}

// reset is Cellmap::reset.
func (cm *cellmap) reset() {
	cm.numRows = 0
	cm.numCols = 0
	cm.cells = map[[2]int]int32{}
	cm.frameKeys = nil
	cm.frames = map[int32]*cmFrame{}
	if !cm.columnsLocked {
		cm.colKeys = nil
		cm.columns = map[int]*cmColumn{}
	}
	cm.rowKeys = nil
	cm.rows = map[int]*cmRow{}
	cm.borders = map[cmBorderKey]*cmBorder{}
	cm.col, cm.row = 0, 0
}

// setColumns is Cellmap::set_columns (the array is copied, as PHP assigns by
// value).
func (cm *cellmap) setColumns(keys []int, cols map[int]*cmColumn) {
	cm.colKeys = append([]int(nil), keys...)
	cm.columns = make(map[int]*cmColumn, len(cols))
	for k, c := range cols {
		cp := *c
		if c.usedWidth != nil {
			w := *c.usedWidth
			cp.usedWidth = &w
		}
		cm.columns[k] = &cp
	}
}

// column is Cellmap::get_column: the column, created when missing.
func (cm *cellmap) column(i int) *cmColumn {
	c, ok := cm.columns[i]
	if !ok {
		c = &cmColumn{auto: true}
		cm.columns[i] = c
		cm.colKeys = append(cm.colKeys, i)
	}
	return c
}

// rowAt is Cellmap::get_row: the row, created when missing.
func (cm *cellmap) rowAt(j int) *cmRow {
	r, ok := cm.rows[j]
	if !ok {
		r = &cmRow{}
		cm.rows[j] = r
		cm.rowKeys = append(cm.rowKeys, j)
	}
	return r
}

func (cm *cellmap) unsetRow(j int) {
	if _, ok := cm.rows[j]; !ok {
		return
	}
	delete(cm.rows, j)
	for i, k := range cm.rowKeys {
		if k == j {
			cm.rowKeys = append(cm.rowKeys[:i], cm.rowKeys[i+1:]...)
			break
		}
	}
}

// frameInfo returns the $_frames entry of a frame, creating it (at the end of
// the order) when create is set.
func (cm *cellmap) frameInfo(key int32, create bool) *cmFrame {
	fi, ok := cm.frames[key]
	if !ok && create {
		fi = &cmFrame{frame: -1}
		cm.frames[key] = fi
		cm.frameKeys = append(cm.frameKeys, key)
	}
	return fi
}

func (cm *cellmap) unsetFrame(key int32) {
	if _, ok := cm.frames[key]; !ok {
		return
	}
	delete(cm.frames, key)
	for i, k := range cm.frameKeys {
		if k == key {
			cm.frameKeys = append(cm.frameKeys[:i], cm.frameKeys[i+1:]...)
			break
		}
	}
}

// border is the read side of Cellmap::get_border: the stored spec, or the
// default one (width 0, solid, black), stored on first access as PHP does.
func (cm *cellmap) border(i, j int, horizontal bool) *cmBorder {
	k := cmBorderKey{i, j, horizontal}
	b, ok := cm.borders[k]
	if !ok {
		b = &cmBorder{width: 0, style: "solid", color: "black", set: true}
		cm.borders[k] = b
	}
	return b
}

// frameExists is Cellmap::frame_exists_in_cellmap.
func (cm *cellmap) frameExists(f int32) bool {
	_, ok := cm.frames[f]
	return ok
}

// framePosition is Cellmap::get_frame_position.
func (c *Context) cmFramePosition(cm *cellmap, f int32) (float64, float64) {
	fi, ok := cm.frames[f]
	if !ok {
		panic("Frame not found in cellmap")
	}
	tableX, _ := c.frame(cm.table).GetPosition(0)
	tableY, _ := c.frame(cm.table).GetPosition(1)

	col, cok := fi.columns.first()
	row, rok := fi.rows.first()

	x := tableX
	if column, ok := cm.columns[col]; cok && ok {
		x = tableX + column.x
	} else {
		c.warn("Frame not found in columns array.  Check your table layout for missing or extra TDs.")
	}
	y := tableY
	if r, ok := cm.rows[row]; rok && ok {
		y = tableY + r.y
	} else {
		c.warn("Frame not found in row array.  Check your table layout for missing or extra TDs.")
	}
	return x, y
}

// frameWidth is Cellmap::get_frame_width.
func (cm *cellmap) frameWidth(f int32) float64 {
	fi, ok := cm.frames[f]
	if !ok {
		panic("Frame not found in cellmap")
	}
	w := 0.0
	for _, i := range fi.columns.each() {
		if col, ok := cm.columns[i]; ok && col.usedWidth != nil {
			w += *col.usedWidth
		}
	}
	return w
}

// frameHeight is Cellmap::get_frame_height.
func (cm *cellmap) frameHeight(f int32) float64 {
	fi, ok := cm.frames[f]
	if !ok {
		panic("Frame not found in cellmap")
	}
	h := 0.0
	for _, i := range fi.rows.each() {
		r, ok := cm.rows[i]
		if !ok {
			panic("The row #" + strconv.Itoa(i) + " could not be found, please file an issue in the tracker with the HTML code")
		}
		if r.height != nil {
			h += *r.height
		}
	}
	return h
}

// setColumnWidth is Cellmap::set_column_width.
func (cm *cellmap) setColumnWidth(j int, width float64) {
	if cm.columnsLocked {
		return
	}
	col := cm.column(j)
	w := width
	col.usedWidth = &w
	next := cm.column(j + 1)
	next.x = col.x + width
}

// setRowHeight is Cellmap::set_row_height. A null height compares as false
// (PHP 8 compares null with a number as booleans), so any non-zero height
// replaces it.
func (cm *cellmap) setRowHeight(i int, height float64) {
	row := cm.rowAt(i)
	if row.height == nil {
		if height != 0 {
			h := height
			row.height = &h
		}
	} else if height > *row.height {
		*row.height = height
	}
	next := cm.rowAt(i + 1)
	rh := 0.0
	if row.height != nil {
		rh = *row.height
	}
	next.y = row.y + rh
}

// resolveBorder is Cellmap::resolve_border.
func (cm *cellmap) resolveBorder(i, j int, horizontal bool, spec cmBorder) {
	k := cmBorderKey{i, j, horizontal}
	border, ok := cm.borders[k]
	if !ok {
		s := spec
		s.set = true
		cm.borders[k] = &s
		return
	}

	nWidth, nStyle := spec.width, spec.style
	oWidth, oStyle := border.width, border.style

	// http://www.w3.org/TR/CSS21/tables.html#border-conflict-resolution
	if oStyle == "hidden" {
		return
	}

	// A style of `none` has lowest priority independent of its specified width here,
	// as its resolved width is always 0
	nScore, nok := borderStyleScore[nStyle]
	oScore, ook := borderStyleScore[oStyle]
	if nStyle == "hidden" || nWidth > oWidth ||
		(oWidth == nWidth && nok && ook && nScore > oScore) {
		s := spec
		s.set = true
		cm.borders[k] = &s
	}
}

// resolvedBorder is Cellmap::get_resolved_border: the widest border on each
// side of the frame's cells (top, right, bottom, left).
func (cm *cellmap) resolvedBorder(f int32) [4]cmBorder {
	fi := cm.frames[f]
	columns := fi.columns.each()
	rows := fi.rows.each()
	firstCol, _ := fi.columns.first()
	lastCol, _ := fi.columns.last()
	firstRow, _ := fi.rows.first()
	lastRow, _ := fi.rows.last()

	// A missing entry is PHP's null: it never replaces a border, and a null
	// maximum takes whatever comes next
	get := func(i, j int, h bool) *cmBorder { return cm.borders[cmBorderKey{i, j, h}] }
	pick := func(max, b *cmBorder) *cmBorder {
		if max == nil || (b != nil && b.width > max.width) {
			return b
		}
		return max
	}

	var maxTop, maxBottom, maxLeft, maxRight *cmBorder
	for _, col := range columns {
		maxTop = pick(maxTop, get(firstRow, col, true))
		maxBottom = pick(maxBottom, get(lastRow+1, col, true))
	}
	for _, row := range rows {
		maxLeft = pick(maxLeft, get(row, firstCol, false))
		maxRight = pick(maxRight, get(row, lastCol+1, false))
	}
	out := [4]cmBorder{}
	for i, b := range []*cmBorder{maxTop, maxRight, maxBottom, maxLeft} {
		if b != nil {
			out[i] = *b
		}
	}
	return out
}

// borderSpecs is Style::get_border_properties as Cellmap reads it.
func borderSpecs(c *Context, f int32) map[string]cmBorder {
	bp := c.styleOf(f).GetBorderProperties()
	out := make(map[string]cmBorder, 4)
	for side, p := range bp {
		st, _ := p["style"].(string)
		out[side] = cmBorder{width: phpFloat(p["width"]), style: st, color: p["color"]}
	}
	return out
}

// phpRange is PHP's range() over ints, which counts down when start > end.
func phpRange(start, end int) []int {
	var out []int
	if start <= end {
		for i := start; i <= end; i++ {
			out = append(out, i)
		}
	} else {
		for i := start; i >= end; i-- {
			out = append(out, i)
		}
	}
	return out
}

// spanAttr is max((int) $node->getAttribute(name), 1).
func (c *Context) spanAttr(f int32, name string) int {
	v := frame.PHPIntval(attrOf(c.Tree, c.frame(f).Node, name))
	if v < 1 {
		return 1
	}
	return v
}

// cmAddFrame is Cellmap::add_frame.
func (c *Context) cmAddFrame(cm *cellmap, f int32) {
	style := c.styleOf(f)
	display := strProp(style, "display")
	collapse := strProp(c.styleOf(cm.table), "border_collapse") == "collapse"

	// Recursively add the frames within the table, its row groups and rows
	if f == cm.table || display == "table-row" || containsStr(tableRowGroups, display) {
		startRow := cm.row

		for _, child := range c.childrenOf(f) {
			c.cmAddFrame(cm, child)
		}

		if display == "table-row" {
			cm.addRow()
		}

		numRows := cm.row - startRow - 1

		// Row groups always span across the entire table
		fi := cm.frameInfo(f, true)
		fi.columns = newIntList(phpRange(0, max(0, cm.numCols-1)))
		fi.rows = newIntList(phpRange(startRow, max(0, cm.row-1)))
		fi.frame = f

		if collapse {
			bp := borderSpecs(c, f)

			// Resolve vertical borders
			for i := 0; i < numRows+1; i++ {
				cm.resolveBorder(startRow+i, 0, false, bp["left"])
				cm.resolveBorder(startRow+i, cm.numCols, false, bp["right"])
			}

			// Resolve horizontal borders
			for j := 0; j < cm.numCols; j++ {
				cm.resolveBorder(startRow, j, true, bp["top"])
				cm.resolveBorder(cm.row, j, true, bp["bottom"])
			}

			if f == cm.table {
				// Clear borders because the cells are now using them. The
				// border width still needs to be set to half the resolved
				// width so that the table is positioned properly
				b := cm.resolvedBorder(f)
				setAny(style, "border_top_width", b[0].width/2)
				setAny(style, "border_right_width", b[1].width/2)
				setAny(style, "border_bottom_width", b[2].width/2)
				setAny(style, "border_left_width", b[3].width/2)
				setAny(style, "border_style", "none")
			}
		}

		if f != cm.table {
			// Clear borders for rows and row groups
			setAny(style, "border_width", 0.0)
			setAny(style, "border_style", "none")
		}

		if f == cm.table {
			// Distribute widths for cells spanning multiple columns
			c.cmCalculateColumnWidths(cm)
		}

		return
	}

	// Add the frame to the cellmap
	bp := borderSpecs(c, f)

	// Determine where this cell is going
	colspan := c.spanAttr(f, "colspan")
	rowspan := c.spanAttr(f, "rowspan")

	// Find the next available column (fix by Ciro Mondueri)
	ac := cm.col
	for {
		if _, ok := cm.cells[[2]int{cm.row, ac}]; !ok {
			break
		}
		ac++
	}
	cm.col = ac

	fi := cm.frameInfo(f, true)

	// Rows:
	for i := 0; i < rowspan; i++ {
		row := cm.row + i
		fi.rows.push(row)

		for j := 0; j < colspan; j++ {
			cm.cells[[2]int{row, cm.col + j}] = f
		}

		if collapse {
			// Resolve vertical borders
			cm.resolveBorder(row, cm.col, false, bp["left"])
			cm.resolveBorder(row, cm.col+colspan, false, bp["right"])
		}
	}

	// Columns:
	for j := 0; j < colspan; j++ {
		col := cm.col + j
		fi.columns.push(col)

		if collapse {
			// Resolve horizontal borders
			cm.resolveBorder(cm.row, col, true, bp["top"])
			cm.resolveBorder(cm.row+rowspan, col, true, bp["bottom"])
		}
	}

	fi.frame = f

	// Handle seperated border model
	cm.col += colspan
	if cm.col > cm.numCols {
		cm.numCols = cm.col
	}
}

// cmCalculateColumnWidths is Cellmap::calculate_column_widths.
func (c *Context) cmCalculateColumnWidths(cm *cellmap) {
	tableStyle := c.styleOf(cm.table)
	collapse := strProp(tableStyle, "border_collapse") == "collapse"

	var vSpacing, hSpacing float64
	if !collapse {
		sp, _ := stGet(tableStyle, "border_spacing").([2]float64)
		vSpacing = sp[1] / 2
		hSpacing = sp[0] / 2
	}

	// $var persists across iterations in PHP; with $val reset to null it has
	// no effect, so only the current cell's choice matters
	for _, key := range append([]int32(nil), cm.frameKeys...) {
		fi, ok := cm.frames[key]
		if !ok {
			continue
		}
		f := fi.frame
		style := c.styleOf(f)
		if strProp(style, "display") != "table-cell" {
			continue
		}

		if collapse {
			b := cm.resolvedBorder(f)
			setAny(style, "border_top_width", b[0].width/2)
			setAny(style, "border_top_style", b[0].style)
			setAny(style, "border_top_color", b[0].color)
			setAny(style, "border_right_width", b[1].width/2)
			setAny(style, "border_right_style", b[1].style)
			setAny(style, "border_right_color", b[1].color)
			setAny(style, "border_bottom_width", b[2].width/2)
			setAny(style, "border_bottom_style", b[2].style)
			setAny(style, "border_bottom_color", b[2].color)
			setAny(style, "border_left_width", b[3].width/2)
			setAny(style, "border_left_style", b[3].style)
			setAny(style, "border_left_color", b[3].color)
			setAny(style, "margin", 0.0)
		} else {
			// Border spacing is effectively a margin between cells
			setAny(style, "margin_top", vSpacing)
			setAny(style, "margin_bottom", vSpacing)
			setAny(style, "margin_left", hSpacing)
			setAny(style, "margin_right", hSpacing)
		}

		if cm.columnsLocked {
			continue
		}

		// For `table-layout: fixed`, only the first row is considered
		if cm.fixedLayout {
			inFirst := false
			for _, r := range fi.rows.each() {
				if r == 0 {
					inFirst = true
					break
				}
			}
			if !inFirst {
				continue
			}
		}

		colspan := c.spanAttr(f, "colspan")
		firstCol, _ := fi.columns.first()

		var frameMin, frameMax float64
		if cm.fixedLayout {
			frameMin, frameMax = 0, 10e-10
		} else {
			frameMin, frameMax = c.getMinMaxWidth(f)
		}

		width := stGet(style, "width")

		// Resolve the frame's width
		varName := ""
		val := 0.0
		if isPercent(width) && colspan == 1 {
			varName = "percent"
			w, _ := width.(string)
			val = phpFloatString(strings.TrimRight(w, "% "))
		} else if width != "auto" && colspan == 1 {
			varName = "absolute"
			val = frameMin
		}

		min, max := 0.0, 0.0
		for cs := 0; cs < colspan; cs++ {
			// Resolve the frame's width(s) with other cells
			col := cm.column(firstCol + cs)

			// Note: $var is either 'percent' or 'absolute'.  We compare the
			// requested percentage or absolute values with the existing widths
			// and adjust accordingly.
			switch varName {
			case "percent":
				if val > col.percent {
					col.percent = val
					col.auto = false
				}
			case "absolute":
				if val > col.absolute {
					col.absolute = val
					col.auto = false
				}
			}

			min += col.minWidth
			max += col.maxWidth
		}

		if frameMin > min && colspan == 1 {
			// The frame needs more space.  Expand each sub-column
			// FIXME try to avoid putting this dummy value when table-layout:fixed
			inc := frameMin - min
			if cm.fixedLayout {
				inc = 10e-10
			}
			for cc := 0; cc < colspan; cc++ {
				col := cm.column(firstCol + cc)
				col.minWidth += inc
			}
		}

		if frameMax > max {
			// FIXME try to avoid putting this dummy value when table-layout:fixed
			inc := (frameMax - max) / float64(colspan)
			if cm.fixedLayout {
				inc = 10e-10
			}
			for cc := 0; cc < colspan; cc++ {
				col := cm.column(firstCol + cc)
				col.maxWidth += inc
			}
		}
	}

	// Adjust absolute columns so that the absolute (and max) width is the
	// largest minimum width of all cells. This accounts for cells without
	// absolute width within an absolute column
	for _, k := range cm.colKeys {
		col := cm.columns[k]
		if col.absolute > 0 {
			col.absolute = col.minWidth
			col.maxWidth = col.minWidth
		}
	}
}

// addRow is Cellmap::add_row.
func (cm *cellmap) addRow() {
	cm.row++
	cm.numRows++

	// Find the next available column
	i := 0
	for {
		if _, ok := cm.cells[[2]int{cm.row, i}]; !ok {
			break
		}
		i++
	}
	cm.col = i
}

// removeRow is Cellmap::remove_row: remove a row from the cellmap.
func (c *Context) cmRemoveRow(cm *cellmap, row int32) {
	fi, ok := cm.frames[row]
	if !ok {
		return // Presumably this row has already been removed
	}

	cm.row = cm.numRows
	cm.numRows--

	for _, r := range fi.rows.each() {
		for _, col := range fi.columns.each() {
			id, ok := cm.cells[[2]int{r, col}]
			if !ok {
				continue
			}
			delete(cm.cells, [2]int{r, col})

			// Remove the frame from the cellmap if it does not span multiple rows
			if other, ok := cm.frames[id]; ok && other.rows.count() > 1 {
				other.rows.remove(r)
				continue
			}

			cm.unsetFrame(id)
		}
		cm.unsetRow(r)
	}

	cm.unsetFrame(row)
}

// removeRowGroup is Cellmap::remove_row_group.
func (c *Context) cmRemoveRowGroup(cm *cellmap, group int32) {
	if _, ok := cm.frames[group]; !ok {
		return // Presumably this row has already been removed
	}

	for iter := c.frame(group).FirstChild; iter >= 0; iter = c.frame(iter).NextSibling {
		c.cmRemoveRow(cm, iter)
	}

	cm.unsetFrame(group)
}

// updateRowGroup is Cellmap::update_row_group.
func (c *Context) cmUpdateRowGroup(cm *cellmap, group, lastRow int32) {
	fi := cm.frames[group]
	firstIndex, _ := fi.rows.first()
	lastIndex := firstIndex
	for row := c.frame(lastRow).PrevSibling; row >= 0; row = c.frame(row).PrevSibling {
		lastIndex++
	}
	fi.rows = newIntList(phpRange(firstIndex, lastIndex))
}

// assignXPositions is Cellmap::assign_x_positions.
func (cm *cellmap) assignXPositions() {
	if cm.columnsLocked {
		return
	}

	x := 0.0
	if col, ok := cm.columns[0]; ok {
		x = col.x
	}
	for _, j := range append([]int(nil), cm.colKeys...) {
		col := cm.columns[j]
		col.x = x
		if col.usedWidth != nil {
			x += *col.usedWidth
		}
	}
}

// assignFrameHeights is Cellmap::assign_frame_heights.
func (c *Context) cmAssignFrameHeights(cm *cellmap) {
	// Set the heights of all frames
	for _, key := range append([]int32(nil), cm.frameKeys...) {
		fi, ok := cm.frames[key]
		if !ok {
			continue
		}
		h := 0.0
		for _, row := range fi.rows.each() {
			r, ok := cm.rows[row]
			if !ok {
				// The row has been removed because of a page split, so skip it
				continue
			}
			if r.height != nil {
				h += *r.height
			}
		}

		if c.frame(fi.frame).Decorator == frame.DecoratorTableCell {
			c.setCellHeight(fi.frame, h)
		} else {
			setAny(c.styleOf(fi.frame), "height", h)
		}
	}
}

// phpFloatString is PHP's (float) cast of a string: its leading number.
func phpFloatString(s string) float64 {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	end := 0
	seenDigit, seenDot, seenExp := false, false, false
	for end < len(s) {
		ch := s[end]
		switch {
		case ch >= '0' && ch <= '9':
			seenDigit = true
		case (ch == '+' || ch == '-') && (end == 0 || s[end-1] == 'e' || s[end-1] == 'E'):
		case ch == '.' && !seenDot && !seenExp:
			seenDot = true
		case (ch == 'e' || ch == 'E') && seenDigit && !seenExp:
			seenExp = true
		default:
			goto done
		}
		end++
	}
done:
	for end > 0 {
		if v, err := strconv.ParseFloat(s[:end], 64); err == nil {
			return v
		}
		end--
	}
	return 0
}
