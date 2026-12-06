package tsgo

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The helpers in this file cover the closed subset of RegExp, Date, and
// property enumeration used by extension parsing/formatting code. They are
// explicit runtime entry points: the compiler only exposes them through
// declared host functions, so no approximation of the full JavaScript
// built-ins is emitted.

// NowMillis reports wall-clock milliseconds since the Unix epoch. The clock is
// a host/runtime facility: generated code never reads the system clock
// directly, and hosts can substitute it for deterministic execution.
var NowMillis = func() float64 { return float64(time.Now().UnixMilli()) }

// SetNowMillis installs the clock used by Date.now. Passing nil restores the
// default wall-clock implementation.
func SetNowMillis(clock func() float64) {
	if clock == nil {
		clock = func() float64 { return float64(time.Now().UnixMilli()) }
	}
	NowMillis = clock
}

// RegExpMatch reports whether pattern matches text. Only a deterministic
// subset of JavaScript regular expressions is accepted: literals, ., classes,
// escapes, anchors, groups, alternation, and the quantifiers *, +, ?, {n,m}.
// Backreferences, lookaround, and Unicode property escapes fail closed with a
// SyntaxError payload.
func RegExpMatch(pattern, flags, text string) Value {
	source, err := translateRegExp(pattern, flags)
	if err != nil {
		Throw(SyntaxError(err.Error()))
		return Undefined
	}
	matched, err := regexp.MatchString(source, text)
	if err != nil {
		Throw(SyntaxError("unsupported regular expression"))
		return Undefined
	}
	return Bool(matched)
}

// RegExpFlags validates the supported flags: i (case-insensitive) and m
// (multiline). Other flags fail closed.
func RegExpFlags(flags string) Value {
	for _, flag := range flags {
		if flag != 'i' && flag != 'm' {
			Throw(SyntaxError("unsupported regular expression flag " + string(flag)))
			return Undefined
		}
	}
	return String(flags)
}

func translateRegExp(pattern, flags string) (string, error) {
	if strings.Contains(pattern, `\p{`) || strings.Contains(pattern, `\P{`) ||
		strings.Contains(pattern, "(?<") || strings.Contains(pattern, `\k<`) ||
		strings.Contains(pattern, `\1`) {
		return "", errUnsupportedRegExp
	}
	var out strings.Builder
	if strings.Contains(flags, "i") {
		out.WriteString("(?i)")
	}
	if strings.Contains(flags, "m") {
		out.WriteString("(?m)")
	}
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		switch ch {
		case '\\':
			if i+1 >= len(pattern) {
				return "", errUnsupportedRegExp
			}
			i++
			next := pattern[i]
			switch next {
			case 'd', 'D', 's', 'S', 'w', 'W', 'b', 'B':
				// Go's RE2 accepts these classes; \b is word boundary.
				out.WriteByte('\\')
				out.WriteByte(next)
			case 'n':
				out.WriteString(`\n`)
			case 'r':
				out.WriteString(`\r`)
			case 't':
				out.WriteString(`\t`)
			case 'u':
				// \uXXXX: decode to the rune so RE2 sees a literal.
				if i+4 >= len(pattern) {
					return "", errUnsupportedRegExp
				}
				code, err := strconv.ParseUint(pattern[i+1:i+5], 16, 16)
				if err != nil {
					return "", errUnsupportedRegExp
				}
				out.WriteString(regexpQuoteRune(rune(code)))
				i += 4
			default:
				out.WriteByte('\\')
				out.WriteByte(next)
			}
		case '[':
			out.WriteByte('[')
			for i+1 < len(pattern) && pattern[i+1] != ']' {
				i++
				if pattern[i] == '\\' && i+1 < len(pattern) {
					i++
					out.WriteByte('\\')
				}
				out.WriteByte(pattern[i])
			}
			if i+1 >= len(pattern) {
				return "", errUnsupportedRegExp
			}
			i++
			out.WriteByte(']')
		default:
			out.WriteByte(ch)
		}
	}
	return out.String(), nil
}

func regexpQuoteRune(r rune) string {
	if r < 0x20 || r > 0x7e {
		return `\x{` + strconv.FormatInt(int64(r), 16) + `}`
	}
	return string(r)
}

// DateUTC parses an ISO-8601 timestamp into milliseconds since the epoch.
// Invalid timestamps fail closed with a RangeError payload.
func DateUTC(text string) Value {
	parsed, err := parseISO8601(text)
	if err != nil {
		Throw(RangeError("Invalid Date"))
		return Undefined
	}
	return Number(float64(parsed.UnixMilli()))
}

