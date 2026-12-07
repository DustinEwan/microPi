package ts2goext

// Node builtin host coverage: node:util (T14 batch 1).
//
// inspect and format. inspect is a JSON approximation of Node's
// util.inspect (primitives render as JS literals; objects/arrays as JSON);
// a full Node-style inspector is deferred. format implements the %s/%d/%i/
// %f/%j/%o/%O/%% placeholder grammar; extra arguments are appended
// space-separated, matching Node.

import (
	"strconv"
	"strings"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// UtilInspect implements __ts2goHost_utilInspect.
func UtilInspect(value tsgo.Value) tsgo.Value {
	return strv(utilInspectString(value))
}

func utilInspectString(v tsgo.Value) string {
	switch v.Kind() {
	case tsgo.KindUndefined:
		return "undefined"
	case tsgo.KindNull:
		return "null"
	case tsgo.KindBoolean:
		if v.ToNumber() != 0 {
			return "true"
		}
		return "false"
	case tsgo.KindNumber:
		return formatNumberJS(v.ToNumber())
	case tsgo.KindFunction:
		return "[Function]"
	}
	// Strings, objects and arrays go through JSON; JSON.stringify yields
	// Undefined for functions and unserializable trees, which we surface as
	// Node-ish placeholders.
	out := tsgo.JSONStringify(v)
	if out.IsUndefined() {
		if v.Kind() == tsgo.KindFunction {
			return "[Function]"
		}
		return "[Object]"
	}
	return txt(out)
}

// formatNumberJS renders a number the way JavaScript's String(number) does
// for the common cases (integers stay integral, no trailing .0).
func formatNumberJS(f float64) string {
	if f >= -1e18 && f <= 1e18 && f == float64(int64(f)) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// UtilFormat implements __ts2goHost_utilFormat(format, args). args is the
// rest-argument array from the shim (declared as any so the ABI stays
// scalar).
func UtilFormat(format, args tsgo.Value) tsgo.Value {
	f := txt(format)
	var argv []tsgo.Value
	if a := args.Array(); a != nil {
		for i := 0; i < a.Len(); i++ {
			argv = append(argv, a.Get(i))
		}
	}
	// Node: a format string with no placeholders gets every argument
	// appended, space-separated; appended strings are used verbatim while
	// other values go through inspect.
	if !strings.Contains(f, "%") {
		parts := make([]string, 0, len(argv)+1)
		parts = append(parts, f)
		for _, a := range argv {
			parts = append(parts, utilFormatAppend(a))
		}
		return strv(strings.Join(parts, " "))
	}
	var b strings.Builder
	next := 0
	for i := 0; i < len(f); i++ {
		if f[i] == '%' && i+1 < len(f) {
			switch f[i+1] {
			case 's', 'd', 'i', 'f', 'j', 'o', 'O':
				if next < len(argv) {
					b.WriteString(utilFormatArg(f[i+1], argv[next]))
					next++
				} else {
					// No argument left: Node keeps the placeholder verbatim.
					b.WriteByte('%')
					b.WriteByte(f[i+1])
				}
				i++
				continue
			case '%':
				b.WriteByte('%')
				i++
				continue
			}
		}
		b.WriteByte(f[i])
	}
	for ; next < len(argv); next++ {
		b.WriteByte(' ')
		b.WriteString(utilFormatAppend(argv[next]))
	}
	return strv(b.String())
}

// utilFormatAppend renders a surplus argument the way Node's util.format
// does: strings verbatim, everything else via inspect.
func utilFormatAppend(v tsgo.Value) string {
	if v.Kind() == tsgo.KindString {
		return txt(v)
	}
	return utilInspectString(v)
}

func utilFormatArg(spec byte, v tsgo.Value) string {
	switch spec {
	case 's':
		if v.Kind() == tsgo.KindString {
			return txt(v)
		}
		return utilInspectString(v)
	case 'd', 'i':
		return strconv.FormatInt(int64(v.ToNumber()), 10)
	case 'f':
		return strconv.FormatFloat(v.ToNumber(), 'f', 6, 64)
	case 'j':
		out := tsgo.JSONStringify(v)
		if out.IsUndefined() {
			return "undefined"
		}
		return txt(out)
	default: // 'o', 'O'
		return utilInspectString(v)
	}
}
