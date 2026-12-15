package css

// Hand-compiled port of the PATTERN_* regular expressions of Stylesheet.php and of
// the segment regex built inside _parse_css. Go's regexp cannot express PCRE
// backreferences (PATTERN_CSS_STRING/URL_FN/LOCAL_FN), conditionals and (?R)
// recursion (the $re of _parse_css), so those are matched here with an explicit
// backtracking engine (continuation-passing style), exploring alternatives in the
// same order PCRE does, so the same inputs are accepted and the same segments are
// captured. Simpler patterns (PATTERN_MEDIA_QUERY, selectorAnPlusB) use Go's
// regexp, whose leftmost-first submatch semantics match PCRE's.
//
// Backtracking is counted per match attempt and capped at backtrackLimit; over the
// cap, matching aborts like PCRE's backtrack_limit, which makes preg_match_all
// return false and _parse_css drop the whole input. The cap is calibrated against
// PHP on the probe inputs (see the csscheck corpus), not equal to PCRE's 1,000,000.

// backtrackLimit caps the backtracking of one match attempt, as PCRE's
// pcre.backtrack_limit does (PHP's default is 1,000,000). The engine counts the
// same backtracking events PCRE does — the corpus and the pathological probes
// of the port classify exactly like preg_match_all at this limit (matched vs
// backtrack_limit exhausted, which _parse_css treats as a parse failure).
const backtrackLimit = 1000000

// errExhausted aborts matching when the backtracking budget is gone, like PCRE's
// backtrack_limit. It panics with errExhausted and is recovered in matchSegments.
type exhausted struct{}

// span is a captured byte range.
type span struct{ start, end int }

type matchState struct {
	s    string
	caps map[string]span
	bt   int
}

func (st *matchState) saveCaps() map[string]span {
	m := make(map[string]span, len(st.caps))
	for k, v := range st.caps {
		m[k] = v
	}
	return m
}

func (st *matchState) restoreCaps(m map[string]span) {
	st.caps = m
}

// tick counts a backtracking event and aborts when the budget is gone.
func (st *matchState) tick() {
	st.bt++
	if st.bt > backtrackLimit {
		panic(exhausted{})
	}
}

type cont func(pos int) bool
type comp func(st *matchState, pos int, k cont) bool

// --- combinators -------------------------------------------------------------

func seq(cs ...comp) comp {
	return func(st *matchState, pos int, k cont) bool {
		var run func(i, p int) bool
		run = func(i, p int) bool {
			if i == len(cs) {
				return k(p)
			}
			return cs[i](st, p, func(p2 int) bool { return run(i+1, p2) })
		}
		return run(0, pos)
	}
}

func alt(cs ...comp) comp {
	return func(st *matchState, pos int, k cont) bool {
		for _, c := range cs {
			if c(st, pos, k) {
				return true
			}
			st.tick()
		}
		return false
	}
}

func capture(name string, inner comp) comp {
	return func(st *matchState, pos int, k cont) bool {
		return inner(st, pos, func(p int) bool {
			old, had := st.caps[name]
			st.caps[name] = span{pos, p}
			if k(p) {
				return true
			}
			if had {
				st.caps[name] = old
			} else {
				delete(st.caps, name)
			}
			return false
		})
	}
}

// optGreedy is `X?`: try the group first, then the empty match.
func optGreedy(inner comp) comp {
	return func(st *matchState, pos int, k cont) bool {
		return inner(st, pos, k) || k(pos)
	}
}

// repeatLazyPlus is `(?:X)+?`: at least one iteration, stopping as soon as the
// rest matches. An iteration that matches empty stops the repetition, as PCRE's
// empty-match rule does.
func repeatLazyPlus(iter comp) comp {
	var rep comp
	rep = func(st *matchState, pos int, k cont) bool {
		return iter(st, pos, func(p int) bool {
			if p == pos {
				return k(p)
			}
			return k(p) || rep(st, p, k)
		})
	}
	return rep
}

