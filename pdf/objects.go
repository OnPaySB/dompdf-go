package pdf

import (
	"encoding/base64"
	"strconv"
)

// object is one PDF object. out appends its serialised form, as Cpdf's o_<type>($id, 'out').
type object interface {
	out(c *Cpdf, id int, b []byte) []byte
}

// kv is an entry of an ordered dictionary, as a PHP array keeps insertion order.
type kv struct {
	k, v string
}

type kvList []kv

func (l *kvList) set(k, v string) {
	for i := range *l {
		if (*l)[i].k == k {
			(*l)[i].v = v
			return
		}
	}
	*l = append(*l, kv{k, v})
}

func (l kvList) get(k string) (string, bool) {
	for _, e := range l {
		if e.k == k {
			return e.v, true
		}
	}
	return "", false
}

func objHeader(b []byte, id int) []byte {
	b = append(b, '\n')
	b = strconv.AppendInt(b, int64(id), 10)
	return append(b, " 0 obj\n"...)
}

func appendRef(b []byte, id int) []byte {
	b = strconv.AppendInt(b, int64(id), 10)
	return append(b, " 0 R"...)
}

// Catalog

type catalogObj struct {
	info []kvInt // outlines, pages, viewerPreferences, openHere, names, acroform
}

type kvInt struct {
	k string
	v int
}

func (o *catalogObj) set(k string, v int) {
	for i := range o.info {
		if o.info[i].k == k {
			o.info[i].v = v
			return
		}
	}
	o.info = append(o.info, kvInt{k, v})
}

func (o *catalogObj) get(k string) (int, bool) {
	for _, e := range o.info {
		if e.k == k {
			return e.v, true
		}
	}
	return 0, false
}

func (c *Cpdf) oCatalogNew(id int) {
	c.setObject(id, &catalogObj{})
	c.catalogID = id
}

func (c *Cpdf) catalog() *catalogObj { return c.objects[c.catalogID].(*catalogObj) }

func (o *catalogObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< /Type /Catalog"...)
	for _, e := range o.info {
		switch e.k {
		case "outlines":
			b = appendRef(append(b, "\n/Outlines "...), e.v)
		case "pages":
			b = appendRef(append(b, "\n/Pages "...), e.v)
		case "viewerPreferences":
			b = appendRef(append(b, "\n/ViewerPreferences "...), e.v)
		case "openHere":
			b = appendRef(append(b, "\n/OpenAction "...), e.v)
		case "names":
			b = appendRef(append(b, "\n/Names "...), e.v)
		case "acroform":
			b = appendRef(append(b, "\n/AcroForm "...), e.v)
		case "metadata":
			b = appendRef(append(b, "\n/Metadata "...), e.v)
		}
	}
	return append(b, " >>\nendobj"...)
}

// Outlines

type outlinesObj struct {
	outlines []int
}

func (c *Cpdf) oOutlinesNew(id int) {
	c.setObject(id, &outlinesObj{})
	c.catalog().set("outlines", id)
}

func (o *outlinesObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	if len(o.outlines) == 0 {
		return append(b, "<< /Type /Outlines /Count 0 >>\nendobj"...)
	}
	b = append(b, "<< /Type /Outlines /Kids ["...)
	for _, v := range o.outlines {
		b = append(appendRef(b, v), ' ')
	}
	b = append(b, "] /Count "...)
	b = strconv.AppendInt(b, int64(len(o.outlines)), 10)
	return append(b, " >>\nendobj"...)
}

// Pages

type fontRef struct{ objNum, fontNum int }
type gsRef struct{ objNum, stateNum int }
type xobjRef struct {
	objNum int
	label  string
}

type pagesObj struct {
	pages       []int
	procset     int
	hasProcset  bool
	fonts       []fontRef
	extGStates  []gsRef
	xObjects    []xobjRef
	mediaBox    [4]float64
	hasMediaBox bool
}

func (c *Cpdf) oPagesNew(id int) {
	c.setObject(id, &pagesObj{})
	c.catalog().set("pages", id)
}

func (c *Cpdf) pagesObj(id int) *pagesObj { return c.objects[id].(*pagesObj) }

