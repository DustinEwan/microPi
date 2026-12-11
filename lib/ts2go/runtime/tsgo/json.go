package tsgo

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type jsonState struct {
	objects map[*Object]bool
	arrays  map[*Array]bool
	// space is the indentation unit for pretty-printing (JSON.stringify's third
	// argument). Empty means compact output. replacerKeys is the set of allowed
	// keys for an array replacer; nil means no key filter.
	space         string
	replacerKeys  map[string]bool
}

// jsonSpaceUnit normalizes JSON.stringify's space argument into an indentation
// unit. Numbers are clamped to [0,10] as integers; strings are truncated to the
// first ten characters; anything else (including null/undefined) yields "".
func jsonSpaceUnit(v Value) string {
	switch v.kind {
	case KindNumber:
		n := v.num
		if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
			return ""
		}
		if n > 10 {
			n = 10
		}
		return strings.Repeat(" ", int(n))
	case KindString:
		s := v.GoString()
		if len(s) > 10 {
			s = s[:10]
		}
		return s
	}
	return ""
}

// jsonReplacerKeys builds the allowed-key set for an array replacer. A non-array
// replacer (function or null/undefined) yields nil, meaning no key filter.
func jsonReplacerKeys(replacer Value) map[string]bool {
	if replacer.kind != KindArray || replacer.array == nil {
		return nil
	}
	keys := make(map[string]bool)
	for i := 0; i < replacer.array.length; i++ {
		switch item := replacer.array.Get(i); item.kind {
		case KindString:
			keys[item.GoString()] = true
		case KindNumber:
			keys[strconv.Itoa(int(item.num))] = true
		}
	}
	return keys
}

// JSONStringify implements JSON.stringify with optional replacer and space
// arguments. Undefined properties are omitted, array holes and unsupported
// values become null, and object keys keep JavaScript enumeration order.
func JSONStringify(args ...Value) Value {
	v := Arg(args, 0)
	state := &jsonState{
		space:        jsonSpaceUnit(Arg(args, 2)),
		replacerKeys: jsonReplacerKeys(Arg(args, 1)),
	}
	var b strings.Builder
	if !stringifyValue(v, "", &b, state) {
		return Undefined
	}
	return String(b.String())
}

// JSONStringifyFast skips toJSON lookups for plain primitive trees and falls
// back to JSONStringify when a custom toJSON or unsupported value is present.
// It accepts the same (value, replacer, space) argument list as JSON.stringify.
func JSONStringifyFast(args ...Value) Value {
	v := Arg(args, 0)
	space := jsonSpaceUnit(Arg(args, 2))
	replacerKeys := jsonReplacerKeys(Arg(args, 1))
	if space == "" && replacerKeys == nil {
		var b strings.Builder
		if stringifyValueFast(v, &b, &jsonState{}) {
			return String(b.String())
		}
		return JSONStringify(args...)
	}
	state := &jsonState{space: space, replacerKeys: replacerKeys}
	var b strings.Builder
	if !stringifyValuePretty(v, "", &b, state, "") {
		return Undefined
	}
	return String(b.String())
}

