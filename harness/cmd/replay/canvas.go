package main

import (
	"encoding/json"
	"strings"

	"github.com/onpaysb/dompdf-go/pdf"
)

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// canvasColor reads a dompdf colour: components 0–3 and an optional alpha.
func (a argList) canvasColor(i int) pdf.CanvasColor {
	if i >= len(a.args) {
		return pdf.CanvasColor{Color: pdf.RGB(0, 0, 0)}
	}
	cc := pdf.CanvasColor{Color: a.color(i)}
	if m, ok := a.args[i].(map[string]any); ok {
		if v, ok := m["alpha"]; ok && v != nil {
			cc.Alpha = argList{args: []any{v}}.num(0)
			cc.HasAlpha = true
		}
	}
	return cc
}

// style reads a dash style: missing means the [] default, null means none.
func (a argList) style(i int) []float64 {
	if i >= len(a.args) {
		return []float64{}
	}
	if a.args[i] == nil {
		return nil
	}
	return a.nums(i)
}

func (a argList) optNum(i int) *float64 {
	if i >= len(a.args) || a.args[i] == nil {
		return nil
	}
	v := a.num(i)
	return &v
}

func (a argList) strDef(i int, def string) string {
	if i >= len(a.args) {
		return def
	}
	return a.str(i)
}

// traceImages answers Canvas.Image from what the trace recorded for the current call.
type traceImages struct {
	typ, png string
}

func (t *traceImages) Type(string) string          { return t.typ }
func (t *traceImages) ToPNG(string, string) string { return t.png }
func (t *traceImages) BrokenImage() string         { t.typ = "svg"; return "" }

// DrawSVG isn't reached: traces with an SVG are skipped, as SVG images aren't drawn the way dompdf does.
func (t *traceImages) DrawSVG(*pdf.Cpdf, string, float64, float64, float64, float64) bool {
	return true
}

// runCanvas calls a Canvas method. It returns the result of queries and of calls returning an ID.
func runCanvas(c *pdf.Canvas, m string, a argList) (float64, bool) {
	switch m {
	case "add_info":
		c.AddInfo(a.str(0), a.str(1))
	case "open_object":
		return float64(c.OpenObject()), true
	case "reopen_object":
		c.ReopenObject(int(a.num(0)))
	case "close_object":
		c.CloseObject()
	case "add_object":
		c.AddObject(int(a.num(0)), a.strDef(1, "all"))
	case "stop_object":
		c.StopObject(int(a.num(0)))
	case "set_page_number":
		c.SetPageNumber(int(a.num(0)))
	case "set_page_count":
		c.SetPageCount(int(a.num(0)))
	case "set_opacity":
		c.SetOpacity(a.num(0), a.strDef(1, "Normal"))
	case "set_default_view":
		o := a.nums(1)
		o = append(o, 0, 0, 0)
		c.SetDefaultView(a.str(0), o[0], o[1], o[2])
	case "line":
		c.Line(a.num(0), a.num(1), a.num(2), a.num(3), a.canvasColor(4), a.num(5), a.style(6), a.strDef(7, "butt"))
	case "arc":
		c.Arc(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), a.num(5), a.canvasColor(6), a.num(7), a.style(8), a.strDef(9, "butt"))
	case "rectangle":
		c.Rectangle(a.num(0), a.num(1), a.num(2), a.num(3), a.canvasColor(4), a.num(5), a.style(6), a.strDef(7, "butt"))
	case "filled_rectangle":
		c.FilledRectangle(a.num(0), a.num(1), a.num(2), a.num(3), a.canvasColor(4))
	case "clipping_rectangle":
		c.ClippingRectangle(a.num(0), a.num(1), a.num(2), a.num(3))
	case "clipping_roundrectangle":
		c.ClippingRoundRectangle(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), a.num(5), a.num(6), a.num(7))
	case "clipping_polygon":
		c.ClippingPolygon(a.nums(0))
	case "clipping_end":
		c.ClippingEnd()
	case "save":
		c.Save()
	case "restore":
		c.Restore()
	case "rotate":
		c.Rotate(a.num(0), a.num(1), a.num(2))
	case "skew":
		c.Skew(a.num(0), a.num(1), a.num(2), a.num(3))
	case "scale":
		c.Scale(a.num(0), a.num(1), a.num(2), a.num(3))
	case "translate":
		c.Translate(a.num(0), a.num(1))
	case "transform":
		c.Transform(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), a.num(5))
	case "polygon":
		c.Polygon(a.nums(0), a.canvasColor(1), a.optNum(2), a.style(3), a.boolean(4, false))
	case "circle":
		c.Circle(a.num(0), a.num(1), a.num(2), a.canvasColor(3), a.optNum(4), a.style(5), a.boolean(6, false))
	case "image":
		c.Images = &traceImages{typ: a.str(6), png: a.path(7)}
		c.Image(a.path(0), a.num(1), a.num(2), a.num(3), a.num(4))
	case "text":
		c.Text(a.num(0), a.num(1), a.str(2), a.str(3), a.num(4), a.canvasColor(5), a.num(6), a.num(7), a.num(8))
	case "javascript":
		c.Javascript(a.str(0))
	case "add_named_dest":
		c.AddNamedDest(a.str(0))
	case "add_link":
		c.AddLink(a.str(0), a.num(1), a.num(2), a.num(3), a.num(4))
	case "font_supports_char":
		if c.FontSupportsChar(a.str(0), a.str(1)) {
			return 1, true
		}
		return 0, true
	case "get_text_width":
		return c.TextWidth(a.str(0), a.str(1), a.num(2), a.num(3), a.num(4)), true
	case "get_font_height":
		return c.FontHeight(a.str(0), a.num(1)), true
	case "get_font_baseline":
		return c.FontBaseline(a.str(0), a.num(1)), true
	case "page_text":
		c.PageText(a.num(0), a.num(1), a.str(2), a.str(3), a.num(4), a.canvasColor(5), a.num(6), a.num(7), a.num(8))
	case "page_line":
		c.PageLine(a.num(0), a.num(1), a.num(2), a.num(3), a.canvasColor(4), a.num(5), a.style(6))
	case "new_page":
		return float64(c.NewPage()), true
	case "select", "textarea", "input":
		panic("form fields (" + m + ") aren't supported yet")
	default:
		panic("unknown canvas call " + strings.TrimSpace(m))
	}
	return 0, false
}