func (o *pagesObj) setMediaBox(c *Cpdf, box [4]float64) {
	o.mediaBox = box
	o.hasMediaBox = true
	c.currentPageSize = [2]float64{box[2], box[3]}
}

func appendBox(b []byte, box [4]float64, prec int) []byte {
	for i, v := range box {
		if i > 0 {
			b = append(b, ' ')
		}
		b = appendF(b, v, prec)
	}
	return b
}

func (o *pagesObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	if len(o.pages) == 0 {
		return append(b, "<< /Type /Pages\n/Count 0\n>>\nendobj"...)
	}
	b = append(b, "<< /Type /Pages\n/Kids ["...)
	for _, v := range o.pages {
		b = append(appendRef(b, v), '\n')
	}
	b = append(b, "]\n/Count "...)
	b = strconv.AppendInt(b, int64(len(o.pages)), 10)
	if len(o.fonts) > 0 || o.hasProcset || len(o.extGStates) > 0 {
		b = append(b, "\n/Resources <<"...)
		if o.hasProcset {
			b = appendRef(append(b, "\n/ProcSet "...), o.procset)
		}
		b = appendResources(b, o.fonts, o.xObjects, o.extGStates)
		b = append(b, "\n>>"...)
		if o.hasMediaBox {
			b = append(b, "\n/MediaBox ["...)
			b = appendBox(b, o.mediaBox, 3)
			b = append(b, ']')
		}
	}
	return append(b, "\n >>\nendobj"...)
}

func appendResources(b []byte, fonts []fontRef, xobjs []xobjRef, gstates []gsRef) []byte {
	if len(fonts) > 0 {
		b = append(b, "\n/Font << "...)
		for _, f := range fonts {
			b = append(b, "\n/F"...)
			b = strconv.AppendInt(b, int64(f.fontNum), 10)
			b = appendRef(append(b, ' '), f.objNum)
		}
		b = append(b, "\n>>"...)
	}
	if len(xobjs) > 0 {
		b = append(b, "\n/XObject << "...)
		for _, x := range xobjs {
			b = append(b, "\n/"...)
			b = append(b, x.label...)
			b = appendRef(append(b, ' '), x.objNum)
		}
		b = append(b, "\n>>"...)
	}
	if len(gstates) > 0 {
		b = append(b, "\n/ExtGState << "...)
		for _, g := range gstates {
			b = append(b, "\n/GS"...)
			b = strconv.AppendInt(b, int64(g.stateNum), 10)
			b = appendRef(append(b, ' '), g.objNum)
		}
		b = append(b, "\n>>"...)
	}
	return b
}

// Procset

type procsetObj struct {
	labels []string
}

func (c *Cpdf) oProcsetNew(id int) {
	c.setObject(id, &procsetObj{labels: []string{"PDF", "Text"}})
	p := c.pagesObj(c.currentNode)
	p.procset, p.hasProcset = id, true
	c.procsetObjectID = id
}

func (c *Cpdf) oProcsetAdd(id int, label string) {
	o := c.objects[id].(*procsetObj)
	for _, l := range o.labels {
		if l == label {
			return
		}
	}
	o.labels = append(o.labels, label)
}

func (o *procsetObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, '[')
	for _, l := range o.labels {
		b = append(b, '/')
		b = append(b, l...)
		b = append(b, ' ')
	}
	return append(b, "]\nendobj"...)
}

// Info

type infoObj struct {
	entries kvList
}

func (c *Cpdf) oInfoNew(id int) {
	c.infoObject = id
	c.setObject(id, &infoObj{entries: kvList{
		{"Producer", "CPDF (dompdf)"},
		{"CreationDate", "D:" + nowDate()},
	}})
}

func (o *infoObj) out(c *Cpdf, id int, b []byte) []byte {
	e := c.encStateReadOnly()
	encrypted := e != nil && e.encrypted
	if encrypted {
		c.EncryptInit(id)
	}
	b = objHeader(b, id)
	b = append(b, "<<\n"...)
	for _, e := range o.entries {
		b = append(b, '/')
		b = append(b, e.k...)
		b = append(b, " ("...)
		v := e.v
		if e.k != "CreationDate" && e.k != "ModDate" {
			v = string(utf8toUTF16BE(v, true))
		}
		if encrypted {
			v = c.EncryptOnly(v)
		}
		b = append(b, c.filterText(v, false, false)...)
		b = append(b, ")\n"...)
	}
	return append(b, ">>\nendobj"...)
}

