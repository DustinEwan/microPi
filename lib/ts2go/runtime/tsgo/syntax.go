package tsgo

// This file supplies the runtime operations required to lower JS/TS regex
// literals, nullish coalescing, and optional chains. All regex behaviour is
// delegated to the deterministic translator already used by RegExpMatch and
// String.prototype.match; no JavaScript engine is embedded.

const (
	regexpSourceKey = "@@ts2go-regexp-source"
	regexpFlagsKey  = "@@ts2go-regexp-flags"
	regexpTestKey   = "@@ts2go-regexp-test"
)

// RegExpValue constructs a RegExp-like object from a literal's source and
// flags. Only the closed deterministic subset is supported: unsupported
// patterns or flags fail closed with a SyntaxError on first use.
func RegExpValue(source, flags string) Value {
	obj := NewObject()
	obj.object.setHidden(regexpSourceKey, source)
	obj.object.setHidden(regexpFlagsKey, flags)
	obj.object.setHidden(regexpTestKey, Native(func(args ...Value) Value {
		text := Arg(args, 0).GoString()
		return RegExpMatch(source, flags, text)
	}))
	Set(obj, String("source"), String(source))
	Set(obj, String("flags"), String(flags))
	return obj
}

// RegExpTest applies a RegExp-like value to text. A literal may be passed
// directly as a source string with optional flags for inline `.test` calls.
func RegExpTest(regexp, text Value) Value {
	source, flags := regexpParts(regexp)
	if source == nil {
		Throw(TypeError("RegExp.test requires a regular expression"))
		return Undefined
	}
	return RegExpMatch(*source, flags, text.GoString())
}

func regexpParts(value Value) (*string, string) {
	if obj := value.Object(); obj != nil {
		raw, ok := obj.hiddenValue(regexpSourceKey)
		if !ok {
			return nil, ""
		}
		source, ok := raw.(string)
		if !ok {
			return nil, ""
		}
		flags, _ := obj.hiddenValue(regexpFlagsKey)
		flagText, _ := flags.(string)
		return &source, flagText
	}
	if value.kind == KindString {
		source := value.GoString()
		return &source, ""
	}
	return nil, ""
}

// OptionalGet implements a?.b and a?.[key]: reading a property from null or
// undefined yields undefined without evaluating the key expression.
func OptionalGet(target Value, key Value) Value {
	if target.IsNull() || target.IsUndefined() {
		return Undefined
	}
	return Get(target, key)
}

// OptionalCall implements a?.(args) and short-circuits when a is nullish.
// Non-callable non-nullish values still throw a TypeError like a normal call.
func OptionalCall(target Value, args ...Value) Value {
	if target.IsNull() || target.IsUndefined() {
		return Undefined
	}
	return Call(target, args...)
}
