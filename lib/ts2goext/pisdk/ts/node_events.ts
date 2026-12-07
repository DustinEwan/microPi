// Node builtin shim: node:events (T14 batch 1).
//
// EventEmitter state lives host-side keyed by an integer handle; the shim
// class stores the handle in a field. Listeners are invoked with `this`
// bound to the emitter instance. Divergences (documented): off removes all
// matching listeners (Node removes the first), and prependListener /
// setMaxListeners / rawListeners are deferred.

declare function __ts2goHost_eventsEmitterCreate(self: any): number;
declare function __ts2goHost_eventsOn(handle: number, name: string, handler: any): void;
declare function __ts2goHost_eventsOnce(handle: number, name: string, handler: any): void;
declare function __ts2goHost_eventsOff(handle: number, name: string, handler: any): void;
declare function __ts2goHost_eventsRemoveAll(handle: number, name: string): void;
declare function __ts2goHost_eventsEmit(handle: number, name: string, args: any): boolean;
declare function __ts2goHost_eventsListenerCount(handle: number, name: string): number;
declare function __ts2goHost_eventsEventNames(handle: number): string;

export class EventEmitter {
  __handle: number;

  constructor() { this.__handle = __ts2goHost_eventsEmitterCreate(this); }

  on(name: string, handler: any): any { __ts2goHost_eventsOn(this.__handle, name, handler); return this; }
  addListener(name: string, handler: any): any { return this.on(name, handler); }
  once(name: string, handler: any): any { __ts2goHost_eventsOnce(this.__handle, name, handler); return this; }
  off(name: string, handler: any): any { __ts2goHost_eventsOff(this.__handle, name, handler); return this; }
  removeListener(name: string, handler: any): any { return this.off(name, handler); }
  removeAllListeners(name?: string): any { __ts2goHost_eventsRemoveAll(this.__handle, name === undefined ? "" : name); return this; }
  emit(name: string, ...args: any[]): boolean { return __ts2goHost_eventsEmit(this.__handle, name, args); }
  listenerCount(name: string): number { return __ts2goHost_eventsListenerCount(this.__handle, name); }
  eventNames(): string[] { return JSON.parse(__ts2goHost_eventsEventNames(this.__handle)); }
}