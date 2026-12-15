package html

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
)

// convertToUTF8 is mb_convert_encoding($str, "UTF-8", $from) for the encodings a document can
// declare: the mb_detect_order of this PHP build is [ASCII, UTF-8] for "auto", and unmappable
// characters become "?" (mb_substitute_character's default).
func convertToUTF8(src []byte, from string) ([]byte, bool) {
	switch upperName(from) {
	case "UTF-8", "UTF8":
		return src, true
	case "AUTO":
		if isASCII(src) || utf8.Valid(src) {
			return src, true
		}
		return nil, false
	case "UTF-16BE":
		return decode16(src, unicode.BigEndian, false), true
	case "UTF-16LE":
		return decode16(src, unicode.LittleEndian, false), true
	case "UTF-16":
		return decode16(src, unicode.LittleEndian, true), true
	}

	enc, err := htmlindex.Get(from)
	if err != nil {
		// an unsupported encoding name is a PHP ValueError; the document is left alone
		return nil, false
	}
	out, err := enc.NewDecoder().Bytes(src)
	if err != nil {
		return nil, false
	}
	return substituteFFFD(out), true
}

func decode16(src []byte, order unicode.Endianness, bom bool) []byte {
	e := unicode.UTF16(order, unicode.ExpectBOM)
	if !bom {
		e = unicode.UTF16(order, unicode.IgnoreBOM)
	}
	out, err := e.NewDecoder().Bytes(src)
	if err != nil {
		return nil
	}
	return substituteFFFD(out)
}

// substituteFFFD maps the decoder's replacement character to mbstring's "?".
func substituteFFFD(out []byte) []byte {
	if bytesContainsRune(out, utf8.RuneError) {
		var b []byte
		for _, r := range string(out) {
			if r == utf8.RuneError {
				b = append(b, '?')
			} else {
				b = appendRune(b, r)
			}
		}
		return b
	}
	return out
}

func bytesContainsRune(b []byte, r rune) bool {
	return strings.ContainsRune(string(b), r)
}

func appendRune(b []byte, r rune) []byte {
	return utf8.AppendRune(b, r)
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func upperName(s string) string { return strings.ToUpper(s) }
