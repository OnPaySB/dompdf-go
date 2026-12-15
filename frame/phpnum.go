// PHP numeric-string semantics used by the list-item bullet counter
// (Factory.php's is_numeric and intval).

package frame

// isNumeric is PHP's is_numeric() on a string: optional surrounding
// whitespace, optional sign, digits with an optional fraction and exponent.
func isNumeric(s string) bool {
	i, n := 0, len(s)
	for i < n && isPHPSpace(s[i]) {
		i++
	}
	if i < n && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < n && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < n && s[i] == '.' {
		i++
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < n && (s[i] == '+' || s[i] == '-') {
			i++
		}
		expDigits := 0
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
			expDigits++
		}
		if expDigits == 0 {
			return false
		}
	}
	for i < n && isPHPSpace(s[i]) {
		i++
	}
	return i == n
}

// isPHPSpace is the whitespace PHP's numeric parser skips.
func isPHPSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// phpIntval is PHP's intval() on a numeric string: the number parsed as a
// double and truncated toward zero (so "1e3" is 1000 and "3.7" is 3).
func phpIntval(s string) int {
	i, n := 0, len(s)
	for i < n && isPHPSpace(s[i]) {
		i++
	}
	sign := 1.0
	if i < n && (s[i] == '+' || s[i] == '-') {
		if s[i] == '-' {
			sign = -1.0
		}
		i++
	}
	val := 0.0
	for i < n && s[i] >= '0' && s[i] <= '9' {
		val = val*10 + float64(s[i]-'0')
		i++
	}
	if i < n && s[i] == '.' {
		i++
		frac := 0.1
		for i < n && s[i] >= '0' && s[i] <= '9' {
			val += float64(s[i]-'0') * frac
			frac /= 10
			i++
		}
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		expSign := 1.0
		if i < n && (s[i] == '+' || s[i] == '-') {
			if s[i] == '-' {
				expSign = -1.0
			}
			i++
		}
		exp := 0.0
		for i < n && s[i] >= '0' && s[i] <= '9' {
			exp = exp*10 + float64(s[i]-'0')
			i++
		}
		// Scale by powers of ten in the same order PHP's double parse does
		mult := 1.0
		for k := 0.0; k < exp; k++ {
			mult *= 10
		}
		if expSign < 0 {
			val /= mult
		} else {
			val *= mult
		}
	}
	val *= sign

	// (int) cast truncates toward zero; out-of-range values saturate
	if val >= 9223372036854775807.0 {
		return 9223372036854775807
	}
	if val <= -9223372036854775808.0 {
		return -9223372036854775808
	}
	if val >= 0 {
		return int(val)
	}
	return -int(-val)
}

// PHPIntval is PHP's (int) cast of a string, for the layout package.
func PHPIntval(s string) int { return phpIntval(s) }
