import {
  type DescMethod,
  type DescMethodServerStreaming,
  type DescMethodUnary,
  type DescService,
  fromBinary,
  toBinary,
} from "@bufbuild/protobuf";
import { Code, ConnectError, type Transport } from "@connectrpc/connect";
import { ChatService, EngineService, ProjectService, WorkspaceService } from "@openhangar/protocol/v1/client";
import { TerminalService } from "@openhangar/protocol/v1/terminal";
import type { RpcCall, RpcFrame } from "../../shared/ipc";

export type RpcPort = {
  postMessage: (frame: RpcFrame) => void;
  on: (event: "close", listener: () => void) => void;
  start: () => void;
  close: () => void;
};

const services = new Map<string, DescService>(
  [ProjectService, WorkspaceService, ChatService, EngineService, TerminalService].map((s) => [s.typeName, s]),
);

export async function serveCall(port: RpcPort, call: RpcCall, transport: Transport | undefined): Promise<void> {
  const abort = new AbortController();
  port.on("close", () => abort.abort());
  port.start();

  try {
    if (!transport) throw new ConnectError("engine is not ready", Code.Unavailable);
    const method = findMethod(call);
    for await (const frame of invoke(transport, method, call.input, abort.signal)) {
      port.postMessage(frame);
    }
    port.postMessage({ end: true });
  } catch (err) {
    if (!abort.signal.aborted) {
      const { code, rawMessage } = ConnectError.from(err);
      port.postMessage({ end: true, error: { code, message: rawMessage } });
    }
  } finally {
    port.close();
  }
}

function findMethod({ service, method }: RpcCall): DescMethod {
  const found = services.get(service)?.methods.find((m) => m.name === method);
  if (!found) throw new ConnectError(`unknown method ${service}/${method}`, Code.Unimplemented);

  return found;
}

async function* invoke(
  transport: Transport,
  method: DescMethod,
  bytes: Uint8Array,
  signal: AbortSignal,
): AsyncGenerator<RpcFrame> {
  const input = fromBinary(method.input, bytes);
  switch (method.methodKind) {
    case "unary": {
      const res = await transport.unary(method as DescMethodUnary, signal, undefined, undefined, input);
      yield { message: toBinary(method.output, res.message) };
      return;
    }
    case "server_streaming": {
      const res = await transport.stream(
        method as DescMethodServerStreaming,
        signal,
        undefined,
        undefined,
        once(input),
      );
      yield { header: true };
      for await (const message of res.message) yield { message: toBinary(method.output, message) };
      return;
    }
    default:
      throw new ConnectError(`${method.methodKind} calls are not supported`, Code.Unimplemented);
  }
}

async function* once<T>(value: T): AsyncIterable<T> {
  yield value;
}
