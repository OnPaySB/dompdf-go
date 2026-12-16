// This file ports Helpers::parse_data_uri and the rawurldecode/base64_decode
// semantics it uses.

package image

import "strings"

// ParseDataURI is Helpers::parse_data_uri: it parses a data URI into its
// charset, mime type and decoded data. The port keeps the quirks of the PHP
// regex: the charset capture holds only the last character of the charset
// name, the mime type must be present, and a URI that does not match and
// contains no whitespace yields empty data instead of false.
func ParseDataURI(dataURI string) (charset, mime string, data []byte, ok bool) {
	match, matched := matchDataURI(dataURI)
	if !matched {
		// The fallback path of parse_data_uri: strip whitespace from the part
		// before the first comma and try again; without whitespace in the URI
		// a second failure is not detected and the empty match is used
		parts := strings.Split(dataURI, ",")
		header := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v' {
				return -1
			}
			return r
		}, parts[0])
		parts[0] = header
		rejoined := strings.Join(parts, ",")
		if strings.ContainsAny(dataURI, " \t\n\r\f\v") {
			m2, ok2 := matchDataURI(rejoined)
			if !ok2 {
				return "", "", nil, false
			}
			match = m2
		} else {
			match = dataURIMatch{}
		}
	}

	raw := rawurldecode(match.data)
	charset = match.charset
	if charset == "" {
		charset = "US-ASCII"
	}
	mime = match.mime
	if mime == "" {
		mime = "text/plain"
	}
	if match.base64 {
		data = base64Decode(raw)
	} else {
		data = []byte(raw)
	}
	return charset, mime, data, true
}

type dataURIMatch struct {
	charset string
	mime    string
	base64  bool
	data    string
}

// matchDataURI is the parse_data_uri expression
// /^data:(?P<mime>[a-z0-9\/+-.]+)(;charset=(?P<charset>[a-z0-9-])+)?(?P<base64>;base64)?\,(?P<data>.*)?/is
func matchDataURI(s string) (dataURIMatch, bool) {
	var m dataURIMatch
	i := 0
	if len(s) < 5 || !strings.EqualFold(s[:5], "data:") {
		return m, false
	}
	i = 5
	mimeStart := i
	for i < len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '/', c == '+', c == ',', c == '-', c == '.':
			i++
		default:
			goto mimeDone
		}
	}
mimeDone:
	if i == mimeStart {
		return m, false
	}
	m.mime = strings.ToLower(s[mimeStart:i])
	if strings.HasPrefix(strings.ToLower(s[i:]), ";charset=") {
		i += len(";charset=")
		start := i
		for i < len(s) {
			c := s[i]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
				i++
				continue
			}
			break
		}
		if i == start {
			return m, false
		}
		// The repeated capture group keeps the last character only
		m.charset = strings.ToLower(s[i-1 : i])
	}
	if strings.HasPrefix(strings.ToLower(s[i:]), ";base64") {
		i += len(";base64")
		m.base64 = true
	}
	if i >= len(s) || s[i] != ',' {
		return m, false
	}
	m.data = s[i+1:]
	return m, true
}

// rawurldecode is PHP's rawurldecode: percent decoding without plus handling.
func rawurldecode(s string) string {
	if !strings.ContainsRune(s, '%') {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if b, ok := hexVal(s[i+1], s[i+2]); ok {
				out = append(out, b)
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

func hexVal(a, b byte) (byte, bool) {
	hi, ok1 := hexDigit(a)
	lo, ok2 := hexDigit(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return hi<<4 | lo, true
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// base64Decode is PHP's base64_decode in non-strict mode: characters outside
// the alphabet are skipped, missing padding is tolerated.
func base64Decode(s string) []byte {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var vals []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '=' {
			break
		}
		idx := strings.IndexByte(alphabet, c)
		if idx < 0 {
			continue
		}
		vals = append(vals, byte(idx))
	}
	out := make([]byte, 0, len(vals)*3/4)
	for i := 0; i+3 < len(vals); i += 4 {
		out = append(out, vals[i]<<2|vals[i+1]>>4, vals[i+1]<<4|vals[i+2]>>2, vals[i+2]<<6|vals[i+3])
	}
	switch len(vals) % 4 {
	case 2:
		out = append(out, vals[len(vals)-2]<<2|vals[len(vals)-1]>>4)
	case 3:
		out = append(out, vals[len(vals)-3]<<2|vals[len(vals)-2]>>4, vals[len(vals)-2]<<4|vals[len(vals)-1]>>2)
	}
	return out
}
