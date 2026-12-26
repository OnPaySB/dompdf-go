package style

// Props tables port the static lookup tables of Css/Style.php: the defaults
// (in PHP array order), the shorthand map, aliases, inherited properties, and
// the dependency map.

// defaultEntry is one row of Style::$_defaults.
type defaultEntry struct {
	prop string
	val  Value
}

// defaultsTable is Style::$_defaults in PHP insertion order (except
// font_family, whose value comes from the default font option).
var defaultsTable = []defaultEntry{
	{"azimuth", "center"},
	{"background_attachment", "scroll"},
	{"background_color", "transparent"},
	{"background_image", "none"},
	{"background_image_resolution", "normal"},
	{"background_position", [2]Value{0.0, 0.0}},
	{"background_repeat", "repeat"},
	{"background", ""},
	{"border_collapse", "separate"},
	{"border_color", ""},
	{"border_spacing", [2]float64{0.0, 0.0}},
	{"border_style", ""},
	{"border_top", ""},
	{"border_right", ""},
	{"border_bottom", ""},
	{"border_left", ""},
	{"border_top_color", "currentcolor"},
	{"border_right_color", "currentcolor"},
	{"border_bottom_color", "currentcolor"},
	{"border_left_color", "currentcolor"},
	{"border_top_style", "none"},
	{"border_right_style", "none"},
	{"border_bottom_style", "none"},
	{"border_left_style", "none"},
	{"border_top_width", "medium"},
	{"border_right_width", "medium"},
	{"border_bottom_width", "medium"},
	{"border_left_width", "medium"},
	{"border_width", ""},
	{"border_bottom_left_radius", 0.0},
	{"border_bottom_right_radius", 0.0},
	{"border_top_left_radius", 0.0},
	{"border_top_right_radius", 0.0},
	{"border_radius", ""},
	{"border", ""},
	{"bottom", "auto"},
	{"caption_side", "top"},
	{"clear", "none"},
	{"clip", "auto"},
	{"color", "#000000"},
	{"content", "normal"},
	{"counter_increment", "none"},
	{"counter_reset", "none"},
	{"cue_after", "none"},
	{"cue_before", "none"},
	{"cue", ""},
	{"cursor", "auto"},
	{"direction", "ltr"},
	{"display", "inline"},
	{"elevation", "level"},
	{"empty_cells", "show"},
	{"float", "none"},
	{"font_family", ""}, // replaced by the default font option
	{"font_size", "medium"},
	{"font_style", "normal"},
	{"font_variant", "normal"},
	{"font_weight", 400},
	{"font", ""},
	{"height", "auto"},
	{"image_resolution", "normal"},
	{"inset", ""},
	{"left", "auto"},
	{"letter_spacing", "normal"},
	{"line_height", "normal"},
	{"list_style_image", "none"},
	{"list_style_position", "outside"},
	{"list_style_type", "disc"},
	{"list_style", ""},
	{"margin_right", 0.0},
	{"margin_left", 0.0},
	{"margin_top", 0.0},
	{"margin_bottom", 0.0},
	{"margin", ""},
	{"max_height", "none"},
	{"max_width", "none"},
	{"min_height", "auto"},
	{"min_width", "auto"},
	{"orphans", 2},
	{"outline_color", "currentcolor"}, // "invert" special color is not supported
	{"outline_style", "none"},
	{"outline_width", "medium"},
	{"outline_offset", 0.0},
	{"outline", ""},
	{"overflow", "visible"},
	{"overflow_wrap", "normal"},
	{"padding_top", 0.0},
	{"padding_right", 0.0},
	{"padding_bottom", 0.0},
	{"padding_left", 0.0},
	{"padding", ""},
	{"page_break_after", "auto"},
	{"page_break_before", "auto"},
	{"page_break_inside", "auto"},
	{"pause_after", "0"},
	{"pause_before", "0"},
	{"pause", ""},
	{"pitch_range", "50"},
	{"pitch", "medium"},
	{"play_during", "auto"},
	{"position", "static"},
	{"quotes", "auto"},
	{"richness", "50"},
	{"right", "auto"},
	{"size", "auto"}, // @page
	{"speak_header", "once"},
	{"speak_numeral", "continuous"},
	{"speak_punctuation", "none"},
	{"speak", "normal"},
	{"speech_rate", "medium"},
	{"stress", "50"},
	{"table_layout", "auto"},
	{"text_align", ""},
	{"text_decoration", "none"},
	{"text_indent", 0.0},
	{"text_transform", "none"},
	{"top", "auto"},
	{"unicode_bidi", "normal"},
	{"vertical_align", "baseline"},
	{"visibility", "visible"},
	{"voice_family", ""},
	{"volume", "medium"},
	{"white_space", "normal"},
	{"widows", 2},
	{"width", "auto"},
	{"word_break", "normal"},
	{"word_spacing", "normal"},
	{"z_index", "auto"},
	// CSS3
	{"opacity", 1.0},
	{"background_size", [2]Value{"auto", "auto"}},
	{"transform", []Transform{}},
	{"transform_origin", [3]Value{"50%", "50%", 0.0}},
	// for @font-face
	{"src", ""},
	{"unicode_range", ""},
	// vendor-prefixed properties
	{"_dompdf_keep", ""},
}

