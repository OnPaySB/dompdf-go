package style

import (
	"regexp"
	"strings"
)

// Compute helpers port the protected compute_* functions of Css/Style.php.

// isColorValue is Style::is_color_value.
func isColorValue(val string) bool {
	return val == "currentcolor" ||
		val == "transparent" ||
		cssColorNames[val] != "" ||
		reColorValue.MatchString(val)
}

// computeColorValue is Style::compute_color_value.
func (s *Style) computeColorValue(val string) Value {
	// https://www.w3.org/TR/css-color-4/#resolving-other-colors
	val = strings.ToLower(val)
	var munged Value
	if val != "currentcolor" {
		munged = s.MungeColor(val)
	} else {
		munged = val
	}
	if munged == nil {
		return nil
	}
	if c, ok := munged.(*Color); ok {
		return c.Hex
	}
	return munged
}

// computeInteger is Style::compute_integer.
func computeInteger(val string) Value {
	if reInteger.MatchString(val) {
		return int(phpIntCast(val))
	}
	return nil
}

// computeNumber is Style::compute_number.
func computeNumber(val string) Value {
	if reNumberOnly.MatchString(val) {
		return phpFloatCast(val)
	}
	return nil
}

// computeLength is Style::compute_length.
func (s *Style) computeLength(val string) Value {
	if strings.Contains(val, "%") {
		return nil
	}
	f := s.singleLengthInPt(val, 0, nil)
	if f == nil {
		return nil
	}
	return *f
}

// computeLengthPositive is Style::compute_length_positive.
func (s *Style) computeLengthPositive(val string) Value {
	computed := s.computeLength(val)
	f, ok := toFloat(computed)
	if !ok {
		return nil
	}
	// Negative non-`calc` values are invalid
	if f < 0 && !reNegativeCalc.MatchString(val) {
		return nil
	}
	return computed
}

// computeLengthPercentage is Style::compute_length_percentage.
func (s *Style) computeLengthPercentage(val string) Value {
	// Compute with a fixed ref size to decide whether percentage values are
	// valid
	ref := 12.0
	computed := s.singleLengthInPt(val, ref, nil)
	if computed == nil {
		return nil
	}
	// Retain valid percentage declarations
	if strings.Contains(val, "%") {
		return val
	}
	return *computed
}

// computeLengthPercentagePositive is Style::compute_length_percentage_positive.
func (s *Style) computeLengthPercentagePositive(val string) Value {
	ref := 12.0
	computed := s.singleLengthInPt(val, ref, nil)
	if computed == nil {
		return nil
	}
	// Negative non-`calc` values are invalid
	if *computed < 0 && !reNegativeCalc.MatchString(val) {
		return nil
	}
	// Retain valid percentage declarations
	if strings.Contains(val, "%") {
		return val
	}
	return *computed
}

// computeLineWidth is Style::compute_line_width.
func (s *Style) computeLineWidth(val, styleProp string) Value {
	val = strings.ToLower(val)

	// Border-width keywords
	var computed Value
	switch val {
	case "thin":
		computed = 0.5
	case "medium":
		computed = 1.5
	case "thick":
		computed = 2.5
	default:
		computed = s.computeLengthPositive(val)
	}

	f, ok := toFloat(computed)
	if !ok {
		return nil
	}

	// Computed width is 0 if the line style is `none` or `hidden`
	lineStyle := s.mustGet(styleProp)
	hasLineStyle := lineStyle != "none" && lineStyle != "hidden"
	if hasLineStyle {
		return f
	}
	return 0.0
}

// computeBorderStyle is Style::compute_border_style.
func computeBorderStyle(val string) Value {
	val = strings.ToLower(val)
	if containsString(BorderStyles, val) {
		return val
	}
	return nil
}

// computeAngleOrZero is Style::compute_angle_or_zero.
func computeAngleOrZero(val string) Value {
	m := reAngle.FindStringSubmatch(val)
	if m == nil {
		return nil
	}
	v := phpFloatCast(m[1])
	unit := strings.ToLower(m[2])
	switch unit {
	case "deg":
		return v
	case "grad":
		return v * 0.9
	case "rad":
		return (v / 3.14159265358979323846) * 180
	case "turn":
		return v * 360
	default:
		if v == 0.0 {
			return v
		}
		return nil
	}
}