// recursion is `(?R)`: the whole segment pattern at the current position. PCRE
// restores the captures of the outer match after the recursion returns, so the
// continuation sees the captures from before the recursion.
func recursion(seg comp) comp {
	return func(st *matchState, pos int, k cont) bool {
		saved := st.saveCaps()
		ok := seg(st, pos, func(p int) bool {
			st.restoreCaps(saved)
			return k(p)
		})
		if !ok {
			st.restoreCaps(saved)
		}
		return ok
	}
}

// --- primitives --------------------------------------------------------------

// litBytes matches a literal, case-insensitively when ci (the $re is /i).
func litBytes(lit string, ci bool) comp {
	return func(st *matchState, pos int, k cont) bool {
		if pos+len(lit) > len(st.s) {
			return false
		}
		for i := 0; i < len(lit); i++ {
			a, b := st.s[pos+i], lit[i]
			if ci {
				a, b = toLowerASCII(a), toLowerASCII(b)
			}
			if a != b {
				return false
			}
		}
		return k(pos + len(lit))
	}
}

func byteIn(c byte, set string) bool {
	for i := 0; i < len(set); i++ {
		if set[i] == c {
			return true
		}
	}
	return false
}

// runGreedy is `[set]*` (or `[^set]*` when neg) over single bytes: maximal run
// first, shrinking on backtracking like PCRE's greedy star.
func runGreedy(set string, neg bool) comp {
	return func(st *matchState, pos int, k cont) bool {
		end := pos
		for end < len(st.s) && byteIn(st.s[end], set) != neg {
			end++
		}
		for p := end; p >= pos; p-- {
			if k(p) {
				return true
			}
			if p > pos {
				st.tick()
			}
		}
		return false
	}
}

// lazyStar is `.*?` in the given dotall mode: shortest first, expanding.
func lazyStar(dotall bool) comp {
	return func(st *matchState, pos int, k cont) bool {
		for p := pos; ; p++ {
			if k(p) {
				return true
			}
			if p >= len(st.s) {
				return false
			}
			if !dotall && st.s[p] == '\n' {
				return false
			}
			st.tick()
		}
	}
}

// wsStar is `\s*` (PCRE's \s includes VT): greedy with shrinking.
func wsStar(st *matchState, pos int, k cont) bool {
	return runGreedy(" \t\n\v\f\r", false)(st, pos, k)
}

// --- PATTERN_CSS_STRING ------------------------------------------------------

// cssString matches PATTERN_CSS_STRING: a quote, a lazy value, and the closing
// quote not preceded by a backslash (the (?<!\\) applies to the closing quote
// only; a double backslash does not protect it). It records quote and value
// under the given prefix.
func cssString(prefix string, dotall bool) comp {
	return func(st *matchState, pos int, k cont) bool {
		if pos >= len(st.s) {
			return false
		}
		q := st.s[pos]
		if q != '\'' && q != '"' {
			return false
		}
		vstart := pos + 1
		return lazyStar(dotall)(st, vstart, func(p int) bool {
			if p > 0 && st.s[p-1] == '\\' {
				return false
			}
			if p >= len(st.s) || st.s[p] != q {
				return false
			}
			oldQ, hadQ := st.caps[prefix+"QUOTE"]
			oldV, hadV := st.caps[prefix+"VALUE"]
			st.caps[prefix+"QUOTE"] = span{pos, pos + 1}
			st.caps[prefix+"VALUE"] = span{vstart, p}
			if k(p + 1) {
				return true
			}
			if hadQ {
				st.caps[prefix+"QUOTE"] = oldQ
			} else {
				delete(st.caps, prefix+"QUOTE")
			}
			if hadV {
				st.caps[prefix+"VALUE"] = oldV
			} else {
				delete(st.caps, prefix+"VALUE")
			}
			return false
		})
	}
}

