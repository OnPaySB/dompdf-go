// Package html ports Dompdf::loadHtml and processHtml from dompdf 3.1.6: the encoding
// detection and meta-charset handling, the HTML5 tree building of masterminds/html5
// (src/HTML5/Parser/DOMTreeBuilder.php, Tokenizer.php and Elements.php), the HTML
// serialization and libxml reparse dompdf normalises the document with
// (src/HTML5/Serializer/OutputRules.php over libxml2 2.10.4's HTMLparser.c), and
// loadDOM's text node cleanup.
//
// The document is an arena of nodes: children, parent and siblings are int32 indexes.
package html

import "strings"

// NodeType is the kind of a DOM node, as PHP's DOM node types used in the dump.
type NodeType int32

const (
	DocumentNode NodeType = iota
	DoctypeNode
	ElementNode
	TextNode
	CommentNode
	PINode
	CDataNode
)

// Attr is an element attribute, in DOM order.
type Attr struct {
	Name  string
	Value string
}

// Node is one DOM node. Name is the element name (lowercased), doctype name or PI target;
// Data is the text, comment or CDATA content or PI data.
type Node struct {
	Type     NodeType
	Name     string
	Data     string
	PublicID string
	SystemID string
	Attrs    []Attr

	Parent      int32
	FirstChild  int32
	LastChild   int32
	PrevSibling int32
	NextSibling int32
}

// Document is a DOM tree in one arena. Index 0 is the document node.
type Document struct {
	Nodes []Node
}

// NewDocument creates a document with its document node.
func NewDocument() *Document {
	d := &Document{Nodes: make([]Node, 1)}
	d.Nodes[0].Type = DocumentNode
	d.Nodes[0].Parent = -1
	d.Nodes[0].FirstChild = -1
	d.Nodes[0].LastChild = -1
	d.Nodes[0].PrevSibling = -1
	d.Nodes[0].NextSibling = -1
	return d
}

func (d *Document) addNode(n Node) int32 {
	n.Parent = -1
	n.FirstChild = -1
	n.LastChild = -1
	n.PrevSibling = -1
	n.NextSibling = -1
	d.Nodes = append(d.Nodes, n)
	return int32(len(d.Nodes) - 1)
}

// NewElement creates an element node.
func (d *Document) NewElement(name string, attrs []Attr) int32 {
	return d.addNode(Node{Type: ElementNode, Name: name, Attrs: attrs})
}

// NewText creates a text node.
func (d *Document) NewText(data string) int32 {
	return d.addNode(Node{Type: TextNode, Data: data})
}

// NewComment creates a comment node.
func (d *Document) NewComment(data string) int32 {
	return d.addNode(Node{Type: CommentNode, Data: data})
}

// NewDoctype creates a document type node.
func (d *Document) NewDoctype(name, publicID, systemID string) int32 {
	return d.addNode(Node{Type: DoctypeNode, Name: name, PublicID: publicID, SystemID: systemID})
}

// NewPI creates a processing instruction node.
func (d *Document) NewPI(target, data string) int32 {
	return d.addNode(Node{Type: PINode, Name: target, Data: data})
}

// NewCData creates a CDATA section node.
func (d *Document) NewCData(data string) int32 {
	return d.addNode(Node{Type: CDataNode, Data: data})
}

// AppendChild appends a node as the last child of parent, as DOMNode::appendChild.
// Adjacent text (or CDATA) nodes merge, as libxml's xmlAddChild does.
func (d *Document) AppendChild(parent, child int32) {
	pn := &d.Nodes[parent]
	cn := &d.Nodes[child]
	if last := pn.LastChild; last >= 0 {
		ln := &d.Nodes[last]
		if ln.Type == TextNode && cn.Type == TextNode {
			ln.Data += cn.Data
			return
		}
		if ln.Type == CDataNode && cn.Type == CDataNode {
			ln.Data += cn.Data
			return
		}
		ln.NextSibling = child
		cn.PrevSibling = last
	} else {
		pn.FirstChild = child
	}
	pn.LastChild = child
	cn.Parent = parent
}

// RemoveTextNodes removes all #text children of a node, as Dompdf::removeTextNodes.
func (d *Document) RemoveTextNodes(node int32) {
	var next int32
	for child := d.Nodes[node].FirstChild; child >= 0; child = next {
		next = d.Nodes[child].NextSibling
		if d.Nodes[child].Type == TextNode {
			d.detach(node, child)
		}
	}
}

func (d *Document) detach(parent, node int32) {
	pn := &d.Nodes[parent]
	n := &d.Nodes[node]
	if n.PrevSibling >= 0 {
		d.Nodes[n.PrevSibling].NextSibling = n.NextSibling
	} else {
		pn.FirstChild = n.NextSibling
	}
	if n.NextSibling >= 0 {
		d.Nodes[n.NextSibling].PrevSibling = n.PrevSibling
	} else {
		pn.LastChild = n.PrevSibling
	}
	n.Parent = -1
	n.PrevSibling = -1
	n.NextSibling = -1
}

// Detach removes a node from its parent without freeing it, as DOMNode::removeChild.
func (d *Document) Detach(parent, node int32) {
	d.detach(parent, node)
}

// Find returns the index of the first element with the given name, or -1.
func (d *Document) Find(name string) int32 {
	for i := range d.Nodes {
		if d.Nodes[i].Type == ElementNode && d.Nodes[i].Name == name {
			return int32(i)
		}
	}
	return -1
}

// TextContent is DOMNode::$nodeValue for an element (its textContent): the
// text of its descendant text and CDATA nodes, in document order. For a text
// node it is the node's data.
func (d *Document) TextContent(node int32) string {
	n := &d.Nodes[node]
	if n.Type == TextNode || n.Type == CDataNode {
		return n.Data
	}
	var b strings.Builder
	var walk func(int32)
	walk = func(p int32) {
		for ch := d.Nodes[p].FirstChild; ch >= 0; ch = d.Nodes[ch].NextSibling {
			c := &d.Nodes[ch]
			switch c.Type {
			case TextNode, CDataNode:
				b.WriteString(c.Data)
			case ElementNode:
				walk(ch)
			}
		}
	}
	walk(node)
	return b.String()
}
