package tsgo

import (
	"math"
	"sort"
	"strings"
	"unicode/utf16"
)

// builtinMember supplies the small set of built-in methods needed for
// generated code and for ToPrimitive conversions.
func builtinMember(v Value, name string) (Value, bool) {
	switch v.kind {
	case KindString:
		if fn, ok := stringMethod(v.units, name); ok {
			return fn, true
		}
	case KindNumber:
		if fn, ok := numberMethod(v.num, name); ok {
			return fn, true
		}
	case KindArray:
		if fn, ok := arrayMethod(v.array, name); ok {
			return fn, true
		}
	}
	if fn, ok := mapMember(v, name); ok {
		return fn, true
	}
	if fn, ok := setMember(v, name); ok {
		return fn, true
	}
	if fn, ok := weakMapMember(v, name); ok {
		return fn, true
	}
	if fn, ok := objectMethod(name); ok {
		return fn, true
	}
	if v.kind == KindFunction {
		if fn, ok := functionMethod(name); ok {
			return fn, true
		}
	}

	switch name {
	case "toString":
		if v.kind == KindFunction {
			return Func(func(_ Value, _ ...Value) Value { return String("function () { [native code] }") }), true
		}
		if v.kind == KindArray {
			return Func(func(_ Value, _ ...Value) Value { return String(arrayJoin(v.array, ",")) }), true
		}
		if v.kind == KindObject {
			return Func(func(_ Value, _ ...Value) Value { return String("[object Object]") }), true
		}
		return Func(func(_ Value, _ ...Value) Value { return v.ToStringValue() }), true
	case "valueOf":
		return Func(func(_ Value, _ ...Value) Value { return v }), true
	}
	return Undefined, false
}

func objectMethod(name string) (Value, bool) {
	if name != "hasOwnProperty" && name != "propertyIsEnumerable" {
		return Undefined, false
	}
	return Func(func(this Value, args ...Value) Value {
		key := propertyKey(Arg(args, 0))
		_, ok := getOwnMember(this, key)
		return Bool(ok)
	}), true
}

func getOwnMember(v Value, key string) (Value, bool) {
	switch v.kind {
	case KindObject:
		v.object.syncSlots()
		return findProp(v.object.props, key)
	case KindArray:
		if i, ok := arrayIndex(key); ok {
			if !v.array.Has(i) {
				return Undefined, false
			}
			return v.array.Get(i), true
		}
		if key == "length" {
			return Number(float64(v.array.length)), true
		}
		return findProp(v.array.props, key)
	case KindFunction:
		return findProp(v.function.props, key)
	}
	return Undefined, false
}

