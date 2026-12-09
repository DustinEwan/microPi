package tsgo

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
)

// JavaScript numeric globals.
var (
	NaN              = Number(math.NaN())
	Infinity         = Number(math.Inf(1))
	NegativeInfinity = Number(math.Inf(-1))
	// Number static constants surfaced to emitted code.
	NumberEpsilon  = Number(2.220446049250313e-16)
	NumberMaxValue = Number(math.MaxFloat64)
	NumberMinValue = Number(5e-324)
)

// Math constants exposed directly for emitted code.
var (
	MathPI      = Number(math.Pi)
	MathE       = Number(math.E)
	MathLN10    = Number(math.Ln10)
	MathLN2     = Number(math.Ln2)
	MathLOG10E  = Number(math.Log10E)
	MathLOG2E   = Number(math.Log2E)
	MathSQRT1_2 = Number(1 / math.Sqrt2)
	MathSQRT2   = Number(math.Sqrt2)
)

// StringFromCharCode implements String.fromCharCode. Every argument is
// converted to a number and truncated to one UTF-16 code unit; lone
// surrogates are preserved and no arguments produce the empty string.
func StringFromCharCode(args ...Value) Value {
	units := make([]uint16, len(args))
	for i, arg := range args {
		units[i] = uint16(arg.ToUint32())
	}
	return StringFromUTF16(units)
}

// MathMax implements Math.max. With no arguments it returns -Infinity.
func MathMax(args ...Value) Value {
	if len(args) == 0 {
		return NegativeInfinity
	}
	result := math.Inf(-1)
	for _, arg := range args {
		n := arg.ToNumber()
		if math.IsNaN(n) {
			return NaN
		}
		if n > result || (n == result && n == 0 && !math.Signbit(n) && math.Signbit(result)) {
			result = n
		}
	}
	return Number(result)
}

// MathMin implements Math.min. With no arguments it returns Infinity.
func MathMin(args ...Value) Value {
	if len(args) == 0 {
		return Infinity
	}
	result := math.Inf(1)
	for _, arg := range args {
		n := arg.ToNumber()
		if math.IsNaN(n) {
			return NaN
		}
		if n < result || (n == result && math.Signbit(n) && !math.Signbit(result)) {
			result = n
		}
	}
	return Number(result)
}

// MathAbs implements Math.abs.
func MathAbs(args ...Value) Value { return Number(math.Abs(Arg(args, 0).ToNumber())) }

// MathFloor implements Math.floor.
func MathFloor(args ...Value) Value { return Number(math.Floor(Arg(args, 0).ToNumber())) }

// MathCeil implements Math.ceil.
func MathCeil(args ...Value) Value { return Number(math.Ceil(Arg(args, 0).ToNumber())) }

// MathRound implements Math.round. Halfway cases round toward +Infinity, but
// negative zero is preserved.
func MathRound(args ...Value) Value {
	x := Arg(args, 0).ToNumber()
	if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 {
		return Number(x)
	}
	floor := math.Floor(x)
	if x-floor >= 0.5 {
		floor++
	}
	if floor == 0 && x < 0 {
		return Number(math.Copysign(0, -1))
	}
	return Number(floor)
}

// MathTrunc implements Math.trunc.
func MathTrunc(args ...Value) Value { return Number(math.Trunc(Arg(args, 0).ToNumber())) }

// MathSqrt implements Math.sqrt.
func MathSqrt(args ...Value) Value { return Number(math.Sqrt(Arg(args, 0).ToNumber())) }

// MathPow implements Math.pow.
func MathPow(args ...Value) Value {
	return Number(math.Pow(Arg(args, 0).ToNumber(), Arg(args, 1).ToNumber()))
}

// MathLog implements Math.log (natural logarithm).
func MathLog(args ...Value) Value { return Number(math.Log(Arg(args, 0).ToNumber())) }

// MathExp implements Math.exp (Euler's number raised to a power).
func MathExp(args ...Value) Value { return Number(math.Exp(Arg(args, 0).ToNumber())) }

// MathRandom implements Math.random, returning a float in [0, 1).
func MathRandom(args ...Value) Value { return Number(rand.Float64()) }

// NumberIsNaN implements Number.isNaN. Unlike the global isNaN it performs no
// coercion: only a numeric NaN is true.
func NumberIsNaN(args ...Value) Value { return Bool(math.IsNaN(Arg(args, 0).ToNumber())) }

// NumberIsFinite implements Number.isFinite.
func NumberIsFinite(args ...Value) Value {
	n := Arg(args, 0).ToNumber()
	return Bool(!math.IsNaN(n) && !math.IsInf(n, 0))
}