// stringifyValuePretty is the pretty-printing serializer. It always performs
// toJSON lookups (matching JSON.stringify semantics) and honors the state's
// space and replacer key filter. indent is the current indentation prefix.
func stringifyValuePretty(v Value, key string, b *strings.Builder, state *jsonState, indent string) bool {
	if isObjectLike(v) {
		if result, ok := callMember(v, "toJSON", String(key)); ok {
			v = result
		}
	}
	switch v.kind {
	case KindUndefined, KindFunction:
		return false
	case KindNull:
		b.WriteString("null")
		return true
	case KindBoolean:
		if v.num != 0 {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return true
	case KindNumber:
		if math.IsNaN(v.num) || math.IsInf(v.num, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(formatNumberJS(v.num))
		}
		return true
	case KindString:
		b.WriteString(quoteJSONString(v.units))
		return true
	case KindObject:
		o := v.object
		o.syncSlots()
		if o == nil {
			b.WriteString("null")
			return true
		}
		if state.objects == nil {
			state.objects = make(map[*Object]bool)
		}
		if state.objects[o] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.objects[o] = true
		defer delete(state.objects, o)
		childIndent := indent + state.space
		b.WriteByte('{')
		first := true
		for _, p := range orderedProps(o.props) {
			if p.value.kind == KindUndefined || p.value.kind == KindFunction {
				continue
			}
			if state.replacerKeys != nil && !state.replacerKeys[p.key] {
				continue
			}
			var valueBuilder strings.Builder
			if !stringifyValuePretty(p.value, p.key, &valueBuilder, state, childIndent) {
				continue
			}
			if !first {
				b.WriteString(",")
			}
			first = false
			if state.space != "" {
				b.WriteString("\n")
				b.WriteString(childIndent)
			}
			b.WriteString(quoteJSONGoString(p.key))
			b.WriteString(":")
			if state.space != "" {
				b.WriteString(" ")
			}
			b.WriteString(valueBuilder.String())
		}
		if first {
			b.WriteByte('}')
			return true
		}
		if state.space != "" {
			b.WriteString("\n")
			b.WriteString(indent)
		}
		b.WriteByte('}')
		return true
	case KindArray:
		a := v.array
		if a == nil {
			b.WriteString("null")
			return true
		}
		if state.arrays == nil {
			state.arrays = make(map[*Array]bool)
		}
		if state.arrays[a] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.arrays[a] = true
		defer delete(state.arrays, a)
		childIndent := indent + state.space
		b.WriteByte('[')
		first := true
		for i := 0; i < a.length; i++ {
			element := a.Get(i)
			if element.kind == KindUndefined || element.kind == KindFunction {
				if state.space != "" {
					if !first {
						b.WriteString(",")
					}
					first = false
					b.WriteString("\n")
					b.WriteString(childIndent)
					b.WriteString("null")
				}
				continue
			}
			var valueBuilder strings.Builder
			if !stringifyValuePretty(element, strconv.Itoa(i), &valueBuilder, state, childIndent) {
				if state.space != "" {
					if !first {
						b.WriteString(",")
					}
					first = false
					b.WriteString("\n")
					b.WriteString(childIndent)
					b.WriteString("null")
				}
				continue
			}
			if !first {
				b.WriteString(",")
			}
			first = false
			if state.space != "" {
				b.WriteString("\n")
				b.WriteString(childIndent)
			}
			b.WriteString(valueBuilder.String())
		}
		if first {
			b.WriteByte(']')
			return true
		}
		if state.space != "" {
			b.WriteString("\n")
			b.WriteString(indent)
		}
		b.WriteByte(']')
		return true
	}
	return false
}

func stringifyValueFast(v Value, b *strings.Builder, state *jsonState) bool {
	switch v.kind {
	case KindUndefined, KindFunction:
		return false
	case KindNull:
		b.WriteString("null")
		return true
	case KindBoolean:
		if v.num != 0 {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return true
	case KindNumber:
		if math.IsNaN(v.num) || math.IsInf(v.num, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(formatNumberJS(v.num))
		}
		return true
	case KindString:
		b.WriteString(quoteJSONString(v.units))
		return true
	case KindObject:
		o := v.object
		o.syncSlots()
		if o == nil {
			b.WriteString("null")
			return true
		}
		if o.hidden != nil || o.isPromise {
			return false
		}
		if _, ok := findProp(o.props, "toJSON"); ok {
			return false
		}
		if state.objects == nil {
			state.objects = make(map[*Object]bool)
		}
		if state.objects[o] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.objects[o] = true
		defer delete(state.objects, o)
		b.WriteByte('{')
		first := true
		for _, p := range orderedProps(o.props) {
			if p.value.kind == KindUndefined || p.value.kind == KindFunction {
				continue
			}
			var valueBuilder strings.Builder
			if !stringifyValueFast(p.value, &valueBuilder, state) {
				return false
			}
			if !first {
				b.WriteByte(',')
			}
			first = false
			b.WriteString(quoteJSONGoString(p.key))
			b.WriteByte(':')
			b.WriteString(valueBuilder.String())
		}
		b.WriteByte('}')
		return true
	case KindArray:
		a := v.array
		if a == nil {
			b.WriteString("null")
			return true
		}
		if _, ok := findProp(a.props, "toJSON"); ok {
			return false
		}
		if state.arrays == nil {
			state.arrays = make(map[*Array]bool)
		}
		if state.arrays[a] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.arrays[a] = true
		defer delete(state.arrays, a)
		b.WriteByte('[')
		for i := 0; i < a.length; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			element := a.Get(i)
			if element.kind == KindUndefined || element.kind == KindFunction ||
				!stringifyValueFast(element, b, state) {
				b.WriteString("null")
			}
		}
		b.WriteByte(']')
		return true
	}
	return false
}

func stringifyValue(v Value, key string, b *strings.Builder, state *jsonState) bool {
	if isObjectLike(v) {
		if result, ok := callMember(v, "toJSON", String(key)); ok {
			v = result
		}
	}
	switch v.kind {
	case KindUndefined, KindFunction:
		return false
	case KindNull:
		b.WriteString("null")
		return true
	case KindBoolean:
		if v.num != 0 {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return true
	case KindNumber:
		if math.IsNaN(v.num) || math.IsInf(v.num, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(formatNumberJS(v.num))
		}
		return true
	case KindString:
		b.WriteString(quoteJSONString(v.units))
		return true
	case KindObject:
		o := v.object
		o.syncSlots()
		if o == nil {
			b.WriteString("null")
			return true
		}
		if state.objects == nil {
			state.objects = make(map[*Object]bool)
		}
		if state.objects[o] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.objects[o] = true
		defer delete(state.objects, o)
		b.WriteByte('{')
		first := true
		for _, p := range orderedProps(o.props) {
			if p.value.kind == KindUndefined || p.value.kind == KindFunction {
				continue
			}
			var valueBuilder strings.Builder
			if !stringifyValue(p.value, p.key, &valueBuilder, state) {
				continue
			}
			if !first {
				b.WriteByte(',')
			}
			first = false
			b.WriteString(quoteJSONGoString(p.key))
			b.WriteByte(':')
			b.WriteString(valueBuilder.String())
		}
		b.WriteByte('}')
		return true
	case KindArray:
		a := v.array
		if a == nil {
			b.WriteString("null")
			return true
		}
		if state.arrays == nil {
			state.arrays = make(map[*Array]bool)
		}
		if state.arrays[a] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.arrays[a] = true
		defer delete(state.arrays, a)
		b.WriteByte('[')
		for i := 0; i < a.length; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			element := a.Get(i)
			if element.kind == KindUndefined || element.kind == KindFunction ||
				!stringifyValue(element, strconv.Itoa(i), b, state) {
				b.WriteString("null")
			}
		}
		b.WriteByte(']')
		return true
	}
	return false
}

func quoteJSONGoString(s string) string {
	simple := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e || c == '"' || c == '\\' {
			simple = false
			break
		}
	}
	if simple {
		var b strings.Builder
		b.Grow(len(s) + 2)
		b.WriteByte('"')
		b.WriteString(s)
		b.WriteByte('"')
		return b.String()
	}
	return quoteJSONString(utf16FromGo(s))
}

