package font

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// decodeFamilyJSON reads an installed-fonts.json or installed-fonts.dist.json as json_decode($data, true):
// objects become maps in key order, and numeric keys behave like PHP's integer array keys.
func decodeFamilyJSON(data []byte) (familyMap, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	f := newFamilyMap()
	t, err := dec.Token()
	if err != nil {
		return f, false
	}
	switch t {
	case json.Delim('{'):
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return f, false
			}
			variants := &variantMap{vals: map[string]string{}}
			vt, err := dec.Token()
			if err != nil {
				return f, false
			}
			if vt == json.Delim('{') {
				for dec.More() {
					vk, err := dec.Token()
					if err != nil {
						return f, false
					}
					var v any
					if err := dec.Decode(&v); err != nil {
						return f, false
					}
					variants.set(vk.(string), phpValueString(v))
				}
				if _, err := dec.Token(); err != nil {
					return f, false
				}
			} else if vt == json.Delim('[') {
				for i := 0; dec.More(); i++ {
					var v any
					if err := dec.Decode(&v); err != nil {
						return f, false
					}
					variants.set(itoa(i), phpValueString(v))
				}
				if _, err := dec.Token(); err != nil {
					return f, false
				}
			}
			f.set(kt.(string), variants)
		}
		if _, err := dec.Token(); err != nil {
			return f, false
		}
	case json.Delim('['):
		for i := 0; dec.More(); i++ {
			var v any
			if err := dec.Decode(&v); err != nil {
				return f, false
			}
			if m, ok := v.(map[string]any); ok {
				variants := &variantMap{vals: map[string]string{}}
				for k, vv := range m {
					variants.set(k, phpValueString(vv))
				}
				f.set(itoa(i), variants)
			}
		}
		if _, err := dec.Token(); err != nil {
			return f, false
		}
	default:
		return f, false
	}
	return f, true
}

// phpValueString is a PHP string coercion of a decoded JSON value.
func phpValueString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "1"
		}
		return ""
	case nil:
		return ""
	}
	return ""
}

// encodeFamilyJSON writes a family map as json_encode($userFonts, JSON_PRETTY_PRINT): 4-space
// indentation, escaped slashes and unicode, and empty PHP arrays as [].
func encodeFamilyJSON(m familyMap) []byte {
	var b bytes.Buffer
	encodePHPJSON(&b, familyValue{m}, 0)
	return b.Bytes()
}

// familyValue encodes a family map (or a variant map) as a PHP array.
type familyValue struct {
	familyMap familyMap
}

type variantValue struct {
	variantMap variantMap
}

func encodePHPJSON(b *bytes.Buffer, v any, depth int) {
	switch x := v.(type) {
	case familyValue:
		m := x.familyMap
		if len(m.keys) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("{\n")
		for i, k := range m.keys {
			if i > 0 {
				b.WriteString(",\n")
			}
			writeIndent(b, depth+1)
			writePHPJSONString(b, k)
			b.WriteString(": ")
			encodePHPJSON(b, variantValue{*m.vals[k]}, depth+1)
		}
		b.WriteString("\n")
		writeIndent(b, depth)
		b.WriteString("}")
	case variantValue:
		m := x.variantMap
		if len(m.keys) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("{\n")
		for i, k := range m.keys {
			if i > 0 {
				b.WriteString(",\n")
			}
			writeIndent(b, depth+1)
			writePHPJSONString(b, k)
			b.WriteString(": ")
			writePHPJSONString(b, m.vals[k])
		}
		b.WriteString("\n")
		writeIndent(b, depth)
		b.WriteString("}")
	case string:
		writePHPJSONString(b, x)
	}
}

func writeIndent(b *bytes.Buffer, depth int) {
	for i := 0; i < depth; i++ {
		b.WriteString("    ")
	}
}

// writePHPJSONString escapes a string as json_encode does without JSON_UNESCAPED_UNICODE or
// JSON_UNESCAPED_SLASHES: lowercase \uXXXX for non-ASCII, \/ for slashes.
func writePHPJSONString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '/':
			b.WriteString(`\/`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r > 0x7F:
			if r > 0xFFFF {
				r -= 0x10000
				writeUnicodeEscape(b, 0xD800+(r>>10))
				writeUnicodeEscape(b, 0xDC00+(r&0x3FF))
			} else {
				writeUnicodeEscape(b, r)
			}
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

func writeUnicodeEscape(b *bytes.Buffer, cu rune) {
	h := strconv.FormatInt(int64(cu), 16)
	for len(h) < 4 {
		h = "0" + h
	}
	b.WriteString(`\u` + h)
}