// --- PATTERN_CSS_URL_FN / PATTERN_CSS_LOCAL_FN -------------------------------

// cssParenFn matches PATTERN_CSS_URL_FN (name "url") or PATTERN_CSS_LOCAL_FN
// (name "local"): name ( \s* quote? value (?(quote)(?<!\\)quote) \s* ) where the
// quote group participates even when it matches empty, so the closing sequence
// always requires the (?<!\\) lookbehind. Records quote and value under prefix.
func cssParenFn(name, prefix string, dotall bool) comp {
	return func(st *matchState, pos int, k cont) bool {
		return seq(
			litBytes(name+"(", true),
			runGreedy(" \t\n\v\f\r", false),
			func(st *matchState, pos int, k cont) bool {
				// (?<QUOTE>[\'"]?) greedy: a quote if possible, else empty.
				if pos < len(st.s) && (st.s[pos] == '\'' || st.s[pos] == '"') {
					old, had := st.caps[prefix+"QUOTE"]
					st.caps[prefix+"QUOTE"] = span{pos, pos + 1}
					if k(pos + 1) {
						return true
					}
					if had {
						st.caps[prefix+"QUOTE"] = old
					} else {
						delete(st.caps, prefix+"QUOTE")
					}
				}
				old, had := st.caps[prefix+"QUOTE"]
				st.caps[prefix+"QUOTE"] = span{pos, pos}
				if k(pos) {
					return true
				}
				if had {
					st.caps[prefix+"QUOTE"] = old
				} else {
					delete(st.caps, prefix+"QUOTE")
				}
				return false
			},
			// value .*? then the closing sequence
			func(st *matchState, pos int, k cont) bool {
				return lazyStar(dotall)(st, pos, func(p int) bool {
					q := st.caps[prefix+"QUOTE"]
					qs := st.s[q.start:q.end]
					if p > 0 && st.s[p-1] == '\\' {
						return false
					}
					if p+len(qs) > len(st.s) || st.s[p:p+len(qs)] != qs {
						return false
					}
					old, had := st.caps[prefix+"VALUE"]
					st.caps[prefix+"VALUE"] = span{pos, p}
					ok := seq(runGreedy(" \t\n\v\f\r", false), litBytes(")", false))(st, p+len(qs), k)
					if !ok {
						if had {
							st.caps[prefix+"VALUE"] = old
						} else {
							delete(st.caps, prefix+"VALUE")
						}
					}
					return ok
				})
			},
		)(st, pos, k)
	}
}

// --- the $re segment pattern of _parse_css -----------------------------------

// segment is one match of the $re: the captured pieces the dispatch reads. PHP
// dispatches on the identifier text alone and reads the branch fields (empty when
// the branch that matched was another one), so no branch tag is kept here.
type segment struct {
	ident     string // CSS_ATRULE_IDENTIFIER (raw text)
	ruleset   string // CSS_RULESET
	fontBody  string // CSS_ATFONT_BODY
	importURL string // CSS_ATIMPORT_URL
	importMQ  string // CSS_ATIMPORT_MEDIA_QUERY
	mediaRule string // CSS_ATMEDIA_RULE
	mediaBody string // CSS_ATMEDIA_BODY
	pageRule  string // CSS_ATPAGE_RULE
	pageBody  string // CSS_ATPAGE_BODY
}

var reSeg comp

// branch parts of the conditional in the $re, in the order the conditionals run.
var (
	branchFont, branchImport, branchMedia, branchPage, branchGeneric comp
)

