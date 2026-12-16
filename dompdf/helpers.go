// Helpers.php of dompdf 3.1.6: the global helpers, as package dompdf functions.
//
// The split of Helpers.php across packages (checked before porting, so nothing
// is duplicated):
//
//   - explode_url and build_url: css/url.go and style/url.go
//   - getFileContent: font/url.go (with its data: URI and curl paths)
//   - uniord: pdf/canvas.go
//   - unichr: style/url.go
//   - mb_ucwords: frame/text.go
//   - dec2roman and dec2base26: frame/counters.go
//   - clamp and is_percent: layout/ and render/background.go
//   - lengthEqual and friends: layout/context.go
//   - parse_data_uri: css/url.go (decodeDataURILoose)
//
// The image helpers rle8_decode, rle4_decode, imagecreatefrombmp and
// dompdf_getimagesize are M14's image conversion work and are not ported here.
// pre_r and dompdf_debug only print debug output (print_r/echo on stdout) and
// are not ported either.
package dompdf

import (
	"regexp"
	"strings"
)

// The PHP error levels record_warnings records (and the mask it throws on).
const (
	EWarning          = 2
	ENotice           = 8
	EUserWarning      = 512
	EUserNotice       = 1024
	EDeprecated       = 8192
	EUserDeprecated   = 16384
	recordWarningMask = EWarning | ENotice | EUserNotice | EUserWarning | EDeprecated | EUserDeprecated
)

// RecordWarnings is Helpers::record_warnings: it stores warnings in the
// document's $_dompdf_warnings list for display later. As there, an errno that
// is not a warning or notice is an error; PHP throws Exception there and this
// port returns it instead (the Go ports record warning-level messages
// directly, so the throw path only matters for hosts that mimic PHP's
// set_error_handler around loadHtml and getFileContent).
func RecordWarnings(warnings *[]string, errno int, errstr string) error {
	if errno&recordWarningMask == 0 {
		return &WarningError{Message: errstr + " " + itoa(errno)}
	}
	if warnings != nil {
		*warnings = append(*warnings, errstr)
	}
	return nil
}

// WarningError is the Exception record_warnings throws for non-warning errnos.
type WarningError struct{ Message string }

func (e *WarningError) Error() string { return e.Message }

// EncodeURI is Helpers::encodeURI: rawurlencode with JS encodeURI's character
// set left alone, and input percent-escapes kept ("%f" alone is not).
func EncodeURI(uri string) string {
	s := rawURIEncode(uri)
	// strtr's map: the characters rawurlencode escapes that encodeURI does not
	for _, keep := range []string{
		"-", "_", ".", "!", "~", "*", "'", "(", ")",
		";", ",", "/", "?", ":", "@", "&", "=", "+", "$", "#",
	} {
		s = strings.ReplaceAll(s, "%"+hexUpper(keep[0]), keep)
	}
	return reEncodedEscape.ReplaceAllString(s, "%$1")
}

var reEncodedEscape = regexp.MustCompile(`%25([a-fA-F0-9]{2})`)

// rawURIEncode is rawurlencode: every byte outside A-Za-z0-9-_.~ as %XX.
func rawURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteString("%" + hexUpper(c))
	}
	return b.String()
}

func hexUpper(c byte) string {
	const hex = "0123456789ABCDEF"
	return string([]byte{hex[c>>4], hex[c&15]})
}

// BuildContentDispositionHeader is Helpers::buildContentDispositionHeader: the
// Content-Disposition header with an ISO-8859-1 fallback name and an RFC 5987
// filename* when the name is not representable in it. The encoding detection is
// UTF-8-or-ISO-8859-1 here instead of mb_detect_encoding's heuristic.
func BuildContentDispositionHeader(dispositionType, filename string) string {
	fallback := iso88591(filename)
	fallback = strings.ReplaceAll(fallback, `"`, "")
	encoded := EncodeURI(filename)

	header := "Content-Disposition: " + dispositionType + "; filename=\"" + fallback + "\""
	if fallback != filename {
		header += "; filename*=UTF-8''" + encoded
	}
	return header
}

// iso88591 converts to ISO-8859-1 as mb_convert_encoding does for
// buildContentDispositionHeader: unmappable characters become "?".
func iso88591(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 256 {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// CmykToRGB is Helpers::cmyk_to_rgb, with its arithmetic as written: the
// components are scaled by 255, mixed with 2.55 and clamped at 0 (a clamped
// value is PHP's int 0, an unclamped one a float).
func CmykToRGB(c, m, y, k float64) [3]float64 {
	c *= 255
	m *= 255
	y *= 255
	k *= 255

	r := 1 - phpRound(2.55*(c+k))
	g := 1 - phpRound(2.55*(m+k))
	b := 1 - phpRound(2.55*(y+k))

	if r < 0 {
		r = 0
	}
	if g < 0 {
		g = 0
	}
	if b < 0 {
		b = 0
	}
	return [3]float64{r, g, b}
}

// phpRound is round(): half away from zero.
func phpRound(v float64) float64 {
	if v < 0 {
		return float64(int64(v - 0.5))
	}
	return float64(int64(v + 0.5))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
