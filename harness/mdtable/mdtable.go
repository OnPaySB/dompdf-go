// Package mdtable pads the tables of a generated Markdown document the way
// prettier does, so harness reports read well as text and stay unchanged
// when formatted.
package mdtable

import (
	"strings"
	"unicode/utf8"
)

// Format returns doc with every table aligned: each column padded to its
// widest cell, delimiter rows filled with dashes (keeping their colons), and
// right or centred columns aligned as marked. Other lines are unchanged.
func Format(doc string) string {
	lines := strings.Split(doc, "\n")
	for i := 0; i+1 < len(lines); i++ {
		if !isRow(lines[i]) || !isDelimiter(lines[i+1]) {
			continue
		}
		end := i + 2
		for end < len(lines) && isRow(lines[end]) {
			end++
		}
		formatTable(lines[i:end])
		i = end - 1
	}
	return strings.Join(lines, "\n")
}

type align int

const (
	alignNone align = iota
	alignLeft
	alignRight
	alignCenter
)

func formatTable(rows []string) {
	cells := make([][]string, len(rows))
	cols := 0
	for i, row := range rows {
		cells[i] = splitRow(row)
		cols = max(cols, len(cells[i]))
	}
	aligns := make([]align, cols)
	for c, d := range cells[1] {
		left, right := strings.HasPrefix(d, ":"), strings.HasSuffix(d, ":")
		switch {
		case left && right:
			aligns[c] = alignCenter
		case right:
			aligns[c] = alignRight
		case left:
			aligns[c] = alignLeft
		}
	}
	widths := make([]int, cols)
	for i, row := range cells {
		for c := range cols {
			widths[c] = max(widths[c], 3)
			if i != 1 && c < len(row) {
				widths[c] = max(widths[c], width(row[c]))
			}
		}
	}
	for i, row := range cells {
		var b strings.Builder
		b.WriteByte('|')
		for c := range cols {
			cell := ""
			if c < len(row) {
				cell = row[c]
			}
			b.WriteByte(' ')
			if i == 1 {
				b.WriteString(delimiter(aligns[c], widths[c]))
			} else {
				b.WriteString(pad(cell, aligns[c], widths[c]))
			}
			b.WriteString(" |")
		}
		rows[i] = b.String()
	}
}

func delimiter(a align, w int) string {
	switch a {
	case alignLeft:
		return ":" + strings.Repeat("-", w-1)
	case alignRight:
		return strings.Repeat("-", w-1) + ":"
	case alignCenter:
		return ":" + strings.Repeat("-", w-2) + ":"
	}
	return strings.Repeat("-", w)
}

func pad(s string, a align, w int) string {
	gap := w - width(s)
	switch a {
	case alignRight:
		return strings.Repeat(" ", gap) + s
	case alignCenter:
		return strings.Repeat(" ", gap/2) + s + strings.Repeat(" ", gap-gap/2)
	}
	return s + strings.Repeat(" ", gap)
}

// width counts runes: the reports hold ASCII and narrow symbols (×, −, →)
func width(s string) int { return utf8.RuneCountInString(s) }

func isRow(line string) bool {
	t := strings.TrimSpace(line)
	return len(t) > 1 && t[0] == '|' && t[len(t)-1] == '|'
}

func isDelimiter(line string) bool {
	if !isRow(line) {
		return false
	}
	for _, c := range splitRow(line) {
		if strings.Trim(c, ":") == "" || strings.Trim(strings.Trim(c, ":"), "-") != "" {
			return false
		}
	}
	return true
}

// splitRow returns a row's trimmed cells, keeping escaped pipes (\|) within
// their cell. As in GFM, an unescaped pipe splits cells even in a code span.
func splitRow(line string) []string {
	t := strings.TrimSpace(line)
	t = t[1 : len(t)-1]
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(t); i++ {
		switch ch := t[i]; {
		case ch == '\\' && i+1 < len(t):
			cur.WriteByte(ch)
			i++
			cur.WriteByte(t[i])
		case ch == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(ch)
		}
	}
	return append(cells, strings.TrimSpace(cur.String()))
}
