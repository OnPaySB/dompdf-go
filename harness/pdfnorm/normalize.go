// Package pdfnorm turns a PDF into a stable, line-based description for parity checks: page
// sizes, every content stream operation (resource names replaced by what they point to, numbers
// rounded to 3 decimals), text runs with their decoded text and position, images by pixel hash
// and placement, links, fonts and document metadata.
package pdfnorm

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/pdfread"
)

// Line is one normalised item. Key groups lines for comparison (e.g. "page 1"), Kind says what
// it is (op, text, image, link, ...), Text is the item itself.
type Line struct {
	Key  string
	Kind string
	Text string
	// Thumb is an image's appearance grid (see thumb), nil for other lines
	Thumb []byte
}

func (l Line) String() string { return l.Key + " " + l.Kind + " " + l.Text }

// Normalize describes a parsed PDF.
func Normalize(doc *pdfread.Document) ([]Line, error) {
	n := &normalizer{doc: doc, fonts: map[pdfread.Ref]*font{}, fontDescs: map[string]bool{}}
	n.document()
	for i, page := range doc.Pages() {
		if err := n.page(i+1, page); err != nil {
			return n.out, fmt.Errorf("page %d: %w", i+1, err)
		}
	}
	descs := make([]string, 0, len(n.fontDescs))
	for d := range n.fontDescs {
		descs = append(descs, d)
	}
	sort.Strings(descs)
	for _, d := range descs {
		n.add("doc", "font", d)
	}
	return n.out, nil
}

type normalizer struct {
	doc       *pdfread.Document
	fonts     map[pdfread.Ref]*font
	fontDescs map[string]bool
	key       string
	out       []Line
}

func (n *normalizer) add(key, kind, text string) {
	n.out = append(n.out, Line{Key: key, Kind: kind, Text: text})
}

func (n *normalizer) document() {
	info := n.doc.Dict(n.doc.Trailer["Info"])
	keys := sortedKeys(info)
	for _, k := range keys {
		// The dates and the Producer (dompdf-go's own name and version) differ by design
		if k == "CreationDate" || k == "ModDate" || k == "Producer" {
			continue
		}
		n.add("doc", "info", k+"="+pdfread.Format(resolveDeep(n.doc, info[pdfread.Name(k)], 0)))
	}
	root := n.doc.Dict(n.doc.Trailer["Root"])
	for _, k := range sortedKeys(root) {
		switch k {
		case "Type", "Pages", "Metadata":
			continue
		case "Outlines":
			n.outlines(root["Outlines"])
			continue
		}
		n.add("doc", "catalog", k+"="+pdfread.Format(resolveDeep(n.doc, root[pdfread.Name(k)], 0)))
	}
	if _, ok := n.doc.Trailer["Encrypt"]; ok {
		n.add("doc", "encrypt", pdfread.Format(resolveDeep(n.doc, n.doc.Trailer["Encrypt"], 0)))
	}
}

func (n *normalizer) outlines(o pdfread.Object) {
	var walk func(o pdfread.Object, depth int)
	walk = func(o pdfread.Object, depth int) {
		for item := n.doc.Dict(o); item != nil && depth < 32; {
			title, _ := n.doc.Resolve(item["Title"]).(pdfread.String)
			dest := resolveDeep(n.doc, item["Dest"], 0)
			n.add("doc", "outline", fmt.Sprintf("%d %q dest=%s", depth, string(title), n.destText(dest)))
			if item["First"] != nil {
				walk(item["First"], depth+1)
			}
			next := item["Next"]
			if next == nil {
				break
			}
			item = n.doc.Dict(next)
		}
	}
	walk(n.doc.Dict(o)["First"], 0)
}

// destText prints a destination with the page as a number instead of an object reference.
func (n *normalizer) destText(o pdfread.Object) string {
	return pdfread.Format(n.stripPages(o))
}

type gstate struct {
	ctm        [6]float64
	fill       string
	stroke     string
	font       *font
	fontSize   float64
	charSp     float64
	wordSp     float64
	scale      float64
	leading    float64
	rise       float64
	renderMode int64
}

type textState struct {
	tm, tlm [6]float64
	known   bool
}

