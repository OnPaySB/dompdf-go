package pdf

import (
	"bytes"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
)

// This file isn't part of Cpdf: it writes the form XObjects an SVG image is drawn with, and the graphics
// states, shadings and soft masks their content names.

// Resources lists what the content of a form names. The zero value is empty.
type Resources struct {
	kinds [5][]resource
}

type resource struct {
	name string
	id   int
}

// ResourceKind is a subdictionary of a resource dictionary.
type ResourceKind int

// The resource kinds a form can use.
const (
	FontResource ResourceKind = iota
	StateResource
	PatternResource
	ShadingResource
	FormResource
)

var resourceKeys = [...]string{"Font", "ExtGState", "Pattern", "Shading", "XObject"}
var resourcePrefixes = [...]string{"F", "GS", "P", "SH", "X"}

// Use adds an object to the resources and returns the name the content calls it by.
func (r *Resources) Use(kind ResourceKind, id int) string {
	name := resourcePrefixes[kind] + strconv.Itoa(id)
	for _, e := range r.kinds[kind] {
		if e.id == id {
			return name
		}
	}
	r.kinds[kind] = append(r.kinds[kind], resource{name, id})
	return name
}

func (r *Resources) dict() string {
	var b strings.Builder
	b.WriteString("<<")
	for kind, list := range r.kinds {
		if len(list) == 0 {
			continue
		}
		b.WriteString(" /" + resourceKeys[kind] + " <<")
		for _, e := range list {
			b.WriteString(" /" + e.name + " " + strconv.Itoa(e.id) + " 0 R")
		}
		b.WriteString(" >>")
	}
	b.WriteString(" >>")
	return b.String()
}

// Form is the content of a form XObject.
type Form struct {
	Content   []byte
	BBox      [4]float64
	Resources *Resources
	// Matrix maps the content to the space of the caller; the zero value means the identity.
	Matrix [6]float64
	// Group composites the content as one object before it's painted.
	Group bool
	// Gray makes the group compute in gray, as the group of a luminosity mask.
	Gray bool
}

// AddFormXObject writes a form XObject and returns its object ID.
func (c *Cpdf) AddFormXObject(f Form) int {
	c.numObj++
	id := c.numObj
	o := c.oContentsNew(id, 0, false)
	o.c = f.Content
	o.info.set("Type", "/XObject")
	o.info.set("Subtype", "/Form")
	o.info.set("BBox", "["+nums(f.BBox[:]...)+"]")
	if f.Matrix != [6]float64{} {
		o.info.set("Matrix", "["+nums(f.Matrix[:]...)+"]")
	}
	if f.Group {
		cs := "/DeviceRGB"
		if f.Gray {
			cs = "/DeviceGray"
		}
		o.info.set("Group", "<< /S /Transparency /CS "+cs+" >>")
	}
	if f.Resources != nil {
		o.info.set("Resources", f.Resources.dict())
	}
	return id
}

// PlaceNamedForm draws the form registered under key in the box x, y, w, h, and reports false when there is
// none. The form has to map its content to the unit square, as an image does.
func (c *Cpdf) PlaceNamedForm(key string, x, y, w, h float64) bool {
	label, ok := c.formLabels[key]
	if ok {
		c.placeImage(label, x, y, w, h, false)
	}
	return ok
}

// NameForm registers a form under a key for PlaceNamedForm.
func (c *Cpdf) NameForm(key string, id int) {
	if c.formLabels == nil {
		c.formLabels = map[string]string{}
	}
	label := resourcePrefixes[FormResource] + strconv.Itoa(id)
	c.formLabels[key] = label
	p := c.pagesObj(c.currentNode)
	p.xObjects = append(p.xObjects, xobjRef{objNum: id, label: label})
}

// FillOpacity returns the current fill opacity, which applies to images and forms too.
func (c *Cpdf) FillOpacity() float64 {
	if c.currentFillTrans == nil {
		return 1
	}
	return c.currentFillTrans.opacity
}

// dictObj is an object without a stream, written as it is.
type dictObj struct{ body string }

func (o *dictObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, o.body...)
	return append(b, "\nendobj"...)
}

// addDict writes a dictionary once: equal dictionaries share an object.
func (c *Cpdf) addDict(body string) int {
	if id, ok := c.dicts[body]; ok {
		return id
	}
	if c.dicts == nil {
		c.dicts = map[string]int{}
	}
	c.numObj++
	c.setObject(c.numObj, &dictObj{body})
	c.dicts[body] = c.numObj
	return c.numObj
}

