package html

import "strings"

// Dump renders the document as reference/dom.php dumps it: one node per line, two spaces of
// indentation per depth, fields separated by spaces.
func (d *Document) Dump() string {
	var b strings.Builder
	d.dumpNode(&b, 0, 0)
	return b.String()
}

func (d *Document) dumpNode(b *strings.Builder, node, depth int32) {
	pad := strings.Repeat("  ", int(depth))
	n := &d.Nodes[node]
	switch n.Type {
	case DocumentNode:
		b.WriteString(pad + "doc\n")
	case DoctypeNode:
		b.WriteString(pad + "doctype " + escDump(n.Name) + " " + escDump(n.PublicID) + " " + escDump(n.SystemID) + "\n")
	case ElementNode:
		line := pad + "elem " + escDump(n.Name)
		for _, a := range n.Attrs {
			line += " " + escDump(a.Name) + "=" + escDump(a.Value)
		}
		b.WriteString(line + "\n")
	case TextNode:
		b.WriteString(pad + "text " + escDump(n.Data) + "\n")
	case CommentNode:
		b.WriteString(pad + "comment " + escDump(n.Data) + "\n")
	case PINode:
		b.WriteString(pad + "pi " + escDump(n.Name) + " " + escDump(n.Data) + "\n")
	case CDataNode:
		b.WriteString(pad + "cdata " + escDump(n.Data) + "\n")
	}
	for _, c := range children(d, node) {
		d.dumpNode(b, c, depth+1)
	}
}

// escDump escapes a dump field as reference/dom.php's esc().
func escDump(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return strings.ReplaceAll(s, "\r", "\\r")
}
