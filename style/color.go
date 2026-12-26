package style

import (
	"strings"
	"sync"
)

// cssColorNames is Color::$cssColorNames (note: values keep their table case).
var cssColorNames = map[string]string{
	"aliceblue": "F0F8FF", "antiquewhite": "FAEBD7", "aqua": "00FFFF",
	"aquamarine": "7FFFD4", "azure": "F0FFFF", "beige": "F5F5DC",
	"bisque": "FFE4C4", "black": "000000", "blanchedalmond": "FFEBCD",
	"blue": "0000FF", "blueviolet": "8A2BE2", "brown": "A52A2A",
	"burlywood": "DEB887", "cadetblue": "5F9EA0", "chartreuse": "7FFF00",
	"chocolate": "D2691E", "coral": "FF7F50", "cornflowerblue": "6495ED",
	"cornsilk": "FFF8DC", "crimson": "DC143C", "cyan": "00FFFF",
	"darkblue": "00008B", "darkcyan": "008B8B", "darkgoldenrod": "B8860B",
	"darkgray": "A9A9A9", "darkgreen": "006400", "darkgrey": "A9A9A9",
	"darkkhaki": "BDB76B", "darkmagenta": "8B008B", "darkolivegreen": "556B2F",
	"darkorange": "FF8C00", "darkorchid": "9932CC", "darkred": "8B0000",
	"darksalmon": "E9967A", "darkseagreen": "8FBC8F", "darkslateblue": "483D8B",
	"darkslategray": "2F4F4F", "darkslategrey": "2F4F4F", "darkturquoise": "00CED1",
	"darkviolet": "9400D3", "deeppink": "FF1493", "deepskyblue": "00BFFF",
	"dimgray": "696969", "dimgrey": "696969", "dodgerblue": "1E90FF",
	"firebrick": "B22222", "floralwhite": "FFFAF0", "forestgreen": "228B22",
	"fuchsia": "FF00FF", "gainsboro": "DCDCDC", "ghostwhite": "F8F8FF",
	"gold": "FFD700", "goldenrod": "DAA520", "gray": "808080",
	"green": "008000", "greenyellow": "ADFF2F", "grey": "808080",
	"honeydew": "F0FFF0", "hotpink": "FF69B4", "indianred": "CD5C5C",
	"indigo": "4B0082", "ivory": "FFFFF0", "khaki": "F0E68C",
	"lavender": "E6E6FA", "lavenderblush": "FFF0F5", "lawngreen": "7CFC00",
	"lemonchiffon": "FFFACD", "lightblue": "ADD8E6", "lightcoral": "F08080",
	"lightcyan": "E0FFFF", "lightgoldenrodyellow": "FAFAD2", "lightgray": "D3D3D3",
	"lightgreen": "90EE90", "lightgrey": "D3D3D3", "lightpink": "FFB6C1",
	"lightsalmon": "FFA07A", "lightseagreen": "20B2AA", "lightskyblue": "87CEFA",
	"lightslategray": "778899", "lightslategrey": "778899", "lightsteelblue": "B0C4DE",
	"lightyellow": "FFFFE0", "lime": "00FF00", "limegreen": "32CD32",
	"linen": "FAF0E6", "magenta": "FF00FF", "maroon": "800000",
	"mediumaquamarine": "66CDAA", "mediumblue": "0000CD", "mediumorchid": "BA55D3",
	"mediumpurple": "9370DB", "mediumseagreen": "3CB371", "mediumslateblue": "7B68EE",
	"mediumspringgreen": "00FA9A", "mediumturquoise": "48D1CC", "mediumvioletred": "C71585",
	"midnightblue": "191970", "mintcream": "F5FFFA", "mistyrose": "FFE4E1",
	"moccasin": "FFE4B5", "navajowhite": "FFDEAD", "navy": "000080",
	"oldlace": "FDF5E6", "olive": "808000", "olivedrab": "6B8E23",
	"orange": "FFA500", "orangered": "FF4500", "orchid": "DA70D6",
	"palegoldenrod": "EEE8AA", "palegreen": "98FB98", "paleturquoise": "AFEEEE",
	"palevioletred": "DB7093", "papayawhip": "FFEFD5", "peachpuff": "FFDAB9",
	"peru": "CD853F", "pink": "FFC0CB", "plum": "DDA0DD",
	"powderblue": "B0E0E6", "purple": "800080", "red": "FF0000",
	"rosybrown": "BC8F8F", "royalblue": "4169E1", "saddlebrown": "8B4513",
	"salmon": "FA8072", "sandybrown": "F4A460", "seagreen": "2E8B57",
	"seashell": "FFF5EE", "sienna": "A0522D", "silver": "C0C0C0",
	"skyblue": "87CEEB", "slateblue": "6A5ACD", "slategray": "708090",
	"slategrey": "708090", "snow": "FFFAFA", "springgreen": "00FF7F",
	"steelblue": "4682B4", "tan": "D2B48C", "teal": "008080",
	"thistle": "D8BFD8", "tomato": "FF6347", "turquoise": "40E0D0",
	"violet": "EE82EE", "wheat": "F5DEB3", "white": "FFFFFF",
	"whitesmoke": "F5F5F5", "yellow": "FFFF00", "yellowgreen": "9ACD32",
}

