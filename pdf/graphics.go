package pdf

import (
	"math"
	"strconv"
)

// pf formats like sprintf("%.3F") into a reused buffer: appendF3s(" m", x, y) gives "x y m" with each number in
// %.3F and separated by spaces.
func (c *Cpdf) addNums(prefix string, suffix string, vals ...float64) {
	b := c.contents.c
	b = append(b, prefix...)
	for i, v := range vals {
		if i > 0 {
			b = append(b, ' ')
		}
		b = appendF(b, v, 3)
	}
	b = append(b, suffix...)
	c.contents.c = b
}

func colorEqual(a *Color, b Color) bool {
	if a == nil {
		return false
	}
	if a.Str != "" || b.Str != "" {
		return a.Str == b.Str
	}
	// PHP compares [r, g, b, null] arrays loosely, so the fourth slot matters only for CMYK
	if a.N != b.N && (a.N == 4 || b.N == 4) {
		return false
	}
	n := 3
	if b.N == 4 {
		n = 4
	}
	for i := 0; i < n; i++ {
		if a.V[i] != b.V[i] {
			return false
		}
	}
	return true
}

// SetColor sets the fill colour. A colour equal to the current one is skipped unless force is set.
func (c *Cpdf) SetColor(col Color, force bool) {
	if !force && colorEqual(c.currentColor, col) {
		return
	}
	cc := col
	c.currentColor = &cc
	if col.N == 4 {
		c.addNums("\n", " k", col.V[0], col.V[1], col.V[2], col.V[3])
	} else {
		c.addNums("\n", " rg", col.V[0], col.V[1], col.V[2])
	}
}

// SetStrokeColor sets the stroke colour.
func (c *Cpdf) SetStrokeColor(col Color, force bool) {
	if !force && colorEqual(c.currentStrokeColor, col) {
		return
	}
	cc := col
	c.currentStrokeColor = &cc
	if col.N == 4 {
		c.addNums("\n", " K", col.V[0], col.V[1], col.V[2], col.V[3])
	} else {
		c.addNums("\n", " RG", col.V[0], col.V[1], col.V[2])
	}
}

// SetFillRule sets the rule Fill and FillStroke use: nonzero or evenodd.
func (c *Cpdf) SetFillRule(rule string) {
	if rule == "nonzero" || rule == "evenodd" {
		c.fillRule = rule
	}
}

func (c *Cpdf) setGraphicsState(gs gstate) {
	state := 0
	for i := 1; i < len(c.gstates); i++ {
		if c.gstates[i] == gs {
			state = i
			break
		}
	}
	if state == 0 {
		c.numObj++
		c.setObject(c.numObj, &extGStateObj{gs: gs})
		c.numStates++
		p := c.pagesObj(c.currentNode)
		p.extGStates = append(p.extGStates, gsRef{objNum: c.numObj, stateNum: c.numStates})
		state = c.numStates
		for len(c.gstates) <= state {
			c.gstates = append(c.gstates, gstate{})
		}
		c.gstates[state] = gs
	}
	c.addContent("\n/GS" + strconv.Itoa(state) + " gs")
}

var blendModes = map[string]bool{
	"Normal": true, "Multiply": true, "Screen": true, "Overlay": true, "Darken": true, "Lighten": true,
	"ColorDogde": true, "ColorBurn": true, "HardLight": true, "SoftLight": true, "Difference": true,
	"Exclusion": true,
}

// SetLineTransparency sets the stroke opacity and blend mode, through an ExtGState.
func (c *Cpdf) SetLineTransparency(mode string, opacity float64) {
	if !blendModes[mode] {
		mode = "Normal"
	}
	if t := c.currentLineTrans; t != nil && t.mode == mode && t.opacity == opacity {
		return
	}
	c.currentLineTrans = &transparency{mode, opacity}
	c.setGraphicsState(gstate{bm: "/" + mode, key: "CA", opacity: opacity})
}