// AddInfo sets an entry of the document information dictionary. Empty values are ignored.
func (c *Cpdf) AddInfo(label, value string) {
	if value != "" {
		c.objects[c.infoObject].(*infoObj).entries.set(label, value)
	}
}

// Info returns an entry of the document information dictionary.
func (c *Cpdf) Info(label string) string {
	v, _ := c.objects[c.infoObject].(*infoObj).entries.get(label)
	return v
}

// Destinations

type destinationObj struct {
	str  string
	page int
}

func (o *destinationObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, '[')
	b = appendRef(b, o.page)
	b = append(b, " /"...)
	b = append(b, o.str...)
	return append(b, "]\nendobj"...)
}

func destinationString(style string, p1, p2, p3 float64) string {
	tmp := ""
	switch style {
	case "XYZ", "FitR":
		tmp = " " + PHPFloat(p3) + tmp
		fallthrough
	case "FitH", "FitV", "FitBH", "FitBV":
		tmp = " " + PHPFloat(p1) + " " + PHPFloat(p2) + tmp
		fallthrough
	case "Fit", "FitB":
		return style + tmp
	}
	return ""
}

func (c *Cpdf) oDestinationNew(id int, style string, page int, p1, p2, p3 float64) {
	c.setObject(id, &destinationObj{str: destinationString(style, p1, p2, p3), page: page})
}

// AddDestination creates a named destination on the current page, for internal links.
func (c *Cpdf) AddDestination(label, style string, a, b, d float64) {
	c.numObj++
	c.oDestinationNew(c.numObj, style, c.currentPage, a, b, d)
	c.destinations[label] = c.numObj
}

// OpenHere sets where the document opens.
func (c *Cpdf) OpenHere(style string, a, b, d float64) {
	c.numObj++
	c.oDestinationNew(c.numObj, style, c.currentPage, a, b, d)
	c.catalog().set("openHere", c.numObj)
}

// Actions and annotations

type actionObj struct {
	typ   string // URI or ilink
	url   string
	label string
}

func (o *actionObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< /Type /Action"...)
	switch o.typ {
	case "ilink":
		if d, ok := c.destinations[o.label]; ok {
			b = append(b, "\n/S /GoTo\n/D "...)
			b = appendRef(b, d)
		}
	case "URI":
		b = append(b, "\n/S /URI\n/URI ("...)
		b = append(b, c.filterText(c.EncStr(id, o.url), false, false)...)
		b = append(b, ')')
	}
	return append(b, "\n>>\nendobj"...)
}

type annotationObj struct {
	typ      string
	rect     [4]float64
	actionID int
}

func (o *annotationObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< /Type /Annot"...)
	if o.typ == "link" || o.typ == "ilink" {
		b = append(b, "\n/Subtype /Link"...)
	}
	b = append(b, "\n/F 4\n/A "...)
	b = appendRef(b, o.actionID)
	b = append(b, "\n/Border [0 0 0]\n/H /I\n/Rect [ "...)
	for _, v := range o.rect {
		b = appendF(b, v, 4)
		b = append(b, ' ')
	}
	return append(b, "]\n>>\nendobj"...)
}

func (c *Cpdf) oAnnotationNew(id int, typ, url, label string, rect [4]float64) {
	c.pageObj(c.currentPage).annots = append(c.pageObj(c.currentPage).annots, id)
	a := &annotationObj{typ: typ, rect: rect}
	c.setObject(id, a)
	c.numObj++
	if typ == "link" {
		c.setObject(c.numObj, &actionObj{typ: "URI", url: url})
	} else {
		c.setObject(c.numObj, &actionObj{typ: "ilink", label: label})
	}
	a.actionID = c.numObj
}

