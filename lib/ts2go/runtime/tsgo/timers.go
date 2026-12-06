package tsgo

import (
	"math"
	"sort"
)

// Timers are a deterministic FIFO queue rather than wall-clock callbacks. A
// host drives the queue with RunTimerTask after each microtask drain; this
// preserves JS ordering (all timers of a turn, in registration order) without
// requiring a clock or goroutines in generated code.

type timerTask struct {
	id       int
	delay    float64
	sequence int
	fn       Value
	args     []Value
	interval bool
	active   bool
	cancel   Value
}

var timerQueue []*timerTask
var timersByID = make(map[int]*timerTask)
var nextTimerID = 1
var timerSequence = 0

// SetTimeout registers fn to run in a later timer turn. Delay is normalized
// like setTimeout in JS: non-numbers coerce to numbers, negatives become 0,
// and NaN/infinite values become 0. Its return value is a cancel handle.
func SetTimeout(fn Value, delay Value, args ...Value) Value {
	return scheduleTimer(fn, delay, args, false)
}

// SetInterval registers fn to run in every later timer turn until cancelled.
func SetInterval(fn Value, delay Value, args ...Value) Value {
	return scheduleTimer(fn, delay, args, true)
}

func scheduleTimer(fn Value, delay Value, args []Value, interval bool) Value {
	delayNumber := delay.ToNumber()
	if delayNumber < 0 || isNaNOrInf(delayNumber) {
		delayNumber = 0
	}
	timerSequence++
	task := &timerTask{
		id:       nextTimerID,
		delay:    delayNumber,
		sequence: timerSequence,
		fn:       fn,
		args:     append([]Value(nil), args...),
		interval: interval,
		active:   true,
	}
	nextTimerID++
	task.cancel = Native(func(_ ...Value) Value {
		cancelTimer(task.id)
		return Undefined
	})
	timerQueue = append(timerQueue, task)
	timersByID[task.id] = task
	return Number(float64(task.id))
}

// CancelTimer cancels a timeout or interval handle. Unknown and already
// cancelled handles are ignored, like clearTimeout/clearInterval in JS.
func CancelTimer(handle Value) {
	if handle.kind != KindNumber {
		return
	}
	id := int(handle.num)
	if task := timersByID[id]; task != nil {
		task.active = false
	}
}

// RunTimerTask runs the earliest pending timer, then drains microtasks so all
// promise callbacks scheduled by the timer settle before the next timer.
// Rescheduled intervals are ordered by their delay and registration sequence.
// It returns false when no timer remains.
func RunTimerTask() bool {
	if len(timerQueue) == 0 {
		return false
	}
	sort.SliceStable(timerQueue, func(i, j int) bool {
		if timerQueue[i].delay != timerQueue[j].delay {
			return timerQueue[i].delay < timerQueue[j].delay
		}
		return timerQueue[i].sequence < timerQueue[j].sequence
	})
	task := timerQueue[0]
	timerQueue = timerQueue[1:]
	delete(timersByID, task.id)
	if !task.active {
		return RunTimerTask()
	}
	if task.interval {
		task.sequence = timerSequence
		timerSequence++
		timerQueue = append(timerQueue, task)
		timersByID[task.id] = task
	}
	Call(task.fn, task.args...)
	RunMicrotasks()
	return true
}

// DrainTimers runs all pending timers, including intervals rescheduled during
// the drain. It is bounded by cancelHandle and is intended for host shutdown
// and deterministic tests. A nil cancel stops after no more than 10000 turns.
func DrainTimers(cancel func() bool) int {
	limit := 10000
	if cancel != nil {
		limit = -1
	}
	count := 0
	for {
		if cancel != nil && cancel() {
			break
		}
		if limit >= 0 && count >= limit {
			break
		}
		if !RunTimerTask() {
			break
		}
		count++
	}
	return count
}

// DrainTimerTurns runs at most limit pending timer turns, including intervals
// rescheduled during the drain. A negative limit cap is 10000 turns, matching
// DrainTimers. It is the deterministic drain exposed to generated code.
func DrainTimerTurns(limit int) int {
	if limit < 0 || limit > 10000 {
		limit = 10000
	}
	count := 0
	for count < limit && RunTimerTask() {
		count++
	}
	return count
}

// PendingTimers reports the number of active pending timer turns.
func PendingTimers() int {
	count := 0
	for _, task := range timerQueue {
		if task.active {
			count++
		}
	}
	return count
}

// ResetTimers discards all pending timers and cancels their handles. It is
// intended for tests and program boundaries.
func ResetTimers() {
	timerQueue = nil
	timersByID = make(map[int]*timerTask)
	nextTimerID = 1
	timerSequence = 0
}

func isNaNOrInf(f float64) bool {
	return math.IsNaN(f) || math.IsInf(f, 0)
}

func cancelTimer(id int) {
	if task := timersByID[id]; task != nil {
		task.active = false
	}
}
