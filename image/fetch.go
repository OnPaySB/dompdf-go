// This file ports Helpers::getFileContent and Helpers::encodeURI's use for
// fetching image bytes: local files, data URIs and remote URLs.

package image

import (
	"io"
	"net/http"
	"os"
	"strings"
)

// ReadURL is Helpers::getFileContent for images: the content of a file path,
// file:// URL, data URI or remote URL, or nil when it can't be read.
func ReadURL(uri string) []byte {
	protocol := urlProtocol(uri)
	switch strings.ToLower(protocol) {
	case "", "file://", "phar://":
		path := uri
		if i := strings.Index(path, "://"); i >= 0 {
			path = path[i+3:]
		}
		if len(path) >= 3 && path[0] == '/' && isAlpha(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		return data
	case "data://":
		_, _, data, ok := ParseDataURI(uri)
		if !ok {
			return nil
		}
		return data
	}

	// The remote path: file_get_contents with allow_url_fopen on
	client := &http.Client{}
	resp, err := client.Get(encodeURI(uri))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}
	return data
}

// urlProtocol is the protocol part of Helpers::explode_url.
func urlProtocol(urlStr string) string {
	if i := strings.Index(urlStr, "://"); i >= 0 {
		return strings.ToLower(urlStr[:i+3])
	}
	return "file://"
}

func isAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// encodeURI is Helpers::encodeURI: rawurlencode with the reserved and
// unescaped characters of JavaScript's encodeURI restored.
func encodeURI(uri string) string {
	var b strings.Builder
	for i := 0; i < len(uri); i++ {
		c := uri[i]
		if isAlpha(c) || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '!' || c == '~' ||
			c == '*' || c == '\'' || c == '(' || c == ')' ||
			c == ';' || c == ',' || c == '/' || c == '?' || c == ':' ||
			c == '@' || c == '&' || c == '=' || c == '+' || c == '$' || c == '#' {
			b.WriteByte(c)
			continue
		}
		if c == '%' {
			// "%25([a-fA-F0-9]{2,2})" is rewritten to "%$1"
			if i+2 < len(uri) {
				if _, ok := hexVal(uri[i+1], uri[i+2]); ok {
					b.WriteString(uri[i : i+3])
					i += 2
					continue
				}
			}
			b.WriteString("%25")
			continue
		}
		const hexDigits = "0123456789ABCDEF"
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0xf])
	}
	return b.String()
}
