// pi SDK shim: @earendil-works/pi-tui.
// Scaffold (T12): static module injected via ts2go moduleAliases. ts2go
// cannot construct classes declared in an imported module, so each component
// is a factory returning a locally declared class instance. The full
// component-kit surface lands with T13 (kit: cells of sdk-exports.toml).

export function hyperlink(text: string, url: string): string { return text; }

class TextImpl {
  toString(): string { return ""; }
}
export function Text(...args: any[]): any { return new TextImpl(); }

class ContainerImpl {
  addChild(child: any): void {}
}
export function Container(...args: any[]): any { return new ContainerImpl(); }

class DynamicBorderImpl {
  constructor(format?: (s: string) => string) {}
  render(width: number): string[] { return []; }
  handleInput(data: string): void {}
  invalidate(): void {}
  dispose(): void {}
}
export function DynamicBorder(format?: (s: string) => string): any { return new DynamicBorderImpl(format); }

export type Component = any;
export type Theme = any;