func functionMethod(name string) (Value, bool) {
	switch name {
	case "call":
		return Func(func(this Value, args ...Value) Value {
			thisArg := Arg(args, 0)
			return CallValueOn(this, thisArg, args[minInt(1, len(args)):]...)
		}), true
	case "apply":
		return Func(func(this Value, args ...Value) Value {
			thisArg := Arg(args, 0)
			list := Arg(args, 1)
			if list.IsUndefined() || list.IsNull() {
				return CallValueOn(this, thisArg)
			}
			n := Length(list)
			callArgs := make([]Value, 0, n)
			for i := 0; i < n; i++ {
				callArgs = append(callArgs, Get(list, Number(float64(i))))
			}
			return CallValueOn(this, thisArg, callArgs...)
		}), true
	case "bind":
		return Func(func(this Value, args ...Value) Value {
			bound := this
			thisArg := Arg(args, 0)
			partial := append([]Value(nil), args[minInt(1, len(args)):]...)
			return Func(func(_ Value, callArgs ...Value) Value {
				all := append(append([]Value(nil), partial...), callArgs...)
				return CallValueOn(bound, thisArg, all...)
			})
		}), true
	}
	return Undefined, false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func stringMethod(units []uint16, name string) (Value, bool) {
	switch name {
	case "charAt":
		return Native(func(args ...Value) Value {
			i := intFromValue(Arg(args, 0))
			if i < 0 || i >= len(units) {
				return String("")
			}
			return StringFromUTF16([]uint16{units[i]})
		}), true
	case "charCodeAt", "codePointAt":
		return Native(func(args ...Value) Value {
			i := intFromValue(Arg(args, 0))
			if i < 0 || i >= len(units) {
				if name == "codePointAt" {
					return Undefined
				}
				return Number(math.NaN())
			}
			if name == "charCodeAt" {
				return Number(float64(units[i]))
			}
			if units[i] >= 0xd800 && units[i] <= 0xdbff && i+1 < len(units) && isSurrogatePair(units[i], units[i+1]) {
				return Number(float64(utf16.DecodeRune(rune(units[i]), rune(units[i+1]))))
			}
			return Number(float64(units[i]))
		}), true
	case "at":
		return Native(func(args ...Value) Value {
			i := signedIndex(Arg(args, 0), len(units))
			if i < 0 || i >= len(units) {
				return Undefined
			}
			return StringFromUTF16([]uint16{units[i]})
		}), true
	case "slice":
		return Native(func(args ...Value) Value {
			start := relativeIndex(Arg(args, 0), len(units))
			end := len(units)
			if !Arg(args, 1).IsUndefined() {
				end = relativeIndex(Arg(args, 1), len(units))
			}
			return StringFromUTF16(sliceUnits(units, start, end))
		}), true
	case "substring":
		return Native(func(args ...Value) Value {
			start := clampIndex(toIntegerOrInfinity(Arg(args, 0)), len(units))
			end := len(units)
			if !Arg(args, 1).IsUndefined() {
				end = clampIndex(toIntegerOrInfinity(Arg(args, 1)), len(units))
			}
			if start > end {
				start, end = end, start
			}
			return StringFromUTF16(sliceUnits(units, start, end))
		}), true
	case "substr":
		return Native(func(args ...Value) Value {
			startFloat := toIntegerOrInfinity(Arg(args, 0))
			if startFloat < 0 {
				startFloat += float64(len(units))
			}
			start := clampIndex(startFloat, len(units))
			count := toIntegerOrInfinity(Arg(args, 1))
			if Arg(args, 1).IsUndefined() || math.IsInf(count, 1) || count > float64(len(units)) {
				count = float64(len(units))
			}
			if count <= 0 {
				return String("")
			}
			return StringFromUTF16(sliceUnits(units, start, minInt(len(units), start+int(count))))
		}), true
	case "indexOf", "lastIndexOf":
		return Native(func(args ...Value) Value {
			needle := Arg(args, 0).ToStringValue().UTF16()
			if name == "indexOf" {
				return Number(float64(indexOfUnits(units, needle, fromIndex(Arg(args, 1), len(units)))))
			}
			return Number(float64(lastIndexOfUnits(units, needle, lastStringFromIndex(Arg(args, 1), len(units)))))
		}), true
	case "includes", "startsWith", "endsWith":
		return Native(func(args ...Value) Value {
			needle := Arg(args, 0).ToStringValue().UTF16()
			switch name {
			case "startsWith":
				pos := clampIndex(toIntegerOrInfinity(Arg(args, 1)), len(units))
				return Bool(len(needle) <= len(units)-pos && sameUnits(units[pos:pos+len(needle)], needle))
			case "endsWith":
				end := len(units)
				if !Arg(args, 1).IsUndefined() {
					end = clampIndex(toIntegerOrInfinity(Arg(args, 1)), len(units))
				}
				return Bool(len(needle) <= end && sameUnits(units[end-len(needle):end], needle))
			default:
				pos := fromIndex(Arg(args, 1), len(units))
				return Bool(indexOfUnits(units, needle, pos) >= 0)
			}
		}), true
	case "split":
		return Native(func(args ...Value) Value {
			sepArg := Arg(args, 0)
			limit := -1
			if !Arg(args, 1).IsUndefined() {
				limit = int(Arg(args, 1).ToUint32())
			}
			if limit == 0 {
				return NewArray()
			}
			var parts []Value
			if sepArg.IsUndefined() {
				parts = []Value{StringFromUTF16(units)}
			} else {
				sep := sepArg.ToStringValue().UTF16()
				if len(sep) == 0 {
					for _, u := range units {
						parts = append(parts, StringFromUTF16([]uint16{u}))
					}
				} else {
					start := 0
					for {
						i := indexOfUnits(units[start:], sep, 0)
						if i < 0 {
							break
						}
						at := start + i
						parts = append(parts, StringFromUTF16(sliceUnits(units, start, at)))
						start = at + len(sep)
					}
					parts = append(parts, StringFromUTF16(sliceUnits(units, start, len(units))))
				}
			}
			if limit >= 0 && len(parts) > limit {
				parts = parts[:limit]
			}
			return NewArray(parts...)
		}), true
	case "replace":
		return Native(func(args ...Value) Value {
			search := Arg(args, 0)
			replacement := Arg(args, 1)
			needle := search.ToStringValue().UTF16()
			i := indexOfUnits(units, needle, 0)
			if i < 0 {
				return StringFromUTF16(append([]uint16(nil), units...))
			}
			var repl []uint16
			if replacement.kind == KindFunction {
				repl = CallValueOn(replacement, Undefined, StringFromUTF16(needle), Number(float64(i)), StringFromUTF16(units)).ToStringValue().UTF16()
			} else {
				repl = expandReplacementUnits(
					replacement.ToStringValue().UTF16(),
					needle,
					units[:i],
					units[i+len(needle):],
				)
			}
			out := make([]uint16, 0, i+len(repl)+len(units)-i-len(needle))
			out = append(out, units[:i]...)
			out = append(out, repl...)
			out = append(out, units[i+len(needle):]...)
			return StringFromUTF16(out)
		}), true
	case "toLowerCase", "toLocaleLowerCase":
		return Native(func(_ ...Value) Value { return String(strings.ToLower(utf16ToGo(units))) }), true
	case "toUpperCase", "toLocaleUpperCase":
		return Native(func(_ ...Value) Value { return String(strings.ToUpper(utf16ToGo(units))) }), true
	case "localeCompare":
		return Native(func(args ...Value) Value {
			other := utf16ToGo(Arg(args, 0).ToStringValue().UTF16())
			// Code-point ordering; locale-sensitive collation is out of scope.
			return Number(float64(strings.Compare(utf16ToGo(units), other)))
		}), true
	case "trim", "trimStart", "trimEnd":
		return Native(func(_ ...Value) Value {
			text := utf16ToGo(units)
			switch name {
			case "trimStart":
				text = strings.TrimLeftFunc(text, isJSWhitespace)
			case "trimEnd":
				text = strings.TrimRightFunc(text, isJSWhitespace)
			default:
				text = trimJSWhitespace(text)
			}
			return String(text)
		}), true
	case "repeat":
		return Native(func(args ...Value) Value {
			count := toIntegerOrInfinity(Arg(args, 0))
			if count < 0 || math.IsInf(count, 1) {
				Throw(RangeError("Invalid count value"))
			}
			if count == 0 || len(units) == 0 {
				return String("")
			}
			if count >= float64(maxJSStringLength)/float64(len(units)) {
				Throw(RangeError("Invalid string length"))
			}
			out := make([]uint16, 0, len(units)*int(count))
			for i := 0; i < int(count); i++ {
				out = append(out, units...)
			}
			return StringFromUTF16(out)
		}), true
	case "concat":
		return Native(func(args ...Value) Value {
			out := append([]uint16(nil), units...)
			for _, a := range args {
				out = append(out, a.ToStringValue().UTF16()...)
			}
			return StringFromUTF16(out)
		}), true
	case "padStart", "padEnd":
		return Native(func(args ...Value) Value {
			target := toLength(Arg(args, 0))
			if target >= float64(maxJSStringLength) {
				Throw(RangeError("Invalid string length"))
			}
			if target <= float64(len(units)) {
				return StringFromUTF16(append([]uint16(nil), units...))
			}
			pad := Arg(args, 1)
			if pad.IsUndefined() {
				pad = String(" ")
			} else {
				pad = pad.ToStringValue()
			}
			padUnits := pad.UTF16()
			if len(padUnits) == 0 {
				return StringFromUTF16(append([]uint16(nil), units...))
			}
			fill := int(target) - len(units)
			filler := make([]uint16, fill)
			for i := range filler {
				filler[i] = padUnits[i%len(padUnits)]
			}
			out := make([]uint16, 0, len(units)+fill)
			if name == "padStart" {
				out = append(out, filler...)
				out = append(out, units...)
			} else {
				out = append(out, units...)
				out = append(out, filler...)
			}
			return StringFromUTF16(out)
		}), true
	case "valueOf", "toString":
		return Native(func(_ ...Value) Value { return StringFromUTF16(units) }), true
	case "match":
		return Native(func(args ...Value) Value {
			return stringMatch(units, Arg(args, 0))
		}), true
	}
	return Undefined, false
}

func arrayMethod(a *Array, name string) (Value, bool) {
	self := ArrayValue(a)
	switch name {
	case "push":
		return Native(func(args ...Value) Value { return Number(float64(a.Push(args...))) }), true
	case "pop":
		return Native(func(_ ...Value) Value { return a.Pop() }), true
	case "shift":
		return Native(func(_ ...Value) Value { return arrayShift(a) }), true
	case "unshift":
		return Native(func(args ...Value) Value { return Number(float64(arrayUnshift(a, args...))) }), true
	case "join", "toString":
		return Native(func(args ...Value) Value {
			sep := ","
			if !Arg(args, 0).IsUndefined() && !Arg(args, 0).IsNull() {
				sep = Arg(args, 0).GoString()
			}
			return String(arrayJoin(a, sep))
		}), true
	case "slice":
		return Native(func(args ...Value) Value { return arraySlice(a, Arg(args, 0), Arg(args, 1)) }), true
	case "concat":
		return Native(func(args ...Value) Value { return arrayConcat(a, args) }), true
	case "indexOf", "lastIndexOf", "includes":
		return Native(func(args ...Value) Value {
			needle := Arg(args, 0)
			if name == "indexOf" {
				return Number(float64(arrayIndexOf(a, needle, fromIndex(Arg(args, 1), a.length))))
			}
			if name == "includes" {
				return Bool(arrayIncludes(a, needle, fromIndex(Arg(args, 1), a.length)))
			}
			return Number(float64(arrayLastIndexOf(a, needle, lastFromIndex(Arg(args, 1), a.length))))
		}), true
	case "reverse":
		return Native(func(_ ...Value) Value {
			for i, j := 0, a.length-1; i < j; i, j = i+1, j-1 {
				vi, vj := a.Get(i), a.Get(j)
				a.Set(j, vi)
				a.Set(i, vj)
			}
			return self
		}), true
	case "forEach", "map", "filter", "some", "every", "find", "findIndex", "findLast", "findLastIndex":
		return Native(func(args ...Value) Value {
			callback := Arg(args, 0)
			if callback.kind != KindFunction {
				Throw(TypeError(name + " callback is not a function"))
			}
			thisArg := Arg(args, 1)
			n := a.length // JS methods snapshot the length before invoking callbacks.
			switch name {
			case "forEach":
				for i := 0; i < n; i++ {
					if a.Has(i) {
						CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self)
					}
				}
				return Undefined
			case "map":
				out := newArray()
				out.length = n
				for i := 0; i < n; i++ {
					if a.Has(i) {
						out.Set(i, CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self))
					}
				}
				return ArrayValue(out)
			case "filter":
				out := newArray()
				for i := 0; i < n; i++ {
					if a.Has(i) {
						v := a.Get(i)
						if Truthy(CallValueOn(callback, thisArg, v, Number(float64(i)), self)) {
							out.Push(v)
						}
					}
				}
				return ArrayValue(out)
			case "some":
				for i := 0; i < n; i++ {
					if a.Has(i) && Truthy(CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self)) {
						return Bool(true)
					}
				}
				return Bool(false)
			case "every":
				for i := 0; i < n; i++ {
					if a.Has(i) && !Truthy(CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self)) {
						return Bool(false)
					}
				}
				return Bool(true)
			// Unlike the other iterating methods, find/findIndex and their
			// Last variants also visit holes (with undefined as the value).
			case "find":
				for i := 0; i < n; i++ {
					v := a.Get(i)
					if Truthy(CallValueOn(callback, thisArg, v, Number(float64(i)), self)) {
						return v
					}
				}
				return Undefined
			case "findIndex":
				for i := 0; i < n; i++ {
					if Truthy(CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self)) {
						return Number(float64(i))
					}
				}
				return Number(-1)
			case "findLast":
				for i := n - 1; i >= 0; i-- {
					v := a.Get(i)
					if Truthy(CallValueOn(callback, thisArg, v, Number(float64(i)), self)) {
						return v
					}
				}
				return Undefined
			default:
				for i := n - 1; i >= 0; i-- {
					if Truthy(CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self)) {
						return Number(float64(i))
					}
				}
				return Number(-1)
			}
		}), true
	case "reduce", "reduceRight":
		return Native(func(args ...Value) Value { return arrayReduce(a, name == "reduceRight", args, self) }), true
	case "sort":
		return Native(func(args ...Value) Value {
			compare := Arg(args, 0)
			if !compare.IsUndefined() && compare.kind != KindFunction {
				Throw(TypeError("sort comparator is not a function"))
			}
			n := a.length
			// Missing and undefined elements are not passed to the comparator and
			// are moved to the end in their original relative order.
			items := make([]Value, 0, n)
			for i := 0; i < n; i++ {
				if a.Has(i) {
					if v := a.Get(i); !v.IsUndefined() {
						items = append(items, v)
					}
				}
			}
			sort.SliceStable(items, func(i, j int) bool {
				x, y := items[i], items[j]
				if compare.kind == KindFunction {
					c := CallValueOn(compare, Undefined, x, y).ToNumber()
					return !math.IsNaN(c) && c < 0
				}
				return compareUnits(x.ToStringValue().UTF16(), y.ToStringValue().UTF16()) < 0
			})
			i := 0
			for ; i < len(items); i++ {
				a.Set(i, items[i])
			}
			for ; i < n; i++ {
				a.Set(i, Undefined)
			}
			return self
		}), true
	case "at":
		return Native(func(args ...Value) Value {
			i := signedIndex(Arg(args, 0), a.length)
			if i < 0 || i >= a.length {
				return Undefined
			}
			return a.Get(i)
		}), true
	case "fill":
		return Native(func(args ...Value) Value {
			n := a.length
			start := relativeIndex(Arg(args, 1), n)
			end := n
			if !Arg(args, 2).IsUndefined() {
				end = relativeIndex(Arg(args, 2), n)
			}
			value := Arg(args, 0)
			for i := start; i < end && i < n; i++ {
				a.Set(i, value)
			}
			return self
		}), true
	case "copyWithin":
		return Native(func(args ...Value) Value {
			n := a.length
			target := relativeIndex(Arg(args, 0), n)
			start := relativeIndex(Arg(args, 1), n)
			end := n
			if !Arg(args, 2).IsUndefined() {
				end = relativeIndex(Arg(args, 2), n)
			}
			if end < start {
				end = start
			}
			count := minInt(end-start, n-start)
			count = minInt(count, n-target)
			type cell struct {
				value   Value
				present bool
			}
			source := make([]cell, count)
			for i := 0; i < count; i++ {
				source[i] = cell{a.Get(start + i), a.Has(start + i)}
			}
			for i, c := range source {
				if c.present {
					a.Set(target+i, c.value)
				} else {
					a.Set(target+i, Undefined)
				}
			}
			return self
		}), true
	case "splice":
		return Native(func(args ...Value) Value { return arraySplice(a, args) }), true
	case "flat":
		return Native(func(args ...Value) Value {
			depth := toIntegerOrInfinity(Arg(args, 0))
			if Arg(args, 0).IsUndefined() {
				depth = 1
			}
			if depth < 0 {
				depth = 0
			}
			return arrayFlat(a, depth)
		}), true
	case "flatMap":
		return Native(func(args ...Value) Value {
			callback := Arg(args, 0)
			if callback.kind != KindFunction {
				Throw(TypeError("flatMap callback is not a function"))
			}
			thisArg := Arg(args, 1)
			n := a.length
			mapped := newArray()
			mapped.length = n
			for i := 0; i < n; i++ {
				if a.Has(i) {
					mapped.Set(i, CallValueOn(callback, thisArg, a.Get(i), Number(float64(i)), self))
				}
			}
			return arrayFlat(mapped, 1)
		}), true
	case "valueOf":
		return Native(func(_ ...Value) Value { return self }), true
	}
	return Undefined, false
}

