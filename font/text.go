package font

// TextWidth calculates text size, in points, as FontMetrics::getTextWidth: it delegates to the
// canvas and caches short strings per (font, size, word spacing, char spacing).
func (m *Metrics) TextWidth(text, font string, size, wordSpacing, charSpacing float64) float64 {
	if text == "" {
		return 0
	}

	// PHP caches only strings up to 50 bytes (!isset($text[50]))
	useCache := len(text) <= 50

	key := textKey{font: font, size: size, wordSpacing: wordSpacing, charSpacing: charSpacing}
	if useCache {
		if v, ok := m.textCache[key][text]; ok {
			return v
		}
	}

	width := m.canvas.TextWidth(text, font, size, wordSpacing, charSpacing)

	if useCache {
		t, ok := m.textCache[key]
		if !ok {
			t = map[string]float64{}
			m.textCache[key] = t
		}
		t[text] = width
	}

	return width
}

// FontHeight calculates font height, in points, as FontMetrics::getFontHeight (the canvas scales
// Cpdf's font height by font_height_ratio).
func (m *Metrics) FontHeight(font string, size float64) float64 {
	return m.canvas.FontHeight(font, size)
}

// FontBaseline calculates font baseline, in points, as FontMetrics::getFontBaseline (the font
// height without the font_height_ratio scaling).
func (m *Metrics) FontBaseline(font string, size float64) float64 {
	return m.canvas.FontBaseline(font, size)
}

// Mapping is one mapTextToFonts run: the font the run's first printable character maps to (nil when
// no font supports it), the character indexes it covers, and its text when requested.
type Mapping struct {
	Start  int
	Font   *string
	Length int
	Text   string
}

// MapTextToFonts maps substrings of text against the provided font list, as
// FontMetrics::mapTextToFonts. As there, the last run keeps length 0 (its text is empty), and a
// count > 0 stops after the given number of runs, at the first change of font.
func (m *Metrics) MapTextToFonts(text string, fontFamilies []string, subtype string, count int, returnSubstring bool) []Mapping {
	charMapping := []Mapping{}
	var fonts []string

	for _, family := range fontFamilies {
		font := m.Font(&family, subtype)
		if font != nil {
			fonts = append(fonts, *font)
		}
	}

	charArray := []rune(text)
	startIndex := 0
	charIndex := -1
	mappingIndex := map[int]int{} // PHP keys $char_mapping by start index; entries stay in insertion order
	for charIndex+1 < len(charArray) {
		charIndex++
		char := charArray[charIndex]

		if char < 0x20 || char == 0x7F {
			// non-printable, moving on
			continue
		}
		var mappedFont *string
		for i := range fonts {
			if m.canvas.FontSupportsChar(fonts[i], string(char)) {
				mappedFont = &fonts[i]
				break
			}
		}

		if _, ok := mappingIndex[startIndex]; !ok {
			mappingIndex[startIndex] = len(charMapping)
			charMapping = append(charMapping, Mapping{Start: startIndex, Font: mappedFont, Length: 0})
		}

		entry := &charMapping[mappingIndex[startIndex]]
		sameFont := (mappedFont == nil && entry.Font == nil) ||
			(mappedFont != nil && entry.Font != nil && *mappedFont == *entry.Font)
		if !sameFont {
			entry.Length = charIndex - startIndex
			if count > 0 && len(charMapping) == count {
				break
			}
			startIndex = charIndex
			mappingIndex[startIndex] = len(charMapping)
			charMapping = append(charMapping, Mapping{Start: startIndex, Font: mappedFont, Length: 0})
		}
	}

	if returnSubstring {
		for i := range charMapping {
			info := &charMapping[i]
			if info.Start >= len(charArray) {
				continue
			}
			info.Text = string(charArray[info.Start : info.Start+info.Length])
		}
	}

	return charMapping
}
