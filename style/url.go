package style

import (
	"path/filepath"
	"strings"
)

// ParseString is Stylesheet::parse_string: strips string quotes and escapes.
func ParseString(s string) string {
	// Strip string quotes and escapes
	s = pregReplaceOnceSet(s, []string{`^["']`, `["']$`}, "")
	s = pregReplaceBackslashNonHex(s)

	// Convert escaped hex characters (e.g. \A => newline)
	return pregReplaceHexEscapes(s)
}

// pregReplaceOnceSet applies the two anchored quote-stripping patterns.
func pregReplaceOnceSet(s string, patterns []string, repl string) string {
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		s = s[1:]
	}
	if s != "" && (s[len(s)-1] == '"' || s[len(s)-1] == '\'') {
		s = s[:len(s)-1]
	}
	return s
}

// pregReplaceBackslashNonHex is preg_replace("/\\\\([^0-9a-fA-F])/", "\\1", $s).
func pregReplaceBackslashNonHex(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			c := s[i+1]
			if !isHexDigit(c) {
				b.WriteByte(c)
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// pregReplaceHexEscapes is the preg_replace_callback("/\\\\([0-9a-fA-F]{1,6})\s?/")
// with Helpers::unichr(hexdec(...)).
func pregReplaceHexEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		j := i + 1
		for j < len(s) && j < i+7 && isHexDigit(s[j]) {
			j++
		}
		if j == i+1 {
			b.WriteByte(s[i])
			continue
		}
		code := hexDec(s[i+1 : j])
		// optional single following whitespace
		next := j
		if next < len(s) && isPHPSpace(s[next]) {
			next++
		}
		b.WriteString(unichr(code))
		i = next - 1
	}
	return b.String()
}

// unichr is Helpers::unichr: the UTF-8 encoding of a code point, or "" when the
// code point is not representable (mb_chr returns false).
func unichr(c int) string {
	if c < 0 || c > 0x10FFFF || (c >= 0xD800 && c <= 0xDFFF) {
		return ""
	}
	return string(rune(c))
}

// BuildURL is Helpers::build_url: resolves url against the protocol, host and
// base path of a stylesheet, checking the chroot directories for local files.
func BuildURL(protocol, host, basePath, url string, chrootDirs []string) string {
	protocol = strings.ToLower(protocol)
	if protocol == "" || protocol == "data://" {
		protocol = "file://"
	}
	if url == "" {
		return ""
	}

	urlLC := strings.ToLower(url)

	// Is the url already fully qualified, a Data URI, or a reference to a named anchor?
	if (strings.Contains(urlLC, "://") && !hasPrefix7(urlLC, "file://") && !hasPrefix7(urlLC, "phar://")) ||
		strings.HasPrefix(urlLC, "#") ||
		strings.HasPrefix(urlLC, "data:") ||
		strings.HasPrefix(urlLC, "mailto:") ||
		strings.HasPrefix(urlLC, "tel:") {
		return url
	}

	res := ""
	if strings.HasPrefix(urlLC, "file://") {
		url = url[7:]
		protocol = "file://"
	} else if strings.HasPrefix(urlLC, "phar://") {
		i := strings.Index(urlLC, ".phar")
		res = url[i+5:]
		url = url[7 : i-2]
		protocol = "phar://"
	}

	isLocalPath := protocol == "file://" || protocol == "phar://"

	if isLocalPath {
		ret := ""
		// On Windows local file, an abs path can begin also with a '\' or a
		// drive letter and colon
		if !strings.HasPrefix(url, "/") &&
			!(len(url) > 1 && (url[0] == '\\' || url[1] == ':')) {
			// For rel path and local access we ignore the host, and run the
			// path through realpath()
			if rp, ok := phpRealpath(basePath); ok {
				ret += rp + "/"
			} else {
				ret += "/"
			}
		}
		ret += url
		ret = stripQuery(ret)

		if filepath1, ok := phpRealpath(ret); ok {
			return protocol + filepath1 + res
		}

		if strings.HasPrefix(url, "/") && len(chrootDirs) > 0 {
			for _, dir := range chrootDirs {
				rp, _ := phpRealpath(dir)
				ret = rp + url
				ret = stripQuery(ret)
				if fp, ok := phpRealpath(ret); ok {
					return protocol + fp + res
				}
			}
		}

		return ""
	}

	ret := protocol
	// Protocol relative urls (e.g. "//example.org/style.css")
	if strings.HasPrefix(url, "//") {
		ret += url[2:]
	} else if url[0] == '/' || url[0] == '\\' {
		// Absolute path
		ret += host + url
	} else {
		// Relative path
		ret += host + basePath + url
	}

	// URL should now be complete, final cleanup
	parsed := phpParseURL(ret)

	scheme := ""
	if parsed.hasScheme {
		scheme = parsed.scheme + "://"
	}
	h := parsed.host
	port := ""
	if parsed.hasPort {
		port = ":" + parsed.port
	}
	user := ""
	if parsed.hasUser {
		user = parsed.user
	}
	pass := ""
	if parsed.hasPass {
		pass = ":" + parsed.pass
	}
	if user != "" || pass != "" {
		pass += "@"
	} else {
		pass = ""
	}
	path := parsed.path
	query := ""
	if parsed.hasQuery {
		query = "?" + parsed.query
	}
	fragment := ""
	if parsed.hasFragment {
		fragment = "#" + parsed.fragment
	}

	// replace '//' or '/./' or '/foo/../' with '/'
	for {
		n := 0
		path, n = normalizePathDots(path)
		if n == 0 {
			break
		}
	}

	return scheme + user + pass + h + port + path + query + fragment
}

