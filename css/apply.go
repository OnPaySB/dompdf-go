package css

import (
	"strings"

	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// ApplyStyles is Stylesheet::apply_styles over a document: it creates the generated content
// nodes of `::before`/`::after`, collects the matching rule styles per element, and builds each
// element's style in document order from the presentational hints, the style attribute and the
// rule styles merged in specificity order, then inherited from the parent element. The returned
// map is keyed by node index (only elements are styled). paperWidth and paperHeight are the
// canvas size, as apply_styles reads them from the canvas.
func (s *Stylesheet) ApplyStyles(doc *html.Document, scfg *style.Config, paperWidth, paperHeight float64) map[int32]*style.Style {
	rules := s.orderedRules()
	// A rule's style is built when it first matches an element: most rules of
	// the default stylesheet never do. The declarations were already parsed
	// (and their property warnings recorded) in _parse_sections, and the
	// re-parse here is silent about those.
	rcfg := silentConfig(scfg)
	ruleStyles := make([]*style.Style, len(rules))
	ruleStyle := func(i int) *style.Style {
		if st := ruleStyles[i]; st != nil {
			return st
		}
		st := style.New(rcfg, int(rules[i].Origin))
		st.SetMediaQueries(toStyleMedia(rules[i].Media))
		for _, d := range *rules[i].Decls {
			st.SetProp(d.Property, d.Value, d.Important, false)
		}
		ruleStyles[i] = st
		return st
	}
	// Setting a url() records a warning when the URL is refused, so those rules
	// are built now, matched or not, and in order
	for i, r := range rules {
		if hasURL(*r.Decls) {
			ruleStyle(i)
		}
	}

	styles := map[int32]map[int64][]*style.Style{}

	// Add generated content
	warnedFirst := map[string]bool{}
	for i, r := range rules {
		if !strings.Contains(r.Selector, ":before") && !strings.Contains(r.Selector, ":after") {
			continue
		}
		sel := s.SelectorToXpath(r.Selector, true)
		if sel == nil {
			// Stylesheet::apply_styles warns once per selector key
			if !warnedFirst[r.Selector] {
				warnedFirst[r.Selector] = true
				s.warn("The CSS selector '" + r.Selector + "' is not valid")
			}
			continue
		}
		nodes := sel.MatchAll(doc)
		if len(nodes) == 0 {
			continue
		}
		st := ruleStyle(i)
		for _, node := range nodes {
			for _, pos := range sel.PseudoElements {
				// Do not add a new pseudo element if another one already matched
				if hasAttr(doc, node, "dompdf_"+pos+"_frame_id") {
					continue
				}

				content, _ := st.Get("content")

				// Do not create non-displayed before/after pseudo elements. Since styles have
				// not been inherited yet, a specified value of `inherit` is always `normal` here.
				if content == nil || content == "normal" || content == "none" {
					specified, _ := st.GetSpecified("content")
					specifiedStr, _ := specified.(string)
					if !hasVarFn(specifiedStr) {
						continue
					}
					content = []style.ContentPart{}
				}

				parts, isParts := content.([]style.ContentPart)
				var single style.ContentPart
				if isParts && len(parts) == 1 {
					single = parts[0]
				}

				var newNode int32
				if url, ok := single.(style.Url); ok {
					src := s.ResolveURL("url("+url.URL+")", true)
					newNode = doc.NewElement("img_generated", []html.Attr{{Name: "src", Value: src}})
				} else {
					newNode = doc.NewElement("dompdf_generated", nil)
				}
				setAttr(doc, newNode, pos, pos)
				insertNode(doc, node, newNode, pos)
				setAttr(doc, node, "dompdf_"+pos+"_frame_id", "0")
			}
		}
	}

	// Apply all styles in stylesheet
	warned := map[string]bool{}
	for i, r := range rules {
		sel := s.SelectorToXpath(r.Selector, false)
		if sel == nil {
			if !warned[r.Selector] {
				warned[r.Selector] = true
				s.warn("The CSS selector '" + r.Selector + "' is not valid")
			}
			continue
		}
		nodes, ok := EvalQuery(doc, sel.Query)
		if !ok {
			if !warned[r.Selector] {
				warned[r.Selector] = true
				s.warn("The CSS selector '" + r.Selector + "' is not valid")
			}
			continue
		}
		spec := Specificity(r.Selector, r.Origin)
		for _, node := range nodes {
			addScratch(styles, node, spec, ruleStyle(i))
		}
	}

	// Set the page width, height, and orientation based on the canvas paper size
	pageBase := s.pageBaseStyle(scfg)
	paperOrientation := "portrait"
	if paperWidth > paperHeight {
		paperOrientation = "landscape"
	}
	if size, ok := pageBase.Computed("size").([2]float64); ok {
		paperWidth, paperHeight = size[0], size[1]
		paperOrientation = "portrait"
		if paperWidth > paperHeight {
			paperOrientation = "landscape"
		}
	}

	// Now create the styles, in document order
	acceptedMedia := append(append([]string{}, AcceptedGenericMediaType...), s.cfg.DefaultMediaType)
	out := map[int32]*style.Style{}
	order := ElementOrder(doc)

	rootFlg := false
	for _, node := range order {
		var st *style.Style
		if !rootFlg {
			st = pageBase
		} else {
			st = style.New(scfg, int(OrigAuthor))
		}

		// Find nearest DOMElement parent
		p := elementParent(doc, node)

		// Handle HTML 4.0 attributes
		translateAttributes(doc, node)
		if str := getAttr(doc, node, style.StyleAttr); str != "" {
			addScratch(styles, node, SpecNonCSS, parseRuleStyle(scfg, str, int(OrigAuthor)))
		}

		// Locate any additional style attributes
		if str := getAttr(doc, node, "style"); str != "" {
			// Destroy CSS comments
			str = stripComments(str)
			spec := Specificity("!attr", OrigAuthor)
			addScratch(styles, node, spec, parseRuleStyle(scfg, str, int(OrigAuthor)))
		}

		// Grab the applicable styles
		if bySpec, ok := styles[node]; ok {
			// Sort by specificity
			for _, spec := range sortedSpecs(bySpec) {
				for _, rs := range bySpec[spec] {
					if !mediaMatches(rs, st, paperWidth, paperHeight, paperOrientation, acceptedMedia) {
						continue
					}
					st.Merge(rs)
				}
			}
		}

		// Handle inheritance
		if p >= 0 && out[p] != nil {
			st.Inherit(out[p])
		} else {
			st.Inherit(nil)
		}

		st.ClearImportant()
		out[node] = st

		if !rootFlg {
			rootFlg = true
			root := st
			scfg.RootStyle = func() *style.Style { return root }

			// set the page width, height, and orientation based on the parsed page style
			if size, ok := st.Computed("size").([2]float64); ok {
				paperWidth, paperHeight = size[0], size[1]
			}
			paperWidth = paperWidth - lengthOf(st, "margin_left") - lengthOf(st, "margin_right")
			paperHeight = paperHeight - lengthOf(st, "margin_top") - lengthOf(st, "margin_bottom")
			paperOrientation = "portrait"
			if paperWidth > paperHeight {
				paperOrientation = "landscape"
			}
		}
	}

	return out
}

// AcceptedGenericMediaType is Stylesheet::$ACCEPTED_GENERIC_MEDIA_TYPES.
var AcceptedGenericMediaType = []string{"all", "static", "visual", "bitmap", "paged", "dompdf"}

// SpecNonCSS is Stylesheet::SPEC_NON_CSS: presentational hints sit below user rules.
const SpecNonCSS = 0x20000000

// orderedRules returns the rules in PHP's _styles iteration order (the key order of
// StyleOrder(), then the rule order within each key).
func (s *Stylesheet) orderedRules() []*Rule {
	var out []*Rule
	byKey := s.Styles()
	for _, key := range s.StyleOrder() {
		out = append(out, byKey[key]...)
	}
	return out
}

// parseRuleStyle is _parse_properties: a style object fed the declarations in order.
func parseRuleStyle(scfg *style.Config, declarations string, origin int) *style.Style {
	st := style.New(scfg, origin)
	for _, d := range ParseProperties(declarations) {
		st.SetProp(d.Property, d.Value, d.Important, false)
	}
	return st
}

func toStyleMedia(groups []MediaQueryGroup) style.MediaQueries {
	out := make(style.MediaQueries, 0, len(groups))
	for _, g := range groups {
		var group []style.MediaQuery
		for _, q := range g {
			group = append(group, style.MediaQuery{Feature: q.Feature, Value: q.Value, Operator: q.Operator})
		}
		out = append(out, group)
	}
	return out
}

// pageBaseStyle merges the @page "base" blocks into their style, as _parse_sections stores them
// in _page_styles["base"]. Their declarations were parsed (and warned about) at parse time.
func (s *Stylesheet) pageBaseStyle(scfg *style.Config) *style.Style {
	base := style.New(silentConfig(scfg), int(OrigAuthor))
	for _, page := range s.PageRules() {
		if page.Key != "base" {
			continue
		}
		for _, d := range page.Decls {
			base.SetProp(d.Property, d.Value, d.Important, false)
		}
	}
	return base
}

// mediaMatches is the media query evaluation of apply_styles: the style is used when one query
// group matches in full.
func mediaMatches(rs, target *style.Style, paperWidth, paperHeight float64, paperOrientation string, acceptedMedia []string) bool {
	groups := rs.GetMediaQueries()
	if len(groups) == 0 {
		return true
	}
	for _, group := range groups {
		match := true
		for _, q := range group {
			var featureMatch bool
			value := ""
			if q.Value != nil {
				value = *q.Value
			}
			switch q.Feature {
			case "height":
				featureMatch = paperHeight == lengthInPt(target, value)
			case "min-height":
				featureMatch = paperHeight >= lengthInPt(target, value)
			case "max-height":
				featureMatch = paperHeight <= lengthInPt(target, value)
			case "width":
				featureMatch = paperWidth == lengthInPt(target, value)
			case "min-width":
				featureMatch = paperWidth >= lengthInPt(target, value)
			case "max-width":
				featureMatch = paperWidth <= lengthInPt(target, value)
			case "orientation":
				featureMatch = paperOrientation == value
			case "type":
				featureMatch = containsStr(acceptedMedia, value)
			default:
				// Unknown media query: move to the next grouping
				target.Config().Warn("Unknown media query: " + q.Feature)
				match = false
				goto nextGroup
			}
			negate := q.Operator == "not"
			if negate != !featureMatch {
				// failed query match, move to the next grouping
				match = false
				goto nextGroup
			}
		}
		if match {
			return true
		}
	nextGroup:
	}
	return false
}

func lengthInPt(st *style.Style, value string) float64 {
	v := st.LengthInPt(value, nil)
	f, _ := v.(float64)
	return f
}

func lengthOf(st *style.Style, prop string) float64 {
	v, _ := st.Get(prop)
	f, _ := st.LengthInPt(v, nil).(float64)
	return f
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func sortedSpecs(bySpec map[int64][]*style.Style) []int64 {
	specs := make([]int64, 0, len(bySpec))
	for spec := range bySpec {
		specs = append(specs, spec)
	}
	for i := 1; i < len(specs); i++ {
		for j := i; j > 0 && specs[j] < specs[j-1]; j-- {
			specs[j], specs[j-1] = specs[j-1], specs[j]
		}
	}
	return specs
}

func addScratch(styles map[int32]map[int64][]*style.Style, node int32, spec int64, st *style.Style) {
	bySpec, ok := styles[node]
	if !ok {
		bySpec = map[int64][]*style.Style{}
		styles[node] = bySpec
	}
	bySpec[spec] = append(bySpec[spec], st)
}

// stripComments is apply_styles' destruction of CSS comments in the style attribute.
func stripComments(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		rest := s[i+2:]
		j := strings.Index(rest, "*/")
		if j < 0 {
			// unterminated comments are kept, as preg_replace leaves them
			b.WriteString("/*")
			s = rest
			continue
		}
		s = rest[j+2:]
	}
}

// hasVarFn is the PATTERN_CSS_VAR_FN test of apply_styles' content check: a var() function
// call with balanced parentheses.
func hasVarFn(s string) bool {
	for i := 0; i+4 <= len(s); i++ {
		if s[i] != 'v' || !strings.HasPrefix(s[i:], "var(") {
			continue
		}
		depth := 0
		for j := i + 3; j < len(s); j++ {
			switch s[j] {
			case '(':
				depth++
			case ')':
				if depth == 0 {
					return true
				}
				depth--
			}
		}
	}
	return false
}

// hasAttr reports whether an element node has an attribute.
func hasAttr(doc *html.Document, node int32, name string) bool {
	_, ok := attrLookup(doc, node, name)
	return ok
}

// getAttr returns an attribute value ("" when missing).
func getAttr(doc *html.Document, node int32, name string) string {
	v, _ := attrLookup(doc, node, name)
	return v
}

func attrLookup(doc *html.Document, node int32, name string) (string, bool) {
	for _, a := range doc.Nodes[node].Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// setAttr sets an attribute value, keeping its position, as DOMElement::setAttribute.
func setAttr(doc *html.Document, node int32, name, value string) {
	attrs := doc.Nodes[node].Attrs
	for i := range attrs {
		if attrs[i].Name == name {
			attrs[i].Value = value
			return
		}
	}
	doc.Nodes[node].Attrs = append(attrs, html.Attr{Name: name, Value: value})
}

// insertNode is FrameTree::insert_node's DOM part: "after" appends at the end, "before"
// inserts as the first child.
func insertNode(doc *html.Document, host, node int32, pos string) {
	if pos == "after" || doc.Nodes[host].FirstChild < 0 {
		doc.AppendChild(host, node)
		return
	}
	first := doc.Nodes[host].FirstChild
	// insertBefore(first)
	n := &doc.Nodes[node]
	n.Parent = host
	n.NextSibling = first
	n.PrevSibling = -1
	doc.Nodes[first].PrevSibling = node
	doc.Nodes[host].FirstChild = node
}

// elementParent returns the nearest element parent's node index, or -1.
func elementParent(doc *html.Document, node int32) int32 {
	for p := doc.Nodes[node].Parent; p > 0; p = doc.Nodes[p].Parent {
		if doc.Nodes[p].Type == html.ElementNode {
			return p
		}
	}
	return -1
}

// translateAttributes is AttributeTranslator::translate_attributes over a DOM element.
func translateAttributes(doc *html.Document, node int32) {
	style.TranslateAttributes(&attrNode{doc: doc, node: node})
}

// attrNode adapts a document element to style.AttrNode for AttributeTranslator.
type attrNode struct {
	doc  *html.Document
	node int32
}

func (a *attrNode) NodeName() string { return a.doc.Nodes[a.node].Name }

func (a *attrNode) GetAttribute(name string) string { return getAttr(a.doc, a.node, name) }

func (a *attrNode) SetAttribute(name, value string) { setAttr(a.doc, a.node, name, value) }

func (a *attrNode) HasAttribute(name string) bool { return hasAttr(a.doc, a.node, name) }

func (a *attrNode) Attributes() []style.AttrEntry {
	var out []style.AttrEntry
	for _, at := range a.doc.Nodes[a.node].Attrs {
		out = append(out, style.AttrEntry{Name: at.Name, Value: at.Value})
	}
	return out
}

func (a *attrNode) ChildElements() []style.AttrNode {
	var out []style.AttrNode
	for c := a.doc.Nodes[a.node].FirstChild; c >= 0; c = a.doc.Nodes[c].NextSibling {
		if a.doc.Nodes[c].Type == html.ElementNode {
			out = append(out, &attrNode{doc: a.doc, node: c})
		}
	}
	return out
}

func (a *attrNode) ElementsByTagName(tag string) []style.AttrNode {
	var out []style.AttrNode
	var walk func(int32)
	walk = func(n int32) {
		for c := a.doc.Nodes[n].FirstChild; c >= 0; c = a.doc.Nodes[c].NextSibling {
			if a.doc.Nodes[c].Type == html.ElementNode {
				if a.doc.Nodes[c].Name == tag {
					out = append(out, &attrNode{doc: a.doc, node: c})
				}
				walk(c)
			}
		}
	}
	walk(a.node)
	return out
}

// hasURL reports whether a declaration has a url() value.
func hasURL(decls []Declaration) bool {
	for _, d := range decls {
		if strings.Contains(strings.ToLower(d.Value), "url(") {
			return true
		}
	}
	return false
}