func arrayShift(a *Array) Value {
	if a == nil || a.length == 0 {
		return Undefined
	}
	first := a.Get(0)
	for i := 1; i < a.length; i++ {
		a.Set(i-1, a.Get(i))
	}
	a.SetLength(a.length - 1)
	return first
}

func arrayUnshift(a *Array, values ...Value) int {
	if a == nil {
		return 0
	}
	n := len(values)
	if n > 0 {
		oldLength := a.length
		for i := oldLength - 1; i >= 0; i-- {
			a.Set(i+n, a.Get(i))
		}
		a.SetLength(oldLength + n)
		for i, v := range values {
			a.Set(i, v)
		}
	}
	return a.length
}

// maxJSStringLength is V8's maximum string length; exceeding it raises the
// same RangeError class as Node for repeat/pad arguments.
const maxJSStringLength = 1<<29 - 24

func signedIndex(v Value, length int) int {
	n := toIntegerOrInfinity(v)
	if n < 0 {
		n += float64(length)
	}
	if math.IsNaN(n) || n < 0 || n >= float64(length) {
		return -1
	}
	return int(n)
}

func toLength(v Value) float64 {
	n := toIntegerOrInfinity(v)
	if n <= 0 {
		return 0
	}
	if n > float64(maxJSStringLength) {
		return float64(maxJSStringLength)
	}
	return n
}

