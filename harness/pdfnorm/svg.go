package pdfnorm

import "strings"

// CollapseSVG replaces the drawing of each SVG image with one line that gives its position. The two sides
// draw SVG images with different libraries, so only the place can be compared. dompdf sets the graphics state
// again after an image and dompdf-go doesn't need to, so that is left out too.
func CollapseSVG(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		at, ok := svgPosition(lines[i:])
		if !ok {
			out = append(out, lines[i])
			continue
		}
		key := lines[i].Key
		out = append(out, Line{Key: key, Kind: "svg", Text: "at " + at})
		for depth := 1; depth > 0 && i+1 < len(lines) && lines[i+1].Key == key; i++ {
			switch lines[i+1].Text {
			case "q":
				depth++
			case "Q":
				depth--
			}
		}
		for i+1 < len(lines) && lines[i+1].Key == key && setsState(lines[i+1]) {
			i++
		}
	}
	return out
}

// svgPosition recognises the matrix that places an SVG image: dompdf follows it with the flip of the y axis,
// and dompdf-go with a form that has its top at the origin.
func svgPosition(lines []Line) (string, bool) {
	if len(lines) < 2 || lines[0].Kind != "op" || lines[0].Key != lines[1].Key {
		return "", false
	}
	next := lines[1].Kind + " " + lines[1].Text
	if !strings.HasPrefix(next, "op cm 1 0 0 -1 0 ") && !strings.HasPrefix(next, "form begin bbox=[0 -") {
		return "", false
	}
	f := strings.Fields(lines[0].Text)
	if len(f) != 7 || f[0] != "cm" {
		return "", false
	}
	return f[5] + " " + f[6], true
}

func setsState(l Line) bool {
	if l.Kind != "op" {
		return false
	}
	op, _, _ := strings.Cut(l.Text, " ")
	switch op {
	case "gs", "rg", "RG", "w", "J", "j", "d":
		return true
	}
	return false
}