func hasPrefix7(s, prefix string) bool {
	return strings.HasPrefix(s, prefix)
}

func stripQuery(s string) string {
	if i := strings.IndexByte(s, '?'); i >= 0 {
		return s[:i]
	}
	return s
}

// normalizePathDots applies one round of Helpers::build_url's cleanup patterns
// '#(/\.?/)#' and '#/(?!\.\.)[^/]+/\.\./#' and returns the number of
// replacements.
func normalizePathDots(path string) (string, int) {
	n := 0
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			// pattern 1: /./ or //
			if i+1 < len(path) && path[i+1] == '/' {
				b.WriteByte('/')
				n++
				i++
				continue
			}
			if i+2 < len(path) && path[i+1] == '.' && path[i+2] == '/' {
				b.WriteByte('/')
				n++
				i += 2
				continue
			}
			// pattern 2: /<seg>/../ where seg does not start with ".."
			j := i + 1
			for j < len(path) && path[j] != '/' {
				j++
			}
			seg := path[i+1 : j]
			segDots := len(seg) >= 2 && seg[0] == '.' && seg[1] == '.'
			if !segDots && seg != "" && j+3 < len(path) && path[j:j+4] == "/../" {
				b.WriteByte('/')
				n++
				i = j + 3
				continue
			}
		}
		b.WriteByte(path[i])
	}
	return b.String(), n
}

// phpRealpath is PHP's realpath(): the canonical path with OS separators, or
// false when the path does not exist.
func phpRealpath(p string) (string, bool) {
	if p == "" {
		return "", false
	}
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", false
	}
	return filepath.Clean(r), true
}

// urlParts is the part of PHP's parse_url output that build_url reads.
type urlParts struct {
	scheme           string
	user, pass       string
	host, port, path string
	query, fragment  string
	hasScheme        bool
	hasUser, hasPass bool
	hasPort          bool
	hasQuery         bool
	hasFragment      bool
}

// phpParseURL parses a URL like PHP's parse_url for the parts build_url and
// explode_url use. As there, a scheme is only recognized when its second
// character continues it, so a Windows drive letter ("C:/x") is part of the
// path.
func phpParseURL(rawurl string) urlParts {
	var u urlParts
	s := rawurl

	// fragment, then query
	if i := strings.IndexByte(s, '#'); i >= 0 {
		u.fragment = s[i+1:]
		u.hasFragment = true
		s = s[:i]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		u.query = s[i+1:]
		u.hasQuery = true
		s = s[:i]
	}

	// scheme
	if i := strings.IndexByte(s, ':'); i > 1 {
		scheme := s[:i]
		valid := isAlphaChar(scheme[0]) && schemeContinues(scheme[1])
		for j := 1; j < len(scheme) && valid; j++ {
			c := scheme[j]
			valid = isAlphaChar(c) || c == '+' || c == '-' || c == '.'
		}
		if valid {
			u.scheme = scheme
			u.hasScheme = true
			s = s[i+1:]
		}
	}

	// authority
	if strings.HasPrefix(s, "//") {
		s = s[2:]
		end := strings.IndexAny(s, "/\\")
		if end < 0 {
			end = len(s)
		}
		authority := s[:end]
		s = s[end:]

		if i := strings.LastIndexByte(authority, '@'); i >= 0 {
			userinfo := authority[:i]
			authority = authority[i+1:]
			u.hasUser = true
			if j := strings.IndexByte(userinfo, ':'); j >= 0 {
				u.user, u.pass, u.hasPass = userinfo[:j], userinfo[j+1:], true
			} else {
				u.user = userinfo
			}
		}
		if i := strings.LastIndexByte(authority, ':'); i >= 0 && !strings.Contains(authority[i:], "]") {
			u.host, u.port, u.hasPort = authority[:i], authority[i+1:], true
		} else {
			u.host = authority
		}
	}

	u.path = s
	return u
}

func isAlphaChar(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// schemeContinues is PHP's parse_url look-ahead: the character after the first
// must start a scheme body.
func schemeContinues(c byte) bool {
	return isAlphaChar(c) || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'
}
