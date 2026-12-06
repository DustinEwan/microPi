package tsgo

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// StringRaw implements String.raw: raw template segments are concatenated
// with substitutions placed between them. Values are joined as UTF-16 code
// units so lone surrogates survive exactly as in JavaScript.
func StringRaw(args ...Value) Value {
	if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
		Throw(TypeError("Cannot convert undefined or null to object"))
	}
	raw := Get(args[0], String("raw"))
	if raw.IsNull() || raw.IsUndefined() {
		Throw(TypeError("Cannot convert undefined or null to object"))
	}
	length := int(Get(raw, String("length")).ToNumber())
	units := make([]uint16, 0)
	for i := 0; i < length; i++ {
		part := Get(raw, Number(float64(i))).ToStringValue()
		units = append(units, part.UTF16()...)
		if i+1 < length && i < len(args)-1 {
			sub := args[i+1].ToStringValue()
			units = append(units, sub.UTF16()...)
		}
	}
	return StringFromUTF16(units)
}

// utf16FromGo converts a UTF-8 Go string to UTF-16 code units. WTF-8 encoded
// surrogates are recognized so lone surrogates survive the conversion; other
// invalid UTF-8 bytes become U+FFFD.
func utf16FromGo(s string) []uint16 {
	units := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		if surrogate, size, ok := wtf8SurrogateAt(s, i); ok {
			units = append(units, surrogate)
			i += size
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			units = append(units, uint16(unicode.ReplacementChar))
			i++
			continue
		}
		if r < 0x10000 {
			units = append(units, uint16(r))
		} else {
			r -= 0x10000
			units = append(units, 0xd800+uint16(r>>10), 0xdc00+uint16(r&0x3ff))
		}
		i += size
	}
	return units
}

// wtf8SurrogateAt decodes a three-byte UTF-8 encoding of a surrogate code
// point (which is not valid Unicode scalar value UTF-8).
func wtf8SurrogateAt(s string, i int) (uint16, int, bool) {
	if i+3 > len(s) || s[i] != 0xed {
		return 0, 0, false
	}
	b1, b2 := s[i+1], s[i+2]
	if b1 < 0xa0 || b1 > 0xbf || b2 < 0x80 || b2 > 0xbf {
		return 0, 0, false
	}
	u := uint16(0xd000) | (uint16(b1&0x3f) << 6) | uint16(b2&0x3f)
	return u, 3, true
}

// utf16ToGo converts UTF-16 code units to UTF-8, replacing unpaired
// surrogates with U+FFFD.
func utf16ToGo(units []uint16) string {
	var b strings.Builder
	b.Grow(len(units))
	for i := 0; i < len(units); i++ {
		u := units[i]
		if !utf16.IsSurrogate(rune(u)) {
			b.WriteRune(rune(u))
			continue
		}
		if i+1 < len(units) && isSurrogatePair(u, units[i+1]) {
			b.WriteRune(utf16.DecodeRune(rune(u), rune(units[i+1])))
			i++
			continue
		}
		b.WriteRune(unicode.ReplacementChar)
	}
	return b.String()
}

func isSurrogatePair(hi, lo uint16) bool {
	return hi >= 0xd800 && hi <= 0xdbff && lo >= 0xdc00 && lo <= 0xdfff
}

func isJSWhitespace(r rune) bool {
	return r == 0xfeff || unicode.IsSpace(r)
}

func trimJSWhitespace(s string) string {
	return strings.TrimFunc(s, isJSWhitespace)
}

// stringToNumber implements the ECMAScript StringNumericLiteral grammar.
func stringToNumber(units []uint16) float64 {
	s := trimJSWhitespace(utf16ToGo(units))
	if s == "" {
		return 0
	}

	sign := ""
	if s[0] == '+' || s[0] == '-' {
		if s[0] == '-' {
			sign = "-"
		}
		s = s[1:]
	}
	lower := strings.ToLower(s)
	if lower == "infinity" {
		if sign == "-" {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}

	if len(s) >= 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			if digits := s[2:]; digits != "" && allDigits(digits, 16) {
				return parsedIntegerWithSign(sign, digits, 16)
			}
			return math.NaN()
		case 'b', 'B':
			if digits := s[2:]; digits != "" && allDigits(digits, 2) {
				return parsedIntegerWithSign(sign, digits, 2)
			}
			return math.NaN()
		case 'o', 'O':
			if digits := s[2:]; digits != "" && allDigits(digits, 8) {
				return parsedIntegerWithSign(sign, digits, 8)
			}
			return math.NaN()
		}
	}

	if !isDecimalNumericLiteral(s) {
		return math.NaN()
	}
	n, err := strconv.ParseFloat(sign+s, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			if n == 0 {
				// Underflow keeps its sign (Number("-1e-4000") is -0).
				if sign == "-" {
					return math.Copysign(0, -1)
				}
				return 0
			}
			return n
		}
		return math.NaN()
	}
	return n
}

func parsedIntegerWithSign(sign, digits string, base int) float64 {
	var z big.Int
	if _, ok := z.SetString(digits, base); !ok {
		return math.NaN()
	}
	f, _ := z.Float64()
	if sign == "-" {
		return -f
	}
	return f
}

func allDigits(s string, base int) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		d := digitValue(s[i])
		if d < 0 || d >= base {
			return false
		}
	}
	return true
}

func digitValue(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// isDecimalNumericLiteral checks the decimal part of the JS numeric string
// grammar. Go's ParseFloat is more permissive (underscores, hex floats, ...),
// so this validation is needed before calling it.
func isDecimalNumericLiteral(s string) bool {
	i := 0
	intDigits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		intDigits++
	}
	fracDigits := 0
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			fracDigits++
		}
	}
	if intDigits+fracDigits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			expDigits++
		}
		if expDigits == 0 {
			return false
		}
	}
	return i == len(s)
}

// NumberString converts a specialized numeric value to its JS string form.
func NumberString(f float64) Value {
	if f >= 0 && f < 10 && f == math.Trunc(f) {
		return DigitString(int(f))
	}
	return String(formatNumberJS(f))
}

// formatNumberJS formats a float64 using the JavaScript Number::toString
// notation rules: shortest round-tripping digits, fixed notation for exponents
// in [-6, 21), and exponential notation otherwise.
func formatNumberJS(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if f == 0 {
		return "0"
	}

	s := strconv.FormatFloat(f, 'e', -1, 64)
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	ePos := strings.IndexByte(s, 'e')
	mantissa := s[:ePos]
	exp, err := strconv.Atoi(s[ePos+1:])
	if err != nil {
		return s
	}
	digits := strings.ReplaceAll(mantissa, ".", "")
	digits = strings.TrimRight(digits, "0")
	if digits == "" {
		digits = "0"
	}

	var out string
	switch {
	case exp >= -6 && exp < 21 && exp >= 0:
		if len(digits) <= exp+1 {
			out = digits + strings.Repeat("0", exp+1-len(digits))
		} else {
			out = digits[:exp+1] + "." + digits[exp+1:]
		}
	case exp >= -6 && exp < 21:
		out = "0." + strings.Repeat("0", -exp-1) + digits
	default:
		m := digits[:1]
		if len(digits) > 1 {
			m += "." + digits[1:]
		}
		sign := "+"
		e := exp
		if e < 0 {
			sign = "-"
			e = -e
		}
		out = m + "e" + sign + strconv.Itoa(e)
	}
	if neg {
		return "-" + out
	}
	return out
}