// quoteJSONString escapes only the characters required by JSON. HTML-sensitive
// characters are deliberately left unescaped, and valid surrogate pairs are
// emitted as their UTF-8 rune while lone surrogates use \u escapes.
func quoteJSONString(units []uint16) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(units); i++ {
		u := units[i]
		switch u {
		case '"':
			b.WriteString(`\"`)
			continue
		case '\\':
			b.WriteString(`\\`)
			continue
		case '\b':
			b.WriteString(`\b`)
			continue
		case '\f':
			b.WriteString(`\f`)
			continue
		case '\n':
			b.WriteString(`\n`)
			continue
		case '\r':
			b.WriteString(`\r`)
			continue
		case '\t':
			b.WriteString(`\t`)
			continue
		}
		if u < 0x20 {
			fmt.Fprintf(&b, `\u%04x`, u)
			continue
		}
		if u >= 0xd800 && u <= 0xdfff {
			if u <= 0xdbff && i+1 < len(units) && isSurrogatePair(u, units[i+1]) {
				b.WriteRune(utf16.DecodeRune(rune(u), rune(units[i+1])))
				i++
				continue
			}
			fmt.Fprintf(&b, `\u%04x`, u)
			continue
		}
		b.WriteRune(rune(u))
	}
	b.WriteByte('"')
	return b.String()
}

