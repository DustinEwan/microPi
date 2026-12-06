package tsgo

// Async support is a small capability layered on the deterministic promise
// queue. Generated code never blocks: an async body runs synchronously until
// Await queues a reaction, and each resume is an ordinary FIFO microtask.

// asyncDeferred creates a promise plus once-only resolve/reject callbacks.
// Resolution follows the shared Promise Resolve Function, including thenable
// assimilation and self-resolution checks.
func asyncDeferred() (Value, *promiseData, func(Value), func(Value)) {
	promise, data := newPromise()
	var settling bool
	resolve := func(v Value) {
		if settling || data.state != promisePending {
			return
		}
		settling = true
		assimilateWithSelf(v, promise,
			func(value Value) Value {
				settlePromise(data, promiseFulfilled, value)
				return Undefined
			},
			func(reason Value) Value {
				settlePromise(data, promiseRejected, reason)
				return Undefined
			})
	}
	reject := func(reason Value) {
		if settling || data.state != promisePending {
			return
		}
		settling = true
		settlePromise(data, promiseRejected, reason)
	}
	return promise, data, resolve, reject
}

// AsyncStart runs start synchronously and returns the promise it resolves.
// Thrown JavaScript values inside the initial body become rejections, never
// escaped Go panics.
func AsyncStart(start func(resolve, reject func(Value)) Value) Value {
	promise, _, resolve, reject := asyncDeferred()
	TryCatch(func() { _ = start(resolve, reject) }, reject)
	return promise
}

// Await suspends an async body and schedules resume as a promise reaction.
// The value is resolved with Promise.resolve semantics; a rejection routes to
// the async body's reject callback instead of rejecting the derived promise.
func Await(value Value, resume func(Value) Value, reject func(Value)) Value {
	value = promiseFromFast(value)
	onFulfilled := Func(func(this Value, args ...Value) Value {
		TryCatch(func() { _ = resume(Arg(args, 0)) }, reject)
		return Undefined
	})
	onRejected := Func(func(this Value, args ...Value) Value {
		reject(Arg(args, 0))
		return Undefined
	})
	if promiseDataOf(value) != nil {
		PromiseThen(value, onFulfilled, onRejected)
		return Undefined
	}
	ThenableAssimilate(value, func(value Value) Value {
		PromiseThen(PromiseResolve(value), onFulfilled, onRejected)
		return Undefined
	}, func(reason Value) Value {
		reject(reason)
		return Undefined
	})
	return Undefined
}

// AsyncMain is the program boundary for top-level await. It starts the
// synthetic module body, drains every queued microtask and returns 1 when the
// module promise rejects or an exception escapes.
func AsyncMain(start func(resolve, reject func(Value)) Value) (code int) {
	_, data, resolve, reject := asyncDeferred()
	// The root promise is observed by this boundary, not by user code, so it
	// must not be reported again as an unhandled rejection.
	data.handled = true
	TryCatch(func() { _ = start(resolve, reject) }, func(reason Value) {
		reject(reason)
		code = 1
	})
	for len(microtaskQueue) > 0 {
		func() {
			defer func() {
				if r := recover(); r != nil {
					if v, ok := RecoverThrown(r); ok {
						PrintError(v)
						code = 1
						return
					}
					panic(r)
				}
			}()
			_ = RunMicrotasks()
		}()
	}
	switch data.state {
	case promiseRejected:
		PrintError(data.value)
		return 1
	case promisePending:
		PrintError(TypeError("program await did not settle"))
		return 1
	}
	return code
}
