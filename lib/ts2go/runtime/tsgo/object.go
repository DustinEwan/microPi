package tsgo

import (
	"math"
	"reflect"
	"sort"
	"strconv"
)

type property struct {
	key   string
	value Value
}

// Object is an ordered JavaScript object. Property enumeration follows the
// ECMAScript order: canonical integer keys ascending, then remaining string
// keys in insertion order.
type Object struct {
	props []property
	// hidden holds private runtime state and prototype-like members. It is
	// deliberately outside props so enumeration and JSON never see it.
	hidden      map[string]any
	numbers     []float64
	slotKeys    []string
	dirty       []bool
	promiseData promiseData
	isPromise   bool

	// fastPromise marks a numerically specialized pending promise. Its
	// waiters observe only numeric fulfillment (or a rejection reason).
	fastPromise   bool
	fastState     promiseState
	fastNum       float64
	fastReason    Value
	fastInput     float64
	fastCB1       func(float64) float64
	fastCB2       func(float64) float64
	fastScheduled bool
	fastWaiter    func(promiseState, float64, Value)
	fastWaiters   []func(promiseState, float64, Value)
}

// syncSlots materializes fast numeric slots into ordinary enumerable
// properties. It is called only on generic property/enumeration access.
func (o *Object) syncSlots() {
	if o == nil {
		return
	}
	for i, isDirty := range o.dirty {
		if !isDirty || i >= len(o.slotKeys) || o.slotKeys[i] == "" {
			continue
		}
		setProp(&o.props, o.slotKeys[i], Number(o.numbers[i]))
		o.dirty[i] = false
	}
}

// Array is JavaScript array storage. Dense indices live in a slice; very
// large sparse indices live in a map. Holes are represented by the zero Value
// (undefined), and length is tracked separately so trailing holes are visible.
type Array struct {
	length int
	items  []Value
	sparse map[int]Value
	props  []property
	// chars is a compact representation for arrays produced by split("").
	chars []uint16
}

func (a *Array) materializeChars() {
	if a == nil || a.chars == nil {
		return
	}
	a.items = make([]Value, len(a.chars))
	for i, unit := range a.chars {
		a.items[i] = CharString(unit)
	}
	a.chars = nil
}

const maxDenseArrayIndex = 1 << 20

// NewObject creates an empty object value.
func NewObject() Value {
	return ObjectValue(&Object{})
}

// SpreadObjectInto copies the enumerable own properties of source into target,
// mirroring the object spread semantics of {...source}. Non-object sources
// (undefined, null, primitives) contribute nothing. Returns target.
func SpreadObjectInto(target, source Value) Value {
	t := target.Object()
	if t == nil {
		return target
	}
	t.syncSlots()
	switch source.kind {
	case KindObject:
		src := source.object
		src.syncSlots()
		for _, p := range orderedProps(src.props) {
			setProp(&t.props, p.key, p.value)
		}
	case KindArray:
		src := source.array
		for i := 0; i < src.length; i++ {
			setProp(&t.props, strconv.Itoa(i), src.Get(i))
		}
	}
	return target
}

// ObjectRest returns a new object containing every enumerable own property of
// source except the keys named by exclude, mirroring object rest destructuring
// (const {a, ...rest} = source). Non-object sources yield an empty object.
func ObjectRest(source Value, exclude ...Value) Value {
	result := NewObject()
	t := result.Object()
	src := source.Object()
	if src == nil || t == nil {
		return result
	}
	src.syncSlots()
	t.syncSlots()
	skip := make(map[string]bool, len(exclude))
	for _, e := range exclude {
		skip[propertyKey(e)] = true
	}
	for _, p := range orderedProps(src.props) {
		if !skip[p.key] {
			setProp(&t.props, p.key, p.value)
		}
	}
	return result
}

// ObjectFromEntries implements Object.fromEntries: it builds a new object from
// an iterable of [key, value] pairs, mirroring the ECMAScript static. Arrays of
// pairs are the common shape (Object.entries(...).sort(...)); non-pair entries
// are skipped. Maps are accepted as well.
func ObjectFromEntries(args ...Value) Value {
	result := NewObject()
	t := result.Object()
	if t == nil || len(args) == 0 {
		return result
	}
	entries := args[0]
	if entries.kind != KindArray {
		return result
	}
	for i := 0; i < entries.array.Len(); i++ {
		pair := entries.array.Get(i)
		if pair.kind == KindArray && pair.array.Len() >= 2 {
			t.Set(pair.array.Get(0), pair.array.Get(1))
		}
	}
	return result
}

