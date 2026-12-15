// This file ports FrameReflower/Text.php (text reflow: pre_process_text usage,
// word splitting, white-space modes, soft hyphens, text breaking and min/max
// width measurement) and FrameDecorator/Text.php's text operations.

package layout

import (
	"strings"

	"github.com/onpaysb/dompdf-go/frame"
)

// softHyphen is Text::SOFT_HYPHEN.
const softHyphen = "\u00AD"

// textReflow is FrameReflower\Text::reflow.
func (c *Context) textReflow(f int32, block BlockFrame) {
	_ = c.frame(f).Root
	c.checkForcedPageBreak(f)

	if c.isFull() {
		return
	}

	style := c.styleOf(f)

	// Handle text transform and white space
	c.setText(f, framePreProcessText(style, c.getText(f)))

	// map text to fonts based on supported Unicode range
	c.applyFontMapping(f)
	text := c.getText(f)

	// Determine the text height
	size := phpFloat(stGet(style, "font_size"))
	font := strProp(style, "font_family")
	fontHeight := c.Metrics.FontHeight(font, size)
	setAny(style, "height", fontHeight)

	if block < 0 {
		return
	}

	addLine, isNil := c.layoutLine(f, block)
	if isNil {
		return
	}

	c.position(f)

	// Skip wrapped white space between block-level elements in case white
	// space is collapsed
	text = c.getText(f)
	if text == "" && c.marginWidth(f) == 0.0 {
		return
	}

	line := c.addFrameToLine(block, f)
	trimmed := trimPHP(text)

	// Split the text into words (used to determine spacing between
	// words on justified lines)
	if trimmed != "" {
		words := whitespaceSplit(trimmed)
		line.wc += len(words)
	}

	if addLine {
		c.addLine(block, false)
	}
}

// layoutLine is FrameReflower\Text::layout_line. The second result is PHP's
// null return (stop the reflow).
func (c *Context) layoutLine(f int32, block BlockFrame) (addLine bool, isNil bool) {
	style := c.styleOf(f)
	currentLine := c.lineBox(block)
	text := c.getText(f)

	// Trim leading white space if this is the first text on the line
	if currentLine.isEmpty() && !c.frame(f).IsPre() {
		text = ltrimSpace(text)
	}

	if text == "" {
		c.setText(f, "")
		setAny(style, "width", 0.0)
		return false, false
	}

	// Determine the next line break
	// http://www.w3.org/TR/CSS21/text.html#propdef-white-space
	whiteSpace := strProp(style, "white_space")
	nowrap := whiteSpace == "nowrap" || whiteSpace == "pre"

	var split int
	var splitFalse bool
	addLine = false

	switch whiteSpace {
	case "pre", "pre-line", "pre-wrap":
		hardSplit, hardFalse := newlineBreak(text)
		firstLine := text
		if !hardFalse {
			firstLine = mbSubstr(text, 0, hardSplit)
		}
		softSplit, softFalse := c.lineBreak(f, firstLine, block, nowrap)

		split, splitFalse = hardSplit, hardFalse
		if !softFalse {
			split, splitFalse = softSplit, false
		}
		addLine = !hardFalse

	default: // includes "normal" and "nowrap"
		split, splitFalse = c.lineBreak(f, text, block, nowrap)
	}

	if !splitFalse && split == 0 {
		// Make sure to move text when floating frames leave no space to
		// place anything onto the line
		// TODO: Would probably be better to move just below the current
		// floating frame instead of trying to place text in line-height
		// increments
		if currentLine.h == 0.0 {
			// Line height might be 0
			h := c.marginHeight(f)
			if h < 1.0 {
				h = 1.0
			}
			c.maximizeLineHeight(block, h, f)
		}

		// Break line and repeat layout
		c.addLine(block, false)

		// Find the appropriate inline ancestor to split
		child := f
		p := c.parentOf(child)
		for p >= 0 && c.frame(p).Decorator == frame.DecoratorInline && c.frame(child).PrevSibling < 0 {
			child = p
			p = c.parentOf(p)
		}

		if p >= 0 && c.frame(p).Decorator == frame.DecoratorInline {
			// Split parent and stop current reflow. Reflow continues
			// via child-reflow loop of split parent
			c.inlineSplit(p, child)
			return false, true
		}

		return c.layoutLine(f, block)
	}

	// Final split point is determined
	if !splitFalse && split < mbStrlen(text) {
		// Split the line
		c.setText(f, text)
		c.splitText(f, split, true)
		addLine = true

		// Remove inner soft hyphens
		t := c.getText(f)
		shyPosition := mbStrpos(t, softHyphen)
		if shyPosition >= 0 && shyPosition < mbStrlen(t)-1 {
			t = strings.ReplaceAll(mbSubstr(t, 0, mbStrlen(t)-1), softHyphen, "") + mbSubstrLast(t)
			c.setText(f, t)
		}
	} else {
		// No split required
		// Remove soft hyphens
		text = strings.ReplaceAll(text, softHyphen, "")
		c.setText(f, text)
	}

	// Set our new width
	c.textRecalculateWidth(f)

	return addLine, false
}

