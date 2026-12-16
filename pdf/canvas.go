package pdf

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// PaperSizes are the named paper sizes in points, as CPDF::$PAPER_SIZES.
var PaperSizes = map[string][4]float64{
	"4a0": {0, 0, 4767.87, 6740.79}, "2a0": {0, 0, 3370.39, 4767.87}, "a0": {0, 0, 2383.94, 3370.39},
	"a1": {0, 0, 1683.78, 2383.94}, "a2": {0, 0, 1190.55, 1683.78}, "a3": {0, 0, 841.89, 1190.55},
	"a4": {0, 0, 595.28, 841.89}, "a5": {0, 0, 419.53, 595.28}, "a6": {0, 0, 297.64, 419.53},
	"a7": {0, 0, 209.76, 297.64}, "a8": {0, 0, 147.40, 209.76}, "a9": {0, 0, 104.88, 147.40},
	"a10": {0, 0, 73.70, 104.88}, "b0": {0, 0, 2834.65, 4008.19}, "b1": {0, 0, 2004.09, 2834.65},
	"b2": {0, 0, 1417.32, 2004.09}, "b3": {0, 0, 1000.63, 1417.32}, "b4": {0, 0, 708.66, 1000.63},
	"b5": {0, 0, 498.90, 708.66}, "b6": {0, 0, 354.33, 498.90}, "b7": {0, 0, 249.45, 354.33},
	"b8": {0, 0, 175.75, 249.45}, "b9": {0, 0, 124.72, 175.75}, "b10": {0, 0, 87.87, 124.72},
	"c0": {0, 0, 2599.37, 3676.54}, "c1": {0, 0, 1836.85, 2599.37}, "c2": {0, 0, 1298.27, 1836.85},
	"c3": {0, 0, 918.43, 1298.27}, "c4": {0, 0, 649.13, 918.43}, "c5": {0, 0, 459.21, 649.13},
	"c6": {0, 0, 323.15, 459.21}, "c7": {0, 0, 229.61, 323.15}, "c8": {0, 0, 161.57, 229.61},
	"c9": {0, 0, 113.39, 161.57}, "c10": {0, 0, 79.37, 113.39}, "ra0": {0, 0, 2437.80, 3458.27},
	"ra1": {0, 0, 1729.13, 2437.80}, "ra2": {0, 0, 1218.90, 1729.13}, "ra3": {0, 0, 864.57, 1218.90},
	"ra4": {0, 0, 609.45, 864.57}, "sra0": {0, 0, 2551.18, 3628.35}, "sra1": {0, 0, 1814.17, 2551.18},
	"sra2": {0, 0, 1275.59, 1814.17}, "sra3": {0, 0, 907.09, 1275.59}, "sra4": {0, 0, 637.80, 907.09},
	"letter": {0, 0, 612.00, 792.00}, "half-letter": {0, 0, 396.00, 612.00}, "legal": {0, 0, 612.00, 1008.00},
	"ledger": {0, 0, 1224.00, 792.00}, "tabloid": {0, 0, 792.00, 1224.00}, "executive": {0, 0, 521.86, 756.00},
	"folio": {0, 0, 612.00, 936.00}, "commercial #10 envelope": {0, 0, 684.00, 297.00},
	"catalog #10 1/2 envelope": {0, 0, 648.00, 864.00}, "8.5x11": {0, 0, 612.00, 792.00},
	"8.5x14": {0, 0, 612.00, 1008.00}, "11x17": {0, 0, 792.00, 1224.00},
}

// PaperSize returns the media box of a named paper (letter when unknown) in an orientation.
func PaperSize(name, orientation string) [4]float64 {
	size, ok := PaperSizes[strings.ToLower(name)]
	if !ok {
		size = PaperSizes["letter"]
	}
	if strings.EqualFold(orientation, "landscape") {
		size[2], size[3] = size[3], size[2]
	}
	return size
}

// CanvasOptions are the dompdf options the adapter reads.
type CanvasOptions struct {
	Producer        string // the Producer entry; Cpdf's default when empty
	FontCache       string
	TempDir         string
	FontSubsetting  bool
	FontHeightRatio float64
	Now             time.Time // creation date; zero means now
}

// CanvasColor is a dompdf colour: RGB or CMYK components and an optional alpha.
type CanvasColor struct {
	Color
	Alpha    float64
	HasAlpha bool
}

// Images resolves image files for Canvas.Image, as Helpers::dompdf_getimagesize and the GD conversions do.
type Images interface {
	// Type returns the image type of a file: jpeg, png, gif, bmp, webp, svg, or "" when unknown.
	Type(file string) string
	// ToPNG converts a GIF, BMP or WebP file to PNG and returns the PNG file, or "" when it can't.
	ToPNG(file, typ string) string
	// BrokenImage is the image drawn when a conversion fails.
	BrokenImage() string
	// DrawSVG draws an SVG file on the PDF, and reports false when it can't.
	DrawSVG(c *Cpdf, file string, x, y, w, h float64) bool
}