// ObjectEntries implements Object.entries: it returns an array of
// [key, value] pairs for every enumerable own property of the source object.
// Non-object sources yield an empty array.
func ObjectEntries(args ...Value) Value {
	pairs := NewArray()
	if len(args) == 0 {
		return pairs
	}
	src := args[0].Object()
	if src == nil {
		return pairs
	}
	src.syncSlots()
	for _, p := range orderedProps(src.props) {
		pairs.array.Push(NewArray(String(p.key), p.value))
	}
	return pairs
}

// ObjectKeys implements Object.keys: it returns an array of the enumerable own
// property names of the source object.
func ObjectKeys(args ...Value) Value {
	keys := NewArray()
	if len(args) == 0 {
		return keys
	}
	src := args[0].Object()
	if src == nil {
		return keys
	}
	for _, k := range src.Keys() {
		keys.array.Push(k)
	}
	return keys
}

// ObjectValues implements Object.values: it returns an array of the enumerable
// own property values of the source object.
func ObjectValues(args ...Value) Value {
	values := NewArray()
	if len(args) == 0 {
		return values
	}
	src := args[0].Object()
	if src == nil {
		return values
	}
	src.syncSlots()
	for _, p := range orderedProps(src.props) {
		values.array.Push(p.value)
	}
	return values
}

// ObjectHasOwn implements Object.hasOwn(target, key): whether the target
// carries the key as its own property, with no prototype lookup. Node throws a
// TypeError on a nullish target; a missing target answers false here, as the
// generated extensions only probe real objects.
func ObjectHasOwn(args ...Value) Value {
	if len(args) < 2 {
		return Bool(false)
	}
	_, ok := getOwnMember(args[0], propertyKey(args[1]))
	return Bool(ok)
}

// NewArray creates an array with the given elements. Undefined elements are
// stored as holes; in either case reading or serializing them yields undefined.
func NewArray(elements ...Value) Value {
	a := newArray()
	a.length = len(elements)
	a.items = append(a.items, elements...)
	return ArrayValue(a)
}

func newArray() *Array {
	return &Array{}
}

// ArrayFromValues creates an array that owns values without copying it.
func ArrayFromValues(values []Value) Value {
	a := newArray()
	a.length = len(values)
	a.items = values
	return ArrayValue(a)
}

// NewArrayValue creates a raw array instance for statically typed emitted code.
func NewArrayValue() *Array {
	return newArray()
}

// LengthNum returns the array length as a JS number.
func (a *Array) LengthNum() float64 {
	if a == nil {
		return 0
	}
	return float64(a.length)
}

// GetNum reads a numeric index, falling back to ordinary property semantics
// for non-canonical indices.
func (a *Array) GetNum(index float64) Value {
	if a == nil {
		return Undefined
	}
	if i, ok := numericIndex(index); ok {
		return a.Get(i)
	}
	return Get(ArrayValue(a), Number(index))
}

// SetNum writes a numeric index and returns the assigned value.
// CharsLengthNum returns the length of a split-char array's joined form.
func (a *Array) CharsLengthNum() float64 {
	if a == nil {
		return 0
	}
	if a.chars != nil {
		return float64(len(a.chars))
	}
	return float64(len(a.JoinString(Literal("")).units))
}

// PushNum appends a numeric value directly, returning the assigned value.
func (a *Array) PushNum(value float64) float64 {
	if a == nil {
		return value
	}
	a.materializeChars()
	if len(a.items) == a.length && a.sparse == nil {
		a.items = append(a.items, Number(value))
		a.length = len(a.items)
		return value
	}
	Set(ArrayValue(a), Number(float64(a.length)), Number(value))
	return value
}

