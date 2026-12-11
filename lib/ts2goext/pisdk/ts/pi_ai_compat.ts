// pi SDK shim: @earendil-works/pi-ai/compat.
// The compat surface re-exports the pi-ai types and values extensions use
// through the compatibility entry point. streamSimple/completeSimple keep the
// env-scoped API key resolution implemented in pi_ai.ts (the regex pipeline's
// piCompleteShim). Provider-specific values without a host ABI stay
// declared-only until T13.

export {
  getModelRegistry,
  streamSimple,
  completeSimple,
  complete,
  StringEnum,
  uuidv7,
  createAssistantMessageEventStream,
} from "./pi_ai.ts";
export type {
  Api,
  AssistantMessage,
  AssistantMessageEventStream,
  Context,
  ImageContent,
  Message,
  Model,
  OAuthCredentials,
  OAuthLoginCallbacks,
  SimpleStreamOptions,
  StopReason,
  TextContent,
  ThinkingContent,
  ThinkingLevelMap,
  Tool,
  ToolCallArgumentsStream,
  ToolResultMessage,
  TranscriptContext,
  UserMessage,
} from "./pi_ai.ts";

// Remaining published values without a host ABI yet: declared without a
// runtime body, mirroring the regex pipeline's `declare const` fallback.
export declare const anthropicMessagesApi: any;
export declare const openAIResponsesApi: any;
export declare const registerApiProvider: any;