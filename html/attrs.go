package html

import "strings"

// parseAttrs parses a start tag's attributes the way masterminds' Tokenizer::attribute,
// attributeValue, quotedAttributeValue and unquotedAttributeValue do: invalid names are
// dropped, the first duplicate wins, valueless attributes are empty, and values decode only
// complete character references. tag is the raw start tag including its brackets.
func parseAttrs(tag []byte) []Attr {
	s := &attrScanner{b: tag}
	s.pos = 1
	s.charsWhile(":_-0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz") // the tag name
	return parseAttrsFrom(s)
}

// parseAttrsFrom parses the attribute list of a tag, starting after the tag name.
func parseAttrsFrom(s *attrScanner) []Attr {
	var attrs []Attr
	seen := map[string]bool{}
	for {
		s.whitespace()
		if s.pos >= len(s.b) {
			break
		}
		switch s.b[s.pos] {
		case '/':
			// isTagEnd: a "/" not followed by ">" is skipped
			s.pos++
			s.whitespace()
			if s.pos >= len(s.b) || s.b[s.pos] == '>' {
				return attrs
			}
			continue
		case '>':
			return attrs
		}
		name := s.attrName()
		s.whitespace()
		value := s.attributeValue()
		if validAttrName(name) && !seen[name] {
			seen[name] = true
			attrs = append(attrs, Attr{Name: name, Value: value})
		}
	}
	return attrs
}

// validAttrName is the name filtering of masterminds' Tokenizer::attribute, which drops names
// DOMElement::setAttribute would reject.
func validAttrName(name string) bool {
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 0x01 && c <= 0x2C || c == '/' ||
			c >= 0x3B && c <= 0x40 || c >= 0x5B && c <= 0x5E ||
			c == '`' || c >= 0x7B && c <= 0x7F {
			return false
		}
	}
	if name == "" {
		return false
	}
	c := name[0]
	return !(c >= '0' && c <= '9' || c == '.' || c == '-')
}

type attrScanner struct {
	b   []byte
	pos int
}

// whitespace is Scanner::whitespace.
func (s *attrScanner) whitespace() {
	for s.pos < len(s.b) {
		switch s.b[s.pos] {
		case ' ', '\t', '\n', '\r', '\f':
			s.pos++
		default:
			return
		}
	}
}

// charsWhile consumes the characters of the set and returns them.
func (s *attrScanner) charsWhile(set string) string {
	start := s.pos
	for s.pos < len(s.b) && strings.ContainsRune(set, rune(s.b[s.pos])) {
		s.pos++
	}
	return string(s.b[start:s.pos])
}

// charsUntil consumes the characters not in the set and returns them.
func (s *attrScanner) charsUntil(set string) string {
	start := s.pos
	for s.pos < len(s.b) && !strings.ContainsRune(set, rune(s.b[s.pos])) {
		s.pos++
	}
	return string(s.b[start:s.pos])
}

// attrName is the name part of masterminds' Tokenizer::attribute (ASCII-lowercased).
func (s *attrScanner) attrName() string {
	name := asciiLower(s.charsUntil("/>=\n\f\t "))
	if name == "" && s.pos < len(s.b) {
		name = string(s.b[s.pos])
		s.pos++
	}
	return name
}

func asciiLower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

// attributeValue is masterminds' Tokenizer::attributeValue.
func (s *attrScanner) attributeValue() string {
	if s.pos >= len(s.b) || s.b[s.pos] != '=' {
		return ""
	}
	s.pos++
	s.whitespace()
	if s.pos >= len(s.b) {
		return ""
	}
	switch s.b[s.pos] {
	case '\n', '\f', ' ', '\t':
		return ""
	case '"', '\'':
		quote := s.b[s.pos]
		s.pos++
		return s.quotedAttributeValue(quote)
	case '>':
		return ""
	default:
		return s.unquotedAttributeValue()
	}
}

// quotedAttributeValue is masterminds' Tokenizer::quotedAttributeValue.
func (s *attrScanner) quotedAttributeValue(quote byte) string {
	var val strings.Builder
	for {
		val.WriteString(s.charsUntil(string([]byte{quote, '&'})))
		if s.pos < len(s.b) && s.b[s.pos] == '&' {
			s.decodeRef(&val, true)
			continue
		}
		break
	}
	if s.pos < len(s.b) {
		s.pos++ // the closing quote
	}
	return val.String()
}

// unquotedAttributeValue is masterminds' Tokenizer::unquotedAttributeValue.
func (s *attrScanner) unquotedAttributeValue() string {
	var val strings.Builder
	for s.pos < len(s.b) {
		switch s.b[s.pos] {
		case '\n', '\f', ' ', '\t', '>':
			return val.String()
		case '&':
			s.decodeRef(&val, true)
		case '\'', '"', '<', '=', '`':
			val.WriteByte(s.b[s.pos])
			s.pos++
		default:
			val.WriteString(s.charsUntil("\t\n\f >&\"'<=`"))
		}
	}
	return val.String()
}

// decodeRef appends one decoded character reference, or a literal ampersand when it is not a
// complete reference.
func (s *attrScanner) decodeRef(val *strings.Builder, inAttribute bool) {
	if out, next, ok := decodeReference(string(s.b[s.pos:]), inAttribute); ok {
		val.WriteString(out)
		s.pos += next
		return
	}
	val.WriteByte('&')
	s.pos++
}
