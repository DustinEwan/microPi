package tsgo

type functionValue struct {
	call  func(this Value, args ...Value) Value
	props []property
}

// Call invokes fn with undefined as its this value.
func Call(fn Value, args ...Value) Value {
	return CallValueOn(fn, Undefined, args...)
}

// CallValue invokes the value as a function with an explicit this value.
// Non-function values throw a TypeError payload.
func (v Value) CallValue(this Value, args ...Value) Value {
	return CallValueOn(v, this, args...)
}

// CallValueOn is the internal call form used by methods and operators.
func CallValueOn(fn Value, this Value, args ...Value) Value {
	if fn.kind != KindFunction || fn.function == nil || fn.function.call == nil {
		Throw(TypeError("value is not a function"))
	}
	return fn.function.call(this, args...)
}

// CallValueOn2 calls fn with this and exactly two arguments.
func CallValueOn2(fn, this, first, second Value) Value {
	if fn.kind != KindFunction || fn.function == nil || fn.function.call == nil {
		Throw(TypeError("value is not a function"))
	}
	return fn.function.call(this, first, second)
}

func CallMethod(target Value, name string, args ...Value) Value {
	m, ok := getMember(target, name)
	if !ok || m.kind != KindFunction {
		Throw(TypeError(name + " is not a function"))
	}
	return CallValueOn(m, target, args...)
}

// Arg returns args[i], or undefined when i is out of range.
func Arg(args []Value, i int) Value {
	if i >= 0 && i < len(args) {
		return args[i]
	}
	return Undefined
}
