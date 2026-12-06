package tsgo

// This file holds the single Promise Resolve Function used by Promise.resolve,
// promise adoption, and external thenable assimilation. ECMAScript performs
// the same steps everywhere: read "then" once, and if it is callable schedule
// a FIFO job that invokes it with fresh resolve/reject functions.

// thenableContext carries the identity of the promise being resolved so that
// resolve(promise) can be rejected with the same chaining-cycle TypeError as
// JavaScript. origin additionally guards standalone ThenableAssimilate calls,
// which do not have a promise identity to compare against.
type thenableContext struct {
	resolve func(Value) Value
	reject  func(Value) Value
	self    Value
	origin  Value
	settled bool
}

// ThenableAssimilate implements ECMAScript's thenable assimilation with the
// runtime's deterministic microtask queue. Non-callable "then" values are
// treated as plain values; callable ones are invoked in a later FIFO job.
// resolve receives recursively assimilated values, reject receives reasons
// unchanged, and both callbacks are once-only.
func ThenableAssimilate(value Value, resolve func(Value) Value, reject func(Value) Value) {
	if resolve == nil {
		resolve = func(Value) Value { return Undefined }
	}
	if reject == nil {
		reject = func(Value) Value { return Undefined }
	}
	assimilateWithSelf(value, Undefined, resolve, reject)
}

// assimilateWithSelf is the internal form used when the promise being resolved
// is known. self participates in the self-resolution guard for every nested
// thenable, because all nested jobs share the same context.
func assimilateWithSelf(value, self Value, resolve, reject func(Value) Value) {
	assimilateThenable(value, &thenableContext{
		resolve: resolve,
		reject:  reject,
		self:    self,
		origin:  value,
	})
}

func assimilateThenable(value Value, ctx *thenableContext) {
	if ctx == nil || ctx.settled {
		return
	}
	if !ctx.self.IsUndefined() && StrictEqual(value, ctx.self) {
		ctx.fail(chainingCycleError())
		return
	}

	// Native promises are adopted directly. PromiseResolve in ECMAScript
	// returns the same object for a promise, so await attaches its reaction
	// in the current tick instead of queueing an extra assimilation job.
	if promiseDataOf(value) != nil {
		PromiseThen(value,
			Native(func(args ...Value) Value { return ctx.resolveValue(Arg(args, 0)) }),
			Native(func(args ...Value) Value { return ctx.fail(Arg(args, 0)) }))
		return
	}

	var then Value
	TryCatch(func() {
		then = Get(value, String("then"))
	}, func(reason Value) {
		ctx.fail(reason)
	})
	if ctx.settled {
		return
	}
	if !callable(then) {
		ctx.settle(value)
		return
	}

	resolveFn, rejectFn := ctx.callbacks()
	QueueMicrotask(func() Value {
		TryCatch(func() {
			CallValueOn(then, value, resolveFn, rejectFn)
		}, func(reason Value) {
			ctx.fail(reason)
		})
		return Undefined
	})
}

// callbacks packages the context's resolve/reject steps as JavaScript
// function values suitable for passing to a thenable's then method.
func (ctx *thenableContext) callbacks() (Value, Value) {
	resolve := Native(func(args ...Value) Value {
		return ctx.resolveValue(Arg(args, 0))
	})
	reject := Native(func(args ...Value) Value {
		return ctx.fail(Arg(args, 0))
	})
	return resolve, reject
}

// resolveValue re-enters the resolution procedure, which is what assimilates
// nested thenables. A thenable resolving with itself would otherwise queue
// jobs forever, so it fails with the same TypeError as self-resolution.
func (ctx *thenableContext) resolveValue(value Value) Value {
	if ctx.settled {
		return Undefined
	}
	if (!ctx.self.IsUndefined() && StrictEqual(value, ctx.self)) ||
		(thenableObjectLike(value) && StrictEqual(value, ctx.origin)) {
		ctx.fail(chainingCycleError())
		return Undefined
	}
	assimilateThenable(value, ctx)
	return Undefined
}

func (ctx *thenableContext) settle(value Value) {
	if ctx.settled {
		return
	}
	ctx.settled = true
	ctx.resolve(value)
}

func (ctx *thenableContext) fail(reason Value) Value {
	if ctx.settled {
		return Undefined
	}
	ctx.settled = true
	ctx.reject(reason)
	return Undefined
}

func thenableObjectLike(v Value) bool {
	switch v.kind {
	case KindObject, KindArray, KindFunction:
		return true
	default:
		return false
	}
}

func chainingCycleError() Value {
	return TypeError("Chaining cycle detected for promise #<Promise>")
}