// JSONParse implements JSON.parse. Object key order and lone surrogate escape
// sequences are preserved.
func JSONParse(text string) Value {
	p := &jsonParser{src: text}
	p.ws()
	v := p.value()
	p.ws()
	if p.pos != len(p.src) {
		p.syntax("unexpected trailing characters")
	}
	return v
}

// JSONParseValue implements JSON.parse(text, reviver). Without a callable
// reviver it delegates directly to JSONParse. A function reviver is applied
// with the ECMAScript walk: children are visited before their parent, the
// root is visited last with the empty key, and each call receives the holder
// of the property as its this value. Returning undefined deletes a property.
// JSONRoundtripNumber implements JSON.parse(JSON.stringify(v), reviver) for a
// statically detected numeric-increment reviver without materializing the text.
func JSONRoundtripNumber(v Value, delta float64) Value {
	if result, ok := cloneJSONNumber(v, delta, &jsonState{}); ok {
		return result
	}
	return JSONParseNumberReviver(JSONStringify(v), delta)
}

func cloneJSONNumber(v Value, delta float64, state *jsonState) (Value, bool) {
	switch v.kind {
	case KindNull, KindBoolean, KindString:
		return v, true
	case KindNumber:
		if math.IsNaN(v.num) || math.IsInf(v.num, 0) {
			return Null, true
		}
		if delta == 0 {
			return v, true
		}
		result := v.num + delta
		if math.IsNaN(result) || math.IsInf(result, 0) {
			return Null, true
		}
		return Number(result), true
	case KindObject:
		o := v.object
		o.syncSlots()
		if o == nil {
			return Null, true
		}
		if o.hidden != nil || o.isPromise {
			return Undefined, false
		}
		if _, ok := findProp(o.props, "toJSON"); ok {
			return Undefined, false
		}
		if state.objects == nil {
			state.objects = make(map[*Object]bool)
		}
		if state.objects[o] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.objects[o] = true
		defer delete(state.objects, o)
		result := ObjectValue(&Object{props: make([]property, 0, len(o.props))})
		resultProps := &result.Object().props
		for _, p := range orderedProps(o.props) {
			if p.value.kind == KindUndefined || p.value.kind == KindFunction {
				continue
			}
			cloned, ok := cloneJSONNumber(p.value, delta, state)
			if !ok {
				continue
			}
			*resultProps = append(*resultProps, property{key: p.key, value: cloned})
		}
		return result, true
	case KindArray:
		a := v.array
		if a == nil {
			return Null, true
		}
		if _, ok := findProp(a.props, "toJSON"); ok {
			return Undefined, false
		}
		if state.arrays == nil {
			state.arrays = make(map[*Array]bool)
		}
		if state.arrays[a] {
			Throw(TypeError("Converting circular structure to JSON"))
		}
		state.arrays[a] = true
		defer delete(state.arrays, a)
		values := make([]Value, a.length)
		for i := range values {
			element := a.Get(i)
			if element.kind == KindUndefined || element.kind == KindFunction {
				values[i] = Null
				continue
			}
			cloned, ok := cloneJSONNumber(element, delta, state)
			if !ok {
				values[i] = Null
				continue
			}
			values[i] = cloned
		}
		return ArrayFromValues(values), true
	}
	return Undefined, false
}

// JSONParseNumberReviver applies a statically detected numeric-increment
// reviver while parsing, without invoking a JS callback for every property.
func JSONParseNumberReviver(text Value, delta float64) Value {
	p := &jsonParser{src: text.GoString(), numberDelta: delta}
	p.ws()
	value := p.value()
	p.ws()
	if p.pos != len(p.src) {
		p.syntax("unexpected trailing characters")
	}
	return value
}

