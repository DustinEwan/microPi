package tsgo

import (
	"math"
	"sync"
)

// Promise support is built directly on the deterministic microtask queue.
// Promises are ordinary tsgo Objects whose settlement state lives in private
// object storage, so it never appears in enumeration, Get, or JSON.

type promiseState uint8

const (
	promisePending promiseState = iota
	promiseFulfilled
	promiseRejected
)

// promiseReaction is one queued .then observer and the promise it settles.
type promiseReaction struct {
	onFulfilled Value
	onRejected  Value
	result      Value
	data        *promiseData
	all         *promiseAllState
	index       int
	numeric     func(float64) float64
	numericMode bool
}

type promiseAllState struct {
	results   []Value
	remaining int
	data      *promiseData
	settled   bool
}

func attachReaction(data *promiseData, reaction promiseReaction) {
	if data.state != promisePending {
		queuePromiseReaction(data.state, reaction, data.value)
		return
	}
	if !data.hasReaction {
		data.firstReaction = reaction
		data.hasReaction = true
		return
	}
	data.reactions = append(data.reactions, reaction)
}

func settlePromiseAll(state *promiseAllState, index int, reactionState promiseState, value Value) {
	if state.settled {
		return
	}
	if reactionState == promiseRejected {
		state.settled = true
		settlePromise(state.data, promiseRejected, value)
		return
	}
	state.results[index] = value
	state.remaining--
	if state.remaining == 0 {
		state.settled = true
		settlePromise(state.data, promiseFulfilled, NewArray(state.results...))
	}
}

func settleReactionValue(reaction promiseReaction, state promiseState, value Value) {
	if state == promiseRejected || !isThenable(value) {
		settlePromise(reaction.data, state, value)
		return
	}
	resolve, _ := promiseResolvers(reaction.result, reaction.data)
	_ = resolve(value)
}

func isThenable(v Value) bool {
	if v.kind != KindObject && v.kind != KindFunction && v.kind != KindFastChain {
		return false
	}
	return callable(Get(v, Key("then")))
}

type promiseData struct {
	state         promiseState
	value         Value
	firstReaction promiseReaction
	hasReaction   bool
	reactions     []promiseReaction
	handled       bool
	reported      bool
}

// Promise prototype methods are shared, so each promise only needs its state.
var (
	promiseMethodsOnce   sync.Once
	promiseThenMethod    Value
	promiseCatchMethod   Value
	promiseFinallyMethod Value
)

func ensurePromiseMethods() {
	promiseMethodsOnce.Do(func() {
		promiseThenMethod = Func(func(this Value, args ...Value) Value {
			return PromiseThen(this, Arg(args, 0), Arg(args, 1))
		})
		promiseCatchMethod = Func(func(this Value, args ...Value) Value {
			return PromiseCatch(this, Arg(args, 0))
		})
		promiseFinallyMethod = Func(func(this Value, args ...Value) Value {
			return PromiseFinally(this, Arg(args, 0))
		})
	})
}

// pendingRejections holds rejected promises awaiting the end-of-drain check.
// Entries stay here until ResetMicrotasks so a handler attached in a later
// task can still flip handled, and so a reported rejection is never printed
// twice. reportUnhandledRejections is only called after the queue is empty.
var pendingRejections []*promiseData

// PromiseResolve implements Promise.resolve(v). A promise of this runtime is
// returned unchanged. Other values use the shared thenable resolution
// procedure, so callable thenables settle in a later FIFO microtask while
// plain values produce an already-fulfilled promise.
func PromiseResolve(v Value) Value {
	if isFastPromise(v) || promiseDataOf(v) != nil {
		return v
	}
	promise, data := newPromise()
	if !isThenable(v) {
		settlePromise(data, promiseFulfilled, v)
		return promise
	}
	settleResolve, settleReject := promiseSettlers(data)
	assimilateWithSelf(v, promise, settleResolve, settleReject)
	return promise
}

// PromiseReject implements Promise.reject(reason).
// PromiseResolveNum settles a promise with a statically numeric value.
func PromiseResolveNum(n float64) Value {
	promise, data := newPromise()
	settlePromise(data, promiseFulfilled, Number(n))
	return promise
}