func (a *Array) GetNumFloat(index float64) float64 {
	if a == nil {
		return 0
	}
	i := int(index)
	if i >= 0 && float64(i) == index && i < len(a.items) && a.sparse == nil && a.chars == nil {
		v := a.items[i]
		if v.kind == KindNumber {
			return v.num
		}
		return Num(v)
	}
	if i, ok := numericIndex(index); ok {
		v := a.Get(i)
		if v.kind == KindNumber {
			return v.num
		}
		return Num(v)
	}
	return Num(Get(ArrayValue(a), Number(index)))
}

func (a *Array) SetNumFloat(index, value float64) float64 {
	if a == nil {
		return value
	}
	i := int(index)
	if i >= 0 && float64(i) == index && i < len(a.items) && a.sparse == nil && a.chars == nil {
		a.items[i] = Number(value)
		return value
	}
	if i, ok := numericIndex(index); ok {
		a.Set(i, Number(value))
		return value
	}
	Set(ArrayValue(a), Number(index), Number(value))
	return value
}

func (a *Array) SetNum(index float64, value Value) Value {
	if a == nil {
		return value
	}
	if i, ok := numericIndex(index); ok {
		a.Set(i, value)
		return value
	}
	return Set(ArrayValue(a), Number(index), value)
}

// Get returns target[key]. Missing properties and out-of-range indices read as
// undefined. String indices count UTF-16 code units.
func Get(target, key Value) Value {
	v, _ := getMember(target, propertyKey(key))
	return v
}

// Set assigns target[key] = val and returns val. Assigning a numeric array
// index extends the array's length when necessary.
func Set(target, key, val Value) Value {
	k := propertyKey(key)
	switch target.kind {
	case KindObject:
		target.object.Set(String(k), val)
	case KindArray:
		setArrayMember(target.array, k, val)
	case KindFunction:
		setProp(&target.function.props, k, val)
	}
	return val
}

// Delete removes target[key] and reports whether the property was deleted.
// Array length is not deletable; deleting an element leaves a hole.
func Delete(target, key Value) bool {
	k := propertyKey(key)
	switch target.kind {
	case KindObject:
		return target.object.Delete(String(k))
	case KindArray:
		return deleteArrayMember(target.array, k)
	case KindFunction:
		return deleteProp(&target.function.props, k)
	default:
		return true
	}
}

// Length returns the JavaScript length of arrays and strings, or the numeric
// "length" property of other object-like values.
func Length(v Value) int {
	switch v.kind {
	case KindString:
		return len(v.units)
	case KindArray:
		return v.array.length
	case KindObject, KindFunction:
		if member, ok := getMember(v, "length"); ok {
			n := member.ToInt32()
			if n < 0 {
				return 0
			}
			return int(n)
		}
	}
	return 0
}

func propertyKey(v Value) string {
	return v.ToStringValue().GoString()
}

func findProp(props []property, key string) (Value, bool) {
	for i := range props {
		if props[i].key == key {
			return props[i].value, true
		}
	}
	return Undefined, false
}

func setProp(props *[]property, key string, value Value) {
	for i := range *props {
		if (*props)[i].key == key {
			(*props)[i].value = value
			return
		}
	}
	*props = append(*props, property{key: key, value: value})
}

func deleteProp(props *[]property, key string) bool {
	for i := range *props {
		if (*props)[i].key == key {
			*props = append((*props)[:i], (*props)[i+1:]...)
			return true
		}
	}
	return false
}

// Get returns an own property of the object.
func (o *Object) Get(key Value) Value {
	if o == nil {
		return Undefined
	}
	o.syncSlots()
	v, _ := findProp(o.props, propertyKey(key))
	return v
}

// Set assigns an own property, preserving the insertion position on updates.
func (o *Object) Set(key Value, value Value) Value {
	if o != nil {
		k := propertyKey(key)
		for i, slotKey := range o.slotKeys {
			if slotKey == k && i < len(o.numbers) {
				o.numbers[i] = Num(value)
				if i < len(o.dirty) {
					o.dirty[i] = false
				}
			}
		}
		setProp(&o.props, k, value)
	}
	return value
}

// Delete removes an own property.
func (o *Object) Delete(key Value) bool {
	if o == nil {
		return true
	}
	k := propertyKey(key)
	for i, slotKey := range o.slotKeys {
		if slotKey == k {
			o.slotKeys[i] = ""
			if i < len(o.dirty) {
				o.dirty[i] = false
			}
		}
	}
	return deleteProp(&o.props, k)
}