func lastStringFromIndex(v Value, length int) int {
	if v.IsUndefined() {
		return length
	}
	n := toIntegerOrInfinity(v)
	if n < 0 {
		n += float64(length)
	}
	if n > float64(length) {
		return length
	}
	if n < 0 {
		return -1
	}
	return int(n)
}

func arraySplice(a *Array, args []Value) Value {
	n := a.length
	start := relativeIndex(Arg(args, 0), n)
	deleteCount := n - start
	if len(args) > 1 {
		count := toIntegerOrInfinity(Arg(args, 1))
		if count < 0 {
			count = 0
		}
		if count > float64(n-start) {
			count = float64(n - start)
		}
		deleteCount = int(count)
	}
	itemCount := len(args) - 2
	if itemCount < 0 {
		itemCount = 0
	}

	removed := newArray()
	removed.length = deleteCount
	for i := 0; i < deleteCount; i++ {
		if a.Has(start + i) {
			removed.Set(i, a.Get(start+i))
		}
	}

	// Shift the tail left or right, copying hole state along with values.
	// Right shifts walk backwards so they never overwrite a source slot.
	if itemCount < deleteCount {
		for i := start + deleteCount; i < n; i++ {
			j := i - deleteCount + itemCount
			if a.Has(i) {
				a.Set(j, a.Get(i))
			} else {
				a.Set(j, Undefined)
			}
		}
	} else if itemCount > deleteCount {
		for i := n - 1; i >= start+deleteCount; i-- {
			j := i - deleteCount + itemCount
			if a.Has(i) {
				a.Set(j, a.Get(i))
			} else {
				a.Set(j, Undefined)
			}
		}
	}
	for i := 0; i < itemCount; i++ {
		a.Set(start+i, Arg(args, 2+i))
	}
	a.SetLength(n - deleteCount + itemCount)
	return ArrayValue(removed)
}

