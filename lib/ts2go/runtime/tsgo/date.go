package tsgo

import (
	"math"
	"strconv"
	"time"
)

// Date exposes the closed Date surface to generated code. The clock is the
// runtime NowMillis facility, which hosts can replace for deterministic runs.
var Date = namespaceValue(map[string]Value{
	"now": Native(func(args ...Value) Value { return Number(NowMillis()) }),
})

// dateMillisKey is the hidden slot holding a Date value's epoch milliseconds.
const dateMillisKey = "__ts2goDateMillis"

// NewDate builds a Date object from optional constructor arguments: no
// argument means the current clock, one numeric argument is epoch
// milliseconds, and a single string argument is parsed as an ISO-8601 date.
// The object carries the Date prototype methods below as hidden members.
func NewDate(args ...Value) Value {
	var millis float64
	switch len(args) {
	case 0:
		millis = NowMillis()
	default:
		first := args[0]
		if first.kind == KindString {
			parsed, err := parseDateISO(utf16ToGo(first.units))
			if err != nil {
				return Number(math.NaN())
			}
			millis = float64(parsed.UnixMilli())
		} else {
			millis = Num(first)
		}
	}
	obj := NewObject()
	obj.object.setHidden(dateMillisKey, millis)
	obj.object.setHidden("getTime", Native(func(_ ...Value) Value { return Number(millis) }))
	obj.object.setHidden("valueOf", Native(func(_ ...Value) Value { return Number(millis) }))
	obj.object.setHidden("toISOString", Native(func(_ ...Value) Value {
		return String(time.UnixMilli(int64(millis)).UTC().Format("2006-01-02T15:04:05.000Z"))
	}))
	obj.object.setHidden("toJSON", Native(func(_ ...Value) Value {
		return String(time.UnixMilli(int64(millis)).UTC().Format("2006-01-02T15:04:05.000Z"))
	}))
	obj.object.setHidden("toString", Native(func(_ ...Value) Value {
		return String(time.UnixMilli(int64(millis)).UTC().Format(time.RFC1123))
	}))
	obj.object.setHidden("toLocaleString", Native(func(_ ...Value) Value {
		return String(formatLocaleDate(millis))
	}))
	obj.object.setHidden("toLocaleDateString", Native(func(_ ...Value) Value {
		return String(time.UnixMilli(int64(millis)).Local().Format("1/2/2006"))
	}))
	obj.object.setHidden("toLocaleTimeString", Native(func(_ ...Value) Value {
		return String(time.UnixMilli(int64(millis)).Local().Format("3:04:05 PM"))
	}))
	obj.object.setHidden("getFullYear", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Year()))
	}))
	obj.object.setHidden("getMonth", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Month()))
	}))
	obj.object.setHidden("getDate", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Day()))
	}))
	obj.object.setHidden("getDay", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Weekday()))
	}))
	obj.object.setHidden("getHours", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Hour()))
	}))
	obj.object.setHidden("getMinutes", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Minute()))
	}))
	obj.object.setHidden("getSeconds", Native(func(_ ...Value) Value {
		return Number(float64(time.UnixMilli(int64(millis)).Local().Second()))
	}))
	obj.object.setHidden("getMilliseconds", Native(func(_ ...Value) Value {
		return Number(math.Mod(millis, 1000))
	}))
	return ObjectValue(obj.object)
}

// dateMillis reports the epoch milliseconds of a Date object, or NaN for
// values that are not Dates built by NewDate.
func dateMillis(v Value) (float64, bool) {
	if v.kind != KindObject || v.object == nil {
		return 0, false
	}
	raw, ok := v.object.hiddenValue(dateMillisKey)
	if !ok {
		return 0, false
	}
	millis, ok := raw.(float64)
	if !ok {
		return 0, false
	}
	return millis, true
}

func math_Mod(a, b float64) float64 {
	return math.Mod(a, b)
}

func parseDateISO(s string) (time.Time, error) {
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, strconv.ErrSyntax
}

// formatLocaleDate renders the deterministic en-US default shape used by
// Date.prototype.toLocaleString (M/D/yyyy, h:mm:ss a PM), local time.
func formatLocaleDate(millis float64) string {
	t := time.UnixMilli(int64(millis)).Local()
	return t.Format("1/2/2006, 3:04:05 PM")
}

func stringFromValue(v Value) string {
	if v.kind == KindString {
		return utf16ToGo(v.units)
	}
	return utf16ToGo(v.ToStringValue().UTF16())
}