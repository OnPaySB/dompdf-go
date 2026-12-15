// Small frame and DOM operations the reflow needs: the DOM split of
// Text::split_text, the node clone of AbstractFrameDecorator::copy and the
// generated-content frame of AbstractFrameReflower::_set_content.

package frame

import (
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// SplitText is DOMCharacterData::splitText: split the text node at the given
// character offset, keeping the head in node and returning the new tail node.
func SplitText(doc *html.Document, node int32, offset int) int32 {
	data := []rune(doc.Nodes[node].Data)
	head, tail := string(data[:offset]), string(data[offset:])
	doc.Nodes[node].Data = head

	split := doc.NewText(tail)
	insertAfter(doc, node, split)
	return split
}

// CloneNodeShallow is DOMNode::cloneNode() without children: a detached copy
// of the node with its attributes (elements) or data (text, comment).
func CloneNodeShallow(doc *html.Document, node int32) int32 {
	n := doc.Nodes[node]
	var clone int32
	switch n.Type {
	case html.TextNode:
		clone = doc.NewText(n.Data)
	case html.CommentNode:
		clone = doc.NewComment(n.Data)
	case html.CDataNode:
		clone = doc.NewCData(n.Data)
	default:
		attrs := append([]html.Attr(nil), n.Attrs...)
		clone = doc.NewElement(n.Name, attrs)
	}
	return clone
}

// insertAfter inserts node into the DOM right after ref.
func insertAfter(doc *html.Document, ref, node int32) {
	parent := doc.Nodes[ref].Parent
	if next := doc.Nodes[ref].NextSibling; next >= 0 {
		insertBefore(doc, parent, node, next)
	} else {
		appendNoMerge(doc, parent, node)
	}
}

// appendNoMerge appends a node as the last child, as PHP's DOMNode::appendChild
// does: no adjacent-text merging (Document.AppendChild merges, as libxml's
// xmlAddChild does for the parser).
func appendNoMerge(doc *html.Document, parent, child int32) {
	pn := &doc.Nodes[parent]
	cn := &doc.Nodes[child]
	if last := pn.LastChild; last >= 0 {
		doc.Nodes[last].NextSibling = child
		cn.PrevSibling = last
	} else {
		pn.FirstChild = child
	}
	pn.LastChild = child
	cn.Parent = parent
}

// MoveAppendChild is Frame::append_child($child) with update_node=true: the
// DOMNode::appendChild move semantics — the node is unlinked from its old
// parent and appended without text merging.
func (t *Tree) MoveAppendChild(parent, child int32) {
	pn, cn := t.Frames[parent].Node, t.Frames[child].Node
	if p := t.Doc.Nodes[cn].Parent; p >= 0 {
		t.Doc.Detach(p, cn)
	}
	appendNoMerge(t.Doc, pn, cn)
	t.AppendChild(parent, child, false)
}

// NewDecoratedFrame is `new Frame($node)` + Factory::decorate_frame: create
// and decorate a frame for an existing DOM node with the given style (the
// copy and _set_content operations of the reflow). Returns the new frame, or
// -1 when the frame was removed again (display: none).
func (t *Tree) NewDecoratedFrame(node int32, st *style.Style, root int32) int32 {
	f := t.newFrame(node)
	t.Frames[f].Style = st
	return t.DecorateFrame(f, root)
}