// DateFromMillis constructs a Date-like object from epoch milliseconds. Only
// the UTC ISO getter is exposed; local time and Intl formatting stay outside
// the supported subset.
func DateFromMillis(millis float64) Value {
	if math.IsNaN(millis) || math.IsInf(millis, 0) {
		o := NewObject()
		Set(o, String("valid"), Bool(false))
		Set(o, String("iso"), String("Invalid Date"))
		return o
	}
	seconds, fraction := math.Modf(millis / 1000)
	t := time.Unix(int64(seconds), int64(math.Round(fraction*1e9))).UTC()
	o := NewObject()
	Set(o, String("valid"), Bool(true))
	Set(o, String("millis"), Number(millis))
	Set(o, String("iso"), String(t.Format("2006-01-02T15:04:05.000Z")))
	Set(o, String("year"), Number(float64(t.Year())))
	Set(o, String("month"), Number(float64(int(t.Month())-1)))
	Set(o, String("day"), Number(float64(t.Day())))
	return o
}

func parseISO8601(text string) (time.Time, error) {
	layouts := []string{
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05.999999999Z",
		"2006-01-02T15:04:05Z",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errInvalidDate
}

// EnumerableKeys returns own enumerable keys in JavaScript order: canonical
// integer indices ascending, then string keys in insertion order. The result
// is an array of string values, matching Object.keys at host boundaries.
func EnumerableKeys(value Value) Value {
	var keys []Value
	switch value.kind {
	case KindObject:
		if obj := value.Object(); obj != nil {
			for _, key := range obj.Keys() {
				keys = append(keys, key)
			}
		}
	case KindArray:
		if arr := value.Array(); arr != nil {
			for i := 0; i < arr.Len(); i++ {
				if arr.Has(i) {
					keys = append(keys, String(strconv.Itoa(i)))
				}
			}
			if arr.props != nil {
				obj := &Object{props: arr.props}
				for _, key := range obj.Keys() {
					if _, ok := arrayIndex(key.GoString()); !ok {
						keys = append(keys, key)
					}
				}
			}
		}
	case KindString:
		for i := range value.UTF16() {
			keys = append(keys, String(strconv.Itoa(i)))
		}
	}
	out := NewArray(keys...)
	sort.SliceStable(out.Array().items, func(i, j int) bool {
		ki, ni := arrayIndex(out.Array().items[i].GoString())
		kj, nj := arrayIndex(out.Array().items[j].GoString())
		if ni && nj {
			return ki < kj
		}
		return false
	})
	return out
}

// UTF16Length returns the number of UTF-16 code units in value. It matches the
// string length property even when the value crosses a host boundary where
// Go strings are UTF-8.
func UTF16Length(value Value) Value {
	return Number(float64(len(value.ToStringValue().UTF16())))
}

// UTF16At returns one UTF-16 code unit as a single-code-unit string. Negative
// or out-of-range indices return the empty string.
func UTF16At(value Value, index float64) Value {
	units := value.ToStringValue().UTF16()
	if index < 0 || index != math.Trunc(index) || int(index) >= len(units) {
		return String("")
	}
	return StringFromUTF16([]uint16{units[int(index)]})
}

// UTF16CodeUnitAt returns the numeric UTF-16 code unit at index, or NaN when
// the index is out of range.
func UTF16CodeUnitAt(value Value, index float64) Value {
	units := value.ToStringValue().UTF16()
	if index < 0 || index != math.Trunc(index) || int(index) >= len(units) {
		return NaN
	}
	return Number(float64(units[int(index)]))
}

// UTF16FromGo converts a UTF-8 Go string, including WTF-8 surrogate encodings,
// into a JavaScript string value.
func UTF16FromGo(text string) Value { return String(text) }

// UTF16ToGo converts a JavaScript string to UTF-8, replacing unpaired
// surrogates with U+FFFD as required when values cross a host boundary.
func UTF16ToGo(value Value) string { return value.ToStringValue().GoString() }

// UTF16FromUnits constructs a JavaScript string from code units. The input is
// copied so host-owned buffers cannot be mutated after the call.
func UTF16FromUnits(units []uint16) Value { return StringFromUTF16(units) }

// UTF16Ensemble is a convenience helper for hosts that need the original
// code units and the UTF-8 rendering of the same value.
func UTF16Ensemble(value Value) ([]uint16, string) {
	units := value.ToStringValue().UTF16()
	return append([]uint16(nil), units...), utf16ToGo(units)
}

var (
	errUnsupportedRegExp = regexpError("unsupported regular expression syntax")
	errInvalidDate       = regexpError("invalid date")
)

type regexpError string

func (e regexpError) Error() string { return string(e) }