// computeBackgroundPositionTransformOrigin is
// Style::computeBackgroundPositionTransformOrigin.
func (s *Style) computeBackgroundPositionTransformOrigin(v1, v2 string) [2]Value {
	var x, y Value

	switch v1 {
	case "left":
		x = 0.0
	case "right":
		x = "100%"
	case "top":
		y = 0.0
	case "bottom":
		y = "100%"
	case "center":
		if v2 == "left" || v2 == "right" {
			y = "50%"
		} else {
			x = "50%"
		}
	default:
		x = s.computeLengthPercentage(v1)
	}

	switch v2 {
	case "left":
		x = 0.0
	case "right":
		x = "100%"
	case "top":
		y = 0.0
	case "bottom":
		y = "100%"
	case "center":
		if v1 == "top" || v1 == "bottom" {
			x = "50%"
		} else {
			y = "50%"
		}
	default:
		y = s.computeLengthPercentage(v2)
	}

	return [2]Value{x, y}
}

// isValidCounterName is Style::isValidCounterName.
func isValidCounterName(name string) bool {
	return name != "none" && !containsString(customIdentForbidden, name)
}

// isValidCounterStyleName is Style::isValidCounterStyleName.
func isValidCounterStyleName(name string) bool {
	return name != "none" && !containsString(customIdentForbidden, name)
}

// computeBoxInset is Style::compute_box_inset.
func (s *Style) computeBoxInset(val string) Value {
	val = strings.ToLower(val)
	if val == "auto" {
		return val
	}
	return s.computeLengthPercentage(val)
}

// computeMargin is Style::compute_margin.
func (s *Style) computeMargin(val string) Value {
	val = strings.ToLower(val)
	// Legacy support for `none` keyword, not covered by spec
	if val == "none" {
		return 0.0
	}
	if val == "auto" {
		return val
	}
	return s.computeLengthPercentage(val)
}

// computePadding is Style::compute_padding.
func (s *Style) computePadding(val string) Value {
	val = strings.ToLower(val)
	// Legacy support for `none` keyword, not covered by spec
	if val == "none" {
		return 0.0
	}
	return s.computeLengthPercentagePositive(val)
}

// computeCounterProp is Style::compute_counter_prop.
func computeCounterProp(value string, defaultVal int, sumDuplicates bool) Value {
	lower := strings.ToLower(value)
	if lower == "none" {
		return lower
	}

	defs := parseCounterDefs(value)
	if defs == nil {
		return nil
	}

	counters := []CounterDef{}
	index := map[string]int{}
	for _, def := range defs {
		name := def[0]
		if !isValidCounterName(name) {
			return nil
		}
		v := defaultVal
		if def[1] != "" {
			v = int(phpIntCast(def[1]))
		}
		if i, ok := index[name]; ok {
			if sumDuplicates {
				counters[i].Value += v
			} else {
				counters[i].Value = v
			}
		} else {
			index[name] = len(counters)
			counters = append(counters, CounterDef{name, v})
		}
	}
	return counters
}

// parseCounterDefs validates a counter list as
// `/^($ident)(?:\s+($integer))?(\s+$counterDef)*$/` and returns the name and
// integer-string pairs of preg_match_all over the counter definition pattern.
func parseCounterDefs(value string) [][2]string {
	var out [][2]string
	i := 0
	first := true
	for {
		if !first {
			// \s+ between definitions
			j := i
			for j < len(value) && isPHPSpace(value[j]) {
				j++
			}
			if j == i {
				return nil
			}
			i = j
		}
		if i >= len(value) {
			return nil
		}
		end := matchIdentAt(value, i)
		if end == i {
			return nil
		}
		name := value[i:end]
		num := ""
		// optional \s+($integer), greedy
		j := end
		for j < len(value) && isPHPSpace(value[j]) {
			j++
		}
		if j > end {
			k := j
			if k < len(value) && (value[k] == '+' || value[k] == '-') {
				k++
			}
			digits := k
			for k < len(value) && value[k] >= '0' && value[k] <= '9' {
				k++
			}
			if k > digits {
				num = value[j:k]
				i = k
			} else {
				i = end
			}
		} else {
			i = end
		}
		out = append(out, [2]string{name, num})
		first = false
		if i >= len(value) {
			return out
		}
	}
}

