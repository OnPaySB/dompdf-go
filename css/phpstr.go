package css

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// PHP string semantics helpers used by the Stylesheet.php port: trim's character list,
// strtolower's ASCII-only mapping, the mb_* UTF-8 functions and mb_chr.

// phpTrim is PHP's trim() with its default character list " \t\n\r\0\x0B"
// (space, tab, LF, CR, NUL, VT; not form feed). charlist is a set of bytes.
func phpTrim(s string, charlist ...string) string {
	list := " \t\n\r\x00\x0B"
	if len(charlist) > 0 {
		list = charlist[0]
	}
	start := 0
	for start < len(s) && strings.IndexByte(list, s[start]) >= 0 {
		start++
	}
	end := len(s)
	for end > start && strings.IndexByte(list, s[end-1]) >= 0 {
		end--
	}
	return s[start:end]
}

// phpRTrim is PHP's rtrim() with its default character list.
func phpRTrim(s string, charlist ...string) string {
	list := " \t\n\r\x00\x0B"
	if len(charlist) > 0 {
		list = charlist[0]
	}
	end := len(s)
	for end > 0 && strings.IndexByte(list, s[end-1]) >= 0 {
		end--
	}
	return s[:end]
}

// phpLTrim is PHP's ltrim() with its default character list.
func phpLTrim(s string, charlist ...string) string {
	list := " \t\n\r\x00\x0B"
	if len(charlist) > 0 {
		list = charlist[0]
	}
	start := 0
	for start < len(s) && strings.IndexByte(list, s[start]) >= 0 {
		start++
	}
	return s[start:]
}

// strToLower is PHP's strtolower (PHP 8.2+): ASCII-only.
func strToLower(s string) string {
	if !hasUpperASCII(s) {
		return s
	}
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func hasUpperASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return true
		}
	}
	return false
}

// mbStrToLower is mb_strtolower($s, "UTF-8"): Unicode simple case mapping. Rare
// full-mapping differences (e.g. U+0130) are not replicated.
func mbStrToLower(s string) string {
	return strings.Map(unicode.ToLower, s)
}

// mbStrlen is mb_strlen($s, "UTF-8"): the number of characters.
func mbStrlen(s string) int {
	return utf8.RuneCountInString(s)
}

// mbSubstr is mb_substr($s, $start, $length, "UTF-8"): character offsets with
// PHP's clamping. A negative length counts back from the end, as in PHP.
func mbSubstr(s string, start, length int) string {
	runes := []rune(s)
	n := len(runes)
	if start < 0 {
		start += n
	}
	if start < 0 {
		start = 0
	}
	if start > n {
		return ""
	}
	if length < 0 {
		end := n + length
		if end < start {
			return ""
		}
		return string(runes[start:end])
	}
	if start+length > n {
		return string(runes[start:])
	}
	return string(runes[start : start+length])
}

// mbSubstrAll is mb_substr($s, $start, null, "UTF-8"): everything from start.
func mbSubstrAll(s string, start int) string {
	return mbSubstr(s, start, mbStrlen(s))
}

// mbStrposLen is mb_strpos as PHP's `mb_strpos(...) - $offset` sees it: the
// character offset, or 0 where mb_strpos returns false (PHP coerces false to 0).
func mbStrposLen(haystack, needle string, offset int) int {
	p := mbStrpos(haystack, needle, offset)
	if p < 0 {
		return 0
	}
	return p
}

// mbStrpos is mb_strpos($haystack, $needle, $offset, "UTF-8"): the character
// offset of the first occurrence at or after the character offset, or -1.
func mbStrpos(haystack, needle string, offset int) int {
	if offset < 0 {
		offset = 0
	}
	pre := mbSubstr(haystack, 0, offset)
	rest := haystack[len(pre):]
	i := strings.Index(rest, needle)
	if i < 0 {
		return -1
	}
	return offset + utf8.RuneCountInString(rest[:i])
}

// mbChr is mb_chr($c): the UTF-8 encoding of the code point, even for surrogates
// (as mb_chr does), or "" outside 0..0x10FFFF.
func mbChr(c int) string {
	if c < 0 || c > 0x10FFFF {
		return ""
	}
	return string(runeToUTF8(rune(c)))
}

// runeToUTF8 encodes a code point as UTF-8 byte-wise, keeping surrogate code
// points as their 3-byte sequences (PHP's mb_chr does the same).
func runeToUTF8(c rune) []byte {
	switch {
	case c <= 0x7F:
		return []byte{byte(c)}
	case c <= 0x7FF:
		return []byte{0xC0 | byte(c>>6), 0x80 | byte(c&0x3F)}
	case c <= 0xFFFF:
		return []byte{0xE0 | byte(c>>12), 0x80 | byte(c>>6&0x3F), 0x80 | byte(c&0x3F)}
	default:
		return []byte{0xF0 | byte(c>>18), 0x80 | byte(c>>12&0x3F), 0x80 | byte(c>>6&0x3F), 0x80 | byte(c&0x3F)}
	}
}

// strcasecmp is PHP's strcasecmp: ASCII case-insensitive comparison.
func strcasecmp(a, b string) bool {
	return strToLower(a) == strToLower(b)
}