// colorCache is Color::parse's static cache (invalid values are not cached).
var colorCache sync.Map // string -> Value

// ColorParse is Color::parse: returns a *Color, the string "transparent", or
// nil for invalid values. *Color values are returned unchanged.
func ColorParse(color Value) Value {
	if color == nil {
		return nil
	}
	if _, ok := color.(*Color); ok {
		return color
	}
	str, ok := color.(string)
	if !ok {
		return nil
	}
	c := strings.ToLower(str)
	if v, ok := colorCache.Load(c); ok {
		return v
	}

	if c == "transparent" {
		colorCache.Store(c, c)
		return c
	}

	if hex, ok := cssColorNames[c]; ok {
		v := GetArray(hex, 1.0)
		colorCache.Store(c, v)
		return v
	}

	if mbStrAt(c, 0) == '#' {
		length := mbLen(c)
		alpha := 1.0

		// #rgb format (PHP accesses bytes at fixed offsets here)
		if length == 4 && len(c) >= 4 {
			v := GetArray(string([]byte{c[1], c[1], c[2], c[2], c[3], c[3]}), 1.0)
			colorCache.Store(c, v)
			return v
		}

		// #rgba format
		if length == 5 && len(c) >= 5 {
			if isHexDigit(c[4]) {
				alpha = phpRound(float64(hexDec(string([]byte{c[4], c[4]})))/255, 2, phpRoundHalfUp)
			}
			v := GetArray(string([]byte{c[1], c[1], c[2], c[2], c[3], c[3]}), alpha)
			colorCache.Store(c, v)
			return v
		}

		// #rrggbb format
		if length == 7 {
			v := GetArray(mbSubstr(c, 1, 6), 1.0)
			colorCache.Store(c, v)
			return v
		}

		// #rrggbbaa format
		if length == 9 {
			if isHexDigitString(mbSubstr(c, 7, 2)) {
				alpha = phpRound(float64(hexDec(mbSubstr(c, 7, 2)))/255, 2, phpRoundHalfUp)
			}
			v := GetArray(mbSubstr(c, 1, 6), alpha)
			colorCache.Store(c, v)
			return v
		}

		return nil
	}

	// rgb( r g b [/α] ) / rgb( r,g,b[,α] ) format and alias rgba()
	if mbStrPrefix(c, "rgb(") || mbStrPrefix(c, "rgba(") {
		i := mbStrpos(c, "(")
		j := mbStrpos(c, ")")
		if i < 0 || j < 0 {
			return nil
		}
		valueDecl := strings.TrimSpace(mbSubstr(c, i+1, j-i-1))

		var triplet []string
		var alpha Value
		if !strings.Contains(valueDecl, ",") {
			// Space-separated values syntax `r g b` or `r g b / α`
			parts := pregSplitFunc(valueDecl, "/")
			triplet = pregSplitSpace(parts[0])
			if len(parts) > 1 {
				alpha = parts[1]
			} else {
				alpha = 1.0
			}
		} else {
			// Comma-separated values syntax `r, g, b` or `r, g, b, α`
			parts := pregSplitFunc(valueDecl, ",")
			if len(parts) > 3 {
				triplet = parts[:3]
				alpha = parts[3]
			} else {
				triplet = parts
				alpha = 1.0
			}
		}

		if len(triplet) != 3 {
			return nil
		}

		// Parse alpha value
		var alphaF float64
		if as, ok := alpha.(string); ok && strings.Contains(as, "%") {
			alphaF = phpFloatCast(as) / 100
		} else {
			alphaF = floatvalPHP(alpha)
		}
		alphaF = clampFloat(alphaF, 0.0, 1.0)

		out := make([]Value, 3)
		for i, cv := range triplet {
			if strings.Contains(cv, "%") {
				out[i] = phpRound(phpFloatCast(cv)*2.55, 0, phpRoundHalfUp)
			} else {
				out[i] = cv
			}
		}

		v := GetArray(phpSprintfHex(out[0])+phpSprintfHex(out[1])+phpSprintfHex(out[2]), alphaF)
		colorCache.Store(c, v)
		return v
	}

	// cmyk( c,m,y,k ) format
	if mbStrPrefix(c, "cmyk(") {
		i := mbStrpos(c, "(")
		j := mbStrpos(c, ")")
		if i < 0 || j < 0 {
			return nil
		}
		values := strings.Split(mbSubstr(c, i+1, j-i-1), ",")
		if len(values) != 4 {
			return nil
		}
		comps := make([]Value, 4)
		for k, cv := range values {
			comps[k] = clampFloat(phpFloatCast(strings.TrimSpace(cv)), 0.0, 1.0)
		}
		v := GetArray(comps, 1.0)
		colorCache.Store(c, v)
		return v
	}

	// Invalid or unsupported color format
	return nil
}

