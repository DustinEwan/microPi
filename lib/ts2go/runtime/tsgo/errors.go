package tsgo

import (
	"fmt"
	"io"
	"os"
)

// thrownValue is the private panic payload used by Throw. RecoverThrown only
// accepts this payload, so ordinary Go panics are never mistaken for JS throws.
type thrownValue struct {
	value Value
}

// Throw raises a JavaScript value as a runtime exception.
func Throw(v Value) {
	panic(thrownValue{value: v})
}

// RecoverThrown extracts a thrown JavaScript value from a recover() result.
func RecoverThrown(r any) (Value, bool) {
	switch x := r.(type) {
	case thrownValue:
		return x.value, true
	case *thrownValue:
		if x != nil {
			return x.value, true
		}
	}
	return Undefined, false
}

// TryCatch runs body, calling catch with the thrown JavaScript value if body
// throws. If catch is nil, the throw is re-raised. Go panics are not caught.
func TryCatch(body func(), catch func(Value)) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		v, ok := RecoverThrown(r)
		if !ok {
			panic(r)
		}
		if catch == nil {
			panic(r)
		}
		catch(v)
	}()
	body()
}

// CompletionKind describes how a statement block completed.
type CompletionKind uint8

const (
	CompletionNormal CompletionKind = iota
	CompletionThrow
	CompletionReturn
	CompletionBreak
	CompletionContinue
)

// Completion carries a non-local control transfer out of a lowered block.
// Generated code uses it to propagate return/break/continue across a
// JavaScript try/catch/finally without losing them inside a Go closure.
type Completion struct {
	Kind  CompletionKind
	Value Value
	Label int
}

// RunTry implements structured exception handling for generated blocks.
// Thrown JavaScript values from body are converted to a CompletionThrow and
// offered to catch. Finally runs for every completion and can override it.
func RunTry(body func() Completion, catch func(Value) Completion, finally func(Completion) Completion) Completion {
	result := recoverCompletion(body)
	if result.Kind == CompletionThrow && catch != nil {
		reason := result.Value
		result = recoverCompletion(func() Completion { return catch(reason) })
	}
	if finally != nil {
		prior := result
		result = recoverCompletion(func() Completion { return finally(prior) })
	}
	return result
}

func recoverCompletion(fn func() Completion) (result Completion) {
	defer func() {
		if r := recover(); r != nil {
			v, ok := RecoverThrown(r)
			if !ok {
				panic(r)
			}
			result = Completion{Kind: CompletionThrow, Value: v}
		}
	}()
	return fn()
}

// TrapValue converts a thrown JavaScript value from a synchronous runtime
// call into an explicit continuation. Async lowered steps use it because the
// original Go stack is gone by the time a promise continuation runs.
func TrapValue(fn func() Value, onThrow func(Value) Value) (result Value) {
	defer func() {
		if r := recover(); r != nil {
			v, ok := RecoverThrown(r)
			if !ok {
				panic(r)
			}
			result = onThrow(v)
		}
	}()
	return fn()
}

// Main is the program boundary. It runs fn, reports any thrown JavaScript
// value through PrintError, returns 1 when a JS exception escaped, and leaves
// process termination to the generated Go main.
func Main(fn func() Value) (code int) {
	defer func() {
		if r := recover(); r != nil {
			if v, ok := RecoverThrown(r); ok {
				PrintError(v)
				code = 1
			} else {
				panic(r)
			}
		}
		runMicrotasksAtBoundary()
	}()
	_ = fn()
	return 0
}

// Print writes its arguments, separated by spaces, followed by a newline to
// stdout. It is the console.log equivalent.
func Print(args ...Value) Value { return writeConsole(os.Stdout, args...) }

// ConsoleError implements console.error, writing to stderr.
func ConsoleError(args ...Value) Value { return writeConsole(os.Stderr, args...) }

// ConsoleWarn implements console.warn, writing to stderr.
func ConsoleWarn(args ...Value) Value { return writeConsole(os.Stderr, args...) }

// ConsoleInfo implements console.info, writing to stderr.
func ConsoleInfo(args ...Value) Value { return writeConsole(os.Stderr, args...) }

func writeConsole(w io.Writer, args ...Value) Value {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = a.GoString()
	}
	fmt.Fprintln(w, joinWithSpace(parts))
	return Undefined
}

// PrintError writes a thrown value to stderr followed by a newline. Error
// objects are rendered with their message (and name, when present).
func PrintError(v Value) {
	text := v.GoString()
	if o := v.Object(); o != nil {
		message := o.Get(String("message"))
		if !message.IsUndefined() {
			text = message.GoString()
			if name := o.Get(String("name")); !name.IsUndefined() {
				text = name.GoString() + ": " + text
			}
		}
	}
	fmt.Fprintln(os.Stderr, text)
}

func joinWithSpace(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " "
		}
		out += p
	}
	return out
}

// Error constructs a plain error object with name and message properties.
func Error(message string) Value {
	return stampError(NewObject(), "Error", message)
}

// TypeError constructs an error object with the given message.
func TypeError(message string) Value {
	return stampError(NewObject(), "TypeError", message)
}

// RangeError constructs an error object with the given message.
func RangeError(message string) Value {
	return stampError(NewObject(), "RangeError", message)
}

// SyntaxError constructs an error object with the given message.
func SyntaxError(message string) Value {
	return stampError(NewObject(), "SyntaxError", message)
}

// isErrorCtor is the stable native function used as the right operand of
// `instanceof Error`. InstanceOf compares function pointers against it.
var isErrorCtor = func(this Value, args ...Value) Value { return Error(Arg(args, 0).GoString()) }

// ErrorCtor is the constructor value for `instanceof Error` membership checks.
var ErrorCtor = Func(isErrorCtor)

// stampError builds an error object with name and message and stamps the hidden
// error marker so `instanceof Error` can recognise it.
func stampError(o Value, name, message string) Value {
	Set(o, String("name"), String(name))
	Set(o, String("message"), String(message))
	if o.object != nil {
		o.object.setHidden(hiddenError, true)
	}
	return o
}
