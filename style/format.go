package style

import (
	"math"
	"strconv"
	"strings"
)

// itoa formats an int as PHP string interpolation does.
func itoa(v int) string { return strconv.FormatInt(int64(v), 10) }

// phpFloatString converts a float to a string as PHP's (string) cast does
// (precision 14): "1" for 1.0, "0.5", "1.0E+15", "1.5E-5", "-0". Same algorithm
// as pdf.PHPFloat (zend_gcvt).
func phpFloatString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NAN"
	case math.IsInf(v, 1):
		return "INF"
	case math.IsInf(v, -1):
		return "-INF"
	case v == 0:
		if math.Signbit(v) {
			return "-0"
		}
		return "0"
	}
	// 14 significant digits, shortest form, as zend_gcvt does
	s := strconv.FormatFloat(v, 'e', 13, 64) // d.ddddddddddddde±XX
	neg := s[0] == '-'
	if neg {
		s = s[1:]
	}
	epos := strings.IndexByte(s, 'e')
	mant := strings.TrimRight(strings.Replace(s[:epos], ".", "", 1), "0")
	exp, _ := strconv.Atoi(s[epos+1:])
	decpt := exp + 1
	var b []byte
	if neg {
		b = append(b, '-')
	}
	if decpt < -3 || decpt > 14 {
		b = append(b, mant[0], '.')
		if len(mant) > 1 {
			b = append(b, mant[1:]...)
		} else {
			b = append(b, '0')
		}
		b = append(b, 'E')
		if exp < 0 {
			b = append(b, '-')
			exp = -exp
		} else {
			b = append(b, '+')
		}
		return string(strconv.AppendInt(b, int64(exp), 10))
	}
	if decpt <= 0 {
		b = append(b, '0', '.')
		for i := 0; i < -decpt; i++ {
			b = append(b, '0')
		}
		return string(append(b, mant...))
	}
	if len(mant) <= decpt {
		b = append(b, mant...)
		for i := len(mant); i < decpt; i++ {
			b = append(b, '0')
		}
		return string(b)
	}
	b = append(b, mant[:decpt]...)
	b = append(b, '.')
	return string(append(b, mant[decpt:]...))
}

// numericPrefix returns the byte length of PHP's leading numeric string prefix
// (PHP 8 is-numeric-with-leading-junk semantics): optional whitespace, sign,
// digits with optional dot and exponent.
func numericPrefix(s string) int {
	i := 0
	for i < len(s) && isPHPSpace(s[i]) {
		i++
	}
	start := i
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return start
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		expDigits := 0
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
			expDigits++
		}
		if expDigits > 0 {
			i = j
		}
	}
	return i
}

func isPHPSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// isNumeric is PHP's is_numeric() for strings: a fully numeric string with
// optional surrounding whitespace.
func isNumeric(s string) bool {
	n := numericPrefix(s)
	if n == 0 {
		return false
	}
	for i := n; i < len(s); i++ {
		if !isPHPSpace(s[i]) {
			return false
		}
	}
	return true
}

// phpFloatCast parses a string as PHP's (float) cast does: the leading numeric
// prefix, 0 when there is none. NaN and INF are not recognized by PHP casts.
func phpFloatCast(s string) float64 {
	n := numericPrefix(s)
	if n == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s[:n]), 64)
	if err != nil {
		return 0
	}
	return v
}

// phpIntCast parses a string as PHP's (int) cast does: numeric strings are
// truncated toward zero, anything else is 0.
func phpIntCast(s string) int64 {
	n := numericPrefix(s)
	if n == 0 {
		return 0
	}
	return floatToInt64(phpFloatCast(s[:n]))
}

// floatToInt64 truncates toward zero as PHP's (int) cast of a float does.
func floatToInt64(v float64) int64 {
	if math.IsNaN(v) {
		return 0
	}
	if v >= 9223372036854775808.0 {
		return 9223372036854775807
	}
	if v <= -9223372036854775808.0 {
		return -9223372036854775808
	}
	return int64(v)
}

// phpSprintfHex formats one value as PHP's sprintf("%02X", $v) does: integer
// conversion with truncation, printed as 64-bit unsigned uppercase hex with
// zero padding to width 2.
func phpSprintfHex(v Value) string {
	return phpHexU64(uint64(phpArgInt(v)))
}

func phpHexU64(u uint64) string {
	s := strings.ToUpper(strconv.FormatUint(u, 16))
	if len(s) < 2 {
		s = strings.Repeat("0", 2-len(s)) + s
	}
	return s
}

// phpSprintf formats like PHP's sprintf() for the conversions the attribute
// targets use: %s, %d, %u, %F (with optional 0 flag, precision, and %n$
// positional arguments).
func phpSprintf(format string, args ...Value) string {
	var b strings.Builder
	i := 0
	for i < len(format) {
		c := format[i]
		if c != '%' {
			b.WriteByte(c)
			i++
			continue
		}
		i++
		// positional argument
		argIdx := -1
		j := i
		for j < len(format) && format[j] >= '0' && format[j] <= '9' {
			j++
		}
		if j < len(format) && format[j] == '$' && j > i {
			argIdx = int(phpIntCast(format[i:j])) - 1
			i = j + 1
		}
		// flags
		for i < len(format) && (format[i] == '0' || format[i] == '-' || format[i] == '+' || format[i] == ' ' || format[i] == '\'') {
			i++
		}
		// width
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}
		// precision
		prec := -1
		if i < len(format) && format[i] == '.' {
			i++
			digits := i
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
			prec = int(phpIntCast(format[digits:i]))
		}
		if i >= len(format) {
			break
		}
		conv := format[i]
		i++
		idx := argIdx
		if idx < 0 {
			// the attribute targets use a single argument
			idx = 0
		}
		var arg Value
		if idx < len(args) {
			arg = args[idx]
		}
		switch conv {
		case 's':
			b.WriteString(phpStringify(arg))
		case 'd':
			b.WriteString(strconv.FormatInt(phpArgInt(arg), 10))
		case 'u':
			b.WriteString(phpSprintfU(arg))
		case 'F', 'f':
			p := 6
			if prec >= 0 {
				p = prec
			}
			b.WriteString(phpSprintfF(floatvalPHP(arg), p))
		case '%':
			b.WriteByte('%')
		}
	}
	return b.String()
}

// phpArgInt converts a sprintf argument to an int as PHP does.
func phpArgInt(arg Value) int64 {
	switch x := arg.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		return floatToInt64(x)
	case string:
		return phpIntCast(x)
	default:
		return 0
	}
}

// phpSprintfF formats a float like PHP's sprintf("%.<prec>F"): correctly
// rounded, no exponent, "-0.000" kept for small negatives but not for an exact
// -0. Same as pdf.appendF.
func phpSprintfF(v float64, prec int) string {
	if v == 0 {
		v = 0 // PHP prints an exact -0 without the sign
	}
	return strconv.FormatFloat(v, 'f', prec, 64)
}

// phpSprintfInt formats a value like PHP's sprintf("%u", (int)$v).
func phpSprintfU(v Value) string {
	return strconv.FormatUint(uint64(phpArgInt(v)), 10)
}
