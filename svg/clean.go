package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// The limits, with maxFileSize, keep a hostile file from using up the memory or the time of the process. They
// are far above what drawing programs write.
const (
	maxElements = 100_000 // elements of the file, and of the document after <use> is resolved
	maxDepth    = 200     // nested elements
	maxStops    = 256     // stops of a gradient
	maxMatches  = 5e6     // selectors times elements, which is the work of matching a stylesheet
	maxStyling  = 2e8     // bytes of CSS times elements, which bounds the work of applying it
)

var errTooComplex = errors.New("svg: the image is too large or too complex")

// href is the reference of a <use> or a gradient to an element of the document.
func (n *node) href() string {
	ref := n.attrs["href"]
	if ref == "" {
		ref = n.attrs["xlink:href"]
	}
	if id, ok := strings.CutPrefix(strings.TrimSpace(ref), "#"); ok {
		return id
	}
	return ""
}

// parse reads a document. One that isn't well-formed is kept up to the error.
func parse(data []byte) (*node, error) {
	if len(data) > maxFileSize {
		return nil, errTooComplex
	}
	dec := newDecoder(data)
	root := readRoot(dec)
	if root == nil {
		return nil, errors.New("svg: no <svg> element")
	}
	stack := []*node{root}
	for count := 1; len(stack) > 0; {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			count++
			if count > maxElements || len(stack) >= maxDepth {
				return nil, errTooComplex
			}
			n := newNode(t)
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.kids = append(top.kids, &node{text: string(t)})
		}
	}
	return root, nil
}

// fit returns the scale and the offset that take a viewBox to a viewport at the origin, as
// preserveAspectRatio asks.
func fit(vb viewBox, w, h float64, aspect string) (sx, sy, tx, ty float64) {
	sx, sy = w/vb[2], h/vb[3]
	f := strings.Fields(aspect)
	align := "xMidYMid"
	if len(f) > 0 {
		align = f[0]
	}
	if align != "none" {
		if len(f) > 1 && f[1] == "slice" {
			sx = max(sx, sy)
		} else {
			sx = min(sx, sy)
		}
		sy = sx
	}
	tx, ty = -vb[0]*sx, -vb[1]*sy
	place := func(space float64, axis string) float64 {
		switch {
		case align == "none" || strings.Contains(align, axis+"Min"):
			return 0
		case strings.Contains(align, axis+"Max"):
			return space
		}
		return space / 2
	}
	tx += place(w-vb[2]*sx, "x")
	ty += place(h-vb[3]*sy, "Y")
	return sx, sy, tx, ty
}

// cleaner writes a document as svgreader reads it.
type cleaner struct {
	out      bytes.Buffer
	ids      map[string]*node
	css      strings.Builder
	box      viewBox         // the user units of the root element
	using    map[string]bool // the <use> references being written
	elements int
	err      error
}

// clean rewrites a document within the limits. box is the area of the user units that fills the image.
func clean(data []byte) (doc []byte, box viewBox, w, h float64, err error) {
	root, err := parse(data)
	if err != nil {
		return nil, box, 0, 0, err
	}
	w, h = root.size()
	c := &cleaner{ids: map[string]*node{}, using: map[string]bool{}}
	vb, ok := parseViewBox(root.attr("viewBox"))
	if !ok {
		vb = viewBox{0, 0, w, h}
	}
	c.box = vb
	sx, sy, tx, ty := fit(vb, w, h, root.attr("preserveAspectRatio"))
	box = viewBox{-tx / sx, -ty / sy, w / sx, h / sy}

	var gradients []*node
	c.collect(root, &gradients)

	root.attrs["viewBox"] = format(vb[0], vb[1], vb[2], vb[3])
	root.attrs["width"], root.attrs["height"] = format(w), format(h)
	root.order = append(root.order, "viewBox", "width", "height")
	c.open("svg", root, "")
	css := cleanCSS(c.css.String())
	if css != "" {
		c.out.WriteString("<style>")
		xml.EscapeText(&c.out, []byte(css))
		c.out.WriteString("</style>")
	}
	for _, g := range gradients {
		c.gradient(g)
	}
	c.children(root, 1)
	c.out.WriteString("</svg>")

	selectors := strings.Count(css, "{") + strings.Count(css, ",")
	if float64(selectors)*float64(c.elements) > maxMatches || float64(len(css))*float64(c.elements) > maxStyling {
		c.err = errTooComplex
	}
	return c.out.Bytes(), box, w, h, c.err
}

