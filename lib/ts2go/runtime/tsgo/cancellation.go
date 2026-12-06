package tsgo

// Cancellation tokens expose a deterministic, allocation-free cooperative
// cancellation protocol for async loops and provider streams. A token is a JS
// object with a boolean `cancelled` property and a cancel() method; awaiting a
// cancelled token throws the cancellation reason (an Error by default).

// NewCancellationToken creates a token in the uncancelled state.
func NewCancellationToken() Value {
	token := NewObject()
	Set(token, String("cancelled"), Bool(false))
	Set(token, String("reason"), Undefined)
	var listeners []func()
	Set(token, String("cancel"), Native(func(args ...Value) Value {
		reason := Arg(args, 0)
		if reason.IsUndefined() {
			reason = Error("cancelled")
		}
		if !Truthy(Get(token, String("cancelled"))) {
			Set(token, String("cancelled"), Bool(true))
			Set(token, String("reason"), reason)
			pending := listeners
			listeners = nil
			for _, listener := range pending {
				listener()
			}
		}
		return Undefined
	}))
	token.Object().setHidden("cancelListeners", &listeners)
	return token
}

// CancelToken cancels token with an optional reason and returns the reason.
func CancelToken(token Value, reason Value) Value {
	if reason.IsUndefined() {
		reason = Error("cancelled")
	}
	cancel := Get(token, String("cancel"))
	if cancel.kind == KindFunction {
		CallValueOn(cancel, token, reason)
	}
	return reason
}

// TokenCancelled reports whether token has been cancelled.
func TokenCancelled(token Value) bool {
	return Truthy(Get(token, String("cancelled")))
}

// AwaitCancelled suspends until token is cancelled and returns its reason. The
// resume callback is queued as an ordinary microtask so cancellation ordering
// matches the rest of the runtime.
func AwaitCancelled(token Value, resume func(Value) Value) Value {
	if TokenCancelled(token) {
		return resume(Get(token, String("reason")))
	}
	obj := token.Object()
	if obj == nil {
		Throw(TypeError("cancellation token expected"))
		return Undefined
	}
	raw, _ := obj.hiddenValue("cancelListeners")
	listeners, _ := raw.(*[]func())
	if listeners == nil {
		Throw(TypeError("cancellation token expected"))
		return Undefined
	}
	*listeners = append(*listeners, func() {
		QueueMicrotask(func() Value { return resume(Get(token, String("reason"))) })
	})
	return Undefined
}

// AssertNotCancelled throws the token's reason if the token is cancelled.
func AssertNotCancelled(token Value) {
	if TokenCancelled(token) {
		Throw(Get(token, String("reason")))
	}
}

// AwaitToken resumes an async continuation when token is cancelled. The
// resume function is queued as an ordinary microtask, matching cancellation
// token ordering with the rest of the runtime.
func AwaitToken(token, resume Value) Value {
	if resume.kind != KindFunction {
		Throw(TypeError("cancellation resume callback expected"))
		return Undefined
	}
	return AwaitCancelled(token, func(reason Value) Value {
		return Call(resume, reason)
	})
}
