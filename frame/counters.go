// This file ports the counter methods of AbstractFrameDecorator (used by the
// generated content of _set_content at reflow) and Helpers::dec2roman.

package frame

import (
	"strconv"
	"strings"
)

// DefaultCounter is AbstractFrameDecorator::DEFAULT_COUNTER.
const DefaultCounter = "-dompdf-default-counter"

// ResetCounters is AbstractFrameDecorator::reset_counters.
func (t *Tree) ResetCounters(frame int32, counters map[string]int) {
	for id, value := range counters {
		t.ResetCounter(frame, id, value)
	}
}

// ResetCounter is AbstractFrameDecorator::reset_counter: the counter lives on
// the parent frame.
func (t *Tree) ResetCounter(frame int32, id string, value int) {
	parent := t.Frames[frame].Parent
	if t.Frames[parent].Counters == nil {
		t.Frames[parent].Counters = map[string]int{}
	}
	t.Frames[parent].Counters[id] = value
}

// DecrementCounters is AbstractFrameDecorator::decrement_counters.
func (t *Tree) DecrementCounters(frame int32, counters map[string]int) {
	for id, increment := range counters {
		t.IncrementCounter(frame, id, -increment)
	}
}

// IncrementCounters is AbstractFrameDecorator::increment_counters.
func (t *Tree) IncrementCounters(frame int32, counters map[string]int) {
	for id, increment := range counters {
		t.IncrementCounter(frame, id, increment)
	}
}

// IncrementCounter is AbstractFrameDecorator::increment_counter.
func (t *Tree) IncrementCounter(frame int32, id string, increment int) {
	counterFrame := t.LookupCounterFrame(frame, id, true)
	if t.Frames[counterFrame].Counters == nil {
		t.Frames[counterFrame].Counters = map[string]int{}
	}
	t.Frames[counterFrame].Counters[id] += increment
}

// LookupCounterFrame is AbstractFrameDecorator::lookup_counter_frame: the
// nearest ancestor with the counter in scope, or (with autoReset) the parent
// with a fresh counter.
func (t *Tree) LookupCounterFrame(frame int32, id string, autoReset bool) int32 {
	for f := t.Frames[frame].Parent; f >= 0; f = t.Frames[f].Parent {
		if _, ok := t.Frames[f].Counters[id]; ok {
			return f
		}
	}
	if autoReset {
		parent := t.Frames[frame].Parent
		if t.Frames[parent].Counters == nil {
			t.Frames[parent].Counters = map[string]int{}
		}
		t.Frames[parent].Counters[id] = 0
		return parent
	}
	return -1
}

// CounterValue is AbstractFrameDecorator::counter_value.
func (t *Tree) CounterValue(frame int32, id, counterType string) string {
	value := 0
	if v, ok := t.Frames[frame].Counters[id]; ok {
		value = v
	}

	switch counterType {
	case "decimal":
		return strconv.Itoa(value)

	case "decimal-leading-zero":
		return strPadLeft(strconv.Itoa(value), 2, "0")

	case "lower-roman":
		return Dec2Roman(value)

	case "upper-roman":
		return strings.ToUpper(Dec2Roman(value))

	case "lower-latin", "lower-alpha":
		return string(rune(((value - 1) % 26) + int('a')))

	case "upper-latin", "upper-alpha":
		return string(rune(((value - 1) % 26) + int('A')))

	case "lower-greek":
		return string(rune(value + 944))

	case "upper-greek":
		return string(rune(value + 912))
	}
	return strconv.Itoa(value)
}

// strPadLeft is str_pad($s, $len, "0", STR_PAD_LEFT).
func strPadLeft(s string, length int, pad string) string {
	for len(s) < length {
		s = pad + s
	}
	return s
}

// Dec2Roman is Helpers::dec2roman.
func Dec2Roman(num int) string {
	ones := []string{"", "i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix"}
	tens := []string{"", "x", "xx", "xxx", "xl", "l", "lx", "lxx", "lxxx", "xc"}
	hund := []string{"", "c", "cc", "ccc", "cd", "d", "dc", "dcc", "dccc", "cm"}
	thou := []string{"", "m", "mm", "mmm"}

	if num >= 4000 || num <= 0 {
		return strconv.Itoa(num)
	}

	// PHP reverses the string of the number and switches on its length
	fwd := strconv.Itoa(num)
	digits := make([]byte, len(fwd))
	for i := range fwd {
		digits[i] = fwd[len(fwd)-1-i]
	}
	ret := ""
	switch len(digits) {
	case 4:
		ret += thou[digits[3]-'0']
		fallthrough
	case 3:
		ret += hund[digits[2]-'0']
		fallthrough
	case 2:
		ret += tens[digits[1]-'0']
		fallthrough
	case 1:
		ret += ones[digits[0]-'0']
	}

	return ret
}

// Dec2Base26 is Helpers::dec2base26: 1 is "a", 26 "z", 27 "aa".
func Dec2Base26(num int) string {
	if num <= 0 {
		return strconv.Itoa(num)
	}
	ret := ""
	for num > 0 {
		remainder := (num - 1) % 26
		ret = string(rune(97+remainder)) + ret
		num = (num - 1) / 26
	}
	return ret
}
