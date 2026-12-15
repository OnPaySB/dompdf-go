package style

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// PHP's round() modes (ext/standard/php_math.h).
const (
	phpRoundHalfUp   = 1
	phpRoundHalfOdd  = 2
	phpRoundHalfEven = 3
	phpRoundHalfDown = 4
)

// phpIntLog10Abs is php_intlog10abs: floor(log10(fabs(val))), with a binary
// search for the middle range.
func phpIntLog10Abs(value float64) int {
	value = math.Abs(value)
	if value < 1e-8 || value > 1e22 {
		return int(floatToInt64(math.Floor(math.Log10(value))))
	}
	result := 15
	values := [31]float64{
		1e-8, 1e-7, 1e-6, 1e-5, 1e-4, 1e-3, 1e-2, 1e-1, 1e0, 1e1, 1e2,
		1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13,
		1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22,
	}
	if value < values[result] {
		result -= 8
	} else {
		result += 8
	}
	if value < values[result] {
		result -= 4
	} else {
		result += 4
	}
	if value < values[result] {
		result -= 2
	} else {
		result += 2
	}
	if value < values[result] {
		result -= 1
	} else {
		result += 1
	}
	if value < values[result] {
		result -= 1
	}
	result -= 8
	return result
}

// phpIntPow10 is php_intpow10: exact powers for 0..22.
func phpIntPow10(power int) float64 {
	if power < 0 || power > 22 {
		return math.Pow(10.0, float64(power))
	}
	powers := [23]float64{
		1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11,
		1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22,
	}
	return powers[power]
}

// phpRoundHelper is php_round_helper.
func phpRoundHelper(value float64, mode int) float64 {
	var tmp float64
	if value >= 0.0 {
		tmp = math.Floor(value + 0.5)
		if (mode == phpRoundHalfDown && value == (-0.5+tmp)) ||
			(mode == phpRoundHalfEven && value == (0.5+2*math.Floor(tmp/2.0))) ||
			(mode == phpRoundHalfOdd && value == (0.5+2*math.Floor(tmp/2.0)-1.0)) {
			tmp = tmp - 1.0
		}
	} else {
		tmp = math.Ceil(value - 0.5)
		if (mode == phpRoundHalfDown && value == (0.5+tmp)) ||
			(mode == phpRoundHalfEven && value == (-0.5+2*math.Ceil(tmp/2.0))) ||
			(mode == phpRoundHalfOdd && value == (-0.5+2*math.Ceil(tmp/2.0)+1.0)) {
			tmp = tmp + 1.0
		}
	}
	return tmp
}

// phpRound is PHP's _php_math_round, the round() implementation of PHP 8.
func phpRound(value float64, places int, mode int) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value == 0.0 {
		return value
	}

	precisionPlaces := 14 - phpIntLog10Abs(value)
	f1 := phpIntPow10(absInt(places))

	var tmp float64
	if precisionPlaces > places && precisionPlaces-15 < places {
		usePrecision := precisionPlaces
		f2 := phpIntPow10(absInt(usePrecision))
		if usePrecision >= 0 {
			tmp = value * f2
		} else {
			tmp = value / f2
		}
		tmp = phpRoundHelper(tmp, mode)
		usePrecision = places - precisionPlaces
		f2 = phpIntPow10(absInt(usePrecision))
		tmp = tmp / f2
	} else {
		if places >= 0 {
			tmp = value * f1
		} else {
			tmp = value / f1
		}
		if math.Abs(tmp) >= 1e15 {
			return value
		}
	}

	tmp = phpRoundHelper(tmp, mode)

	if absInt(places) < 23 {
		if places > 0 {
			tmp = tmp / f1
		} else {
			tmp = tmp * f1
		}
	} else {
		s := fmt.Sprintf("%15fe%d", tmp, -places)
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return value
		}
		tmp = v
	}
	return tmp
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// floatvalPHP casts a value to float as PHP's floatval() does.
func floatvalPHP(v Value) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		return phpFloatCast(x)
	case bool:
		if x {
			return 1
		}
		return 0
	default:
		// arrays cast to 1 when non-empty, 0 when empty
		if a, ok := v.([]Value); ok && len(a) > 0 {
			return 1
		}
		return 0
	}
}

