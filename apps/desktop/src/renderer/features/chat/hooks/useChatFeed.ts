import { type ChatFeed, emptyChat, lastOutcome, openChatFeed, runningTurn } from "@openhangar/client";
import { Outcome } from "@openhangar/protocol/v1/model";
import { useEffect, useSyncExternalStore } from "react";
import { chatClient } from "../../../shared/lib/rpc";

export type Activity = "running" | "failed" | "queued";

type Entry = { feed: ChatFeed; close: () => void };

// TODO: only chats open in tabs are live; an engine watch stream would let the sidebar show every chat's activity.
const entries = new Map<string, Entry>();
const listeners = new Set<() => void>();

function emit() {
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function open(chatId: string) {
  const entry: Entry = { feed: { view: emptyChat, state: "connecting" }, close: () => {} };
  entries.set(chatId, entry);
  entry.close = openChatFeed(chatClient, chatId, (feed) => {
    entry.feed = feed;
    emit();
  });
}

function retain(chatIds: string[]) {
  for (const [id, entry] of entries) {
    if (chatIds.includes(id)) continue;
    entry.close();
    entries.delete(id);
  }
  for (const id of chatIds) if (!entries.has(id)) open(id);
  emit();
}

export function reopenChatFeed(chatId: string) {
  entries.get(chatId)?.close();
  open(chatId);
  emit();
}

export function useRetainedChatFeeds(chatIds: string[]) {
  const key = chatIds.join(",");
  useEffect(() => retain(key ? key.split(",") : []), [key]);
}

export function useChatFeed(chatId: string): ChatFeed | undefined {
  return useSyncExternalStore(subscribe, () => entries.get(chatId)?.feed);
}

export function useActivity(chatIds: string[]): Activity | undefined {
  return useSyncExternalStore(subscribe, () => activity(chatIds));
}

function activity(chatIds: string[]): Activity | undefined {
  let result: Activity | undefined;
  for (const id of chatIds) {
    const view = entries.get(id)?.feed.view;
    if (!view) continue;
    if (runningTurn(view)) return "running";
    if (lastOutcome(view) === Outcome.FAILED) result = "failed";
    else if (view.queued.length > 0) result ??= "queued";
  }

  return result;
}
