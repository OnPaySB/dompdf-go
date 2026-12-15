package html

// Element property masks, from masterminds/html5's Elements.php.
const (
	knownElement    = 1
	textRaw         = 2
	textRCDATA      = 4
	voidTag         = 8
	autocloseP      = 16
	textPlaintext   = 32
	blockTag        = 64
	blockOnlyInline = 128
)

// elementMasks is Elements::$html5 (plus the legacy entries), name to mask.
var elementMasks = map[string]int{
	"a": 1, "abbr": 1, "address": 65, "area": 9, "article": 81, "aside": 81, "audio": 1,
	"b": 1, "base": 9, "bdi": 1, "bdo": 1, "blockquote": 81, "body": 1, "br": 9, "button": 1,
	"canvas": 65, "caption": 1, "cite": 1, "code": 1, "col": 9, "colgroup": 1, "command": 9,
	"datalist": 1, "dd": 65, "del": 1, "details": 17, "dfn": 1, "dialog": 17, "div": 81,
	"dl": 81, "dt": 1, "em": 1, "embed": 9, "fieldset": 81, "figcaption": 81, "figure": 81,
	"footer": 81, "form": 81, "h1": 81, "h2": 81, "h3": 81, "h4": 81, "h5": 81, "h6": 81,
	"head": 1, "header": 81, "hgroup": 81, "hr": 73, "html": 1, "i": 1, "iframe": 3, "img": 9,
	"input": 9, "kbd": 1, "ins": 1, "keygen": 9, "label": 1, "legend": 1, "li": 1, "link": 9,
	"map": 1, "mark": 1, "menu": 17, "meta": 9, "meter": 1, "nav": 17, "noscript": 65,
	"object": 1, "ol": 81, "optgroup": 1, "option": 1, "output": 65, "p": 209, "param": 9,
	"pre": 81, "progress": 1, "q": 1, "rp": 1, "rt": 1, "ruby": 1, "s": 1, "samp": 1,
	"script": 3, "section": 81, "select": 1, "small": 1, "source": 9, "span": 1, "strong": 1,
	"style": 3, "sub": 1, "summary": 17, "sup": 1, "table": 65, "tbody": 1, "td": 1,
	"textarea": 5, "tfoot": 65, "th": 1, "thead": 1, "time": 1, "title": 5, "tr": 1,
	"track": 9, "u": 1, "ul": 81, "var": 1, "video": 1, "wbr": 9,

	"basefont": 8, "bgsound": 8, "noframes": 2, "frame": 9, "frameset": 1, "center": 16,
	"dir": 16, "listing": 16, "plaintext": 48, "applet": 0, "marquee": 0, "isindex": 8,
	"xmp": 20, "noembed": 2,
}

// elementMask is Elements::element: the property mask of a tag name, 0 when unknown.
func elementMask(name string) int { return elementMasks[name] }

// isA is Elements::isA.
func isA(name string, mask int) bool { return elementMasks[name]&mask != 0 }

// isHtml5Element is Elements::isHtml5Element.
func isHtml5Element(name string) bool {
	_, ok := elementMasks[name]
	return ok
}

// optionalEndElementsParentsToClose is Elements::$optionalEndElementsParentsToClose: start tags
// that close optional-end-tag parents when the current element is one.
var optionalEndElementsParentsToClose = map[string][]string{
	"tr":    {"td", "tr"},
	"td":    {"td", "th"},
	"th":    {"td", "th"},
	"tfoot": {"td", "th", "tr", "tbody", "thead"},
	"tbody": {"td", "th", "tr", "thead"},
}

// treeRulesTags are the tags TreeBuildingRules handles specially (sibling insertion).
var treeRulesTags = map[string]bool{
	"li": true, "dd": true, "dt": true, "rt": true, "rp": true,
	"tr": true, "th": true, "td": true, "thead": true, "tfoot": true, "tbody": true,
	"table": true, "optgroup": true, "option": true,
}

// treeRulesMatch is the closeIfCurrentMatches list per tag, from TreeBuildingRules::evaluate.
var treeRulesMatch = map[string][]string{
	"li":       {"li"},
	"dt":       {"dt", "dd"},
	"dd":       {"dt", "dd"},
	"rt":       {"rt", "rp"},
	"rp":       {"rt", "rp"},
	"optgroup": {"optgroup"},
	"option":   {"option"},
	"tr":       {"tr"},
	"td":       {"th", "td"},
	"th":       {"th", "td"},
	"tbody":    {"thead", "tfoot", "tbody"},
	"thead":    {"thead", "tfoot", "tbody"},
	"tfoot":    {"thead", "tfoot", "tbody"},
	"table":    {"thead", "tfoot", "tbody"},
}

