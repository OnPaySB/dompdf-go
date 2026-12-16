// Cpdf extras dompdf never calls: the AcroForm dictionary and fields
// (Cpdf::addForm, addFormField and the setFormField* setters) and the adapter
// form controls of Adapter/CPDF.php (input, select, textarea), which the Go
// port puts behind the Canvas.

package pdf

import (
	"math/rand/v2"
	"strconv"
	"strings"
)

// AcroForm field types and flags (Cpdf::ACROFORM_FIELD_*).
const (
	AcroformFieldButton = "Btn"
	AcroformFieldText   = "Tx"
	AcroformFieldChoice = "Ch"
	AcroformFieldSig    = "Sig"

	AcroformFieldReadonly    = 0x0001
	AcroformFieldRequired    = 0x0002
	AcroformFieldMultiline   = 0x1000
	AcroformFieldPassword    = 0x2000
	AcroformFieldRichtext    = 0x10000
	AcroformFieldCombo       = 0x20000
	AcroformFieldEdit        = 0x40000
	AcroformFieldSort        = 0x80000
	AcroformFieldMultiselect = 0x200000
)

// acroformObj is Cpdf's o_acroform object: the AcroForm dictionary of the
// document catalog. fonts are the 'font' actions keyed by their insertion
// order (PHP keys them by fontNum but writes them in array order).
type acroformObj struct {
	info  kvList
	fonts []fontRef
}

// fieldObj is Cpdf's o_field object: one form field widget annotation.
type fieldObj struct {
	info kvList
}

// AddForm is Cpdf::addForm: the AcroForm dictionary of the document.
func (c *Cpdf) AddForm(sigFlags int, needAppearances bool) {
	need := "false"
	if needAppearances {
		need = "true"
	}
	c.numObj++
	c.enc().acroFormID = c.numObj
	c.setObject(c.numObj, &acroformObj{info: kvList{
		{"NeedAppearances", need},
		{"SigFlags", strconv.Itoa(sigFlags)},
	}})
	c.catalog().set("acroform", c.numObj)
}

// AcroFormID returns the AcroForm object id (Cpdf::$acroFormId), or 0.
func (c *Cpdf) AcroFormID() int {
	if e := c.encStateReadOnly(); e != nil {
		return e.acroFormID
	}
	return 0
}

// AddFormField is Cpdf::addFormField: one widget annotation on the current
// page. typ is an ACROFORM_FIELD_* value, ff an ACROFORM_FIELD_*_* flag. The
// returned id feeds the setFormField* setters.
func (c *Cpdf) AddFormField(typ, name string, x0, y0, x1, y1 float64, ff int, size float64, color []float64) int {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}

	// $color = implode(' ', $color) . ' rg'
	colorSpec := ""
	for i, v := range color {
		if i > 0 {
			colorSpec += " "
		}
		colorSpec += PHPFloat(v)
	}
	colorSpec += " rg"

	currentFontNum := c.currentFontNum
	// o_pages 'font' entries filtered by fontNum; PHP reads $font[0] of the
	// array_filter result (the first registered font of that number).
	pages := c.pagesObj(c.currentNode)
	objNum, fontNum := 0, 0
	for _, f := range pages.fonts {
		if f.fontNum == currentFontNum {
			objNum, fontNum = f.objNum, f.fontNum
			break
		}
	}

	e := c.enc()
	c.oAcroformFont(e.acroFormID, objNum, fontNum)

	da := colorSpec + " /F" + strconv.Itoa(currentFontNum) + " " +
		strconv.FormatFloat(size, 'f', 1, 64) + " Tf "

	c.numObj++
	fieldID := c.numObj
	c.setObject(fieldID, &fieldObj{info: kvList{
		{"rect", formatRect(x0, y0, x1, y1)},
		{"F", "4"},
		{"FT", "/" + typ},
		{"T", name},
		{"Ff", strconv.Itoa(ff)},
		{"pageid", strconv.Itoa(c.currentPage)},
		{"da", da},
	}})
	c.pageObj(c.currentPage).annots = append(c.pageObj(c.currentPage).annots, fieldID)
	c.oAcroformAddField(e.acroFormID, fieldID)
	return fieldID
}