// Canvas is a port of dompdf's Adapter\CPDF: the drawing API the renderer uses, with the origin at the top
// left and y growing downwards, over a Cpdf document.
type Canvas struct {
	pdf            *Cpdf
	opts           CanvasOptions
	width, height  float64
	pageNumber     int
	pageCount      int
	pages          []int
	currentOpacity float64

	Images Images
}

// NewCanvas starts a document of the given media box.
func NewCanvas(size [4]float64, opts CanvasOptions) *Canvas {
	c := &Canvas{opts: opts, currentOpacity: 1}
	c.pdf = New(size, true, opts.FontCache, opts.TempDir)
	if opts.Producer != "" {
		c.pdf.AddInfo("Producer", opts.Producer)
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	t := now.Format("20060102150405-0700")
	t = t[:len(t)-2] + "'" + t[len(t)-2:] + "'"
	c.pdf.AddInfo("CreationDate", "D:"+t)
	c.pdf.AddInfo("ModDate", "D:"+t)
	c.width = size[2] - size[0]
	c.height = size[3] - size[1]
	c.pageNumber, c.pageCount = 1, 1
	c.pages = []int{c.pdf.FirstPageID()}
	return c
}

// PDF returns the underlying Cpdf.
func (c *Canvas) PDF() *Cpdf { return c.pdf }

func (c *Canvas) AddInfo(label, value string) { c.pdf.AddInfo(label, value) }

// OpenObject starts a loose object (drawn on pages it's added to) and returns its ID.
func (c *Canvas) OpenObject() int {
	id := c.pdf.OpenObject()
	c.pdf.SaveState(0)
	return id
}

func (c *Canvas) ReopenObject(id int) {
	c.pdf.ReopenObject(id)
	c.pdf.SaveState(0)
}

func (c *Canvas) CloseObject() {
	c.pdf.RestoreState(0)
	c.pdf.CloseObject()
}

func (c *Canvas) AddObject(id int, where string) { c.pdf.AddObject(id, where) }
func (c *Canvas) StopObject(id int)              { c.pdf.StopObject(id) }

func (c *Canvas) Width() float64      { return c.width }
func (c *Canvas) Height() float64     { return c.height }
func (c *Canvas) PageNumber() int     { return c.pageNumber }
func (c *Canvas) PageCount() int      { return c.pageCount }
func (c *Canvas) SetPageNumber(n int) { c.pageNumber = n }
func (c *Canvas) SetPageCount(n int)  { c.pageCount = n }

func colorAlpha(col CanvasColor) float64 {
	if col.HasAlpha {
		return col.Alpha
	}
	return 1
}

func (c *Canvas) setStrokeColor(col CanvasColor) {
	c.pdf.SetStrokeColor(col.Color, false)
	c.pdf.SetLineTransparency("Normal", colorAlpha(col)*c.currentOpacity)
}

func (c *Canvas) setFillColor(col CanvasColor) {
	c.pdf.SetColor(col.Color, false)
	c.pdf.SetFillTransparency("Normal", colorAlpha(col)*c.currentOpacity)
}

// SetOpacity sets the opacity applied on top of colour alphas.
func (c *Canvas) SetOpacity(opacity float64, mode string) {
	c.pdf.SetLineTransparency(mode, opacity)
	c.pdf.SetFillTransparency(mode, opacity)
	c.currentOpacity = opacity
}

// SetDefaultView sets where the document opens.
func (c *Canvas) SetDefaultView(view string, a, b, d float64) { c.pdf.OpenHere(view, a, b, d) }

func (c *Canvas) y(y float64) float64 { return c.height - y }

// Line strokes a line. The style is a dash pattern: empty writes "[ ] 0 d" (dompdf's default), nil writes no
// dash operator at all (dompdf passing null).
func (c *Canvas) Line(x1, y1, x2, y2 float64, col CanvasColor, width float64, style []float64, cap string) {
	if cap == "" {
		cap = "butt"
	}
	c.setStrokeColor(col)
	c.pdf.SetLineStyle(width, cap, "", style, 0)
	c.pdf.Line(x1, c.y(y1), x2, c.y(y2), true)
	c.pdf.SetLineTransparency("Normal", c.currentOpacity)
}

// Arc strokes an elliptical arc.
func (c *Canvas) Arc(x, y, r1, r2, astart, aend float64, col CanvasColor, width float64, style []float64, cap string) {
	if cap == "" {
		cap = "butt"
	}
	c.setStrokeColor(col)
	c.pdf.SetLineStyle(width, cap, "", style, 0)
	c.pdf.Ellipse(x, c.y(y), r1, r2, 0, 8, astart, aend, false, false, true, false)
	c.pdf.SetLineTransparency("Normal", c.currentOpacity)
}

// Rectangle strokes a rectangle.
func (c *Canvas) Rectangle(x1, y1, w, h float64, col CanvasColor, width float64, style []float64, cap string) {
	if cap == "" {
		cap = "butt"
	}
	c.setStrokeColor(col)
	c.pdf.SetLineStyle(width, cap, "", style, 0)
	c.pdf.Rectangle(x1, c.y(y1)-h, w, h)
	c.pdf.SetLineTransparency("Normal", c.currentOpacity)
}

// FilledRectangle fills a rectangle.
func (c *Canvas) FilledRectangle(x1, y1, w, h float64, col CanvasColor) {
	c.setFillColor(col)
	c.pdf.FilledRectangle(x1, c.y(y1)-h, w, h)
	c.pdf.SetFillTransparency("Normal", c.currentOpacity)
}

func (c *Canvas) ClippingRectangle(x1, y1, w, h float64) {
	c.pdf.ClippingRectangle(x1, c.y(y1)-h, w, h)
}

func (c *Canvas) ClippingRoundRectangle(x1, y1, w, h, rTL, rTR, rBR, rBL float64) {
	c.pdf.ClippingRectangleRounded(x1, c.y(y1)-h, w, h, rTL, rTR, rBR, rBL)
}

func (c *Canvas) ClippingPolygon(points []float64) {
	p := append([]float64(nil), points...)
	for i := 1; i < len(p); i += 2 {
		p[i] = c.y(p[i])
	}
	c.pdf.ClippingPolygon(p)
}

func (c *Canvas) ClippingEnd()                       { c.pdf.ClippingEnd() }
func (c *Canvas) Save()                              { c.pdf.SaveState(0) }
func (c *Canvas) Restore()                           { c.pdf.RestoreState(0) }
func (c *Canvas) Rotate(angle, x, y float64)         { c.pdf.Rotate(angle, x, y) }
func (c *Canvas) Skew(ax, ay, x, y float64)          { c.pdf.Skew(ax, ay, x, y) }
func (c *Canvas) Scale(sx, sy, x, y float64)         { c.pdf.Scale(sx, sy, x, y) }
func (c *Canvas) Translate(tx, ty float64)           { c.pdf.Translate(tx, ty) }
func (c *Canvas) Transform(a, b, d, e, f, g float64) { c.pdf.Transform([6]float64{a, b, d, e, f, g}) }

// Polygon draws a polygon. With width set (and fill off) the outline uses square caps and miter joins.
func (c *Canvas) Polygon(points []float64, col CanvasColor, width *float64, style []float64, fill bool) {
	c.setFillColor(col)
	c.setStrokeColor(col)
	if !fill && width != nil {
		c.pdf.SetLineStyle(*width, "square", "miter", style, 0)
	}
	p := append([]float64(nil), points...)
	for i := 1; i < len(p); i += 2 {
		p[i] = c.y(p[i])
	}
	c.pdf.Polygon(p, fill)
	c.pdf.SetFillTransparency("Normal", c.currentOpacity)
	c.pdf.SetLineTransparency("Normal", c.currentOpacity)
}

// Circle draws a circle.
func (c *Canvas) Circle(x, y, r float64, col CanvasColor, width *float64, style []float64, fill bool) {
	c.setFillColor(col)
	c.setStrokeColor(col)
	if !fill && width != nil {
		c.pdf.SetLineStyle(*width, "round", "round", style, 0)
	}
	c.pdf.Ellipse(x, c.y(y), r, 0, 0, 8, 0, 360, true, fill, true, false)
	c.pdf.SetFillTransparency("Normal", c.currentOpacity)
	c.pdf.SetLineTransparency("Normal", c.currentOpacity)
}

// Image draws an image file of a type the Images resolver knows.
func (c *Canvas) Image(img string, x, y, w, h float64) {
	typ := ""
	if c.Images != nil {
		typ = c.Images.Type(img)
	}
	switch typ {
	case "jpeg":
		c.pdf.AddJpegFromFile(img, x, c.y(y)-h, w, h)
	case "webp", "gif", "bmp":
		png := c.Images.ToPNG(img, typ)
		if png == "" {
			c.Image(c.Images.BrokenImage(), x, y, w, h)
			return
		}
		c.pdf.AddPngFromFile(png, x, c.y(y)-h, w, h)
	case "png":
		c.pdf.AddPngFromFile(img, x, c.y(y)-h, w, h)
	case "svg":
		if !c.Images.DrawSVG(c.pdf, img, x, c.y(y)-h, w, h) {
			c.Images.DrawSVG(c.pdf, c.Images.BrokenImage(), x, c.y(y)-h, w, h)
		}
	}
}

// Text writes text with its top at y.
func (c *Canvas) Text(x, y float64, text, font string, size float64, col CanvasColor, wordSpace, charSpace, angle float64) {
	c.setFillColor(col)
	c.pdf.SelectFont(font, true, c.opts.FontSubsetting)
	c.pdf.AddText(x, c.y(y)-c.pdf.FontHeight(size), size, text, angle, wordSpace, charSpace)
	c.pdf.SetFillTransparency("Normal", c.currentOpacity)
}

func (c *Canvas) Javascript(code string) { c.pdf.AddJavascript(code) }

// CpdfAddImagePng is get_cpdf()->addImagePng($gd, $key, $x, $y, $w, $h) with PDF coordinates, as
// AbstractRenderer::_background_image draws GD backgrounds.
func (c *Canvas) CpdfAddImagePng(png []byte, key string, x, y, w, h float64) {
	c.pdf.AddImagePng(png, key, x, y, w, h, false, false)
}

// AddNamedDest adds a named destination on the current page.
func (c *Canvas) AddNamedDest(name string) { c.pdf.AddDestination(name, "Fit", 0, 0, 0) }

// AddLink adds a link over a box: to a named destination for "#name", else to a URL.
func (c *Canvas) AddLink(url string, x, y, width, height float64) {
	y = c.y(y) - height
	if strings.HasPrefix(url, "#") {
		if name := url[1:]; name != "" {
			c.pdf.AddInternalLink(name, x, y, x+width, y+height)
		}
	} else {
		c.pdf.AddLink(url, x, y, x+width, y+height)
	}
}

// FontSupportsChar reports whether a font has a glyph for a character (one UTF-8 character).
func (c *Canvas) FontSupportsChar(font, char string) bool {
	if char == "" {
		return true
	}
	c.pdf.SelectFont(font, false, c.opts.FontSubsetting)
	f := c.pdf.Fonts(font)
	if f == nil {
		return false
	}
	code := uniord(char)
	if !f.IsUnicode {
		if b, ok := cp1252High[rune(code)]; ok {
			code = int(b)
		}
		if code > 0xFF {
			return false
		}
	}
	return f.HasChar(code)
}

// uniord is Helpers::uniord (mb_ord) for UTF-8: the code point of the first character.
func uniord(s string) int {
	r, _ := utf8.DecodeRuneInString(s)
	return int(r)
}

// TextWidth returns the width of text in a font.
func (c *Canvas) TextWidth(text, font string, size, wordSpacing, charSpacing float64) float64 {
	c.pdf.SelectFont(font, true, c.opts.FontSubsetting)
	return c.pdf.TextWidth(size, text, wordSpacing, charSpacing)
}

// FontHeight returns the font height times font_height_ratio.
func (c *Canvas) FontHeight(font string, size float64) float64 {
	c.pdf.SelectFont(font, true, c.opts.FontSubsetting)
	return c.pdf.FontHeight(size) * c.opts.FontHeightRatio
}

// FontBaseline returns the font height without the ratio.
func (c *Canvas) FontBaseline(font string, size float64) float64 {
	return c.FontHeight(font, size) / c.opts.FontHeightRatio
}

// PageScript runs a callback on every page, with the page drawn into.
func (c *Canvas) PageScript(fn func(pageNumber, pageCount int, canvas *Canvas)) {
	for i, pid := range c.pages {
		c.ReopenObject(pid)
		fn(i+1, c.pageCount, c)
		c.CloseObject()
	}
}

// PageText writes text on every page, replacing {PAGE_NUM} and {PAGE_COUNT}.
func (c *Canvas) PageText(x, y float64, text, font string, size float64, col CanvasColor, wordSpace, charSpace, angle float64) {
	c.PageScript(func(n, count int, _ *Canvas) {
		t := strings.NewReplacer("{PAGE_NUM}", strconv.Itoa(n), "{PAGE_COUNT}", strconv.Itoa(count)).Replace(text)
		c.Text(x, y, t, font, size, col, wordSpace, charSpace, angle)
	})
}

// PageLine draws a line on every page.
func (c *Canvas) PageLine(x1, y1, x2, y2 float64, col CanvasColor, width float64, style []float64) {
	c.PageScript(func(int, int, *Canvas) {
		c.Line(x1, y1, x2, y2, col, width, style, "butt")
	})
}

// NewPage adds a page and returns its content object.
func (c *Canvas) NewPage() int {
	c.pageNumber++
	c.pageCount++
	id := c.pdf.NewPage()
	c.pages = append(c.pages, id)
	return id
}

// Output returns the PDF, compressed unless compress is false.
func (c *Canvas) Output(compress bool) []byte { return c.pdf.Output(!compress) }