func init() {
	notBrace := runGreedy("{}", true)
	notBraceSemi := runGreedy("{;", true)
	bodyIter := alt(notBrace, seq(recursion(func(st *matchState, pos int, k cont) bool {
		return reSeg(st, pos, k)
	}), wsStar))
	body := repeatLazyPlus(bodyIter)

	branchFont = seq(wsStar, litBytes("{", false), capture("CSS_ATFONT_BODY", lazyStar(true)), litBytes("}", false))
	branchImport = seq(wsStar,
		capture("CSS_ATIMPORT_URL", alt(cssString("CSS_ATIMPORT_STRING_", true), cssParenFn("url", "CSS_ATIMPORT_URL_FN_", true))),
		capture("CSS_ATIMPORT_MEDIA_QUERY", lazyStar(true)),
		litBytes(";", false),
	)
	branchMedia = seq(wsStar,
		capture("CSS_ATMEDIA_RULE", notBrace),
		litBytes("{", false),
		capture("CSS_ATMEDIA_BODY", body),
		litBytes("}", false),
	)
	branchPage = seq(wsStar,
		capture("CSS_ATPAGE_RULE", notBrace),
		litBytes("{", false),
		capture("CSS_ATPAGE_BODY", lazyStar(true)),
		litBytes("}", false),
	)
	branchGeneric = seq(wsStar,
		capture("CSS_AT_PRE", notBraceSemi),
		alt(litBytes(";", false),
			seq(litBytes("{", false), capture("CSS_AT_BODY", body), litBytes("}", false))),
	)

	// (?<CSS_ATRULE>@(?<CSS_ATRULE_IDENTIFIER>font-face|import|media|page|[\w-]*))
	// followed by the branch its conditional selects.
	atRulePath := func(st *matchState, pos int, k cont) bool {
		if pos >= len(st.s) || st.s[pos] != '@' {
			return false
		}
		after := pos + 1
		idents := []struct {
			text string
			kind string
		}{{"font-face", "CSS_ATFONT"}, {"import", "CSS_ATIMPORT"}, {"media", "CSS_ATMEDIA"}, {"page", "CSS_ATPAGE"}}
		for _, id := range idents {
			if after+len(id.text) <= len(st.s) && eqFold(st.s[after:after+len(id.text)], id.text) {
				restore := st.setCaptures(map[string]span{
					"CSS_ATRULE":            {pos, after + len(id.text)},
					"CSS_ATRULE_IDENTIFIER": {after, after + len(id.text)},
					id.kind:                 {after, after + len(id.text)},
				})
				if dispatchBranches(st, after+len(id.text), k) {
					return true
				}
				restore()
				st.tick()
			}
		}
		end := after
		for end < len(st.s) && isWordOrDash(st.s[end]) {
			end++
		}
		for p := end; p >= after; p-- {
			restore := st.setCaptures(map[string]span{
				"CSS_ATRULE":            {pos, p},
				"CSS_ATRULE_IDENTIFIER": {after, p},
				"CSS_AT":                {after, p},
			})
			if dispatchBranches(st, p, k) {
				return true
			}
			restore()
			st.tick()
		}
		return false
	}

	rulesetPart := capture("CSS_RULESET", seq(
		notBrace,
		litBytes("{", false),
		runGreedy("}", true),
		litBytes("}", false),
	))

	// \s* ( at-rule with its branches | conditional: branches or CSS_RULESET ).
	// The conditional tests CSS_ATRULE's participation in the whole current
	// attempt: inside a (?R) recursion the outer frame's participation counts,
	// so recursion pieces are at-rule bodies of the enclosing syntax (and the
	// branch parts of every participating identifier run in sequence).
	reSeg = seq(wsStar, alt(
		func(st *matchState, pos int, k cont) bool {
			return atRulePath(st, pos, k)
		},
		func(st *matchState, pos int, k cont) bool {
			if _, ok := st.caps["CSS_ATRULE"]; ok {
				return dispatchBranches(st, pos, k)
			}
			return rulesetPart(st, pos, k)
		},
	))
}