// formatRect is o_field's /Rect payload: each value as sprintf('%.4F ') with
// its trailing space.
func formatRect(x0, y0, x1, y1 float64) string {
	out := ""
	for _, v := range []float64{x0, y0, x1, y1} {
		out += strconv.FormatFloat(v, 'f', 4, 64) + " "
	}
	return out
}

// SetFormFieldValue is Cpdf::setFormFieldValue.
func (c *Cpdf) SetFormFieldValue(id int, value string) {
	c.field(id).info.set("value", value)
}

// SetFormFieldRefValue is Cpdf::setFormFieldRefValue: a /V reference.
func (c *Cpdf) SetFormFieldRefValue(id, objNum int) {
	c.field(id).info.set("refvalue", strconv.Itoa(objNum))
}

// SetFormFieldAppearance is Cpdf::setFormFieldAppearance: the /AP streams.
// rollover and down may be -1 for none.
func (c *Cpdf) SetFormFieldAppearance(id, normal, rollover, down int) {
	v := "N:" + strconv.Itoa(normal)
	if rollover >= 0 {
		v += " R:" + strconv.Itoa(rollover)
	}
	if down >= 0 {
		v += " D:" + strconv.Itoa(down)
	}
	c.field(id).info.set("appearance", v)
}

// SetFormFieldOpt is Cpdf::setFormFieldOpt: the /Opt entries of a choice
// field. The options are stored NUL separated (PHP keeps the array).
func (c *Cpdf) SetFormFieldOpt(id int, options []string) {
	c.field(id).info.set("options", strings.Join(options, "\x00"))
}

// field returns the field object of an AddFormField id.
func (c *Cpdf) field(id int) *fieldObj {
	return c.objects[id].(*fieldObj)
}

// oAcroformFont is o_acroform's 'font' action: keyed by fontNum.
func (c *Cpdf) oAcroformFont(id, objNum, fontNum int) {
	a := c.objects[id].(*acroformObj)
	for i := range a.fonts {
		if a.fonts[i].fontNum == fontNum {
			a.fonts[i].objNum = objNum
			return
		}
	}
	a.fonts = append(a.fonts, fontRef{objNum: objNum, fontNum: fontNum})
}

// oAcroformAddField is o_acroform's 'addfield' action.
func (c *Cpdf) oAcroformAddField(id, fieldID int) {
	a := c.objects[id].(*acroformObj)
	v, _ := a.info.get("Fields")
	if v == "" {
		v = strconv.Itoa(fieldID)
	} else {
		v += " " + strconv.Itoa(fieldID)
	}
	a.info.set("Fields", v)
}

func (o *acroformObj) out(c *Cpdf, id int, b []byte) []byte {
	b = objHeader(b, id)
	b = append(b, "<<"...)
	for _, e := range o.info {
		switch e.k {
		case "Fields":
			b = append(b, " /Fields ["...)
			for _, f := range splitInts(e.v) {
				b = appendInt(b, f)
				b = append(b, " 0 R "...)
			}
			b = append(b, "]\n"...)
		default:
			b = append(b, '/')
			b = append(b, e.k...)
			b = append(b, ' ')
			b = append(b, e.v...)
			b = append(b, '\n')
		}
	}
	b = append(b, "/DR <<\n"...)
	if len(o.fonts) > 0 {
		b = append(b, "/Font << \n"...)
		for _, f := range o.fonts {
			b = append(b, "/F"...)
			b = appendInt(b, f.fontNum)
			b = append(b, ' ')
			b = appendInt(b, f.objNum)
			b = append(b, " 0 R\n"...)
		}
		b = append(b, ">>\n"...)
	}
	b = append(b, ">>\n"...)
	return append(b, ">>\nendobj"...)
}