func arrayFlat(a *Array, depth float64) Value {
	out := newArray()
	flatInto(out, a, depth)
	return ArrayValue(out)
}

func flatInto(out, src *Array, depth float64) {
	for i := 0; i < src.length; i++ {
		if !src.Has(i) {
			continue
		}
		v := src.Get(i)
		if depth > 0 && v.kind == KindArray {
			flatInto(out, v.array, depth-1)
			continue
		}
		out.Set(out.length, v)
	}
}

func arrayJoin(a *Array, sep string) string {
	parts := make([]string, a.length)
	for i := 0; i < a.length; i++ {
		v := a.Get(i)
		if v.IsUndefined() || v.IsNull() {
			parts[i] = ""
			continue
		}
		parts[i] = v.GoString()
	}
	return strings.Join(parts, sep)
}

func arraySlice(a *Array, startArg, endArg Value) Value {
	out := newArray()
	start := relativeIndex(startArg, a.length)
	end := a.length
	if !endArg.IsUndefined() {
		end = relativeIndex(endArg, a.length)
	}
	if end < start {
		end = start
	}
	out.length = end - start
	for i := start; i < end; i++ {
		if a.Has(i) {
			out.Set(i-start, a.Get(i))
		}
	}
	return ArrayValue(out)
}

func arrayConcat(a *Array, args []Value) Value {
	out := newArray()
	for i := 0; i < a.length; i++ {
		if a.Has(i) {
			out.Set(i, a.Get(i))
		}
	}
	out.length = a.length
	for _, arg := range args {
		if arg.kind == KindArray {
			b := arg.array
			base := out.length
			out.length += b.length
			for i := 0; i < b.length; i++ {
				if b.Has(i) {
					out.Set(base+i, b.Get(i))
				}
			}
		} else {
			out.Set(out.length, arg)
		}
	}
	return ArrayValue(out)
}

