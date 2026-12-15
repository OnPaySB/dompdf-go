package style

import (
	"regexp"
	"strings"
)

// Matchers port the regex-based parsing of Css/Style.php and Css/Stylesheet.php.
// The recursive (var()), possessive (property values) and conditional
// (url()) patterns are hand-written to mirror PCRE's semantics exactly; the
// plain patterns use Go's regexp with Perl-compatible submatch semantics.

var (
	reNumber       = `[+-]?\d*\.?\d+(?:[eE][+-]?\d+)?`
	reNumberUnit   = regexp.MustCompile(`^(` + reNumber + `)([a-zA-Z%]*)?$`)
	reIdentFunc    = regexp.MustCompile(`(?i)^(-?[_a-zA-Z]+[_a-zA-Z0-9-]*)\(.*\)$`)
	reInteger      = regexp.MustCompile(`^[+-]?\d+$`)
	reNumberOnly   = regexp.MustCompile(`^` + reNumber + `$`)
	reNegativeCalc = regexp.MustCompile(`^-?[_a-zA-Z]`)
	reColorValue   = regexp.MustCompile(`^#|rgb\(|rgba\(|cmyk\(`)
	reAngle        = regexp.MustCompile(`(?i)^(` + reNumber + `)(deg|grad|rad|turn)?$`)
	reOpacity      = regexp.MustCompile(`^(` + reNumber + `)(%?)$`)
	reIdent        = regexp.MustCompile(`^-?[_a-zA-Z]+[_a-zA-Z0-9-]*$`)
	reTransformFn  = regexp.MustCompile(`(?s)^([a-z]+)\((.+)\)$`)
	reImageRes     = regexp.MustCompile(`(?i)^\s*(\d+|normal|auto)\s*$`)
)

// matchNumberUnit is Style's `/^($number)([a-zA-Z%]*)?$/` on a length string.
func matchNumberUnit(l string) (num, unit string, ok bool) {
	m := reNumberUnit.FindStringSubmatch(l)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// matchIdentFunc is Style's `/^($ident)\(.*\)$/i`.
func matchIdentFunc(l string) bool {
	return reIdentFunc.MatchString(l)
}

// matchCSSVar reports whether the string contains a var() function.
func matchCSSVar(s string) bool {
	_, _, ok := findCSSVar(s, 0)
	return ok
}

// matchAllCSSVar returns the contents of all var() functions, as
// preg_match_all with PREG_SET_ORDER does (match[1] of each).
func matchAllCSSVar(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		end, inner, ok := findCSSVar(s, i)
		if !ok {
			break
		}
		out = append(out, inner)
		i = end
	}
	return out
}

// replaceAllCSSVar is preg_replace_callback over the var() functions: each is
// resolved via Style.parseVar, nil results becoming "".
func replaceAllCSSVar(s string, st *Style) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		end, inner, ok := findCSSVar(s, i)
		if !ok {
			b.WriteString(s[i:])
			break
		}
		b.WriteString(s[i : end-len(matchedVar)-len(inner)-1])
		repl := st.parseVar(inner)
		if repl != nil {
			b.WriteString(phpStringify(repl))
		}
		i = end
	}
	return b.String()
}

// matchedVar is the literal "var(" plus the closing ")" of a var() match, used
// to slice out the replacement regions.
const matchedVar = "var("

// findCSSVar finds the next var(...) match at or after pos, mirroring
// "var\((([^()]|(?R))*)\)".
func findCSSVar(s string, pos int) (end int, inner string, ok bool) {
	for i := pos; ; {
		j := strings.Index(s[i:], "var(")
		if j < 0 {
			return 0, "", false
		}
		start := i + j
		contentStart := start + 4
		e, ok := matchVarContent(s, contentStart)
		if ok {
			return e, s[contentStart : e-1], true
		}
		i = start + 1
	}
}

// matchVarContent matches ( [^()] | var(...)* ")" starting at i: the greedy
// repetition with backtracking of the PHP pattern.
func matchVarContent(s string, i int) (end int, ok bool) {
	var stops []int
	j := i
	for {
		stops = append(stops, j)
		if j >= len(s) {
			break
		}
		c := s[j]
		if c != '(' && c != ')' {
			j++
			continue
		}
		if e, ok := findVarAt(s, j); ok {
			j = e
			continue
		}
		break
	}
	// At most one item boundary is followed by ')', so greedy and lazy
	// expansion coincide here.
	for k := len(stops) - 1; k >= 0; k-- {
		if stops[k] < len(s) && s[stops[k]] == ')' {
			return stops[k] + 1, true
		}
	}
	return 0, false
}

