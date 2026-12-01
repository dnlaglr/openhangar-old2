import { create } from "@bufbuild/protobuf";
import { type CallOptions, Code, ConnectError } from "@connectrpc/connect";
import { type SubscribeChatResponse, SubscribeChatResponseSchema } from "@openhangar/protocol/v1/client";
import { describe, expect, it, vi } from "vitest";
import { type ChatSubscriber, type FeedState, watchChat } from "./watchChat";

type Script = (options: CallOptions) => AsyncIterable<SubscribeChatResponse>;

const event = (id: string) => create(SubscribeChatResponseSchema, { event: { id, chatId: "c1" } });
const header = (options: CallOptions) => options.onHeader?.(new Headers());
const unavailable = () => new ConnectError("engine restarted", Code.Unavailable);

async function* waitForAbort({ signal }: CallOptions) {
  await new Promise((resolve) => signal?.addEventListener("abort", resolve));
  yield* [];
}

const failWith = (err: ConnectError): Script =>
  async function* () {
    yield* [];
    throw err;
  };
const fail = failWith(unavailable());

function engine(...scripts: Script[]) {
  const requests: string[] = [];
  const client: ChatSubscriber = {
    subscribeChat(req, options = {}) {
      requests.push(req.afterEventId ?? "");
      return (scripts.shift() ?? waitForAbort)(options);
    },
  };

  return { client, requests };
}

function watch(client: ChatSubscriber, options: { after?: string; stopAfter?: number } = {}) {
  const abort = new AbortController();
  const ids: string[] = [];
  const states: FeedState[] = [];
  const retryDelay = vi.fn((_failures: number) => 0);
  const done = watchChat(client, "c1", {
    after: options.after,
    signal: abort.signal,
    retryDelay,
    onState: (s) => states.push(s),
    onEvent(e) {
      ids.push(e.id);
      if (ids.length === options.stopAfter) abort.abort();
    },
  });

  return { ids, states, retryDelay, done };
}

describe("watchChat", () => {
  it("resubscribes after the last delivered event when the stream drops", async () => {
    const { client, requests } = engine(
      async function* () {
        yield event("e1");
        yield event("e2");
        throw unavailable();
      },
      async function* () {
        yield event("e3");
      },
    );

    const w = watch(client, { stopAfter: 3 });
    await w.done;

    expect(w.ids).toEqual(["e1", "e2", "e3"]);
    expect(requests).toEqual(["", "e2"]);
  });

  it("delivers transient events without resuming after them", async () => {
    const { client, requests } = engine(
      async function* () {
        yield event("e1");
        yield event("");
        throw unavailable();
      },
      async function* () {
        yield event("e2");
      },
    );

    await watch(client, { stopAfter: 3 }).done;

    expect(requests).toEqual(["", "e1"]);
  });

  it("starts from the given event so a remounted view can resume", async () => {
    const { client, requests } = engine(async function* () {
      yield event("e9");
    });

    await watch(client, { after: "e8", stopAfter: 1 }).done;

    expect(requests).toEqual(["e8"]);
  });

  it("resubscribes when the engine ends the stream cleanly", async () => {
    const { client, requests } = engine(
      async function* () {
        yield event("e1");
      },
      async function* () {
        yield event("e2");
      },
    );

    await watch(client, { stopAfter: 2 }).done;

    expect(requests).toEqual(["", "e1"]);
  });

  it("reports live as soon as the engine flushes headers, before any event", async () => {
    const { client } = engine(async function* (options) {
      header(options);
      yield* waitForAbort(options);
    });
    const abort = new AbortController();
    const live = Promise.withResolvers<void>();

    const done = watchChat(client, "c1", {
      signal: abort.signal,
      onEvent: () => {},
      onState: (s) => s === "live" && live.resolve(),
    });
    await live.promise;
    abort.abort();

    await expect(done).resolves.toBeUndefined();
  });

  it("backs off on consecutive failures and resets once the stream is live again", async () => {
    const { client } = engine(
      fail,
      fail,
      async function* (options) {
        header(options);
        yield event("e1");
        throw unavailable();
      },
      async function* () {
        yield event("e2");
      },
    );

    const w = watch(client, { stopAfter: 2 });
    await w.done;

    expect(w.retryDelay.mock.calls.map(([failures]) => failures)).toEqual([1, 2, 1]);
    expect(w.states).toEqual(["connecting", "reconnecting", "reconnecting", "live", "reconnecting", "live"]);
  });

  it("gives up on errors a retry cannot fix", async () => {
    const { client, requests } = engine(failWith(new ConnectError("chat c1 not found", Code.NotFound)));

    await expect(watch(client).done).rejects.toMatchObject({ code: Code.NotFound });
    expect(requests).toHaveLength(1);
  });

  it("resolves when aborted while waiting to retry", async () => {
    const { client } = engine(fail);
    const abort = new AbortController();

    const done = watchChat(client, "c1", {
      signal: abort.signal,
      onEvent: () => {},
      retryDelay: () => {
        queueMicrotask(() => abort.abort());
        return 60_000;
      },
    });

    await expect(done).resolves.toBeUndefined();
  });
});
