package style

import (
	"regexp"
	"strings"
)

// AttributeTranslator ports Css/AttributeTranslator.php: it translates HTML 4.0
// presentational attributes into CSS declarations appended to the node's
// `_html_style_attribute` (as dompdf does before parsing it as declarations).

// StyleAttr is AttributeTranslator::$_style_attr.
const StyleAttr = "_html_style_attribute"

// AttrEntry is one element attribute in DOM order.
type AttrEntry struct {
	Name  string
	Value string
}

// AttrNode is the DOM element surface AttributeTranslator operates on (PHP's
// DOMElement). ElementsByTagName returns descendant elements in document
// order; ChildElements returns element children in document order.
type AttrNode interface {
	NodeName() string
	GetAttribute(name string) string
	SetAttribute(name, value string)
	HasAttribute(name string) bool
	Attributes() []AttrEntry
	ChildElements() []AttrNode
	ElementsByTagName(tag string) []AttrNode
}

// LastBasefontSize is AttributeTranslator::$_last_basefont_size: the basefont
// size state, shared across documents as PHP's static is.
var LastBasefontSize Value = 3

// attributeLookup is AttributeTranslator::$__ATTRIBUTE_LOOKUP.
var attributeLookup = map[string]map[string]Value{
	"img": {
		"align": map[string]Value{
			"bottom": "vertical-align: baseline;",
			"middle": "vertical-align: middle;",
			"top":    "vertical-align: top;",
			"left":   "float: left;",
			"right":  "float: right;",
		},
		"border": "border: %0.2Fpx solid;",
		"height": "_set_px_height",
		"hspace": "padding-left: %1$0.2Fpx; padding-right: %1$0.2Fpx;",
		"vspace": "padding-top: %1$0.2Fpx; padding-bottom: %1$0.2Fpx;",
		"width":  "_set_px_width",
	},
	"table": {
		"align": map[string]Value{
			"left":   "margin-left: 0; margin-right: auto;",
			"center": "margin-left: auto; margin-right: auto;",
			"right":  "margin-left: auto; margin-right: 0;",
		},
		"bgcolor":     "background-color: %s;",
		"border":      "_set_table_border",
		"cellpadding": "_set_table_cellpadding",
		"cellspacing": "_set_table_cellspacing",
		"frame": map[string]Value{
			"void":   "border-style: none;",
			"above":  "border-top-style: solid;",
			"below":  "border-bottom-style: solid;",
			"hsides": "border-left-style: solid; border-right-style: solid;",
			"vsides": "border-top-style: solid; border-bottom-style: solid;",
			"lhs":    "border-left-style: solid;",
			"rhs":    "border-right-style: solid;",
			"box":    "border-style: solid;",
			"border": "border-style: solid;",
		},
		"rules": "_set_table_rules",
		"width": "width: %s;",
	},
	"hr": {
		"align":   "_set_hr_align",
		"noshade": "border-style: solid;",
		"size":    "_set_hr_size",
		"width":   "width: %s;",
	},
	"div": {"align": "text-align: %s;"},
	"h1":  {"align": "text-align: %s;"},
	"h2":  {"align": "text-align: %s;"},
	"h3":  {"align": "text-align: %s;"},
	"h4":  {"align": "text-align: %s;"},
	"h5":  {"align": "text-align: %s;"},
	"h6":  {"align": "text-align: %s;"},
	"input": {
		"size": "_set_input_width",
	},
	"p": {"align": "text-align: %s;"},
	"tbody": {
		"align":  "_set_table_row_align",
		"valign": "_set_table_row_valign",
	},
	"td": {
		"align":   "text-align: %s;",
		"bgcolor": "_set_background_color",
		"height":  "height: %s;",
		"nowrap":  "white-space: nowrap;",
		"valign":  "vertical-align: %s;",
		"width":   "width: %s;",
	},
	"tfoot": {
		"align":  "_set_table_row_align",
		"valign": "_set_table_row_valign",
	},
	"th": {
		"align":   "text-align: %s;",
		"bgcolor": "_set_background_color",
		"height":  "height: %s;",
		"nowrap":  "white-space: nowrap;",
		"valign":  "vertical-align: %s;",
		"width":   "width: %s;",
	},
	"thead": {
		"align":  "_set_table_row_align",
		"valign": "_set_table_row_valign",
	},
	"tr": {
		"align":   "_set_table_row_align",
		"bgcolor": "_set_table_row_bgcolor",
		"valign":  "_set_table_row_valign",
	},
	"body": {
		"background": "background-image: url(%s);",
		"bgcolor":    "_set_background_color",
		"link":       "_set_body_link",
		"text":       "_set_color",
	},
	"br": {
		"clear": "clear: %s;",
	},
	"basefont": {
		"color": "_set_color",
		"face":  "font-family: %s;",
		"size":  "_set_basefont_size",
	},
	"font": {
		"color": "_set_color",
		"face":  "font-family: %s;",
		"size":  "_set_font_size",
	},
	"dir": {
		"compact": "margin: 0.5em 0;",
	},
	"dl": {
		"compact": "margin: 0.5em 0;",
	},
	"menu": {
		"compact": "margin: 0.5em 0;",
	},
	"ol": {
		"compact": "margin: 0.5em 0;",
		"start":   "counter-reset: -dompdf-default-counter %d;",
		"type":    "_set_list_style_type",
	},
	"ul": {
		"compact": "margin: 0.5em 0;",
		"type":    "_set_list_style_type",
	},
	"li": {
		"type":  "_set_list_style_type",
		"value": "counter-reset: -dompdf-default-counter %d;",
	},
	"pre": {
		"width": "width: %s;",
	},
}

