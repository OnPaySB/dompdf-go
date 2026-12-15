// This file ports the DOM preparation of FrameTree::build_tree: fix_tables' tbody and caption
// fixup, and _build_tree_r's DOM pass (the hidden tags of FrameTree::$HIDDEN_TAGS, empty text
// nodes and empty image nodes are removed, merging the text nodes around them as _remove_node
// does). PHP runs this before Stylesheet::apply_styles, so the styles match against the pruned
// DOM; frame.Build then walks it.
package frame

import "github.com/onpaysb/dompdf-go/html"

// hiddenTags is FrameTree::$HIDDEN_TAGS: the nodes that get no frames.
var hiddenTags = map[string]bool{
	"area": true, "base": true, "basefont": true, "head": true, "style": true, "meta": true,
	"title": true, "colgroup": true, "noembed": true, "param": true, "#comment": true,
}

// PrepareDOM is FrameTree::build_tree's DOM work: fix_tables' tbody and caption fixup, then
// _build_tree_r's removal pass (hidden tags other than head and style, which stay but get no
// frames of their own, empty text nodes and empty image nodes, merging adjacent text nodes as
// _remove_node does).
func PrepareDOM(doc *html.Document) {
	fixTables(doc)
	pruneDOM(doc)
}

// fixTables is FrameTree::fix_tables: it moves table captions before their tables and wraps
// runs of <tr> children of a table in new tbody elements.
func fixTables(doc *html.Document) {
	// Move table caption before the table
	for _, caption := range findChildrenOf(doc, "table", "caption") {
		table := doc.Nodes[caption].Parent
		parent := doc.Nodes[table].Parent
		if parent < 0 {
			continue
		}
		doc.Detach(table, caption)
		insertBefore(doc, parent, caption, table)
	}

	// Add missing TBODYs around TR
	for _, firstRow := range findChildrenOf(doc, "table", "tr") {
		tableNode := doc.Nodes[firstRow].Parent
		tbody := doc.NewElement("tbody", nil)
		hasRows := false
		tableChild := firstRow
		for tableChild >= 0 {
			next := doc.Nodes[tableChild].NextSibling
			if doc.Nodes[tableChild].Type == html.ElementNode && doc.Nodes[tableChild].Name == "tr" {
				doc.Detach(tableNode, tableChild)
				doc.AppendChild(tbody, tableChild)
				hasRows = true
			} else {
				if hasRows {
					insertBefore(doc, tableNode, tbody, tableChild)
					tbody = doc.NewElement("tbody", nil)
					hasRows = false
				}
			}
			tableChild = next
		}
		if hasRows {
			doc.AppendChild(tableNode, tbody)
		}
	}
}

// findChildrenOf returns the first child of each element named parent with the given name
// (the `//parent/child[1]` queries of fix_tables).
func findChildrenOf(doc *html.Document, parent, child string) []int32 {
	var out []int32
	for i := range doc.Nodes {
		if doc.Nodes[i].Type != html.ElementNode || doc.Nodes[i].Name != parent {
			continue
		}
		for c := doc.Nodes[i].FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
			if doc.Nodes[c].Type == html.ElementNode && doc.Nodes[c].Name == child {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// insertBefore moves a node before a sibling of the same parent, as
// DOMNode::insertBefore (a node already in the tree is moved).
func insertBefore(doc *html.Document, parent, node, before int32) {
	if p := doc.Nodes[node].Parent; p >= 0 {
		doc.Detach(p, node)
	}
	n := &doc.Nodes[node]
	prev := doc.Nodes[before].PrevSibling
	n.Parent = parent
	n.NextSibling = before
	n.PrevSibling = prev
	doc.Nodes[before].PrevSibling = node
	if prev >= 0 {
		doc.Nodes[prev].NextSibling = node
	} else {
		doc.Nodes[parent].FirstChild = node
	}
}

// pruneDOM is _build_tree_r's DOM pass: the removals it does while building
// frames. It walks the same subtree (the root's) in the same order, with the
// same _remove_node semantics, but creates no frames.
func pruneDOM(doc *html.Document) {
	root := findRootNode(doc)
	if root < 0 {
		return
	}
	pruneR(doc, root)
}

// pruneR walks one node's children as _build_tree_r does.
func pruneR(doc *html.Document, node int32) {
	n := doc.Nodes[node]
	if n.FirstChild < 0 {
		return
	}

	children := []int32{}
	for c := n.FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
		children = append(children, c)
	}
	index := 0
	for index < len(children) {
		child := children[index]
		nodeName := nodeNameOf(doc, child)

		// Skip non-displaying nodes
		if hiddenTags[nodeName] {
			if nodeName != "head" && nodeName != "style" {
				removeNodeR(doc, node, &children, index)
			} else {
				index++
			}
			continue
		}
		// Skip empty text nodes
		if nodeName == "#text" && doc.Nodes[child].Data == "" {
			removeNodeR(doc, node, &children, index)
			continue
		}
		// Skip empty image nodes
		if nodeName == "img" && getAttr(doc, child, "src") == "" {
			removeNodeR(doc, node, &children, index)
			continue
		}

		pruneR(doc, child)
		index++
	}
}

// removeNodeR is FrameTree::_remove_node: detach a node, merging the text nodes
// that become adjacent (chaining as PHP's recursion on the next child does).
func removeNodeR(doc *html.Document, node int32, children *[]int32, index int) {
	list := *children
	child := list[index]
	previousChild := doc.Nodes[child].PrevSibling
	nextChild := doc.Nodes[child].NextSibling
	doc.Detach(node, child)
	if previousChild >= 0 && nextChild >= 0 {
		a := &doc.Nodes[previousChild]
		b := &doc.Nodes[nextChild]
		if a.Type == html.TextNode && b.Type == html.TextNode {
			a.Data += b.Data
			removeNodeR(doc, node, children, index+1)
		}
	}
	list = *children
	*children = append(list[:index], list[index+1:]...)
}

// FrameElements returns the nodes that get frames, in document order: the element nodes whose
// subtree _build_tree_r walks (everything except the skipped head and style subtrees).
func FrameElements(doc *html.Document) []int32 {
	var out []int32
	var walk func(int32)
	walk = func(node int32) {
		for child := doc.Nodes[node].FirstChild; child >= 0; child = doc.Nodes[child].NextSibling {
			n := &doc.Nodes[child]
			if n.Type != html.ElementNode {
				continue
			}
			if n.Name == "head" || n.Name == "style" {
				continue
			}
			out = append(out, child)
			walk(child)
		}
	}
	walk(0)
	return out
}