func (n *normalizer) page(num int, page pdfread.Dict) error {
	n.key = fmt.Sprintf("page %d", num)
	box := resolveDeep(n.doc, page["MediaBox"], 0)
	n.add(n.key, "size", pdfread.Format(box))
	if r, ok := page["Rotate"]; ok {
		n.add(n.key, "rotate", pdfread.Format(r))
	}
	data, err := n.doc.Contents(page)
	if err != nil {
		return err
	}
	res := n.doc.Dict(page["Resources"])
	gs := gstate{ctm: identity(), fill: "g 0", stroke: "G 0", scale: 100}
	if err := n.content(data, res, gs, 0); err != nil {
		return err
	}
	for _, a := range asArray(n.doc.Resolve(page["Annots"])) {
		ad := n.doc.Dict(a)
		sub, _ := n.doc.Resolve(ad["Subtype"]).(pdfread.Name)
		text := fmt.Sprintf("%s rect=%s", sub, pdfread.Format(roundArray(resolveDeep(n.doc, ad["Rect"], 0))))
		if act := n.doc.Dict(ad["A"]); act != nil {
			text += " action=" + pdfread.Format(n.stripPages(resolveDeep(n.doc, act, 0)))
		}
		if d, ok := ad["Dest"]; ok {
			text += " dest=" + n.destText(n.stripPages(resolveDeep(n.doc, d, 0)))
		}
		for _, k := range []pdfread.Name{"Border", "BS", "C", "F", "H", "Contents"} {
			if v, ok := ad[k]; ok {
				text += " " + string(k) + "=" + pdfread.Format(resolveDeep(n.doc, v, 0))
			}
		}
		n.add(n.key, "annot", text)
	}
	return nil
}

// stripPages replaces page dictionaries inside destinations with a marker.
func (n *normalizer) stripPages(o pdfread.Object) pdfread.Object {
	switch v := o.(type) {
	case pdfread.Array:
		out := make(pdfread.Array, len(v))
		for i, e := range v {
			out[i] = n.stripPages(e)
		}
		return out
	case pdfread.Dict:
		if v["Type"] == pdfread.Name("Page") {
			return pdfread.Name("page")
		}
		out := pdfread.Dict{}
		for k, e := range v {
			out[k] = n.stripPages(e)
		}
		return out
	}
	return o
}

