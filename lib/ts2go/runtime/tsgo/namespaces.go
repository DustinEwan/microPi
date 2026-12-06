package tsgo

// Compiler-visible namespaces bundle the closed runtime helpers into stable
// global values. Generated code and declared shims receive these values by
// name; no dynamic lookup, reflection, or prototype mutation is involved.

func namespaceValue(members map[string]Value) Value {
	o := NewObject()
	for name, fn := range members {
		Set(o, String(name), fn)
	}
	return o
}

// Timers exposes the deterministic timer queue. drain runs at most limit timer
// turns (or 10000 when limit is negative or non-numeric); pending reports the
// number of active timers; reset discards the queue.
var Timers = namespaceValue(map[string]Value{
	"setTimeout":    Native(func(args ...Value) Value { return SetTimeout(Arg(args, 0), Arg(args, 1), args[2:]...) }),
	"setInterval":   Native(func(args ...Value) Value { return SetInterval(Arg(args, 0), Arg(args, 1), args[2:]...) }),
	"clearTimeout":  Native(func(args ...Value) Value { CancelTimer(Arg(args, 0)); return Undefined }),
	"clearInterval": Native(func(args ...Value) Value { CancelTimer(Arg(args, 0)); return Undefined }),
	"drain":         Native(func(args ...Value) Value { return Number(float64(DrainTimerTurns(int(Arg(args, 0).ToNumber())))) }),
	"pending":       Native(func(args ...Value) Value { return Number(float64(PendingTimers())) }),
	"reset":         Native(func(args ...Value) Value { ResetTimers(); return Undefined }),
	"run":           Native(func(args ...Value) Value { return Bool(RunTimerTask()) }),
})

// Cancellation exposes tokens to generated code. await queues a resume on the
// shared microtask queue and must be used from an async continuation.
var Cancellation = namespaceValue(map[string]Value{
	"new":       Native(func(args ...Value) Value { return NewCancellationToken() }),
	"cancel":    Native(func(args ...Value) Value { return CancelToken(Arg(args, 0), Arg(args, 1)) }),
	"cancelled": Native(func(args ...Value) Value { return Bool(TokenCancelled(Arg(args, 0))) }),
	"await":     Native(func(args ...Value) Value { return AwaitToken(Arg(args, 0), Arg(args, 1)) }),
	"assert":    Native(func(args ...Value) Value { AssertNotCancelled(Arg(args, 0)); return Undefined }),
})

// Conformance exposes only the closed RegExp, Date, and UTF-16 helpers.
var Conformance = namespaceValue(map[string]Value{
	"match": Native(func(args ...Value) Value {
		return RegExpMatch(Arg(args, 0).GoString(), Arg(args, 1).GoString(), Arg(args, 2).GoString())
	}),
	"utc":             Native(func(args ...Value) Value { return DateUTC(Arg(args, 0).GoString()) }),
	"fromMillis":      Native(func(args ...Value) Value { return DateFromMillis(Arg(args, 0).ToNumber()) }),
	"keys":            Native(func(args ...Value) Value { return EnumerableKeys(Arg(args, 0)) }),
	"utf16Length":     Native(func(args ...Value) Value { return UTF16Length(Arg(args, 0)) }),
	"utf16At":         Native(func(args ...Value) Value { return UTF16At(Arg(args, 0), Arg(args, 1).ToNumber()) }),
	"utf16CodeUnitAt": Native(func(args ...Value) Value { return UTF16CodeUnitAt(Arg(args, 0), Arg(args, 1).ToNumber()) }),
	"utf16FromGo":     Native(func(args ...Value) Value { return UTF16FromGo(Arg(args, 0).GoString()) }),
	"utf16ToGo":       Native(func(args ...Value) Value { return String(UTF16ToGo(Arg(args, 0))) }),
	"utf16FromUnits": Native(func(args ...Value) Value {
		arg := Arg(args, 0)
		if arr := arg.Array(); arr != nil {
			units := make([]uint16, arr.Len())
			for i := range units {
				units[i] = uint16(arr.Get(i).ToUint32())
			}
			return UTF16FromUnits(units)
		}
		return UTF16FromUnits(nil)
	}),
	"utf16Ensemble": Native(func(args ...Value) Value {
		units, utf8 := UTF16Ensemble(Arg(args, 0))
		out := make([]Value, len(units))
		for i, unit := range units {
			out[i] = Number(float64(unit))
		}
		return NewArray(append(out, String(utf8))...)
	}),
})
