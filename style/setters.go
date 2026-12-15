package style

import (
	"regexp"
	"strings"
)

// Shorthand setters port the _set_* methods of Css/Style.php. A nil or empty
// result makes set_prop skip the declaration.

var reFontSize = regexp.MustCompile(`^(xx-small|x-small|small|medium|large|x-large|xx-large|smaller|larger|` +
	reNumber + `(?:pt|px|pc|rem|em|ex|in|cm|mm|%)|0)$`)
var reFontStyle = regexp.MustCompile(`^(italic|oblique)$`)
var reFontVariant = regexp.MustCompile(`^(small-caps)$`)
var reFontWeight = regexp.MustCompile(`^(bold|bolder|lighter|` + reNumber + `)$`)
var reFontLineHeight = regexp.MustCompile(`^(normal|` + reNumber + `(?:pt|px|pc|rem|em|ex|in|cm|mm|%)?)$`)

// setQuadShorthand is Style::set_quad_shorthand.
func (s *Style) setQuadShorthand(prop, value string) map[string]Value {
	v := ParsePropertyValue(value)
	var values []string
	switch len(v) {
	case 1:
		values = []string{v[0], v[0], v[0], v[0]}
	case 2:
		values = []string{v[0], v[1], v[0], v[1]}
	case 3:
		values = []string{v[0], v[1], v[2], v[1]}
	case 4:
		values = []string{v[0], v[1], v[2], v[3]}
	default:
		return nil
	}
	out := map[string]Value{}
	for i, sub := range propsShorthand[prop] {
		out[sub] = values[i]
	}
	return out
}

// parseBorderSide is Style::parse_border_side: `width || style || color`, with
// nil for the missing components. ok is false when the declaration is invalid
// (duplicate components).
func parseBorderSide(value string, styles []string) (values [3]Value, ok bool) {
	value = strings.ToLower(value)
	components := ParsePropertyValue(value)
	var width, style, color Value
	for _, val := range components {
		if style == nil && containsString(styles, val) {
			style = val
		} else if color == nil && isColorValue(val) {
			color = val
		} else if width == nil {
			// Assume width
			width = val
		} else {
			// Duplicates are not allowed
			return [3]Value{}, false
		}
	}
	return [3]Value{width, style, color}, true
}

// setBorderSide is Style::set_border_side.
func (s *Style) setBorderSide(prop, value string) map[string]Value {
	values, ok := parseBorderSide(value, BorderStyles)
	if !ok {
		return nil
	}
	out := map[string]Value{}
	for i, sub := range propsShorthand[prop] {
		out[sub] = values[i]
	}
	return out
}

func setBackground(_ *Style, value string) map[string]Value {
	components := ParsePropertyValue(value)
	props := map[string]Value{}
	posSize := []string{}

	for _, val := range components {
		lower := strings.ToLower(val)
		switch {
		case lower == "none":
			props["background_image"] = lower
		case strings.HasPrefix(lower, "url("):
			props["background_image"] = val
		case lower == "scroll" || lower == "fixed":
			props["background_attachment"] = lower
		case lower == "repeat" || lower == "repeat-x" || lower == "repeat-y" || lower == "no-repeat":
			props["background_repeat"] = lower
		case isColorValue(lower):
			props["background_color"] = lower
		default:
			posSize = append(posSize, lower)
		}
	}

	if len(posSize) > 0 {
		// Split value list at "/"
		index := -1
		for i, v := range posSize {
			if v == "/" {
				index = i
				break
			}
		}
		var pos, size []string
		if index >= 0 {
			pos = posSize[:index]
			size = posSize[index+1:]
		} else {
			pos = posSize
		}
		props["background_position"] = strings.Join(pos, " ")
		if len(size) > 0 {
			props["background_size"] = strings.Join(size, " ")
		}
	}
	return props
}