// expandReplacementUnits applies the string-replacement patterns that do not
// depend on regular-expression captures. It works on UTF-16 units so unpaired
// surrogates survive the expansion unchanged.
func expandReplacementUnits(repl, match, before, after []uint16) []uint16 {
	out := make([]uint16, 0, len(repl))
	for i := 0; i < len(repl); i++ {
		if repl[i] != '$' || i+1 >= len(repl) {
			out = append(out, repl[i])
			continue
		}
		switch repl[i+1] {
		case '$':
			out = append(out, '$')
		case '&':
			out = append(out, match...)
		case '`':
			out = append(out, before...)
		case '\'':
			out = append(out, after...)
		default:
			out = append(out, '$')
			continue
		}
		i++
	}
	return out
}

func sameValueZero(a, b Value) bool {
	if a.kind == KindNumber && b.kind == KindNumber && math.IsNaN(a.num) && math.IsNaN(b.num) {
		return true
	}
	return StrictEqual(a, b)
}

func arrayIncludes(a *Array, needle Value, from int) bool {
	for i := from; i < a.length; i++ {
		// includes uses SameValueZero on Get, so holes count as undefined.
		if sameValueZero(a.Get(i), needle) {
			return true
		}
	}
	return false
}

func arrayIndexOf(a *Array, needle Value, from int) int {
	for i := from; i < a.length; i++ {
		if a.Has(i) && StrictEqual(a.Get(i), needle) {
			return i
		}
	}
	return -1
}