// AddAlphaState writes a graphics state with a fill and a stroke opacity, and returns its object ID.
func (c *Cpdf) AddAlphaState(fill, stroke float64) int {
	return c.addDict("<< /Type /ExtGState /ca " + nums(unit(fill)) + " /CA " + nums(unit(stroke)) + " >>")
}

// AddMaskState writes a graphics state that masks with the luminosity of a gray form, and returns its object
// ID.
func (c *Cpdf) AddMaskState(form int) int {
	return c.addDict("<< /Type /ExtGState /SMask << /Type /Mask /S /Luminosity /G " + strconv.Itoa(form) + " 0 R >> >>")
}

// ColorStop is a colour of a gradient: one component for gray, three for RGB.
type ColorStop struct {
	Offset float64
	Color  []float64
}

// AddShading writes an axial (type 2) or radial (type 3) shading and returns its object ID. There has to be at
// least one stop.
func (c *Cpdf) AddShading(typ int, coords []float64, stops []ColorStop) int {
	cs := "/DeviceRGB"
	if len(stops[0].Color) == 1 {
		cs = "/DeviceGray"
	}
	return c.addDict("<< /ShadingType " + strconv.Itoa(typ) + " /ColorSpace " + cs + " /Coords [" + nums(coords...) +
		"] /Function " + strconv.Itoa(c.addStops(stops)) + " 0 R /Extend [true true] >>")
}

// AddPattern writes a shading pattern and returns its object ID.
func (c *Cpdf) AddPattern(shading int, matrix [6]float64) int {
	return c.addDict("<< /Type /Pattern /PatternType 2 /Matrix [" + nums(matrix[:]...) + "] /Shading " +
		strconv.Itoa(shading) + " 0 R >>")
}

// addStops writes the function of a gradient: linear between neighbouring stops.
func (c *Cpdf) addStops(stops []ColorStop) int {
	list := make([]ColorStop, 0, len(stops)+2)
	last := 0.0
	for _, s := range stops {
		s.Offset = max(last, unit(s.Offset))
		last = s.Offset
		list = append(list, s)
	}
	if list[0].Offset > 0 {
		list = append([]ColorStop{{0, list[0].Color}}, list...)
	}
	if last < 1 {
		list = append(list, ColorStop{1, list[len(list)-1].Color})
	}

	var funcs, bounds, encode []string
	for i := 1; i < len(list); i++ {
		a, b := list[i-1], list[i]
		if a.Offset == b.Offset {
			continue // a hard edge: the next pair starts with the new colour
		}
		if len(funcs) > 0 {
			bounds = append(bounds, nums(a.Offset))
		}
		funcs = append(funcs, "<< /FunctionType 2 /Domain [0 1] /C0 ["+nums(a.Color...)+"] /C1 ["+nums(b.Color...)+"] /N 1 >>")
		encode = append(encode, "0 1")
	}
	if len(funcs) == 1 {
		return c.addDict(funcs[0])
	}
	return c.addDict("<< /FunctionType 3 /Domain [0 1] /Functions [" + strings.Join(funcs, " ") + "] /Bounds [" +
		strings.Join(bounds, " ") + "] /Encode [" + strings.Join(encode, " ") + "] >>")
}

// TextOperators selects a font and returns its resource and the operators that show text in it, for the
// content of a form. The text matrix and the colour are the caller's.
func (c *Cpdf) TextOperators(res *Resources, font string, size float64, text string) string {
	c.SelectFont(font, true, true)
	f := c.fonts[c.currentFont]
	if f == nil {
		return ""
	}
	var data []byte
	if f.IsUnicode {
		data = utf8toUTF16BE(text, false)
	} else {
		data = []byte(toWindows1252(text))
	}
	if f.isSubsetting {
		c.registerText(c.currentFont, text)
	}
	id := 0
	for _, ref := range c.pagesObj(c.currentNode).fonts {
		if ref.fontNum == f.FontNum {
			id = ref.objNum
		}
	}
	if id == 0 {
		return ""
	}
	return "/" + res.Use(FontResource, id) + " " + nums(size) + " Tf <" + hex.EncodeToString(data) + "> Tj"
}

func unit(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	return min(v, 1)
}

// nums formats numbers for a PDF, where NaN, infinities and exponents have no notation.
func nums(vals ...float64) string {
	var b []byte
	for i, v := range vals {
		if i > 0 {
			b = append(b, ' ')
		}
		if math.IsNaN(v) || math.Abs(v) > 1e9 || math.Abs(v) < 1e-9 {
			v = 0
		}
		b = strconv.AppendFloat(b, v, 'f', 9, 64)
		b = bytes.TrimRight(b, "0")
		b = bytes.TrimRight(b, ".")
	}
	return string(b)
}
