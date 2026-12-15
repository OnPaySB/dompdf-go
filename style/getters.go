package style

import "errors"

// Used-value getters port the _get_* methods of Css/Style.php.

// getters is the _get_* dispatch table, keyed by property name. Shorthand
// getters ignore the computed argument.
var getters = map[string]func(*Style, Value) (Value, error){}

func init() {
	getters["font_family"] = getFontFamily
	getters["font_size"] = func(_ *Style, computed Value) (Value, error) {
		// Computed value may be negative when specified via `calc()`.
		// max($computed, 0.0) returns the winning argument with its type.
		f, ok := toFloat(computed)
		if !ok || f < 0 {
			return 0.0, nil
		}
		return computed, nil
	}
	getters["word_spacing"] = getWordSpacing
	getters["letter_spacing"] = getLetterSpacing
	getters["line_height"] = getLineHeight
	getters["color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, true), nil
	}
	getters["background_color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, false), nil
	}
	getters["background_image"] = func(s *Style, computed Value) (Value, error) {
		return s.resolveURL(computed, true), nil
	}
	getters["border_top_color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, false), nil
	}
	getters["border_right_color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, false), nil
	}
	getters["border_bottom_color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, false), nil
	}
	getters["border_left_color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, false), nil
	}
	getters["border_top"] = func(s *Style, _ Value) (Value, error) {
		return s.getBorderSide("top"), nil
	}
	getters["border_right"] = func(s *Style, _ Value) (Value, error) {
		return s.getBorderSide("right"), nil
	}
	getters["border_bottom"] = func(s *Style, _ Value) (Value, error) {
		return s.getBorderSide("bottom"), nil
	}
	getters["border_left"] = func(s *Style, _ Value) (Value, error) {
		return s.getBorderSide("left"), nil
	}
	getters["outline_color"] = func(s *Style, computed Value) (Value, error) {
		return s.getColorValue(computed, false), nil
	}
	getters["outline_style"] = func(_ *Style, computed Value) (Value, error) {
		if computed == "auto" {
			return "solid", nil
		}
		return computed, nil
	}
	getters["outline"] = func(s *Style, _ Value) (Value, error) {
		color := s.mustGet("outline_color")
		hex := color
		if c, ok := color.(*Color); ok {
			hex = c.Hex
		}
		return phpStringify(s.mustGet("outline_width")) + " " +
			phpStringify(s.mustGet("outline_style")) + " " +
			phpStringify(hex), nil
	}
	getters["list_style_image"] = func(s *Style, computed Value) (Value, error) {
		return s.resolveURL(computed, true), nil
	}
	getters["quotes"] = getQuotes
}

// getFontFamily is Style::_get_font_family: resolves the font family into an
// actual font file.
func getFontFamily(s *Style, computed Value) (Value, error) {
	weight := s.mustGet("font_weight")
	fontStyle := s.mustGet("font_style")
	subtype := s.cfg.FontMetrics.Type(phpStringify(weight) + " " + phpStringify(fontStyle))

	families, _ := computed.([]string)
	for _, family := range families {
		fam := family
		if font := s.cfg.FontMetrics.Font(&fam, subtype); font != nil {
			return *font, nil
		}
	}

	if font := s.cfg.FontMetrics.Font(nil, subtype); font != nil {
		return *font, nil
	}

	specified := ""
	for i, fam := range families {
		if i > 0 {
			specified += ", "
		}
		specified += fam
	}
	return nil, errors.New("Unable to find a suitable font replacement for: '" + specified + "'")
}

// getWordSpacing is Style::_get_word_spacing.
func getWordSpacing(s *Style, computed Value) (Value, error) {
	if f, ok := computed.(float64); ok {
		return f, nil
	}
	// Resolve percentage values
	fontSize := floatvalPHP(s.mustGet("font_size"))
	f := s.singleLengthInPt(phpStringify(computed), fontSize, &fontSize)
	if f == nil {
		return nil, nil
	}
	return *f, nil
}

// getLetterSpacing is Style::_get_letter_spacing.
func getLetterSpacing(s *Style, computed Value) (Value, error) {
	if f, ok := computed.(float64); ok {
		return f, nil
	}
	// Resolve percentage values
	fontSize := floatvalPHP(s.mustGet("font_size"))
	f := s.singleLengthInPt(phpStringify(computed), fontSize, &fontSize)
	if f == nil {
		return nil, nil
	}
	return *f, nil
}

// getLineHeight is Style::_get_line_height.
func getLineHeight(s *Style, computed Value) (Value, error) {
	// Lengths have been computed to float, number values to string
	if f, ok := computed.(float64); ok {
		// Computed value may be negative when specified via `calc()`
		return maxF(f, 0.0), nil
	}
	fontSize := floatvalPHP(s.mustGet("font_size"))
	factor := DefaultLineHeight
	if computed != "normal" {
		factor = floatvalPHP(computed)
	}
	return factor * fontSize, nil
}

// getColorValue is Style::get_color_value.
func (s *Style) getColorValue(computed Value, currentIsParent bool) Value {
	if computed == "currentcolor" {
		// https://www.w3.org/TR/css-color-4/#resolving-other-colors
		if currentIsParent {
			// Use the `color` value from the parent for the `color` property
			// itself
			if s.parentStyle != nil {
				return s.parentStyle.mustGet("color")
			}
			return s.MungeColor(defaultsVals["color"])
		}
		return s.mustGet("color")
	}
	v := s.MungeColor(computed)
	if v == nil {
		return "transparent"
	}
	return v
}

// getBorderSide is Style::get_border_side.
func (s *Style) getBorderSide(side string) string {
	color := s.mustGet("border_" + side + "_color")
	hex := color
	if c, ok := color.(*Color); ok {
		hex = c.Hex
	}
	return phpStringify(s.mustGet("border_"+side+"_width")) + " " +
		phpStringify(s.mustGet("border_"+side+"_style")) + " " +
		phpStringify(hex)
}

// getQuotes is Style::_get_quotes.
func getQuotes(_ *Style, computed Value) (Value, error) {
	if computed == "auto" {
		// TODO: Use typographically appropriate quotes for the current
		// language here
		return [][2]string{{`"`, `"`}, {"'", "'"}}, nil
	}
	return computed, nil
}
