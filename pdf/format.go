package pdf

import (
	"math"
	"strconv"
	"strings"
)

// appendF appends v formatted like PHP's sprintf("%.<prec>F"): correctly rounded, no exponent,
// "-0.000" kept for small negatives but not for an exact -0, as PHP does.
func appendF(b []byte, v float64, prec int) []byte {
	if v == 0 {
		v = 0 // PHP prints an exact -0 without the sign
	}
	return strconv.AppendFloat(b, v, 'f', prec, 64)
}

// F3 formats like sprintf("%.3F").
func F3(v float64) string { return string(appendF(nil, v, 3)) }

// PHPFloat converts a float to a string as PHP's (string) cast does (precision 14): "1" for 1.0,
// "0.5", "1.0E+15", "1.5E-5", "-0".
func PHPFloat(v float64) string {
	return string(appendPHPFloat(nil, v))
}

func appendPHPFloat(b []byte, v float64) []byte {
	switch {
	case math.IsNaN(v):
		return append(b, "NAN"...)
	case math.IsInf(v, 1):
		return append(b, "INF"...)
	case math.IsInf(v, -1):
		return append(b, "-INF"...)
	case v == 0:
		if math.Signbit(v) {
			return append(b, "-0"...)
		}
		return append(b, '0')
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
	if neg {
		b = append(b, '-')
	}
	if decpt < -3 || decpt > 14 {
		// d.dddE+X, with ".0" when there's a single digit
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
		return strconv.AppendInt(b, int64(exp), 10)
	}
	if decpt <= 0 {
		b = append(b, '0', '.')
		for i := 0; i < -decpt; i++ {
			b = append(b, '0')
		}
		return append(b, mant...)
	}
	if len(mant) <= decpt {
		b = append(b, mant...)
		for i := len(mant); i < decpt; i++ {
			b = append(b, '0')
		}
		return b
	}
	b = append(b, mant[:decpt]...)
	b = append(b, '.')
	return append(b, mant[decpt:]...)
}

// PHPNumber formats a value that PHP code holds as int or float, as string interpolation does.
func PHPNumber(v float64, isInt bool) string {
	if isInt {
		return strconv.FormatInt(int64(v), 10)
	}
	return PHPFloat(v)
}
