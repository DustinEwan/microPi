package tsgo

import (
	"math"
	"sync"
)

// Key returns an interned string Value for a literal property name. Emitted
// member accesses use it so repeated property lookups do not allocate UTF-16
// slices for the same key.
func Key(s string) Value {
	if v, ok := keyCache.Load(s); ok {
		return v.(Value)
	}
	v := String(s)
	keyCache.Store(s, v)
	return v
}

var keyCache sync.Map
var literalCache sync.Map
var asciiChars [128]Value
var asciiCharsReady bool
var asciiCharsMu sync.Once

// CharString returns a shared one-code-unit string for ASCII characters.
func CharString(unit uint16) Value {
	if unit < 128 {
		asciiCharsMu.Do(func() {
			for i := range asciiChars {
				asciiChars[i] = String(string(rune(i)))
			}
			asciiCharsReady = true
		})
		_ = asciiCharsReady
		return asciiChars[unit]
	}
	return StringFromUTF16([]uint16{unit})
}

// DigitString returns a cached string for a single decimal digit.
func DigitString(digit int) Value {
	if digit >= 0 && digit < 10 {
		return CharString(uint16('0' + digit))
	}
	return NumberString(float64(digit))
}

// Literal returns a cached string Value for a string literal. Strings are
// immutable, so emitted code can safely share the UTF-16 storage.
func Literal(s string) Value {
	if v, ok := literalCache.Load(s); ok {
		return v.(Value)
	}
	v := String(s)
	literalCache.Store(s, v)
	return v
}

func numericIndex(f float64) (int, bool) {
	if f < 0 || f != math.Trunc(f) || f > float64(maxDenseArrayIndex) {
		return 0, false
	}
	return int(f), true
}

// ArrayGet reads an array index from a numeric expression. Non-canonical or
// non-array targets fall back to ordinary property access.
func ArrayGet(target Value, index float64) Value {
	if target.kind == KindArray {
		if i, ok := numericIndex(index); ok {
			return target.array.Get(i)
		}
	}
	return Get(target, Number(index))
}

// ArraySet writes an array index from a numeric expression and returns the
// assigned value, matching the JS assignment expression result.
func ArraySet(target Value, index float64, value Value) Value {
	if target.kind == KindArray {
		if i, ok := numericIndex(index); ok {
			target.array.Set(i, value)
			return value
		}
	}
	return Set(target, Number(index), value)
}

// ArraySetNum writes a numeric element into an array value.
// Push appends a value to an array Value and returns that value.
func Push(target Value, value Value) Value {
	if target.kind == KindArray && target.array != nil {
		target.array.Push(value)
		return value
	}
	Set(target, ArrayLength(target), value)
	return value
}

// PushNum appends a numeric value to an array Value and returns that value.
func PushNum(target Value, value float64) float64 {
	if target.kind == KindArray && target.array != nil {
		return target.array.PushNum(value)
	}
	Set(target, ArrayLength(target), Number(value))
	return value
}

// ArrayGetNum reads a numeric array element without allocating a Value.
func ArrayGetNum(target Value, index float64) float64 {
	if target.kind == KindArray && target.array != nil {
		if i, ok := numericIndex(index); ok {
			v := target.array.Get(i)
			if v.kind == KindNumber {
				return v.num
			}
			return Num(v)
		}
	}
	return Num(Get(target, Number(index)))
}

func ArraySetNum(obj Value, index, value float64) float64 {
	if obj.kind == KindArray && obj.array != nil {
		if i, ok := numericIndex(index); ok {
			obj.array.Set(i, Number(value))
		}
		return value
	}
	Set(obj, Number(index), Number(value))
	return value
}

func ArrayLength(target Value) Value {
	if target.kind == KindArray {
		return Number(float64(target.array.length))
	}
	return Get(target, Key("length"))
}

// NumField reads a numeric property stored in a class instance slot. Other
// objects fall back to ordinary property lookup.
func NumField(obj Value, slot int, key string) float64 {
	if obj.kind == KindObject && obj.object != nil && slot < len(obj.object.numbers) &&
		(slot >= len(obj.object.slotKeys) || obj.object.slotKeys[slot] != "") {
		return obj.object.numbers[slot]
	}
	return Num(Get(obj, Key(key)))
}

// NumSlot reads a numeric slot used by statically specialized code.
func NumSlot(obj Value, slot int) float64 {
	if obj.kind == KindObject && obj.object != nil && slot < len(obj.object.numbers) &&
		(slot >= len(obj.object.slotKeys) || obj.object.slotKeys[slot] != "") {
		return obj.object.numbers[slot]
	}
	return 0
}

// SetNumSlot writes a numeric slot used by statically specialized code. The
// slot key is already registered by the constructor's generic field write.
func SetNumSlot(obj Value, slot int, key string, value float64) float64 {
	if obj.kind == KindObject && obj.object != nil {
		o := obj.object
		if slot >= len(o.numbers) {
			o.numbers = append(o.numbers, make([]float64, slot+1-len(o.numbers))...)
		}
		if slot >= len(o.slotKeys) {
			o.slotKeys = append(o.slotKeys, make([]string, slot+1-len(o.slotKeys))...)
		}
		if slot >= len(o.dirty) {
			o.dirty = append(o.dirty, make([]bool, slot+1-len(o.dirty))...)
		}
		o.numbers[slot] = value
		o.slotKeys[slot] = key
		o.dirty[slot] = true
	}
	return value
}

