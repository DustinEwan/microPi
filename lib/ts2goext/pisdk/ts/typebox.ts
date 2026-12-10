// pi SDK shim: typebox.
// The TypeBox surface Pi extensions build tool/command schemas with. The
// schema objects are plain JSON-shaped values: the host serializes them into
// the tool/command registration ABI, so the constructors mirror the JSON
// Schema shape TypeBox would produce for the same arguments.

export type Type<T = any> = any;

class TypeBoxSchema {
  Object(x: any): any { return x; }
  String(x?: any): any { return { type: "string", description: x && x.description ? x.description : "" }; }
  Number(x?: any): any { return { type: "number" }; }
  Integer(x?: any): any { return { type: "integer" }; }
  Boolean(x?: any): any { return { type: "boolean" }; }
  Any(...args: any[]): any { return {}; }
  Unknown(...args: any[]): any { return {}; }
  Never(...args: any[]): any { return {}; }
  Null(...args: any[]): any { return { type: "null" }; }
  Optional(x: any): any { return x; }
  Nullable(x: any): any { return x; }
  Array(x: any): any { return { type: "array", items: x }; }
  Tuple(...args: any[]): any { return { type: "array" }; }
  Union(...args: any[]): any { return { anyOf: args }; }
  Intersect(...args: any[]): any { return { allOf: args }; }
  Record(...args: any[]): any { return { type: "object" }; }
  Literal(...args: any[]): any { return {}; }
  Enum(x: any): any { return { enum: x }; }
  TemplateLiteral(...args: any[]): any { return { type: "string" }; }
  Partial(x: any): any { return x; }
  Required(x: any): any { return x; }
  Pick(x: any, ...args: any[]): any { return x; }
  Omit(x: any, ...args: any[]): any { return x; }
  KeyOf(x: any): any { return {}; }
}

export const Type: any = new TypeBoxSchema();