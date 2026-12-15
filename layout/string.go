// PHP string helpers of the text reflow: the preg_split patterns of
// FrameReflower/Text.php (PCRE leftmost-first semantics) and mb_* character
// operations.

package layout

import (
	"strings"

	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/style"
)

// framePreProcessText is FrameReflower\Text::pre_process_text.
func framePreProcessText(st *style.Style, text string) string {
	return frame.PreProcessText(st, text)
}

// mbStrlen is mb_strlen($s, "UTF-8").
func mbStrlen(s string) int {
	return len([]rune(s))
}

// mbSubstr is mb_substr($s, $start, $length, "UTF-8") with the negative-index
// handling used by the reflow ($length omitted is the rest of the string).
func mbSubstr(s string, start, length int) string {
	r := []rune(s)
	n := len(r)
	if start < 0 {
		start += n
	}
	if start < 0 {
		start = 0
	}
	if start > n {
		return ""
	}
	end := n
	if length >= 0 {
		end = start + length
		if end > n {
			end = n
		}
	}
	if end < start {
		return ""
	}
	return string(r[start:end])
}

// mbSubstrLast is mb_substr($s, -1, null, "UTF-8"): the last character.
func mbSubstrLast(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[len(r)-1])
}

// mbStrpos is mb_strpos($s, $needle, 0, "UTF-8") in characters (-1 when not
// found).
func mbStrpos(s, needle string) int {
	i := strings.Index(s, needle)
	if i < 0 {
		return -1
	}
	return len([]rune(s[:i]))
}

// rtrimSpace is rtrim($text, " ").
func rtrimSpace(s string) string {
	i := len(s)
	for i > 0 && s[i-1] == ' ' {
		i--
	}
	return s[:i]
}

// trimPHP is PHP's trim() with the default character list " \t\n\r\0\x0B".
func trimPHP(s string) string {
	const cutset = " \t\n\r\x00\x0B"
	i := 0
	j := len(s)
	for i < j && strings.ContainsRune(cutset, rune(s[i])) {
		i++
	}
	for j > i && strings.ContainsRune(cutset, rune(s[j-1])) {
		j--
	}
	return s[i:j]
}

// isPatternSpaceClass1 is the first alternative class of
// Text::$_wordbreak_pattern: [^\S\xA0\x{202F}\x{2007}\n] (PCRE \s under /u,
// minus nbsp, narrow nbsp and figure space, minus \n).
func isPatternSpaceClass1(r rune) bool {
	if r == '\n' {
		return false
	}
	return isPatternSpaceNoNbsp(r)
}

// isPatternSpace reports whether PCRE's \s matches the character under /u
// (the Unicode White Space set, U+180E included as this PCRE build has it),
// as in frame/text.go.
func isPatternSpace(r rune) bool {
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

// isPatternSpaceNoNbsp is [^\S\xA0\x{202F}\x{2007}]: isPatternSpace minus
// nbsp, narrow nbsp and figure space.
func isPatternSpaceNoNbsp(r rune) bool {
	switch r {
	case '\u00A0', '\u202F', '\u2007':
		return false
	}
	return isPatternSpace(r)
}

// wordbreakSplit splits like preg_split(Text::$_wordbreak_pattern, $text, -1,
// PREG_SPLIT_DELIM_CAPTURE): chunks at even indexes and matched delimiters at
// odd ones, with trailing empty chunks kept.
func wordbreakSplit(text string) []string {
	return pregSplit(text, func(runes []rune, i int) int {
		// [^\S\xA0\x{202F}\x{2007}\n]+ (greedy)
		if isPatternSpaceClass1(runes[i]) {
			j := i
			for j < len(runes) && isPatternSpaceClass1(runes[j]) {
				j++
			}
			return j - i
		}
		// \R
		if n := matchR(runes, i); n > 0 {
			return n
		}
		// \-+
		if runes[i] == '-' {
			j := i
			for j < len(runes) && runes[j] == '-' {
				j++
			}
			return j - i
		}
		// \xAD+
		if runes[i] == '\u00AD' {
			j := i
			for j < len(runes) && runes[j] == '\u00AD' {
				j++
			}
			return j - i
		}
		return -1
	})
}

// whitespaceSplit splits like preg_split(Text::$_whitespace_pattern, $text):
// on runs of [^\S\xA0\x{202F}\x{2007}] (including \n), delimiters removed.
func whitespaceSplit(text string) []string {
	parts := pregSplit(text, func(runes []rune, i int) int {
		if isPatternSpaceNoNbsp(runes[i]) {
			j := i
			for j < len(runes) && isPatternSpaceNoNbsp(runes[j]) {
				j++
			}
			return j - i
		}
		return -1
	})
	// preg_split without DELIM_CAPTURE keeps only the chunks
	out := make([]string, 0, (len(parts)+1)/2)
	for i := 0; i < len(parts); i += 2 {
		out = append(out, parts[i])
	}
	return out
}

// newlineSplit splits like preg_split("/\R/u", $text): on newline sequences,
// delimiters removed.
func newlineSplit(text string) []string {
	parts := pregSplit(text, func(runes []rune, i int) int {
		return matchR(runes, i)
	})
	out := make([]string, 0, (len(parts)+1)/2)
	for i := 0; i < len(parts); i += 2 {
		out = append(out, parts[i])
	}
	return out
}

// matchR matches \R at runes[i]: the \r\n pair or any single newline.
func matchR(runes []rune, i int) int {
	switch runes[i] {
	case '\r':
		if i+1 < len(runes) && runes[i+1] == '\n' {
			return 2
		}
		return 1
	case '\n', '\v', '\f', '\u0085', '\u2028', '\u2029':
		return 1
	}
	return -1
}

// pregSplit runs preg_split with PREG_SPLIT_DELIM_CAPTURE semantics: match
// returns the delimiter length at the position, or -1 for no match. Chunks
// and delimiters alternate, empty trailing chunks included, as PHP does.
func pregSplit(text string, match func(runes []rune, i int) int) []string {
	runes := []rune(text)
	out := []string{}
	start := 0
	i := 0
	for i < len(runes) {
		if n := match(runes, i); n > 0 {
			out = append(out, string(runes[start:i]), string(runes[i:i+n]))
			i += n
			start = i
			continue
		}
		i++
	}
	out = append(out, string(runes[start:]))
	return out
}