// SetFillTransparency sets the fill opacity and blend mode, through an ExtGState.
func (c *Cpdf) SetFillTransparency(mode string, opacity float64) {
	if !blendModes[mode] {
		mode = "Normal"
	}
	if t := c.currentFillTrans; t != nil && t.mode == mode && t.opacity == opacity {
		return
	}
	c.currentFillTrans = &transparency{mode, opacity}
	c.setGraphicsState(gstate{bm: "/" + mode, key: "ca", opacity: opacity})
}

// Line draws a line, stroked unless stroke is false.
func (c *Cpdf) Line(x1, y1, x2, y2 float64, stroke bool) {
	c.addNums("\n", "", x1, y1)
	c.addNums(" m ", " l", x2, y2)
	if stroke {
		c.addContent(" S")
	}
}

// Curve strokes a Bézier curve.
func (c *Cpdf) Curve(x0, y0, x1, y1, x2, y2, x3, y3 float64) {
	c.addNums("\n", " m ", x0, y0)
	c.addNums("", " c S", x1, y1, x2, y2, x3, y3)
}

// MoveTo, LineTo, CurveTo, QuadTo, ClosePath and EndPath build a path.
func (c *Cpdf) MoveTo(x, y float64)                    { c.addNums("\n", " m", x, y) }
func (c *Cpdf) LineTo(x, y float64)                    { c.addNums("\n", " l", x, y) }
func (c *Cpdf) CurveTo(x1, y1, x2, y2, x3, y3 float64) { c.addNums("\n", " c", x1, y1, x2, y2, x3, y3) }
func (c *Cpdf) QuadTo(cpx, cpy, x, y float64)          { c.addNums("\n", " v", cpx, cpy, x, y) }
func (c *Cpdf) ClosePath()                             { c.addContent(" h") }
func (c *Cpdf) EndPath()                               { c.addContent(" n") }

// deg2rad is PHP's deg2rad(): (d / 180) * pi, which rounds differently from d * pi / 180
func deg2rad(d float64) float64 { return (d / 180) * math.Pi }

// Ellipse draws an ellipse or an arc of one with nSeg Bézier segments, as Cpdf::ellipse.
func (c *Cpdf) Ellipse(x0, y0, r1, r2, angle float64, nSeg int, astart, afinish float64, close, fill, stroke, incomplete bool) {
	if r1 == 0 {
		return
	}
	if r2 == 0 {
		r2 = r1
	}
	if nSeg < 2 {
		nSeg = 2
	}
	astart = deg2rad(astart)
	afinish = deg2rad(afinish)
	totalAngle := afinish - astart
	dt := totalAngle / float64(nSeg)
	dtm := dt / 3

	if angle != 0 {
		a := -1 * deg2rad(angle)
		c.addNums("\n q ", " cm", math.Cos(a), -math.Sin(a), math.Sin(a), math.Cos(a), x0, y0)
		x0, y0 = 0, 0
	}

	t1 := astart
	a0 := x0 + r1*math.Cos(t1)
	b0 := y0 + r2*math.Sin(t1)
	c0 := -r1 * math.Sin(t1)
	d0 := r2 * math.Cos(t1)

	if !incomplete {
		c.addNums("\n", " m ", a0, b0)
	}
	for i := 1; i <= nSeg; i++ {
		t1 = float64(i)*dt + astart
		a1 := x0 + r1*math.Cos(t1)
		b1 := y0 + r2*math.Sin(t1)
		c1 := -r1 * math.Sin(t1)
		d1 := r2 * math.Cos(t1)
		c.addNums("\n", " c", a0+c0*dtm, b0+d0*dtm, a1-c1*dtm, b1-d1*dtm, a1, b1)
		a0, b0, c0, d0 = a1, b1, c1, d1
	}

	if !incomplete {
		if fill {
			c.addContent(" f")
		}
		if stroke {
			if close {
				c.addContent(" s")
			} else {
				c.addContent(" S")
			}
		}
	}
	if angle != 0 {
		c.addContent(" Q")
	}
}

