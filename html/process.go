package html

import "strings"

// Stylesheet is one `<link rel=stylesheet>` or `<style>` of processHtml's document-order
// stylesheet collection.
type Stylesheet struct {
	Link    bool   // true for a <link>, false for a <style>
	Href    string // the link's href attribute
	Media   string // the media attribute
	Type    string // the type attribute
	Rel     string // the rel attribute
	Content string // the style element's text (including comment contents)
}

// Stylesheets collects the stylesheet links and style elements in document order, as
// processHtml does before loading them (the media filtering and loading are the stylesheet's).
func (d *Document) Stylesheets() []Stylesheet {
	var out []Stylesheet
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type != ElementNode {
			continue
		}
		switch n.Name {
		case "link":
			out = append(out, Stylesheet{
				Link:  true,
				Href:  attrValue(n, "href"),
				Media: attrValue(n, "media"),
				Type:  attrValue(n, "type"),
				Rel:   attrValue(n, "rel"),
			})
		case "style":
			var content string
			for _, c := range children(d, int32(i)) {
				// nodeValue of text and comment children, "Handle <style><!-- blah --></style>"
				switch d.Nodes[c].Type {
				case TextNode, CommentNode, CDataNode:
					content += d.Nodes[c].Data
				}
			}
			out = append(out, Stylesheet{
				Media:   attrValue(n, "media"),
				Type:    attrValue(n, "type"),
				Content: content,
			})
		}
	}
	return out
}

// BaseHref returns the href of the first <base> element, as processHtml reads it (""
// when there is none).
func (d *Document) BaseHref() string {
	for i := range d.Nodes {
		if d.Nodes[i].Type == ElementNode && d.Nodes[i].Name == "base" {
			return attrValue(&d.Nodes[i], "href")
		}
	}
	return ""
}

// MetaInfo is the document information render() reads from the <title> and <meta> elements.
type MetaInfo struct {
	Title       string
	Author      string
	Keywords    string
	Subject     string
	DefaultView string // the content of the first <meta name="dompdf.view">
}

// MetaInfo returns the document title and meta information.
func (d *Document) MetaInfo() MetaInfo {
	var info MetaInfo
	seenTitle := false
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type != ElementNode {
			continue
		}
		switch n.Name {
		case "title":
			if !seenTitle {
				seenTitle = true
				info.Title = strings.TrimSpace(metaInfoTitleText(d, int32(i)))
			}
		case "meta":
			name := mbStrToLower(attrValue(n, "name"))
			value := strings.TrimSpace(attrValue(n, "content"))
			switch name {
			case "author":
				info.Author = value
			case "keywords":
				info.Keywords = value
			case "description":
				info.Subject = value
			case "dompdf.view":
				info.DefaultView = value
			}
		}
	}
	return info
}

// metaInfoTitleText returns the concatenated text of a title element.
func metaInfoTitleText(d *Document, node int32) string {
	var s string
	for _, c := range children(d, node) {
		if d.Nodes[c].Type == TextNode {
			s += d.Nodes[c].Data
		}
	}
	return s
}

func attrValue(n *Node, name string) string {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

func mbStrToLower(s string) string {
	// mb_strtolower($s, "UTF-8")
	return strings.ToLower(s)
}