// propsShorthand is Style::$_props_shorthand. The order of the sub-properties
// is relevant for the fallback getter.
var propsShorthand = map[string][]string{
	"background": {
		"background_image",
		"background_position",
		"background_size",
		"background_repeat",
		// "background_origin",
		// "background_clip",
		"background_attachment",
		"background_color",
	},
	"border": {
		"border_top_width",
		"border_right_width",
		"border_bottom_width",
		"border_left_width",
		"border_top_style",
		"border_right_style",
		"border_bottom_style",
		"border_left_style",
		"border_top_color",
		"border_right_color",
		"border_bottom_color",
		"border_left_color",
	},
	"border_top":    {"border_top_width", "border_top_style", "border_top_color"},
	"border_right":  {"border_right_width", "border_right_style", "border_right_color"},
	"border_bottom": {"border_bottom_width", "border_bottom_style", "border_bottom_color"},
	"border_left":   {"border_left_width", "border_left_style", "border_left_color"},
	"border_width": {
		"border_top_width", "border_right_width", "border_bottom_width", "border_left_width",
	},
	"border_style": {
		"border_top_style", "border_right_style", "border_bottom_style", "border_left_style",
	},
	"border_color": {
		"border_top_color", "border_right_color", "border_bottom_color", "border_left_color",
	},
	"border_radius": {
		"border_top_left_radius", "border_top_right_radius",
		"border_bottom_right_radius", "border_bottom_left_radius",
	},
	"font": {
		"font_family",
		"font_size",
		// "font_stretch",
		"font_style",
		"font_variant",
		"font_weight",
		"line_height",
	},
	"inset":      {"top", "right", "bottom", "left"},
	"list_style": {"list_style_image", "list_style_position", "list_style_type"},
	"margin":     {"margin_top", "margin_right", "margin_bottom", "margin_left"},
	"padding":    {"padding_top", "padding_right", "padding_bottom", "padding_left"},
	"outline":    {"outline_width", "outline_style", "outline_color"},
}

// propsAlias is Style::$_props_alias.
var propsAlias = map[string]string{
	"word_wrap":                           "overflow_wrap",
	"_dompdf_background_image_resolution": "background_image_resolution",
	"_dompdf_image_resolution":            "image_resolution",
	"_webkit_transform":                   "transform",
	"_webkit_transform_origin":            "transform_origin",
}

// inheritedProps is Style::$_inherited.
var inheritedProps = map[string]bool{
	"azimuth": true, "background_image_resolution": true, "border_collapse": true,
	"border_spacing": true, "caption_side": true, "color": true, "cursor": true,
	"direction": true, "elevation": true, "empty_cells": true, "font_family": true,
	"font_size": true, "font_style": true, "font_variant": true, "font_weight": true,
	"font": true, "image_resolution": true, "letter_spacing": true, "line_height": true,
	"list_style_image": true, "list_style_position": true, "list_style_type": true,
	"list_style": true, "orphans": true, "overflow_wrap": true, "pitch_range": true,
	"pitch": true, "quotes": true, "richness": true, "speak_header": true,
	"speak_numeral": true, "speak_punctuation": true, "speak": true, "speech_rate": true,
	"stress": true, "text_align": true, "text_indent": true, "text_transform": true,
	"visibility": true, "voice_family": true, "volume": true, "white_space": true,
	"widows": true, "word_break": true, "word_spacing": true,
}

