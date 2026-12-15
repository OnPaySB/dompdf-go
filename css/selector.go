package css

import (
	"regexp"
	"strconv"
	"strings"
)

// Selector is the compiled form of one selector: selectorToXpath's XPath query
// (kept for parity dumps), its pseudo-elements, and the sequence of compound
// selectors with their simple tests for the matcher.
type Selector struct {
	Query          string   // the XPath query selectorToXpath builds
	PseudoElements []string // before/after/first-line/first-letter, in order of appearance
	Steps          []SelectorStep
	Valid          bool // false where selectorToXpath returns null

	// pseudoStepSpans are the byte ranges (offset, length) in Query of the
	// generated-content steps ("/*[@before]" etc.) that selectorToXpath
	// appends when firstPass is false; BaseQuery removes them.
	pseudoStepSpans [][2]int
}

// SelectorStep is one compound selector with the combinator that joins it to the
// previous step (' ' descendant, '>' child, '+' adjacent sibling, '~' general
// sibling; 0 on the first step).
type SelectorStep struct {
	Combinator byte
	Name       string // the tag name, "*" when implicit
	Tests      []SimpleTest
}

// SimpleTest is one simple-selector test of a compound selector.
type SimpleTest struct {
	Kind  byte   // '#' id, '.' class, ':' pseudo, '[' attribute
	Name  string // the id, class, pseudo-class or attribute name
	Op    string // attribute operator: "", "=", "~=", "|=", "^=", "$=", "*="
	Value string // the attribute value (trimmed of quotes) or the pseudo argument
}