func incrementJSONNumbers(v Value, delta float64) {
	switch v.kind {
	case KindObject:
		if v.object == nil {
			return
		}
		for i := range v.object.props {
			p := &v.object.props[i]
			if p.value.kind == KindNumber {
				p.value = Number(p.value.num + delta)
			} else {
				incrementJSONNumbers(p.value, delta)
			}
		}
	case KindArray:
		if v.array == nil {
			return
		}
		for i := 0; i < v.array.length; i++ {
			element := v.array.Get(i)
			if element.kind == KindNumber {
				v.array.Set(i, Number(element.num+delta))
			} else {
				incrementJSONNumbers(element, delta)
			}
		}
	}
}

func JSONParseValue(text Value, reviver ...Value) Value {
	parsed := JSONParse(text.GoString())
	fn := Arg(reviver, 0)
	if !callable(fn) {
		return parsed
	}
	holder := NewObject()
	holder.Object().Set(Key(""), parsed)
	internalizeJSONProperty(holder, "", fn)
	return Get(holder, Key(""))
}

// internalizeJSONProperty walks one property of a parsed JSON value, applying
// reviver to the value after all of its children have been visited.
func setMemberString(holder Value, key string, value Value) {
	switch holder.kind {
	case KindObject:
		setProp(&holder.object.props, key, value)
	case KindArray:
		if i, ok := arrayIndex(key); ok {
			holder.array.Set(i, value)
			return
		}
		setProp(&holder.array.props, key, value)
	default:
		Set(holder, Key(key), value)
	}
}

func deleteMemberString(holder Value, key string) {
	switch holder.kind {
	case KindObject:
		deleteProp(&holder.object.props, key)
	case KindArray:
		if i, ok := arrayIndex(key); ok {
			holder.array.Delete(i)
			return
		}
		deleteProp(&holder.array.props, key)
	default:
		Delete(holder, Key(key))
	}
}

func internalizeJSONProperty(holder Value, key string, reviver Value) Value {
	value, _ := getMember(holder, key)
	switch value.kind {
	case KindObject:
		keys := value.object.Keys()
		for _, child := range keys {
			internalizeJSONProperty(value, child.GoString(), reviver)
		}
	case KindArray:
		// Snapshot the present indices so reviver mutations cannot change
		// which original elements are visited.
		indices := make([]int, 0, value.array.length)
		for i := 0; i < value.array.length; i++ {
			if value.array.Has(i) {
				indices = append(indices, i)
			}
		}
		for _, index := range indices {
			internalizeJSONProperty(value, strconv.Itoa(index), reviver)
		}
	}
	replacement := CallValueOn2(reviver, holder, Key(key), value)
	if replacement.IsUndefined() {
		deleteMemberString(holder, key)
		return Undefined
	}
	setMemberString(holder, key, replacement)
	return replacement
}

type jsonParser struct {
	src         string
	pos         int
	numberDelta float64
}

func (p *jsonParser) syntax(what string) {
	Throw(SyntaxError(fmt.Sprintf("Unexpected token in JSON at position %d (%s)", p.pos, what)))
}

func (p *jsonParser) ws() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *jsonParser) peek() byte {
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *jsonParser) expect(c byte) {
	if p.peek() != c {
		p.syntax("expected " + string(c))
	}
	p.pos++
}

func (p *jsonParser) value() Value {
	p.ws()
	switch p.peek() {
	case '{':
		return p.object()
	case '[':
		return p.array()
	case '"':
		return StringFromUTF16(p.string())
	case 't':
		p.literal("true")
		return Bool(true)
	case 'f':
		p.literal("false")
		return Bool(false)
	case 'n':
		p.literal("null")
		return Null
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return p.number()
	default:
		p.syntax("unexpected token")
		return Undefined
	}
}

func (p *jsonParser) literal(word string) {
	if strings.HasPrefix(p.src[p.pos:], word) {
		p.pos += len(word)
		return
	}
	p.syntax("invalid literal")
}

func (p *jsonParser) object() Value {
	p.expect('{')
	o := NewObject()
	p.ws()
	if p.peek() == '}' {
		p.pos++
		return o
	}
	for {
		p.ws()
		if p.peek() != '"' {
			p.syntax("object key must be a string")
		}
		key := utf16ToGo(p.string())
		p.ws()
		p.expect(':')
		value := p.value()
		setProp(&o.Object().props, key, value)
		p.ws()
		switch p.peek() {
		case '}':
			p.pos++
			return o
		case ',':
			p.pos++
		default:
			p.syntax("expected , or }")
		}
	}
}

