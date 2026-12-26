// This file ports Frame/FrameTree.php: the frame tree over the DOM, its
// construction (build_tree and _build_tree_r with _remove_node) and
// insert_node, and the child operations of Frame.php (append_child and friends)
// working on the frame arena.

package frame

import (
	"errors"

	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// Tree is FrameTree plus the frame arena: one Frame per box, linked by slice
// indexes (-1 for none).
type Tree struct {
	Doc    *html.Document
	Frames []Frame
	Root   int32

	// _registry: frame id to frame index.
	byID map[int32]int32
	// node index to frame index (the frame_id attribute in PHP).
	byNode map[int32]int32

	// Frame::$ID_COUNTER. PHP's counter is static across documents; ids are
	// not compared by the dumps, so a per-tree counter cannot change output.
	idCounter int32

	// StyleCfg is the style configuration for the styles the decoration
	// creates (Stylesheet::create_style).
	StyleCfg *style.Config

	// Metrics measures text for the Image decorator's broken-image fallback
	// (FontMetrics::getTextWidth and getFontHeight).
	Metrics FontMetrics

	// ResolveImage is the Image/Cache::resolve_url hook (M14).
	ResolveImage func(url string) ImageInfo
}

// Build is FrameTree::build_tree: build the frame tree over the prepared DOM
// (run PrepareDOM first). The root is the first `html` element, or the
// document's first child as in PHP.
func Build(doc *html.Document) (*Tree, error) {
	root := findRootNode(doc)
	if root < 0 {
		return nil, errors.New("Requested HTML document contains no data.")
	}
	t := &Tree{
		Doc:    doc,
		Root:   -1,
		byID:   map[int32]int32{},
		byNode: map[int32]int32{},
	}
	t.Root = t.buildTreeR(root)
	return t, nil
}

// findRootNode is build_tree's root lookup: getElementsByTagName("html")
// ->item(0), else the DOM document's first child.
func findRootNode(doc *html.Document) int32 {
	for i := range doc.Nodes {
		if doc.Nodes[i].Type == html.ElementNode && doc.Nodes[i].Name == "html" {
			return int32(i)
		}
	}
	return doc.Nodes[0].FirstChild
}

// buildTreeR is FrameTree::_build_tree_r: create the frame for a node and its
// children, removing the hidden, empty text and empty image nodes from the DOM
// as it goes (PrepareDOM has done the same before the styles were applied).
func (t *Tree) buildTreeR(node int32) int32 {
	frame := t.newFrame(node)

	n := t.Doc.Nodes[node]
	if n.FirstChild < 0 {
		return frame
	}

	children := []int32{}
	for c := n.FirstChild; c >= 0; c = t.Doc.Nodes[c].NextSibling {
		children = append(children, c)
	}
	index := 0
	// INFO: The index does not advance when a node is removed, to avoid
	// skipping nodes, as in PHP.
	for index < len(children) {
		child := children[index]
		nodeName := nodeNameOf(t.Doc, child)

		// Skip non-displaying nodes
		if hiddenTags[nodeName] {
			if nodeName != "head" && nodeName != "style" {
				t.removeNode(node, &children, index)
			} else {
				index++
			}
			continue
		}
		// Skip empty text nodes
		if nodeName == "#text" && t.Doc.Nodes[child].Data == "" {
			t.removeNode(node, &children, index)
			continue
		}
		// Skip empty image nodes
		if nodeName == "img" && getAttr(t.Doc, child, "src") == "" {
			t.removeNode(node, &children, index)
			continue
		}

		t.AppendChild(frame, t.buildTreeR(child), false)
		index++
	}

	return frame
}

// newFrame creates, registers and ids a frame (Frame::__construct, set_id and
// the FrameTree registry).
func (t *Tree) newFrame(node int32) int32 {
	idx := int32(len(t.Frames))
	t.Frames = append(t.Frames, *newFrame(t, node))
	fr := &t.Frames[idx]

	// set_id: the id is stored as the node's frame_id attribute (elements only)
	fr.ID = t.idCounter
	t.idCounter++
	if t.Doc.Nodes[node].Type == html.ElementNode {
		setAttr(t.Doc, node, "frame_id", itoa(int(fr.ID)))
	}

	t.byID[fr.ID] = idx
	t.byNode[node] = idx
	return idx
}

// removeNode is FrameTree::_remove_node: remove a child from the DOM, merging
// the text nodes that become adjacent (the chained merge of PHP recursing on
// the next child), and drop it from the children list.
func (t *Tree) removeNode(node int32, children *[]int32, index int) {
	list := *children
	child := list[index]
	previousChild := t.Doc.Nodes[child].PrevSibling
	nextChild := t.Doc.Nodes[child].NextSibling
	t.Doc.Detach(node, child)
	if previousChild >= 0 && nextChild >= 0 {
		if t.Doc.Nodes[previousChild].Type == html.TextNode && t.Doc.Nodes[nextChild].Type == html.TextNode {
			t.Doc.Nodes[previousChild].Data += t.Doc.Nodes[nextChild].Data
			t.removeNode(node, children, index+1)
		}
	}
	list = *children
	*children = append(list[:index], list[index+1:]...)
}

// InsertNode is FrameTree::insert_node: insert a generated content node into
// the DOM, build its frame subtree and attach the frame to the parent frame.
// Returns the new frame's id (apply_styles stores it as dompdf_<pos>_frame_id).
func (t *Tree) InsertNode(node, newNode int32, pos string) int32 {
	if pos == "after" || t.Doc.Nodes[node].FirstChild < 0 {
		t.Doc.AppendChild(node, newNode)
	} else {
		insertBefore(t.Doc, node, newNode, t.Doc.Nodes[node].FirstChild)
	}

	t.buildTreeR(newNode)

	frameID := t.Frames[t.byNode[newNode]].ID
	frame := t.byNode[newNode]
	parent := t.byNode[node]

	if pos == "before" {
		t.PrependChild(parent, frame, false)
	} else {
		t.AppendChild(parent, frame, false)
	}

	return frameID
}

// GetFrame is FrameTree::get_frame (by id).
func (t *Tree) GetFrame(id int32) int32 {
	if idx, ok := t.byID[id]; ok {
		return idx
	}
	return -1
}

// FrameOf returns the frame of a DOM node (-1 when the node has none).
func (t *Tree) FrameOf(node int32) int32 {
	if idx, ok := t.byNode[node]; ok {
		return idx
	}
	return -1
}

// PrependChild is Frame::prepend_child: insert a new child at the beginning.
func (t *Tree) PrependChild(parent, child int32, updateNode bool) {
	if updateNode {
		var ref int32 = -1
		if t.Frames[parent].FirstChild >= 0 {
			ref = t.Frames[t.Frames[parent].FirstChild].Node
		}
		if ref >= 0 {
			insertBefore(t.Doc, t.Frames[parent].Node, t.Frames[child].Node, ref)
		} else {
			appendNode(t.Doc, t.Frames[parent].Node, t.Frames[child].Node)
		}
	}

	// Remove the child from its parent
	if t.Frames[child].Parent >= 0 {
		t.RemoveChild(t.Frames[child].Parent, child, false)
	}

	t.Frames[child].Parent = parent

	if t.Frames[parent].FirstChild < 0 {
		t.Frames[parent].FirstChild = child
		t.Frames[parent].LastChild = child
		t.Frames[child].NextSibling = -1
		t.Frames[child].PrevSibling = -1
	} else {
		t.Frames[t.Frames[parent].FirstChild].PrevSibling = child
		t.Frames[child].NextSibling = t.Frames[parent].FirstChild
		t.Frames[child].PrevSibling = -1
		t.Frames[parent].FirstChild = child
	}
}

// AppendChild is Frame::append_child: insert a new child at the end.
func (t *Tree) AppendChild(parent, child int32, updateNode bool) {
	if updateNode {
		appendNode(t.Doc, t.Frames[parent].Node, t.Frames[child].Node)
	}

	// Remove the child from its parent
	if t.Frames[child].Parent >= 0 {
		t.RemoveChild(t.Frames[child].Parent, child, false)
	}

	t.Frames[child].Parent = parent

	if t.Frames[parent].LastChild < 0 {
		t.Frames[parent].FirstChild = child
		t.Frames[parent].LastChild = child
		t.Frames[child].PrevSibling = -1
		t.Frames[child].NextSibling = -1
	} else {
		t.Frames[t.Frames[parent].LastChild].NextSibling = child
		t.Frames[child].PrevSibling = t.Frames[parent].LastChild
		t.Frames[child].NextSibling = -1
		t.Frames[parent].LastChild = child
	}
}

// InsertChildBefore is Frame::insert_child_before: insert a new child
// immediately before ref (or appended when ref is -1).
func (t *Tree) InsertChildBefore(parent, child, ref int32, updateNode bool) {
	if ref == t.Frames[parent].FirstChild {
		t.PrependChild(parent, child, updateNode)
		return
	}
	if ref < 0 {
		t.AppendChild(parent, child, updateNode)
		return
	}
	if t.Frames[ref].Parent != parent {
		panic("Reference child is not a child of this node.")
	}

	if updateNode {
		insertBefore(t.Doc, t.Frames[parent].Node, t.Frames[child].Node, t.Frames[ref].Node)
	}

	// Remove the child from its parent
	if t.Frames[child].Parent >= 0 {
		t.RemoveChild(t.Frames[child].Parent, child, false)
	}

	t.Frames[child].Parent = parent
	t.Frames[child].NextSibling = ref
	t.Frames[child].PrevSibling = t.Frames[ref].PrevSibling

	if t.Frames[ref].PrevSibling >= 0 {
		t.Frames[t.Frames[ref].PrevSibling].NextSibling = child
	}
	t.Frames[ref].PrevSibling = child
}

// InsertChildAfter is Frame::insert_child_after: insert a new child immediately
// after ref (or prepended when ref is -1).
func (t *Tree) InsertChildAfter(parent, child, ref int32, updateNode bool) {
	if ref == t.Frames[parent].LastChild {
		t.AppendChild(parent, child, updateNode)
		return
	}
	if ref < 0 {
		t.PrependChild(parent, child, updateNode)
		return
	}
	if t.Frames[ref].Parent != parent {
		panic("Reference child is not a child of this node.")
	}

	if updateNode {
		if t.Frames[ref].NextSibling >= 0 {
			nextNode := t.Frames[t.Frames[ref].NextSibling].Node
			insertBefore(t.Doc, t.Frames[parent].Node, t.Frames[child].Node, nextNode)
		} else {
			appendNode(t.Doc, t.Frames[parent].Node, t.Frames[child].Node)
		}
	}

	// Remove the child from its parent
	if t.Frames[child].Parent >= 0 {
		t.RemoveChild(t.Frames[child].Parent, child, false)
	}

	t.Frames[child].Parent = parent
	t.Frames[child].PrevSibling = ref
	t.Frames[child].NextSibling = t.Frames[ref].NextSibling

	if t.Frames[ref].NextSibling >= 0 {
		t.Frames[t.Frames[ref].NextSibling].PrevSibling = child
	}
	t.Frames[ref].NextSibling = child
}

// RemoveChild is Frame::remove_child: unlink a child frame, updating the DOM
// when updateNode is set.
func (t *Tree) RemoveChild(parent, child int32, updateNode bool) {
	if t.Frames[child].Parent != parent {
		panic("Child not found in this frame")
	}

	if updateNode {
		t.Doc.Detach(t.Frames[parent].Node, t.Frames[child].Node)
	}

	if child == t.Frames[parent].FirstChild {
		t.Frames[parent].FirstChild = t.Frames[child].NextSibling
	}
	if child == t.Frames[parent].LastChild {
		t.Frames[parent].LastChild = t.Frames[child].PrevSibling
	}
	if t.Frames[child].PrevSibling >= 0 {
		t.Frames[t.Frames[child].PrevSibling].NextSibling = t.Frames[child].NextSibling
	}
	if t.Frames[child].NextSibling >= 0 {
		t.Frames[t.Frames[child].NextSibling].PrevSibling = t.Frames[child].PrevSibling
	}
	t.Frames[child].NextSibling = -1
	t.Frames[child].PrevSibling = -1
	t.Frames[child].Parent = -1
}

// nodeNameOf is strtolower($child->nodeName) over the DOM: the PHP DOM node
// name (the element name lowercased, "#text", "#comment" or "#cdata-section").
func nodeNameOf(doc *html.Document, node int32) string {
	n := &doc.Nodes[node]
	switch n.Type {
	case html.TextNode:
		return "#text"
	case html.CommentNode:
		return "#comment"
	case html.CDataNode:
		return "#cdata-section"
	}
	return n.Name
}