func arrayLastIndexOf(a *Array, needle Value, from int) int {
	for i := from; i >= 0; i-- {
		if a.Has(i) && StrictEqual(a.Get(i), needle) {
			return i
		}
	}
	return -1
}

func arrayReduce(a *Array, right bool, args []Value, self Value) Value {
	callback := Arg(args, 0)
	if callback.kind != KindFunction {
		Throw(TypeError("reduce callback is not a function"))
	}
	hasInitial := len(args) > 1
	acc := Arg(args, 1)
	n := a.length // JS methods snapshot the length before invoking callbacks.
	start := 0
	end := n
	step := 1
	if right {
		start, end, step = n-1, -1, -1
	}
	first := -1
	if !hasInitial {
		for i := start; i != end; i += step {
			if a.Has(i) {
				acc, first = a.Get(i), i
				break
			}
		}
		if first < 0 {
			Throw(TypeError("Reduce of empty array with no initial value"))
		}
	}
	for i := start; i != end; i += step {
		if i == first {
			continue
		}
		if a.Has(i) {
			acc = CallValueOn(callback, Undefined, acc, a.Get(i), Number(float64(i)), self)
		}
	}
	return acc
}

func toIntegerOrInfinity(v Value) float64 {
	n := v.ToNumber()
	if math.IsNaN(n) {
		return 0
	}
	if math.IsInf(n, 0) {
		return n
	}
	return math.Trunc(n)
}

