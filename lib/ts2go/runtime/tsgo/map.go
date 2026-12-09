package tsgo

// Map support. A Map is an ordinary tsgo Object whose ordered entries live in
// private hidden storage, so enumeration, Get, and JSON never observe them.
// Method lookup is dispatched through builtinMember via mapMember; the `size`
// property is resolved in getMember via mapSize.

type mapEntry struct {
	key   Value
	value Value
}

type mapData struct {
	entries []mapEntry
}

// mapIndexOf returns the index of key using SameValueZero semantics (so NaN
// matches NaN), or -1 when absent.
func (m *mapData) mapIndexOf(key Value) int {
	for i, e := range m.entries {
		if mapSameValueZero(e.key, key) {
			return i
		}
	}
	return -1
}

// mapLen returns the number of entries.
func (m *mapData) mapLen() int { return len(m.entries) }

// mapSameValueZero is JavaScript's SameValueZero: strict equality except that
// NaN equals NaN.
func mapSameValueZero(a, b Value) bool {
	if a.kind == KindNumber && b.kind == KindNumber {
		aNaN := isNaNNum(a.num)
		bNaN := isNaNNum(b.num)
		if aNaN || bNaN {
			return aNaN && bNaN
		}
	}
	return StrictEqual(a, b)
}

func isNaNNum(n float64) bool { return n != n }

// mapHiddenKey is the private storage key holding a Map's *mapData.
const mapHiddenKey = "@@ts2go-map"

// NewMap creates a Map. An optional single iterable argument of [key, value]
// pairs seeds the entries.
func NewMap(entries ...Value) Value {
	m := &mapData{}
	if len(entries) == 1 {
		seed := entries[0]
		if arr := seed.Array(); arr != nil {
			for i := 0; i < arr.length; i++ {
				pair := arr.Get(i)
				if p := pair.Array(); p != nil && p.length >= 2 {
					m.entries = append(m.entries, mapEntry{key: p.Get(0), value: p.Get(1)})
				}
			}
		}
	}
	obj := &Object{}
	obj.setHidden(mapHiddenKey, m)
	return ObjectValue(obj)
}

// IsMap reports whether v is a tsgo Map.
func IsMap(v Value) bool {
	if v.kind != KindObject || v.object == nil {
		return false
	}
	_, ok := v.object.hiddenValue(mapHiddenKey)
	return ok
}

// mapMember supplies the Map prototype methods. It returns (Undefined, false)
// for non-Map values and for names that are not Map methods.
func mapMember(v Value, name string) (Value, bool) {
	if !IsMap(v) {
		return Undefined, false
	}
	m, _ := v.object.hiddenValue(mapHiddenKey)
	md := m.(*mapData)
	switch name {
	case "set":
		return Func(func(_ Value, args ...Value) Value {
			key := Arg(args, 0)
			value := Arg(args, 1)
			if i := md.mapIndexOf(key); i >= 0 {
				md.entries[i].value = value
			} else {
				md.entries = append(md.entries, mapEntry{key: key, value: value})
			}
			return v
		}), true
	case "get":
		return Func(func(_ Value, args ...Value) Value {
			if i := md.mapIndexOf(Arg(args, 0)); i >= 0 {
				return md.entries[i].value
			}
			return Undefined
		}), true
	case "has":
		return Func(func(_ Value, args ...Value) Value {
			return Bool(md.mapIndexOf(Arg(args, 0)) >= 0)
		}), true
	case "delete":
		return Func(func(_ Value, args ...Value) Value {
			if i := md.mapIndexOf(Arg(args, 0)); i >= 0 {
				md.entries = append(md.entries[:i], md.entries[i+1:]...)
				return Bool(true)
			}
			return Bool(false)
		}), true
	case "clear":
		return Func(func(_ Value, _ ...Value) Value {
			md.entries = nil
			return Undefined
		}), true
	case "keys":
		return Func(func(_ Value, _ ...Value) Value {
			return mapIteratorValues(md, false)
		}), true
	case "values":
		return Func(func(_ Value, _ ...Value) Value {
			return mapIteratorValues(md, true)
		}), true
	case "entries":
		return Func(func(_ Value, _ ...Value) Value {
			out := NewArray()
			for _, e := range md.entries {
				out = arrayAppend(out, NewArray(e.key, e.value))
			}
			return out
		}), true
	case "forEach":
		return Func(func(_ Value, args ...Value) Value {
			fn := Arg(args, 0)
			thisArg := Arg(args, 1)
			for _, e := range md.entries {
				CallValueOn(fn, thisArg, e.value, e.key, v)
			}
			return Undefined
		}), true
	}
	return Undefined, false
}

// arrayAppend appends a value to an array value and returns it.
func arrayAppend(arr Value, value Value) Value {
	a := arr.array
	if a == nil {
		return arr
	}
	a.items = append(a.items, value)
	a.length = len(a.items)
	return arr
}