// lineBreak is FrameReflower\Text::line_break: the character offset to break
// the text at, or false when the text fits.
func (c *Context) lineBreak(f int32, text string, block BlockFrame, nowrap bool) (int, bool) {
	frame := c.frame(f)
	style := frame.Style
	font := strProp(style, "font_family")
	size := phpFloat(stGet(style, "font_size"))
	wordSpacing := phpFloat(stGet(style, "word_spacing"))
	letterSpacing := phpFloat(stGet(style, "letter_spacing"))

	// Determine the available width
	currentLine := c.lineBox(block)
	lineWidth := mustContaining(f, 2, c)
	currentLineWidth := currentLine.left + currentLine.w + currentLine.right
	availableWidth := lineWidth - currentLineWidth

	// Determine the frame width including margin, padding & border
	visibleText := strings.ReplaceAll(text, softHyphen, "")
	textWidth := c.Metrics.TextWidth(visibleText, font, size, wordSpacing, letterSpacing)
	mbpWidth := phpFloat(style.LengthInPt([]any{
		stGet(style, "margin_left"),
		stGet(style, "border_left_width"),
		stGet(style, "padding_left"),
		stGet(style, "padding_right"),
		stGet(style, "border_right_width"),
		stGet(style, "margin_right"),
	}, &lineWidth))
	frameWidth := textWidth + mbpWidth

	if lengthLessOrEqual(frameWidth, availableWidth) {
		return 0, true
	}

	forceFirst := currentLine.left == 0 &&
		currentLine.right == 0 &&
		currentLine.isEmpty()

	if nowrap {
		if forceFirst {
			return 0, true
		}
		return 0, false
	}

	// Split the text into words
	words := wordbreakSplit(text)
	wc := len(words)

	// Determine the split point
	width := 0.0
	str := ""

	spaceWidth := c.Metrics.TextWidth(" ", font, size, wordSpacing, letterSpacing)
	shyWidth := c.Metrics.TextWidth(softHyphen, font, size, 0, 0)

	sep := ""
	word := ""
	// @todo support <wbr>
	for i := 0; i < wc; i += 2 {
		// Allow trailing white space to overflow. White space is always
		// collapsed to the standard space character currently, so only
		// handle that for now
		sep = ""
		if i+1 < wc {
			sep = words[i+1]
		}
		word = words[i]
		if sep != " " {
			word = words[i] + sep
		}
		wordWidth := c.Metrics.TextWidth(word, font, size, wordSpacing, letterSpacing)
		usedWidth := width + wordWidth + mbpWidth

		if usedWidth > 0 && lengthGreater(usedWidth, availableWidth) {
			// If the previous split happened by soft hyphen, we have to
			// append its width again because the last hyphen of a line
			// won't be removed
			if i-1 >= 0 && i-1 < wc && softHyphen == words[i-1] {
				width += shyWidth
			}
			break
		}

		// If the word is splitted by soft hyphen, but no line break is needed
		// we have to reduce the width. But the str is not modified, otherwise
		// the wrong offset is calculated at the end of this method.
		if sep == softHyphen {
			width += wordWidth - shyWidth
			str += word
		} else if sep == " " {
			width += wordWidth + spaceWidth
			str += word + sep
		} else {
			width += wordWidth
			str += word
		}
	}

	// The first word has overflowed. Force it onto the line, or as many
	// characters as fit if breaking words is allowed
	if forceFirst && width == 0.0 {
		if sep == " " {
			word += sep
		}

		// https://www.w3.org/TR/css-text-3/#overflow-wrap-property
		wrap := strProp(style, "overflow_wrap")
		breakWord := wrap == "anywhere" || wrap == "break-word"

		if breakWord {
			s := ""
			wordRunes := []rune(word)
			lenW := len(wordRunes)

			j := 0
			cStr := ""
			for ; j < lenW; j++ {
				cStr = string(wordRunes[j])
				w := c.Metrics.TextWidth(s+cStr, font, size, wordSpacing, letterSpacing)

				if lengthGreater(w, availableWidth) {
					break
				}

				s += cStr
			}

			// Always force the first character onto the line
			if j == 0 {
				str = s + cStr
			} else {
				str = s
			}
		} else {
			str = word
		}
	}

	offset := mbStrlen(str)
	return offset, false
}

