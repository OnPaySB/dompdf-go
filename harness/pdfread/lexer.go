package pdfread

import (
	"bytes"
	"fmt"
	"strconv"
)

// lexer reads PDF tokens and objects from a byte slice.
type lexer struct {
	data []byte
	pos  int
	// length resolves an indirect /Length; may be nil
	length func(Object) (int, bool)
}

func isWhite(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *lexer) skipSpace() {
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if isWhite(c) {
			l.pos++
		} else if c == '%' {
			for l.pos < len(l.data) && l.data[l.pos] != '\n' && l.data[l.pos] != '\r' {
				l.pos++
			}
		} else {
			return
		}
	}
}

// token kinds returned by next
type token struct {
	kind  byte // 'n' number, 'N' name, 's' string, 'k' keyword, '[', ']', '<' dict start, '>' dict end, 0 EOF
	text  []byte
	num   float64
	isInt bool
	str   []byte
}

func (l *lexer) next() (token, error) {
	l.skipSpace()
	if l.pos >= len(l.data) {
		return token{}, nil
	}
	c := l.data[l.pos]
	switch {
	case c == '[' || c == ']':
		l.pos++
		return token{kind: c}, nil
	case c == '<' && l.pos+1 < len(l.data) && l.data[l.pos+1] == '<':
		l.pos += 2
		return token{kind: '<'}, nil
	case c == '>' && l.pos+1 < len(l.data) && l.data[l.pos+1] == '>':
		l.pos += 2
		return token{kind: '>'}, nil
	case c == '<':
		return l.hexString()
	case c == '(':
		return l.literalString()
	case c == '/':
		l.pos++
		start := l.pos
		for l.pos < len(l.data) && !isWhite(l.data[l.pos]) && !isDelim(l.data[l.pos]) {
			l.pos++
		}
		return token{kind: 'N', text: unescapeName(l.data[start:l.pos])}, nil
	case c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9'):
		start := l.pos
		l.pos++
		for l.pos < len(l.data) {
			d := l.data[l.pos]
			if (d >= '0' && d <= '9') || d == '.' || d == '-' || d == '+' {
				l.pos++
			} else {
				break
			}
		}
		text := l.data[start:l.pos]
		if bytes.IndexByte(text, '.') < 0 {
			if n, err := strconv.ParseInt(string(text), 10, 64); err == nil {
				return token{kind: 'n', num: float64(n), isInt: true, text: text}, nil
			}
		}
		f, err := strconv.ParseFloat(string(text), 64)
		if err != nil {
			// PDF allows forms like "-.5" and "--1" in the wild; treat junk as 0
			f = 0
		}
		return token{kind: 'n', num: f, text: text}, nil
	default:
		start := l.pos
		for l.pos < len(l.data) && !isWhite(l.data[l.pos]) && !isDelim(l.data[l.pos]) {
			l.pos++
		}
		if l.pos == start {
			l.pos++
			return token{}, fmt.Errorf("unexpected byte %q at %d", c, start)
		}
		return token{kind: 'k', text: l.data[start:l.pos]}, nil
	}
}

func unescapeName(b []byte) []byte {
	if bytes.IndexByte(b, '#') < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == '#' && i+2 < len(b) {
			if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, b[i])
	}
	return out
}

func (l *lexer) hexString() (token, error) {
	l.pos++ // <
	var out []byte
	var hi int = -1
	for l.pos < len(l.data) && l.data[l.pos] != '>' {
		c := l.data[l.pos]
		l.pos++
		var v int
		switch {
		case c >= '0' && c <= '9':
			v = int(c - '0')
		case c >= 'a' && c <= 'f':
			v = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v = int(c-'A') + 10
		default:
			continue
		}
		if hi < 0 {
			hi = v
		} else {
			out = append(out, byte(hi<<4|v))
			hi = -1
		}
	}
	if hi >= 0 {
		out = append(out, byte(hi<<4))
	}
	l.pos++ // >
	return token{kind: 's', str: out}, nil
}