// AddLink adds a link annotation to a URL on the current page.
func (c *Cpdf) AddLink(url string, x0, y0, x1, y1 float64) {
	c.numObj++
	c.oAnnotationNew(c.numObj, "link", url, "", [4]float64{x0, y0, x1, y1})
}

// AddInternalLink adds a link annotation to a named destination on the current page.
func (c *Cpdf) AddInternalLink(label string, x0, y0, x1, y1 float64) {
	c.numObj++
	c.oAnnotationNew(c.numObj, "ilink", "", label, [4]float64{x0, y0, x1, y1})
}

// Pages

type pageObj struct {
	parent   int
	pageNum  int
	mediaBox [4]float64
	hasBox   bool
	contents []int
	annots   []int
}

func (c *Cpdf) pageObj(id int) *pageObj { return c.objects[id].(*pageObj) }

func (c *Cpdf) oPageNew(id int) {
	c.numPages++
	parent := c.pagesObj(c.currentNode)
	p := &pageObj{parent: c.currentNode, pageNum: c.numPages, mediaBox: parent.mediaBox, hasBox: parent.hasMediaBox}
	c.setObject(id, p)
	parent.pages = append(parent.pages, id)
	c.currentPage = id

	c.numObj++
	c.oContentsNew(c.numObj, id, false)
	c.setCurrentContents(c.numObj)
	p.contents = []int{c.numObj}

	match := "even"
	if c.numPages%2 == 1 {
		match = "odd"
	}
	for _, l := range c.addLooseObjects {
		if l.target == "all" || l.target == match {
			p.contents = append(p.contents, l.id)
		}
	}
}

func (o *pageObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< /Type /Page"...)
	if o.hasBox {
		b = append(b, "\n/MediaBox ["...)
		b = appendBox(b, o.mediaBox, 3)
		b = append(b, ']')
	}
	b = appendRef(append(b, "\n/Parent "...), o.parent)
	if o.annots != nil {
		b = append(b, "\n/Annots ["...)
		for _, a := range o.annots {
			b = appendRef(append(b, ' '), a)
		}
		b = append(b, " ]"...)
	}
	if len(o.contents) == 1 {
		b = appendRef(append(b, "\n/Contents "...), o.contents[0])
	} else if len(o.contents) > 1 {
		b = append(b, "\n/Contents [\n"...)
		for _, cid := range o.contents {
			b = append(appendRef(b, cid), '\n')
		}
		b = append(b, ']')
	}
	return append(b, "\n>>\nendobj"...)
}

// Contents streams

type contentsObj struct {
	c      []byte
	onPage int
	raw    bool
	info   kvList
}

func (c *Cpdf) oContentsNew(id, onPage int, raw bool) *contentsObj {
	o := &contentsObj{onPage: onPage, raw: raw}
	c.setObject(id, o)
	return o
}

func (c *Cpdf) setCurrentContents(id int) {
	c.currentContents = id
	c.contents, _ = c.objects[id].(*contentsObj)
	if c.contents == nil {
		// Drawing into a non-content object goes nowhere, as PHP would add a 'c' key nobody reads
		c.contents = &contentsObj{}
	}
}

func (o *contentsObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	if o.raw {
		b = append(b, o.c...)
	} else {
		b = append(b, "<<"...)
		data := o.c
		if c.compression {
			b = append(b, " /Filter /FlateDecode"...)
			data = gzcompress(data)
		}
		for _, e := range o.info {
			b = append(b, "\n/"...)
			b = append(b, e.k...)
			b = append(b, ' ')
			b = append(b, e.v...)
		}
		b = append(b, "\n/Length "...)
		b = strconv.AppendInt(b, int64(len(data)), 10)
		b = append(b, " >>\nstream\n"...)
		data = c.EncData(id, data)
		b = append(b, data...)
		b = append(b, "\nendstream"...)
	}
	return append(b, "\nendobj"...)
}

// JavaScript

type embedjsObj struct{ names string }

func (o *embedjsObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< \n/Names "...)
	b = append(b, o.names...)
	return append(b, "\n>>\nendobj"...)
}

type javascriptObj struct{ js string }

func (o *javascriptObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< \n/S /JavaScript\n/JS "...)
	b = append(b, o.js...)
	return append(b, "\n>>\nendobj"...)
}