func PromiseReject(reason Value) Value {
	promise, data := newPromise()
	settlePromise(data, promiseRejected, reason)
	return promise
}

// PromiseResolveFunc and PromiseRejectFunc adapt the Promise constructors to
// the func(...Value) Value shape used by Native and emitted code.
func PromiseResolveFunc(args ...Value) Value { return PromiseResolve(Arg(args, 0)) }

func PromiseRejectFunc(args ...Value) Value { return PromiseReject(Arg(args, 0)) }

// NewPromise implements new Promise(executor). The executor is invoked
// synchronously with (resolve, reject); resolve assimilates its argument
// (thenables settle in a later microtask), and a throw inside the executor
// rejects the promise with the thrown value.
func NewPromise(executor Value) Value {
	if executor.kind != KindFunction || executor.function == nil || executor.function.call == nil {
		Throw(TypeError("Promise executor is not a function"))
	}
	promise, data := newPromise()
	resolveFn := Func(func(_ Value, args ...Value) Value {
		settleResolve, settleReject := promiseSettlers(data)
		assimilateWithSelf(Arg(args, 0), promise, settleResolve, settleReject)
		return Undefined
	})
	rejectFn := Func(func(_ Value, args ...Value) Value {
		settlePromise(data, promiseRejected, Arg(args, 0))
		return Undefined
	})
	TryCatch(
		func() { CallValueOn(executor, Undefined, resolveFn, rejectFn) },
		func(v Value) { settlePromise(data, promiseRejected, v) },
	)
	return promise
}

// PromiseThen implements Promise.prototype.then. Both callbacks are optional;
// when a rejection callback is absent the rejection propagates to the promise
// returned by this call. Callbacks always run as FIFO microtasks, and callback
// results are assimilated through the same authority as Promise.resolve.
func PromiseThen(promise, onFulfilled, onRejected Value) Value {
	promise = promiseFromFast(promise)
	ensurePromiseMethods()
	data := promiseDataOf(promise)
	if data == nil {
		Throw(TypeError("then called on a non-promise value"))
	}

	result, resultData := newPromise()
	reaction := promiseReaction{
		onFulfilled: callableOrUndefined(onFulfilled),
		onRejected:  callableOrUndefined(onRejected),
		result:      result,
		data:        resultData,
	}
	attachReaction(data, reaction)

	// The reaction is attached synchronously even though it runs later, so it
	// handles this rejection now. A fulfillment-only callback still transfers
	// responsibility to the returned promise.
	data.handled = true
	return result
}

// PromiseCatch implements Promise.prototype.catch.
func PromiseCatch(promise, onRejected Value) Value {
	return PromiseThen(promise, Undefined, onRejected)
}

// PromiseFinally implements Promise.prototype.finally. The cleanup callback
// runs for both fulfillment and rejection, waits for any thenable it returns,
// and preserves the original fulfillment value or rejection reason.
func PromiseFinally(promise, onFinally Value) Value {
	if !callable(onFinally) {
		return PromiseThen(promise, Undefined, Undefined)
	}
	handler := func(rejectAfter bool) Value {
		return Native(func(args ...Value) Value {
			original := Arg(args, 0)
			result, resultData := newPromise()
			settleResolve, settleReject := promiseSettlers(resultData)
			var callbackResult Value
			failed := false
			TryCatch(func() {
				callbackResult = CallValueOn(onFinally, Undefined)
			}, func(reason Value) {
				failed = true
				_ = settleReject(reason)
			})
			if failed {
				return result
			}
			assimilateThenable(callbackResult, &thenableContext{
				resolve: func(Value) Value {
					if rejectAfter {
						return settleReject(original)
					}
					return settleResolve(original)
				},
				reject: settleReject,
				origin: callbackResult,
			})
			return result
		})
	}
	return PromiseThen(promise, handler(false), handler(true))
}