func mapIteratorValues(md *mapData, values bool) Value {
	out := NewArray()
	for _, e := range md.entries {
		if values {
			out = arrayAppend(out, e.value)
		} else {
			out = arrayAppend(out, e.key)
		}
	}
	return out
}
// --- Set -------------------------------------------------------------------

type setData struct {
	items []Value
}

const setHiddenKey = "@@ts2go-set"

func (s *setData) setIndexOf(v Value) int {
	for i, it := range s.items {
		if mapSameValueZero(it, v) {
			return i
		}
	}
	return -1
}

func (s *setData) setLen() int { return len(s.items) }

// NewSet creates a Set seeded from an optional iterable of values.
func NewSet(values ...Value) Value {
	s := &setData{}
	if len(values) == 1 {
		if arr := values[0].Array(); arr != nil {
			for i := 0; i < arr.length; i++ {
				s.items = append(s.items, arr.Get(i))
			}
		}
	}
	obj := &Object{}
	obj.setHidden(setHiddenKey, s)
	return ObjectValue(obj)
}

func setMember(v Value, name string) (Value, bool) {
	if v.kind != KindObject || v.object == nil {
		return Undefined, false
	}
	raw, ok := v.object.hiddenValue(setHiddenKey)
	if !ok {
		return Undefined, false
	}
	sd := raw.(*setData)
	switch name {
	case "add":
		return Func(func(_ Value, args ...Value) Value {
			val := Arg(args, 0)
			if sd.setIndexOf(val) < 0 {
				sd.items = append(sd.items, val)
			}
			return v
		}), true
	case "has":
		return Func(func(_ Value, args ...Value) Value {
			return Bool(sd.setIndexOf(Arg(args, 0)) >= 0)
		}), true
	case "delete":
		return Func(func(_ Value, args ...Value) Value {
			if i := sd.setIndexOf(Arg(args, 0)); i >= 0 {
				sd.items = append(sd.items[:i], sd.items[i+1:]...)
				return Bool(true)
			}
			return Bool(false)
		}), true
	case "clear":
		return Func(func(_ Value, _ ...Value) Value {
			sd.items = nil
			return Undefined
		}), true
	case "values", "keys", "entries":
		return Func(func(_ Value, _ ...Value) Value {
			out := NewArray()
			for _, it := range sd.items {
				out = arrayAppend(out, it)
			}
			return out
		}), true
	case "forEach":
		return Func(func(_ Value, args ...Value) Value {
			fn := Arg(args, 0)
			for _, it := range sd.items {
				CallValueOn(fn, Arg(args, 1), it, it, v)
			}
			return Undefined
		}), true
	}
	return Undefined, false
}

// --- WeakMap ----------------------------------------------------------------

type weakMapData struct {
	keys   []Value
	values []Value
}

const weakMapHiddenKey = "@@ts2go-weakmap"

func wmIndexOf(md *weakMapData, key Value) int {
	for i, k := range md.keys {
		if mapSameValueZero(k, key) {
			return i
		}
	}
	return -1
}

// NewWeakMap creates a WeakMap seeded from an optional array of [key, value] pairs.
func NewWeakMap(entries ...Value) Value {
	md := &weakMapData{}
	if len(entries) == 1 {
		if arr := entries[0].Array(); arr != nil {
			for i := 0; i < arr.length; i++ {
				pair := arr.Get(i)
				if p := pair.Array(); p != nil && p.length >= 2 {
					md.keys = append(md.keys, p.Get(0))
					md.values = append(md.values, p.Get(1))
				}
			}
		}
	}
	obj := &Object{}
	obj.setHidden(weakMapHiddenKey, md)
	return ObjectValue(obj)
}

func weakMapMember(v Value, name string) (Value, bool) {
	if v.kind != KindObject || v.object == nil {
		return Undefined, false
	}
	raw, ok := v.object.hiddenValue(weakMapHiddenKey)
	if !ok {
		return Undefined, false
	}
	md := raw.(*weakMapData)
	switch name {
	case "set":
		return Func(func(_ Value, args ...Value) Value {
			key := Arg(args, 0)
			value := Arg(args, 1)
			if i := wmIndexOf(md, key); i >= 0 {
				md.values[i] = value
			} else {
				md.keys = append(md.keys, key)
				md.values = append(md.values, value)
			}
			return v
		}), true
	case "get":
		return Func(func(_ Value, args ...Value) Value {
			if i := wmIndexOf(md, Arg(args, 0)); i >= 0 {
				return md.values[i]
			}
			return Undefined
		}), true
	case "has":
		return Func(func(_ Value, args ...Value) Value {
			return Bool(wmIndexOf(md, Arg(args, 0)) >= 0)
		}), true
	case "delete":
		return Func(func(_ Value, args ...Value) Value {
			if i := wmIndexOf(md, Arg(args, 0)); i >= 0 {
				md.keys = append(md.keys[:i], md.keys[i+1:]...)
				md.values = append(md.values[:i], md.values[i+1:]...)
				return Bool(true)
			}
			return Bool(false)
		}), true
	}
	return Undefined, false
}