func clampIndex(n float64, length int) int {
	if math.IsNaN(n) || n < 0 {
		return 0
	}
	if math.IsInf(n, 1) || n > float64(length) {
		return length
	}
	return int(n)
}

func relativeIndex(v Value, length int) int {
	n := toIntegerOrInfinity(v)
	if n < 0 {
		n += float64(length)
	}
	return clampIndex(n, length)
}

func fromIndex(v Value, length int) int {
	return clampIndex(toIntegerOrInfinity(v), length)
}

func lastFromIndex(v Value, length int) int {
	if v.IsUndefined() {
		return length - 1
	}
	n := toIntegerOrInfinity(v)
	if n < 0 {
		n += float64(length)
	}
	if n < 0 {
		return -1
	}
	if n >= float64(length) {
		return length - 1
	}
	return int(n)
}

func intFromValue(v Value) int {
	n := toIntegerOrInfinity(v)
	if math.IsInf(n, 1) || n > float64(1<<30) {
		return 1 << 30
	}
	if math.IsInf(n, -1) || n < -float64(1<<30) {
		return -(1 << 30)
	}
	return int(n)
}

func sliceUnits(units []uint16, start, end int) []uint16 {
	if start < 0 {
		start = 0
	}
	if end > len(units) {
		end = len(units)
	}
	if end < start {
		end = start
	}
	return append([]uint16(nil), units[start:end]...)
}

func indexOfUnits(haystack, needle []uint16, from int) int {
	if from < 0 {
		from = 0
	}
	if from > len(haystack) {
		return -1
	}
	if len(needle) == 0 {
		return from
	}
	for i := from; i+len(needle) <= len(haystack); i++ {
		if sameUnits(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func lastIndexOfUnits(haystack, needle []uint16, from int) int {
	// The empty needle also matches at index length, unlike array lastIndexOf.
	if len(needle) == 0 {
		if from < 0 {
			return 0
		}
		if from > len(haystack) {
			return len(haystack)
		}
		return from
	}
	if from >= len(haystack) {
		from = len(haystack) - 1
	}
	if from < 0 {
		return -1
	}
	for i := from; i >= 0; i-- {
		if i+len(needle) <= len(haystack) && sameUnits(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}