// findVarAt matches a nested var(...) at exactly pos.
func findVarAt(s string, pos int) (end int, ok bool) {
	if !strings.HasPrefix(s[pos:], "var(") {
		return 0, false
	}
	return matchVarContent(s, pos+4)
}

// ParsePropertyValue is Style::parse_property_value: splits a value into its
// components (strings, URLs, functions, keywords, hex values, numbers and
// delimiters), trimmed.
func ParsePropertyValue(value string) []string {
	var out []string
	for i := 0; i < len(value); {
		end, tok, ok := matchPropertyValueAt(value, i)
		if ok {
			out = append(out, trimPHP(tok))
			i = end
		} else {
			i++
		}
	}
	return out
}

// matchPropertyValueAt matches one component at pos (with its leading
// whitespace), following the alternative order of the PHP pattern.
func matchPropertyValueAt(value string, pos int) (end int, token string, ok bool) {
	j := pos
	for j < len(value) && isPHPSpace(value[j]) {
		j++
	}
	if j >= len(value) {
		return 0, "", false
	}

	// 1. String
	if value[j] == '"' || value[j] == '\'' {
		if e, ok := matchQuotedString(value, j); ok {
			return e, value[pos:e], true
		}
		// the string alternative failed; the other alternatives cannot start
		// with a quote character
		return 0, "", false
	}

	// 2. URL without quotes
	if e, ok := matchURLToken(value, j); ok {
		return e, value[pos:e], true
	}

	// 3. Function (with balanced parentheses)
	if e, ok := matchFunctionToken(value, j); ok {
		return e, value[pos:e], true
	}

	// 4. Keyword
	if e := matchIdentAt(value, j); e > j {
		return e, value[pos:e], true
	}

	// 5. Hex value (# followed by any hex digits)
	if value[j] == '#' {
		k := j + 1
		for k < len(value) && isHexDigit(value[k]) {
			k++
		}
		return k, value[pos:k], true
	}

	// 6. Number (+ unit/percentage)
	if e, ok := matchNumberUnitAt(value, j); ok {
		return e, value[pos:e], true
	}

	// 7. Delimiter
	if value[j] == '/' || value[j] == ',' || value[j] == ';' {
		return j + 1, value[pos : j+1], true
	}

	return 0, "", false
}

// matchQuotedString matches CSS_STRING at pos: a possessive content run of
// escaped quotes and non-quote characters, closed by an unescaped quote.
func matchQuotedString(value string, pos int) (end int, ok bool) {
	quote := value[pos]
	j := pos + 1
	for j < len(value) {
		if value[j] == '\\' && j+1 < len(value) && value[j+1] == quote {
			j += 2
			continue
		}
		if value[j] == quote {
			break
		}
		j++
	}
	if j >= len(value) {
		return 0, false
	}
	if j > 0 && value[j-1] == '\\' {
		return 0, false
	}
	return j + 1, true
}

// matchURLToken matches `url( ... )` at pos with the possessive unquoted-URL
// pattern (backslash-escaped quotes and parens allowed).
func matchURLToken(value string, pos int) (end int, ok bool) {
	if pos+4 > len(value) || !strings.EqualFold(value[pos:pos+4], "url(") {
		return 0, false
	}
	j := pos + 4
	for j < len(value) {
		c := value[j]
		if c == '\\' && j+1 < len(value) && isURLTokenChar(value[j+1]) {
			j += 2
			continue
		}
		if isURLTokenChar(c) {
			break
		}
		j++
	}
	if j >= len(value) || value[j] != ')' {
		return 0, false
	}
	if j > 0 && value[j-1] == '\\' {
		return 0, false
	}
	return j + 1, true
}

func isURLTokenChar(c byte) bool {
	return c == '"' || c == '\'' || c == '(' || c == ')'
}

// matchFunctionToken matches `ident( ... )` at pos with balanced parentheses,
// strings allowed inside.
func matchFunctionToken(value string, pos int) (end int, ok bool) {
	e := matchIdentAt(value, pos)
	if e == pos {
		return 0, false
	}
	end, ok = matchParenGroup(value, e)
	return end, ok
}

