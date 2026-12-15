package html

import (
	"bytes"
)

// Load is Dompdf::loadHtml: BOM detection, encoding conversion, the meta charset handling,
// the HTML5 parse (masterminds/html5), the libxml reparse dompdf normalises the structure
// with, and loadDOM's text node removal.
func Load(src []byte, encoding string) *Document {
	src = preprocess(src, encoding)

	// Parse the document and normalise its structure.
	mm := newMMBuilder()
	tokenize(src, mm)
	doc := reparse(mm.doc)

	// loadDOM removes #text children of nodes that shouldn't have them.
	for _, tag := range []string{"html", "head", "table", "tbody", "thead", "tfoot", "tr"} {
		for i := range doc.Nodes {
			if doc.Nodes[i].Type == ElementNode && doc.Nodes[i].Name == tag {
				doc.RemoveTextNodes(int32(i))
			}
		}
	}
	return doc
}

// Parse builds the masterminds stage of Load, for checking the tree building on its own.
func Parse(src []byte) *Document {
	mm := newMMBuilder()
	tokenize(src, mm)
	return mm.doc
}

// preprocess is Dompdf::loadHtml's encoding detection, conversion and meta charset handling.
func preprocess(src []byte, encoding string) []byte {
	// Detect Unicode via BOM, taking precedence over the given encoding. The mark is removed,
	// as it is treated as document text by DOMDocument.
	switch {
	case bytes.HasPrefix(src, []byte{0xFE, 0xFF}):
		src = src[2:]
		encoding = "UTF-16BE"
	case bytes.HasPrefix(src, []byte{0xFF, 0xFE}):
		src = src[2:]
		encoding = "UTF-16LE"
	case bytes.HasPrefix(src, []byte{0xEF, 0xBB, 0xBF}):
		src = src[3:]
		encoding = "UTF-8"
	}

	// Convert document using the given encoding.
	encodingGiven := encoding != ""
	if encodingGiven && upperName(encoding) != "UTF-8" && upperName(encoding) != "UTF8" {
		if converted, ok := convertToUTF8(src, encoding); ok {
			src = converted
		}
	}

	// Parse document encoding from the `<meta>` tag and replace it with UTF-8; add a
	// corresponding `<meta>` tag if missing.
	documentEncoding, offset := "", -1
	if cs, off, ok := findMetaCharset(src); ok {
		documentEncoding, offset = cs, off
	}

	switch {
	case offset >= 0:
		if upperName(documentEncoding) != "UTF-8" && upperName(documentEncoding) != "UTF8" {
			var out []byte
			out = append(out, src[:offset]...)
			out = append(out, "UTF-8"...)
			out = append(out, src[offset+len(documentEncoding):]...)
			src = out
		}
	default:
		if headPos := indexFold(src, "<head>"); headPos >= 0 {
			var out []byte
			out = append(out, src[:headPos+6]...)
			out = append(out, `<meta charset="UTF-8">`...)
			out = append(out, src[headPos+6:]...)
			src = out
		} else {
			src = append([]byte(`<meta charset="UTF-8">`), src...)
		}
	}

	// If no encoding was passed, use the document encoding, falling back to auto-detection.
	fallbackEncoding := documentEncoding
	if fallbackEncoding == "" {
		fallbackEncoding = "auto"
	}
	if !encodingGiven && upperName(fallbackEncoding) != "UTF-8" && upperName(fallbackEncoding) != "UTF8" {
		if converted, ok := convertToUTF8(src, fallbackEncoding); ok {
			src = converted
		}
	}

	return src
}

// indexFold is stripos(): a case-insensitive substring search.
func indexFold(s []byte, needle string) int {
	return bytes.Index(bytes.ToLower(s), []byte(lowerASCII(needle)))
}
