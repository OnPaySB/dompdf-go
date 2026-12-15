package font

import (
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/onpaysb/dompdf-go/font/fontlib"
)

// parseFontFile is Font::load($file) + ->parse() from php-font-lib, on the file's content.
func parseFontFile(data []byte) (*fontlib.File, error) {
	return fontlib.Parse(data)
}

// explodeURLProtocol returns the protocol part of Helpers::explode_url: "scheme://" for real
// schemes, "file://" for paths and file URLs.
func explodeURLProtocol(url string) string {
	protocol, _, _, _ := explodeURL(url)
	return protocol
}

// explodeURL is Helpers::explode_url: it splits a URL or path into its protocol, host and the
// directory and file parts (with query and fragment attached to the file). phar URLs keep their
// protocol but are not otherwise supported.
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
	if i := strings.Index(rest, "://"); i >= 0 {
		protocol = strings.ToLower(rest[:i+3])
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

// phpParseURL parses a URL like PHP's parse_url for the parts explode_url uses. As there, a
// scheme is only recognized when its second character continues it, so a Windows drive letter
// ("C:/x") is part of the path.
func phpParseURL(rawurl string) urlParts {
	var u urlParts
	s := rawurl

	// fragment, then query
	if i := strings.IndexByte(s, '#'); i >= 0 {
		u.fragment = s[i+1:]
		s = s[:i]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		u.query = s[i+1:]
		s = s[:i]
	}

	// scheme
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

// schemeContinues is PHP's parse_url look-ahead: the character after the first must be a letter,
// "+", "-" or "." for the colon to introduce a scheme.
func schemeContinues(c byte) bool {
	return isAlpha(c) || c == '+' || c == '-' || c == '.'
}

// indexFold is mb_stripos: a case-insensitive substring search.
func indexFold(s, needle string) int {
	return strings.Index(strings.ToLower(s), strings.ToLower(needle))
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

// getFileContent is Helpers::getFileContent for the cases FontMetrics::registerFont needs: local
// files, data URIs and remote URLs (as PHP's curl path does, without following redirects).
func getFileContent(uri, rootDir string) ([]byte, bool) {
	protocol := explodeURLProtocol(uri)
	switch strings.ToLower(protocol) {
	case "", "file://", "phar://":
		path := uri
		if i := strings.Index(path, "://"); i >= 0 {
			path = path[i+3:]
		}
		// PHP's file:// wrapper accepts "file:///D:/x"; keep the drive letter path
		if len(path) >= 3 && path[0] == '/' && isAlpha(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		data, err := os.ReadFile(path)
		return data, err == nil
	case "data://":
		return decodeDataURI(uri)
	}
	return getRemote(uri, rootDir)
}

// decodeDataURI decodes a data: URI (RFC 2397), as PHP's data stream wrapper.
func decodeDataURI(uri string) ([]byte, bool) {
	s := strings.TrimPrefix(uri, "data:")
	i := strings.IndexByte(s, ',')
	if i < 0 {
		return nil, false
	}
	meta, data := s[:i], s[i+1:]
	if strings.HasSuffix(strings.ToLower(meta), ";base64") {
		out, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(data, "\r", ""), "\n", ""))
		return out, err == nil
	}
	// percent-encoded data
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

// getRemote downloads a URL as PHP's curl path does: no redirects, and dompdf's user agent.
func getRemote(uri, rootDir string) ([]byte, bool) {
	req, err := http.NewRequest("GET", uri, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", "Dompdf "+dompdfVersion(rootDir)+" https://github.com/dompdf/dompdf")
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
	if err != nil {
		return nil, false
	}
	return data, true
}

// dompdfVersion reads the dompdf VERSION file, as Options::__construct does for the user agent.
func dompdfVersion(rootDir string) string {
	data, err := os.ReadFile(rootDir + "/VERSION")
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(data))
	if v == "$Format:<%h>$" {
		return ""
	}
	return v
}