// PromiseAll implements Promise.all for arrays and array-like values. For
// convenience, multiple arguments are also treated as the list of values.
func arrayValues(a *Array) []Value {
	if a == nil {
		return nil
	}
	values := make([]Value, a.length)
	for i := range values {
		values[i] = a.Get(i)
	}
	return values
}

func PromiseAllArray(value Value) Value {
	if value.kind == KindArray {
		items := arrayValues(value.array)
		if chains := fastChains(items); chains != nil {
			return promiseAllFastChains(chains)
		}
		return promiseAllItems(items)
	}
	return PromiseAll(value)
}

func fastChains(items []Value) []fastChain {
	if len(items) == 0 {
		return nil
	}
	chains := make([]fastChain, 0, len(items))
	for _, item := range items {
		if item.kind != KindFastChain || item.fast == nil || item.fast.cb1 == nil || item.fast.cb2 == nil {
			return nil
		}
		item.fast.scheduled = true
		chains = append(chains, *item.fast)
	}
	return chains
}

func promiseAllFastChains(chains []fastChain) Value {
	result, data := newPromise()
	state := &promiseAllState{
		results:   make([]Value, len(chains)),
		remaining: len(chains),
		data:      data,
	}
	task := &batchChainTask{chains: chains, values: make([]float64, len(chains)), reasons: func() []Value { _, r := batchFailureSlots(chains); return r }(), failed: func() []bool { f, _ := batchFailureSlots(chains); return f }(), state: state}
	queueBatchChain(task)
	return result
}

// PromiseAllChains settles a Promise.all over a compiler-generated chain batch.
func PromiseAllChains(b *chainBatch) Value {
	result, data := newPromise()
	if len(b.chains) == 0 {
		settlePromise(data, promiseFulfilled, NewArray())
		return result
	}
	state := &promiseAllState{
		results:   make([]Value, len(b.chains)),
		remaining: len(b.chains),
		data:      data,
	}
	task := &batchChainTask{chains: b.chains, values: make([]float64, len(b.chains)), reasons: func() []Value { _, r := batchFailureSlots(b.chains); return r }(), failed: func() []bool { f, _ := batchFailureSlots(b.chains); return f }(), state: state, batch: b}
	for i := range b.chains {
		b.chains[i].scheduled = true
	}
	queueBatchChain(task)
	return result
}

func PromiseAll(values ...Value) Value {
	return promiseAllItems(promiseIterable(values))
}

func promiseAllItems(items []Value) Value {
	result, data := newPromise()
	if len(items) == 0 {
		settlePromise(data, promiseFulfilled, NewArray())
		return result
	}

	state := &promiseAllState{
		results:   make([]Value, len(items)),
		remaining: len(items),
		data:      data,
	}
	for i, item := range items {
		if isFastPromise(item) {
			fastThen(item, func(settled promiseState, number float64, reason Value) {
				if settled == promiseFulfilled {
					settlePromiseAll(state, i, settled, Number(number))
				} else {
					settlePromiseAll(state, i, settled, reason)
				}
			})
			continue
		}
		promise := PromiseResolve(item)
		itemData := promiseDataOf(promise)
		if itemData == nil {
			settlePromiseAll(state, i, promiseRejected, TypeError("Promise.all: invalid value"))
			continue
		}
		attachReaction(itemData, promiseReaction{all: state, index: i})
		itemData.handled = true
	}
	return result
}

// PromiseRace implements Promise.race for arrays and array-like values. As
// with PromiseAll, multiple arguments are treated as the list of values.
func PromiseRace(values ...Value) Value {
	items := promiseIterable(values)
	result, data := newPromise()
	resolve, reject := promiseResolvers(result, data)
	for _, item := range items {
		PromiseThen(PromiseResolve(item),
			Func(func(this Value, args ...Value) Value {
				_ = resolve(Arg(args, 0))
				return Undefined
			}),
			Func(func(this Value, args ...Value) Value {
				_ = reject(Arg(args, 0))
				return Undefined
			}))
	}
	return result
}

// PromiseAllFunc and PromiseRaceFunc adapt the combinators to the
// func(...Value) Value shape used by Native and emitted code.
func PromiseAllFunc(args ...Value) Value { return PromiseAll(args...) }

