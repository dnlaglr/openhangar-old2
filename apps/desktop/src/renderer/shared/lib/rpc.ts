import type { DescMessage, DescMethodUnary } from "@bufbuild/protobuf";
import { ConnectError, createClient } from "@connectrpc/connect";
import { createConnectQueryKey } from "@connectrpc/connect-query";
import { ChatService } from "@openhangar/protocol/v1/client";
import { QueryClient } from "@tanstack/react-query";
import { createIpcTransport } from "./transport";

export const transport = createIpcTransport(window.hangar.rpc);

export const chatClient = createClient(ChatService, transport);

export const queryClient = new QueryClient();

// TODO: let the user pick the provider and model once the engine has more than one.
export const defaultAgent = { provider: "claude-code" };

export function invalidate<I extends DescMessage, O extends DescMessage>(schema: DescMethodUnary<I, O>) {
  return queryClient.invalidateQueries({ queryKey: createConnectQueryKey({ schema, cardinality: undefined }) });
}

export function errorMessage(err: unknown): string {
  return ConnectError.from(err).rawMessage;
}