// Keys returns own enumerable keys in JavaScript property order.
func (o *Object) Keys() []Value {
	if o == nil {
		return nil
	}
	o.syncSlots()
	keys := make([]Value, 0, len(o.props))
	for _, p := range orderedProps(o.props) {
		keys = append(keys, String(p.key))
	}
	return keys
}

// Len returns the number of own properties.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	o.syncSlots()
	return len(o.props)
}

// setHidden stores private runtime state. Hidden entries are only reachable
// through explicit member lookup; they are never enumerated or serialized.
func (o *Object) setHidden(key string, value any) {
	if o == nil {
		return
	}
	if o.hidden == nil {
		o.hidden = make(map[string]any)
	}
	o.hidden[key] = value
}

// hiddenValue returns private runtime state stored under key.
func (o *Object) hiddenValue(key string) (any, bool) {
	if o == nil || o.hidden == nil {
		return nil, false
	}
	value, ok := o.hidden[key]
	return value, ok
}

// hiddenMember returns a prototype-like member stored privately on o.
func (o *Object) hiddenMember(key string) (Value, bool) {
	raw, ok := o.hiddenValue(key)
	if !ok {
		return Undefined, false
	}
	value, ok := raw.(Value)
	return value, ok
}

// Len returns the array length, including trailing holes.
func (a *Array) Len() int {
	if a == nil {
		return 0
	}
	return a.length
}

// Get reads the element at i. Negative and out-of-range indices are undefined.
func (a *Array) Get(i int) Value {
	if a == nil || i < 0 || i >= a.length {
		return Undefined
	}
	if a.chars != nil && i >= 0 && i < len(a.chars) {
		return CharString(a.chars[i])
	}
	if i < len(a.items) {
		return a.items[i]
	}
	return a.sparse[i]
}

// Set writes the element at i, extending the array when needed. Assigning
// undefined creates a hole.
func (a *Array) Set(i int, v Value) {
	if a == nil || i < 0 {
		return
	}
	if v.IsUndefined() {
		a.Delete(i)
		return
	}
	a.materializeChars()
	if i < maxDenseArrayIndex {
		if i >= len(a.items) {
			a.items = append(a.items, make([]Value, i+1-len(a.items))...)
		}
		a.items[i] = v
	} else {
		if a.sparse == nil {
			a.sparse = make(map[int]Value)
		}
		a.sparse[i] = v
	}
	if i >= a.length {
		a.length = i + 1
	}
}

// Has reports whether i is present (that is, not a hole).
func (a *Array) Has(i int) bool {
	if a == nil || i < 0 || i >= a.length {
		return false
	}
	if a.chars != nil {
		return i >= 0 && i < len(a.chars)
	}
	if i < len(a.items) {
		return !a.items[i].IsUndefined()
	}
	v, ok := a.sparse[i]
	return ok && !v.IsUndefined()
}

// Delete removes the element at i, leaving a hole without changing length.
func (a *Array) Delete(i int) bool {
	if a == nil || i < 0 || i >= a.length {
		return false
	}
	a.materializeChars()
	if i < len(a.items) {
		v := a.items[i]
		a.items[i] = Value{}
		return !v.IsUndefined()
	}
	v, ok := a.sparse[i]
	delete(a.sparse, i)
	return ok && !v.IsUndefined()
}

// SetLength changes the array length, dropping elements at or beyond n.
func (a *Array) SetLength(n int) {
	if a == nil {
		return
	}
	if n < 0 || n > 4294967295 {
		Throw(RangeError("Invalid array length"))
	}
	if a.chars != nil && n != len(a.chars) {
		a.materializeChars()
	}
	if n < len(a.items) {
		for i := n; i < len(a.items); i++ {
			a.items[i] = Value{}
		}
		a.items = a.items[:n]
	}
	for i := range a.sparse {
		if i >= n {
			delete(a.sparse, i)
		}
	}
	a.length = n
}

// Push appends values and returns the new length.
func (a *Array) Push(values ...Value) int {
	if a == nil {
		return 0
	}
	for _, v := range values {
		a.Set(a.length, v)
	}
	return a.length
}