// SetLineStyle sets the line width, cap (butt, round, square), join (miter, round, bevel) and dash pattern.
// A nil dash leaves the dash pattern out. The command is skipped when it's the same as the current one.
func (c *Cpdf) SetLineStyle(width float64, cap, join string, dash []float64, phase float64) {
	var s []byte
	if width > 0 {
		s = appendPHPFloat(s, width)
		s = append(s, " w"...)
	}
	switch cap {
	case "butt":
		s = append(s, " 0 J"...)
	case "round":
		s = append(s, " 1 J"...)
	case "square":
		s = append(s, " 2 J"...)
	}
	switch join {
	case "miter":
		s = append(s, " 0 j"...)
	case "round":
		s = append(s, " 1 j"...)
	case "bevel":
		s = append(s, " 2 j"...)
	}
	if dash != nil {
		s = append(s, " [ "...)
		for i, d := range dash {
			if i > 0 {
				s = append(s, ' ')
			}
			s = appendPHPFloat(s, d)
		}
		s = append(s, " ] "...)
		s = appendPHPFloat(s, phase)
		s = append(s, " d"...)
	}
	if string(s) == c.currentLineStyle {
		return
	}
	c.currentLineStyle = string(s)
	c.addContent("\n" + c.currentLineStyle)
}

// Polygon draws a polygon through the points [x0, y0, x1, y1, ...], filled or stroked.
func (c *Cpdf) Polygon(p []float64, fill bool) {
	c.addNums("\n", " m ", p[0], p[1])
	for i := 2; i+1 < len(p); i += 2 {
		c.addNums("", " l ", p[i], p[i+1])
	}
	if fill {
		c.addContent(" f")
	} else {
		c.addContent(" S")
	}
}

// FilledRectangle fills a rectangle.
func (c *Cpdf) FilledRectangle(x1, y1, w, h float64) { c.addNums("\n", " re f", x1, y1, w, h) }

// Rectangle strokes a rectangle.
func (c *Cpdf) Rectangle(x1, y1, w, h float64) { c.addNums("\n", " re S", x1, y1, w, h) }

// Rect adds a rectangle to the path.
func (c *Cpdf) Rect(x1, y1, w, h float64) { c.addNums("\n", " re", x1, y1, w, h) }

// Stroke strokes the path, closing it first if close is set.
func (c *Cpdf) Stroke(close bool) {
	if close {
		c.addContent("\ns")
	} else {
		c.addContent("\nS")
	}
}

// Fill fills the path with the current fill rule.
func (c *Cpdf) Fill() {
	if c.fillRule == "evenodd" {
		c.addContent("\nf*")
	} else {
		c.addContent("\nf")
	}
}

// FillStroke fills and strokes the path.
func (c *Cpdf) FillStroke(close bool) {
	s := "\nB"
	if close {
		s = "\nb"
	}
	if c.fillRule == "evenodd" {
		s += "*"
	}
	c.addContent(s)
}

// Save saves the graphics state (q).
func (c *Cpdf) Save() { c.addContent("\nq") }

// Restore restores the graphics state (Q) and forgets the cached colour, line style and transparency.
func (c *Cpdf) Restore() {
	c.currentColor = nil
	c.currentStrokeColor = nil
	c.currentLineStyle = ""
	c.currentLineTrans = nil
	c.currentFillTrans = nil
	c.addContent("\nQ")
}

// ClippingRectangle saves the state and clips to a rectangle.
func (c *Cpdf) ClippingRectangle(x1, y1, w, h float64) {
	c.Save()
	c.addNums("\n", " re W n", x1, y1, w, h)
}

