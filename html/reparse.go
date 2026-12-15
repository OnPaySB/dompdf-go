package html

// xmlBuilder ports the tree construction of libxml2 2.10.4's HTMLparser.c (htmlAutoClose,
// htmlCheckImplied, htmlParseStartTag's misplaced checks, htmlAutoCloseOnClose's end tag
// priorities and htmlCheckParagraph), the reparse dompdf runs over masterminds' serialization.
// The events are what masterminds' OutputRules writes: a `<!DOCTYPE html>` line, then the tree.

type xmlBuilder struct {
	doc      *Document
	stack    []int32 // open elements, the name stack and node stack stay in sync
	depth    int     // discarded misplaced html, head and body tags
	htmlSeen int     // ctxt->html: 0 initial, 3 head seen, 10 body seen
}

func newXMLBuilder() *xmlBuilder {
	doc := NewDocument()
	return &xmlBuilder{doc: doc}
}

func (b *xmlBuilder) top() int32 {
	if len(b.stack) == 0 {
		return 0
	}
	return b.stack[len(b.stack)-1]
}

func (b *xmlBuilder) topName() string {
	if len(b.stack) == 0 {
		return ""
	}
	return b.doc.Nodes[b.stack[len(b.stack)-1]].Name
}

// push is htmlnamePush: it also tracks whether a head or body has been seen.
func (b *xmlBuilder) push(node int32) {
	name := b.doc.Nodes[node].Name
	if b.htmlSeen < 3 && name == "head" {
		b.htmlSeen = 3
	}
	if b.htmlSeen < 10 && name == "body" {
		b.htmlSeen = 10
	}
	b.stack = append(b.stack, node)
}

func (b *xmlBuilder) pop() {
	b.stack = b.stack[:len(b.stack)-1]
}

// doctype handles the `<!DOCTYPE html>` masterminds always writes.
func (b *xmlBuilder) doctype() {
	dt := b.doc.NewDoctype("html", "", "")
	b.doc.AppendChild(0, dt)
}

// startTag is htmlParseStartTag and the start-tag part of htmlParseElementInternal.
func (b *xmlBuilder) startTag(name string, attrs []Attr) {
	// htmlAutoClose: a start tag closes open elements it implies the end of.
	for len(b.stack) > 0 && xmlCheckAutoClose(name, b.topName()) {
		b.pop()
	}

	// htmlCheckImplied: html, head and body elements are implied when missing.
	b.checkImplied(name)

	// Avoid html at any level > 0, head at any level != 1 and recursive body.
	discard := false
	if len(b.stack) > 0 && name == "html" {
		discard = true
		b.depth++
	}
	if len(b.stack) != 1 && name == "head" {
		discard = true
		b.depth++
	}
	if name == "body" {
		for _, n := range b.stack {
			if b.doc.Nodes[n].Name == "body" {
				discard = true
				b.depth++
			}
		}
	}

	if !discard {
		ele := b.doc.NewElement(name, attrs)
		b.doc.AppendChild(b.top(), ele)
		b.push(ele)

		// Empty elements from the DTD definition are closed immediately.
		if xmlEmptyElements[name] {
			b.pop()
		}
	}
}

// checkImplied is htmlCheckImplied.
func (b *xmlBuilder) checkImplied(newtag string) {
	if newtag == "html" {
		return
	}
	if len(b.stack) == 0 {
		html := b.doc.NewElement("html", nil)
		b.doc.AppendChild(0, html)
		b.push(html)
	}
	if newtag == "body" || newtag == "head" {
		return
	}
	if len(b.stack) <= 1 && xmlHeadElements[newtag] {
		if b.htmlSeen >= 3 {
			// we already saw or generated a <head> before
			return
		}
		head := b.doc.NewElement("head", nil)
		b.doc.AppendChild(b.top(), head)
		b.push(head)
		return
	}
	if newtag != "noframes" && newtag != "frame" && newtag != "frameset" {
		if b.htmlSeen >= 10 {
			// we already saw or generated a <body> before
			return
		}
		for _, n := range b.stack {
			name := b.doc.Nodes[n].Name
			if name == "body" || name == "head" {
				return
			}
		}
		body := b.doc.NewElement("body", nil)
		b.doc.AppendChild(b.top(), body)
		b.push(body)
	}
}

// endTag is htmlParseEndTag with htmlAutoCloseOnClose.
func (b *xmlBuilder) endTag(name string) {
	if b.depth > 0 && (name == "html" || name == "body" || name == "head") {
		// if we ignored misplaced tags in htmlParseStartTag don't pop them out now
		b.depth--
		return
	}

	found := false
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.doc.Nodes[b.stack[i]].Name == name {
			found = true
			break
		}
	}
	if !found {
		// unexpected end tag, ignored
		return
	}

	// A misplaced end tag can only close elements with lower or equal priority.
	prio := xmlEndPriority(name)
	for i := len(b.stack) - 1; i >= 0; i-- {
		topName := b.doc.Nodes[b.stack[i]].Name
		if topName == name {
			break
		}
		if xmlEndPriority(topName) > prio {
			return
		}
	}

	for b.topName() != name {
		b.pop()
	}
	b.pop()
}