// SetNumField writes a fast numeric slot. The enumerable property is synced
// lazily when the object is read generically or enumerated.
func SetNumField(obj Value, slot int, key string, value float64) float64 {
	if obj.kind == KindObject && obj.object != nil {
		o := obj.object
		if slot >= len(o.numbers) {
			o.numbers = append(o.numbers, make([]float64, slot+1-len(o.numbers))...)
		}
		if slot >= len(o.slotKeys) {
			o.slotKeys = append(o.slotKeys, make([]string, slot+1-len(o.slotKeys))...)
		}
		if slot >= len(o.dirty) {
			o.dirty = append(o.dirty, make([]bool, slot+1-len(o.dirty))...)
		}
		o.numbers[slot] = value
		o.slotKeys[slot] = key
		o.dirty[slot] = true
	}
	return value
}

// StringLengthNum returns a string's length as a JS number.
func StringLengthNum(v Value) float64 {
	if v.kind == KindString {
		return float64(len(v.units))
	}
	return Num(Get(v, Key("length")))
}

// StringCharCodeAt returns the UTF-16 code unit at index for string values.
func StringCharCodeAt(v Value, index float64) float64 {
	if v.kind == KindString {
		i := int(index)
		if math.IsNaN(index) || i < 0 || i >= len(v.units) {
			return math.NaN()
		}
		return float64(v.units[i])
	}
	return Num(CallMethod(v, "charCodeAt", Number(index)))
}

// StringReplace handles the common literal-string replacement case directly.
func StringReplace(target, search, replacement Value) Value {
	if target.kind == KindString && search.kind == KindString && replacement.kind == KindString &&
		!containsDollar(replacement.units) {
		needle := search.units
		i := indexOfUnits(target.units, needle, 0)
		if i < 0 {
			return StringFromUTF16(append([]uint16(nil), target.units...))
		}
		out := make([]uint16, 0, len(target.units)-len(needle)+len(replacement.units))
		out = append(out, target.units[:i]...)
		out = append(out, replacement.units...)
		out = append(out, target.units[i+len(needle):]...)
		return StringFromUTF16(out)
	}
	return CallMethod(target, "replace", search, replacement)
}

// StringCharCodeAtNum avoids boxing the character index.
func StringCharCodeAtNum(target Value, index float64) float64 {
	if target.kind == KindString {
		i := int(index)
		if i >= 0 && i < len(target.units) {
			return float64(target.units[i])
		}
		return math.NaN()
	}
	return StringCharCodeAt(target, index)
}

// ArrayCharCodeAtNum reads a code unit directly from a split-char array.
func ArrayCharCodeAtNum(target Value, index float64, offset float64) float64 {
	if target.kind == KindArray && target.array != nil && target.array.chars != nil && offset == 0 {
		i := int(index)
		if i >= 0 && i < len(target.array.chars) {
			return float64(target.array.chars[i])
		}
		return math.NaN()
	}
	return StringCharCodeAt(Get(target, Number(index)), offset)
}

// StringPadStartNum pads a string to a numeric length, avoiding a Value for
// the requested length.
func StringPadStartNum(target Value, length float64, fill Value) Value {
	return StringPadStart(target, Number(length), fill)
}

// StringPadStart handles literal string padding without building method closures.
func StringPadStart(target, length, fill Value) Value {
	if target.kind == KindString && length.kind == KindNumber && fill.kind == KindString {
		n := int(length.num)
		if n <= len(target.units) {
			return StringFromUTF16(append([]uint16(nil), target.units...))
		}
		pad := fill.units
		if len(pad) == 0 {
			return StringFromUTF16(append([]uint16(nil), target.units...))
		}
		gap := n - len(target.units)
		out := make([]uint16, 0, n)
		for i := 0; i < gap; i++ {
			out = append(out, pad[i%len(pad)])
		}
		out = append(out, target.units...)
		return StringFromUTF16(out)
	}
	return CallMethod(target, "padStart", length, fill)
}

// StringSplitChars splits a string into single UTF-16 code-unit strings.
func StringSplitChars(target, separator Value) Value {
	if a := stringSplitChars(target, separator); a != nil {
		return ArrayValue(a)
	}
	return CallMethod(target, "split", separator)
}

// StringSplitCharsRaw is the array-typed variant used for statically typed
// emitted code.
func StringSplitCharsRaw(target, separator Value) *Array {
	if a := stringSplitChars(target, separator); a != nil {
		return a
	}
	result := CallMethod(target, "split", separator)
	if result.kind == KindArray {
		return result.array
	}
	return newArray()
}

func stringSplitChars(target, separator Value) *Array {
	if target.kind == KindString && separator.kind == KindString && len(separator.units) == 0 {
		a := newArray()
		a.length = len(target.units)
		a.chars = append([]uint16(nil), target.units...)
		return a
	}
	return nil
}

func containsDollar(units []uint16) bool {
	for _, u := range units {
		if u == '$' {
			return true
		}
	}
	return false
}

// JoinString joins array elements with a string separator.
func (a *Array) JoinString(separator Value) Value {
	if a == nil {
		return Undefined
	}
	if separator.kind == KindString {
		if a.chars != nil && len(separator.units) == 0 {
			return StringFromUTF16(a.chars)
		}
		sep := separator.units
		units := make([]uint16, 0, a.length*len(sep)+a.length)
		for i := 0; i < a.length; i++ {
			if i > 0 {
				units = append(units, sep...)
			}
			v := a.Get(i)
			if v.kind == KindString {
				units = append(units, v.units...)
			} else {
				units = append(units, v.ToStringValue().units...)
			}
		}
		return StringFromUTF16(units)
	}
	return String(arrayJoin(a, separator.GoString()))
}

// ArrayJoinString joins an array with a string separator.
func ArrayJoinString(target, separator Value) Value {
	if target.kind == KindArray {
		return target.array.JoinString(separator)
	}
	return CallMethod(target, "join", separator)
}