func PromiseRaceFunc(args ...Value) Value { return PromiseRace(args...) }

// promiseIterable unwraps the single array or array-like argument used by the
// Promise combinators. Other call shapes are already a list of values.
func promiseIterable(values []Value) []Value {
	if len(values) != 1 {
		return values
	}
	v := values[0]
	if v.kind != KindArray && v.kind != KindObject {
		return values
	}
	length := Get(v, String("length")).ToNumber()
	if math.IsNaN(length) || length < 0 || length > 1<<20 || math.Trunc(length) != length {
		return values
	}
	items := make([]Value, int(length))
	for i := range items {
		items[i] = Get(v, Number(float64(i)))
	}
	return items
}

func newPromise() (Value, *promiseData) {
	object := &Object{isPromise: true}
	return ObjectValue(object), &object.promiseData
}

func promiseDataOf(v Value) *promiseData {
	if v.kind != KindObject || v.object == nil || !v.object.isPromise || v.object.fastPromise {
		return nil
	}
	return &v.object.promiseData
}

type fastChain struct {
	input     float64
	cb1       func(float64) float64
	cb2       func(float64) float64
	scheduled bool
	safe      bool
	batch     *chainBatch
	state     promiseState
	value     float64
	reason    Value
	waiter    func(promiseState, float64, Value)
	waiters   []func(promiseState, float64, Value)
}

type chainBatch struct {
	chains []fastChain
}

// NewChainBatch creates a batch of numeric promise chains. Batches let a
// compiler emit many chains without allocating one descriptor per chain.
func NewChainBatch() *chainBatch { return &chainBatch{} }

// ChainBatchAdd appends a numeric chain to b and returns its promise value.
func ChainBatchAdd(b *chainBatch, input float64, cb1, cb2 func(float64) float64) Value {
	index := len(b.chains)
	b.chains = append(b.chains, fastChain{input: input, cb1: cb1, cb2: cb2, safe: true, batch: b})
	return Value{kind: KindFastChain, batch: b, num: float64(index)}
}

func chainOf(v Value) *fastChain {
	if v.batch != nil {
		return &v.batch.chains[int(v.num)]
	}
	return v.fast
}

func isFastPromise(v Value) bool {
	return (v.kind == KindObject && v.object != nil && v.object.fastPromise) ||
		(v.kind == KindFastChain && chainOf(v) != nil)
}

func newFastPromise() Value {
	o := NewObject().Object()
	o.fastPromise = true
	o.isPromise = true
	return ObjectValue(o)
}

// promiseFromFast converts a specialized numeric promise to an ordinary
// promise when generic promise operations are applied to it.
func promiseFromFast(v Value) Value {
	if !isFastPromise(v) {
		return v
	}
	result, data := newPromise()
	fastThen(v, func(state promiseState, number float64, reason Value) {
		if state == promiseFulfilled {
			settlePromise(data, state, Number(number))
		} else {
			settlePromise(data, state, reason)
		}
	})
	return result
}

func fastThen(v Value, waiter func(promiseState, float64, Value)) {
	if !isFastPromise(v) {
		return
	}
	ensureFastChain(v)
	if v.kind == KindFastChain {
		fc := chainOf(v)
		if fc.state == promisePending {
			if fc.waiter == nil {
				fc.waiter = waiter
			} else {
				fc.waiters = append(fc.waiters, waiter)
			}
			return
		}
	} else {
		o := v.object
		if o.fastState == promisePending {
			if o.fastWaiter == nil {
				o.fastWaiter = waiter
			} else {
				o.fastWaiters = append(o.fastWaiters, waiter)
			}
			return
		}
	}
	QueueMicrotask(func() Value {
		state, number, reason := fastSettled(v)
		if state == promiseFulfilled {
			waiter(state, number, Undefined)
		} else {
			waiter(state, 0, reason)
		}
		return Undefined
	})
}

func fastSettled(v Value) (promiseState, float64, Value) {
	if v.kind == KindFastChain {
		fc := chainOf(v)
		return fc.state, fc.value, fc.reason
	}
	return v.object.fastState, v.object.fastNum, v.object.fastReason
}

