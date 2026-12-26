package pdfnorm

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Tolerances for numbers when comparing lines: text positions within TextTol points, other
// numbers within OtherTol (Cpdf writes 3 decimals, so this only absorbs rounding at the boundary).
type Tolerances struct {
	TextTol  float64
	OtherTol float64
}

// DefaultTolerances are the parity thresholds from PLAN.md.
var DefaultTolerances = Tolerances{TextTol: 0.01, OtherTol: 0.0011}

// Diff is one difference between the expected (PHP) and actual (Go) descriptions.
type Diff struct {
	Key      string
	Index    int // position within the key's lines
	Expected string
	Actual   string
}

func (d Diff) String() string {
	return fmt.Sprintf("%s #%d\n  - %s\n  + %s", d.Key, d.Index, d.Expected, d.Actual)
}

// Result summarises a comparison.
type Result struct {
	Diffs []Diff
	Lines int // expected lines compared
	// Appearance counts image lines that differ in encoding but match by appearance
	Appearance int
}

// OK reports whether the two documents match.
func (r Result) OK() bool { return len(r.Diffs) == 0 }

var numberRe = regexp.MustCompile(`-?\d+(?:\.\d+)?`)

// Compare matches lines key by key (document, then page by page). Within a key it walks both
// lists, and after a mismatch it tries to resynchronise by looking ahead, so one inserted or
// missing operation shows as one difference rather than a cascade. At most max differences are
// kept (all when max <= 0).
func Compare(expected, actual []Line, tol Tolerances, max int) Result {
	group := func(lines []Line) (map[string][]Line, []string) {
		m := map[string][]Line{}
		var order []string
		for _, l := range lines {
			if _, ok := m[l.Key]; !ok {
				order = append(order, l.Key)
			}
			m[l.Key] = append(m[l.Key], l)
		}
		return m, order
	}
	em, eorder := group(expected)
	am, aorder := group(actual)
	keys := eorder
	for _, k := range aorder {
		if _, ok := em[k]; !ok {
			keys = append(keys, k)
		}
	}
	var res Result
	res.Lines = len(expected)
	addDiff := func(d Diff) bool {
		res.Diffs = append(res.Diffs, d)
		return max > 0 && len(res.Diffs) >= max
	}
	for _, k := range keys {
		e, a := em[k], am[k]
		i, j := 0, 0
		for i < len(e) || j < len(a) {
			if i < len(e) && j < len(a) && equalLine(e[i], a[j], tol) {
				if !equalText(e[i], a[j], tol) {
					res.Appearance++
				}
				i++
				j++
				continue
			}
			if i >= len(e) {
				if addDiff(Diff{k, j, "(nothing)", a[j].Kind + " " + a[j].Text}) {
					return res
				}
				j++
				continue
			}
			if j >= len(a) {
				if addDiff(Diff{k, i, e[i].Kind + " " + e[i].Text, "(nothing)"}) {
					return res
				}
				i++
				continue
			}
			// Look ahead for the nearest resync point
			di, dj := resync(e[i:], a[j:], tol, 64)
			switch {
			case di > 0 && dj == 0:
				for x := 0; x < di; x++ {
					if addDiff(Diff{k, i + x, e[i+x].Kind + " " + e[i+x].Text, "(missing)"}) {
						return res
					}
				}
				i += di
			case dj > 0 && di == 0:
				for x := 0; x < dj; x++ {
					if addDiff(Diff{k, i, "(missing)", a[j+x].Kind + " " + a[j+x].Text}) {
						return res
					}
				}
				j += dj
			default:
				if addDiff(Diff{k, i, e[i].Kind + " " + e[i].Text, a[j].Kind + " " + a[j].Text}) {
					return res
				}
				i++
				j++
			}
		}
	}
	return res
}

// resync finds the smallest skip (in e or in a, not both) after which the next 3 lines agree.
func resync(e, a []Line, tol Tolerances, limit int) (int, int) {
	agree := func(x, y int) bool {
		for k := 0; k < 3; k++ {
			if x+k >= len(e) || y+k >= len(a) {
				return x+k >= len(e) && y+k >= len(a)
			}
			if !equalLine(e[x+k], a[y+k], tol) {
				return false
			}
		}
		return true
	}
	for d := 1; d <= limit; d++ {
		if d < len(e) && agree(d, 0) {
			return d, 0
		}
		if d < len(a) && agree(0, d) {
			return 0, d
		}
	}
	return 0, 0
}

func equalLine(e, a Line, tol Tolerances) bool {
	return equalText(e, a, tol) || e.Kind == "image" && a.Kind == "image" && sameAppearance(e, a, tol)
}

// equalText compares two lines as text, with numeric tolerances.
func equalText(e, a Line, tol Tolerances) bool {
	if e.Kind != a.Kind {
		return false
	}
	if e.Text == a.Text {
		return true
	}
	t := tol.OtherTol
	if e.Kind == "text" {
		t = tol.TextTol
	}
	// Quoted text must match exactly; only numbers outside it get the tolerance
	es, eq := splitQuoted(e.Text)
	as, aq := splitQuoted(a.Text)
	if eq != aq {
		return false
	}
	if numberRe.ReplaceAllString(es, "#") != numberRe.ReplaceAllString(as, "#") {
		return false
	}
	en := numberRe.FindAllString(es, -1)
	an := numberRe.FindAllString(as, -1)
	if len(en) != len(an) {
		return false
	}
	for i := range en {
		x, _ := strconv.ParseFloat(en[i], 64)
		y, _ := strconv.ParseFloat(an[i], 64)
		if math.Abs(x-y) > t {
			return false
		}
	}
	return true
}

// splitQuoted separates the first double-quoted string (the shown text) from the rest.
func splitQuoted(s string) (rest, quoted string) {
	i := strings.IndexByte(s, '"')
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}
