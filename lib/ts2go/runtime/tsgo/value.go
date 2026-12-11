// Package tsgo implements the small subset of JavaScript semantics needed by
// generated ts2go programs. Values are tagged and every language operation is
// an explicit function or method, so generated Go code never needs a JS
// engine.
package tsgo

import "math"

// Kind identifies the JavaScript type of a Value.
type Kind uint8

// Supported JavaScript value kinds.
const (
	KindUndefined Kind = iota
	KindNull
	KindBoolean
	KindNumber
	KindString
	KindObject
	KindArray
	KindFunction
	KindFastChain
)

// Value is a tagged JavaScript value. Its representation is intentionally
// opaque: callers use the constructors, methods, and operators in this package.
type Value struct {
	kind     Kind
	num      float64
	units    []uint16
	object   *Object
	array    *Array
	function *functionValue
	fast     *fastChain
	batch    *chainBatch
}

// Undefined and Null are the corresponding JavaScript singleton values.
var (
	Undefined = Value{kind: KindUndefined}
	Null      = Value{kind: KindNull}
)

// Number constructs a number value.
func Number(n float64) Value {
	return Value{kind: KindNumber, num: n}
}

// Bool constructs a boolean value.
func Bool(b bool) Value {
	v := Value{kind: KindBoolean}
	if b {
		v.num = 1
	}
	return v
}

// String constructs a string value from a Go UTF-8 string.
func String(s string) Value {
	return StringFromUTF16(utf16FromGo(s))
}

// StringFromUTF16 constructs a string value from UTF-16 code units. Lone
// surrogates are preserved. The input slice is copied.
func StringFromUTF16(units []uint16) Value {
	return Value{kind: KindString, units: append([]uint16(nil), units...)}
}

// ObjectValue wraps an object. A nil pointer becomes null.
func ObjectValue(o *Object) Value {
	if o == nil {
		return Null
	}
	return Value{kind: KindObject, object: o}
}

// ArrayValue wraps an array. A nil pointer becomes null.
func ArrayValue(a *Array) Value {
	if a == nil {
		return Null
	}
	return Value{kind: KindArray, array: a}
}

// Func wraps a function closure that receives an explicit this value.
func Func(fn func(this Value, args ...Value) Value) Value {
	if fn == nil {
		return Undefined
	}
	return Value{kind: KindFunction, function: &functionValue{call: fn}}
}

// Native wraps a Go function that does not use this.
func Native(fn func(args ...Value) Value) Value {
	if fn == nil {
		return Undefined
	}
	return Func(func(_ Value, args ...Value) Value { return fn(args...) })
}

// Kind returns the value's JavaScript type tag.
func (v Value) Kind() Kind { return v.kind }

// IsUndefined reports whether v is undefined.
func (v Value) IsUndefined() bool { return v.kind == KindUndefined }

// IsNull reports whether v is null.
func (v Value) IsNull() bool { return v.kind == KindNull }

// Object returns the wrapped object, or nil for other kinds.
func (v Value) Object() *Object {
	if v.kind == KindObject {
		return v.object
	}
	return nil
}

// Array returns the wrapped array, or nil for other kinds.
func (v Value) Array() *Array {
	if v.kind == KindArray {
		return v.array
	}
	return nil
}

// ToNumber implements the ECMAScript ToNumber abstraction.
func (v Value) ToNumber() float64 {
	switch v.kind {
	case KindUndefined:
		return math.NaN()
	case KindNull:
		return 0
	case KindBoolean, KindNumber:
		return v.num
	case KindString:
		return stringToNumber(v.units)
	default:
		return toPrimitive(v, hintDefault).ToNumber()
	}
}

// ToInt32 implements ECMAScript ToInt32.
func (v Value) ToInt32() int32 {
	return int32(v.ToUint32())
}

// ToUint32 implements ECMAScript ToUint32.
func (v Value) ToUint32() uint32 {
	return floatToUint32(v.ToNumber())
}

func floatToUint32(f float64) uint32 {
	if math.IsNaN(f) || math.IsInf(f, 0) || f == 0 {
		return 0
	}
	n := math.Mod(math.Trunc(f), 4294967296)
	if n < 0 {
		n += 4294967296
	}
	return uint32(n)
}

