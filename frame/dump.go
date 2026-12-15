// This file dumps the constructed frame tree in reference/frames.php's format:
// `doc` and one line per frame — `frame <Decorator> <node> <display>
// <positioner> <reflower>`, two spaces of indentation per depth. Values escape
// \\, \t, \n and \r.

package frame

import (
	"strings"

	"github.com/onpaysb/dompdf-go/html"
)

// Dump renders the frame tree as reference/frames.php does.
func Dump(t *Tree) string {
	var b strings.Builder
	b.WriteString("doc\n")
	dumpFrame(t, &b, t.Root, 1)
	return b.String()
}

func dumpFrame(t *Tree, b *strings.Builder, frame int32, depth int) {
	pad := strings.Repeat("  ", depth)
	f := &t.Frames[frame]
	decorator := f.Decorator.Name()
	desc := nodeDesc(t, f.Node)
	display := displayOf(f.Style, "display")
	b.WriteString(pad)
	b.WriteString("frame ")
	b.WriteString(decorator)
	b.WriteString(" ")
	b.WriteString(desc)
	b.WriteString(" ")
	b.WriteString(escDump(display))
	b.WriteString(" ")
	b.WriteString(f.Positioner.Name())
	b.WriteString(" ")
	b.WriteString(f.Reflower.Name())
	b.WriteString("\n")

	for child := f.FirstChild; child >= 0; child = t.Frames[child].NextSibling {
		dumpFrame(t, b, child, depth+1)
	}
}

// nodeDesc is the node description of frames.php's dump(): `generated` for the
// generated content nodes, `text` with its content for text nodes, and `elem`
// with the node name otherwise.
func nodeDesc(t *Tree, node int32) string {
	n := &t.Doc.Nodes[node]
	if n.Name == "dompdf_generated" {
		return "generated"
	}
	if n.Type == html.TextNode {
		return "text " + escDump(n.Data)
	}
	return "elem " + escDump(nodeNameOf(t.Doc, node))
}

// escDump escapes \\, \t, \n and \r as reference/frames.php's esc() does.
func escDump(s string) string {
	if !strings.ContainsAny(s, "\\\t\n\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	return s
}