// SelectorToXpath is Stylesheet::selectorToXpath: it parses a selector into an
// XPath query and the simple tests of its compound selectors. It returns nil for
// invalid selectors.
func (s *Stylesheet) SelectorToXpath(selector string, firstPass bool) *Selector {
	out := &Selector{}
	query := "/"
	pseudoElements := []string{}
	addPseudo := func(el string) {
		for _, p := range pseudoElements {
			if p == el {
				return
			}
		}
		pseudoElements = append(pseudoElements, el)
	}

	delimiters := " >.#+~:[("

	// Add an implicit space at the beginning of the selector if there is no
	// delimiter there already (a byte lookup on possibly empty input).
	if len(selector) == 0 || !byteIn(selector[0], delimiters) {
		selector = " " + selector
	}

	name := "*"
	steps := &out.Steps
	cur := func() *SelectorStep {
		if len(*steps) == 0 {
			*steps = append(*steps, SelectorStep{Combinator: 0, Name: "*"})
		}
		return &(*steps)[len(*steps)-1]
	}
	newStep := func(comb byte, n string) {
		*steps = append(*steps, SelectorStep{Combinator: comb, Name: n})
	}

	// $len counts characters while the loop indexes bytes: multibyte
	// selectors stop early, as in PHP.
	len_ := mbStrlen(selector)
	i := 0

	for i < len_ {
		s := selector[i : i+1][0]
		i++

		tok := ""
		escape := false
		inAttr := false
		inFunc := false

		for i < len_ {
			c := selector[i]
			cPrev := selector[i-1]

			if cPrev == '\\' && !escape {
				escape = true
			} else if escape {
				escape = false
			}

			if !escape && !inFunc && !inAttr && byteIn(c, delimiters) && !(c == cPrev && c == ':') {
				break
			}

			if cPrev == '[' {
				inAttr = true
			}
			if cPrev == '(' {
				inFunc = true
			}

			tok += selector[i : i+1]
			i++

			if !escape && inAttr && c == ']' {
				inAttr = false
				break
			}
			if !escape && inFunc && c == ')' {
				inFunc = false
				break
			}
		}
		tok = ParseString(tok)

		switch s {

		case ' ', '>':
			// descendant and child combinators
			expr := "descendant"
			if s == '>' {
				expr = "child"
			}
			// Tag names are case-insensitive
			if tok == "" {
				name = "*"
			} else {
				name = strToLower(tok)
			}
			query += "/" + expr + "::" + name
			newStep(s, name)

		case '+':
			// next-sibling combinator
			if tok == "" {
				name = "*"
			} else {
				name = strToLower(tok)
			}
			query += "/following-sibling::*[1]"
			if name != "*" {
				query += "[name() = '" + name + "']"
			}
			newStep('+', name)

		case '~':
			// subsequent-sibling combinator
			if tok == "" {
				name = "*"
			} else {
				name = strToLower(tok)
			}
			query += "/following-sibling::" + name
			newStep('~', name)

		case '#':
			if query == "/" {
				query += "/*"
			}
			query += "[@id=\"" + tok + "\"]"
			cur().Tests = append(cur().Tests, SimpleTest{Kind: '#', Name: tok})

		case '.':
			if query == "/" {
				query += "/*"
			}
			query += "[contains(concat(' ', normalize-space(@class), ' '), concat(' ', '" + tok + "', ' '))]"
			cur().Tests = append(cur().Tests, SimpleTest{Kind: '.', Name: tok})

		case ':':
			if query == "/" {
				query += "/*"
			}

			last := false

			// Pseudo-classes
			switch tok {

			case "root":
				query += "[not(parent::*)]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "first-child":
				query += "[not(preceding-sibling::*)]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "last-child":
				query += "[not(following-sibling::*)]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "only-child":
				query += "[not(preceding-sibling::*) and not(following-sibling::*)]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "nth-last-child":
				last = true
				fallthrough
			case "nth-child":
				p := i + 1
				nth := phpTrim(mbSubstr(selector, p, mbStrposLen(selector, ")", i)-p))
				position := "(count(preceding-sibling::*) + 1)"
				if last {
					position = "(count(following-sibling::*) + 1)"
				}
				condition := selectorAnPlusB(nth, position)
				query += "[" + condition + "]"
				test := SimpleTest{Kind: ':', Name: "nth-child", Value: nth}
				if last {
					test.Name = "nth-last-child"
				}
				cur().Tests = append(cur().Tests, test)

			case "first-of-type":
				query += "[not(preceding-sibling::" + name + ")]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok, Value: name})

			case "last-of-type":
				query += "[not(following-sibling::" + name + ")]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok, Value: name})

			case "only-of-type":
				query += "[not(preceding-sibling::" + name + ") and not(following-sibling::" + name + ")]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok, Value: name})

			case "nth-last-of-type":
				last = true
				fallthrough
			case "nth-of-type":
				p := i + 1
				nth := phpTrim(mbSubstr(selector, p, mbStrposLen(selector, ")", i)-p))
				position := "(count(preceding-sibling::" + name + ") + 1)"
				if last {
					position = "(count(following-sibling::" + name + ") + 1)"
				}
				condition := selectorAnPlusB(nth, position)
				query += "[" + condition + "]"
				test := SimpleTest{Kind: ':', Name: "nth-of-type", Value: nth}
				if last {
					test.Name = "nth-last-of-type"
				}
				cur().Tests = append(cur().Tests, test)

			case "empty":
				query += "[not(*) and not(normalize-space())]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "matches":
				p := i + 1
				matchList := phpTrim(mbSubstr(selector, p, mbStrposLen(selector, ")", i)-p))
				// Tag names are case-insensitive
				elements := strings.Split(strToLower(matchList), ",")
				conds := make([]string, 0, len(elements))
				for _, element := range elements {
					element = phpTrim(element)
					conds = append(conds, "name() = '"+element+"'")
				}
				query += "[" + strings.Join(conds, " or ") + "]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok, Value: matchList})

			case "disabled", "checked":
				query += "[@" + tok + "]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "enabled":
				query += "[not(@disabled)]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "link", "any-link":
				query += "[@href]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "visited", "hover", "active", "focus", "focus-visible", "focus-within":
				query += "[false()]"
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: tok})

			case "first-line", ":first-line", "first-letter", ":first-letter":
				el := strings.TrimLeft(tok, ":")
				addPseudo(el)

			case "before", ":before", "after", ":after":
				pos := strings.TrimLeft(tok, ":")
				addPseudo(pos)
				if !firstPass {
					out.pseudoStepSpans = append(out.pseudoStepSpans, [2]int{len(query), len("/*[@" + pos + "]")})
					query += "/*[@" + pos + "]"
				}
				cur().Tests = append(cur().Tests, SimpleTest{Kind: ':', Name: pos})

			default:
				// Invalid or unsupported pseudo-class or pseudo-element
				return nil
			}

		case '[':
			// Attribute selectors
			if query == "/" {
				query += "/*"
			}

			attrDelimiters := "=]~|$^*"
			// The loops run to mb_strlen($tok): a character count used as a
			// byte bound, so multibyte tokens are truncated, as in PHP.
			tokLen := mbStrlen(tok)
			j := 0

			attr := ""
			op := ""
			value := ""

			for j < tokLen {
				if byteIn(tok[j], attrDelimiters) {
					break
				}
				attr += tok[j : j+1]
				j++
			}

			if attr == "" {
				// Selector invalid: Missing attribute name
				return nil
			}

			// isset($tok[$j]) bounds by bytes, not characters.
			if j >= len(tok) {
				// Selector invalid: Missing ] or operator
				return nil
			}

			switch tok[j] {

			case '~', '|', '^', '$', '*':
				op += tok[j : j+1]
				j++
				if j >= len(tok) || tok[j] != '=' {
					// Selector invalid: Incomplete attribute operator
					return nil
				}
				op += tok[j : j+1]

			case '=':
				op = "="
			}

			// Read the attribute value, if required
			if op != "" {
				j++
				for j < tokLen {
					if tok[j] == ']' {
						break
					}
					value += tok[j : j+1]
					j++
				}
			}

			if j >= len(tok) {
				// Selector invalid: Missing ]
				return nil
			}

			value = phpTrim(value, "\"'")

			switch op {

			case "":
				query += "[@" + attr + "]"

			case "=":
				query += "[@" + attr + "=\"" + value + "\"]"

			case "~=":
				if value != "" && !reHasSpace.MatchString(value) {
					query += "[contains(concat(' ', normalize-space(@" + attr + "), ' '), concat(' ', \"" + value + "\", ' '))]"
				} else {
					query += "[false()]"
				}

			case "|=":
				values := strings.Split(value, "-")
				query += "["
				for _, val := range values {
					query += "starts-with(@" + attr + ", \"" + val + "\") or "
				}
				query = phpRTrim(query, " or ") + "]"

			case "^=":
				if value != "" {
					query += "[starts-with(@" + attr + ",\"" + value + "\")]"
				} else {
					query += "[false()]"
				}

			case "$=":
				if value != "" {
					query += "[substring(@" + attr + ", string-length(@" + attr + ")-" +
						strconv.Itoa(len(value)-1) + ")=\"" + value + "\"]"
				} else {
					query += "[false()]"
				}

			case "*=":
				if value != "" {
					query += "[contains(@" + attr + ",\"" + value + "\")]"
				} else {
					query += "[false()]"
				}
			}

			cur().Tests = append(cur().Tests, SimpleTest{Kind: '[', Name: attr, Op: op, Value: value})
		}
	}

	out.Query = query
	out.PseudoElements = pseudoElements
	out.Valid = true
	return out
}

