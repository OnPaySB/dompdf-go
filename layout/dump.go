// This file dumps the reflowed frame tree in reference/layout.php's format:
// the frames.php-style tree shape, plus one layout line per frame with its
// position and box sizes.

package layout

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/html"
)

// Dump renders the reflowed tree as reference/layout.php does: the tree shape
// of frame.Dump, then `layout <path> <decorator> <node> <x> <y> <content w>
// <content h> <margin box w> <margin box h>` per frame, in tree order, with
// paths of child indexes ("0" for the root, "0.1" for its second child).
func (c *Context) Dump() string {
	var b strings.Builder
	b.WriteString(frame.Dump(c.Tree))
	b.WriteString("layout\n")
	c.dumpLayout(&b, c.Tree.Root, "0")
	return b.String()
}

func (c *Context) dumpLayout(b *strings.Builder, f int32, path string) {
	fr := c.frame(f)
	x, xok := fr.GetPosition(0)
	y, yok := fr.GetPosition(1)
	cb := fr.GetContentBox()

	b.WriteString("layout ")
	b.WriteString(path)
	b.WriteString(" ")
	b.WriteString(fr.Decorator.Name())
	b.WriteString(" ")
	b.WriteString(c.dumpNodeDesc(f))
	b.WriteString(" ")
	b.WriteString(fmtPos(x, xok))
	b.WriteString(" ")
	b.WriteString(fmtPos(y, yok))
	b.WriteString(" ")
	b.WriteString(fmtFloat(cb[2]))
	b.WriteString(" ")
	b.WriteString(fmtFloat(cb[3]))
	b.WriteString(" ")
	b.WriteString(fmtFloat(c.marginWidth(f)))
	b.WriteString(" ")
	b.WriteString(fmtFloat(c.marginHeight(f)))
	b.WriteString("\n")

	i := 0
	for child := fr.FirstChild; child >= 0; child = c.frame(child).NextSibling {
		c.dumpLayout(b, child, path+"."+strconv.Itoa(i))
		i++
	}
}

// dumpNodeDesc is the node description of frames.php's dump().
func (c *Context) dumpNodeDesc(f int32) string {
	n := &c.Tree.Doc.Nodes[c.frame(f).Node]
	if n.Name == "dompdf_generated" {
		return "generated"
	}
	if n.Type == html.TextNode {
		return "text " + escDump(n.Data)
	}
	return "elem " + escDump(nodeNameOf(n))
}

// nodeNameOf is strtolower($node->nodeName).
func nodeNameOf(n *html.Node) string {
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

// fmtPos formats a frame position, "null" where PHP has null.
func fmtPos(v float64, ok bool) string {
	if !ok {
		return "null"
	}
	return fmtFloat(v)
}

// fmtFloat formats a length as PHP's sprintf('%.6F') (negative zero is
// printed unsigned, as PHP's formatter does).
func fmtFloat(v float64) string {
	if v == 0 {
		return "0.000000"
	}
	return fmt.Sprintf("%.6f", v)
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
