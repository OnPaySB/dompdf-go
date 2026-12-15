package pdfread

import (
	"bytes"
	"fmt"
)

// Op is one content stream operation: its operator and operands.
type Op struct {
	Operator string
	Operands []Object
	// Inline image data for BI ... ID ... EI (Operator "BI"; the dictionary is Operands[0])
	Inline []byte
}

// ParseContent splits a content stream into operations.
func ParseContent(data []byte) ([]Op, error) {
	l := &lexer{data: data}
	var ops []Op
	var operands []Object
	for {
		t, err := l.next()
		if err != nil {
			return ops, err
		}
		if t.kind == 0 {
			break
		}
		if t.kind == 'k' {
			switch string(t.text) {
			case "true":
				operands = append(operands, true)
				continue
			case "false":
				operands = append(operands, false)
				continue
			case "null":
				operands = append(operands, nil)
				continue
			case "BI":
				op, err := l.inlineImage()
				if err != nil {
					return ops, err
				}
				ops = append(ops, op)
				operands = nil
				continue
			}
			ops = append(ops, Op{Operator: string(t.text), Operands: operands})
			operands = nil
			continue
		}
		// Content streams have no indirect references, so read numbers without the "n g R" look-ahead
		if t.kind == 'n' {
			if t.isInt {
				operands = append(operands, int64(t.num))
			} else {
				operands = append(operands, t.num)
			}
			continue
		}
		o, err := l.objectFrom(t)
		if err != nil {
			return ops, fmt.Errorf("content operand: %w", err)
		}
		operands = append(operands, o)
	}
	return ops, nil
}

func (l *lexer) inlineImage() (Op, error) {
	d := Dict{}
	for {
		t, err := l.next()
		if err != nil {
			return Op{}, err
		}
		if t.kind == 'k' && string(t.text) == "ID" {
			break
		}
		if t.kind != 'N' {
			return Op{}, fmt.Errorf("inline image key is not a name")
		}
		v, err := l.object()
		if err != nil {
			return Op{}, err
		}
		d[Name(t.text)] = v
	}
	l.pos++ // single white-space after ID
	start := l.pos
	i := bytes.Index(l.data[start:], []byte("EI"))
	for i >= 0 {
		end := start + i
		after := end + 2
		if (end == start || isWhite(l.data[end-1])) && (after >= len(l.data) || isWhite(l.data[after])) {
			data := l.data[start:end]
			if len(data) > 0 && isWhite(data[len(data)-1]) {
				data = data[:len(data)-1]
			}
			l.pos = after
			return Op{Operator: "BI", Operands: []Object{d}, Inline: data}, nil
		}
		j := bytes.Index(l.data[after:], []byte("EI"))
		if j < 0 {
			break
		}
		i = after + j - start
	}
	return Op{}, fmt.Errorf("inline image without EI")
}
