package tsgo

// This file implements the minimal deterministic iterator protocol used by
// generated for-of and for-await-of loops. It deliberately does not expose
// Symbol.iterator: only runtime-provided iterables and duck-typed objects with
// a callable next() are accepted. Other values fail closed with a TypeError.

type iteratorState struct {
	source Value
	index  int
	kind   string
}

const iteratorHiddenKey = "@@ts2go-iterator"

// NewIterator returns an iterator for an array, string, or native Set. Other
// objects are used directly when they provide a callable next() method.
func NewIterator(source Value) Value {
	if obj := source.Object(); obj != nil {
		if raw, ok := obj.hiddenValue(iteratorHiddenKey); ok {
			if _, ok := raw.(*iteratorState); ok {
				return source
			}
		}
		next, _ := getMember(source, "next")
		if next.kind == KindFunction {
			return source
		}
		// Native Sets iterate their insertion-ordered items.
		if raw, ok := obj.hiddenValue(setHiddenKey); ok {
			if _, ok := raw.(*setData); ok {
				obj := NewObject().Object()
				obj.setHidden(iteratorHiddenKey, &iteratorState{source: source})
				return ObjectValue(obj)
			}
		}
	}
	if source.Array() != nil || source.kind == KindString {
		obj := NewObject().Object()
		obj.setHidden(iteratorHiddenKey, &iteratorState{source: source})
		return ObjectValue(obj)
	}
	Throw(TypeError("value is not iterable"))
	return Undefined
}

// IteratorNext advances iterator and returns a {value, done} result object.
func IteratorNext(iterator Value) Value {
	if obj := iterator.Object(); obj != nil {
		if raw, ok := obj.hiddenValue(iteratorHiddenKey); ok {
			if state, ok := raw.(*iteratorState); ok {
				return iteratorStateNext(state)
			}
		}
	}
	result := CallMethod(iterator, "next")
	if result.kind != KindObject && result.kind != KindArray {
		Throw(TypeError("iterator.next() did not return an object"))
	}
	return result
}

// IteratorDone reads the done flag from an iterator result.
func IteratorDone(result Value) bool {
	if result.kind == KindObject || result.kind == KindArray {
		return Truthy(Get(result, String("done")))
	}
	return true
}

// IteratorValue reads the value from an iterator result.
func IteratorValue(result Value) Value {
	if result.kind == KindObject || result.kind == KindArray {
		return Get(result, String("value"))
	}
	return Undefined
}

// IteratorReturn invokes the optional cleanup method on early loop exit.
func IteratorReturn(iterator Value) Value {
	if obj := iterator.Object(); obj != nil {
		if _, ok := obj.hiddenValue(iteratorHiddenKey); ok {
			return Undefined
		}
	}
	fn, _ := getMember(iterator, "return")
	if fn.kind != KindFunction {
		return Undefined
	}
	return CallValueOn(fn, iterator)
}

func iteratorStateNext(state *iteratorState) Value {
	result := NewObject()
	// Set sources iterate the hidden setData items in insertion order.
	if obj := state.source.Object(); obj != nil {
		if raw, ok := obj.hiddenValue(setHiddenKey); ok {
			if sd, ok := raw.(*setData); ok {
				index := state.index
				state.index++
				if index >= len(sd.items) {
					Set(result, String("value"), Undefined)
					Set(result, String("done"), Bool(true))
					return result
				}
				Set(result, String("value"), sd.items[index])
				Set(result, String("done"), Bool(false))
				return result
			}
		}
	}
	if arr := state.source.Array(); arr != nil {
		index := state.index
		state.index++
		if index >= arr.Len() {
			Set(result, String("value"), Undefined)
			Set(result, String("done"), Bool(true))
			return result
		}
		Set(result, String("value"), arr.Get(index))
		Set(result, String("done"), Bool(false))
		return result
	}
	if state.source.kind == KindString {
		units := state.source.UTF16()
		index := state.index
		if index >= len(units) {
			Set(result, String("value"), Undefined)
			Set(result, String("done"), Bool(true))
			return result
		}
		state.index = index + 1
		Set(result, String("value"), StringFromUTF16(units[index:index+1]))
		Set(result, String("done"), Bool(false))
		return result
	}
	Throw(TypeError("value is not iterable"))
	return Undefined
}

// SpreadInto appends every value of iterable in iteration order to values.
// It uses the same iterator protocol as generated for-of loops and evaluates
// the iterable exactly once, at the call site in generated code.
func SpreadInto(values []Value, iterable Value) []Value {
	iterator := NewIterator(iterable)
	for {
		result := IteratorNext(iterator)
		if IteratorDone(result) {
			return values
		}
		values = append(values, IteratorValue(result))
	}
}

// SpreadValues returns the iterable's values as a flat slice for Go's
// variadic call and array construction syntax.
func SpreadValues(iterable Value) []Value {
	return SpreadInto(nil, iterable)
}
