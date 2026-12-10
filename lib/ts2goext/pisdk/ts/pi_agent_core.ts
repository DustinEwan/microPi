// pi SDK shim: @earendil-works/pi-agent-core.
// Type-only surface for the agent-core primitives extensions annotate with.
// The runtime agent-core is host-owned; no values cross the ABI yet (T13).

export type AgentMessage = any;
export type AgentToolResult<T = any> = any;
export type AgentTool<T = any, R = any, S = any> = any;
export type ThinkingLevel = any;
export type AgentState = any;
export type Agent = any;