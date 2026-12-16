package pdf

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var nowDate = func() string { return time.Now().Format("20060102") }

// utf8toCodePoints decodes UTF-8 as Cpdf::utf8toCodePointsArray: invalid sequences and surrogates become
// U+FFFD, and a truncated sequence at the end is dropped.
func utf8toCodePoints(text string, out []int) []int {
	var acc, numbytes, have int
	numbytes = 1
	for i := 0; i < len(text); i++ {
		c := int(text[i])
		if have == 0 {
			switch {
			case c <= 0x7F:
				out = append(out, c)
				numbytes = 1
			case c>>5 == 0x06:
				acc, have, numbytes = (c-0xC0)<<6, 1, 2
			case c>>4 == 0x0E:
				acc, have, numbytes = (c-0xE0)<<12, 1, 3
			case c>>3 == 0x1E:
				acc, have, numbytes = (c-0xF0)<<18, 1, 4
			default:
				out = append(out, 0xFFFD)
				have, numbytes = 0, 1
			}
		} else if c>>6 == 0x02 {
			have++
			acc += (c - 0x80) << ((numbytes - have) * 6)
			if have == numbytes {
				if acc >= 0xD800 && acc <= 0xDFFF || acc >= 0x10FFFF {
					out = append(out, 0xFFFD)
				} else {
					out = append(out, acc)
				}
				have, numbytes = 0, 1
			}
		} else {
			out = append(out, 0xFFFD)
			have, numbytes = 0, 1
		}
	}
	return out
}

// utf8toUTF16BE converts as Cpdf::utf8toUtf16BE, with a byte order mark when bom is set.
func utf8toUTF16BE(text string, bom bool) []byte {
	out := make([]byte, 0, 2+2*len(text))
	if bom {
		out = append(out, 0xFE, 0xFF)
	}
	for _, c := range utf8toCodePoints(text, nil) {
		switch {
		case c == 0xFFFD:
			out = append(out, 0xFF, 0xFD)
		case c < 0x10000:
			out = append(out, byte(c>>8), byte(c))
		default:
			c -= 0x10000
			w1 := 0xD800 | (c >> 0x10)
			w2 := 0xDC00 | (c & 0x3FF)
			out = append(out, byte(w1>>8), byte(w1), byte(w2>>8), byte(w2))
		}
	}
	return out
}

// cp1252High maps code points to Windows-1252 bytes 0x80 to 0x9F.
var cp1252High = map[rune]byte{
	0x20AC: 0x80, 0x201A: 0x82, 0x0192: 0x83, 0x201E: 0x84, 0x2026: 0x85, 0x2020: 0x86, 0x2021: 0x87,
	0x02C6: 0x88, 0x2030: 0x89, 0x0160: 0x8A, 0x2039: 0x8B, 0x0152: 0x8C, 0x017D: 0x8E, 0x2018: 0x91,
	0x2019: 0x92, 0x201C: 0x93, 0x201D: 0x94, 0x2022: 0x95, 0x2013: 0x96, 0x2014: 0x97, 0x02DC: 0x98,
	0x2122: 0x99, 0x0161: 0x9A, 0x203A: 0x9B, 0x0153: 0x9C, 0x017E: 0x9E, 0x0178: 0x9F,
}

// cp1252Undefined are the Windows-1252 bytes mbstring maps straight to the same code points.
var cp1252Undefined = map[rune]bool{0x81: true, 0x8D: true, 0x8F: true, 0x90: true, 0x9D: true}

// toWindows1252 converts UTF-8 as mb_convert_encoding($text, 'Windows-1252', 'UTF-8'): characters outside the
// code page and invalid bytes become "?".
func toWindows1252(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	b := make([]byte, 0, len(s))
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		switch {
		case r == utf8.RuneError && size <= 1:
			b = append(b, '?')
		case r < 0x80 || r >= 0xA0 && r <= 0xFF || cp1252Undefined[r]:
			b = append(b, byte(r))
		default:
			if c, ok := cp1252High[r]; ok {
				b = append(b, c)
			} else {
				b = append(b, '?')
			}
		}
	}
	return string(b)
}

// InWindows1252 reports whether the core fonts, which are used in that encoding, can show the text.
func InWindows1252(s string) bool {
	for _, r := range s {
		if _, ok := cp1252High[r]; r >= 0x80 && (r < 0xA0 || r > 0xFF) && !ok {
			return false
		}
	}
	return true
}

