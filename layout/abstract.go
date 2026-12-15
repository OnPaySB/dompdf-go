// This file ports FrameReflower/AbstractFrameReflower.php's shared helpers:
// absolute containing blocks, margin collapsing, relative positioning and the
// min/max property resolvers.

package layout

import (
	"math"
	"strconv"
	"strings"
)

// determineAbsoluteContainingBlock is
// AbstractFrameReflower::determine_absolute_containing_block.
func (c *Context) determineAbsoluteContainingBlock(f int32) {
	style := c.styleOf(f)

	switch strProp(style, "position") {
	case "absolute":
		parent := c.findPositionedParent(f)
		if parent != c.frame(f).Root {
			parentStyle := c.styleOf(parent)
			pb := c.Tree.Frames[parent].GetPaddingBox()
			//FIXME: an accurate measure of the positioned parent height
			//       is not possible until reflow has completed;
			//       we'll fall back to the parent's containing block,
			//       which is wrong for auto-height parents
			var containingBlockHeight float64
			if strProp(parentStyle, "height") == "auto" {
				pcb, _ := c.containingBlock(parent)
				containingBlockHeight = pcb[3] -
					phpFloat(parentStyle.LengthInPt([]any{
						stGet(parentStyle, "margin_top"),
						stGet(parentStyle, "margin_bottom"),
						stGet(parentStyle, "border_top_width"),
						stGet(parentStyle, "border_bottom_width"),
					}, &pcb[2]))
			} else {
				containingBlockHeight = pb[3]
			}
			x, y, w := pb[0], pb[1], pb[2]
			c.frame(f).SetContainingBlock(&x, &y, &w, &containingBlockHeight)
			break
		}
		fallthrough
	case "fixed":
		root := c.frame(f).Root
		parent := c.parentOf(f)
		for parent >= 0 {
			parentsParent := c.parentOf(parent)
			if parentsParent == root {
				break
			}
			parent = parentsParent
		}
		icb, _ := c.containingBlock(parent)
		x, y, w, h := icb[0], icb[1], icb[2], icb[3]
		c.frame(f).SetContainingBlock(&x, &y, &w, &h)

	default:
		// Nothing to do, containing block already set via parent
	}
}

// collapseMargins is AbstractFrameReflower::_collapse_margins.
func (c *Context) collapseMargins(f int32) {
	// Margins of float/absolutely positioned/inline-level elements do not collapse
	if !c.frame(f).IsInFlow() || c.frame(f).IsInlineLevel() ||
		c.frame(f).Root == f || c.parentOf(f) == c.frame(f).Root {
		return
	}

	cb, _ := c.containingBlock(f)
	style := c.styleOf(f)

	t := stGet(style, "margin_top")
	b := stGet(style, "margin_bottom")

	// Handle 'auto' values
	if t == "auto" {
		setAny(style, "margin_top", 0.0)
		t = 0.0
	}
	if b == "auto" {
		setAny(style, "margin_bottom", 0.0)
		b = 0.0
	}

	// Collapse vertical margins:
	n := c.frame(f).NextSibling
	if n >= 0 && !(c.frame(n).IsBlockLevel() && c.frame(n).IsInFlow()) {
		for n >= 0 {
			n = c.frame(n).NextSibling
			if n < 0 {
				break
			}
			if c.frame(n).IsBlockLevel() && c.frame(n).IsInFlow() {
				break
			}
			if c.frame(n).FirstChild < 0 {
				n = -1
				break
			}
		}
	}

	if n >= 0 {
		nStyle := c.styleOf(n)
		nT := phpFloat(nStyle.LengthInPt(stGet(nStyle, "margin_top"), &cb[2]))

		b = getCollapsedMarginLength(phpFloat(b), nT)
		setAny(style, "margin_bottom", b)
		setAny(nStyle, "margin_top", 0.0)
	}

	// Collapse our first child's margin, if there is no border or padding
	if phpEqZero(stGet(style, "border_top_width")) && phpEqZero(style.LengthInPt(stGet(style, "padding_top"), nil)) {
		fr := c.frame(f).FirstChild
		if fr >= 0 && !(c.frame(fr).IsBlockLevel() && c.frame(fr).IsInFlow()) {
			for fr >= 0 {
				fr = c.frame(fr).NextSibling
				if fr < 0 {
					break
				}
				if c.frame(fr).IsBlockLevel() && c.frame(fr).IsInFlow() {
					break
				}
				if c.frame(fr).FirstChild < 0 {
					fr = -1
					break
				}
			}
		}

		// Margins are collapsed only between block-level boxes
		if fr >= 0 {
			fStyle := c.styleOf(fr)
			fT := phpFloat(fStyle.LengthInPt(stGet(fStyle, "margin_top"), &cb[2]))

			t = getCollapsedMarginLength(phpFloat(t), fT)
			setAny(style, "margin_top", t)
			setAny(fStyle, "margin_top", 0.0)
		}
	}

	// Collapse our last child's margin, if there is no border or padding
	if phpEqZero(stGet(style, "border_bottom_width")) && phpEqZero(style.LengthInPt(stGet(style, "padding_bottom"), nil)) {
		l := c.frame(f).LastChild
		if l >= 0 && !(c.frame(l).IsBlockLevel() && c.frame(l).IsInFlow()) {
			for l >= 0 {
				l = c.frame(l).PrevSibling
				if l < 0 {
					break
				}
				if c.frame(l).IsBlockLevel() && c.frame(l).IsInFlow() {
					break
				}
				if c.frame(l).LastChild < 0 {
					l = -1
					break
				}
			}
		}

		// Margins are collapsed only between block-level boxes
		if l >= 0 {
			lStyle := c.styleOf(l)
			lB := phpFloat(lStyle.LengthInPt(stGet(lStyle, "margin_bottom"), &cb[2]))

			b = getCollapsedMarginLength(phpFloat(b), lB)
			setAny(style, "margin_bottom", b)
			setAny(lStyle, "margin_bottom", 0.0)
		}
	}
}

