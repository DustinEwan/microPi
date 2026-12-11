package tsgo

// Microtasks are queued in FIFO order. The runtime is single-threaded, like
// the JavaScript event loop it models, so no locking is needed here.
var microtaskQueue []microtask

var microtasksRunning bool

// QueueMicrotask appends fn to the microtask queue and returns undefined,
// matching JavaScript's void-returning global. Nil callbacks are ignored.
func QueueMicrotask(fn func() Value) Value {
	if fn == nil {
		return Undefined
	}
	microtaskQueue = append(microtaskQueue, microtask{fn: fn})
	return Undefined
}

type microtask struct {
	fn          func() Value
	reaction    promiseReaction
	batch       *batchChainTask
	state       promiseState
	value       Value
	hasReaction bool
}

// batchChainTask runs all first callbacks of a Promise.all chain batch in one
// microtask, then all second callbacks in a following microtask.
type batchChainTask struct {
	chains  []fastChain
	values  []float64
	reasons []Value
	failed  []bool
	state   *promiseAllState
	batch   *chainBatch
	second  bool
}

func queueBatchChain(task *batchChainTask) {
	microtaskQueue = append(microtaskQueue, microtask{batch: task})
}

func executeBatchChain(task *batchChainTask) Value {
	fail := func(index int) func(Value) {
		return func(reason Value) {
			if len(task.failed) > 0 {
				task.failed[index] = true
				task.reasons[index] = reason
			}
			settlePromiseAll(task.state, index, promiseRejected, reason)
		}
	}
	if task.second {
		for i, chain := range task.chains {
			if len(task.failed) > 0 && task.failed[i] {
				continue
			}
			value, failed, reason := runFastCallback(chain.cb2, task.values[i], chain.safe)
			if failed {
				fail(i)(reason)
				continue
			}
			batchAllResult(task, i, value)
		}
		task.settleChains()
		return Undefined
	}
	for i, chain := range task.chains {
		value, failed, reason := runFastCallback(chain.cb1, chain.input, chain.safe)
		if failed {
			fail(i)(reason)
			continue
		}
		task.values[i] = value
	}
	task.second = true
	queueBatchChain(task)
	return Undefined
}

func batchFailureSlots(chains []fastChain) ([]bool, []Value) {
	for _, chain := range chains {
		if !chain.safe {
			return make([]bool, len(chains)), make([]Value, len(chains))
		}
	}
	return nil, nil
}

func (task *batchChainTask) settleChains() {
	if task.batch == nil {
		return
	}
	for i := range task.chains {
		fc := &task.batch.chains[i]
		if fc.waiter == nil && len(fc.waiters) == 0 {
			continue
		}
		v := Value{kind: KindFastChain, batch: task.batch, num: float64(i)}
		if task.failed[i] {
			settleFast(v, promiseRejected, 0, task.reasons[i])
		} else {
			settleFast(v, promiseFulfilled, task.values[i], Undefined)
		}
	}
}

func batchAllResult(task *batchChainTask, index int, value float64) {
	state := task.state
	if state.settled {
		return
	}
	state.results[index] = Number(value)
	state.remaining--
	if state.remaining == 0 {
		state.settled = true
		settlePromise(state.data, promiseFulfilled, NewArray(state.results...))
	}
}

func RunMicrotasks() Value {
	if microtasksRunning {
		// A nested drain is a no-op; the outer drain continues after the
		// current task returns.
		return Undefined
	}
	microtasksRunning = true
	defer func() { microtasksRunning = false }()

	last := Undefined
	for len(microtaskQueue) > 0 {
		task := microtaskQueue[0]
		microtaskQueue = microtaskQueue[1:]
		func() {
			defer func() {
				if r := recover(); r != nil {
					if v, ok := RecoverThrown(r); ok {
						PrintError(v)
						return
					}
					panic(r)
				}
			}()
			switch {
			case task.batch != nil:
				last = executeBatchChain(task.batch)
			case task.hasReaction:
				last = executePromiseReaction(task.reaction, task.state, task.value)
			default:
				last = task.fn()
			}
		}()
	}
	// Reactions attached by any task in this drain have now had their chance
	// to mark a rejection handled. Report only once the queue is empty.
	reportUnhandledRejections()
	return last
}

// ResetMicrotasks discards all pending microtasks. It is intended for tests
// and program boundaries.
func ResetMicrotasks() {
	microtaskQueue = nil
	resetUnhandledRejections()
}

// runMicrotasksAtBoundary drains everything queued before Main returns. A
// throwing microtask is reported and does not prevent later tasks from running.
func runMicrotasksAtBoundary() {
	for len(microtaskQueue) > 0 {
		func() {
			defer func() {
				if r := recover(); r != nil {
					if v, ok := RecoverThrown(r); ok {
						PrintError(v)
						return
					}
					panic(r)
				}
			}()
			_ = RunMicrotasks()
		}()
	}
}