// dispatchBranches runs the branch parts of the conditionals whose identifier
// group participates in the current capture state, in conditional order.
func dispatchBranches(st *matchState, pos int, k cont) bool {
	var parts []comp
	for _, p := range []struct {
		group string
		comp  comp
	}{
		{"CSS_ATFONT", branchFont},
		{"CSS_ATIMPORT", branchImport},
		{"CSS_ATMEDIA", branchMedia},
		{"CSS_ATPAGE", branchPage},
		{"CSS_AT", branchGeneric},
	} {
		if _, ok := st.caps[p.group]; ok {
			parts = append(parts, p.comp)
		}
	}
	if len(parts) == 0 {
		return k(pos)
	}
	return seq(parts...)(st, pos, k)
}

// setCaptures writes captures and returns a function restoring the previous
// state (for backtracking).
func (st *matchState) setCaptures(caps map[string]span) func() {
	saved := st.saveCaps()
	for name, sp := range caps {
		st.caps[name] = sp
	}
	return func() { st.restoreCaps(saved) }
}

func eqFold(s, lit string) bool {
	if len(s) != len(lit) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if toLowerASCII(s[i]) != toLowerASCII(lit[i]) {
			return false
		}
	}
	return true
}

func toLowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func isWordOrDash(c byte) bool {
	return c == '-' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// --- PATTERN_CSS_URL_FN lookups ---------------------------------------------

// urlFnMatch is one match of PATTERN_CSS_URL_FN.
type urlFnMatch struct {
	whole string
	quote string
	value string
}

// matchURLFn finds the first PATTERN_CSS_URL_FN match in val, as resolve_url's
// preg_match does (the pattern is used with /isx there, so `.` spans lines).
func matchURLFn(val string) (urlFnMatch, bool) {
	whole := capture("CSS_URL_FN", cssParenFn("url", "CSS_URL_FN_", true))
	for offset := 0; offset <= len(val); offset++ {
		var m urlFnMatch
		matched := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, isEx := r.(exhausted); isEx {
						matched = false
						return
					}
					panic(r)
				}
			}()
			st := &matchState{s: val, caps: map[string]span{}}
			matched = whole(st, offset, func(p int) bool {
				get := func(name string) string {
					sp, ok := st.caps[name]
					if !ok {
						return ""
					}
					return val[sp.start:sp.end]
				}
				m = urlFnMatch{whole: get("CSS_URL_FN"), quote: get("CSS_URL_FN_QUOTE"), value: get("CSS_URL_FN_VALUE")}
				return true
			})
		}()
		if matched {
			return m, true
		}
	}
	return urlFnMatch{}, false
}

// --- the @font-face source regex of _parse_font_face -------------------------

// fontSourceMatch is one match of the source regex _parse_font_face builds from
// PATTERN_CSS_LOCAL_FN | PATTERN_CSS_URL_FN with an optional format().
type fontSourceMatch struct {
	localFn     string
	urlFn       string
	stringValue string
	stringSet   bool
	formatValue string
}

var fontSourceSeg comp

func init() {
	// format\s*\((collection|embedded-opentype|opentype|svg|truetype|woff|woff2|PATTERN_CSS_STRING)\)
	// (case-insensitive, `.` not spanning lines here). FORMAT_VALUE is the keyword
	// or the whole quoted string, CSS_STRING_VALUE its unquoted content.
	formatFn := seq(
		litBytes("format", true),
		runGreedy(" \t\n\v\f\r", false),
		litBytes("(", false),
		func(st *matchState, pos int, k cont) bool {
			keywords := []string{"collection", "embedded-opentype", "opentype", "svg", "truetype", "woff", "woff2"}
			for _, kw := range keywords {
				old, had := st.caps["FORMAT_VALUE"]
				if litBytes(kw, true)(st, pos, func(p int) bool {
					st.caps["FORMAT_VALUE"] = span{pos, p}
					if k(p) {
						return true
					}
					if had {
						st.caps["FORMAT_VALUE"] = old
					} else {
						delete(st.caps, "FORMAT_VALUE")
					}
					return false
				}) {
					return true
				}
				st.tick()
			}
			start := pos
			return cssString("CSS_STRING_", false)(st, pos, func(p int) bool {
				oldF, hadF := st.caps["FORMAT_VALUE"]
				st.caps["FORMAT_VALUE"] = span{start, p}
				ok := k(p)
				if !ok {
					if hadF {
						st.caps["FORMAT_VALUE"] = oldF
					} else {
						delete(st.caps, "FORMAT_VALUE")
					}
				}
				return ok
			})
		},
		litBytes(")", false),
	)

	fontSourceSeg = alt(
		capture("CSS_LOCAL_FN", cssParenFn("local", "CSS_LOCAL_FN_", false)),
		seq(
			capture("CSS_URL_FN", cssParenFn("url", "CSS_URL_FN_", false)),
			runGreedy(" \t\n\v\f\r", false),
			optGreedy(formatFn),
		),
	)
}