// Pop removes and returns the last element.
func (a *Array) Pop() Value {
	if a == nil || a.length == 0 {
		return Undefined
	}
	i := a.length - 1
	v := a.Get(i)
	a.Delete(i)
	a.SetLength(i)
	return v
}

// Keys returns the present indices in ascending order.
func (a *Array) Keys() []Value {
	if a == nil {
		return nil
	}
	keys := make([]Value, 0, min(a.length, len(a.items)+len(a.sparse)))
	for i := 0; i < a.length; i++ {
		if a.Has(i) {
			keys = append(keys, Number(float64(i)))
		}
	}
	return keys
}

func setArrayMember(a *Array, key string, val Value) {
	if a == nil {
		return
	}
	if i, ok := arrayIndex(key); ok {
		a.Set(i, val)
		return
	}
	if key == "length" {
		n := val.ToNumber()
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || math.Trunc(n) != n || n > 4294967295 {
			Throw(RangeError("Invalid array length"))
		}
		a.SetLength(int(n))
		return
	}
	setProp(&a.props, key, val)
}

func deleteArrayMember(a *Array, key string) bool {
	if a == nil {
		return true
	}
	if i, ok := arrayIndex(key); ok {
		return a.Delete(i)
	}
	if key == "length" {
		return false
	}
	return deleteProp(&a.props, key)
}

// arrayIndex recognizes canonical array-index property keys (0 through
// 2^32-2). Keys such as "01" or "-1" are ordinary string properties.
func arrayIndex(s string) (int, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	var n uint64
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + uint64(s[i]-'0')
		if n > 4294967294 {
			return 0, false
		}
	}
	return int(n), true
}

func orderedProps(props []property) []property {
	hasNumeric := false
	for _, p := range props {
		if _, ok := arrayIndex(p.key); ok {
			hasNumeric = true
			break
		}
	}
	if !hasNumeric {
		return props
	}
	type indexed struct {
		index int
		prop  property
	}
	numeric := make([]indexed, 0, len(props))
	others := make([]property, 0, len(props))
	for _, p := range props {
		if i, ok := arrayIndex(p.key); ok {
			numeric = append(numeric, indexed{index: i, prop: p})
		} else {
			others = append(others, p)
		}
	}
	sort.SliceStable(numeric, func(i, j int) bool { return numeric[i].index < numeric[j].index })
	out := make([]property, 0, len(props))
	for _, p := range numeric {
		out = append(out, p.prop)
	}
	return append(out, others...)
}

func getMember(v Value, key string) (Value, bool) {
	switch v.kind {
	case KindString:
		return getStringMember(v.units, key)
	case KindFastChain:
		ensurePromiseMethods()
		switch key {
		case "then":
			return promiseThenMethod, true
		case "catch":
			return promiseCatchMethod, true
		case "finally":
			return promiseFinallyMethod, true
		}
	case KindObject:
		v.object.syncSlots()
		if p, ok := findProp(v.object.props, key); ok {
			return p, true
		}
		if v.object.isPromise {
			ensurePromiseMethods()
			switch key {
			case "then":
				return promiseThenMethod, true
			case "catch":
				return promiseCatchMethod, true
			case "finally":
				return promiseFinallyMethod, true
			}
		}
		if raw, ok := v.object.hiddenValue(mapHiddenKey); ok && key == "size" {
			return Number(float64(raw.(*mapData).mapLen())), true
		}
		if raw, ok := v.object.hiddenValue(setHiddenKey); ok && key == "size" {
			return Number(float64(raw.(*setData).setLen())), true
		}
		if p, ok := v.object.hiddenMember(key); ok {
			return p, true
		}
	case KindArray:
		if i, ok := arrayIndex(key); ok {
			return v.array.Get(i), true
		}
		if key == "length" {
			return Number(float64(v.array.length)), true
		}
		if p, ok := findProp(v.array.props, key); ok {
			return p, true
		}
	case KindFunction:
		if p, ok := findProp(v.function.props, key); ok {
			return p, true
		}
		if key == "length" {
			return Number(0), true
		}
	}
	if m, ok := builtinMember(v, key); ok {
		return m, true
	}
	return Undefined, false
}