// parseImageResolution is Style::parse_image_resolution.
func parseImageResolution(val string) Value {
	val = strings.ToLower(val)
	m := reImageRes.FindStringSubmatch(val)
	if m == nil {
		return nil
	}
	return m[1]
}

// The _compute_* dispatch table, keyed by property name.
var computers map[string]func(*Style, string) Value

func init() {
	computers = map[string]func(*Style, string) Value{
		"display":                     computeDisplay,
		"color":                       (*Style).computeColorValue,
		"background_color":            (*Style).computeColorValue,
		"background_image":            (*Style).computeBackgroundImage,
		"background_repeat":           computeBackgroundRepeat,
		"background_attachment":       computeBackgroundAttachment,
		"background_position":         (*Style).computeBackgroundPosition,
		"background_size":             (*Style).computeBackgroundSize,
		"font_family":                 computeFontFamily,
		"font_size":                   (*Style).computeFontSize,
		"font_style":                  computeFontStyle,
		"font_weight":                 (*Style).computeFontWeight,
		"src":                         computeSrc,
		"text_align":                  (*Style).computeTextAlign,
		"word_spacing":                (*Style).computeWordSpacing,
		"letter_spacing":              (*Style).computeLetterSpacing,
		"line_height":                 (*Style).computeLineHeight,
		"text_indent":                 (*Style).computeTextIndent,
		"page_break_before":           computePageBreakBefore,
		"page_break_after":            computePageBreakAfter,
		"width":                       computeWidth,
		"height":                      computeHeight,
		"min_width":                   computeMinWidth,
		"min_height":                  computeMinHeight,
		"max_width":                   computeMaxWidth,
		"max_height":                  computeMaxHeight,
		"top":                         (*Style).computeBoxInset,
		"right":                       (*Style).computeBoxInset,
		"bottom":                      (*Style).computeBoxInset,
		"left":                        (*Style).computeBoxInset,
		"margin_top":                  (*Style).computeMargin,
		"margin_right":                (*Style).computeMargin,
		"margin_bottom":               (*Style).computeMargin,
		"margin_left":                 (*Style).computeMargin,
		"padding_top":                 (*Style).computePadding,
		"padding_right":               (*Style).computePadding,
		"padding_bottom":              (*Style).computePadding,
		"padding_left":                (*Style).computePadding,
		"border_top_color":            (*Style).computeColorValue,
		"border_right_color":          (*Style).computeColorValue,
		"border_bottom_color":         (*Style).computeColorValue,
		"border_left_color":           (*Style).computeColorValue,
		"border_top_style":            func(_ *Style, v string) Value { return computeBorderStyle(v) },
		"border_right_style":          func(_ *Style, v string) Value { return computeBorderStyle(v) },
		"border_bottom_style":         func(_ *Style, v string) Value { return computeBorderStyle(v) },
		"border_left_style":           func(_ *Style, v string) Value { return computeBorderStyle(v) },
		"border_top_width":            func(s *Style, v string) Value { return s.computeLineWidth(v, "border_top_style") },
		"border_right_width":          func(s *Style, v string) Value { return s.computeLineWidth(v, "border_right_style") },
		"border_bottom_width":         func(s *Style, v string) Value { return s.computeLineWidth(v, "border_bottom_style") },
		"border_left_width":           func(s *Style, v string) Value { return s.computeLineWidth(v, "border_left_style") },
		"border_top_left_radius":      (*Style).computeLengthPercentagePositive,
		"border_top_right_radius":     (*Style).computeLengthPercentagePositive,
		"border_bottom_right_radius":  (*Style).computeLengthPercentagePositive,
		"border_bottom_left_radius":   (*Style).computeLengthPercentagePositive,
		"outline_color":               (*Style).computeColorValue,
		"outline_style":               computeOutlineStyle,
		"outline_width":               func(s *Style, v string) Value { return s.computeLineWidth(v, "outline_style") },
		"outline_offset":              (*Style).computeLength,
		"border_spacing":              (*Style).computeBorderSpacing,
		"list_style_image":            (*Style).computeListStyleImage,
		"list_style_position":         computeListStylePosition,
		"list_style_type":             computeListStyleType,
		"counter_increment":           func(_ *Style, v string) Value { return computeCounterProp(v, 1, true) },
		"counter_reset":               func(_ *Style, v string) Value { return computeCounterProp(v, 0, false) },
		"quotes":                      (*Style).computeQuotes,
		"content":                     (*Style).computeContent,
		"size":                        (*Style).computeSize,
		"transform":                   (*Style).computeTransform,
		"transform_origin":            (*Style).computeTransformOrigin,
		"background_image_resolution": func(_ *Style, v string) Value { return parseImageResolution(v) },
		"image_resolution":            func(_ *Style, v string) Value { return parseImageResolution(v) },
		"orphans":                     func(_ *Style, v string) Value { return computeInteger(v) },
		"widows":                      func(_ *Style, v string) Value { return computeInteger(v) },
		"opacity":                     computeOpacity,
		"z_index":                     computeZIndex,
	}
}

