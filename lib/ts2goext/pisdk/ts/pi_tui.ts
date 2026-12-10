// pi SDK shim: @earendil-works/pi-tui.
// TUI value surface ported from the regex pipeline's piTUIStub/piTUIValueStub.
// Components are constructor-callable classes: the shim path does not rewrite
// `new Component(...)` call sites the way the regex pipeline does, and the
// current compiler constructs imported classes fine.

declare function __ts2goHost_visibleWidth(text: string): number;
declare function __ts2goHost_truncateToWidth(text: string, maxWidth: number, ellipsis: string, pad: boolean): string;
declare function __ts2goHost_stripTerminalSequences(text: string): string;

export type Component = any;
export type Focusable = any;
export type TUI = any;
export type EditorTheme = any;
export type OverlayAnchor = any;
export type OverlayHandle = any;
export type OverlayOptions = any;
export type AutocompleteItem = any;
export type AutocompleteProvider = any;
export type AutocompleteSuggestions = any;
export type SelectItem = any;
export type SettingItem = any;
export type Key = any;
// Key is also used as a value (Key.ctrlAlt("p"), Key.up); the type alias alone
// would make member access a compile error.
export declare const Key: any;
export type Theme = any;

export function hyperlink(text: string, url: string): string { return text; }
export function visibleWidth(text: string): number { return __ts2goHost_visibleWidth(text); }
export function truncateToWidth(text: string, maxWidth: number, ellipsis: string = "...", pad: boolean = false): string {
  return __ts2goHost_truncateToWidth(text, maxWidth, ellipsis, pad);
}
export function stripTerminalSequences(text: string): string { return __ts2goHost_stripTerminalSequences(text); }
export function matchesKey(data: string, key: string): boolean {
  if (key === "enter" || key === "return") return data === "\r" || data === "\n";
  if (key === "escape" || key === "esc") return data === "\x1b";
  if (key === "tab") return data === "\t";
  if (key === "backspace") return data === "\x7f" || data === "\b";
  return false;
}

export class Text {
  constructor(...args: any[]) {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
  invalidate(): void {}
}

export class Container {
  private children: any[] = [];
  constructor(...args: any[]) {}
  addChild(child: any): void { this.children.push(child); }
  removeChild(child: any): void {}
  render(width: number): string[] { return []; }
  invalidate(): void {}
}

export class DynamicBorder {
  constructor(format?: (s: string) => string) {}
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
  dispose(): void {}
}

export class Box {
  constructor(...args: any[]) {}
  addChild(child: any): void {}
  removeChild(child: any): void {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
  invalidate(): void {}
}

export class Markdown {
  constructor(...args: any[]) {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
  invalidate(): void {}
}

export class Spacer {
  constructor(...args: any[]) {}
  toString(): string { return ""; }
  render(width: number): string[] { return []; }
  invalidate(): void {}
}

export class Editor {
  constructor(...args: any[]) {}
  setText(text: string): void {}
  getText(): string { return ""; }
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
}

export class Input {
  constructor(...args: any[]) {}
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
}

export class SelectList {
  constructor(items: any[], maxHeight: number, options?: any) {}
  setSelectedIndex(index: number): void {}
  onSelect: ((item: any) => void) | undefined;
  onCancel: (() => void) | undefined;
  render(width: number): string[] { return []; }
  invalidate(): void {}
  handleInput(data: string): void {}
}

export class SettingsList {
  constructor(items: any[], maxHeight: number, theme: any, onValueChange?: (id: string, value: any) => void, onClose?: () => void, options?: any) {}
  render(width: number): string[] { return []; }
  invalidate(): void {}
  handleInput(data: string): void {}
}

// Remaining published values without a host ABI yet: declared without a
// runtime body, mirroring the regex pipeline's `declare const` fallback.
export declare const CURSOR_MARKER: any;
export declare const fuzzyFilter: any;
export declare const isKeyRelease: any;
export declare const parseKey: any;
export declare const renderFakeCursor: any;
export declare const wrapTextWithAnsi: any;