func (p *jsonParser) array() Value {
	p.expect('[')
	a := newArray()
	p.ws()
	if p.peek() == ']' {
		p.pos++
		return ArrayValue(a)
	}
	for {
		a.Push(p.value())
		p.ws()
		switch p.peek() {
		case ']':
			p.pos++
			return ArrayValue(a)
		case ',':
			p.pos++
		default:
			p.syntax("expected , or ]")
		}
	}
}

func (p *jsonParser) string() []uint16 {
	p.expect('"')
	units := make([]uint16, 0, 16)
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == '"':
			p.pos++
			return units
		case c == '\\':
			p.pos++
			if p.pos >= len(p.src) {
				p.syntax("unterminated escape")
			}
			esc := p.src[p.pos]
			p.pos++
			switch esc {
			case '"', '\\', '/':
				units = append(units, uint16(esc))
			case 'b':
				units = append(units, '\b')
			case 'f':
				units = append(units, '\f')
			case 'n':
				units = append(units, '\n')
			case 'r':
				units = append(units, '\r')
			case 't':
				units = append(units, '\t')
			case 'u':
				first := p.hex4()
				if first >= 0xd800 && first <= 0xdbff && strings.HasPrefix(p.src[p.pos:], `\u`) {
					save := p.pos
					p.pos += 2
					second := p.hex4()
					if second >= 0xdc00 && second <= 0xdfff {
						units = append(units, first, second)
					} else {
						p.pos = save
						units = append(units, first)
					}
				} else {
					units = append(units, first)
				}
			default:
				p.syntax("invalid escape")
			}
		case c < 0x20:
			p.syntax("unescaped control character")
		default:
			if surrogate, size, ok := wtf8SurrogateAt(p.src, p.pos); ok {
				units = append(units, surrogate)
				p.pos += size
				continue
			}
			r, size := utf8.DecodeRuneInString(p.src[p.pos:])
			if r == utf8.RuneError && size == 1 {
				units = append(units, uint16(utf8.RuneError))
				p.pos++
				continue
			}
			if r <= 0xffff {
				units = append(units, uint16(r))
			} else {
				r -= 0x10000
				units = append(units, 0xd800+uint16(r>>10), 0xdc00+uint16(r&0x3ff))
			}
			p.pos += size
		}
	}
	p.syntax("unterminated string")
	return units
}

func (p *jsonParser) hex4() uint16 {
	if p.pos+4 > len(p.src) {
		p.syntax("short unicode escape")
	}
	var value uint16
	for i := 0; i < 4; i++ {
		d := digitValue(p.src[p.pos+i])
		if d < 0 || d > 15 {
			p.syntax("invalid unicode escape")
		}
		value = value*16 + uint16(d)
	}
	p.pos += 4
	return value
}

func (p *jsonParser) number() Value {
	start := p.pos
	if p.peek() == '-' {
		p.pos++
	}
	switch p.peek() {
	case '0':
		p.pos++
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		for p.peek() >= '0' && p.peek() <= '9' {
			p.pos++
		}
	default:
		p.syntax("invalid number")
	}
	if p.peek() == '.' {
		p.pos++
		if p.peek() < '0' || p.peek() > '9' {
			p.syntax("invalid fraction")
		}
		for p.peek() >= '0' && p.peek() <= '9' {
			p.pos++
		}
	}
	if p.peek() == 'e' || p.peek() == 'E' {
		p.pos++
		if p.peek() == '+' || p.peek() == '-' {
			p.pos++
		}
		if p.peek() < '0' || p.peek() > '9' {
			p.syntax("invalid exponent")
		}
		for p.peek() >= '0' && p.peek() <= '9' {
			p.pos++
		}
	}
	text := p.src[start:p.pos]
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		ne, ok := err.(*strconv.NumError)
		if !ok || ne.Err != strconv.ErrRange {
			p.syntax("invalid number")
		}
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return Null
	}
	if p.numberDelta == 0 {
		return Number(n)
	}
	result := n + p.numberDelta
	if math.IsNaN(result) || math.IsInf(result, 0) {
		return Null
	}
	return Number(result)
}