// parseFunc is Style::parse_func: the shunting-yard tokenizer over a CSS math
// function expression. Returns nil when the parentheses are unbalanced or the
// expression is empty.
func parseFunc(expr string) []string {
	if strings.Count(expr, "(") != strings.Count(expr, ")") {
		return nil
	}
	expr = strings.NewReplacer("(", " ( ", ")", " ) ", "*", " * ", "/", " / ", ",", " , ").Replace(expr)
	expr = strings.TrimSpace(collapseSpace(expr))
	if expr == "" {
		return nil
	}

	precedence := map[string]int{"*": 3, "/": 3, "+": 2, "-": 2, ",": 1}
	isFunc := func(s string) bool { return mathFuncs[s] }

	var opStack []string
	var queue []string

	for _, part := range strings.Split(expr, " ") {
		if part == "(" {
			opStack = append(opStack, part)
		} else if isFunc(strings.ToLower(part)) {
			opStack = append(opStack, strings.ToLower(part))
		} else if part == ")" {
			for len(opStack) > 0 && opStack[len(opStack)-1] != "(" && !isFunc(opStack[len(opStack)-1]) {
				queue = append(queue, opStack[len(opStack)-1])
				opStack = opStack[:len(opStack)-1]
			}
			if len(opStack) > 0 && opStack[len(opStack)-1] == "(" {
				opStack = opStack[:len(opStack)-1]
			}
			if len(opStack) > 0 && isFunc(opStack[len(opStack)-1]) {
				queue = append(queue, opStack[len(opStack)-1])
				opStack = opStack[:len(opStack)-1]
			}
		} else if _, ok := precedence[part]; ok {
			for len(opStack) > 0 && opStack[len(opStack)-1] != "(" && precedence[opStack[len(opStack)-1]] >= precedence[part] {
				queue = append(queue, opStack[len(opStack)-1])
				opStack = opStack[:len(opStack)-1]
			}
			opStack = append(opStack, part)
		} else {
			queue = append(queue, part)
		}
	}
	for len(opStack) > 0 {
		queue = append(queue, opStack[len(opStack)-1])
		opStack = opStack[:len(opStack)-1]
	}
	return queue
}

func collapseSpace(s string) string {
	var b strings.Builder
	space := false
	for i := 0; i < len(s); i++ {
		if isPHPSpace(s[i]) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteByte(s[i])
	}
	return b.String()
}

// mathFuncs is Style::CSS_MATH_FUNCTIONS.
var mathFuncs = map[string]bool{
	"calc": true, "min": true, "max": true, "clamp": true,
	"round": true, "mod": true, "rem": true,
	"sin": true, "cos": true, "tan": true,
	"asin": true, "acos": true, "atan": true, "atan2": true,
	"pow": true, "sqrt": true, "hypot": true, "log": true, "exp": true,
	"abs": true, "sign": true,
}