// The tables below are libxml2 2.10.4's HTMLparser.c, for the reparse dompdf runs over
// masterminds' serialization.

// xmlStartClose is htmlStartClose: entry {oldTag, newTag} means a start tag closes an open one.
var xmlStartClose = map[string]bool{}

func init() {
	for _, e := range [][2]string{
		{"a", "a"}, {"a", "fieldset"}, {"a", "table"}, {"a", "td"}, {"a", "th"},
		{"address", "dd"}, {"address", "dl"}, {"address", "dt"}, {"address", "form"}, {"address", "li"}, {"address", "ul"},
		{"b", "center"}, {"b", "p"}, {"b", "td"}, {"b", "th"},
		{"big", "p"},
		{"caption", "col"}, {"caption", "colgroup"}, {"caption", "tbody"}, {"caption", "tfoot"}, {"caption", "thead"}, {"caption", "tr"},
		{"col", "col"}, {"col", "colgroup"}, {"col", "tbody"}, {"col", "tfoot"}, {"col", "thead"}, {"col", "tr"},
		{"colgroup", "colgroup"}, {"colgroup", "tbody"}, {"colgroup", "tfoot"}, {"colgroup", "thead"}, {"colgroup", "tr"},
		{"dd", "dt"},
		{"dir", "dd"}, {"dir", "dl"}, {"dir", "dt"}, {"dir", "form"}, {"dir", "ul"},
		{"dl", "form"}, {"dl", "li"},
		{"dt", "dd"}, {"dt", "dl"},
		{"font", "center"}, {"font", "td"}, {"font", "th"},
		{"form", "form"},
		{"h1", "fieldset"}, {"h1", "form"}, {"h1", "li"}, {"h1", "p"}, {"h1", "table"},
		{"h2", "fieldset"}, {"h2", "form"}, {"h2", "li"}, {"h2", "p"}, {"h2", "table"},
		{"h3", "fieldset"}, {"h3", "form"}, {"h3", "li"}, {"h3", "p"}, {"h3", "table"},
		{"h4", "fieldset"}, {"h4", "form"}, {"h4", "li"}, {"h4", "p"}, {"h4", "table"},
		{"h5", "fieldset"}, {"h5", "form"}, {"h5", "li"}, {"h5", "p"}, {"h5", "table"},
		{"h6", "fieldset"}, {"h6", "form"}, {"h6", "li"}, {"h6", "p"}, {"h6", "table"},
		{"head", "a"}, {"head", "abbr"}, {"head", "acronym"}, {"head", "address"}, {"head", "b"},
		{"head", "bdo"}, {"head", "big"}, {"head", "blockquote"}, {"head", "body"}, {"head", "br"},
		{"head", "center"}, {"head", "cite"}, {"head", "code"}, {"head", "dd"}, {"head", "dfn"},
		{"head", "dir"}, {"head", "div"}, {"head", "dl"}, {"head", "dt"}, {"head", "em"},
		{"head", "fieldset"}, {"head", "font"}, {"head", "form"}, {"head", "frameset"},
		{"head", "h1"}, {"head", "h2"}, {"head", "h3"}, {"head", "h4"}, {"head", "h5"}, {"head", "h6"},
		{"head", "hr"}, {"head", "i"}, {"head", "iframe"}, {"head", "img"}, {"head", "kbd"},
		{"head", "li"}, {"head", "listing"}, {"head", "map"}, {"head", "menu"}, {"head", "ol"},
		{"head", "p"}, {"head", "pre"}, {"head", "q"}, {"head", "s"}, {"head", "samp"},
		{"head", "small"}, {"head", "span"}, {"head", "strike"}, {"head", "strong"},
		{"head", "sub"}, {"head", "sup"}, {"head", "table"}, {"head", "tt"}, {"head", "u"},
		{"head", "ul"}, {"head", "var"}, {"head", "xmp"},
		{"hr", "form"},
		{"i", "center"}, {"i", "p"}, {"i", "td"}, {"i", "th"},
		{"legend", "fieldset"},
		{"li", "li"},
		{"link", "body"}, {"link", "frameset"},
		{"listing", "dd"}, {"listing", "dl"}, {"listing", "dt"}, {"listing", "fieldset"},
		{"listing", "form"}, {"listing", "li"}, {"listing", "table"}, {"listing", "ul"},
		{"menu", "dd"}, {"menu", "dl"}, {"menu", "dt"}, {"menu", "form"}, {"menu", "ul"},
		{"ol", "form"}, {"ol", "ul"},
		{"option", "optgroup"}, {"option", "option"},
		{"p", "address"}, {"p", "blockquote"}, {"p", "body"}, {"p", "caption"}, {"p", "center"},
		{"p", "col"}, {"p", "colgroup"}, {"p", "dd"}, {"p", "dir"}, {"p", "div"}, {"p", "dl"},
		{"p", "dt"}, {"p", "fieldset"}, {"p", "form"}, {"p", "frameset"}, {"p", "h1"}, {"p", "h2"},
		{"p", "h3"}, {"p", "h4"}, {"p", "h5"}, {"p", "h6"}, {"p", "head"}, {"p", "hr"}, {"p", "li"},
		{"p", "listing"}, {"p", "menu"}, {"p", "ol"}, {"p", "p"}, {"p", "pre"}, {"p", "table"},
		{"p", "tbody"}, {"p", "td"}, {"p", "tfoot"}, {"p", "th"}, {"p", "title"}, {"p", "tr"},
		{"p", "ul"}, {"p", "xmp"},
		{"pre", "dd"}, {"pre", "dl"}, {"pre", "dt"}, {"pre", "fieldset"}, {"pre", "form"},
		{"pre", "li"}, {"pre", "table"}, {"pre", "ul"},
		{"s", "p"},
		{"script", "noscript"},
		{"small", "p"},
		{"span", "td"}, {"span", "th"},
		{"strike", "p"},
		{"style", "body"}, {"style", "frameset"},
		{"tbody", "tbody"}, {"tbody", "tfoot"},
		{"td", "tbody"}, {"td", "td"}, {"td", "tfoot"}, {"td", "th"}, {"td", "tr"},
		{"tfoot", "tbody"},
		{"th", "tbody"}, {"th", "td"}, {"th", "tfoot"}, {"th", "th"}, {"th", "tr"},
		{"thead", "tbody"}, {"thead", "tfoot"},
		{"title", "body"}, {"title", "frameset"},
		{"tr", "tbody"}, {"tr", "tfoot"}, {"tr", "tr"},
		{"tt", "p"},
		{"u", "p"}, {"u", "td"}, {"u", "th"},
		{"ul", "address"}, {"ul", "form"}, {"ul", "menu"}, {"ul", "ol"}, {"ul", "pre"},
		{"xmp", "dd"}, {"xmp", "dl"}, {"xmp", "dt"}, {"xmp", "fieldset"}, {"xmp", "form"},
		{"xmp", "li"}, {"xmp", "table"}, {"xmp", "ul"},
	} {
		xmlStartClose[e[0]+"\x00"+e[1]] = true
	}
}