// collect finds the elements with an ID, the gradients and the stylesheets, wherever they are.
func (c *cleaner) collect(n *node, gradients *[]*node) {
	if id := n.attr("id"); id != "" && c.ids[id] == nil {
		c.ids[id] = n
	}
	switch n.name {
	case "linearGradient", "radialGradient":
		*gradients = append(*gradients, n)
	case "style":
		if t := n.attr("type"); t == "" || t == "text/css" {
			c.css.WriteString(n.content())
			c.css.WriteByte('\n')
		}
		return
	}
	for _, k := range n.kids {
		c.collect(k, gradients)
	}
}

func (n *node) content() string {
	if n.name == "" {
		return n.text
	}
	var b strings.Builder
	for _, k := range n.kids {
		b.WriteString(k.content())
	}
	return b.String()
}

func (c *cleaner) full() bool {
	if c.err == nil && (c.elements > maxElements || c.out.Len() > maxFileSize) {
		c.err = errTooComplex
	}
	return c.err != nil
}

// open writes a start tag. transform goes in front of the element's own.
func (c *cleaner) open(name string, n *node, transform string) {
	c.elements++
	c.out.WriteString("<" + name)
	written := map[string]bool{}
	for _, key := range n.order {
		val := n.attrs[key]
		switch {
		case written[key] || key == "xlink:href" || key == "href" || key == "transform":
			continue
		case key == "d":
			val = cleanPath(val)
		case fontRelative.MatchString(val) && key != "id" && key != "class":
			// svgreader reads the number and leaves out the unit
			if v, ok := length(val); ok {
				val = format(v)
			}
		}
		written[key] = true
		c.write(key, val)
	}
	if t := strings.TrimSpace(transform + " " + n.attr("transform")); t != "" {
		c.write("transform", t)
	}
	c.out.WriteByte('>')
}

func (c *cleaner) write(key, val string) {
	c.out.WriteString(" " + key + `="`)
	xml.EscapeText(&c.out, []byte(val))
	c.out.WriteByte('"')
}

func (c *cleaner) children(n *node, depth int) {
	for _, k := range n.kids {
		c.element(k, depth)
	}
}

func (n *node) hidden() bool {
	display, visibility := n.attr("display"), n.attr("visibility")
	for _, decl := range strings.Split(n.attr("style"), ";") {
		prop, val, _ := strings.Cut(decl, ":")
		switch strings.TrimSpace(prop) {
		case "display":
			display = val
		case "visibility":
			visibility = val
		}
	}
	return strings.TrimSpace(display) == "none" || strings.TrimSpace(visibility) == "hidden"
}

func (c *cleaner) element(n *node, depth int) {
	if c.full() || n.name == "" || n.hidden() {
		return
	}
	if depth > maxDepth {
		c.err = errTooComplex
		return
	}
	switch n.name {
	case "g", "a", "switch":
		c.group(n, n, "", depth)
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
		c.open(n.name, n, "")
		c.out.WriteString("</" + n.name + ">")
	case "text":
		c.open("text", n, "")
		xml.EscapeText(&c.out, []byte(strings.Join(strings.Fields(n.content()), " ")))
		c.out.WriteString("</text>")
	case "svg":
		c.viewport(n, n, translate(c.length(n, "x", 0), c.length(n, "y", 1)), depth)
	case "use":
		c.use(n, depth)
	}
}

// group writes the children of inner in a <g> with the attributes of n.
func (c *cleaner) group(n, inner *node, transform string, depth int) {
	c.open("g", n, transform)
	c.children(inner, depth+1)
	c.out.WriteString("</g>")
}