var reHasSpace = regexp.MustCompile(`[\t\n\v\f\r ]`)

// selectorAnPlusB is Stylesheet::selectorAnPlusB: compile an `an+b`, `odd` or
// `even` expression into the XPath condition.
func selectorAnPlusB(expr, position string) string {
	// odd
	if expr == "odd" {
		return "(" + position + " mod 2) = 1"
	}
	// even
	if expr == "even" {
		return "(" + position + " mod 2) = 0"
	}
	// b
	if reAllDigits.MatchString(expr) {
		return position + " = " + expr
	}

	// an+b
	expr = reSpace.ReplaceAllString(expr, "")
	m := reAnPlusB.FindStringSubmatch(expr)
	if m == nil {
		return "false()"
	}
	aText, bText := m[1], m[2]
	a := 1
	if aText != "" {
		if aText != "-" {
			v, err := strconv.Atoi(aText)
			if err == nil {
				a = v
			}
		} else {
			a = -1
		}
	}
	b := 0
	if bText != "" {
		v, err := strconv.Atoi(bText)
		if err == nil {
			b = v
		}
	}

	if b == 0 {
		return "(" + position + " mod " + strconv.Itoa(a) + ") = 0"
	}
	compare := ">="
	if a < 0 {
		compare = "<="
	}
	b2 := -b
	b2Text := strconv.Itoa(b2)
	if b2 >= 0 {
		b2Text = "+" + b2Text
	}
	absA := a
	if absA < 0 {
		absA = -absA
	}
	return "(" + position + " " + compare + " " + strconv.Itoa(b) + ") and (((" + position + " " + b2Text + ") mod " + strconv.Itoa(absA) + ") = 0)"
}

var (
	reAllDigits = regexp.MustCompile(`^[0-9]+$`)
	reSpace     = regexp.MustCompile(`[\t\n\v\f\r ]`)
	reAnPlusB   = regexp.MustCompile(`^(-?[0-9]*)?n([-+]?[0-9]+)?$`)
)