// getCollapsedMarginLength is AbstractFrameReflower::get_collapsed_margin_length.
func getCollapsedMarginLength(l1, l2 float64) float64 {
	if l1 < 0 && l2 < 0 {
		return math.Min(l1, l2) // min(x, y) = - max(abs(x), abs(y)), if x < 0 && y < 0
	}
	if l1 < 0 || l2 < 0 {
		return l1 + l2 // x + y = x - abs(y), if y < 0
	}
	return math.Max(l1, l2)
}

// positionRelative is AbstractFrameReflower::position_relative.
func (c *Context) positionRelative(f int32) {
	style := c.styleOf(f)

	if strProp(style, "position") != "relative" {
		return
	}

	cb, _ := c.containingBlock(f)
	top := stGet(style, "top")
	right := stGet(style, "right")
	bottom := stGet(style, "bottom")
	left := stGet(style, "left")

	topV := style.LengthInPt(top, &cb[3])
	rightV := style.LengthInPt(right, &cb[2])
	bottomV := style.LengthInPt(bottom, &cb[3])
	leftV := style.LengthInPt(left, &cb[2])

	// FIXME RTL case:
	// if ($left !== "auto" && $right !== "auto") $left = -$right;
	if leftV == "auto" && rightV == "auto" {
		leftV = 0.0
	} else if leftV == "auto" {
		leftV = -phpFloat(rightV)
	}

	if topV == "auto" && bottomV == "auto" {
		topV = 0.0
	} else if topV == "auto" {
		topV = -phpFloat(bottomV)
	}

	c.move(f, phpFloat(leftV), phpFloat(topV), false)
}

// resolveMinWidth is AbstractFrameReflower::resolve_min_width.
func (c *Context) resolveMinWidth(f int32, cbw *float64) float64 {
	style := c.styleOf(f)
	minWidth := stGet(style, "min_width")

	if s, ok := minWidth.(string); ok && s == "auto" {
		return 0.0
	}
	ref := 0.0
	if cbw != nil {
		ref = *cbw
	}
	return phpFloat(style.LengthInPt(minWidth, &ref))
}

// resolveMaxWidth is AbstractFrameReflower::resolve_max_width.
func (c *Context) resolveMaxWidth(f int32, cbw *float64) float64 {
	style := c.styleOf(f)
	maxWidth := stGet(style, "max_width")

	if s, ok := maxWidth.(string); ok && s == "none" {
		return math.Inf(1)
	}
	ref := math.Inf(1)
	if cbw != nil {
		ref = *cbw
	}
	return phpFloat(style.LengthInPt(maxWidth, &ref))
}

// resolveMinHeight is AbstractFrameReflower::resolve_min_height.
func (c *Context) resolveMinHeight(f int32, cbh *float64) float64 {
	style := c.styleOf(f)
	minHeight := stGet(style, "min_height")

	if s, ok := minHeight.(string); ok && s == "auto" {
		return 0.0
	}
	ref := 0.0
	if cbh != nil {
		ref = *cbh
	}
	return phpFloat(style.LengthInPt(minHeight, &ref))
}

// resolveMaxHeight is AbstractFrameReflower::resolve_max_height.
func (c *Context) resolveMaxHeight(f int32, cbh *float64) float64 {
	style := c.styleOf(f)
	maxHeight := stGet(style, "max_height")

	if s, ok := maxHeight.(string); ok && s == "none" {
		return math.Inf(1)
	}
	ref := math.Inf(1)
	if cbh != nil {
		ref = *cbh
	}
	return phpFloat(style.LengthInPt(stGet(style, "max_height"), &ref))
}

// phpStr is PHP's string coercion of a style value (the `.` concatenation of
// numbers and strings).
func phpStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) && x < 1e15 && x > -1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'G', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case nil:
		return ""
	}
	return ""
}

// phpEqZero is PHP's `== 0` (PHP 8 semantics) for style values.
func phpEqZero(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case float64:
		return x == 0
	case int:
		return x == 0
	case int64:
		return x == 0
	case string:
		if n, ok := phpNumericString(x); ok {
			return n == 0
		}
		return false
	}
	return false
}

// phpNumericString parses a PHP numeric string (surrounding whitespace and an
// optional sign, decimal or scientific notation).
func phpNumericString(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, false
	}
	i := 0
	if t[i] == '+' || t[i] == '-' {
		i++
	}
	digits := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
		digits++
	}
	if i < len(t) && t[i] == '.' {
		i++
		for i < len(t) && t[i] >= '0' && t[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0, false
	}
	if i < len(t) && (t[i] == 'e' || t[i] == 'E') {
		i++
		if i < len(t) && (t[i] == '+' || t[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(t) && t[i] >= '0' && t[i] <= '9' {
			i++
			expDigits++
		}
		if expDigits == 0 {
			return 0, false
		}
	}
	if i != len(t) {
		return 0, false
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