func toFloat(v Value) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	default:
		return 0, false
	}
}

func computeDisplay(s *Style, val string) Value {
	val = strings.ToLower(val)

	// Make sure that common valid, but unsupported display types have an
	// appropriate fallback display type
	switch val {
	case "flow-root", "flex", "grid", "table-caption":
		val = "block"
	case "inline-flex", "inline-grid":
		val = "inline-block"
	}

	if !validDisplayTypes[val] {
		return nil
	}

	// https://www.w3.org/TR/CSS21/visuren.html#dis-pos-flo
	if s.IsInFlow() {
		return val
	}
	switch val {
	case "inline", "inline-block":
		return "block"
	case "inline-table":
		return "table"
	default:
		return val
	}
}

func (s *Style) computeBackgroundImage(val string) Value {
	parsedVal := s.resolveURL(val, false)
	if parsedVal == "none" {
		return "none"
	}
	return `url("` + strings.ReplaceAll(parsedVal, `"`, `\"`) + `")`
}

func computeBackgroundRepeat(_ *Style, val string) Value {
	keywords := []string{"repeat", "repeat-x", "repeat-y", "no-repeat"}
	val = strings.ToLower(val)
	if containsString(keywords, val) {
		return val
	}
	return nil
}

func computeBackgroundAttachment(_ *Style, val string) Value {
	keywords := []string{"scroll", "fixed"}
	val = strings.ToLower(val)
	if containsString(keywords, val) {
		return val
	}
	return nil
}

func (s *Style) computeBackgroundPosition(val string) Value {
	val = strings.ToLower(val)
	parts := ParsePropertyValue(val)
	count := len(parts)
	if count == 0 || count > 2 {
		return nil
	}
	v1 := parts[0]
	v2 := "center"
	if count > 1 {
		v2 = parts[1]
	}
	xy := s.computeBackgroundPositionTransformOrigin(v1, v2)
	x, y := xy[0], xy[1]
	if x == nil || y == nil {
		return nil
	}
	return [2]Value{x, y}
}

func (s *Style) computeBackgroundSize(val string) Value {
	val = strings.ToLower(val)
	if val == "cover" || val == "contain" {
		return val
	}
	parts := ParsePropertyValue(val)
	count := len(parts)
	if count == 0 || count > 2 {
		return nil
	}
	width := Value(parts[0])
	if width != "auto" {
		width = s.computeLengthPercentagePositive(parts[0])
	}
	height := Value("auto")
	if count > 1 {
		height = Value(parts[1])
		if height != "auto" {
			height = s.computeLengthPercentagePositive(parts[1])
		}
	}
	if width == nil || height == nil {
		return nil
	}
	return [2]Value{width, height}
}