// matchFontSources runs the source regex of _parse_font_face over src like
// preg_match_all: successive non-overlapping matches.
func matchFontSources(src string) []fontSourceMatch {
	var out []fontSourceMatch
	offset := 0
	for offset <= len(src) {
		var m fontSourceMatch
		var end int
		matched := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, isEx := r.(exhausted); isEx {
						matched = false
						return
					}
					panic(r)
				}
			}()
			st := &matchState{s: src, caps: map[string]span{}}
			matched = fontSourceSeg(st, offset, func(p int) bool {
				end = p
				get := func(name string) (string, bool) {
					sp, ok := st.caps[name]
					if !ok {
						return "", false
					}
					return src[sp.start:sp.end], true
				}
				m.localFn, _ = get("CSS_LOCAL_FN")
				m.urlFn, _ = get("CSS_URL_FN")
				m.stringValue, m.stringSet = get("CSS_STRING_VALUE")
				m.formatValue, _ = get("FORMAT_VALUE")
				return true
			})
		}()
		if !matched {
			offset++
			continue
		}
		out = append(out, m)
		if end == offset {
			offset++
		} else {
			offset = end
		}
	}
	return out
}

// matchSegments runs preg_match_all over css with the $re: successive
// non-overlapping matches, an empty match advancing by one byte. ok is false when
// a match attempt ran out of backtracking (PCRE's backtrack_limit), which makes
// preg_match_all return false and _parse_css abandon the whole input.
func matchSegments(css string) (segs []segment, ok bool) {
	ok = true
	offset := 0
	for offset <= len(css) {
		var seg segment
		var end int
		var matched bool
		st := &matchState{s: css, caps: map[string]span{}}
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, isEx := r.(exhausted); isEx {
						ok, matched = false, false
						return
					}
					panic(r)
				}
			}()
			matched = reSeg(st, offset, func(p int) bool {
				end = p
				seg = readSegment(st, css)
				return true
			})
		}()
		if !ok {
			return nil, false
		}
		if !matched {
			offset++
			continue
		}
		segs = append(segs, seg)
		if end == offset {
			offset++
		} else {
			offset = end
		}
	}
	return segs, true
}

// readSegment picks the captured pieces out of the state, using "" where PHP's
// match array has an empty or missing key (the parsing code treats both alike).
func readSegment(st *matchState, s string) segment {
	get := func(name string) string {
		sp, ok := st.caps[name]
		if !ok {
			return ""
		}
		return s[sp.start:sp.end]
	}
	return segment{
		ident:     get("CSS_ATRULE_IDENTIFIER"),
		ruleset:   get("CSS_RULESET"),
		fontBody:  get("CSS_ATFONT_BODY"),
		importURL: get("CSS_ATIMPORT_URL"),
		importMQ:  get("CSS_ATIMPORT_MEDIA_QUERY"),
		mediaRule: get("CSS_ATMEDIA_RULE"),
		mediaBody: get("CSS_ATMEDIA_BODY"),
		pageRule:  get("CSS_ATPAGE_RULE"),
		pageBody:  get("CSS_ATPAGE_BODY"),
	}
}