// evaluateFunc is Style::evaluate_func: evaluates an RPN expression from
// parse_func to points, or nil when it is invalid. Stack values are float64
// numbers or []Value argument lists (PHP arrays from the comma operator).
func (s *Style) evaluateFunc(rpn []string, refSize float64, fontSize *float64) *float64 {
	if len(rpn) == 0 {
		return nil
	}
	var stack []Value
	push := func(v Value) { stack = append(stack, v) }
	pop := func() Value {
		if len(stack) == 0 {
			return nil
		}
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v
	}
	num := func(v Value) (float64, bool) {
		switch x := v.(type) {
		case float64:
			return x, true
		case int:
			return float64(x), true
		default:
			return 0, false
		}
	}

	for _, part := range rpn {
		if mathFuncs[part] {
			argvRaw := pop()
			argv, ok := argvRaw.([]Value)
			if !ok {
				if argvRaw == nil {
					// PHP coerces the null argument to 0 for numeric functions
					argv = []Value{nil}
				} else {
					argv = []Value{argvRaw}
				}
			}
			argc := len(argv)
			if part == "calc" {
				// calc passes its single argument through, even an array
				if argc != 1 {
					return nil
				}
				push(argv[0])
				continue
			}
			args := make([]float64, argc)
			argsOK := true
			for i, a := range argv {
				if a == nil {
					args[i] = 0
					continue
				}
				f, ok := num(a)
				if !ok {
					argsOK = false
				}
				args[i] = f
			}
			if !argsOK {
				// PHP raises a TypeError for arrays here
				return nil
			}
			switch part {
			case "abs", "acos", "asin", "atan", "cos", "exp", "sin", "sqrt", "tan":
				if argc != 1 {
					return nil
				}
				var r float64
				switch part {
				case "abs":
					r = math.Abs(args[0])
				case "acos":
					r = math.Acos(args[0])
				case "asin":
					r = math.Asin(args[0])
				case "atan":
					r = math.Atan(args[0])
				case "cos":
					r = math.Cos(args[0])
				case "exp":
					r = math.Exp(args[0])
				case "sin":
					r = math.Sin(args[0])
				case "sqrt":
					r = math.Sqrt(args[0])
				case "tan":
					r = math.Tan(args[0])
				}
				push(r)
			case "atan2", "hypot", "pow":
				if argc != 2 {
					return nil
				}
				var r float64
				switch part {
				case "atan2":
					r = math.Atan2(args[0], args[1])
				case "hypot":
					r = math.Hypot(args[0], args[1])
				case "pow":
					r = math.Pow(args[0], args[1])
				}
				push(r)
			case "log":
				if argc == 1 {
					push(math.Log(args[0]))
				} else if argc == 2 {
					if args[1] == 2.0 {
						push(math.Log2(args[0]))
					} else if args[1] == 10.0 {
						push(math.Log10(args[0]))
					} else if args[1] == 1.0 {
						push(math.NaN())
					} else if args[1] <= 0.0 {
						// zend_argument_value_error throws in PHP; fatal here
						return nil
					} else {
						push(math.Log(args[0]) / math.Log(args[1]))
					}
				} else {
					return nil
				}
			case "max":
				if argc == 0 {
					return nil
				}
				best := argv[0]
				bestN, bestOK := num(best)
				for _, a := range argv[1:] {
					n, ok := num(a)
					if !ok || !bestOK {
						// arrays compare greater than numbers in PHP
						if _, isArr := a.([]Value); isArr {
							if _, bestArr := best.([]Value); !bestArr {
								best = a
								bestOK = false
							}
						}
						continue
					}
					if n > bestN {
						best, bestN = a, n
					}
				}
				push(best)
			case "min":
				if argc == 0 {
					return nil
				}
				best := argv[0]
				bestN, bestOK := num(best)
				for _, a := range argv[1:] {
					n, ok := num(a)
					if !ok || !bestOK {
						if _, isArr := a.([]Value); isArr {
							// arrays are greater, so a number wins over an array
							if _, bestArr := best.([]Value); bestArr {
								best = a
								bestN, bestOK = n, ok
							}
						}
						continue
					}
					if n < bestN {
						best, bestN = a, n
					}
				}
				push(best)
			case "mod":
				if argc != 2 || args[1] == 0.0 {
					return nil
				}
				if args[1] > 0 {
					push(args[0] - math.Floor(args[0]/args[1])*args[1])
				} else {
					push(args[0] - math.Ceil(args[0]*-1/args[1])*args[1]*-1)
				}
			case "rem":
				if argc != 2 || args[1] == 0.0 {
					return nil
				}
				push(args[0] - (float64(floatToInt64(args[0]/args[1])) * args[1]))
			case "round":
				if argc != 2 || args[1] == 0.0 {
					return nil
				}
				if args[0] >= 0 {
					push(phpRound(args[0]/args[1], 0, phpRoundHalfUp) * args[1])
				} else {
					push(phpRound(args[0]/args[1], 0, phpRoundHalfDown) * args[1])
				}
			case "clamp":
				if argc != 3 {
					return nil
				}
				v := args[1]
				if args[2] < v {
					v = args[2]
				}
				if args[0] > v {
					v = args[0]
				}
				push(v)
			case "sign":
				if argc != 1 {
					return nil
				}
				if args[0] == 0 {
					push(0.0)
				} else {
					push(args[0] / math.Abs(args[0]))
				}
			default:
				return nil
			}
		} else if part == "*" || part == "/" || part == "+" || part == "-" || part == "," {
			rightValue := pop()
			leftValue := pop()
			if rightValue == nil || leftValue == nil {
				return nil
			}
			switch part {
			case "*":
				lo, lok := num(leftValue)
				ro, rok := num(rightValue)
				if !lok || !rok {
					return nil
				}
				push(lo * ro)
			case "/":
				lo, lok := num(leftValue)
				ro, rok := num(rightValue)
				if !lok || !rok {
					return nil
				}
				if ro == 0.0 {
					return nil
				}
				push(lo / ro)
			case "+":
				lo, lok := num(leftValue)
				ro, rok := num(rightValue)
				if !lok || !rok {
					return nil
				}
				push(lo + ro)
			case "-":
				lo, lok := num(leftValue)
				ro, rok := num(rightValue)
				if !lok || !rok {
					return nil
				}
				push(lo - ro)
			case ",":
				if l, ok := leftValue.([]Value); ok {
					push(append(l, rightValue))
				} else {
					push([]Value{leftValue, rightValue})
				}
			}
		} else {
			val := s.singleLengthInPt(part, refSize, fontSize)
			if val == nil {
				return nil
			}
			push(*val)
		}
	}

	if len(stack) > 1 {
		return nil
	}
	r := floatvalPHP(stack[0])
	return &r
}
