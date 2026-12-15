// Package frame ports dompdf's frame tree: Frame.php, Frame/FrameTree.php and the decorators
// and reflowers of FrameDecorator/ and FrameReflower/.
//
// This file ports the DOM preparation of FrameTree::_build_tree_r and its _remove_node: the
// nodes that get no frames (the hidden tags) are removed from the tree before the stylesheets
// are matched, except head and style which stay but get no frames of their own.
package frame

import "github.com/onpaysb/dompdf-go/html"

// hiddenTags is FrameTree::$HIDDEN_TAGS: the nodes that get no frames.
var hiddenTags = map[string]bool{
	"area": true, "base": true, "basefont": true, "head": true, "style": true, "meta": true,
	"title": true, "colgroup": true, "noembed": true, "param": true, "#comment": true,
}

// PrepareDOM is FrameTree::build_tree's DOM work: fix_tables' tbody and caption fixup, then
// _build_tree_r's hidden tag handling (hidden tags other than head and style, which stay but
// get no frames, are removed, merging the text nodes around them as _remove_node does).
func PrepareDOM(doc *html.Document) {
	fixTables(doc)
	removeHidden(doc)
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

// insertBefore moves a node before a sibling of the same parent.
func insertBefore(doc *html.Document, parent, node, before int32) {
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

// removeHidden is _build_tree_r's hidden tag handling.
func removeHidden(doc *html.Document) {
	var walk func(int32)
	walk = func(node int32) {
		var next int32
		for child := doc.Nodes[node].FirstChild; child >= 0; child = next {
			next = doc.Nodes[child].NextSibling
			n := &doc.Nodes[child]
			name := n.Name
			if n.Type == html.CommentNode {
				name = "#comment"
			}
			if hiddenTags[name] {
				// head and style stay in the tree, but get no frames and are not walked
				if name != "head" && name != "style" {
					removeNode(doc, node, child)
				}
				continue
			}
			if n.Type == html.ElementNode {
				walk(child)
			}
		}
	}
	walk(0)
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

// removeNode is FrameTree::_remove_node: detach a node, merging the text nodes that become
// adjacent.
func removeNode(doc *html.Document, parent, node int32) {
	prev := doc.Nodes[node].PrevSibling
	next := doc.Nodes[node].NextSibling
	doc.Detach(parent, node)
	if prev >= 0 && next >= 0 {
		a := &doc.Nodes[prev]
		b := &doc.Nodes[next]
		if a.Type == html.TextNode && b.Type == html.TextNode {
			a.Data += b.Data
			doc.Detach(parent, next)
		}
	}
}