func computeFontFamily(_ *Style, val string) Value {
	parts := pregSplitFunc(val, ",")
	out := make([]string, len(parts))
	for i, name := range parts {
		out[i] = strings.Trim(name, " '\"")
	}
	return out
}

func (s *Style) computeFontSize(val string) Value {
	val = strings.ToLower(val)
	parentFontSize := DefaultFontSize
	if s.parentStyle != nil {
		parentFontSize = s.parentStyle.mustGet("font_size")
	}

	switch val {
	case "xx-small", "x-small", "small", "medium", "large", "x-large", "xx-large":
		return phpMul(DefaultFontSize, fontSizeKeywords[val])
	case "smaller":
		return 8.0 / 9.0 * floatvalPHP(parentFontSize)
	case "larger":
		return 6.0 / 5.0 * floatvalPHP(parentFontSize)
	default:
		pf := floatvalPHP(parentFontSize)
		computed := s.singleLengthInPt(val, pf, &pf)
		if computed == nil {
			return nil
		}
		// Negative non-`calc` values are invalid
		if *computed < 0 && !reNegativeCalc.MatchString(val) {
			return nil
		}
		return *computed
	}
}

func computeFontStyle(_ *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "normal" || val == "italic" || val == "oblique" {
		return val
	}
	return nil
}

func (s *Style) computeFontWeight(val string) Value {
	val = strings.ToLower(val)
	switch val {
	case "normal":
		return 400
	case "bold":
		return 700
	case "bolder":
		// https://www.w3.org/TR/css-fonts-4/#relative-weights
		w := 400
		if s.parentStyle != nil {
			w = int(phpIntCast(phpStringify(s.parentStyle.mustGet("font_weight"))))
		}
		switch {
		case w < 350:
			return 400
		case w < 550:
			return 700
		case w < 900:
			return 900
		default:
			return w
		}
	case "lighter":
		w := 400
		if s.parentStyle != nil {
			w = int(phpIntCast(phpStringify(s.parentStyle.mustGet("font_weight"))))
		}
		switch {
		case w < 100:
			return w
		case w < 550:
			return 100
		case w < 750:
			return 400
		default:
			return 700
		}
	default:
		if reNumberOnly.MatchString(val) {
			weight := int(phpIntCast(val))
			if weight >= 1 && weight <= 1000 {
				return weight
			}
		}
		return nil
	}
}

func computeSrc(_ *Style, val string) Value { return val }

func (s *Style) computeTextAlign(val string) Value {
	alignment := strings.ToLower(val)
	if alignment == "" {
		if s.mustGet("direction") == "rtl" {
			alignment = "right"
		} else {
			alignment = "left"
		}
	}
	if !containsString(TextAlignKeywords, alignment) {
		return nil
	}
	return alignment
}

func (s *Style) computeWordSpacing(val string) Value {
	val = strings.ToLower(val)
	if val == "normal" {
		return 0.0
	}
	return s.computeLengthPercentage(val)
}

func (s *Style) computeLetterSpacing(val string) Value {
	val = strings.ToLower(val)
	if val == "normal" {
		return 0.0
	}
	return s.computeLengthPercentage(val)
}

func (s *Style) computeLineHeight(val string) Value {
	val = strings.ToLower(val)
	if val == "normal" {
		return val
	}
	// Compute number values to string and lengths to float (in pt)
	if isNumeric(val) {
		return val
	}
	fontSize := floatvalPHP(s.mustGet("font_size"))
	computed := s.singleLengthInPt(val, fontSize, &fontSize)
	if computed == nil {
		return nil
	}
	// Negative non-`calc` values are invalid
	if *computed < 0 && !reNegativeCalc.MatchString(val) {
		return nil
	}
	return *computed
}

func (s *Style) computeTextIndent(val string) Value {
	return s.computeLengthPercentage(val)
}

func computePageBreakBefore(_ *Style, val string) Value {
	brk := strings.ToLower(val)
	if brk == "left" || brk == "right" {
		brk = "always"
	}
	return brk
}

func computePageBreakAfter(_ *Style, val string) Value {
	brk := strings.ToLower(val)
	if brk == "left" || brk == "right" {
		brk = "always"
	}
	return brk
}

