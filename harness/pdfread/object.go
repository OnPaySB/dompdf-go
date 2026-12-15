// Package pdfread reads PDF files for the parity harness: objects, cross-reference tables and
// streams, object streams, Flate and PNG-predictor decoding, and content stream tokens.
//
// It's a test tool, tolerant of what dompdf and dompdf-go write; it isn't a general PDF library.
package pdfread

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Object is a PDF object: nil (null), bool, int64, float64, String, Name, Array, Dict, Ref or *Stream.
type Object any

// Name is a PDF name, without the leading slash.
type Name string

// String is a PDF string's bytes (literal or hex).
type String []byte

// Array is a PDF array.
type Array []Object

// Dict is a PDF dictionary.
type Dict map[Name]Object

// Ref is an indirect reference.
type Ref struct {
	Num, Gen int
}

// Stream is a stream object: its dictionary and raw (still encoded) data.
type Stream struct {
	Dict Dict
	Raw  []byte
}

// Number returns a numeric object as float64.
func Number(o Object) (float64, bool) {
	switch v := o.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// Format writes an object in a stable, readable form (dictionary keys sorted), for diffs.
func Format(o Object) string {
	var b strings.Builder
	format(&b, o)
	return b.String()
}

func format(b *strings.Builder, o Object) {
	switch v := o.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case float64:
		b.WriteString(FormatNumber(v))
	case Name:
		b.WriteString("/" + string(v))
	case String:
		b.WriteString(strconv.Quote(TextString(v)))
	case Ref:
		fmt.Fprintf(b, "%d %d R", v.Num, v.Gen)
	case Array:
		b.WriteString("[")
		for i, e := range v {
			if i > 0 {
				b.WriteString(" ")
			}
			format(b, e)
		}
		b.WriteString("]")
	case Dict:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, string(k))
		}
		sort.Strings(keys)
		b.WriteString("<<")
		for i, k := range keys {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString("/" + k + " ")
			format(b, v[Name(k)])
		}
		b.WriteString(">>")
	case *Stream:
		format(b, v.Dict)
		fmt.Fprintf(b, " stream(%d bytes)", len(v.Raw))
	default:
		fmt.Fprintf(b, "%v", v)
	}
}

// FormatNumber rounds to 3 decimals, as Cpdf writes numbers, and trims trailing zeros.
func FormatNumber(f float64) string {
	s := strconv.FormatFloat(f, 'f', 3, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "-0" {
		s = "0"
	}
	return s
}

// TextString decodes a PDF text string: UTF-16BE with a byte order mark, else bytes as they are.
func TextString(s String) string {
	if len(s) >= 2 && s[0] == 0xFE && s[1] == 0xFF {
		r := make([]rune, 0, len(s)/2)
		for i := 2; i+1 < len(s); i += 2 {
			r = append(r, rune(s[i])<<8|rune(s[i+1]))
		}
		return string(utf16.Decode(toUint16(r)))
	}
	return string(s)
}

func toUint16(r []rune) []uint16 {
	u := make([]uint16, len(r))
	for i, c := range r {
		u[i] = uint16(c)
	}
	return u
}
