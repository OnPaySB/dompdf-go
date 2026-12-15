package css

// Matching, the other half of Stylesheet::selectorToXpath. Stylesheet::
// apply_styles evaluates each rule's query with DOMXPath over the document and
// merges the rule onto the matched elements; this file reproduces exactly that
// element set in Go. The query is the spec: the matcher evaluates the generated
// XPath (the subset selectorToXpath emits) with XPath 1.0 semantics as libxml
// implements them, so quirks of the generated text — the `/*` root fallback,
// byte counts in `$=`, `rtrim` of `|=`, literals broken by embedded quotes,
// `false()` pseudo-classes, the `an+b` conditions — are reproduced by
// construction instead of reimplemented per operator.
//
// A selector with pseudo-elements (::before, ::after, ::first-line,
// ::first-letter) matches on its remaining parts: the generated-content steps
// ("/*[@before]" etc.) selectorToXpath appends when firstPass is false are not
// part of matching, exactly as apply_styles' generated-content pass matches on
// the first-pass query. BaseQuery strips them; Matches and MatchAll use it.
// Where the query is not valid XPath (DOMXPath::query returns false) the rule
// matches nothing, as in apply_styles.

import (
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/onpaysb/dompdf-go/html"
)

// EvalQuery evaluates a selectorToXpath query over the document as DOMXPath
// would and returns the matched elements in document order. ok is false where
// DOMXPath::query would return false (invalid XPath): the rule then matches
// nothing.
func EvalQuery(doc *html.Document, query string) (nodes []int32, ok bool) {
	q, ok := compileQuery(query)
	if !ok {
		return nil, false
	}
	for _, n := range ElementOrder(doc) {
		if q.matches(doc, n) {
			nodes = append(nodes, n)
		}
	}
	return nodes, true
}

// Matches reports whether node is in the element set DOMXPath returns for the
// selector's query. Pseudo-element tests do not filter matching; the query is
// the base (first-pass) one. An invalid query matches nothing.
func (s *Selector) Matches(doc *html.Document, node int32) bool {
	if node < 0 || int(node) >= len(doc.Nodes) || doc.Nodes[node].Type != html.ElementNode {
		return false
	}
	q, ok := compileQuery(s.BaseQuery())
	return ok && q.matches(doc, node)
}

// MatchAll returns every element the selector matches, in document order.
func (s *Selector) MatchAll(doc *html.Document) []int32 {
	q, ok := compileQuery(s.BaseQuery())
	if !ok {
		return nil
	}
	var out []int32
	for _, n := range ElementOrder(doc) {
		if q.matches(doc, n) {
			out = append(out, n)
		}
	}
	return out
}

// BaseQuery is the first-pass query of selectorToXpath: Query without the
// generated-content steps of ::before and ::after, i.e. what the selector
// matches in the document itself.
func (s *Selector) BaseQuery() string {
	if len(s.pseudoStepSpans) == 0 {
		return s.Query
	}
	var b strings.Builder
	prev := 0
	for _, sp := range s.pseudoStepSpans {
		b.WriteString(s.Query[prev:sp[0]])
		prev = sp[0] + sp[1]
	}
	b.WriteString(s.Query[prev:])
	return b.String()
}

