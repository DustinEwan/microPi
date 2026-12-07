package ts2goext

// Node builtin host coverage: node:events (T14 batch 1).
//
// EventEmitter state lives host-side, keyed by an integer handle. The shim
// class (lib/ts2goext/pisdk/ts/node_events.ts and the builder's
// __pi_node_events.ts stub) stores the handle in a field and passes the
// emitter instance to EventsEmitterCreate so listeners are invoked with
// `this` bound to the emitter, matching Node.
//
// Divergences (documented for T13):
//   - off/removeListener removes every listener matching (name, handler)
//     instead of Node's first-match removal.
//   - prependListener/prependOnceListener/setMaxListeners/rawListeners and
//     error handling are not covered yet.

import (
	"sync"
	"sync/atomic"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

type nodeListener struct {
	fn   tsgo.Value
	once bool
}

type nodeEmitter struct {
	mu        sync.Mutex
	listeners map[string][]nodeListener
	self      tsgo.Value
}

var (
	eventsMu       sync.Mutex
	eventsNextID   int64
	eventsEmitters = map[int64]*nodeEmitter{}
)

func eventsEmitterFor(handle int64) *nodeEmitter {
	eventsMu.Lock()
	defer eventsMu.Unlock()
	return eventsEmitters[handle]
}

func eventsHandle(v tsgo.Value) int64 { return int64(v.ToNumber()) }

// EventsEmitterCreate implements __ts2goHost_eventsEmitterCreate. self is
// the shim instance, stored so emit can bind it as listener `this`.
func EventsEmitterCreate(self tsgo.Value) tsgo.Value {
	eventsMu.Lock()
	defer eventsMu.Unlock()
	id := atomic.AddInt64(&eventsNextID, 1)
	eventsEmitters[id] = &nodeEmitter{listeners: map[string][]nodeListener{}, self: self}
	return tsgo.Number(float64(id))
}

// EventsOn implements __ts2goHost_eventsOn.
func EventsOn(handle, name, handler tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		tsgo.Throw(tsgo.TypeError("EventEmitter has been destroyed"))
	}
	if handler.Kind() != tsgo.KindFunction {
		tsgo.Throw(tsgo.TypeError("handler must be a function"))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	key := txt(name)
	e.listeners[key] = append(e.listeners[key], nodeListener{fn: handler})
	return tsgo.Undefined
}

// EventsOnce implements __ts2goHost_eventsOnce.
func EventsOnce(handle, name, handler tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		tsgo.Throw(tsgo.TypeError("EventEmitter has been destroyed"))
	}
	if handler.Kind() != tsgo.KindFunction {
		tsgo.Throw(tsgo.TypeError("handler must be a function"))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	key := txt(name)
	e.listeners[key] = append(e.listeners[key], nodeListener{fn: handler, once: true})
	return tsgo.Undefined
}

// EventsOff implements __ts2goHost_eventsOff; removes every listener
// matching name and handler identity (tsgo.StrictEqual).
func EventsOff(handle, name, handler tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		return tsgo.Undefined
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	key := txt(name)
	list := e.listeners[key]
	kept := list[:0]
	for _, l := range list {
		if !tsgo.StrictEqual(l.fn, handler) {
			kept = append(kept, l)
		}
	}
	if len(kept) == 0 {
		delete(e.listeners, key)
	} else {
		e.listeners[key] = kept
	}
	return tsgo.Undefined
}

// EventsRemoveAll implements __ts2goHost_eventsRemoveAll. An empty name
// removes listeners for every event; otherwise only that event.
func EventsRemoveAll(handle, name tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		return tsgo.Undefined
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	key := txt(name)
	if key == "" {
		e.listeners = map[string][]nodeListener{}
	} else {
		delete(e.listeners, key)
	}
	return tsgo.Undefined
}

// EventsEmit implements __ts2goHost_eventsEmit(handle, name, args). args is
// the rest-argument array; listeners are invoked in registration order with
// the emitter as `this`. Returns whether the event had any listeners.
func EventsEmit(handle, name, args tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		return tsgo.Bool(false)
	}
	key := txt(name)
	e.mu.Lock()
	list := e.listeners[key]
	had := len(list) > 0
	snapshot := make([]nodeListener, len(list))
	copy(snapshot, list)
	// Drop once-listeners before invoking so re-entrant registration is safe.
	remaining := make([]nodeListener, 0, len(list))
	for _, l := range snapshot {
		if !l.once {
			remaining = append(remaining, l)
		}
	}
	if len(remaining) == 0 {
		delete(e.listeners, key)
	} else {
		e.listeners[key] = remaining
	}
	e.mu.Unlock()
	if !had {
		return tsgo.Bool(false)
	}
	var argv []tsgo.Value
	if a := args.Array(); a != nil {
		for i := 0; i < a.Len(); i++ {
			argv = append(argv, a.Get(i))
		}
	}
	for _, l := range snapshot {
		tsgo.CallValueOn(l.fn, e.self, argv...)
	}
	return tsgo.Bool(true)
}

// EventsListenerCount implements __ts2goHost_eventsListenerCount.
func EventsListenerCount(handle, name tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		return tsgo.Number(0)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return tsgo.Number(float64(len(e.listeners[txt(name)])))
}

// EventsEventNames implements __ts2goHost_eventsEventNames; returns a JSON
// array of event names that currently have listeners.
func EventsEventNames(handle tsgo.Value) tsgo.Value {
	e := eventsEmitterFor(eventsHandle(handle))
	if e == nil {
		return strv("[]")
	}
	e.mu.Lock()
	names := make([]string, 0, len(e.listeners))
	for name, list := range e.listeners {
		if len(list) > 0 {
			names = append(names, name)
		}
	}
	e.mu.Unlock()
	return strv(mustJSON(names))
}