// fontSizeLookup is AttributeTranslator::$_font_size_lookup.
var fontSizeLookup = map[int]string{
	-3: "4pt", -2: "5pt", -1: "6pt", 0: "7pt",
	1: "8pt", 2: "10pt", 3: "12pt", 4: "14pt", 5: "18pt", 6: "24pt", 7: "34pt",
	8: "48pt", 9: "44pt", 10: "52pt", 11: "60pt",
}

// TranslateAttributes is AttributeTranslator::translate_attributes: appends the
// presentational attributes of a node as CSS declarations to its
// `_html_style_attribute`.
func TranslateAttributes(node AttrNode) {
	tag := node.NodeName()
	validAttrs, ok := attributeLookup[tag]
	if !ok {
		return
	}
	style := strings.TrimRight(node.GetAttribute(StyleAttr), "; ")
	if style != "" {
		style += ";"
	}

	for _, attr := range node.Attributes() {
		target, ok := validAttrs[attr.Name]
		if !ok {
			continue
		}
		value := attr.Value

		// Look up value in target, if target is a map
		if table, ok := target.(map[string]Value); ok {
			if t, ok := table[value]; ok {
				style += " " + resolveTarget(node, t.(string), value)
			}
		} else {
			// otherwise use target directly
			style += " " + resolveTarget(node, target.(string), value)
		}
	}

	style = strings.TrimLeft(style, " \t\n\r\x00\x0B")
	node.SetAttribute(StyleAttr, style)
}

// AppendStyle is AttributeTranslator::append_style.
func AppendStyle(node AttrNode, newStyle string) {
	style := strings.TrimRight(node.GetAttribute(StyleAttr), ";")
	style += newStyle
	style = strings.TrimLeft(style, ";")
	node.SetAttribute(StyleAttr, style)
}

// resolveTarget is AttributeTranslator::_resolve_target.
func resolveTarget(node AttrNode, target, value string) string {
	if strings.HasPrefix(target, "_") {
		return dispatchTarget(node, target, value)
	}
	if phpTruthyStr(value) {
		return phpSprintf(target, value)
	}
	return ""
}

// phpTruthyStr is PHP's truthiness for attribute strings: "" and "0" are falsy.
func phpTruthyStr(value string) bool {
	return value != "" && value != "0"
}

// dispatchTarget calls one of the _set_* target methods.
func dispatchTarget(node AttrNode, target, value string) string {
	switch target {
	case "_set_px_width":
		return setPxWidth(value)
	case "_set_px_height":
		return setPxHeight(value)
	case "_set_table_cellpadding":
		return setTableCellpadding(node, value)
	case "_set_table_border":
		return setTableBorder(value)
	case "_set_table_cellspacing":
		return setTableCellspacing(node, value)
	case "_set_table_rules":
		return setTableRules(node, value)
	case "_set_hr_size":
		return setHrSize(node, value)
	case "_set_hr_align":
		return setHrAlign(node, value)
	case "_set_input_width":
		return setInputWidth(node, value)
	case "_set_table_row_align":
		return setTableRowAlign(node, value)
	case "_set_table_row_valign":
		return setTableRowValign(node, value)
	case "_set_table_row_bgcolor":
		return setTableRowBgcolor(node, value)
	case "_set_body_link":
		return setBodyLink(node, value)
	case "_set_basefont_size":
		return setBasefontSize(value)
	case "_set_font_size":
		return setFontSize(node, value)
	case "_set_list_style_type":
		return setListStyleTypeAttr(value)
	case "_set_color":
		return setColor(value)
	case "_set_background_color":
		return setBackgroundColor(value)
	}
	return ""
}