// NumberIsInteger implements Number.isInteger.
func NumberIsInteger(args ...Value) Value {
	n := Arg(args, 0).ToNumber()
	return Bool(!math.IsNaN(n) && !math.IsInf(n, 0) && n == math.Trunc(n))
}

// NumberIsSafeInteger implements Number.isSafeInteger: an integer whose
// magnitude does not exceed 2^53-1.
func NumberIsSafeInteger(args ...Value) Value {
	n := Arg(args, 0).ToNumber()
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
		return Bool(false)
	}
	return Bool(math.Abs(n) <= 9007199254740991)
}

// NumberParseFloat implements Number.parseFloat.
func NumberParseFloat(args ...Value) Value {
	f, err := strconv.ParseFloat(strings.TrimSpace(Arg(args, 0).GoString()), 64)
	if err != nil {
		return NaN
	}
	return Number(f)
}

// NumberParseInt implements Number.parseInt.
func NumberParseInt(args ...Value) Value {
	s := strings.TrimSpace(Arg(args, 0).GoString())
	radix := 10
	if len(args) > 1 {
		if r := int(Arg(args, 1).ToNumber()); r >= 2 && r <= 36 {
			radix = r
		}
	}
	i, err := strconv.ParseInt(s, radix, 64)
	if err != nil {
		return NaN
	}
	return Number(float64(i))
}

// IsArray implements Array.isArray.
func IsArray(v Value) bool { return v.kind == KindArray }

// GlobalParseInt implements the global parseInt.
func GlobalParseInt(args ...Value) Value { return NumberParseInt(args...) }

// GlobalParseFloat implements the global parseFloat.
func GlobalParseFloat(args ...Value) Value { return NumberParseFloat(args...) }

// GlobalIsNaN implements the global isNaN.
func GlobalIsNaN(args ...Value) Value { return Bool(math.IsNaN(Arg(args, 0).ToNumber())) }

// GlobalIsFinite implements the global isFinite.
func GlobalIsFinite(args ...Value) Value {
	n := Arg(args, 0).ToNumber()
	return Bool(!math.IsNaN(n) && !math.IsInf(n, 0))
}

// Math is a convenience value exposing the math functions as object methods.
var Math = func() Value {
	o := NewObject()
	obj := o.Object()
	obj.Set(String("max"), Native(func(args ...Value) Value { return MathMax(args...) }))
	obj.Set(String("min"), Native(func(args ...Value) Value { return MathMin(args...) }))
	obj.Set(String("abs"), Native(func(args ...Value) Value { return MathAbs(args...) }))
	obj.Set(String("floor"), Native(func(args ...Value) Value { return MathFloor(args...) }))
	obj.Set(String("ceil"), Native(func(args ...Value) Value { return MathCeil(args...) }))
	obj.Set(String("round"), Native(func(args ...Value) Value { return MathRound(args...) }))
	obj.Set(String("trunc"), Native(func(args ...Value) Value { return MathTrunc(args...) }))
	obj.Set(String("sqrt"), Native(func(args ...Value) Value { return MathSqrt(args...) }))
	obj.Set(String("pow"), Native(func(args ...Value) Value { return MathPow(args...) }))
	obj.Set(String("log"), Native(func(args ...Value) Value { return MathLog(args...) }))
	obj.Set(String("exp"), Native(func(args ...Value) Value { return MathExp(args...) }))
	obj.Set(String("random"), Native(func(args ...Value) Value { return MathRandom(args...) }))
	obj.Set(String("PI"), Number(math.Pi))
	obj.Set(String("E"), Number(math.E))
	obj.Set(String("NaN"), NaN)
	obj.Set(String("Infinity"), Infinity)
	return o
}()

// JSON is a convenience value exposing JSON.stringify and JSON.parse.
var JSON = func() Value {
	o := NewObject()
	obj := o.Object()
	obj.Set(String("stringify"), Native(JSONStringifyFunc))
	obj.Set(String("parse"), Native(JSONParseValueFunc))
	return o
}()

// JSONStringifyFunc and JSONParseValueFunc adapt the JSON functions to the
// func(...Value) Value shape used by Native and emitted code.
func JSONStringifyFunc(args ...Value) Value { return JSONStringify(args...) }

// JSONParseValueFunc adapts JSONParseValue for Native and emitted member
// access, where all arguments arrive in a single slice.
func JSONParseValueFunc(args ...Value) Value {
	return JSONParseValue(Arg(args, 0), Arg(args, 1))
}

// ArrayIsArrayFunc adapts IsArray for emitted function values.
func ArrayIsArrayFunc(args ...Value) Value { return Bool(IsArray(Arg(args, 0))) }