// dependencyMap is Style::$_dependency_map. Note the dashed "min-width" etc.
// entries: PHP copies them verbatim into $_dependent_props, so min_width and
// friends are not actually treated as dependent. Kept as a quirk.
var dependencyMap = map[string][]string{
	"border_top_style":    {"border_top_width"},
	"border_bottom_style": {"border_bottom_width"},
	"border_left_style":   {"border_left_width"},
	"border_right_style":  {"border_right_width"},
	"direction":           {"text_align"},
	"font_size": {
		"background_position",
		"background_size",
		"border_top_width",
		"border_right_width",
		"border_bottom_width",
		"border_left_width",
		"border_top_left_radius",
		"border_top_right_radius",
		"border_bottom_right_radius",
		"border_bottom_left_radius",
		"inset",
		"letter_spacing",
		"line_height",
		"margin_top",
		"margin_right",
		"margin_bottom",
		"margin_left",
		"outline_width",
		"outline_offset",
		"padding_top",
		"padding_right",
		"padding_bottom",
		"padding_left",
		"word_spacing",
		"width",
		"height",
		"min-width",
		"min-height",
		"max-width",
		"max-height",
	},
	"float":         {"display"},
	"position":      {"display"},
	"outline_style": {"outline_width"},
}

// dependentProps is Style::$_dependent_props, computed from dependencyMap.
var dependentProps = map[string]bool{}

// validDisplayTypes is Style::$valid_display_types.
var validDisplayTypes = map[string]bool{}

func init() {
	for _, props := range dependencyMap {
		for _, prop := range props {
			dependentProps[prop] = true
		}
	}
	validDisplayTypes = map[string]bool{
		"none":                true,
		"-dompdf-br":          true,
		"-dompdf-image":       true,
		"-dompdf-list-bullet": true,
		"-dompdf-page":        true,
	}
	for _, v := range blockLevelTypes {
		validDisplayTypes[v] = true
	}
	for _, v := range inlineLevelTypes {
		validDisplayTypes[v] = true
	}
	for _, v := range tableInternalTypes {
		validDisplayTypes[v] = true
	}
}

// TextAlignKeywords is Style::TEXT_ALIGN_KEYWORDS.
var TextAlignKeywords = []string{"left", "right", "center", "justify"}

// VerticalAlignKeywords is Style::VERTICAL_ALIGN_KEYWORDS.
var VerticalAlignKeywords = []string{"baseline", "bottom", "middle",
	"sub", "super", "text-bottom", "text-top", "top"}

// BlockLevelTypes is Style::BLOCK_LEVEL_TYPES.
var blockLevelTypes = []string{"block", "list-item", "table"}

// BlockLevelTypes exposes the display types of Style::BLOCK_LEVEL_TYPES.
var BlockLevelTypes = blockLevelTypes

// InlineLevelTypes is Style::INLINE_LEVEL_TYPES.
var inlineLevelTypes = []string{"inline", "inline-block", "inline-table"}

// InlineLevelTypes exposes the display types of Style::INLINE_LEVEL_TYPES.
var InlineLevelTypes = inlineLevelTypes

// TableInternalTypes is Style::TABLE_INTERNAL_TYPES.
var tableInternalTypes = []string{
	"table-row-group", "table-header-group", "table-footer-group",
	"table-row", "table-cell", "table-column-group", "table-column", "table-caption",
}

// TableInternalTypes exposes the display types of Style::TABLE_INTERNAL_TYPES.
var TableInternalTypes = tableInternalTypes

// InlineTypes is Style::INLINE_TYPES.
var InlineTypes = []string{"inline"}

// BlockTypes is Style::BLOCK_TYPES.
var BlockTypes = []string{"block", "inline-block", "table-cell", "list-item"}

// TableTypes is Style::TABLE_TYPES.
var TableTypes = []string{"table", "inline-table"}

// PositionedTypes is Style::POSITIONED_TYPES.
var PositionedTypes = []string{"relative", "absolute", "fixed"}

// BorderStyles is Style::BORDER_STYLES.
var BorderStyles = []string{
	"none", "hidden",
	"dotted", "dashed", "solid",
	"double", "groove", "ridge", "inset", "outset",
}

// outlineStyles is Style::OUTLINE_STYLES.
var outlineStyles = []string{
	"auto", "none",
	"dotted", "dashed", "solid",
	"double", "groove", "ridge", "inset", "outset",
}

// customIdentForbidden is Style::CUSTOM_IDENT_FORBIDDEN.
var customIdentForbidden = []string{"inherit", "initial", "unset", "default"}

// DefaultFontSize is Style::$default_font_size (an int in PHP).
var DefaultFontSize Value = 12

// DefaultLineHeight is Style::$default_line_height.
var DefaultLineHeight = 1.2

// fontSizeKeywords is Style::$font_size_keywords (note: "medium" is an int in
// PHP, "xx-large" a float).
var fontSizeKeywords = map[string]Value{
	"xx-small": 0.6,   // 3/5
	"x-small":  0.75,  // 3/4
	"small":    0.889, // 8/9
	"medium":   1,     // 1
	"large":    1.2,   // 6/5
	"x-large":  1.5,   // 3/2
	"xx-large": 2.0,   // 2/1
}