// getCellList is AttributeTranslator::get_cell_list.
func getCellList(node AttrNode) []AttrNode {
	var cells []AttrNode
	collectCells := func(child AttrNode) {
		if child.NodeName() == "td" || child.NodeName() == "th" {
			cells = append(cells, child)
		}
	}
	switch node.NodeName() {
	case "tbody", "tfoot", "thead":
		for _, tr := range node.ChildElements() {
			if tr.NodeName() == "tr" {
				for _, c := range tr.ChildElements() {
					collectCells(c)
				}
			}
		}
	case "tr":
		for _, c := range node.ChildElements() {
			collectCells(c)
		}
	default: // "table"
		for _, child := range node.ChildElements() {
			switch child.NodeName() {
			case "tr":
				for _, c := range child.ChildElements() {
					collectCells(c)
				}
			case "thead", "tbody", "tfoot":
				for _, tr := range child.ChildElements() {
					if tr.NodeName() == "tr" {
						for _, c := range tr.ChildElements() {
							collectCells(c)
						}
					}
				}
			}
		}
	}
	return cells
}

// getValidColor is AttributeTranslator::_get_valid_color.
func getValidColor(value string) string {
	if reValidColor.MatchString(value) {
		return "#" + reValidColor.FindStringSubmatch(value)[1]
	}
	return value
}

var reValidColor = regexp.MustCompile(`(?i)^#?([0-9A-F]{6})$`)

func setColor(value string) string {
	value = getValidColor(value)
	return "color: " + value + ";"
}

func setBackgroundColor(value string) string {
	value = getValidColor(value)
	return "background-color: " + value + ";"
}

func setPxWidth(value string) string {
	v := trimPHP(value)
	if strings.Contains(v, "%") {
		return phpSprintf("width: %s;", v)
	}
	if isNumeric(firstChar(v)) {
		return phpSprintf("width: %spx;", phpFloatCast(v))
	}
	return ""
}

func setPxHeight(value string) string {
	v := trimPHP(value)
	if strings.Contains(v, "%") {
		return phpSprintf("height: %s;", v)
	}
	if isNumeric(firstChar(v)) {
		return phpSprintf("height: %spx;", phpFloatCast(v))
	}
	return ""
}

// firstChar is mb_substr($v, 0, 1).
func firstChar(v string) string {
	r := []rune(v)
	if len(r) == 0 {
		return ""
	}
	return string(r[0])
}

func setTableCellpadding(node AttrNode, value string) string {
	for _, cell := range getCellList(node) {
		AppendStyle(cell, "; padding: "+value+"px;")
	}
	return ""
}

func setTableBorder(value string) string {
	return "border-width: " + value + "px;"
}

func setTableCellspacing(node AttrNode, value string) string {
	style := strings.TrimRight(node.GetAttribute(StyleAttr), ";")
	if phpLooseEqZero(value) {
		style += "; border-collapse: collapse;"
	} else {
		style += "; border-spacing: " + value + "px; border-collapse: separate;"
	}
	return strings.TrimLeft(style, ";")
}

// phpLooseEqZero is PHP's `$value == 0` on a string.
func phpLooseEqZero(value string) bool {
	if isNumeric(value) {
		return phpFloatCast(value) == 0
	}
	return false
}

func setTableRules(node AttrNode, value string) string {
	newStyle := "; border-collapse: collapse;"
	switch value {
	case "none":
		newStyle += "border-style: none;"
	case "groups":
		// FIXME: unsupported
		return ""
	case "rows":
		newStyle += "border-style: solid none solid none; border-width: 1px; "
	case "cols":
		newStyle += "border-style: none solid none solid; border-width: 1px; "
	case "all":
		newStyle += "border-style: solid; border-width: 1px; "
	default:
		// Invalid value
		return ""
	}

	for _, cell := range getCellList(node) {
		style := cell.GetAttribute(StyleAttr)
		style += newStyle
		cell.SetAttribute(StyleAttr, style)
	}

	style := strings.TrimRight(node.GetAttribute(StyleAttr), ";")
	style += "; border-collapse: collapse; "
	return strings.TrimLeft(style, "; ")
}

