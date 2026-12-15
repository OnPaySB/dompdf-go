package html

// mmBuilder ports masterminds/html5's Parser/DOMTreeBuilder.php (with TreeBuildingRules.php),
// the tree builder dompdf parses HTML with.

// Insertion modes, as DOMTreeBuilder's IM_* constants.
const (
	imInitial    = 0
	imBeforeHTML = 1
	imBeforeHead = 2
	imInHead     = 3
	imAfterHead  = 5
	imInBody     = 6
	imAfterBody  = 17
	imInSvg      = 22
	imInMathML   = 23
)

type mmBuilder struct {
	doc        *Document
	current    int32
	insertMode int
	onlyInline string
	hasHTML    bool
}

func newMMBuilder() *mmBuilder {
	doc := NewDocument()
	dt := doc.NewDoctype("html", "", "")
	doc.AppendChild(0, dt)
	return &mmBuilder{doc: doc, current: 0, insertMode: imInitial}
}

// doctype is DOMTreeBuilder::doctype: the document type is always the HTML5 one (created with
// the document); parsing it only moves the insertion mode.
func (b *mmBuilder) doctype(name string) {
	if b.insertMode > imInitial {
		// parse error: illegal placement of DOCTYPE tag, ignored
		return
	}
	b.insertMode = imBeforeHTML
}

// startTag is DOMTreeBuilder::startTag. It returns the element mask for the tokenizer.
func (b *mmBuilder) startTag(name string, attrs []Attr, selfClosing bool) int {
	// Make sure we have an html element.
	if !b.hasHTML && name != "html" {
		b.startTag("html", nil, false)
	}
	if name == "html" {
		b.hasHTML = true
	}

	if b.insertMode == imInitial {
		// quirks mode; not used further
	}

	if name == "image" && b.insertMode != imInSvg && b.insertMode != imInMathML {
		name = "img"
	}

	// Autoclose p tags where appropriate.
	if b.insertMode >= imInBody && isA(name, autocloseP) {
		b.autoclose("p")
	}

	switch name {
	case "html":
		b.insertMode = imBeforeHead
	case "head":
		if b.insertMode > imBeforeHead {
			// parse error: unexpected head tag outside of head context
		} else {
			b.insertMode = imInHead
		}
	case "body":
		b.insertMode = imInBody
	case "svg":
		b.insertMode = imInSvg
	case "math":
		b.insertMode = imInMathML
	case "noscript":
		if b.insertMode == imInHead {
			b.insertMode = 4 // IM_IN_HEAD_NOSCRIPT
		}
	}

	if b.onlyInline != "" && isA(name, blockTag) {
		b.autoclose(b.onlyInline)
		b.onlyInline = ""
	}

	// Some table related tags have optional end tags that force auto closing of parents.
	if parents, ok := optionalEndElementsParentsToClose[name]; ok {
		for _, parent := range parents {
			if cur := b.current; cur > 0 && b.doc.Nodes[cur].Type == ElementNode && b.doc.Nodes[cur].Name == parent {
				b.autoclose(parent)
			}
		}
	}

	kept := attrs[:0:0]
	for _, a := range attrs {
		if a.Name == "xmlns" {
			// xmlns attributes can't be set
			continue
		}
		kept = append(kept, a)
	}
	ele := b.doc.NewElement(name, kept)

	if isA(name, blockOnlyInline) {
		b.onlyInline = name
	}

	if treeRulesTags[name] {
		// Some elements have special processing rules.
		b.current = b.treeRules(ele, name)
	} else {
		b.doc.AppendChild(b.current, ele)
		if !isA(name, voidTag) {
			b.current = ele
		}
		if isHtml5Element(name) {
			selfClosing = false
		}
	}

	// Last-ditch attempt to correct for cases where no head/body elements are provided.
	if b.insertMode <= imBeforeHead && name != "head" && name != "html" {
		b.insertMode = imInBody
	}

	if selfClosing {
		b.endTag(name)
	}

	return elementMask(name)
}

// treeRules is TreeBuildingRules::evaluate: for optional-end-tag elements, insert as a sibling
// when the current element is one to close.
func (b *mmBuilder) treeRules(ele int32, name string) int32 {
	match := treeRulesMatch[name]
	cur := b.current
	if cur > 0 && b.doc.Nodes[cur].Type == ElementNode {
		for _, m := range match {
			if b.doc.Nodes[cur].Name == m {
				b.doc.AppendChild(b.doc.Nodes[cur].Parent, ele)
				return ele
			}
		}
	}
	b.doc.AppendChild(cur, ele)
	return ele
}

// endTag is DOMTreeBuilder::endTag.
func (b *mmBuilder) endTag(name string) {
	// An end tag for br is treated as an opening tag.
	if name == "br" {
		b.startTag("br", nil, false)
		return
	}
	// Ignore closing tags for other unary elements.
	if isA(name, voidTag) {
		return
	}

	if b.insertMode <= imBeforeHTML {
		switch name {
		case "html", "br", "head", "title":
			b.startTag("html", nil, false)
			b.endTag(name)
			b.insertMode = imBeforeHead
			return
		}
		// Illegal closing tag at global scope, ignored.
		return
	}

	if name == "html" {
		return
	}

	b.autoclose(name)
	// if not found: parse error "Could not find closing tag"

	switch name {
	case "head":
		b.insertMode = imAfterHead
	case "body":
		b.insertMode = imAfterBody
	case "svg", "mathml":
		b.insertMode = imInBody
	}
}

// text is DOMTreeBuilder::text.
func (b *mmBuilder) text(data string) {
	if b.insertMode < imInHead {
		// Text before the head is ignored.
		return
	}
	node := b.doc.NewText(data)
	b.doc.AppendChild(b.current, node)
}

// comment is DOMTreeBuilder::comment.
func (b *mmBuilder) comment(data string) {
	node := b.doc.NewComment(data)
	b.doc.AppendChild(b.current, node)
}

// cdata is DOMTreeBuilder::cdata.
func (b *mmBuilder) cdata(data string) {
	node := b.doc.NewCData(data)
	b.doc.AppendChild(b.current, node)
}

// processingInstruction is DOMTreeBuilder::processingInstruction (without an instruction
// processor, as dompdf uses it).
func (b *mmBuilder) processingInstruction(target, data string) {
	if b.insertMode == imInitial && lowerASCII(target) == "xml" {
		// Ignore initial XML declaration, per the spec.
		return
	}
	node := b.doc.NewPI(target, data)
	b.doc.AppendChild(b.current, node)
}

// autoclose climbs the tree and moves the insertion point above the closest node with the
// matching tag, as DOMTreeBuilder::autoclose. Closing a p stops at any other AUTOCLOSE_P
// ancestor, whose insertion would already have closed an open p.
func (b *mmBuilder) autoclose(tagName string) bool {
	blocked := false
	for n := b.current; n > 0; {
		node := &b.doc.Nodes[n]
		if node.Type != ElementNode {
			break
		}
		if !blocked {
			if node.Name == tagName {
				b.current = node.Parent
				return true
			}
			blocked = tagName == "p" && n != b.current && isA(node.Name, autocloseP)
		}
		n = node.Parent
	}
	return false
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