func (n *normalizer) content(data []byte, res pdfread.Dict, gs gstate, depth int) error {
	if depth > 16 {
		return fmt.Errorf("form XObjects nested too deep")
	}
	ops, err := pdfread.ParseContent(data)
	if err != nil {
		return err
	}
	var stack []gstate
	var ts textState
	for _, op := range ops {
		a := op.Operands
		num := func(i int) float64 {
			if i < len(a) {
				f, _ := pdfread.Number(a[i])
				return f
			}
			return 0
		}
		switch op.Operator {
		case "q":
			stack = append(stack, gs)
		case "Q":
			if len(stack) > 0 {
				gs = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case "cm":
			gs.ctm = mul([6]float64{num(0), num(1), num(2), num(3), num(4), num(5)}, gs.ctm)
		case "rg", "g", "k", "sc", "scn":
			gs.fill = op.Operator + " " + numbers(a)
		case "RG", "G", "K", "SC", "SCN":
			gs.stroke = op.Operator + " " + numbers(a)
		case "BT":
			ts = textState{tm: identity(), tlm: identity(), known: true}
		case "Td":
			ts.tlm = mul([6]float64{1, 0, 0, 1, num(0), num(1)}, ts.tlm)
			ts.tm, ts.known = ts.tlm, true
		case "TD":
			gs.leading = -num(1)
			ts.tlm = mul([6]float64{1, 0, 0, 1, num(0), num(1)}, ts.tlm)
			ts.tm, ts.known = ts.tlm, true
		case "Tm":
			ts.tlm = [6]float64{num(0), num(1), num(2), num(3), num(4), num(5)}
			ts.tm, ts.known = ts.tlm, true
		case "T*":
			ts.tlm = mul([6]float64{1, 0, 0, 1, 0, -gs.leading}, ts.tlm)
			ts.tm, ts.known = ts.tlm, true
		case "Tc":
			gs.charSp = num(0)
		case "Tw":
			gs.wordSp = num(0)
		case "Tz":
			gs.scale = num(0)
		case "TL":
			gs.leading = num(0)
		case "Ts":
			gs.rise = num(0)
		case "Tr":
			gs.renderMode = int64(num(0))
		case "Tf":
			name, _ := a[0].(pdfread.Name)
			gs.font = n.font(res, name)
			gs.fontSize = num(1)
			fname := "?"
			if gs.font != nil {
				fname = gs.font.name
			}
			n.add(n.key, "op", fmt.Sprintf("Tf %s %s", fname, pdfread.FormatNumber(gs.fontSize)))
			continue
		case "Tj", "TJ", "'", "\"":
			if op.Operator == "'" || op.Operator == "\"" {
				if op.Operator == "\"" {
					gs.wordSp, gs.charSp = num(0), num(1)
				}
				ts.tlm = mul([6]float64{1, 0, 0, 1, 0, -gs.leading}, ts.tlm)
				ts.tm, ts.known = ts.tlm, true
			}
			n.text(op, gs, &ts)
			continue
		case "Do":
			name, _ := a[0].(pdfread.Name)
			if err := n.xobject(res, name, gs, depth); err != nil {
				return err
			}
			continue
		case "gs":
			name, _ := a[0].(pdfread.Name)
			gsd := n.doc.Dict(n.doc.Dict(res["ExtGState"])[name])
			n.add(n.key, "op", "gs "+pdfread.Format(resolveDeep(n.doc, gsd, 0)))
			continue
		case "BI":
			d := op.Operands[0].(pdfread.Dict)
			n.add(n.key, "image", fmt.Sprintf("inline %s data=%s at=%s", pdfread.Format(d), shortHash(op.Inline), placement(gs.ctm)))
			continue
		case "sh":
			name, _ := a[0].(pdfread.Name)
			n.add(n.key, "op", "sh "+pdfread.Format(resolveDeep(n.doc, n.doc.Dict(res["Shading"])[name], 0)))
			continue
		case "cs", "CS":
			if name, ok := a[0].(pdfread.Name); ok {
				if cs, ok := n.doc.Dict(res["ColorSpace"])[name]; ok {
					n.add(n.key, "op", op.Operator+" "+pdfread.Format(resolveDeep(n.doc, cs, 0)))
					continue
				}
			}
		}
		n.add(n.key, "op", strings.TrimSpace(op.Operator+" "+operands(a)))
	}
	return nil
}

func (n *normalizer) font(res pdfread.Dict, name pdfread.Name) *font {
	ref, ok := n.doc.Dict(res["Font"])[name].(pdfread.Ref)
	if !ok {
		if d := n.doc.Dict(res["Font"])[name]; d != nil {
			f := loadFont(n.doc, d)
			n.fontDescs[f.desc] = true
			return f
		}
		return nil
	}
	if f, ok := n.fonts[ref]; ok {
		return f
	}
	f := loadFont(n.doc, ref)
	n.fonts[ref] = f
	n.fontDescs[f.desc] = true
	return f
}

// text records a text-showing operation with its decoded text, font, colour and start position.
func (n *normalizer) text(op pdfread.Op, gs gstate, ts *textState) {
	var b strings.Builder
	decode := func(s pdfread.String) string {
		if gs.font == nil {
			return fmt.Sprintf("%q", []byte(s))
		}
		return gs.font.decode(s)
	}
	switch op.Operator {
	case "TJ":
		arr, _ := op.Operands[0].(pdfread.Array)
		for _, e := range arr {
			switch v := e.(type) {
			case pdfread.String:
				b.WriteString(decode(v))
			default:
				f, _ := pdfread.Number(v)
				fmt.Fprintf(&b, "{%s}", pdfread.FormatNumber(f))
			}
		}
	default:
		s, _ := op.Operands[len(op.Operands)-1].(pdfread.String)
		b.WriteString(decode(s))
	}
	pos := "x=? y=?"
	if ts.known {
		m := mul(ts.tm, gs.ctm)
		pos = fmt.Sprintf("x=%s y=%s", pdfread.FormatNumber(m[4]), pdfread.FormatNumber(m[5]))
		if m[0] != 1 || m[1] != 0 || m[2] != 0 || m[3] != 1 {
			pos += fmt.Sprintf(" m=[%s]", numbers6(m))
		}
	}
	fname := "?"
	if gs.font != nil {
		fname = gs.font.name
	}
	extra := ""
	if gs.charSp != 0 {
		extra += " Tc=" + pdfread.FormatNumber(gs.charSp)
	}
	if gs.wordSp != 0 {
		extra += " Tw=" + pdfread.FormatNumber(gs.wordSp)
	}
	if gs.scale != 100 {
		extra += " Tz=" + pdfread.FormatNumber(gs.scale)
	}
	if gs.rise != 0 {
		extra += " Ts=" + pdfread.FormatNumber(gs.rise)
	}
	if gs.renderMode != 0 {
		extra += fmt.Sprintf(" Tr=%d", gs.renderMode)
	}
	n.add(n.key, "text", fmt.Sprintf("%s font=%s size=%s fill=[%s]%s %q", pos, fname, pdfread.FormatNumber(gs.fontSize), gs.fill, extra, b.String()))
	// Cpdf starts each text call with its own BT and Td, so the advance after a show isn't tracked
	ts.known = false
}

func (n *normalizer) xobject(res pdfread.Dict, name pdfread.Name, gs gstate, depth int) error {
	s, ok := n.doc.Resolve(n.doc.Dict(res["XObject"])[name]).(*pdfread.Stream)
	if !ok {
		n.add(n.key, "op", "Do missing "+string(name))
		return nil
	}
	sub, _ := n.doc.Resolve(s.Dict["Subtype"]).(pdfread.Name)
	if sub == "Form" {
		m := identity()
		if arr, ok := n.doc.Resolve(s.Dict["Matrix"]).(pdfread.Array); ok && len(arr) == 6 {
			for i := range m {
				m[i], _ = pdfread.Number(n.doc.Resolve(arr[i]))
			}
		}
		n.add(n.key, "form", fmt.Sprintf("begin bbox=%s matrix=[%s]", pdfread.Format(roundArray(resolveDeep(n.doc, s.Dict["BBox"], 0))), numbers6(m)))
		data, err := n.doc.Decode(s)
		if err != nil {
			return err
		}
		fres := n.doc.Dict(s.Dict["Resources"])
		if fres == nil {
			fres = res
		}
		gs.ctm = mul(m, gs.ctm)
		if err := n.content(data, fres, gs, depth+1); err != nil {
			return err
		}
		n.add(n.key, "form", "end")
		return nil
	}
	n.add(n.key, "image", n.imageText(s)+" at="+placement(gs.ctm))
	n.out[len(n.out)-1].Thumb = n.thumb(s)
	return nil
}

// imageText identifies an image by its final pixels where pixelText models
// it, else by its format and decoded data, with its soft mask.
func (n *normalizer) imageText(s *pdfread.Stream) string {
	if t, ok := n.pixelText(s); ok {
		return t
	}
	d := s.Dict
	var b strings.Builder
	w, _ := pdfread.Number(n.doc.Resolve(d["Width"]))
	h, _ := pdfread.Number(n.doc.Resolve(d["Height"]))
	bpc, _ := pdfread.Number(n.doc.Resolve(d["BitsPerComponent"]))
	fmt.Fprintf(&b, "%gx%g bpc=%g cs=%s", w, h, bpc, pdfread.Format(resolveDeep(n.doc, d["ColorSpace"], 0)))
	filters := asArray(n.doc.Resolve(d["Filter"]))
	for _, f := range filters {
		if name, _ := n.doc.Resolve(f).(pdfread.Name); name == "DCTDecode" || name == "JPXDecode" {
			fmt.Fprintf(&b, " %s", name)
		}
	}
	for _, k := range []pdfread.Name{"Decode", "Mask", "ImageMask", "Interpolate"} {
		if v, ok := d[k]; ok {
			fmt.Fprintf(&b, " %s=%s", k, pdfread.Format(resolveDeep(n.doc, v, 0)))
		}
	}
	data, err := n.doc.Decode(s)
	if err != nil {
		data = s.Raw
	}
	fmt.Fprintf(&b, " data=%s", shortHash(data))
	if sm, ok := n.doc.Resolve(d["SMask"]).(*pdfread.Stream); ok {
		fmt.Fprintf(&b, " smask=(%s)", n.imageText(sm))
	}
	return b.String()
}

func identity() [6]float64 { return [6]float64{1, 0, 0, 1, 0, 0} }

// mul returns a × b for PDF matrices [a b c d e f].
func mul(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[1]*b[2],
		a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2],
		a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4],
		a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

func placement(m [6]float64) string {
	return "[" + numbers6(m) + "]"
}

func numbers6(m [6]float64) string {
	parts := make([]string, 6)
	for i, v := range m {
		parts[i] = pdfread.FormatNumber(v)
	}
	return strings.Join(parts, " ")
}

func numbers(a []pdfread.Object) string {
	parts := make([]string, 0, len(a))
	for _, o := range a {
		parts = append(parts, pdfread.Format(o))
	}
	return strings.Join(parts, " ")
}

func operands(a []pdfread.Object) string { return numbers(a) }

func roundArray(o pdfread.Object) pdfread.Object {
	arr, ok := o.(pdfread.Array)
	if !ok {
		return o
	}
	out := make(pdfread.Array, len(arr))
	for i, e := range arr {
		if f, ok := pdfread.Number(e); ok {
			out[i] = math.Round(f*1000) / 1000
		} else {
			out[i] = e
		}
	}
	return out
}

func asArray(o pdfread.Object) pdfread.Array {
	switch v := o.(type) {
	case nil:
		return nil
	case pdfread.Array:
		return v
	}
	return pdfread.Array{o}
}

func sortedKeys(d pdfread.Dict) []string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	return keys
}
