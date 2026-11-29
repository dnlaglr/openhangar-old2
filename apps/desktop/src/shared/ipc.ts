export const channels = {
  rpc: "rpc",
  engineStatus: "engine:status",
  engineRestart: "engine:restart",
} as const;

export type EngineStatus =
  | { state: "starting" }
  | { state: "ready" }
  | { state: "crashed"; error: string; retryInMs: number }
  | { state: "failed"; error: string };

export type RpcCall = { service: string; method: string; input: Uint8Array };

export type RpcError = { code: number; message: string };

export type RpcFrame = { header: true } | { message: Uint8Array } | { end: true; error?: RpcError };

export type RpcSink = {
  onHeader: () => void;
  onMessage: (message: Uint8Array) => void;
  onEnd: (error?: RpcError) => void;
};

export type HangarApi = {
  rpc: (call: RpcCall, sink: RpcSink) => () => void;
  engine: {
    status: () => Promise<EngineStatus>;
    onStatus: (listener: (status: EngineStatus) => void) => () => void;
    restart: () => Promise<void>;
  };
};
