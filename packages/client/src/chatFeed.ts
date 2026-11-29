import { ConnectError } from "@connectrpc/connect";
import { applyEvent, type ChatView, emptyChat } from "./chatView";
import { type ChatSubscriber, type FeedState, watchChat } from "./watchChat";

export type ChatFeed = { view: ChatView; state: FeedState | "failed"; error?: ConnectError };

const notifyEveryMs = 16;

// Keeps a chat's folded view current. Changes are coalesced so replaying a long log renders once per frame, not per event.
export function openChatFeed(client: ChatSubscriber, chatId: string, onChange: (feed: ChatFeed) => void): () => void {
  const abort = new AbortController();
  let feed: ChatFeed = { view: emptyChat, state: "connecting" };
  let timer: ReturnType<typeof setTimeout> | undefined;

  const set = (patch: Partial<ChatFeed>) => {
    feed = { ...feed, ...patch };
    timer ??= setTimeout(() => {
      timer = undefined;
      if (!abort.signal.aborted) onChange(feed);
    }, notifyEveryMs);
  };

  watchChat(client, chatId, {
    signal: abort.signal,
    onEvent: (event) => set({ view: applyEvent(feed.view, event) }),
    onState: (state) => set({ state }),
  }).catch((err) => set({ state: "failed", error: ConnectError.from(err) }));

  return () => {
    abort.abort();
    clearTimeout(timer);
  };
}