// AddJavascript appends code run when the document opens.
func (c *Cpdf) AddJavascript(code string) { c.javascript += code }

type indirectRefsObj struct {
	refs []kvInt
}

func (o *indirectRefsObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< "...)
	for _, r := range o.refs {
		b = append(b, '/')
		b = append(b, r.k...)
		b = append(b, ' ')
		b = appendRef(b, r.v)
		b = append(b, ' ')
	}
	return append(b, ">>\nendobj"...)
}

func (c *Cpdf) indirectReferencesAdd(name string, ref int) {
	if c.indirectReferenceID == 0 {
		c.numObj++
		id := c.numObj
		c.catalog().set("names", id)
		c.setObject(id, &indirectRefsObj{refs: []kvInt{{name, ref}}})
		c.indirectReferenceID = id
		return
	}
	o := c.objects[c.indirectReferenceID].(*indirectRefsObj)
	for i := range o.refs {
		if o.refs[i].k == name {
			o.refs[i].v = ref
			return
		}
	}
	o.refs = append(o.refs, kvInt{name, ref})
}

// ExtGState

type gstate struct {
	bm      string
	key     string // CA or ca
	opacity float64
}

type extGStateObj struct {
	gs gstate
}

func (o *extGStateObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< /Type /ExtGState\n/BM "...)
	b = append(b, o.gs.bm...)
	b = append(b, "\n/"...)
	b = append(b, o.gs.key...)
	b = append(b, ' ')
	b = appendPHPFloat(b, o.gs.opacity)
	return append(b, "\n>>\nendobj"...)
}

// Images

type imageObj struct {
	info kvList
	data []byte
}

func (o *imageObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<<"...)
	for _, e := range o.info {
		b = append(b, "\n/"...)
		b = append(b, e.k...)
		b = append(b, ' ')
		b = append(b, e.v...)
	}
	b = append(b, "\n/Length "...)
	b = strconv.AppendInt(b, int64(len(o.data)), 10)
	b = append(b, ">>\nstream\n"...)
	b = append(b, c.EncData(id, o.data)...)
	return append(b, "\nendstream\nendobj"...)
}

// Fonts

type fontObj struct {
	name               string
	fontFileName       string
	subType            string
	isSubsetting       bool
	fontNum            int
	encoding           string
	encodingDictionary int
	toUnicode          int
	cidFont            int
	firstChar          string
	lastChar           string
	widths             string
	fontDescriptor     string
}

func (o *fontObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	if c.fonts[o.fontFileName].IsUnicode {
		b = append(b, "<</Type /Font\n/Subtype /Type0\n/BaseFont /"...)
		b = append(b, o.name...)
		b = append(b, "\n/Encoding /Identity-H\n/DescendantFonts ["...)
		b = appendRef(b, o.cidFont)
		b = append(b, "]\n/ToUnicode "...)
		b = appendRef(b, o.toUnicode)
		return append(b, "\n>>\nendobj"...)
	}
	b = append(b, "<< /Type /Font\n/Subtype /"...)
	b = append(b, o.subType...)
	b = append(b, "\n/Name /F"...)
	b = strconv.AppendInt(b, int64(o.fontNum), 10)
	b = append(b, "\n/BaseFont /"...)
	b = append(b, o.name...)
	b = append(b, '\n')
	if o.encodingDictionary != 0 {
		b = appendRef(append(b, "/Encoding "...), o.encodingDictionary)
		b = append(b, '\n')
	} else if o.encoding != "" {
		b = append(b, "/Encoding /"...)
		b = append(b, o.encoding...)
		b = append(b, '\n')
	}
	if o.firstChar != "" {
		b = append(b, "/FirstChar "+o.firstChar+"\n"...)
	}
	if o.lastChar != "" {
		b = append(b, "/LastChar "+o.lastChar+"\n"...)
	}
	if o.widths != "" {
		b = append(b, "/Widths "+o.widths+" 0 R\n"...)
	}
	if o.fontDescriptor != "" {
		b = append(b, "/FontDescriptor "+o.fontDescriptor+" 0 R\n"...)
	}
	return append(b, ">>\nendobj"...)
}