func computeWidth(s *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "auto" {
		return val
	}
	return s.computeLengthPercentagePositive(val)
}

func computeHeight(s *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "auto" {
		return val
	}
	return s.computeLengthPercentagePositive(val)
}

func computeMinWidth(s *Style, val string) Value {
	val = strings.ToLower(val)
	// Legacy support for `none`, not covered by spec
	if val == "auto" || val == "none" {
		return "auto"
	}
	return s.computeLengthPercentagePositive(val)
}

func computeMinHeight(s *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "auto" || val == "none" {
		return "auto"
	}
	return s.computeLengthPercentagePositive(val)
}

func computeMaxWidth(s *Style, val string) Value {
	val = strings.ToLower(val)
	// Legacy support for `auto`, not covered by spec
	if val == "none" || val == "auto" {
		return "none"
	}
	return s.computeLengthPercentagePositive(val)
}

func computeMaxHeight(s *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "none" || val == "auto" {
		return "none"
	}
	return s.computeLengthPercentagePositive(val)
}

func (s *Style) computeBorderSpacing(val string) Value {
	val = strings.ToLower(val)
	parts := ParsePropertyValue(val)
	count := len(parts)
	if count == 0 || count > 2 {
		return nil
	}
	h := s.computeLengthPositive(parts[0])
	var v Value = h
	if count > 1 {
		v = s.computeLengthPositive(parts[1])
	}
	if h == nil || v == nil {
		return nil
	}
	hf, _ := toFloat(h)
	vf, _ := toFloat(v)
	return [2]float64{hf, vf}
}

func (s *Style) computeListStyleImage(val string) Value {
	parsedVal := s.resolveURL(val, false)
	if parsedVal == "none" {
		return "none"
	}
	return `url("` + strings.ReplaceAll(parsedVal, `"`, `\"`) + `")`
}

func computeListStylePosition(_ *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "inside" || val == "outside" {
		return val
	}
	return nil
}

func computeListStyleType(_ *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "none" {
		return val
	}
	if val != "default" && reIdent.MatchString(val) {
		return val
	}
	return nil
}

func (s *Style) computeQuotes(val string) Value {
	lower := strings.ToLower(val)
	// `auto` is resolved in the getter, so it can inherit as is
	if lower == "none" || lower == "auto" {
		return lower
	}
	components := ParsePropertyValue(val)
	quotes := []string{}
	for _, v := range components {
		if !strings.HasPrefix(v, `"`) && !strings.HasPrefix(v, "'") {
			return nil
		}
		quotes = append(quotes, ParseString(v))
	}
	if len(quotes) == 0 || len(quotes)%2 != 0 {
		return nil
	}
	pairs := make([][2]string, 0, len(quotes)/2)
	for i := 0; i < len(quotes); i += 2 {
		pairs = append(pairs, [2]string{quotes[i], quotes[i+1]})
	}
	return pairs
}

func (s *Style) computeContent(val string) Value {
	lower := strings.ToLower(val)
	if lower == "normal" || lower == "none" {
		return lower
	}
	components := ParsePropertyValue(val)
	if len(components) == 0 {
		return nil
	}
	parts := []ContentPart{}
	for _, value := range components {
		// String
		if strings.HasPrefix(value, `"`) || strings.HasPrefix(value, "'") {
			parts = append(parts, StringPart{ParseString(value)})
			continue
		}

		lower := strings.ToLower(value)

		// Keywords
		switch lower {
		case "open-quote":
			parts = append(parts, OpenQuote{})
			continue
		case "close-quote":
			parts = append(parts, CloseQuote{})
			continue
		case "no-open-quote":
			parts = append(parts, NoOpenQuote{})
			continue
		case "no-close-quote":
			parts = append(parts, NoCloseQuote{})
			continue
		}

		// Functional components
		pos := strings.IndexByte(lower, '(')
		if pos < 0 {
			return nil
		}

		function := lower[:pos]
		arguments := trimPHP(value[pos+1 : len(value)-1])

		switch function {
		case "attr":
			attr := strings.ToLower(arguments)
			if attr == "" {
				return nil
			}
			parts = append(parts, Attr{attr})
		case "counter":
			m := reCounterArgs.FindStringSubmatch(arguments)
			if m == nil {
				return nil
			}
			name := m[1]
			typ := "decimal"
			if m[2] != "" {
				typ = strings.ToLower(m[2])
			}
			if !isValidCounterName(name) || !isValidCounterStyleName(typ) {
				return nil
			}
			parts = append(parts, Counter{name, typ})
		case "counters":
			name, str, typ, ok := parseCountersArgs(s, arguments)
			if !ok {
				return nil
			}
			if !isValidCounterName(name) || !isValidCounterStyleName(typ) {
				return nil
			}
			parts = append(parts, Counters{name, str, typ})
		case "url":
			parts = append(parts, Url{ParseString(arguments)})
		default:
			return nil
		}
	}
	return parts
}