// phpMul is PHP's multiplication: an int when both operands are ints.
func phpMul(a, b Value) Value {
	af, aok := toFloat(a)
	bf, bok := toFloat(b)
	if !aok || !bok {
		return nil
	}
	if _, isInt := a.(int); isInt {
		if _, isInt := b.(int); isInt {
			if af*bf == float64(int(af*bf)) {
				return int(af * bf)
			}
			// PHP int overflow multiplies wrap; out of scope for font sizes
			return int(af * bf)
		}
	}
	return af * bf
}

// propIndex is the ID-indexed view of the lookup tables above. The string
// tables stay the source (their entries are declared with recognisable PHP
// names); this gives the store and the hot paths O(1) lookups by propID.
// Names without an ID (the dashed dependency-map quirks) are skipped: their
// map operations can never match a stored key.
type propIndex struct {
	shorthand  [][]propID
	setters    []func(*Style, string) map[string]Value
	getters    []func(*Style, Value) (Value, error)
	computers  []func(*Style, string) Value
	dependency [][]propID
	inherited  []bool
	dependent  []bool
}

// pidx is the ID-indexed view of the string tables. It is built with the
// defaults on first use, after the package init functions have filled the
// dispatch tables.
var pidx propIndex

func buildPropIndex() propIndex {
	p := propIndex{
		shorthand:  make([][]propID, numCanonicalProp),
		setters:    make([]func(*Style, string) map[string]Value, numCanonicalProp),
		getters:    make([]func(*Style, Value) (Value, error), numCanonicalProp),
		computers:  make([]func(*Style, string) Value, numCanonicalProp),
		dependency: make([][]propID, numCanonicalProp),
		inherited:  make([]bool, numCanonicalProp),
		dependent:  make([]bool, numCanonicalProp),
	}
	for name, subs := range propsShorthand {
		ids := make([]propID, 0, len(subs))
		for _, sub := range subs {
			ids = append(ids, mustPropID(sub))
		}
		p.shorthand[mustPropID(name)] = ids
	}
	for name, fn := range setters {
		p.setters[mustPropID(name)] = fn
	}
	for name, fn := range getters {
		p.getters[mustPropID(name)] = fn
	}
	for name, fn := range computers {
		p.computers[mustPropID(name)] = fn
	}
	for name, deps := range dependencyMap {
		ids := make([]propID, 0, len(deps))
		for _, dep := range deps {
			if id, ok := nameToID[dep]; ok {
				ids = append(ids, id)
			}
		}
		p.dependency[mustPropID(name)] = ids
	}
	for name := range inheritedProps {
		p.inherited[mustPropID(name)] = true
	}
	for name := range dependentProps {
		if id, ok := nameToID[name]; ok {
			p.dependent[id] = true
		}
	}
	return p
}

// shorthandOf returns the sub-properties of a shorthand, or nil.
func shorthandOf(id propID) []propID {
	if int(id) < len(pidx.shorthand) {
		return pidx.shorthand[id]
	}
	return nil
}

// setterOf returns the shorthand setter of a property, or nil.
func setterOf(id propID) func(*Style, string) map[string]Value {
	if int(id) < len(pidx.setters) {
		return pidx.setters[id]
	}
	return nil
}

// getterOf returns the used-value getter of a property, or nil.
func getterOf(id propID) func(*Style, Value) (Value, error) {
	if int(id) < len(pidx.getters) {
		return pidx.getters[id]
	}
	return nil
}

// computerOf returns the value computer of a property, or nil.
func computerOf(id propID) func(*Style, string) Value {
	if int(id) < len(pidx.computers) {
		return pidx.computers[id]
	}
	return nil
}

// dependencyOf returns the dependent properties of a property.
func dependencyOf(id propID) []propID {
	if int(id) < len(pidx.dependency) {
		return pidx.dependency[id]
	}
	return nil
}

// inheritedByID is Style::$_inherited.
func inheritedByID(id propID) bool {
	return int(id) < len(pidx.inherited) && pidx.inherited[id]
}

// dependentByID is Style::$_dependent_props.
func dependentByID(id propID) bool {
	return int(id) < len(pidx.dependent) && pidx.dependent[id]
}

// defaultsFor is the initial value of a property (null for custom properties).
func defaultsFor(id propID) Value {
	if int(id) < len(defaultsByID) {
		return defaultsByID[id]
	}
	return nil
}