func setFont(_ *Style, value string) map[string]Value {
	value = strings.ToLower(value)
	components := ParsePropertyValue(value)
	props := map[string]Value{}

	// Find index of font-size to split the component list
	sizeIndex := -1
	for i, val := range components {
		if reFontSize.MatchString(val) {
			sizeIndex = i
			props["font_size"] = val
			break
		}
	}

	// `font-size` is mandatory
	if sizeIndex < 0 {
		return nil
	}

	// `font-style`, `font-variant`, `font-weight` in any order
	styleVariantWeight := components[:sizeIndex]
	if len(styleVariantWeight) > 3 {
		return nil
	}
	for _, val := range styleVariantWeight {
		if val == "normal" {
			// Ignore any `normal` value, as it is valid and the initial value
			// for all three properties
		} else if _, ok := props["font_style"]; !ok && reFontStyle.MatchString(val) {
			props["font_style"] = val
		} else if _, ok := props["font_variant"]; !ok && reFontVariant.MatchString(val) {
			props["font_variant"] = val
		} else if _, ok := props["font_weight"]; !ok && reFontWeight.MatchString(val) {
			props["font_weight"] = val
		} else {
			// Duplicates and other values disallowed here
			return nil
		}
	}

	// Optional slash + `line-height` followed by mandatory `font-family`
	lineFamily := components[sizeIndex+1:]
	hasLineHeight := len(lineFamily) != 0 && lineFamily[0] == "/"
	var lineHeight []string
	if hasLineHeight {
		if len(lineFamily) > 1 {
			lineHeight = lineFamily[1:2]
		} else {
			lineHeight = []string{}
		}
	}
	var fontFamily []string
	if hasLineHeight {
		if len(lineFamily) > 2 {
			fontFamily = lineFamily[2:]
		} else {
			fontFamily = []string{}
		}
	} else {
		fontFamily = lineFamily
	}

	// Missing `font-family` or `line-height` after slash
	if len(fontFamily) == 0 || (hasLineHeight && (len(lineHeight) == 0 || !reFontLineHeight.MatchString(lineHeight[0]))) {
		return nil
	}

	if hasLineHeight {
		props["line_height"] = lineHeight[0]
	}
	props["font_family"] = strings.Join(fontFamily, "")
	return props
}

func setListStyle(_ *Style, value string) map[string]Value {
	components := ParsePropertyValue(value)
	none := 0
	var position, image, typ Value

	for _, val := range components {
		lower := strings.ToLower(val)
		switch {
		// `none` can occur max 2 times (for image and type each)
		case none < 2 && lower == "none":
			none++
		case position == nil && (lower == "inside" || lower == "outside"):
			position = lower
		case image == nil && strings.HasPrefix(lower, "url("):
			image = val
		case typ == nil:
			typ = val
		default:
			// Duplicates are not allowed
			return nil
		}
	}

	// From the spec: Using a value of `none` in the shorthand is potentially
	// ambiguous ... To resolve this ambiguity, a value of `none` in the
	// shorthand must be applied to whichever of the two properties aren't
	// otherwise set by the shorthand.
	if none == 2 {
		if image != nil || typ != nil {
			return nil
		}
		image = "none"
		typ = "none"
	} else if none == 1 {
		if image != nil && typ != nil {
			return nil
		}
		if image == nil {
			image = "none"
		}
		if typ == nil {
			typ = "none"
		}
	}

	return map[string]Value{
		"list_style_position": position,
		"list_style_image":    image,
		"list_style_type":     typ,
	}
}

func setBorder(s *Style, value string) map[string]Value {
	values, ok := parseBorderSide(value, BorderStyles)
	if !ok {
		return nil
	}
	out := map[string]Value{}
	for _, prop := range []string{"border_top", "border_right", "border_bottom", "border_left"} {
		for i, sub := range propsShorthand[prop] {
			out[sub] = values[i]
		}
	}
	return out
}

func setOutline(s *Style, value string) map[string]Value {
	values, ok := parseBorderSide(value, outlineStyles)
	if !ok {
		return nil
	}
	out := map[string]Value{}
	for i, sub := range propsShorthand["outline"] {
		out[sub] = values[i]
	}
	return out
}

// setters is the _set_* dispatch table, keyed by shorthand property name.
var setters = map[string]func(*Style, string) map[string]Value{
	"background":    setBackground,
	"border":        setBorder,
	"border_top":    func(s *Style, v string) map[string]Value { return s.setBorderSide("border_top", v) },
	"border_right":  func(s *Style, v string) map[string]Value { return s.setBorderSide("border_right", v) },
	"border_bottom": func(s *Style, v string) map[string]Value { return s.setBorderSide("border_bottom", v) },
	"border_left":   func(s *Style, v string) map[string]Value { return s.setBorderSide("border_left", v) },
	"border_color":  func(s *Style, v string) map[string]Value { return s.setQuadShorthand("border_color", v) },
	"border_style":  func(s *Style, v string) map[string]Value { return s.setQuadShorthand("border_style", v) },
	"border_width":  func(s *Style, v string) map[string]Value { return s.setQuadShorthand("border_width", v) },
	"border_radius": func(s *Style, v string) map[string]Value { return s.setQuadShorthand("border_radius", v) },
	"font":          setFont,
	"inset":         func(s *Style, v string) map[string]Value { return s.setQuadShorthand("inset", v) },
	"list_style":    setListStyle,
	"margin":        func(s *Style, v string) map[string]Value { return s.setQuadShorthand("margin", v) },
	"padding":       func(s *Style, v string) map[string]Value { return s.setQuadShorthand("padding", v) },
	"outline":       setOutline,
}
