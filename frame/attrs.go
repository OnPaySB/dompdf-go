// Small DOM attribute helpers shared by the frame construction (PHP's
// DOMElement::getAttribute/setAttribute/hasAttribute).

package frame

import (
	"strconv"

	"github.com/onpaysb/dompdf-go/html"
)

// getAttr returns an attribute value ("" when missing).
func getAttr(doc *html.Document, node int32, name string) string {
	for _, a := range doc.Nodes[node].Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

// hasAttr reports whether an element node has an attribute.
func hasAttr(doc *html.Document, node int32, name string) bool {
	for _, a := range doc.Nodes[node].Attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}

// setAttr sets an attribute value, keeping its position, as
// DOMElement::setAttribute.
func setAttr(doc *html.Document, node int32, name, value string) {
	attrs := doc.Nodes[node].Attrs
	for i := range attrs {
		if attrs[i].Name == name {
			attrs[i].Value = value
			return
		}
	}
	doc.Nodes[node].Attrs = append(attrs, html.Attr{Name: name, Value: value})
}

// itoa formats an int like PHP's string cast.
func itoa(v int) string { return strconv.Itoa(v) }