type toUnicodeObj struct{}

const toUnicodeStream = `/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
/CIDSystemInfo
<</Registry (Adobe)
/Ordering (UCS)
/Supplement 0
>> def
/CMapName /Adobe-Identity-UCS def
/CMapType 2 def
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
1 beginbfrange
<0000> <FFFF> <0000>
endbfrange
endcmap
CMapName currentdict /CMap defineresource pop
end
end`

func (o *toUnicodeObj) out(c *Cpdf, id int, b []byte) []byte {
	stream := c.ToUnicodeStream(id)
	b = objHeader(b, id)
	b = append(b, "<</Length "...)
	b = strconv.AppendInt(b, int64(len(stream)), 10)
	b = append(b, " >>\nstream\n"...)
	b = append(b, stream...)
	return append(b, "\nendstream\nendobj"...)
}

type fontDescriptorObj struct {
	info kvList
}

func (o *fontDescriptorObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<< /Type /FontDescriptor\n"...)
	for _, e := range o.info {
		switch e.k {
		case "Ascent", "CapHeight", "Descent", "Flags", "ItalicAngle", "StemV", "AvgWidth", "Leading", "MaxWidth",
			"MissingWidth", "StemH", "XHeight", "CharSet":
			if e.v != "" {
				b = append(b, "/"+e.k+" "+e.v+"\n"...)
			}
		case "FontFile", "FontFile2", "FontFile3":
			b = append(b, "/"+e.k+" "+e.v+" 0 R\n"...)
		case "FontBBox":
			// stored already joined with spaces
			b = append(b, "/"+e.k+" ["+e.v+"]\n"...)
		case "FontName":
			b = append(b, "/"+e.k+" /"+e.v+"\n"...)
		}
	}
	return append(b, ">>\nendobj"...)
}

type fontDescendentCIDObj struct {
	name           string
	fontFileName   string
	cidSystemInfo  int
	cidToGidMap    int
	missingWidth   string
	fontDescriptor string
}

func (o *fontDescendentCIDObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<</Type /Font\n/Subtype /CIDFontType2\n/BaseFont /"...)
	b = append(b, o.name...)
	b = append(b, "\n/CIDSystemInfo "...)
	b = appendRef(b, o.cidSystemInfo)
	b = append(b, '\n')
	if o.fontDescriptor != "" {
		b = append(b, "/FontDescriptor "+o.fontDescriptor+" 0 R\n"...)
	}
	if o.missingWidth != "" {
		b = append(b, "/DW "+o.missingWidth+"\n"...)
	}
	if f := c.fonts[o.fontFileName]; f != nil && f.cidWidths != nil {
		b = append(b, "/W ["...)
		for _, w := range f.cidWidths {
			b = strconv.AppendInt(b, int64(w.cid), 10)
			b = append(b, " ["...)
			b = appendPHPFloat(b, w.w)
			b = append(b, "] "...)
		}
		b = append(b, "]\n"...)
	}
	b = append(b, "/CIDToGIDMap "...)
	b = appendRef(b, o.cidToGidMap)
	return append(b, "\n>>\nendobj"...)
}

type cidSystemInfoObj struct{}

func (o *cidSystemInfoObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	return append(b, c.CIDSystemInfoBody(id)...)
}

type fontGIDtoCIDMapObj struct {
	fontFileName string
}

func (o *fontGIDtoCIDMapObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	f := c.fonts[o.fontFileName]
	tmp, _ := base64.StdEncoding.DecodeString(f.CIDtoGID)
	compressed := f.CIDtoGIDCompressed
	b = append(b, "<<"...)
	if !compressed && c.compression {
		compressed = true
		tmp = gzcompress(tmp)
	}
	if compressed {
		b = append(b, "\n/Filter /FlateDecode"...)
	}
	b = append(b, "\n/Length "...)
	b = strconv.AppendInt(b, int64(len(tmp)), 10)
	b = append(b, ">>\nstream\n"...)
	b = append(b, c.EncData(id, tmp)...)
	return append(b, "\nendstream\nendobj"...)
}