// ClippingRectangleRounded saves the state and clips to a rectangle with rounded corners.
func (c *Cpdf) ClippingRectangleRounded(x1, y1, w, h, rTL, rTR, rBR, rBL float64) {
	c.Save()
	c.addNums("\n", " m ", x1, y1-rTL+h)
	c.addNums("\n", " l ", x1, y1+rBL)
	c.Ellipse(x1+rBL, y1+rBL, rBL, 0, 0, 8, 180, 270, false, false, false, true)
	c.addNums("\n", " l ", x1+w-rBR, y1)
	c.Ellipse(x1+w-rBR, y1+rBR, rBR, 0, 0, 8, 270, 360, false, false, false, true)
	c.addNums("\n", " l ", x1+w, y1+h-rTR)
	c.Ellipse(x1+w-rTR, y1+h-rTR, rTR, 0, 0, 8, 0, 90, false, false, false, true)
	c.addNums("\n", " l ", x1+rTL, y1+h)
	c.Ellipse(x1+rTL, y1+h-rTL, rTL, 0, 0, 8, 90, 180, false, false, false, true)
	c.addNums("\n", " l ", x1+rBL, y1)
	c.addContent(" W n")
}

// ClippingPolygon saves the state and clips to a polygon.
func (c *Cpdf) ClippingPolygon(p []float64) {
	c.Save()
	c.addNums("\n", " m ", p[0], p[1])
	for i := 2; i+1 < len(p); i += 2 {
		c.addNums("", " l ", p[i], p[i+1])
	}
	c.addContent("W n")
}

// ClippingStart saves the state before a clipping path is built.
func (c *Cpdf) ClippingStart() { c.Save() }

// Clip makes the current path the clipping path.
func (c *Cpdf) Clip() { c.addContent("\nW n") }

// ClippingEnd restores the state saved by a clipping call.
func (c *Cpdf) ClippingEnd() { c.Restore() }

// Scale scales around (x, y), with y measured from the top of the page.
func (c *Cpdf) Scale(sx, sy, x, y float64) {
	y = c.currentPageSize[1] - y
	c.Transform([6]float64{sx, 0, 0, sy, x * (1 - sx), y * (1 - sy)})
}

// Translate moves the origin; ty is measured downwards.
func (c *Cpdf) Translate(tx, ty float64) {
	c.Transform([6]float64{1, 0, 0, 1, tx, -ty})
}

// Rotate rotates around (x, y), with y measured from the top of the page.
func (c *Cpdf) Rotate(angle, x, y float64) {
	y = c.currentPageSize[1] - y
	a := deg2rad(angle)
	cosA, sinA := math.Cos(a), math.Sin(a)
	c.Transform([6]float64{cosA, -sinA, sinA, cosA, x - sinA*y - cosA*x, y - cosA*y + sinA*x})
}

// Skew skews around (x, y), with y measured from the top of the page.
func (c *Cpdf) Skew(ax, ay, x, y float64) {
	y = c.currentPageSize[1] - y
	tanX := math.Tan(deg2rad(ax))
	tanY := math.Tan(deg2rad(ay))
	c.Transform([6]float64{1, -tanY, -tanX, 1, tanX * y, tanY * x})
}

// Transform concatenates a matrix to the CTM.
func (c *Cpdf) Transform(tm [6]float64) {
	c.addNums("\n ", " cm", tm[0], tm[1], tm[2], tm[3], tm[4], tm[5])
}

// SaveState pushes the colours and line style, then saves the graphics state. With pageEnd set it instead
// restores entry pageEnd of the stack at the start of a new page.
func (c *Cpdf) SaveState(pageEnd int) {
	if pageEnd != 0 {
		opt := c.stateStack[pageEnd]
		c.setColorPtr(opt.col)
		c.setStrokeColorPtr(opt.str)
		c.addContent("\n" + opt.lin)
	} else {
		c.nStateStack++
		c.stateStack[c.nStateStack] = stateEntry{col: c.currentColor, str: c.currentStrokeColor, lin: c.currentLineStyle}
	}
	c.Save()
}

// setColorPtr is setColor($color, true) with a colour that may be null: PHP then reads null components, which
// writes "0.000 0.000 0.000" only when the third one is set, so null writes nothing.
func (c *Cpdf) setColorPtr(col *Color) {
	if col != nil {
		c.SetColor(*col, true)
	}
}

func (c *Cpdf) setStrokeColorPtr(col *Color) {
	if col != nil {
		c.SetStrokeColor(*col, true)
	}
}