// ToBoolean implements the ECMAScript ToBoolean abstraction.
func (v Value) ToBoolean() bool {
	switch v.kind {
	case KindUndefined, KindNull:
		return false
	case KindBoolean:
		return v.num != 0
	case KindNumber:
		return v.num != 0 && !math.IsNaN(v.num)
	case KindString:
		return len(v.units) != 0
	default:
		return true
	}
}

// ToStringValue implements ToString and returns a JavaScript string value.
func (v Value) ToStringValue() Value {
	switch v.kind {
	case KindUndefined:
		return String("undefined")
	case KindNull:
		return String("null")
	case KindBoolean:
		if v.num != 0 {
			return String("true")
		}
		return String("false")
	case KindNumber:
		return String(formatNumberJS(v.num))
	case KindFastChain:
		return Literal("[object Promise]")
	case KindString:
		return v
	default:
		p := toPrimitive(v, hintString)
		if isObjectLike(p) {
			Throw(TypeError("cannot convert object to primitive value"))
		}
		return p.ToStringValue()
	}
}

// GoString renders the value as a Go string. Strings are decoded from UTF-16;
// lone surrogates become U+FFFD. Other values use JavaScript ToString.
func (v Value) GoString() string {
	if v.kind == KindString {
		return utf16ToGo(v.units)
	}
	return v.ToStringValue().GoString()
}

// UTF16 returns the value's UTF-16 code units. For non-strings it first
// applies JavaScript ToString.
func (v Value) UTF16() []uint16 {
	if v.kind == KindString {
		return append([]uint16(nil), v.units...)
	}
	return v.ToStringValue().UTF16()
}

// Truthy reports the value's truthiness.
func Truthy(v Value) bool { return v.ToBoolean() }

// StrictEqual implements JavaScript === (without symbols or BigInts).
func StrictEqual(a, b Value) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case KindUndefined, KindNull:
		return true
	case KindNumber:
		return a.num == b.num
	case KindString:
		return sameUnits(a.units, b.units)
	case KindObject:
		return a.object == b.object
	case KindArray:
		return a.array == b.array
	case KindFunction:
		return a.function == b.function
	case KindBoolean:
		return a.num == b.num
	case KindFastChain:
		if a.batch != nil || b.batch != nil {
			return a.batch == b.batch && a.num == b.num
		}
		return a.fast == b.fast
	}
	return false
}

// LooseEqual implements the ECMAScript abstract equality algorithm for the
// supported kinds. Object operands are converted with ToPrimitive.
func LooseEqual(a, b Value) bool {
	if a.kind == b.kind {
		return StrictEqual(a, b)
	}
	if (a.kind == KindUndefined && b.kind == KindNull) ||
		(a.kind == KindNull && b.kind == KindUndefined) {
		return true
	}
	if a.kind == KindNumber && b.kind == KindString {
		return a.num == b.ToNumber()
	}
	if a.kind == KindString && b.kind == KindNumber {
		return a.ToNumber() == b.num
	}
	if a.kind == KindBoolean {
		return LooseEqual(Number(a.num), b)
	}
	if b.kind == KindBoolean {
		return LooseEqual(a, Number(b.num))
	}
	if isObjectLike(a) && isPrimitive(b) {
		return LooseEqual(toPrimitive(a, hintDefault), b)
	}
	if isPrimitive(a) && isObjectLike(b) {
		return LooseEqual(a, toPrimitive(b, hintDefault))
	}
	return false
}

func isPrimitive(v Value) bool {
	switch v.kind {
	case KindUndefined, KindNull, KindBoolean, KindNumber, KindString:
		return true
	}
	return false
}

func isObjectLike(v Value) bool {
	return v.kind == KindObject || v.kind == KindArray || v.kind == KindFunction
}

func sameUnits(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TypeOf returns the JavaScript typeof result as a string value.
func TypeOf(v Value) Value {
	switch v.kind {
	case KindUndefined:
		return String("undefined")
	case KindBoolean:
		return String("boolean")
	case KindNumber:
		return String("number")
	case KindString:
		return String("string")
	case KindFunction:
		return String("function")
	default:
		return String("object")
	}
}

// Boolean implements the JavaScript Boolean() global function as a callable
// tsgo.Value. Passing Boolean itself as a callback (for example to Array.filter)
// must coerce each argument by JavaScript truthiness.
var Boolean = Func(func(_ Value, args ...Value) Value {
	if len(args) == 0 {
		return Bool(false)
	}
	return Bool(Truthy(args[0]))
})
