import { type MessagePort, MessageChannel as NodeMessageChannel } from "node:worker_threads";
import { create } from "@bufbuild/protobuf";
import { Code, ConnectError, createClient, createRouterTransport, type Transport } from "@connectrpc/connect";
import { ChatService, ProjectService } from "@openhangar/protocol/v1/client";
import { EventSchema } from "@openhangar/protocol/v1/model";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { createIpcTransport } from "../../renderer/shared/lib/transport";
import type { HangarApi, RpcCall, RpcFrame } from "../../shared/ipc";
import { type RpcPort, serveCall } from "./bridge";

const engine = vi.hoisted(() => ({ transport: undefined as Transport | undefined, calls: [] as Promise<void>[] }));
const exposed = vi.hoisted(() => ({ api: undefined as unknown }));

vi.mock("electron", () => ({
  contextBridge: { exposeInMainWorld: (_: string, api: unknown) => (exposed.api = api) },
  ipcRenderer: {
    postMessage: (_channel: string, call: RpcCall, [port]: MessagePort[]) => {
      engine.calls.push(serveCall(port as unknown as RpcPort, call, engine.transport));
    },
  },
}));

let rpc: HangarApi["rpc"];

beforeAll(async () => {
  vi.stubGlobal("MessageChannel", NodeMessageChannel);
  await import("../../preload/index");
  rpc = (exposed.api as HangarApi).rpc;
});

function fakeEngine(subscribe: (signal: AbortSignal) => AsyncIterable<{ event: { id: string } }>) {
  engine.transport = createRouterTransport(({ service }) => {
    service(ProjectService, {
      listProjects: () => ({ projects: [{ id: "p1", name: "hangar" }] }),
      addProject: () => {
        throw new ConnectError("name is required", Code.InvalidArgument);
      },
    });
    service(ChatService, {
      subscribeChat: (_req, ctx) => subscribe(ctx.signal),
    });
  });
}

const event = (id: string) => ({ event: create(EventSchema, { id }) });

describe("rpc bridge", () => {
  it("round-trips a unary call", async () => {
    fakeEngine(async function* () {});
    const projects = createClient(ProjectService, createIpcTransport(rpc));

    const res = await projects.listProjects({});

    expect(res.projects.map((p) => p.name)).toEqual(["hangar"]);
  });

  it("carries the engine's error code to the renderer", async () => {
    fakeEngine(async function* () {});
    const projects = createClient(ProjectService, createIpcTransport(rpc));

    await expect(projects.addProject({})).rejects.toMatchObject({
      code: Code.InvalidArgument,
      rawMessage: "name is required",
    });
  });

  it("fails with Unavailable while the engine is not ready", async () => {
    engine.transport = undefined;
    const projects = createClient(ProjectService, createIpcTransport(rpc));

    await expect(projects.listProjects({})).rejects.toMatchObject({ code: Code.Unavailable });
  });

  it("streams every event until the engine ends the stream", async () => {
    fakeEngine(async function* () {
      yield event("e1");
      yield event("e2");
    });
    const chats = createClient(ChatService, createIpcTransport(rpc));

    const ids: string[] = [];
    for await (const res of chats.subscribeChat({ chatId: "c1" })) ids.push(res.event?.id ?? "");

    expect(ids).toEqual(["e1", "e2"]);
  });

  it("sends a header frame before the first event so the renderer knows it is subscribed", async () => {
    fakeEngine(async function* () {
      yield event("e1");
    });
    const call = { service: ChatService.typeName, method: "SubscribeChat", input: new Uint8Array() };
    const { port1, port2 } = new NodeMessageChannel();
    const frames: string[] = [];
    port1.on("message", (frame: RpcFrame) => frames.push(Object.keys(frame)[0]));

    await serveCall(port2 as unknown as RpcPort, call, engine.transport);

    await vi.waitFor(() => expect(frames).toEqual(["header", "message", "end"]));
    port1.close();
  });

  it("cancels the engine stream when the renderer unsubscribes", async () => {
    const aborted = Promise.withResolvers<void>();
    fakeEngine(async function* (signal) {
      signal.addEventListener("abort", () => aborted.resolve());
      yield event("e1");
      await aborted.promise;
    });
    const chats = createClient(ChatService, createIpcTransport(rpc));
    const controller = new AbortController();

    const consume = async () => {
      for await (const res of chats.subscribeChat({ chatId: "c1" }, { signal: controller.signal })) {
        expect(res.event?.id).toBe("e1");
        controller.abort();
      }
    };

    await expect(consume()).rejects.toMatchObject({ code: Code.Canceled });
    await aborted.promise;
    await Promise.all(engine.calls);
  });

  it("cancels the engine stream when the window goes away", async () => {
    const aborted = Promise.withResolvers<void>();
    fakeEngine(async function* (signal) {
      signal.addEventListener("abort", () => aborted.resolve());
      yield event("e1");
      await aborted.promise;
    });
    const call = { service: ChatService.typeName, method: "SubscribeChat", input: new Uint8Array() };
    const { port1, port2 } = new NodeMessageChannel();
    const served = serveCall(port2 as unknown as RpcPort, call, engine.transport);
    port1.on("message", () => port1.close());

    await aborted.promise;
    await served;
  });
});