func setFastState(v Value, state promiseState, number float64, reason Value) {
	if v.kind == KindFastChain {
		fc := chainOf(v)
		fc.state = state
		fc.value = number
		fc.reason = reason
		return
	}
	o := v.object
	o.fastState = state
	o.fastNum = number
	o.fastReason = reason
}

func settleFast(v Value, state promiseState, number float64, reason Value) {
	if !isFastPromise(v) {
		return
	}
	if current, _, _ := fastSettled(v); current != promisePending {
		return
	}
	setFastState(v, state, number, reason)
	var waiter func(promiseState, float64, Value)
	var waiters []func(promiseState, float64, Value)
	if v.kind == KindFastChain {
		fc := chainOf(v)
		waiter, waiters = fc.waiter, fc.waiters
		fc.waiter, fc.waiters = nil, nil
	} else {
		o := v.object
		waiter, waiters = o.fastWaiter, o.fastWaiters
		o.fastWaiter, o.fastWaiters = nil, nil
	}
	if waiter != nil {
		fastThen(v, waiter)
	}
	for _, w := range waiters {
		fastThen(v, w)
	}
}

func callableOrUndefined(v Value) Value {
	if v.kind == KindFunction && v.function != nil && v.function.call != nil {
		return v
	}
	return Undefined
}

// promiseSettlers settle a promise directly. They are the terminal callbacks
// of the thenable resolution procedure, not the publicly visible resolve
// function, which must re-enter assimilation for its argument.
func promiseSettlers(data *promiseData) (func(Value) Value, func(Value) Value) {
	return func(v Value) Value {
			settlePromise(data, promiseFulfilled, v)
			return Undefined
		}, func(v Value) Value {
			settlePromise(data, promiseRejected, v)
			return Undefined
		}
}

// promiseResolvers returns the resolve/reject functions stored on promise
// reactions. resolve uses the same assimilation authority as Promise.resolve,
// including the self-resolution guard for the promise being settled.
func promiseResolvers(promise Value, data *promiseData) (func(Value) Value, func(Value) Value) {
	settleResolve, settleReject := promiseSettlers(data)
	resolve := func(v Value) Value {
		assimilateWithSelf(v, promise, settleResolve, settleReject)
		return Undefined
	}
	return resolve, settleReject
}

func settlePromise(data *promiseData, state promiseState, value Value) {
	if data == nil || data.state != promisePending {
		return
	}
	data.state = state
	data.value = value
	if state == promiseRejected {
		pendingRejections = append(pendingRejections, data)
	}
	if data.hasReaction {
		queuePromiseReaction(state, data.firstReaction, value)
		data.hasReaction = false
		data.firstReaction = promiseReaction{}
	}
	reactions := data.reactions
	data.reactions = nil
	for _, reaction := range reactions {
		queuePromiseReaction(state, reaction, value)
	}
}

type chain2State struct {
	input  float64
	cb1    func(float64) float64
	cb2    func(float64) float64
	result Value
	data   *promiseData
}

// PromiseChain2Num runs a statically known numeric two-step promise chain.
// It preserves the two FIFO microtask turns of the equivalent then chain
// while avoiding two intermediate promise allocations.
func PromiseChain2Num(input float64, cb1, cb2 func(float64) float64) Value {
	result := Value{kind: KindFastChain, fast: &fastChain{input: input, cb1: cb1, cb2: cb2, safe: true}}
	ensureFastChain(result)
	return result
}

func runFastCallback(cb func(float64) float64, input float64, safe bool) (float64, bool, Value) {
	if safe {
		return cb(input), false, Undefined
	}
	var value float64
	var failure Value
	failed := false
	TryCatch(func() { value = cb(input) }, func(reason Value) {
		failed = true
		failure = reason
	})
	return value, failed, failure
}

