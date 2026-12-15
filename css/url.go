package css

// Ports of the URL helpers of Helpers.php that Stylesheet.php calls:
// explode_url, build_url (with PHP's parse_url semantics) and the file and data
// URI reads of load_css_file. The dompdf package has its own copies for the font
// registry (they cannot share: css must not depend on dompdf).

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// explodeURLProtocol returns the protocol part of Helpers::explode_url:
// "scheme://" for real schemes, "file://" for paths and file URLs.
func explodeURLProtocol(url string) string {
	protocol, _, _, _ := explodeURL(url)
	return protocol
}

// explodeURL is Helpers::explode_url: it splits a URL or path into its protocol,
// host and the directory and file parts (with query and fragment attached to the
// file). phar URLs keep their protocol but are not otherwise supported.
func explodeURL(url string) (protocol, host, path, file string) {
	arr := phpParseURL(url)

	if arr.hasScheme {
		arr.scheme = mbStrToLower(arr.scheme)
	}

	if arr.hasScheme && arr.scheme != "file" && arr.scheme != "phar" && len(arr.scheme) > 1 {
		protocol = arr.scheme + "://"

		if arr.hasUser {
			host += arr.user
			if arr.hasPass {
				host += ":" + arr.pass
			}
			host += "@"
		}
		if arr.host != "" {
			host += arr.host
		}
		if arr.port != "" {
			host += ":" + arr.port
		}

		if arr.path != "" {
			if strings.HasSuffix(arr.path, "/") {
				path = arr.path
			} else {
				path = strings.TrimRight(phpDirname(arr.path), `/\`) + "/"
				file = phpBasename(arr.path)
			}
		}
		if arr.query != "" {
			file += "?" + arr.query
		}
		if arr.fragment != "" {
			file += "#" + arr.fragment
		}
		return protocol, host, path, file
	}

	host = ""
	rest := url
	if i := indexFold(rest, "://"); i >= 0 {
		protocol = mbStrToLower(rest[:i+3])
		rest = rest[i+3:]
	} else {
		protocol = "file://"
	}

	file = phpBasename(rest)
	path = phpDirname(rest) + "/"
	return protocol, host, path, file
}

// urlParts is the part of PHP's parse_url output that explode_url reads.
type urlParts struct {
	scheme           string
	user, pass       string
	host, port, path string
	query, fragment  string
	hasScheme        bool
	hasUser, hasPass bool
}

// phpParseURL parses a URL like PHP's parse_url for the parts explode_url uses.
// As there, a scheme is only recognized when its second character continues it,
// so a Windows drive letter ("C:/x") is part of the path.
func phpParseURL(rawurl string) urlParts {
	var u urlParts
	s := rawurl

	if i := strings.IndexByte(s, '#'); i >= 0 {
		u.fragment = s[i+1:]
		s = s[:i]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		u.query = s[i+1:]
		s = s[:i]
	}

	if i := strings.IndexByte(s, ':'); i > 1 {
		scheme := s[:i]
		valid := isAlpha(scheme[0]) && schemeContinues(scheme[1])
		for j := 1; j < len(scheme) && valid; j++ {
			c := scheme[j]
			valid = isAlpha(c) || c == '+' || c == '-' || c == '.'
		}
		if valid {
			u.scheme = scheme
			u.hasScheme = true
			s = s[i+1:]
		}
	}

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
			u.host, u.port = authority[:i], authority[i+1:]
		} else {
			u.host = authority
		}
	}

	u.path = s
	return u
}

func isAlpha(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// schemeContinues is PHP's parse_url look-ahead: the character after the first
// must be a letter, "+", "-" or "." for the colon to introduce a scheme.
func schemeContinues(c byte) bool {
	return isAlpha(c) || c == '+' || c == '-' || c == '.'
}

// indexFold is mb_stripos: a case-insensitive substring search.
func indexFold(s, needle string) int {
	return strings.Index(strToLower(s), strToLower(needle))
}

// phpDirname is dirname() for both separators, as PHP on Windows.
func phpDirname(p string) string {
	p = strings.TrimRight(p, `/\`)
	i := strings.LastIndexAny(p, `/\`)
	if i < 0 {
		return "."
	}
	if i == 0 {
		return p[:1]
	}
	return p[:i]
}

// phpBasename is basename() for both separators, as PHP on Windows.
func phpBasename(p string) string {
	p = strings.TrimRight(p, `/\`)
	i := strings.LastIndexAny(p, `/\`)
	return p[i+1:]
}

// buildURL is Helpers::build_url: resolve url against the protocol, host and base
// path, with the chroot fallback for absolute local paths. It returns nil when a
// local file does not resolve (PHP returns null).
func buildURL(protocol, host, basePath, url string, chrootDirs []string) *string {
	protocol = mbStrToLower(protocol)
	if protocol == "" || protocol == "data://" {
		protocol = "file://"
	}
	if url == "" {
		return nil
	}

	urlLC := mbStrToLower(url)

	// Fully qualified URLs, data URIs and named anchors pass through
	if (strings.Contains(urlLC, "://") && !hasPrefixFold(urlLC, "file://") && !hasPrefixFold(urlLC, "phar://")) ||
		strings.HasPrefix(urlLC, "#") ||
		strings.HasPrefix(urlLC, "data:") ||
		strings.HasPrefix(urlLC, "mailto:") ||
		strings.HasPrefix(urlLC, "tel:") {
		out := url
		return &out
	}

	res := ""
	if strings.HasPrefix(urlLC, "file://") {
		url = url[7:]
		protocol = "file://"
	} else if strings.HasPrefix(urlLC, "phar://") {
		if i := strings.Index(urlLC, ".phar"); i >= 0 {
			res = url[i+5:]
			url = url[7 : i+5-2]
		} else {
			url = url[7:]
		}
		protocol = "phar://"
	}

	ret := ""
	isLocalPath := protocol == "file://" || protocol == "phar://"

	if isLocalPath {
		// Absolute paths (also with a Windows drive letter or a leading
		// backslash) are not based on base_path
		if url[0] != '/' && (len(url) > 1 && url[0] != '\\' && url[1] != ':') {
			base := phpRealpath(basePath)
			if base == "" {
				base = "" // PHP: realpath(false) concatenated as ""
			}
			ret += base + "/"
		}
		ret += url
		ret = stripQuery(ret)

		if filepathResolved := phpRealpath(ret); filepathResolved != "" {
			out := protocol + filepathResolved + res
			return &out
		}

		if url[0] == '/' && len(chrootDirs) > 0 {
			for _, dir := range chrootDirs {
				ret = phpRealpath(dir) + url
				ret = stripQuery(ret)
				if filepathResolved := phpRealpath(ret); filepathResolved != "" {
					out := protocol + filepathResolved + res
					return &out
				}
			}
		}
		return nil
	}

	// Remote URL
	ret = protocol
	if strings.HasPrefix(url, "//") {
		ret += url[2:]
	} else if url[0] == '/' || url[0] == '\\' {
		ret += host + url
	} else {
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
	if parsed.port != "" {
		port = ":" + parsed.port
	}
	user := parsed.user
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
	if parsed.query != "" {
		query = "?" + parsed.query
	}
	fragment := ""
	if parsed.fragment != "" {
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

	out := scheme + user + pass + h + port + path + query + fragment
	return &out
}

// normalizePathDots applies one round of Helpers::build_url's cleanup patterns
// ("(/\.?/)" and "/(?!\.\.)[^/]+/\.\./") and reports how many replacements ran.
func normalizePathDots(path string) (string, int) {
	count := 0
	var b strings.Builder
	i := 0
	for i < len(path) {
		if path[i] == '/' {
			// ( / \.? / )
			if i+1 < len(path) && path[i+1] == '/' {
				b.WriteByte('/')
				i += 2
				count++
				continue
			}
			if i+2 < len(path) && path[i+1] == '.' && path[i+2] == '/' {
				b.WriteByte('/')
				i += 3
				count++
				continue
			}
			// / (?!\.\.) [^/]+ / \.\./
			if j := strings.IndexByte(path[i+1:], '/'); j >= 0 {
				seg := path[i+1 : i+1+j]
				if !strings.HasPrefix(seg, "..") && seg != "" {
					if strings.HasPrefix(path[i+1+j:], "/../") {
						b.WriteByte('/')
						i += 1 + j + 4
						count++
						continue
					}
				}
			}
		}
		b.WriteByte(path[i])
		i++
	}
	return b.String(), count
}

// stripQuery is preg_replace('/\?(.*)$/', "") on a local path: drop the query at
// the first "?" whose tail lets `.` reach a `$` (the end, or before a final
// newline).
func stripQuery(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != '?' {
			continue
		}
		tail := s[i+1:]
		if !strings.Contains(tail, "\n") {
			return s[:i]
		}
		if strings.HasSuffix(tail, "\n") && !strings.Contains(tail[:len(tail)-1], "\n") {
			return s[:i] + "\n"
		}
	}
	return s
}

// phpRealpath is PHP's realpath: the absolute, symlink-resolved path, or "" when
// the file or directory does not exist.
func phpRealpath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ""
	}
	return resolved
}

// hasPrefixFold is a case-insensitive strings.HasPrefix on ASCII.
func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strToLower(s[:len(prefix)]) == strToLower(prefix)
}

// decodeDataURILoose is Helpers::parse_data_uri for the load_css_file "data:"
// branch: the decoded bytes of the URI.
func decodeDataURILoose(uri string) ([]byte, bool) {
	s := strings.TrimPrefix(uri, "data:")
	i := strings.IndexByte(s, ',')
	if i < 0 {
		return nil, false
	}
	meta, data := s[:i], s[i+1:]
	if strings.HasSuffix(strToLower(meta), ";base64") {
		out, err := phpBase64Decode(data)
		if err != nil {
			return nil, false
		}
		return out, true
	}
	var b strings.Builder
	for i := 0; i < len(data); i++ {
		if data[i] == '%' && i+2 < len(data) {
			hi, ok1 := hexVal(data[i+1])
			lo, ok2 := hexVal(data[i+2])
			if ok1 && ok2 {
				b.WriteByte(hi<<4 | lo)
				i += 2
				continue
			}
		}
		b.WriteByte(data[i])
	}
	return []byte(b.String()), true
}

func hexVal(c byte) (byte, bool) {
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

// getFileContentLoose is Helpers::getFileContent for the load_css_file cases:
// local files and data URIs; remote URLs are fetched without redirects.
func getFileContentLoose(uri string) ([]byte, bool) {
	protocol := explodeURLProtocol(uri)
	switch strToLower(protocol) {
	case "", "file://", "phar://":
		path := uri
		if i := strings.Index(path, "://"); i >= 0 {
			path = path[i+3:]
		}
		if len(path) >= 3 && path[0] == '/' && isAlpha(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		data, err := os.ReadFile(path)
		return data, err == nil
	case "data://":
		return decodeDataURILoose(uri)
	}
	req, err := http.NewRequest("GET", uri, nil)
	if err != nil {
		return nil, false
	}
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return data, err == nil
}

// ExplodeURL is Helpers::explode_url, exported for the document pipeline.
func ExplodeURL(url string) (protocol, host, path, file string) {
	return explodeURL(url)
}

// BuildURL is Helpers::build_url, exported for the document pipeline.
func BuildURL(protocol, host, basePath, url string, chrootDirs []string) *string {
	return buildURL(protocol, host, basePath, url, chrootDirs)
}