var pdfEscaper = strings.NewReplacer(")", `\)`, "(", `\(`, `\`, `\\`, "\r", `\r`)

// filterText converts text for a PDF string as Cpdf::filterText: to the current font's encoding when
// convert is set, to UTF-16BE when only bom is set, then escaped.
func (c *Cpdf) filterText(text string, bom, convert bool) string {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}
	if convert {
		if f, ok := c.fonts[c.currentFont]; ok && f.IsUnicode {
			text = string(utf8toUTF16BE(text, bom))
		} else {
			text = toWindows1252(text)
		}
	} else if bom {
		text = string(utf8toUTF16BE(text, bom))
	}
	return pdfEscaper.Replace(text)
}

// AddText writes text at (x, y) in the current font, as Cpdf::addText.
func (c *Cpdf) AddText(x, y, size float64, text string, angle, wordSpaceAdjust, charSpaceAdjust float64) {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}
	if strings.ContainsAny(text, "\r\n") {
		text = strings.NewReplacer("\r", "", "\n", "").Replace(text)
	}
	if angle == 0 {
		c.addNums("\nBT ", " Td", x, y)
	} else {
		a := deg2rad(angle)
		c.addNums("\nBT ", " Tm", math.Cos(a), -math.Sin(a), math.Sin(a), math.Cos(a), x, y)
	}
	if wordSpaceAdjust != 0 {
		c.addNums(" ", " Tw", wordSpaceAdjust)
	}
	if charSpaceAdjust != 0 {
		c.addNums(" ", " Tc", charSpaceAdjust)
	}
	if len(text) > 0 {
		placeText := c.filterText(text, false, true)
		if c.fonts[c.currentFont].IsUnicode && wordSpaceAdjust != 0 {
			spaceScale := 1000 / size
			adj := appendPHPFloat(nil, -math.Round(spaceScale*wordSpaceAdjust))
			placeText = strings.ReplaceAll(placeText, "\x00\x20", "\x00\x20)\x00\x20"+string(adj)+"\x00\x20(")
		}
		b := c.contents.c
		b = append(b, " /F"...)
		b = strconv.AppendInt(b, int64(c.currentFontNum), 10)
		b = append(b, ' ')
		b = appendF(b, size, 1)
		b = append(b, " Tf "...)
		b = append(b, " [("...)
		b = append(b, placeText...)
		b = append(b, ")] TJ"...)
		c.contents.c = b
	}
	if wordSpaceAdjust != 0 {
		c.addContent(" 0.000 Tw")
	}
	if charSpaceAdjust != 0 {
		c.addContent(" 0.000 Tc")
	}
	c.addContent(" ET")

	if c.fonts[c.currentFont].isSubsetting {
		c.registerText(c.currentFont, text)
	}
}

func (c *Cpdf) registerText(font, text string) {
	if !c.isUnicode || coreFonts[strings.ToLower(phpBasename(font))] {
		return
	}
	subset, ok := c.stringSubsets[font]
	if !ok {
		subset = []int{0xFFFD, 0xFFFE, 0xFFFF}
	}
	seen := make(map[int]bool, len(subset))
	for _, cp := range subset {
		seen[cp] = true
	}
	for _, cp := range utf8toCodePoints(text, nil) {
		if !seen[cp] {
			seen[cp] = true
			subset = append(subset, cp)
		}
	}
	c.stringSubsets[font] = subset
}

// stripControls removes C0 controls and DEL, as preg_replace('/[\x00-\x1F\x7F]/u', ”, $text); invalid UTF-8
// makes preg_replace fail, which leaves no text.
func stripControls(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7F || s[i] >= 0x80 {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	if !utf8.ValidString(s) {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F {
			return -1
		}
		return r
	}, s)
}

// TextWidth returns the width of text in the current font, as Cpdf::getTextWidth.
func (c *Cpdf) TextWidth(size float64, text string, wordSpacing, charSpacing float64) float64 {
	if c.numFonts == 0 {
		c.SelectFont(c.DefaultFont, true, true)
	}
	text = stripControls(text)
	var w float64
	font := c.fonts[c.currentFont]
	spaceScale := 1000 / 1.0
	if size > 0 {
		spaceScale = 1000 / size
	}

	charWidth := func(ch int) float64 {
		if v, ok := font.Width(ch); ok {
			return v
		}
		if v, ok := font.Width(0xFFFD); ok {
			return v
		}
		v, _ := font.Width(0x20)
		return v
	}

	if font.IsUnicode {
		var buf [256]int
		cps := utf8toCodePoints(text, buf[:0])
		for _, ch := range cps {
			w += charWidth(ch)
			if wordSpacing != 0 && font.codeToName[ch] == "space" {
				w += wordSpacing * spaceScale
			}
		}
		if charSpacing != 0 {
			w += charSpacing * spaceScale * float64(len(cps))
		}
	} else {
		if c.isUnicode {
			text = toWindows1252(text)
		}
		for i := 0; i < len(text); i++ {
			ch := int(text[i])
			w += charWidth(ch)
			if wordSpacing != 0 && font.codeToName[ch] == "space" {
				w += wordSpacing * spaceScale
			}
		}
		if charSpacing != 0 {
			w += charSpacing * spaceScale * float64(len(text))
		}
	}
	c.currentFont = c.currentBaseFont
	c.currentFontNum = c.fonts[c.currentFont].FontNum
	return w * size / 1000
}
