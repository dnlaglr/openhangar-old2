import {
  create,
  type DescMessage,
  type DescMethod,
  fromBinary,
  type MessageInitShape,
  toBinary,
} from "@bufbuild/protobuf";
import { Code, ConnectError, type Transport } from "@connectrpc/connect";
import type { HangarApi } from "../../../shared/ipc";

export function createIpcTransport(rpc: HangarApi["rpc"]): Transport {
  return {
    async unary(method, signal, _timeoutMs, _header, input) {
      for await (const message of call(rpc, method, input, signal)) {
        return {
          stream: false,
          service: method.parent,
          method,
          header: new Headers(),
          trailer: new Headers(),
          message,
        };
      }
      throw new ConnectError("missing response", Code.Internal);
    },
    async stream(method, signal, _timeoutMs, _header, input) {
      if (method.methodKind !== "server_streaming") {
        throw new ConnectError(`${method.methodKind} calls are not supported`, Code.Unimplemented);
      }
      for await (const first of input) {
        return {
          stream: true,
          service: method.parent,
          method,
          header: new Headers(),
          trailer: new Headers(),
          message: call(rpc, method, first, signal),
        };
      }
      throw new ConnectError("missing request", Code.InvalidArgument);
    },
  };
}

async function* call<I extends DescMessage, O extends DescMessage>(
  rpc: HangarApi["rpc"],
  method: DescMethod & { input: I; output: O },
  input: MessageInitShape<I>,
  signal: AbortSignal | undefined,
) {
  signal?.throwIfAborted();
  const queue: Uint8Array[] = [];
  let ended: { error?: ConnectError } | undefined;
  let wake: (() => void) | undefined;
  const notify = () => {
    wake?.();
    wake = undefined;
  };

  const cancel = rpc(
    {
      service: method.parent.typeName,
      method: method.name,
      input: toBinary(method.input, create(method.input, input)),
    },
    {
      onMessage(message) {
        queue.push(message);
        notify();
      },
      onEnd(error) {
        ended = { error: error && new ConnectError(error.message, error.code) };
        notify();
      },
    },
  );
  const onAbort = () => {
    cancel();
    ended = { error: new ConnectError("operation was aborted", Code.Canceled) };
    notify();
  };
  signal?.addEventListener("abort", onAbort, { once: true });

  try {
    while (true) {
      const next = queue.shift();
      if (next) {
        yield fromBinary(method.output, next);
      } else if (ended) {
        if (ended.error) throw ended.error;
        return;
      } else {
        await new Promise<void>((resolve) => {
          wake = resolve;
        });
      }
    }
  } finally {
    signal?.removeEventListener("abort", onAbort);
    if (!ended) cancel();
  }
}
