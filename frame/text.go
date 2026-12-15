// This file ports FrameReflower/Text::pre_process_text (text-transform and
// white-space collapse) and its Helpers: Helpers::mb_ucwords. PHP runs this at
// reflow (M9 calls PreProcessText); it does not run at frame construction.

package frame

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/onpaysb/dompdf-go/style"
)

// PreProcessText is FrameReflower\Text::pre_process_text: apply text transform
// and white-space collapse according to style.
func PreProcessText(st *style.Style, text string) string {
	// Handle text transform
	switch displayOf(st, "text_transform") {
	case "capitalize":
		text = MbUcwords(text)
	case "uppercase":
		text = mbConvertCase(text, true)
	case "lowercase":
		text = mbConvertCase(text, false)
	}

	// Handle white-space collapse
	switch displayOf(st, "white_space") {
	case "pre-line":
		// Collapse white space except for line breaks
		text = collapseWhitespace(text, true)
	case "pre", "pre-wrap":
	default:
		// includes "normal" and "nowrap"
		text = collapseWhitespace(text, false)
	}

	return text
}

// collapseWhitespace replaces every maximal run of whitespace with a single
// space: preg_replace of Text::$_whitespace_pattern (or the pre-line variant
// keeping newlines) with " ". The runs are the PCRE \s set under /u (the
// Unicode White Space set) minus \xA0, U+202F and U+2007 (minus \n for
// pre-line).
func collapseWhitespace(text string, keepNewlines bool) string {
	var b strings.Builder
	b.Grow(len(text))
	inRun := false
	for _, r := range text {
		if isPatternSpace(r, keepNewlines) {
			if !inRun {
				b.WriteByte(' ')
				inRun = true
			}
			continue
		}
		inRun = false
		b.WriteRune(r)
	}
	return b.String()
}

// isPatternSpace is [^\S\xA0\x{202F}\x{2007}...]: a PCRE \s character under /u
// except the excluded ones.
func isPatternSpace(r rune, keepNewlines bool) bool {
	if keepNewlines && r == '\n' {
		return false
	}
	switch r {
	case '\u00A0', '\u202F', '\u2007': // nbsp, narrow nbsp, figure space
		return false
	}
	return isPCRESpace(r)
}

// isPCRESpace reports whether PCRE's \s matches the character under /u (the
// Unicode White Space set, U+180E included as this PCRE build has it).
func isPCRESpace(r rune) bool {
	switch {
	case r == ' ' || (r >= '\t' && r <= '\r') || r == '\u0085' || r == '\u00A0':
		return true
	case r == '\u1680' || (r >= '\u2000' && r <= '\u200A') ||
		r == '\u2028' || r == '\u2029' || r == '\u202F' || r == '\u205F' ||
		r == '\u3000' || r == '\u180E':
		return true
	}
	return false
}

// mbConvertCase is mb_convert_case($text, MB_CASE_UPPER|MB_CASE_LOWER, "UTF-8"):
// Unicode full case mapping (ß to SS, İ to i + combining dot above).
func mbConvertCase(text string, upper bool) string {
	if upper {
		return cases.Upper(language.Und).String(text)
	}
	return cases.Lower(language.Und).String(text)
}

// MbUcwords is Helpers::mb_ucwords: upper-case the first letter and the letters
// after the separator characters of dompdf's list.
func MbUcwords(str string) string {
	runes := []rune(str)
	maxLen := len(runes)
	if maxLen == 1 {
		return mbConvertCase(str, true)
	}

	out := []rune(mbConvertCase(string(runes[:1]), true))
	out = append(out, runes[1:]...)

	for _, sep := range []rune{' ', '.', ',', '!', '?', '-', '+'} {
		pos := 0
		for {
			// mb_strpos($str, $s, $pos)
			found := -1
			for i := pos; i < len(out); i++ {
				if out[i] == sep {
					found = i
					break
				}
			}
			if found < 0 {
				break
			}
			pos = found + 1
			// Nothing to do if the separator is the last char of the string
			if pos < maxLen {
				var upper []rune
				if pos+1 < maxLen {
					upper = []rune(mbConvertCase(string(out[pos:pos+1]), true))
					out = append(append(out[:pos:pos], upper...), out[pos+1:]...)
				} else {
					// The char we want to upper is the last char, so there is
					// nothing to append behind (PHP drops any tail here, which
					// can only happen when an earlier mapping grew the string)
					upper = []rune(mbConvertCase(string(out[pos:pos+1]), true))
					out = append(out[:pos:pos], upper...)
				}
			}
		}
	}

	return string(out)
}