// xmlCheckAutoClose is htmlCheckAutoClose: whether a start tag closes an open element.
func xmlCheckAutoClose(newtag, oldtag string) bool {
	return xmlStartClose[oldtag+"\x00"+newtag]
}

// xmlEndPriority is htmlEndPriority: misplaced end tags only close elements at or below their
// priority.
func xmlEndPriority(name string) int {
	switch name {
	case "div":
		return 150
	case "td", "th":
		return 160
	case "tr":
		return 170
	case "thead", "tbody", "tfoot":
		return 180
	case "table":
		return 190
	case "head", "body":
		return 200
	case "html":
		return 220
	}
	return 100
}

// xmlEmptyElements is the html40ElementTable entries with empty = 1: start tags that are closed
// immediately. HTML5-only elements (source, track, wbr, embed, command, ...) are not in libxml's
// HTML 4.0 table at all, so libxml nests their content.
var xmlEmptyElements = map[string]bool{
	"area": true, "base": true, "basefont": true, "bgsound": true, "br": true, "col": true,
	"frame": true, "hr": true, "img": true, "input": true, "isindex": true, "keygen": true,
	"link": true, "meta": true, "param": true,
}

// xmlHeadElements is the head-content set of htmlCheckImplied.
var xmlHeadElements = map[string]bool{
	"script": true, "style": true, "meta": true, "link": true, "title": true, "base": true,
}

// xmlBoolAttrs is libxml's set of boolean attributes (the HTML 4.0 %bool ones): a valueless
// attribute's value is its name. Other valueless attributes get an empty value.
var xmlBoolAttrs = map[string]bool{
	"checked": true, "selected": true, "disabled": true, "readonly": true, "multiple": true,
	"ismap": true, "declare": true, "noresize": true, "nowrap": true, "noshade": true,
	"compact": true, "defer": true,
}