func ensureFastChain(v Value) {
	if !isFastPromise(v) {
		return
	}
	var input float64
	var cb1, cb2 func(float64) float64
	var scheduled, safe bool
	if v.kind == KindFastChain {
		fc := chainOf(v)
		input, cb1, cb2, scheduled, safe = fc.input, fc.cb1, fc.cb2, fc.scheduled, fc.safe
		fc.scheduled = true
	} else {
		o := v.object
		input, cb1, cb2, scheduled = o.fastInput, o.fastCB1, o.fastCB2, o.fastScheduled
		o.fastScheduled = true
	}
	if scheduled || cb1 == nil || cb2 == nil {
		return
	}
	if v.kind == KindFastChain && chainOf(v).batch != nil {
		return
	}
	QueueMicrotask(func() Value {
		value, failed, reason := runFastCallback(cb1, input, safe)
		if failed {
			settleFast(v, promiseRejected, 0, reason)
			return Undefined
		}
		QueueMicrotask(func() Value {
			final, failed, reason := runFastCallback(cb2, value, safe)
			if failed {
				settleFast(v, promiseRejected, 0, reason)
				return Undefined
			}
			settleFast(v, promiseFulfilled, final, Undefined)
			return Undefined
		})
		return Undefined
	})
}

func PromiseThenNum(promise Value, callback func(float64) float64) Value {
	promise = promiseFromFast(promise)
	ensurePromiseMethods()
	data := promiseDataOf(promise)
	if data == nil {
		Throw(TypeError("then called on a non-promise value"))
	}
	result, resultData := newPromise()
	reaction := promiseReaction{
		numeric:     callback,
		numericMode: true,
		result:      result,
		data:        resultData,
	}
	attachReaction(data, reaction)
	data.handled = true
	return result
}

func queuePromiseReaction(state promiseState, reaction promiseReaction, value Value) {
	microtaskQueue = append(microtaskQueue, microtask{
		reaction:    reaction,
		state:       state,
		value:       value,
		hasReaction: true,
	})
}

func executePromiseReaction(reaction promiseReaction, state promiseState, value Value) Value {
	if reaction.all != nil {
		settlePromiseAll(reaction.all, reaction.index, state, value)
		return Undefined
	}
	if reaction.numericMode {
		if state == promiseRejected {
			settleReactionValue(reaction, promiseRejected, value)
			return Undefined
		}
		var result float64
		failed := false
		TryCatch(func() {
			result = reaction.numeric(Num(value))
		}, func(reason Value) {
			failed = true
			settleReactionValue(reaction, promiseRejected, reason)
		})
		if !failed {
			settleReactionValue(reaction, promiseFulfilled, Number(result))
		}
		return Undefined
	}
	callback := reaction.onRejected
	if state == promiseFulfilled {
		callback = reaction.onFulfilled
	}
	if !callable(callback) {
		settleReactionValue(reaction, state, value)
		return Undefined
	}

	var result Value
	failed := false
	TryCatch(func() {
		result = CallValueOn(callback, Undefined, value)
	}, func(reason Value) {
		failed = true
		settleReactionValue(reaction, promiseRejected, reason)
	})
	if !failed {
		settleReactionValue(reaction, promiseFulfilled, result)
	}
	return Undefined
}

func callable(v Value) bool {
	return v.kind == KindFunction && v.function != nil && v.function.call != nil
}

// adoptPromiseResult makes the derived promise wait when a callback returns a
// promise or thenable. Settled promises still take one microtask tick, like
// JavaScript's thenable assimilation job, to preserve Node's interleaving
// order. Keep this helper for async adoption paths outside this file.
func adoptPromiseResult(result Value, resolve, reject func(Value)) {
	assimilateThenable(result, &thenableContext{
		resolve: func(v Value) Value { resolve(v); return Undefined },
		reject:  func(v Value) Value { reject(v); return Undefined },
		origin:  result,
	})
}

// reportUnhandledRejections runs only after RunMicrotasks has fully drained
// the FIFO queue. A rejection handled by a reaction attached in any task of
// that drain is skipped; reported rejections are never printed again.
func reportUnhandledRejections() {
	for _, data := range pendingRejections {
		if data.handled || data.reported {
			continue
		}
		data.reported = true
		PrintError(data.value)
	}
}

func resetUnhandledRejections() {
	pendingRejections = nil
}