// viewport writes a nested <svg> or a <symbol>, whose size the element n gives.
func (c *cleaner) viewport(n, inner *node, transform string, depth int) {
	if vb, ok := parseViewBox(inner.attr("viewBox")); ok {
		w, h := c.length(n, "width", 2), c.length(n, "height", 3)
		if w <= 0 || h <= 0 {
			return
		}
		sx, sy, tx, ty := fit(vb, w, h, inner.attr("preserveAspectRatio"))
		transform += " matrix(" + format(sx, 0, 0, sy, tx, ty) + ")"
	}
	c.group(inner, inner, transform, depth)
}

func (c *cleaner) use(n *node, depth int) {
	id := n.href()
	target := c.ids[id]
	if target == nil || c.using[id] {
		return
	}
	c.using[id] = true
	c.open("g", n, "")
	at := translate(c.length(n, "x", 0), c.length(n, "y", 1))
	if target.name == "symbol" || target.name == "svg" {
		c.viewport(n, target, at, depth+1)
	} else {
		c.out.WriteString(`<g transform="` + at + `">`)
		c.element(target, depth+2)
		c.out.WriteString("</g>")
	}
	c.out.WriteString("</g>")
	delete(c.using, id)
}

// length reads a length attribute in user units. axis is the side of the viewBox a percentage refers to: 0
// and 2 the width, 1 and 3 the height. A size that isn't given is all of it.
func (c *cleaner) length(n *node, name string, axis int) float64 {
	s := strings.TrimSpace(n.attr(name))
	side := c.box[2+axis%2]
	if s == "" || s == "auto" {
		if axis < 2 {
			return 0
		}
		return side
	}
	if p, ok := strings.CutSuffix(s, "%"); ok {
		v, _ := number(p)
		return v / 100 * side
	}
	v, _ := length(s)
	return v
}

// gradient writes a gradient with what it takes over from the ones it refers to.
func (c *cleaner) gradient(n *node) {
	if c.full() || n.attr("id") == "" {
		return
	}
	merged := &node{attrs: map[string]string{}}
	var stops []*node
	for from, hops := n, 0; from != nil && hops < 10; hops++ {
		for _, key := range from.order {
			if _, ok := merged.attrs[key]; !ok {
				merged.attrs[key] = from.attrs[key]
				merged.order = append(merged.order, key)
			}
		}
		if len(stops) == 0 {
			for _, k := range from.kids {
				if k.name == "stop" && len(stops) < maxStops {
					stops = append(stops, k)
				}
			}
		}
		from = c.ids[from.href()]
		if from != nil && from.name != "linearGradient" && from.name != "radialGradient" {
			break
		}
	}
	c.open(n.name, merged, "")
	for _, s := range stops {
		c.open("stop", s, "")
		c.out.WriteString("</stop>")
	}
	c.out.WriteString("</" + n.name + ">")
}

// fontRelative matches a length in a unit that depends on the font size
var fontRelative = regexp.MustCompile(`(?i)^\s*[-+.\d]+\s*(r?em|ex|ch)\s*$`)

// cleanPath ends path data after a Z that no command follows. svgreader doesn't get past such input, and
// SVG draws a path up to its error.
func cleanPath(d string) string {
	for i := 0; i < len(d); i++ {
		if d[i] != 'z' && d[i] != 'Z' {
			continue
		}
		rest := strings.TrimLeft(d[i+1:], " \t\r\n,")
		if rest != "" && !strings.ContainsRune("MmLlHhVvCcSsQqTtAaZz", rune(rest[0])) {
			return d[:i+1]
		}
	}
	return d
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?(\*/|$)`)
	// Path data in a stylesheet would reach svgreader around cleanPath
	cssPathData = regexp.MustCompile(`([{;][\s\v\x{85}\p{Z}]*)[dD]([\s\v\x{85}\p{Z}]*:)`)
)

func cleanCSS(css string) string {
	css = strings.TrimSpace(css)
	// Removing a comment can join the two halves of another
	for strings.Contains(css, "/*") {
		css = cssComment.ReplaceAllString(css, " ")
	}
	return cssPathData.ReplaceAllString(css, "${1}x-d$2")
}

func translate(x, y float64) string { return "translate(" + format(x, y) + ")" }

func format(vals ...float64) string {
	s := make([]string, len(vals))
	for i, v := range vals {
		s[i] = strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strings.Join(s, " ")
}