// text is htmlParseCharData: non-blank text in the html or head context implies a p element
// (htmlCheckParagraph), and adjacent runs merge in the tree (xmlSAX2Characters).
func (b *xmlBuilder) text(data string) {
	if data == "" {
		return
	}
	if !isBlank(data) {
		name := b.topName()
		if len(b.stack) == 0 || name == "html" || name == "head" {
			// htmlCheckParagraph
			for len(b.stack) > 0 && xmlCheckAutoClose("p", b.topName()) {
				b.pop()
			}
			b.checkImplied("p")
			p := b.doc.NewElement("p", nil)
			b.doc.AppendChild(b.top(), p)
			b.push(p)
		}
	} else if len(b.stack) == 0 {
		// Blanks at the document level are dropped (they cannot be added to the document node).
		return
	}
	node := b.doc.NewText(data)
	b.doc.AppendChild(b.top(), node)
}

// comment is htmlParseComment: comments keep their content.
func (b *xmlBuilder) comment(data string) {
	node := b.doc.NewComment(data)
	b.doc.AppendChild(b.top(), node)
}

// pi is a processing instruction round trip: the serialization's trailing `?` of `?>` becomes
// part of the data in libxml's PI parsing.
func (b *xmlBuilder) pi(target, data string) {
	node := b.doc.NewPI(target, data+"?")
	b.doc.AppendChild(b.top(), node)
}

// cdata: masterminds' CDATA sections serialize as `<![CDATA[...]]>`, which libxml's HTML parser
// drops.
func (b *xmlBuilder) cdata(data string) {}

// eof is htmlAutoClose(NULL): close all remaining open elements.
func (b *xmlBuilder) eof() {
	b.stack = b.stack[:0]
}

// isBlank is libxml's IS_BLANK_CH: space, tab, line feed and carriage return.
func isBlank(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r':
		default:
			return false
		}
	}
	return true
}

// reparse builds the final document from the masterminds tree, as the libxml reparse does
// (the serialization round trip is content-preserving for text and attributes).
func reparse(mm *Document) *Document {
	b := &xmlBuilder{doc: NewDocument()}
	b.doctype()
	for _, child := range children(mm, 0) {
		replay(mm, child, b)
	}
	b.eof()
	return b.doc
}

// replay feeds one masterminds node and its subtree to the libxml builder.
func replay(mm *Document, node int32, b *xmlBuilder) {
	n := &mm.Nodes[node]
	switch n.Type {
	case DoctypeNode:
		// OutputRules writes the HTML5 doctype once, before the children
	case CommentNode:
		b.comment(n.Data)
	case PINode:
		b.pi(n.Name, n.Data)
	case CDataNode:
		b.cdata(n.Data)
	case TextNode:
		b.text(n.Data)
	case ElementNode:
		// Script and style content serializes raw and libxml parses it as CDATA content.
		if n.Name == "script" || n.Name == "style" {
			var content string
			for _, c := range children(mm, node) {
				if mm.Nodes[c].Type == TextNode || mm.Nodes[c].Type == CDataNode {
					content += mm.Nodes[c].Data
				}
			}
			b.startTag(n.Name, replayAttrs(n.Attrs))
			if content != "" {
				cd := b.doc.NewCData(content)
				b.doc.AppendChild(b.top(), cd)
			}
			b.endTag(n.Name)
			return
		}
		b.startTag(n.Name, replayAttrs(n.Attrs))
		for _, c := range children(mm, node) {
			replay(mm, c, b)
		}
		if isA(n.Name, voidTag) {
			// void elements serialize without a closing tag
			return
		}
		b.endTag(n.Name)
	}
}

// replayAttrs is the attribute round trip of masterminds' serializer and the libxml reparse:
// empty values serialize without one (the non-boolean attribute rules never match with
// disable_html_ns), and libxml fills valueless boolean attributes with their name.
func replayAttrs(attrs []Attr) []Attr {
	out := attrs[:0:0]
	for _, a := range attrs {
		if a.Value == "" && xmlBoolAttrs[a.Name] {
			a.Value = a.Name
		}
		out = append(out, a)
	}
	return out
}

// children returns the child node indexes of a node.
func children(d *Document, node int32) []int32 {
	var out []int32
	for c := d.Nodes[node].FirstChild; c >= 0; c = d.Nodes[c].NextSibling {
		out = append(out, c)
	}
	return out
}