func getStringMember(units []uint16, key string) (Value, bool) {
	if key == "length" {
		return Number(float64(len(units))), true
	}
	if i, ok := arrayIndex(key); ok {
		if i < len(units) {
			return StringFromUTF16([]uint16{units[i]}), true
		}
		return Undefined, true
	}
	if m, ok := builtinMember(StringFromUTF16(units), key); ok {
		return m, true
	}
	return Undefined, false
}

func callMember(v Value, name string, args ...Value) (Value, bool) {
	m, ok := getMember(v, name)
	if !ok || m.kind != KindFunction {
		return Undefined, false
	}
	return CallValueOn(m, v, args...), true
}

const (
	hintDefault = iota
	hintString
	hintNumber
)

func toPrimitive(v Value, hint int) Value {
	if !isObjectLike(v) {
		return v
	}
	names := [2]string{"valueOf", "toString"}
	if hint == hintString {
		names[0], names[1] = names[1], names[0]
	}
	for _, name := range names {
		if result, ok := callMember(v, name); ok && !isObjectLike(result) {
			return result
		}
	}
	Throw(TypeError("cannot convert object to primitive value"))
	return Undefined
}

// parseIntLength converts a length value using ToUint32, rejecting invalid
// array lengths. It is shared by array builtins.
func parseIntLength(v Value) int {
	n := v.ToNumber()
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || math.Trunc(n) != n {
		return 0
	}
	u := floatToUint32(n)
	return int(u)
}

func parseIntegerString(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

// InstanceOf implements the JavaScript `instanceof` operator. ts2go has no
// prototype chain: class instances are plain objects that carry a hidden
// "constructor" reference stamped by the emitted constructor, pointing at the
// class's value object. InstanceOf walks that reference chain so that
// `x instanceof C` is true for instances of C and of any subclass whose
// constructor stamps C as its prototype's constructor.
func InstanceOf(left, right Value) Value {
	if left.kind != KindObject || left.object == nil {
		return Bool(false)
	}
	if right.kind == KindUndefined || right.kind == KindNull {
		return Bool(false)
	}
	// `x instanceof Error` matches any object stamped with the hidden error
	// marker; the built-in error constructors have no prototype chain.
	if right.kind == KindFunction && right.function != nil && right.function.call != nil && reflect.ValueOf(right.function.call).Pointer() == reflect.ValueOf(isErrorCtor).Pointer() {
		if marked, ok := left.object.hidden[hiddenError]; ok && marked == true {
			return Bool(true)
		}
		return Bool(false)
	}
	cur := left.object.hidden[hiddenConstructor]
	for depth := 0; cur != nil && depth < 64; depth++ {
		if v, ok := cur.(Value); ok && StrictEqual(v, right) {
			return Bool(true)
		}
		// A constructor's own prototype is not reachable as an object here;
		// single-level class membership is the supported case.
		break
	}
	return Bool(false)
}

// In implements the JavaScript `in` operator. It reports whether the key
// (left) is present in the object (right). ts2go has no prototype chain, so
// this checks own properties, array indices, and built-in members only.
func In(left, right Value) Value {
	switch right.kind {
	case KindObject, KindArray, KindFunction:
	default:
		return Bool(false)
	}
	key := propertyKey(left)
	// An out-of-range numeric index is not an array member, even though
	// property access on it yields undefined.
	if right.kind == KindArray {
		if i, ok := arrayIndex(key); ok {
			return Bool(i >= 0 && i < right.array.length)
		}
	}
	_, ok := getMember(right, key)
	return Bool(ok)
}

// SetConstructor stamps a class instance with the value object of its class so
// that InstanceOf can resolve `instanceof` membership. The emitted class
// constructor calls this on the freshly created `this`.
func SetConstructor(this Value, ctor Value) {
	if this.kind == KindObject && this.object != nil {
		this.object.setHidden(hiddenConstructor, ctor)
	}
}

// hiddenConstructor is the hidden-property key used to stamp class instances
// with their constructor value so `instanceof` can resolve membership.
const hiddenConstructor = "\x00constructor"

// hiddenError marks objects produced by the built-in error constructors so
// `instanceof Error` recognises them even though ts2go errors have no prototype
// chain.
const hiddenError = "\x00error"