// newlineBreak is FrameReflower\Text::newline_break.
func newlineBreak(text string) (int, bool) {
	i := strings.IndexByte(text, '\n')
	if i < 0 {
		return 0, true
	}
	return mbStrlen(text[:i]) + 1, false
}

// textTrimTrailingWs is FrameDecorator\Text::trim_trailing_ws.
func (c *Context) textTrimTrailingWs(f int32) {
	text := c.getText(f)
	if text == "" {
		return
	}
	trailing := mbSubstrLast(text)

	// White space is always collapsed to the standard space character
	// currently, so only handle that for now
	if trailing == " " {
		c.frame(f).TrailingWs = trailing
		c.setText(f, mbSubstr(text, 0, mbStrlen(text)-1))
		c.textRecalculateWidth(f)
	}
}

// textReset is FrameDecorator\Text::reset: the text spacing, mapped font and
// the trimmed trailing white space.
func (c *Context) textReset(f int32) {
	fr := c.frame(f)
	fr.TextSpacing = 0.0
	fr.MappedFont = ""

	// Restore trimmed trailing white space, as the frame will go through
	// another reflow and line breaks might be different after a split
	if fr.TrailingWs != "" {
		text := c.getText(f)
		c.setText(f, text+fr.TrailingWs)
		fr.TrailingWs = ""
	}
}

// textRecalculateWidth is FrameDecorator\Text::recalculate_width.
func (c *Context) textRecalculateWidth(f int32) float64 {
	style := c.styleOf(f)
	text := c.getText(f)
	font := strProp(style, "font_family")
	size := phpFloat(stGet(style, "font_size"))
	wordSpacing := c.frame(f).TextSpacing + phpFloat(stGet(style, "word_spacing"))
	letterSpacing := phpFloat(stGet(style, "letter_spacing"))
	textWidth := c.Metrics.TextWidth(text, font, size, wordSpacing, letterSpacing)

	setAny(style, "width", textWidth)
	return textWidth
}

// textSetSpacing is FrameDecorator\Text::set_text_spacing.
func (c *Context) textSetSpacing(f int32, spacing float64) {
	c.frame(f).TextSpacing = spacing
	c.textRecalculateWidth(f)
}

// applyFontMapping is FrameDecorator\Text::apply_font_mapping.
func (c *Context) applyFontMapping(f int32) {
	if c.frame(f).MappedFont != "" {
		return
	}

	style := c.styleOf(f)
	families := style.GetFontFamilyComputed()
	subtype := c.Metrics.Type(phpStr(stGet(style, "font_weight")) + " " + phpStr(stGet(style, "font_style")))
	charMapping := c.Metrics.MapTextToFonts(c.getText(f), families, subtype, 1, false)

	if len(charMapping) > 0 {
		if charMapping[0].Length != 0 {
			c.splitText(f, charMapping[0].Length, false)
		}
		mappedFont := charMapping[0].Font
		if mappedFont != nil {
			setAny(style, "font_family", *mappedFont)
			c.frame(f).MappedFont = *mappedFont
		}
	}
}