// matchParenGroup matches a balanced `( ... )` group at pos.
func matchParenGroup(value string, pos int) (end int, ok bool) {
	if pos >= len(value) || value[pos] != '(' {
		return 0, false
	}
	j := pos + 1
	for j < len(value) {
		c := value[j]
		if c == '"' || c == '\'' {
			if e, ok := matchQuotedString(value, j); ok {
				j = e
				continue
			}
			// an unterminated string
			return 0, false
		}
		if c == ')' {
			return j + 1, true
		}
		if c == '(' {
			if e, ok := matchParenGroup(value, j); ok {
				j = e
				continue
			}
			return 0, false
		}
		k := j
		for k < len(value) && !isURLTokenChar(value[k]) {
			k++
		}
		if k == j {
			return 0, false
		}
		j = k
	}
	return 0, false
}

// matchIdentAt matches `-?[_a-zA-Z]+[_a-zA-Z0-9-]*` at pos and returns the end
// offset (pos when there is no match).
func matchIdentAt(value string, pos int) int {
	j := pos
	if j < len(value) && value[j] == '-' {
		j++
	}
	if j >= len(value) || !(value[j] == '_' || isAlphaChar(value[j])) {
		return pos
	}
	j++
	for j < len(value) && (value[j] == '_' || isAlphaChar(value[j]) || (value[j] >= '0' && value[j] <= '9') || value[j] == '-') {
		j++
	}
	return j
}

// matchNumberUnitAt matches `$number [a-zA-Z%]*` at pos (the number regex
// followed by the unit run).
func matchNumberUnitAt(value string, pos int) (end int, ok bool) {
	// try the number regex anchored at pos over every remaining suffix, in
	// PCRE backtracking order (longest unit first comes from the greedy runs)
	rest := value[pos:]
	for cut := len(rest); cut > 0; cut-- {
		m := reNumberUnit.FindStringSubmatch(rest[:cut])
		if m == nil {
			continue
		}
		// the match must cover the whole cut and the unit must be the tail
		numLen := len(m[1])
		unitLen := len(m[2])
		if numLen+unitLen != cut {
			continue
		}
		return pos + cut, true
	}
	return 0, false
}

// matchCSSURLFnAt matches PATTERN_CSS_URL_FN at pos.
// Returns the URL value, the quote character (0 when unquoted) and the end.
func matchCSSURLFnAt(s string, pos int) (value string, quote byte, end int, ok bool) {
	if pos+4 > len(s) || !strings.EqualFold(s[pos:pos+4], "url(") {
		return "", 0, 0, false
	}
	i := pos + 4
	wsEnd := i
	for wsEnd < len(s) && isPHPSpace(s[wsEnd]) {
		wsEnd++
	}
	for ws := wsEnd; ws >= i; ws-- {
		// quote present first (greedy)
		if ws < len(s) && (s[ws] == '"' || s[ws] == '\'') {
			if v, e, ok := matchURLFnValue(s, ws+1, s[ws]); ok {
				return v, s[ws], e, true
			}
		}
		// quote absent
		if v, e, ok := matchURLFnValue(s, ws, 0); ok {
			return v, 0, e, true
		}
	}
	return "", 0, 0, false
}

// matchURLFnValue matches the lazy `.*?` value up to the closing quote (when
// quote is set) or the `\s*\)` terminator, then `\s*\)`.
func matchURLFnValue(s string, pos int, quote byte) (value string, end int, ok bool) {
	for e := pos; e <= len(s); e++ {
		if quote != 0 {
			if e >= len(s) || s[e] != quote {
				continue
			}
			if e > 0 && s[e-1] == '\\' {
				continue
			}
			k := e + 1
			for k < len(s) && isPHPSpace(s[k]) {
				k++
			}
			if k < len(s) && s[k] == ')' {
				return s[pos:e], k + 1, true
			}
		} else {
			k := e
			for k < len(s) && isPHPSpace(s[k]) {
				k++
			}
			if k < len(s) && s[k] == ')' {
				return s[pos:e], k + 1, true
			}
		}
	}
	return "", 0, false
}

// matchCSSURLFn finds PATTERN_CSS_URL_FN in s (leftmost).
func matchCSSURLFn(s string) (value string, quote byte, ok bool) {
	for i := 0; i < len(s); {
		j := strings.Index(strings.ToLower(s[i:]), "url(")
		if j < 0 {
			return "", 0, false
		}
		if v, q, _, ok := matchCSSURLFnAt(s, i+j); ok {
			return v, q, true
		}
		i = i + j + 1
	}
	return "", 0, false
}