var reCounterArgs = regexp.MustCompile(`^(-?[_a-zA-Z]+[_a-zA-Z0-9-]*)(?:\s*,\s*(-?[_a-zA-Z]+[_a-zA-Z0-9-]*))?$`)

// parseCountersArgs parses `name, "string" [, style]` as the counters() regex
// does. The string is unescaped via the stylesheet's parse_string.
func parseCountersArgs(s *Style, arguments string) (name, str, typ string, ok bool) {
	i := 0
	end := matchIdentAt(arguments, i)
	if end == i {
		return "", "", "", false
	}
	name = arguments[i:end]
	j := end
	for j < len(arguments) && isPHPSpace(arguments[j]) {
		j++
	}
	if j >= len(arguments) || arguments[j] != ',' {
		return "", "", "", false
	}
	j++
	for j < len(arguments) && isPHPSpace(arguments[j]) {
		j++
	}
	strEnd, ok := matchQuotedString(arguments, j)
	if !ok {
		return "", "", "", false
	}
	str = ParseString(arguments[j:strEnd])
	typ = "decimal"
	k := strEnd
	for k < len(arguments) && isPHPSpace(arguments[k]) {
		k++
	}
	if k < len(arguments) {
		if arguments[k] != ',' {
			return "", "", "", false
		}
		k++
		for k < len(arguments) && isPHPSpace(arguments[k]) {
			k++
		}
		typEnd := matchIdentAt(arguments, k)
		if typEnd == k {
			return "", "", "", false
		}
		typ = strings.ToLower(arguments[k:typEnd])
		k = typEnd
	}
	if k != len(arguments) {
		return "", "", "", false
	}
	return name, str, typ, true
}

func (s *Style) computeSize(val string) Value {
	val = strings.ToLower(val)
	if val == "auto" {
		return val
	}
	parts := ParsePropertyValue(val)
	count := len(parts)
	if count == 0 || count > 3 {
		return nil
	}

	size := ""
	orientation := ""
	lengths := []string{}

	for _, part := range parts {
		if size == "" {
			if _, ok := s.cfg.PaperSizes[part]; ok {
				size = part
				continue
			}
		}
		if orientation == "" && (part == "portrait" || part == "landscape") {
			orientation = part
			continue
		}
		lengths = append(lengths, part)
	}

	if size != "" && len(lengths) != 0 {
		return nil
	}

	var l1, l2 Value
	switch {
	case size != "":
		paper := s.cfg.PaperSizes[size]
		l1, l2 = paper[2], paper[3]
	case len(lengths) == 0:
		// Orientation only, use default paper size
		dims := s.cfg.PaperSize
		l1, l2 = dims[2], dims[3]
	default:
		l1 = s.computeLengthPositive(lengths[0])
		if len(lengths) > 1 {
			l2 = s.computeLengthPositive(lengths[1])
		} else {
			l2 = l1
		}
		if l1 == nil || l2 == nil {
			return nil
		}
	}

	l1f, _ := toFloat(l1)
	l2f, _ := toFloat(l2)
	if (orientation == "portrait" && l1f > l2f) || (orientation == "landscape" && l2f > l1f) {
		return [2]float64{l2f, l1f}
	}
	return [2]float64{l1f, l2f}
}