// textMinMaxWidth is FrameReflower\Text::get_min_max_width (uncached).
func (c *Context) textMinMaxWidth(f int32) (float64, float64) {
	style := c.styleOf(f)

	// Handle text transform and white space
	c.setText(f, framePreProcessText(style, c.getText(f)))

	// map text to fonts based on supported Unicode range
	c.applyFontMapping(f)
	text := c.getText(f)

	font := strProp(style, "font_family")
	size := phpFloat(stGet(style, "font_size"))
	wordSpacing := phpFloat(stGet(style, "word_spacing"))
	letterSpacing := phpFloat(stGet(style, "letter_spacing"))

	if !c.frame(f).IsPre() {
		// Determine whether the frame is at the start of its parent block.
		// Trim leading white space in that case
		child := f
		p := c.parentOf(f)
		for p >= 0 && !c.frame(p).IsBlock() && c.frame(child).PrevSibling < 0 {
			child = p
			p = c.parentOf(p)
		}

		if c.frame(child).PrevSibling < 0 {
			text = ltrimSpace(text)
		}

		// Determine whether the frame is at the end of its parent block.
		// Trim trailing white space in that case
		child = f
		p = c.parentOf(f)
		for p >= 0 && !c.frame(p).IsBlock() && c.frame(child).NextSibling < 0 {
			child = p
			p = c.parentOf(p)
		}

		if c.frame(child).NextSibling < 0 {
			text = rtrimSpace(text)
		}
	}

	// Strip soft hyphens for max-line-width calculations
	visibleText := strings.ReplaceAll(text, softHyphen, "")

	// Determine minimum text width
	min := 0.0
	switch strProp(style, "white_space") {
	case "pre":
		// Find the longest line
		min = 0.0
		lines := newlineSplit(visibleText)
		for i, line := range lines {
			w := c.Metrics.TextWidth(line, font, size, wordSpacing, letterSpacing)
			if i == 0 || w > min {
				min = w
			}
		}

	case "nowrap":
		min = c.Metrics.TextWidth(visibleText, font, size, wordSpacing, letterSpacing)

	default: // includes "normal", "pre-line" and "pre-wrap"
		// The min width is the longest word or, if breaking words is
		// allowed with the `anywhere` keyword, the widest character.
		// For performance reasons, we only check the first character in
		// the latter case.
		// https://www.w3.org/TR/css-text-3/#overflow-wrap-property
		if strProp(style, "overflow_wrap") == "anywhere" {
			char := mbSubstr(visibleText, 0, 1)
			min = c.Metrics.TextWidth(char, font, size, wordSpacing, letterSpacing)
		} else {
			// Find the longest word
			words := wordbreakSplit(text)
			min = 0.0
			for i := 0; i < len(words); i += 2 {
				// Allow trailing white space to overflow. As in actual
				// layout above, only handle a single space for now
				chunk := []string{words[i]}
				if i+1 < len(words) {
					chunk = append(chunk, words[i+1])
				}
				sep := ""
				if len(chunk) > 1 {
					sep = chunk[1]
				}
				word := chunk[0]
				if sep != " " {
					word = chunk[0] + sep
				}
				w := c.Metrics.TextWidth(word, font, size, wordSpacing, letterSpacing)
				if w > min {
					min = w
				}
			}
		}
	}

	// Determine maximum text width
	max := 0.0
	switch strProp(style, "white_space") {
	case "pre-line", "pre-wrap":
		// Find the longest line
		max = 0.0
		lines := newlineSplit(visibleText)
		for i, line := range lines {
			w := c.Metrics.TextWidth(line, font, size, wordSpacing, letterSpacing)
			if i == 0 || w > max {
				max = w
			}
		}

	case "pre", "nowrap":
		max = min

	default: // includes "normal"
		max = c.Metrics.TextWidth(visibleText, font, size, wordSpacing, letterSpacing)
	}

	// Account for margins, borders, and padding
	dims := []any{
		stGet(style, "padding_left"),
		stGet(style, "padding_right"),
		stGet(style, "border_left_width"),
		stGet(style, "border_right_width"),
		stGet(style, "margin_left"),
		stGet(style, "margin_right"),
	}

	// The containing block is not defined yet, treat percentages as 0
	zero := 0.0
	delta := phpFloat(style.LengthInPt(dims, &zero))
	min += delta
	max += delta

	return min, max
}

// mustContaining returns the frame's containing block value (0 when unset).
func mustContaining(f int32, i int, c *Context) float64 {
	v, _ := c.frame(f).GetContainingBlock(i)
	return v
}
