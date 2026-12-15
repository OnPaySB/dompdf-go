package html

import (
	"strings"

	xhtml "golang.org/x/net/html"
)

// decodeEntities is masterminds' Tokenizer::decodeCharacterReference over the raw text of a
// text node or attribute value: only complete `&name;`, `&#nnn;` and `&#xhhh;` references are
// decoded (the semicolon is required and the whole name must be an entity name); anything else
// keeps its ampersand.
func decodeEntities(s string, inAttribute bool) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '&' {
			b.WriteByte(s[i])
			i++
			continue
		}
		if out, next, ok := decodeReference(s[i:], inAttribute); ok {
			b.WriteString(out)
			i += next
			continue
		}
		b.WriteByte('&')
		i++
	}
	return b.String()
}

// decodeReference parses one character reference at the start of s, which begins with '&'.
func decodeReference(s string, inAttribute bool) (string, int, bool) {
	i := 1
	if i >= len(s) {
		return "", 0, false
	}
	switch s[i] {
	case '\t', '\n', '\f', ' ', '&', '<':
		return "", 0, false
	case '#':
		i++
		if i >= len(s) {
			return "", 0, false
		}
		hex := false
		if s[i] == 'x' || s[i] == 'X' {
			hex = true
			i++
		}
		j := i
		if hex {
			for j < len(s) && isHexDigit(s[j]) {
				j++
			}
		} else {
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
		}
		if j == i || j >= len(s) || s[j] != ';' {
			return "", 0, false
		}
		code, overflow := parseCode(s[i:j], hex)
		if overflow {
			// PHP: a number too big for an int becomes a float, which maps to U+FFFD
			code = 0x110000
		}
		return decodeNumeric(code), j + 1, true
	default:
		if s[i] == '=' && inAttribute {
			return "", 0, false
		}
		j := i
		for j < len(s) && isAlphaNum(s[j]) {
			j++
		}
		name := s[i:j]
		if name == "" || j >= len(s) || s[j] != ';' {
			return "", 0, false
		}
		if out, ok := lookupEntity(name); ok {
			return out, j + 1, true
		}
		return "", 0, false
	}
}

// lookupEntity is CharacterReference::lookupName: the name must be exactly one of masterminds'
// named character references, which are the ones golang.org/x/net/html knows.
func lookupEntity(name string) (string, bool) {
	if !entityNames[name] {
		return "", false
	}
	return xhtml.UnescapeString("&" + name + ";"), true
}

// decodeNumeric is CharacterReference::lookupDecimal: invalid code points become U+FFFD and
// the C1 replacements of the numeric character reference end state apply.
func decodeNumeric(code int) string {
	if code == 0 || code > 0x10FFFF || (code >= 0xD800 && code <= 0xDFFF) {
		return "\uFFFD"
	}
	if r, ok := c1Replacements[code]; ok {
		return string(r)
	}
	return string(rune(code))
}

// c1Replacements is CharacterReference::$c1_replacements.
var c1Replacements = map[int]rune{
	0x80: 0x20AC, 0x82: 0x201A, 0x83: 0x0192, 0x84: 0x201E, 0x85: 0x2026,
	0x86: 0x2020, 0x87: 0x2021, 0x88: 0x02C6, 0x89: 0x2030, 0x8A: 0x0160,
	0x8B: 0x2039, 0x8C: 0x0152, 0x8E: 0x017D, 0x91: 0x2018, 0x92: 0x2019,
	0x93: 0x201C, 0x94: 0x201D, 0x95: 0x2022, 0x96: 0x2013, 0x97: 0x2014,
	0x98: 0x02DC, 0x99: 0x2122, 0x9A: 0x0161, 0x9B: 0x203A, 0x9C: 0x0153,
	0x9E: 0x017E, 0x9F: 0x0178,
}

func parseCode(s string, hex bool) (int, bool) {
	base := 10
	if hex {
		base = 16
	}
	code := 0
	for i := 0; i < len(s); i++ {
		var d int
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case hex && c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case hex && c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		}
		if code > 0x1100000/base {
			// PHP: a number too big for an int becomes a float, which maps to U+FFFD
			return 0, true
		}
		code = code*base + d
	}
	return code, false
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isAlphaNum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isAlpha(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