// RestoreState pops what SaveState pushed and restores the graphics state.
func (c *Cpdf) RestoreState(pageEnd int) {
	if pageEnd == 0 {
		n := c.nStateStack
		e := c.stateStack[n]
		c.currentColor = e.col
		c.currentStrokeColor = e.str
		c.addContent("\n" + e.lin)
		c.currentLineStyle = e.lin
		delete(c.stateStack, n)
		c.nStateStack--
	}
	c.Restore()
}

// OpenObject starts a loose content object that drawing goes into until CloseObject. It returns its ID.
func (c *Cpdf) OpenObject() int {
	c.nStack++
	c.stack[c.nStack] = stackEntry{c: c.currentContents, p: c.currentPage}
	c.numObj++
	c.oContentsNew(c.numObj, 0, false)
	c.setCurrentContents(c.numObj)
	c.looseObjects[c.numObj] = true
	return c.numObj
}

// ReopenObject sends drawing to an existing content object again.
func (c *Cpdf) ReopenObject(id int) {
	c.nStack++
	c.stack[c.nStack] = stackEntry{c: c.currentContents, p: c.currentPage}
	c.setCurrentContents(id)
	if o, ok := c.objects[id].(*contentsObj); ok && o.onPage != 0 {
		c.currentPage = o.onPage
	}
}

// CloseObject goes back to the content object that was current before OpenObject or ReopenObject.
func (c *Cpdf) CloseObject() {
	if c.nStack > 0 {
		e := c.stack[c.nStack]
		c.setCurrentContents(e.c)
		c.currentPage = e.p
		c.nStack--
	}
}

func (c *Cpdf) looseIndex(id int) int {
	for i, l := range c.addLooseObjects {
		if l.id == id {
			return i
		}
	}
	return -1
}

func (c *Cpdf) setLoose(id int, target string) {
	if i := c.looseIndex(id); i >= 0 {
		c.addLooseObjects[i].target = target
	} else {
		c.addLooseObjects = append(c.addLooseObjects, looseEntry{id, target})
	}
}

// StopObject stops a loose object from being added to new pages.
func (c *Cpdf) StopObject(id int) {
	if i := c.looseIndex(id); i >= 0 {
		c.addLooseObjects[i].target = ""
	}
}

// AddObject adds a loose object to pages: add (this page), all (this and new pages), even, odd, next,
// nexteven or nextodd.
func (c *Cpdf) AddObject(id int, options string) {
	if !c.looseObjects[id] || c.currentContents == id {
		return
	}
	pageNum := func() int {
		return c.pageObj(c.contents.onPage).pageNum
	}
	switch options {
	case "all":
		c.setLoose(id, "all")
		fallthrough
	case "add":
		if c.contents.onPage != 0 {
			p := c.pageObj(c.contents.onPage)
			p.contents = append(p.contents, id)
		}
	case "even":
		c.setLoose(id, "even")
		if pageNum()%2 == 0 {
			c.AddObject(id, "add")
		}
	case "odd":
		c.setLoose(id, "odd")
		if pageNum()%2 == 1 {
			c.AddObject(id, "add")
		}
	case "next":
		c.setLoose(id, "all")
	case "nexteven":
		c.setLoose(id, "even")
	case "nextodd":
		c.setLoose(id, "odd")
	}
}

// NewPage adds a page after the current ones and makes it current. The state stack is unwound on the old page
// and replayed on the new one. It returns the new page's content object.
func (c *Cpdf) NewPage() int {
	if c.nStateStack != 0 {
		for i := c.nStateStack; i >= 1; i-- {
			c.RestoreState(i)
		}
	}
	c.numObj++
	c.oPageNew(c.numObj)
	if c.nStateStack != 0 {
		for i := 1; i <= c.nStateStack; i++ {
			c.SaveState(i)
		}
	}
	if c.currentColor != nil {
		c.SetColor(*c.currentColor, true)
	}
	if c.currentStrokeColor != nil {
		c.SetStrokeColor(*c.currentStrokeColor, true)
	}
	if c.currentLineStyle != "" {
		c.addContent("\n" + c.currentLineStyle)
	}
	return c.currentContents
}