// GetArray is Color::getArray: builds the PHP color array. color is either a
// 6-character hex string or 4 CMYK components (a []Value of 4 floats).
func GetArray(color Value, alpha float64) *Color {
	if comps, ok := color.([]Value); ok {
		c := &Color{CMYK: true, Valid: true, Alpha: alpha}
		copy(c.Comp[:], comps[:4])
		c.Hex = "cmyk(" + phpStringify(comps[0]) + "," + phpStringify(comps[1]) + "," +
			phpStringify(comps[2]) + "," + phpStringify(comps[3]) + ")"
		return c
	}

	c := &Color{Alpha: alpha}
	s, _ := color.(string)
	if !isHexDigitString(s) || mbLen(s) != 6 {
		// invalid color value ... expected 6-character hex
		return c
	}
	c.Comp[0] = phpDivInt(hexDec(s[0:2]), 0xff)
	c.Comp[1] = phpDivInt(hexDec(s[2:4]), 0xff)
	c.Comp[2] = phpDivInt(hexDec(s[4:6]), 0xff)
	c.Valid = true
	c.Hex = "#" + s + phpSprintfHex(phpRound(alpha*255, 0, phpRoundHalfUp))
	return c
}

// phpDivInt is PHP's int / int division: an int when evenly divisible, a float
// otherwise.
func phpDivInt(a, b int) Value {
	if a%b == 0 {
		return a / b
	}
	return float64(a) / float64(b)
}

func hexDec(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		d, ok := hexVal(s[i])
		if !ok {
			break
		}
		n = n*16 + int(d)
	}
	return n
}

func hexVal(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	}
	return 0, false
}

func isHexDigit(c byte) bool {
	_, ok := hexVal(c)
	return ok
}

func isHexDigitString(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHexDigit(s[i]) {
			return false
		}
	}
	return true
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// pregSplitFunc splits on sep ("," or "/") surrounded by optional whitespace,
// as PHP preg_split("/\s*,\s*/", ...) does, keeping empty fields.
func pregSplitFunc(s, sep string) []string {
	var out []string
	for {
		i := strings.Index(s, sep)
		if i < 0 {
			out = append(out, s)
			return out
		}
		head := strings.TrimRightFunc(s[:i], isSpaceRune)
		tail := strings.TrimLeftFunc(s[i+len(sep):], isSpaceRune)
		out = append(out, head)
		s = tail
	}
}

// pregSplitSpace splits on /\s+/, keeping empty fields as preg_split does.
func pregSplitSpace(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) {
			out = append(out, s[start:i])
			break
		}
		if isPHPSpace(s[i]) {
			out = append(out, s[start:i])
			for i < len(s) && isPHPSpace(s[i]) {
				i++
			}
			start = i
			i--
		}
	}
	return out
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f'
}

// mbLen is mb_strlen for UTF-8.
func mbLen(s string) int { return len([]rune(s)) }

// mbStrAt is a byte-offset string access, PHP's $s[$i], which indexes UTF-8
// bytes. Returns 0 past the end (PHP warns and yields "").
func mbStrAt(s string, byteIndex int) rune {
	if byteIndex < 0 || byteIndex >= len(s) {
		return 0
	}
	return rune(s[byteIndex])
}

// mbSubstr is mb_substr for UTF-8 (character offsets).
func mbSubstr(s string, start, length int) string {
	r := []rune(s)
	if start < 0 {
		start += len(r)
	}
	if start < 0 {
		start = 0
	}
	if start > len(r) {
		return ""
	}
	end := len(r)
	if length >= 0 && start+length < end {
		end = start + length
	}
	return string(r[start:end])
}

// mbStrpos is mb_strpos for UTF-8: character offset of the first occurrence.
func mbStrpos(s, needle string) int {
	r := []rune(s)
	n := []rune(needle)
	for i := 0; i+len(n) <= len(r); i++ {
		if string(r[i:i+len(n)]) == needle {
			return i
		}
	}
	return -1
}

// mbStrPrefix reports whether s starts with prefix (ASCII case-sensitive, as
// PHP's substr comparison).
func mbStrPrefix(s, prefix string) bool {
	return strings.HasPrefix(s, prefix)
}
