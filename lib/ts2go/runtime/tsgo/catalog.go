package tsgo

// supportedMethodCatalog mirrors the method dispatch implemented by
// builtinMember, stringMethod, arrayMethod, functionMethod, numberMethod and
// Promise's hidden methods. It is exported for compiler/runtime parity tests; the
// runtime itself continues to dispatch dynamically.
func supportedMethodCatalog() map[string][]string {
	return map[string][]string{
		"string": {
			"charAt", "charCodeAt", "codePointAt", "at", "slice", "substring",
			"substr", "indexOf", "lastIndexOf", "includes", "startsWith",
			"endsWith", "split", "replace", "toLowerCase", "toLocaleLowerCase",
			"toUpperCase", "toLocaleUpperCase", "trim", "trimStart", "trimEnd",
			"repeat", "concat", "padStart", "padEnd", "match", "localeCompare", "toString", "valueOf",
			"hasOwnProperty", "propertyIsEnumerable",
		},
		"array": {
			"at", "push", "pop", "shift", "unshift", "join", "toString", "slice",
			"concat", "indexOf", "lastIndexOf", "includes", "reverse", "forEach",
			"map", "filter", "some", "every", "find", "findIndex", "findLast",
			"findLastIndex", "reduce", "reduceRight", "sort", "fill", "copyWithin",
			"splice", "flat", "flatMap", "valueOf", "hasOwnProperty",
			"propertyIsEnumerable",
		},
		"function": {"call", "apply", "bind", "toString", "valueOf", "hasOwnProperty", "propertyIsEnumerable"},
		"object":   {"toString", "valueOf", "hasOwnProperty", "propertyIsEnumerable"},
		"number":   {"toFixed", "toLocaleString", "toString", "valueOf", "hasOwnProperty", "propertyIsEnumerable"},
		"promise":  {"then", "catch", "finally", "toString", "valueOf", "hasOwnProperty", "propertyIsEnumerable"},
	}
}

// SupportedMethods returns the method catalog keyed by runtime receiver name.
// The returned map is a fresh copy and may be safely modified by callers.
func SupportedMethods() map[string][]string {
	catalog := supportedMethodCatalog()
	out := make(map[string][]string, len(catalog))
	for k, v := range catalog {
		out[k] = append([]string(nil), v...)
	}
	return out
}
