package html

import (
	"bytes"
	"regexp"
)

// findMetaCharset ports the three meta charset patterns of Dompdf::loadHtml: they find the
// document encoding and the byte offset of its value in the source. The patterns are tried in
// order; the first one with a match wins, at the leftmost `<meta` position.
//
// The patterns (PCRE /isx) are, with the quote pairs as backreferences:
//
//	1: <meta \s[^>]* http-equiv\s*=\s*(['"]?)\s*Content-Type\s*\g1\s* content\s*=\s*(['"]?)\s*[\w/]+\s*;\s*charset\s*=\s*(?<charset>[a-z0-9\-]+)\s*\g2 [^>]*>
//	2: <meta \s[^>]* content\s*=\s*(['"]?)\s*[\w/]+\s*;\s*charset\s*=\s*(?<charset>[a-z0-9\-]+)\s*\g1\s* http-equiv\s*=\s*(['"]?)\s*Content-Type\s*\g3 [^>]*>
//	3: <meta \s[^>]* charset\s*=\s*(['"]?)\s*(?<charset>[a-z0-9\-]+)\s*\g1 [^>]*>
//
// Go's regexp has no backreferences, so the closing quotes are captured and compared with their
// opening quotes afterwards.
func findMetaCharset(src []byte) (charset string, offset int, ok bool) {
	for _, p := range metaPatterns {
		if cs, off, ok := p.match(src); ok {
			return cs, off, true
		}
	}
	return "", 0, false
}

type metaPattern struct {
	re *regexp.Regexp
	// csGroup is the index of the charset value capture; pairs lists capture indexes of
	// opening and closing quotes that must be equal.
	csGroup int
	pairs   [][2]int
}

var metaPatterns = []metaPattern{
	// http-equiv before content
	{regexp.MustCompile(`(?i)<meta\s[^>]*http-equiv\s*=\s*(["']?)\s*Content-Type\s*(["']?)\s*content\s*=\s*(["']?)\s*[\w/]+\s*;\s*charset\s*=\s*([a-z0-9-]+)\s*(["']?)[^>]*>`),
		4, [][2]int{{1, 2}, {3, 5}}},
	// content before http-equiv
	{regexp.MustCompile(`(?i)<meta\s[^>]*content\s*=\s*(["']?)\s*[\w/]+\s*;\s*charset\s*=\s*([a-z0-9-]+)\s*(["']?)\s*http-equiv\s*=\s*(["']?)\s*Content-Type\s*(["']?)\s*[^>]*>`),
		2, [][2]int{{1, 3}, {4, 5}}},
	// plain charset attribute
	{regexp.MustCompile(`(?i)<meta\s[^>]*charset\s*=\s*(["']?)\s*([a-z0-9-]+)\s*(["']?)[^>]*>`),
		2, [][2]int{{1, 3}}},
}

func (p metaPattern) match(src []byte) (string, int, bool) {
	for pos := 0; pos+5 <= len(src); {
		i := bytes.Index(bytes.ToLower(src[pos:]), []byte("<meta"))
		if i < 0 {
			return "", 0, false
		}
		start := pos + i
		m := p.re.FindSubmatchIndex(src[start:])
		if m != nil && m[0] == 0 {
			ok := true
			for _, pair := range p.pairs {
				lo1, hi1 := m[2*pair[0]], m[2*pair[0]+1]
				lo2, hi2 := m[2*pair[1]], m[2*pair[1]+1]
				if !bytes.Equal(src[start+lo1:start+hi1], src[start+lo2:start+hi2]) {
					ok = false
					break
				}
			}
			if ok {
				lo, hi := m[2*p.csGroup], m[2*p.csGroup+1]
				return string(src[start+lo : start+hi]), start + lo, true
			}
		}
		pos = start + 5
	}
	return "", 0, false
}
