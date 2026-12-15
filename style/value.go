package style

import "strings"

// Value is a CSS property value in the PHP model: raw declarations are strings,
// computed values are strings, float64 lengths, int counters, or one of the
// structured types below, and nil mirrors PHP's null.
type Value = any

// ContentPart is one component of a computed `content` value, as
// Css/Content/*.php. ContentPartString mirrors __toString and Equals mirrors
// equals().
type ContentPart interface {
	Equals(other ContentPart) bool
}

// StringPart is a literal string content component.
type StringPart struct{ String string }

// Attr is an attr() content component.
type Attr struct{ Attribute string }

// Counter is a counter() content component.
type Counter struct{ Name, Style string }

// Counters is a counters() content component.
type Counters struct{ Name, String, Style string }

// Url is a url() content component.
type Url struct{ URL string }

// OpenQuote is the open-quote content component.
type OpenQuote struct{}

// CloseQuote is the close-quote content component.
type CloseQuote struct{}

// NoOpenQuote is the no-open-quote content component.
type NoOpenQuote struct{}

// NoCloseQuote is the no-close-quote content component.
type NoCloseQuote struct{}

// ContentPartString is the __toString of a content part.
func ContentPartString(p ContentPart) string {
	switch x := p.(type) {
	case StringPart:
		return `"` + x.String + `"`
	case Attr:
		return "attr(" + x.Attribute + ")"
	case Counter:
		return "counter(" + x.Name + ", " + x.Style + ")"
	case Counters:
		return `counters(` + x.Name + `, "` + x.String + `", ` + x.Style + ")"
	case Url:
		return `url("` + strings.ReplaceAll(x.URL, `"`, `\"`) + `")`
	case OpenQuote:
		return "open-quote"
	case CloseQuote:
		return "close-quote"
	case NoOpenQuote:
		return "no-open-quote"
	case NoCloseQuote:
		return "no-close-quote"
	}
	return ""
}

func (p StringPart) Equals(other ContentPart) bool {
	q, ok := other.(StringPart)
	return ok && q.String == p.String
}
func (p Attr) Equals(other ContentPart) bool {
	q, ok := other.(Attr)
	return ok && q.Attribute == p.Attribute
}
func (p Counter) Equals(other ContentPart) bool {
	q, ok := other.(Counter)
	return ok && q.Name == p.Name && q.Style == p.Style
}
func (p Counters) Equals(other ContentPart) bool {
	q, ok := other.(Counters)
	return ok && q.Name == p.Name && q.String == p.String && q.Style == p.Style
}
func (p Url) Equals(other ContentPart) bool {
	q, ok := other.(Url)
	return ok && q.URL == p.URL
}
func (p OpenQuote) Equals(other ContentPart) bool {
	_, ok := other.(OpenQuote)
	return ok
}
func (p CloseQuote) Equals(other ContentPart) bool {
	_, ok := other.(CloseQuote)
	return ok
}
func (p NoOpenQuote) Equals(other ContentPart) bool {
	_, ok := other.(NoOpenQuote)
	return ok
}
func (p NoCloseQuote) Equals(other ContentPart) bool {
	_, ok := other.(NoCloseQuote)
	return ok
}

// ContentPartName is the PHP class short name of a content part.
func ContentPartName(p ContentPart) string {
	switch p.(type) {
	case StringPart:
		return "StringPart"
	case Attr:
		return "Attr"
	case Counter:
		return "Counter"
	case Counters:
		return "Counters"
	case Url:
		return "Url"
	case OpenQuote:
		return "OpenQuote"
	case CloseQuote:
		return "CloseQuote"
	case NoOpenQuote:
		return "NoOpenQuote"
	case NoCloseQuote:
		return "NoCloseQuote"
	}
	return "?"
}

// Color is the array Color::getArray returns: components 0-3 (indices 0..3 of
// the PHP array), plus the "alpha" and "hex" keys and the "r"/"g"/"b" or
// "c"/"m"/"y"/"k" aliases. Comp[i] is nil where the PHP array holds null.
type Color struct {
	Comp  [4]Value
	CMYK  bool
	Valid bool // the components were filled (else the PHP array keeps nulls)
	Alpha float64
	Hex   Value // string, or nil where PHP holds null
}

// CounterDef is one name/value entry of a computed `counter-increment` or
// `counter-reset` map, in PHP array order.
type CounterDef struct {
	Name  string
	Value int
}

// Transform is one function of a computed `transform` list.
type Transform struct {
	Name string
	Args []Value
}

// implodeVals joins values with a separator as PHP implode() stringifies them.
func implodeVals(sep string, vals []Value) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = phpStringify(v)
	}
	return strings.Join(parts, sep)
}

// phpStringify casts a value to string as PHP string interpolation does.
func phpStringify(v Value) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return phpFloatString(x)
	case int:
		return itoa(x)
	case bool:
		if x {
			return "1"
		}
		return ""
	case ContentPart:
		return ContentPartString(x)
	case []Value:
		// Nested arrays warn and become "Array" in PHP; kept for fidelity.
		return "Array"
	default:
		return "Array"
	}
}