func (s *Style) computeTransform(val string) Value {
	val = strings.ToLower(val)
	if val == "none" {
		return []Transform{}
	}
	parts := ParsePropertyValue(val)
	if len(parts) == 0 {
		return nil
	}
	transforms := []Transform{}
	for _, part := range parts {
		m := reTransformFn.FindStringSubmatch(part)
		if m == nil {
			return nil
		}
		name := m[1]
		arguments := trimPHP(m[2])
		values := []Value{}
		for _, v := range ParsePropertyValue(arguments) {
			if v != "," {
				values = append(values, v)
			}
		}
		count := len(values)
		if count == 0 {
			return nil
		}

		switch name {
		case "translate":
			if count > 2 {
				return nil
			}
			v0 := s.computeLengthPercentage(phpStringify(values[0]))
			v1 := Value(0.0)
			if count > 1 {
				v1 = s.computeLengthPercentage(phpStringify(values[1]))
			}
			values = []Value{v0, v1}
		case "translatex":
			if count > 1 {
				return nil
			}
			name = "translate"
			values = []Value{s.computeLengthPercentage(phpStringify(values[0])), 0.0}
		case "translatey":
			if count > 1 {
				return nil
			}
			name = "translate"
			values = []Value{0.0, s.computeLengthPercentage(phpStringify(values[0]))}
		case "scale":
			if count > 2 {
				return nil
			}
			v0 := computeNumber(phpStringify(values[0]))
			v1 := v0
			if count > 1 {
				v1 = computeNumber(phpStringify(values[1]))
			}
			values = []Value{v0, v1}
		case "scalex":
			if count > 1 {
				return nil
			}
			name = "scale"
			values = []Value{computeNumber(phpStringify(values[0])), 1.0}
		case "scaley":
			if count > 1 {
				return nil
			}
			name = "scale"
			values = []Value{1.0, computeNumber(phpStringify(values[0]))}
		case "rotate":
			if count > 1 {
				return nil
			}
			values = []Value{computeAngleOrZero(phpStringify(values[0]))}
		case "skew":
			if count > 2 {
				return nil
			}
			v0 := computeAngleOrZero(phpStringify(values[0]))
			v1 := Value(0.0)
			if count > 1 {
				v1 = computeAngleOrZero(phpStringify(values[1]))
			}
			values = []Value{v0, v1}
		case "skewx":
			if count > 1 {
				return nil
			}
			name = "skew"
			values = []Value{computeAngleOrZero(phpStringify(values[0])), 0.0}
		case "skewy":
			if count > 1 {
				return nil
			}
			name = "skew"
			values = []Value{0.0, computeAngleOrZero(phpStringify(values[0]))}
		default:
			return nil
		}

		for _, v := range values {
			if v == nil {
				return nil
			}
		}
		transforms = append(transforms, Transform{name, values})
	}
	return transforms
}

func (s *Style) computeTransformOrigin(val string) Value {
	val = strings.ToLower(val)
	parts := ParsePropertyValue(val)
	count := len(parts)
	if count == 0 || count > 3 {
		return nil
	}
	v1 := parts[0]
	v2 := "center"
	if count > 1 {
		v2 = parts[1]
	}
	xy := s.computeBackgroundPositionTransformOrigin(v1, v2)
	var z Value = 0.0
	if count == 3 {
		z = s.computeLength(parts[2])
	}
	if xy[0] == nil || xy[1] == nil || z == nil {
		return nil
	}
	return [3]Value{xy[0], xy[1], z}
}

func computeOpacity(_ *Style, val string) Value {
	m := reOpacity.FindStringSubmatch(val)
	if m == nil {
		return nil
	}
	v := phpFloatCast(m[1])
	percent := m[2] == "%"
	opacity := v
	if percent {
		opacity = v / 100
	}
	return maxF(0.0, minF(opacity, 1.0))
}

func computeZIndex(_ *Style, val string) Value {
	val = strings.ToLower(val)
	if val == "auto" {
		return val
	}
	return computeInteger(val)
}

func computeOutlineStyle(_ *Style, val string) Value {
	val = strings.ToLower(val)
	if containsString(outlineStyles, val) {
		return val
	}
	return nil
}
