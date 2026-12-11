package tsgo

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// numberMethod supplies Number.prototype methods reachable from generated
// code. Dispatch is value-based: every numeric value sees the same methods.
func numberMethod(value float64, name string) (Value, bool) {
	switch name {
	case "toFixed":
		return Native(func(args ...Value) Value {
			digits := toFixedDigits(Arg(args, 0))
			return String(formatFixed(value, digits))
		}), true
	case "toLocaleString":
		return Native(func(_ ...Value) Value { return String(formatLocaleNumber(value)) }), true
	}
	return Undefined, false
}

func toFixedDigits(v Value) int {
	n := toIntegerOrInfinity(v)
	if n < 0 || n > 100 {
		Throw(RangeError("toFixed() digits argument must be between 0 and 100"))
		return 0
	}
	return int(n)
}

// formatFixed renders a number in fixed notation with exactly digits decimals.
// Infinity and NaN stringify as their JavaScript spellings regardless of digits.
func formatFixed(value float64, digits int) string {
	if math.IsNaN(value) {
		return "NaN"
	}
	if math.IsInf(value, 1) {
		return "Infinity"
	}
	if math.IsInf(value, -1) {
		return "-Infinity"
	}
	return strconv.FormatFloat(value, 'f', digits, 64)
}

// formatLocaleNumber applies the deterministic en-US default grouping used by
// Number.prototype.toLocaleString: thousands separators and up to three
// fraction digits, without locale-sensitive currency or unit formatting.
func formatLocaleNumber(value float64) string {
	if math.IsNaN(value) {
		return "NaN"
	}
	if math.IsInf(value, 1) {
		return "Infinity"
	}
	if math.IsInf(value, -1) {
		return "-Infinity"
	}
	text := formatNumberJS(value)
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign = "-"
		text = text[1:]
	}
	whole, fraction, hasFraction := strings.Cut(text, ".")
	if exp := strings.IndexByte(whole, 'e'); exp >= 0 {
		return sign + whole // Exponential notation is left untouched.
	}
	grouped := make([]byte, 0, len(whole)+len(whole)/3)
	for i, ch := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, byte(ch))
	}
	if hasFraction {
		return sign + string(grouped) + "." + fraction
	}
	return sign + string(grouped)
}

// stringMatch implements String.prototype.match for the deterministic RegExp
// subset already available through RegExpMatch. A regexp argument may be a
// string pattern, or an object with source and flags properties. The result is
// an array of captures with index and input properties, or Null on no match.
func stringMatch(units []uint16, pattern Value) Value {
	text := utf16ToGo(units)
	source, flags := "", ""
	switch {
	case pattern.kind == KindString:
		source = pattern.GoString()
	case pattern.kind == KindObject:
		source = Get(pattern, String("source")).GoString()
		flags = Get(pattern, String("flags")).GoString()
	default:
		source = pattern.GoString()
	}
	expr, err := translateRegExp(source, flags)
	if err != nil {
		Throw(SyntaxError(err.Error()))
		return Undefined
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		Throw(SyntaxError("unsupported regular expression"))
		return Undefined
	}
	loc := re.FindStringSubmatchIndex(text)
	if loc == nil {
		return Null
	}
	result := NewArray()
	resultArray := result.Array()
	resultArray.Set(0, String(text[loc[0]:loc[1]]))
	for group := 1; group < len(loc)/2; group++ {
		start, end := loc[2*group], loc[2*group+1]
		capture := Undefined
		if start >= 0 {
			capture = String(text[start:end])
		}
		resultArray.Set(group, capture)
	}
	Set(result, String("index"), Number(float64(loc[0])))
	Set(result, String("input"), String(text))
	return result
}
