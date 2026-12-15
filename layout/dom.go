// Small DOM attribute helpers for the reflow (DOMElement::getAttribute,
// setAttribute, removeAttribute), as in frame/attrs.go.

package layout

import (
	"strings"

	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/html"
)

// attrOf returns an attribute value ("" when missing).
func attrOf(t *frame.Tree, node int32, name string) string {
	for _, a := range t.Doc.Nodes[node].Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

// setAttrOf sets an attribute value, keeping its position.
func setAttrOf(t *frame.Tree, node int32, name, value string) {
	attrs := t.Doc.Nodes[node].Attrs
	for i := range attrs {
		if attrs[i].Name == name {
			attrs[i].Value = value
			return
		}
	}
	t.Doc.Nodes[node].Attrs = append(attrs, html.Attr{Name: name, Value: value})
}

// removeAttrOf removes an attribute (DOMNode::removeAttribute).
func removeAttrOf(t *frame.Tree, node int32, name string) {
	attrs := t.Doc.Nodes[node].Attrs
	for i := range attrs {
		if attrs[i].Name == name {
			t.Doc.Nodes[node].Attrs = append(attrs[:i], attrs[i+1:]...)
			return
		}
	}
}

// containsRune reports whether s contains r (Helpers::is_percent's mb_strpos).
func containsRune(s string, r rune) bool {
	return strings.ContainsRune(s, r)
}
