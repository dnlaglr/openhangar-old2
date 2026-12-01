import { type Client, Code, ConnectError } from "@connectrpc/connect";
import type { ChatService } from "@openhangar/protocol/v1/client";
import type { Event } from "@openhangar/protocol/v1/model";

export type ChatSubscriber = Pick<Client<typeof ChatService>, "subscribeChat">;

export type FeedState = "connecting" | "live" | "reconnecting";

export type WatchChatOptions = {
  after?: string;
  signal: AbortSignal;
  onEvent: (event: Event) => void;
  onState?: (state: FeedState) => void;
  retryDelay?: (failures: number) => number;
};

const fatal = new Set([Code.NotFound, Code.InvalidArgument, Code.PermissionDenied, Code.Unauthenticated]);

const defaultRetryDelay = (failures: number) => Math.min(250 * 2 ** (failures - 1), 2000);

// Streams a chat's events forever, resubscribing after the last delivered event whenever the stream drops.
// Resolves once aborted; rejects only on errors a retry cannot fix.
export async function watchChat(client: ChatSubscriber, chatId: string, options: WatchChatOptions): Promise<void> {
  const { signal, onEvent, onState, retryDelay = defaultRetryDelay } = options;
  let after = options.after ?? "";
  let failures = 0;

  while (!signal.aborted) {
    onState?.(failures === 0 ? "connecting" : "reconnecting");
    let isLive = false;
    const live = () => {
      if (isLive) return;
      isLive = true;
      failures = 0;
      onState?.("live");
    };

    try {
      const stream = client.subscribeChat({ chatId, afterEventId: after }, { signal, onHeader: live });
      for await (const { event } of stream) {
        if (signal.aborted) return;
        live();
        if (!event) continue;
        if (event.id) after = event.id;
        onEvent(event);
      }
    } catch (err) {
      if (signal.aborted) return;
      const { code } = ConnectError.from(err);
      if (fatal.has(code)) throw err;
    }
    if (signal.aborted) return;

    failures++;
    await sleep(retryDelay(failures), signal);
  }
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", done);
      resolve();
    };
    const timer = setTimeout(done, ms);
    signal.addEventListener("abort", done, { once: true });
  });
}