func setHrSize(node AttrNode, value string) string {
	style := strings.TrimRight(node.GetAttribute(StyleAttr), ";")
	style += "; border-width: " + phpStringify(maxF(0, phpFloatCast(value)-2)) + "; "
	return strings.TrimLeft(style, "; ")
}

func setHrAlign(node AttrNode, value string) string {
	style := strings.TrimRight(node.GetAttribute(StyleAttr), ";")
	width := node.GetAttribute("width")
	if width == "" {
		width = "100%"
	}
	remainder := 100 - phpFloatCast(strings.TrimRight(width, "% "))

	switch value {
	case "left":
		style += "; margin-right: " + phpStringify(remainder) + " %;"
	case "right":
		style += "; margin-left: " + phpStringify(remainder) + " %;"
	case "center":
		style += "; margin-left: auto; margin-right: auto;"
	default:
		return ""
	}
	return strings.TrimLeft(style, "; ")
}

func setInputWidth(node AttrNode, value string) string {
	if value == "" || value == "0" {
		return ""
	}
	if node.HasAttribute("type") {
		t := strings.ToLower(node.GetAttribute("type"))
		if t == "text" || t == "password" {
			return phpSprintf("width: %Fem", float64(phpIntCast(value))*.65+2)
		}
	}
	return phpSprintf("width: %upx;", phpIntCast(value))
}

func setTableRowAlign(node AttrNode, value string) string {
	for _, cell := range getCellList(node) {
		AppendStyle(cell, "; text-align: "+value+";")
	}
	return ""
}

func setTableRowValign(node AttrNode, value string) string {
	for _, cell := range getCellList(node) {
		AppendStyle(cell, "; vertical-align: "+value+";")
	}
	return ""
}

func setTableRowBgcolor(node AttrNode, value string) string {
	value = getValidColor(value)
	for _, cell := range getCellList(node) {
		AppendStyle(cell, "; background-color: "+value+";")
	}
	return ""
}

func setBodyLink(node AttrNode, value string) string {
	value = getValidColor(value)
	for _, a := range node.ElementsByTagName("a") {
		AppendStyle(a, "; color: "+value+";")
	}
	return ""
}

func setBasefontSize(value string) string {
	// FIXME: ? we don't actually set the font size of anything here, just the
	// base size for later modification by <font> tags.
	LastBasefontSize = value
	return ""
}

func setFontSize(node AttrNode, value string) string {
	style := node.GetAttribute(StyleAttr)

	v := Value(value)
	if value != "" && (value[0] == '-' || value[0] == '+') {
		v = phpAdd(LastBasefontSize, int(phpIntCast(value)))
	}

	if lookup, ok := lookupFontSize(v); ok {
		style += "; font-size: " + lookup + ";"
	} else {
		style += "; font-size: " + phpStringify(v) + ";"
	}
	return strings.TrimLeft(style, "; ")
}

// phpAdd is PHP's `$a + $b` on a possibly string basefont size.
func phpAdd(a Value, b int) Value {
	switch x := a.(type) {
	case int:
		return x + b
	case float64:
		return x + float64(b)
	case string:
		if isNumeric(x) {
			if strings.ContainsAny(x, ".eE") {
				return phpFloatCast(x) + float64(b)
			}
			return int(phpIntCast(x)) + b
		}
		// PHP raises a TypeError for non-numeric strings
		return 0
	}
	return b
}

// lookupFontSize looks a value up in the font size table with PHP's array key
// coercion (floats truncate to int keys, canonical integer strings too).
func lookupFontSize(value Value) (string, bool) {
	var key int
	switch x := value.(type) {
	case int:
		key = x
	case float64:
		key = int(floatToInt64(x))
	case string:
		if !isCanonicalIntString(x) {
			return "", false
		}
		key = int(phpIntCast(x))
	default:
		return "", false
	}
	v, ok := fontSizeLookup[key]
	return v, ok
}

// isCanonicalIntString reports whether a string is a canonical PHP integer
// array key ("0", "-3", "12"; not "+3", "03" or "3.0").
func isCanonicalIntString(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	start := i
	if i == len(s) {
		return false
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	if i-start > 1 && s[start] == '0' {
		return false
	}
	return true
}

func setListStyleTypeAttr(value string) string {
	v := trimPHP(value)
	var typ string
	switch v {
	case "1":
		typ = "decimal"
	case "a":
		typ = "lower-alpha"
	case "A":
		typ = "upper-alpha"
	case "i":
		typ = "lower-roman"
	case "I":
		typ = "upper-roman"
	default:
		typ = v
	}
	return "list-style-type: " + typ + ";"
}
