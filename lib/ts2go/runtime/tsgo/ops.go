package tsgo

import "math"

// Num extracts a numeric operand without the full ToNumber coercion path.
// Non-numbers still use JavaScript coercion.
func Num(v Value) float64 {
	if v.kind == KindNumber {
		return v.num
	}
	return v.ToNumber()
}

// FMod implements JavaScript's floating-point remainder for specialized code.
func FMod(a, b float64) float64 { return math.Mod(a, b) }

// FDiv performs floating-point division without compile-time constant folding,
// preserving JavaScript's infinity/NaN behavior for zero divisors.
func FDiv(a, b float64) float64 { return a / b }

// Add implements JavaScript +. If either primitive operand is a string the
// operands are concatenated; otherwise they are added numerically.
func Add(a, b Value) Value {
	x := toPrimitive(a, hintDefault)
	y := toPrimitive(b, hintDefault)
	if x.kind == KindString || y.kind == KindString {
		xs := x.ToStringValue().UTF16()
		ys := y.ToStringValue().UTF16()
		units := make([]uint16, 0, len(xs)+len(ys))
		units = append(units, xs...)
		units = append(units, ys...)
		return StringFromUTF16(units)
	}
	return Number(x.ToNumber() + y.ToNumber())
}

// Subtract implements JavaScript -.
func Subtract(a, b Value) Value { return Number(a.ToNumber() - b.ToNumber()) }

// Multiply implements JavaScript *.
func Multiply(a, b Value) Value { return Number(a.ToNumber() * b.ToNumber()) }

// Divide implements JavaScript /. Division by zero produces infinities or NaN
// rather than a Go panic.
func Divide(a, b Value) Value { return Number(a.ToNumber() / b.ToNumber()) }

// Modulo implements JavaScript %. The remainder has the sign of the dividend.
func Modulo(a, b Value) Value { return Number(math.Mod(a.ToNumber(), b.ToNumber())) }

// Power implements JavaScript ** via math.Pow.
func Power(a, b Value) Value { return Number(math.Pow(a.ToNumber(), b.ToNumber())) }

// BitAnd implements JavaScript & using ToInt32 on both operands.
func BitAnd(a, b Value) Value { return Number(float64(a.ToInt32() & b.ToInt32())) }

// BitOr implements JavaScript | using ToInt32 on both operands.
func BitOr(a, b Value) Value { return Number(float64(a.ToInt32() | b.ToInt32())) }

// BitXor implements JavaScript ^ using ToInt32 on both operands.
func BitXor(a, b Value) Value { return Number(float64(a.ToInt32() ^ b.ToInt32())) }

// BitNot implements JavaScript ~.
func BitNot(v Value) Value { return Number(float64(^v.ToInt32())) }

// LeftShift implements JavaScript <<. The shift count is masked to five bits.
func LeftShift(a, b Value) Value {
	shift := uint(b.ToUint32() & 31)
	return Number(float64(a.ToInt32() << shift))
}

// RightShift implements JavaScript >> (sign-propagating).
func RightShift(a, b Value) Value {
	shift := uint(b.ToUint32() & 31)
	return Number(float64(a.ToInt32() >> shift))
}

// UnsignedRightShift implements JavaScript >>>. The result is always a
// non-negative number in the uint32 range.
func UnsignedRightShift(a, b Value) Value {
	shift := uint(b.ToUint32() & 31)
	return Number(float64(uint32(a.ToInt32()) >> shift))
}

// UnaryPlus implements unary +.
func UnaryPlus(v Value) Value { return Number(v.ToNumber()) }

// UnaryMinus implements unary -. It preserves negative zero.
func UnaryMinus(v Value) Value { return Number(-v.ToNumber()) }

// Not implements JavaScript ! (it returns a Go bool).
func Not(v Value) bool { return !Truthy(v) }

// NotStrictEqual implements JavaScript !==.
func NotStrictEqual(a, b Value) bool { return !StrictEqual(a, b) }

// NotLooseEqual implements JavaScript !=.
func NotLooseEqual(a, b Value) bool { return !LooseEqual(a, b) }

// LogicalAnd implements a && b with short-circuit evaluation. The original
// left operand is returned when it is falsy.
func LogicalAnd(left func() Value, right func() Value) Value {
	l := evalOperand(left)
	if !Truthy(l) {
		return l
	}
	return evalOperand(right)
}

// LogicalOr implements a || b with short-circuit evaluation. The original
// left operand is returned when it is truthy.
func LogicalOr(left func() Value, right func() Value) Value {
	l := evalOperand(left)
	if Truthy(l) {
		return l
	}
	return evalOperand(right)
}

// NullishCoalesce implements a ?? b. Only undefined and null trigger the
// right-hand side.
func NullishCoalesce(left func() Value, right func() Value) Value {
	l := evalOperand(left)
	if l.IsUndefined() || l.IsNull() {
		return evalOperand(right)
	}
	return l
}

func evalOperand(fn func() Value) Value {
	if fn == nil {
		return Undefined
	}
	return fn()
}

// Conditional implements the ternary operator, evaluating only the selected
// branch.
func Conditional(cond func() bool, whenTrue func() Value, whenFalse func() Value) Value {
	ok := cond != nil && cond()
	if ok {
		return evalOperand(whenTrue)
	}
	return evalOperand(whenFalse)
}

type relationalOp uint8

const (
	opLT relationalOp = iota
	opLE
	opGT
	opGE
)

// Less implements JavaScript < using the abstract relational comparison.
func Less(a, b Value) bool { return relationalCompare(a, b, opLT) }

// LessEqual implements JavaScript <=.
func LessEqual(a, b Value) bool { return relationalCompare(a, b, opLE) }

// Greater implements JavaScript >.
func Greater(a, b Value) bool { return relationalCompare(a, b, opGT) }

// GreaterEqual implements JavaScript >=.
func GreaterEqual(a, b Value) bool { return relationalCompare(a, b, opGE) }

func relationalCompare(a, b Value, op relationalOp) bool {
	x := toPrimitive(a, hintNumber)
	y := toPrimitive(b, hintNumber)
	if x.kind == KindString && y.kind == KindString {
		c := compareUnits(x.units, y.units)
		switch op {
		case opLT:
			return c < 0
		case opGT:
			return c > 0
		case opLE:
			return c <= 0
		default:
			return c >= 0
		}
	}
	xn := x.ToNumber()
	yn := y.ToNumber()
	if math.IsNaN(xn) || math.IsNaN(yn) {
		return false
	}
	switch op {
	case opLT:
		return xn < yn
	case opGT:
		return xn > yn
	case opLE:
		return xn <= yn
	default:
		return xn >= yn
	}
}

func compareUnits(a, b []uint16) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}
