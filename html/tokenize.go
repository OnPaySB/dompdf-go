package html

import (
	"bytes"
	"strings"

	xhtml "golang.org/x/net/html"
)

// tokenize drives masterminds' tree builder from the HTML tokenizer. golang.org/x/net/html's
// tokenizer tokenizes like masterminds' spec-based one; the differences are fixed up here:
// attribute parsing and character references follow masterminds' rules (parseAttrs), xmp
// content is RCDATA in masterminds but raw text in x/net, and noscript content is markup in
// masterminds but raw text in x/net (which assumes scripting).
func tokenize(src []byte, b *mmBuilder) {
	z := xhtml.NewTokenizer(bytes.NewReader(src))
	// textRaw is set when the next text token is raw text (script, style, ...), which
	// masterminds does not decode character references in.
	nextRawText := false
	for {
		tt := z.Next()
		raw := string(z.Raw())
		switch tt {
		case xhtml.ErrorToken:
			return
		case xhtml.TextToken:
			data := raw
			if !nextRawText {
				data = decodeEntities(raw, false)
			}
			nextRawText = false
			b.text(data)
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, attrs := parseTag(raw)
			mask := b.startTag(name, attrs, tt == xhtml.SelfClosingTagToken)
			nextRawText = mask&(textRaw|textPlaintext) != 0
			switch name {
			case "noscript":
				z.NextIsNotRawText()
			}
		case xhtml.EndTagToken:
			nextRawText = false
			name, _ := parseTag(raw)
			b.endTag(name)
		case xhtml.CommentToken:
			nextRawText = false
			if strings.HasPrefix(raw, "<?") {
				// <?target data?>: masterminds' tokenizer emits a processing instruction
				if target, data, ok := parsePI(raw); ok {
					b.processingInstruction(target, data)
					continue
				}
			}
			if strings.HasPrefix(raw, "<![CDATA[") && strings.HasSuffix(raw, "]]>") {
				b.cdata(raw[len("<![CDATA[") : len(raw)-3])
				continue
			}
			b.comment(bogusCommentData(raw))
		case xhtml.DoctypeToken:
			nextRawText = false
			t := z.Token()
			b.doctype(t.Data)
		}
	}
}

// parseTag parses a raw start or end tag with masterminds' name and attribute rules.
func parseTag(raw string) (string, []Attr) {
	s := &attrScanner{b: []byte(raw)}
	s.pos = 1
	if len(raw) > 1 && raw[1] == '/' {
		s.pos = 2
	}
	name := asciiLower(s.charsWhile(":_-0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"))
	return name, parseAttrsFrom(s)
}

// parsePI parses `<?target data?>` as masterminds' Tokenizer::processingInstruction: the target
// is ASCII letters and must be followed by whitespace; the data runs to the closing `?>`.
func parsePI(raw string) (string, string, bool) {
	if !strings.HasSuffix(raw, "?>") || len(raw) < 5 {
		return "", "", false
	}
	body := raw[2 : len(raw)-2]
	j := 0
	for j < len(body) && isAlpha(body[j]) {
		j++
	}
	if j == 0 {
		return "", "", false
	}
	k := j
	for k < len(body) && strings.ContainsRune(" \t\n\r\f", rune(body[k])) {
		k++
	}
	if k == j {
		return "", "", false
	}
	return body[:j], body[k:], true
}

// bogusCommentData is the comment content of masterminds' comment and bogusComment events:
// comments keep their inner text, other `<!...>` forms keep their full text.
func bogusCommentData(raw string) string {
	if strings.HasPrefix(raw, "<!--") && strings.HasSuffix(raw, "-->") {
		return raw[4 : len(raw)-3]
	}
	return raw
}