func (l *lexer) literalString() (token, error) {
	l.pos++ // (
	depth := 1
	var out []byte
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		l.pos++
		switch c {
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return token{kind: 's', str: out}, nil
			}
			out = append(out, c)
		case '\\':
			if l.pos >= len(l.data) {
				break
			}
			e := l.data[l.pos]
			l.pos++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if l.pos < len(l.data) && l.data[l.pos] == '\n' {
					l.pos++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.pos < len(l.data) && l.data[l.pos] >= '0' && l.data[l.pos] <= '7'; k++ {
						v = v*8 + int(l.data[l.pos]-'0')
						l.pos++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		default:
			out = append(out, c)
		}
	}
	return token{kind: 's', str: out}, fmt.Errorf("unterminated string")
}

// object reads one object, resolving "n g R" references and "stream" bodies.
func (l *lexer) object() (Object, error) {
	t, err := l.next()
	if err != nil {
		return nil, err
	}
	return l.objectFrom(t)
}

func (l *lexer) objectFrom(t token) (Object, error) {
	switch t.kind {
	case 0:
		return nil, fmt.Errorf("unexpected end of data")
	case 'n':
		if t.isInt {
			// Look ahead for "gen R"
			save := l.pos
			t2, err2 := l.next()
			if err2 == nil && t2.kind == 'n' && t2.isInt {
				t3, err3 := l.next()
				if err3 == nil && t3.kind == 'k' && string(t3.text) == "R" {
					return Ref{int(t.num), int(t2.num)}, nil
				}
			}
			l.pos = save
			return int64(t.num), nil
		}
		return t.num, nil
	case 'N':
		return Name(t.text), nil
	case 's':
		return String(t.str), nil
	case '[':
		var arr Array
		for {
			t, err := l.next()
			if err != nil {
				return nil, err
			}
			if t.kind == ']' {
				return arr, nil
			}
			if t.kind == 0 {
				return arr, fmt.Errorf("unterminated array")
			}
			o, err := l.objectFrom(t)
			if err != nil {
				return nil, err
			}
			arr = append(arr, o)
		}
	case '<':
		d := Dict{}
		for {
			t, err := l.next()
			if err != nil {
				return nil, err
			}
			if t.kind == '>' {
				break
			}
			if t.kind != 'N' {
				return d, fmt.Errorf("dictionary key is not a name at %d", l.pos)
			}
			v, err := l.object()
			if err != nil {
				return nil, err
			}
			d[Name(t.text)] = v
		}
		// Stream body?
		save := l.pos
		t2, err := l.next()
		if err == nil && t2.kind == 'k' && string(t2.text) == "stream" {
			return l.streamBody(d)
		}
		l.pos = save
		return d, nil
	case 'k':
		switch string(t.text) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		}
		return nil, fmt.Errorf("unexpected keyword %q", t.text)
	}
	return nil, fmt.Errorf("unexpected token %q", t.kind)
}

func (l *lexer) streamBody(d Dict) (Object, error) {
	// Skip the EOL after "stream"
	if l.pos < len(l.data) && l.data[l.pos] == '\r' {
		l.pos++
	}
	if l.pos < len(l.data) && l.data[l.pos] == '\n' {
		l.pos++
	}
	start := l.pos
	n := -1
	if v, ok := d["Length"]; ok {
		if f, ok := Number(v); ok {
			n = int(f)
		} else if l.length != nil {
			if m, ok := l.length(v); ok {
				n = m
			}
		}
	}
	end := -1
	if n >= 0 && start+n <= len(l.data) {
		end = start + n
		// Check that endstream follows; else fall back to searching
		rest := bytes.TrimLeft(l.data[end:min(end+20, len(l.data))], "\r\n ")
		if !bytes.HasPrefix(rest, []byte("endstream")) {
			end = -1
		}
	}
	if end < 0 {
		i := bytes.Index(l.data[start:], []byte("endstream"))
		if i < 0 {
			return nil, fmt.Errorf("stream without endstream")
		}
		end = start + i
		for end > start && (l.data[end-1] == '\n' || l.data[end-1] == '\r') {
			end--
		}
	}
	raw := l.data[start:end]
	l.pos = end
	if i := bytes.Index(l.data[l.pos:], []byte("endstream")); i >= 0 {
		l.pos += i + len("endstream")
	}
	return &Stream{Dict: d, Raw: raw}, nil
}