// ElementOrder returns the element nodes in document order, the numbering the
// parity harness compares with DOMXPath's document order.
func ElementOrder(doc *html.Document) []int32 {
	out := make([]int32, 0, len(doc.Nodes))
	var walk func(n int32)
	walk = func(n int32) {
		for c := doc.Nodes[n].FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
			if doc.Nodes[c].Type == html.ElementNode {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(0)
	return out
}

// ---------------------------------------------------------------------------
// Compiled query

// compileQuery parses a query once per process; nil means invalid XPath.
var queryCache sync.Map // string -> *compiledQuery

func compileQuery(query string) (*compiledQuery, bool) {
	if v, ok := queryCache.Load(query); ok {
		q := v.(*compiledQuery)
		return q, q != nil
	}
	q := parseQuery(query)
	queryCache.Store(query, q)
	return q, q != nil
}

// compiledQuery is a query as a chain of steps matched right to left. Every
// selectorToXpath query starts with "//" (XPath's /descendant-or-self::node()/),
// so the first step's context set is all nodes; where the query starts with a
// single "/" (no generated selector does) the context is the root node only.
type compiledQuery struct {
	allNodes bool // the query starts with "//"
	steps    []qStep
}

// qStep is one step of a location path. pos is the positional predicate of
// `following-sibling::*[1]`-style steps (0 when absent).
type qStep struct {
	axis  byte // ' ' descendant, '>' child, '~' following-sibling
	name  string
	pos   int
	preds []*xExpr
}

// matches reports whether node matches the whole path, i.e. is in the node-set
// DOMXPath returns for the query.
func (q *compiledQuery) matches(doc *html.Document, node int32) bool {
	if len(q.steps) == 0 {
		// "//" alone: every node; "/" alone: the root node only. Neither is
		// generated; only elements can match.
		return q.allNodes
	}
	return q.matchStep(doc, node, len(q.steps)-1)
}

func (q *compiledQuery) matchStep(doc *html.Document, node int32, i int) bool {
	if doc.Nodes[node].Type != html.ElementNode {
		return false
	}
	st := q.steps[i]
	if st.name != "" && st.name != "*" && doc.Nodes[node].Name != st.name {
		return false
	}
	ev := &xEval{doc: doc}
	for _, p := range st.preds {
		if !evalExpr(p, ev, node).toBool() {
			return false
		}
	}
	if i == 0 {
		// The prefix is the implicit context of the query: every node for
		// "//", the document node for "/".
		if q.allNodes {
			switch st.axis {
			case ' ', '>':
				// descendant:: or child:: of some node: every element is a
				// descendant and a child of its parent (or of the root).
				return true
			case '~':
				// The context nodes may be text and comment siblings too:
				// node matches `following-sibling::*[n]` when some preceding
				// sibling has exactly n-1 element siblings between it and node.
				if st.pos == 0 {
					return doc.Nodes[node].PrevSibling >= 0
				}
				return existsPrevSiblingElemsBetween(doc, node, st.pos-1)
			}
			return false
		}
		switch st.axis {
		case ' ': // descendant:: of the document node: every element
			return true
		case '>': // child:: of the document node
			return doc.Nodes[node].Parent == 0
		default: // the document node has no siblings
			return false
		}
	}
	switch st.axis {
	case ' ':
		for a := doc.Nodes[node].Parent; a > 0; a = doc.Nodes[a].Parent {
			if q.matchStep(doc, a, i-1) {
				return true
			}
		}
		return false
	case '>':
		p := doc.Nodes[node].Parent
		return p > 0 && q.matchStep(doc, p, i-1)
	case '~':
		if st.pos > 0 {
			// `following-sibling::*[1]`: node is the pos-th following element
			// sibling of the previous step's match iff that match is node's
			// pos-th preceding element sibling.
			p := nthPrevElemSibling(doc, node, st.pos)
			return p >= 0 && q.matchStep(doc, p, i-1)
		}
		for p := prevElemSibling(doc, node); p >= 0; p = prevElemSibling(doc, p) {
			if q.matchStep(doc, p, i-1) {
				return true
			}
		}
		return false
	}
	return false
}

// existsPrevSiblingElemsBetween reports whether some preceding sibling node of
// node (any type: element, text, comment) has exactly m element siblings
// strictly between it and node. This is `following-sibling::*[m+1]` with every
// node as the context, as in the first step after the "//" of a query.
func existsPrevSiblingElemsBetween(doc *html.Document, node int32, m int) bool {
	for y := doc.Nodes[node].PrevSibling; y >= 0; y = doc.Nodes[y].PrevSibling {
		between := 0
		for z := doc.Nodes[y].NextSibling; z >= 0 && z != node; z = doc.Nodes[z].NextSibling {
			if doc.Nodes[z].Type == html.ElementNode {
				between++
			}
		}
		if between == m {
			return true
		}
	}
	return false
}

func prevElemSibling(doc *html.Document, n int32) int32 {
	for p := doc.Nodes[n].PrevSibling; p >= 0; p = doc.Nodes[p].PrevSibling {
		if doc.Nodes[p].Type == html.ElementNode {
			return p
		}
	}
	return -1
}

// nthPrevElemSibling is the nth preceding element sibling (1 = the nearest):
// node is the nth following element sibling of its result.
func nthPrevElemSibling(doc *html.Document, n int32, k int) int32 {
	p := n
	for i := 0; i < k; i++ {
		p = prevElemSibling(doc, p)
		if p < 0 {
			return -1
		}
	}
	return p
}

// ---------------------------------------------------------------------------
// Query parser: the XPath 1.0 subset selectorToXpath generates. Anything
// outside it is invalid here and matches nothing; DOMXPath::query only ever
// sees generated queries.

type qParser struct {
	q string
	i int
}

func parseQuery(query string) *compiledQuery {
	p := &qParser{q: query}
	p.skipWS()
	if !p.takeByte('/') {
		return nil
	}
	q := &compiledQuery{}
	// "//" is XPath's /descendant-or-self::node()/: every query selectorToXpath
	// builds starts with it.
	if p.takeByte('/') {
		q.allNodes = true
	}
	first := true
	for {
		p.skipWS()
		if p.i >= len(p.q) {
			break
		}
		if !first && !p.takeByte('/') {
			return nil
		}
		first = false
		st, ok := p.parseStep()
		if !ok {
			return nil
		}
		q.steps = append(q.steps, st)
	}
	return q
}

func (p *qParser) parseStep() (qStep, bool) {
	st := qStep{axis: '>'}
	name, isName := p.parseName()
	if isName && p.takeString("::") {
		switch name {
		case "descendant":
			st.axis = ' '
		case "child":
			st.axis = '>'
		case "following-sibling":
			st.axis = '~'
		case "preceding-sibling", "parent", "ancestor", "ancestor-or-self",
			"descendant-or-self", "self", "attribute", "namespace":
			return st, false // not generated at step position
		default:
			return st, false
		}
		if !p.parseNameTest(&st.name) {
			return st, false
		}
	} else {
		// "*"/name alone is a child step ("/*" of the root fallback and the
		// generated-content step "/*[@before]").
		p.i -= len(name)
		if !p.parseNameTest(&st.name) {
			return st, false
		}
	}
	// Predicates; the first may be the positional predicate of
	// `following-sibling::*[1]`.
	for p.skipWS(); p.i < len(p.q) && p.q[p.i] == '['; p.skipWS() {
		p.i++
		e, ok := p.parseExpr()
		if !ok || !p.takeByte(']') {
			return st, false
		}
		if e.kind == 'n' {
			// Positional predicates are generated only as
			// `following-sibling::*[1]`; this cannot occur otherwise.
			n := int(e.num)
			if st.axis != '~' || st.pos != 0 || len(st.preds) > 0 || e.num != float64(n) || n < 1 {
				return st, false
			}
			st.pos = n
			continue
		}
		st.preds = append(st.preds, e)
	}
	return st, true
}

// parseNameTest parses "*" or a name into name ("*" for any).
func (p *qParser) parseNameTest(name *string) bool {
	p.skipWS()
	if p.takeByte('*') {
		*name = "*"
		return true
	}
	n, ok := p.parseName()
	if !ok {
		return false
	}
	*name = n
	return true
}

// parseName parses an XML name without colons (a colon makes the name a QName
// with an unregistered prefix, which DOMXPath rejects). A raw non-UTF-8 byte
// makes the name invalid, as in libxml.
func (p *qParser) parseName() (string, bool) {
	p.skipWS()
	start := p.i
	if p.i >= len(p.q) {
		return "", false
	}
	r, size := utf8.DecodeRuneInString(p.q[p.i:])
	if (r == utf8.RuneError && size == 1) || !isNameStartRune(r) {
		return "", false
	}
	p.i += size
	for p.i < len(p.q) {
		r, size = utf8.DecodeRuneInString(p.q[p.i:])
		if r == utf8.RuneError && size == 1 {
			return "", false
		}
		if !isNameCharRune(r) {
			break
		}
		p.i += size
	}
	return p.q[start:p.i], true
}

func isNameStartRune(r rune) bool {
	switch {
	case r == '_':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	case r >= 'a' && r <= 'z':
		return true
	case r >= 0xC0 && r <= 0xD6:
		return true
	case r >= 0xD8 && r <= 0xF6:
		return true
	case r >= 0xF8 && r <= 0x2FF:
		return true
	case r >= 0x370 && r <= 0x37D:
		return true
	case r >= 0x37F && r <= 0x1FFF:
		return true
	case r >= 0x200C && r <= 0x200D:
		return true
	case r >= 0x2070 && r <= 0x218F:
		return true
	case r >= 0x2C00 && r <= 0x2FEF:
		return true
	case r >= 0x3001 && r <= 0xD7FF:
		return true
	case r >= 0xF900 && r <= 0xFDCF:
		return true
	case r >= 0xFDF0 && r <= 0xFFFD:
		return true
	case r >= 0x10000 && r <= 0xEFFFF:
		return true
	}
	return false
}

func isNameCharRune(r rune) bool {
	if isNameStartRune(r) {
		return true
	}
	switch {
	case r == '-' || r == '.':
		return true
	case r >= '0' && r <= '9':
		return true
	case r == 0xB7:
		return true
	case r >= 0x300 && r <= 0x36F:
		return true
	case r >= 0x203F && r <= 0x2040:
		return true
	}
	return false
}

func isXMLChar(r rune) bool {
	switch {
	case r == 0x9 || r == 0xA || r == 0xD:
		return true
	case r >= 0x20 && r <= 0xD7FF:
		return true
	case r >= 0xE000 && r <= 0xFFFD:
		return true
	case r >= 0x10000 && r <= 0x10FFFF:
		return true
	}
	return false
}

func (p *qParser) skipWS() {
	for p.i < len(p.q) {
		switch p.q[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *qParser) takeByte(c byte) bool {
	if p.i < len(p.q) && p.q[p.i] == c {
		p.i++
		return true
	}
	return false
}

func (p *qParser) takeString(s string) bool {
	if strings.HasPrefix(p.q[p.i:], s) {
		p.i += len(s)
		return true
	}
	return false
}

func (p *qParser) peekString(s string) bool {
	return strings.HasPrefix(p.q[p.i:], s)
}

// xExpr is one expression of the generated subset.
type xExpr struct {
	kind byte   // 's' string literal, 'n' number, 'p' node-set, 'f' function, 'u' unary, 'b' binary
	str  string // 's'
	num  float64
	name string   // 'f' function name
	op   string   // 'b' operator, 'u' "-"
	args []*xExpr // 'f' arguments, 'b' operands, 'u' operand
	path *xPath
}

// xPath is a one-step relative node-set expression.
type xPath struct {
	axis byte // 'c' child, 'd' descendant, '<' parent, '[' preceding-sibling, ']' following-sibling, '@' attribute
	name string
}

func (p *qParser) parseExpr() (*xExpr, bool) { return p.parseOr() }

func (p *qParser) parseOr() (*xExpr, bool) {
	left, ok := p.parseAnd()
	for ok {
		p.skipWS()
		if !p.peekOperator("or") {
			break
		}
		p.i += 2
		var right *xExpr
		right, ok = p.parseAnd()
		if !ok {
			return nil, false
		}
		left = &xExpr{kind: 'b', op: "or", args: []*xExpr{left, right}}
	}
	return left, ok
}

// peekOperator reports whether the next token is the name op (a whole name).
func (p *qParser) peekOperator(op string) bool {
	if !strings.HasPrefix(p.q[p.i:], op) {
		return false
	}
	end := p.i + len(op)
	if end < len(p.q) {
		r, _ := utf8.DecodeRuneInString(p.q[end:])
		if isNameCharRune(r) {
			return false
		}
	}
	return true
}

func (p *qParser) parseAnd() (*xExpr, bool) {
	left, ok := p.parseEquality()
	for ok {
		p.skipWS()
		if !p.peekOperator("and") {
			break
		}
		p.i += 3
		var right *xExpr
		right, ok = p.parseEquality()
		if !ok {
			return nil, false
		}
		left = &xExpr{kind: 'b', op: "and", args: []*xExpr{left, right}}
	}
	return left, ok
}

func (p *qParser) parseEquality() (*xExpr, bool) {
	left, ok := p.parseRelational()
	for ok {
		p.skipWS()
		op := ""
		switch {
		case p.peekString("!="):
			op = "!="
		case p.peekString("="):
			op = "="
		default:
			return left, true
		}
		p.i += len(op)
		var right *xExpr
		right, ok = p.parseRelational()
		if !ok {
			return nil, false
		}
		left = &xExpr{kind: 'b', op: op, args: []*xExpr{left, right}}
	}
	return left, ok
}

func (p *qParser) parseRelational() (*xExpr, bool) {
	left, ok := p.parseAdditive()
	for ok {
		p.skipWS()
		op := ""
		switch {
		case p.peekString("<="):
			op = "<="
		case p.peekString(">="):
			op = ">="
		case p.peekString("<"):
			op = "<"
		case p.peekString(">"):
			op = ">"
		default:
			return left, true
		}
		p.i += len(op)
		var right *xExpr
		right, ok = p.parseAdditive()
		if !ok {
			return nil, false
		}
		left = &xExpr{kind: 'b', op: op, args: []*xExpr{left, right}}
	}
	return left, ok
}

func (p *qParser) parseAdditive() (*xExpr, bool) {
	left, ok := p.parseMultiplicative()
	for ok {
		p.skipWS()
		op := ""
		switch {
		case p.peekString("+"):
			op = "+"
		case p.peekString("-"):
			op = "-"
		default:
			return left, true
		}
		p.i++
		var right *xExpr
		right, ok = p.parseMultiplicative()
		if !ok {
			return nil, false
		}
		left = &xExpr{kind: 'b', op: op, args: []*xExpr{left, right}}
	}
	return left, ok
}

func (p *qParser) parseMultiplicative() (*xExpr, bool) {
	left, ok := p.parseUnary()
	for ok {
		p.skipWS()
		op := ""
		switch {
		case p.peekOperator("mod"):
			op = "mod"
		case p.peekOperator("div"):
			op = "div"
		case p.peekString("*"):
			op = "*"
		default:
			return left, true
		}
		p.i += len(op)
		var right *xExpr
		right, ok = p.parseUnary()
		if !ok {
			return nil, false
		}
		left = &xExpr{kind: 'b', op: op, args: []*xExpr{left, right}}
	}
	return left, ok
}

func (p *qParser) parseUnary() (*xExpr, bool) {
	p.skipWS()
	if p.takeByte('-') {
		e, ok := p.parseUnary()
		if !ok {
			return nil, false
		}
		return &xExpr{kind: 'u', op: "-", args: []*xExpr{e}}, true
	}
	return p.parsePrimary()
}

func (p *qParser) parsePrimary() (*xExpr, bool) {
	p.skipWS()
	if p.i >= len(p.q) {
		return nil, false
	}
	c := p.q[p.i]
	switch {
	case c == '(':
		p.i++
		e, ok := p.parseExpr()
		if !ok || !p.takeByte(')') {
			return nil, false
		}
		return e, true
	case c == '\'' || c == '"':
		s, ok := p.parseLiteral()
		if !ok {
			return nil, false
		}
		return &xExpr{kind: 's', str: s}, true
	case c >= '0' && c <= '9' || (c == '.' && p.i+1 < len(p.q) && p.q[p.i+1] >= '0' && p.q[p.i+1] <= '9'):
		n, ok := p.parseNumber()
		if !ok {
			return nil, false
		}
		return &xExpr{kind: 'n', num: n}, true
	case c == '@':
		p.i++
		name, ok := p.parseName()
		if !ok {
			return nil, false
		}
		return &xExpr{kind: 'p', path: &xPath{axis: '@', name: name}}, true
	case c == '*':
		p.i++
		return &xExpr{kind: 'p', path: &xPath{axis: 'c', name: "*"}}, true
	}
	name, ok := p.parseName()
	if !ok {
		return nil, false
	}
	if p.takeByte('(') {
		// Function call
		var args []*xExpr
		p.skipWS()
		if !p.takeByte(')') {
			for {
				a, ok := p.parseExpr()
				if !ok {
					return nil, false
				}
				args = append(args, a)
				p.skipWS()
				if p.takeByte(')') {
					break
				}
				if !p.takeByte(',') {
					return nil, false
				}
			}
		}
		switch name {
		case "not", "count", "name", "contains", "concat", "starts-with", "substring",
			"string-length", "normalize-space", "false", "true", "string", "boolean":
		default:
			return nil, false
		}
		return &xExpr{kind: 'f', name: name, args: args}, true
	}
	if p.takeString("::") {
		var tn string
		if !p.parseNameTest(&tn) {
			return nil, false
		}
		var axis byte
		switch name {
		case "child":
			axis = 'c'
		case "descendant":
			axis = 'd'
		case "parent":
			axis = '<'
		case "preceding-sibling":
			axis = '['
		case "following-sibling":
			axis = ']'
		default:
			return nil, false
		}
		return &xExpr{kind: 'p', path: &xPath{axis: axis, name: tn}}, true
	}
	// A bare name is a child node test.
	return &xExpr{kind: 'p', path: &xPath{axis: 'c', name: name}}, true
}

func (p *qParser) parseLiteral() (string, bool) {
	q := p.q[p.i]
	p.i++
	start := p.i
	for p.i < len(p.q) && p.q[p.i] != q {
		p.i++
	}
	if p.i >= len(p.q) {
		return "", false
	}
	s := p.q[start:p.i]
	p.i++
	// Control characters are rejected (DOMXPath::query returns false), but
	// raw non-UTF-8 bytes inside the literal are accepted and compared
	// byte-wise, as selectorToXpath's token truncation can produce.
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		if !isXMLChar(r) {
			return "", false
		}
		i += size
	}
	return s, true
}

func (p *qParser) parseNumber() (float64, bool) {
	start := p.i
	for p.i < len(p.q) && p.q[p.i] >= '0' && p.q[p.i] <= '9' {
		p.i++
	}
	if p.i < len(p.q) && p.q[p.i] == '.' {
		p.i++
		for p.i < len(p.q) && p.q[p.i] >= '0' && p.q[p.i] <= '9' {
			p.i++
		}
	}
	n, err := strconv.ParseFloat(p.q[start:p.i], 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// ---------------------------------------------------------------------------
// XPath 1.0 evaluation of the subset

// xValue is an XPath value: string, number, boolean or node-set.
type xValue struct {
	typ   byte // 's', 'n', 'b', 'l'
	str   string
	num   float64
	b     bool
	nodes []xNode
}

// xNode is a node of a node-set: an element (or the document node), or one
// attribute of an element.
type xNode struct {
	node int32
	attr string // attribute name, "" for a node
}

// xEval carries the document and the per-node string-value cache.
type xEval struct {
	doc  *html.Document
	text map[int32]string
}

func (v xValue) toBool() bool {
	switch v.typ {
	case 'b':
		return v.b
	case 'n':
		return v.num != 0 && !math.IsNaN(v.num)
	case 'l':
		return len(v.nodes) > 0
	}
	return v.str != ""
}

func (v xValue) toNumber(ev *xEval) float64 {
	switch v.typ {
	case 'n':
		return v.num
	case 'b':
		if v.b {
			return 1
		}
		return 0
	case 'l':
		if len(v.nodes) == 0 {
			return xpathNumber("")
		}
		return xpathNumber(ev.stringValue(v.nodes[0]))
	}
	return xpathNumber(v.str)
}

func (v xValue) toString(ev *xEval) string {
	switch v.typ {
	case 's':
		return v.str
	case 'n':
		return numToString(v.num)
	case 'b':
		if v.b {
			return "true"
		}
		return "false"
	}
	if len(v.nodes) == 0 {
		return ""
	}
	return ev.stringValue(v.nodes[0])
}

// stringValue is the XPath string-value of a node: for an attribute its value,
// for an element or the document the concatenation of its descendant text.
func (ev *xEval) stringValue(n xNode) string {
	if n.attr != "" {
		if v, ok := attrValue(ev.doc, n.node, n.attr); ok {
			return v
		}
		return ""
	}
	if ev.text == nil {
		ev.text = map[int32]string{}
	}
	if s, ok := ev.text[n.node]; ok {
		return s
	}
	s := nodeText(ev.doc, n.node)
	ev.text[n.node] = s
	return s
}

// nodeText concatenates the data of all descendant #text and CDATA nodes.
func nodeText(doc *html.Document, n int32) string {
	var b strings.Builder
	var walk func(n int32)
	walk = func(n int32) {
		for c := doc.Nodes[n].FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
			switch doc.Nodes[c].Type {
			case html.TextNode, html.CDataNode:
				b.WriteString(doc.Nodes[c].Data)
			default:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

func attrValue(doc *html.Document, n int32, name string) (string, bool) {
	for _, a := range doc.Nodes[n].Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// xpathNumber is the XPath 1.0 string-to-number conversion.
func xpathNumber(s string) float64 {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	j := i
	if j < len(s) && (s[j] == '+' || s[j] == '-') {
		j++
	}
	digits := 0
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
		digits++
	}
	if j < len(s) && s[j] == '.' {
		j++
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
			digits++
		}
	}
	if digits == 0 {
		return math.NaN()
	}
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		ed := 0
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
			ed++
		}
		if ed > 0 {
			j = k
		}
	}
	for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
		j++
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(s[i:j]), 64)
	if err != nil {
		return math.NaN()
	}
	return n
}

// numToString is the XPath 1.0 number-to-string conversion (libxml's
// xmlXPathCastNumberToString shape; only integral values occur in generated
// queries).
func numToString(n float64) string {
	switch {
	case math.IsNaN(n):
		return "NaN"
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case n == math.Floor(n) && math.Abs(n) < 1e17:
		return strconv.FormatFloat(n, 'f', 0, 64)
	}
	return strconv.FormatFloat(n, 'g', 15, 64)
}

// normalizeSpace is XPath normalize-space(): strip and collapse the XML
// whitespace characters space, tab, CR and LF; other bytes (including
// non-UTF-8 ones) pass through unchanged.
func normalizeSpace(s string) string {
	var b strings.Builder
	space := false
	started := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			space = started
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteByte(c)
		started = true
	}
	return b.String()
}

// evalExpr evaluates an expression with the given context node. Node-sets keep
// document order along each axis; no union is generated.
func evalExpr(e *xExpr, ev *xEval, ctx int32) xValue {
	switch e.kind {
	case 's':
		return xValue{typ: 's', str: e.str}
	case 'n':
		return xValue{typ: 'n', num: e.num}
	case 'p':
		return xValue{typ: 'l', nodes: evalPath(e.path, ev, ctx)}
	case 'u':
		v := evalExpr(e.args[0], ev, ctx)
		return xValue{typ: 'n', num: -v.toNumber(ev)}
	case 'f':
		return evalFunc(e, ev, ctx)
	case 'b':
		return evalBinary(e, ev, ctx)
	}
	return xValue{typ: 's'}
}

func evalPath(x *xPath, ev *xEval, ctx int32) []xNode {
	doc := ev.doc
	if x.axis == '@' {
		if _, ok := attrValue(doc, ctx, x.name); ok {
			return []xNode{{node: ctx, attr: x.name}}
		}
		return nil
	}
	match := func(n int32) bool {
		return doc.Nodes[n].Type == html.ElementNode &&
			(x.name == "" || x.name == "*" || doc.Nodes[n].Name == x.name)
	}
	var out []xNode
	switch x.axis {
	case 'c':
		for c := doc.Nodes[ctx].FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
			if match(c) {
				out = append(out, xNode{node: c})
			}
		}
	case 'd':
		var walk func(n int32)
		walk = func(n int32) {
			for c := doc.Nodes[n].FirstChild; c >= 0; c = doc.Nodes[c].NextSibling {
				if match(c) {
					out = append(out, xNode{node: c})
				}
				walk(c)
			}
		}
		walk(ctx)
	case '<':
		p := doc.Nodes[ctx].Parent
		if p > 0 && match(p) {
			out = append(out, xNode{node: p})
		}
	case '[':
		for n := doc.Nodes[ctx].PrevSibling; n >= 0; n = doc.Nodes[n].PrevSibling {
			if match(n) {
				out = append(out, xNode{node: n})
			}
		}
	case ']':
		for n := doc.Nodes[ctx].NextSibling; n >= 0; n = doc.Nodes[n].NextSibling {
			if match(n) {
				out = append(out, xNode{node: n})
			}
		}
	}
	return out
}

func evalFunc(e *xExpr, ev *xEval, ctx int32) xValue {
	arg := func(i int) xValue { return evalExpr(e.args[i], ev, ctx) }
	switch e.name {
	case "not":
		return xValue{typ: 'b', b: !arg(0).toBool()}
	case "count":
		v := arg(0)
		return xValue{typ: 'n', num: float64(len(v.nodes))}
	case "name":
		if int(ctx) < len(ev.doc.Nodes) {
			return xValue{typ: 's', str: ev.doc.Nodes[ctx].Name}
		}
		return xValue{typ: 's'}
	case "false":
		return xValue{typ: 'b', b: false}
	case "true":
		return xValue{typ: 'b', b: true}
	case "string":
		if len(e.args) == 0 {
			return xValue{typ: 's', str: ev.stringValue(xNode{node: ctx})}
		}
		return xValue{typ: 's', str: arg(0).toString(ev)}
	case "concat":
		var b strings.Builder
		for i := range e.args {
			b.WriteString(arg(i).toString(ev))
		}
		return xValue{typ: 's', str: b.String()}
	case "contains":
		return xValue{typ: 'b', b: strings.Contains(arg(0).toString(ev), arg(1).toString(ev))}
	case "starts-with":
		return xValue{typ: 'b', b: strings.HasPrefix(arg(0).toString(ev), arg(1).toString(ev))}
	case "normalize-space":
		s := ""
		if len(e.args) == 0 {
			s = ev.stringValue(xNode{node: ctx})
		} else {
			s = arg(0).toString(ev)
		}
		return xValue{typ: 's', str: normalizeSpace(s)}
	case "string-length":
		s := ""
		if len(e.args) == 0 {
			s = ev.stringValue(xNode{node: ctx})
		} else {
			s = arg(0).toString(ev)
		}
		return xValue{typ: 'n', num: float64(utf8.RuneCountInString(s))}
	case "substring":
		s := arg(0).toString(ev)
		start := arg(1).toNumber(ev)
		if math.IsNaN(start) {
			return xValue{typ: 's', str: ""}
		}
		first := math.Floor(start + 0.5) // XPath round(): positions >= first
		from := first - 1
		if from < 0 {
			from = 0
		}
		rs := []rune(s)
		if from > float64(len(rs)) {
			return xValue{typ: 's', str: ""}
		}
		to := float64(len(rs))
		if len(e.args) >= 3 {
			length := arg(2).toNumber(ev)
			if math.IsNaN(length) {
				return xValue{typ: 's', str: ""}
			}
			to = first - 1 + math.Floor(length+0.5)
			if to > float64(len(rs)) {
				to = float64(len(rs))
			}
			if to < from {
				to = from
			}
		}
		return xValue{typ: 's', str: string(rs[int(from):int(to)])}
	case "boolean":
		return xValue{typ: 'b', b: arg(0).toBool()}
	}
	return xValue{typ: 's'}
}

func evalBinary(e *xExpr, ev *xEval, ctx int32) xValue {
	a := evalExpr(e.args[0], ev, ctx)
	switch e.op {
	case "and":
		if !a.toBool() {
			return xValue{typ: 'b', b: false}
		}
		return xValue{typ: 'b', b: evalExpr(e.args[1], ev, ctx).toBool()}
	case "or":
		if a.toBool() {
			return xValue{typ: 'b', b: true}
		}
		return xValue{typ: 'b', b: evalExpr(e.args[1], ev, ctx).toBool()}
	}
	b := evalExpr(e.args[1], ev, ctx)
	switch e.op {
	case "=":
		return xValue{typ: 'b', b: xEqual(a, b, ev)}
	case "!=":
		return xValue{typ: 'b', b: !xEqual(a, b, ev)}
	case "<", "<=", ">", ">=":
		x, y := a.toNumber(ev), b.toNumber(ev)
		if math.IsNaN(x) || math.IsNaN(y) {
			return xValue{typ: 'b', b: false}
		}
		switch e.op {
		case "<":
			return xValue{typ: 'b', b: x < y}
		case "<=":
			return xValue{typ: 'b', b: x <= y}
		case ">":
			return xValue{typ: 'b', b: x > y}
		default:
			return xValue{typ: 'b', b: x >= y}
		}
	}
	x, y := a.toNumber(ev), b.toNumber(ev)
	switch e.op {
	case "+":
		return xValue{typ: 'n', num: x + y}
	case "-":
		return xValue{typ: 'n', num: x - y}
	case "*":
		return xValue{typ: 'n', num: x * y}
	case "div":
		return xValue{typ: 'n', num: x / y}
	case "mod":
		if y == 0 || math.IsNaN(x) || math.IsNaN(y) {
			return xValue{typ: 'n', num: math.NaN()}
		}
		return xValue{typ: 'n', num: math.Mod(x, y)}
	}
	return xValue{typ: 'n', num: math.NaN()}
}

// xEqual is XPath 1.0 equality.
func xEqual(a, b xValue, ev *xEval) bool {
	if a.typ == 'l' && b.typ == 'l' {
		for _, na := range a.nodes {
			sa := ev.stringValue(na)
			for _, nb := range b.nodes {
				if sa == ev.stringValue(nb) {
					return true
				}
			}
		}
		return false
	}
	if a.typ == 'l' {
		return nodesetEqual(a, b, ev)
	}
	if b.typ == 'l' {
		return nodesetEqual(b, a, ev)
	}
	if a.typ == 'b' || b.typ == 'b' {
		return a.toBool() == b.toBool()
	}
	if a.typ == 'n' || b.typ == 'n' {
		x, y := a.toNumber(ev), b.toNumber(ev)
		if math.IsNaN(x) || math.IsNaN(y) {
			return false
		}
		return x == y
	}
	return a.str == b.str
}

// nodesetEqual compares a node-set with a non-node-set value as XPath does:
// per node against the other value's type.
func nodesetEqual(ns, other xValue, ev *xEval) bool {
	switch other.typ {
	case 'b':
		return ns.toBool() == other.b
	case 'n':
		for _, n := range ns.nodes {
			x := xpathNumber(ev.stringValue(n))
			if !math.IsNaN(x) && x == other.num {
				return true
			}
		}
		return false
	}
	for _, n := range ns.nodes {
		if ev.stringValue(n) == other.str {
			return true
		}
	}
	return false
}