func (o *fieldObj) out(c *Cpdf, id int, b []byte) []byte {
	e := c.encStateReadOnly()
	encrypted := e != nil && e.encrypted
	if encrypted {
		c.EncryptInit(id)
	}
	b = objHeader(b, id)
	b = append(b, "<< /Type /Annot /Subtype /Widget \n"...)
	for _, ent := range o.info {
		switch ent.k {
		case "pageid":
			b = append(b, "/P "...)
			b = appendInt(b, atoi(ent.v))
			b = append(b, " 0 R\n"...)
		case "value":
			v := ent.v
			if encrypted {
				v = c.EncryptOnly(v)
			}
			b = append(b, "/V ("...)
			b = append(b, c.filterText(v, false, false)...)
			b = append(b, ")\n"...)
		case "refvalue":
			b = append(b, "/V "...)
			b = appendInt(b, atoi(ent.v))
			b = append(b, " 0 R\n"...)
		case "da":
			v := ent.v
			if encrypted {
				v = c.EncryptOnly(v)
			}
			b = append(b, "/DA ("...)
			b = append(b, c.filterText(v, false, false)...)
			b = append(b, ")\n"...)
		case "options":
			b = append(b, "/Opt [\n"...)
			for _, opt := range strings.Split(ent.v, "\x00") {
				v := opt
				if encrypted {
					v = c.EncryptOnly(v)
				}
				b = append(b, '(')
				b = append(b, c.filterText(v, false, false)...)
				b = append(b, ")\n"...)
			}
			b = append(b, "]\n"...)
		case "rect":
			b = append(b, "/Rect ["...)
			for _, num := range strings.Fields(ent.v) {
				b = append(b, num...)
				b = append(b, ' ')
			}
			b = append(b, "]\n"...)
		case "appearance":
			b = append(b, "/AP << "...)
			for _, part := range strings.Fields(ent.v) {
				tag, ref, _ := strings.Cut(part, ":")
				b = append(b, '/')
				b = append(b, tag...)
				b = append(b, ' ')
				b = appendInt(b, atoi(ref))
				b = append(b, " 0 R "...)
			}
			b = append(b, ">>\n"...)
		case "T":
			v := ent.v
			if encrypted {
				v = c.EncryptOnly(v)
			}
			b = append(b, "/T ("...)
			b = append(b, c.filterText(v, false, false)...)
			b = append(b, ")\n"...)
		default:
			b = append(b, '/')
			b = append(b, ent.k...)
			b = append(b, ' ')
			b = append(b, ent.v...)
			b = append(b, '\n')
		}
	}
	return append(b, ">>\nendobj"...)
}

// appendInt appends an int in base 10.
func appendInt(b []byte, v int) []byte {
	return strconv.AppendInt(b, int64(v), 10)
}

// atoi parses an int, 0 on error.
func atoi(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}

// splitInts parses a space separated int list (the /Fields ids).
func splitInts(s string) []int {
	var out []int
	for _, part := range strings.Fields(s) {
		out = append(out, atoi(part))
	}
	return out
}

// Canvas form controls: the input, select and textarea methods of
// Adapter/CPDF.php. Each field's name is rand() as in PHP.
func (c *Canvas) Select(x, y, w, h float64, font string, size float64, color []float64, opts []string) {
	c.pdf.SelectFont(font, true, true)
	if c.pdf.AcroFormID() == 0 {
		c.pdf.AddForm(0, false)
	}
	id := c.pdf.AddFormField(AcroformFieldChoice, phpRandName(), x, c.y(y)-h, x+w, c.y(y),
		AcroformFieldCombo, size, color)
	c.pdf.SetFormFieldOpt(id, opts)
}

// Textarea draws a multiline text field (Adapter/CPDF::textarea).
func (c *Canvas) Textarea(x, y, w, h float64, font string, size float64, color []float64) {
	c.pdf.SelectFont(font, true, true)
	if c.pdf.AcroFormID() == 0 {
		c.pdf.AddForm(0, false)
	}
	c.pdf.AddFormField(AcroformFieldText, phpRandName(), x, c.y(y)-h, x+w, c.y(y),
		AcroformFieldMultiline, size, color)
}

// Input draws a text, password or submit field (Adapter/CPDF::input).
func (c *Canvas) Input(x, y, w, h float64, typ, font string, size float64, color []float64) {
	c.pdf.SelectFont(font, true, true)
	if c.pdf.AcroFormID() == 0 {
		c.pdf.AddForm(0, false)
	}
	ft, ff := AcroformFieldText, 0
	switch typ {
	case "text":
		ft = AcroformFieldText
	case "password":
		ft, ff = AcroformFieldText, AcroformFieldPassword
	case "submit":
		ft = AcroformFieldButton
	}
	c.pdf.AddFormField(ft, phpRandName(), x, c.y(y)-h, x+w, c.y(y), ff, size, color)
}

// phpRandName is PHP's rand() used for a field name (the Adapter casts it to
// a string).
func phpRandName() string {
	return strconv.Itoa(int(rand.Int32()))
}
