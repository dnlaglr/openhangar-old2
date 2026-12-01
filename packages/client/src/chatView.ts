import type { JsonObject } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Event, Outcome, PermissionOption, Usage } from "@openhangar/protocol/v1/model";

export type UserMessage = { id: string; author: string; text: string; at?: Date };

export type ToolCall = {
  id: string;
  parentId: string;
  name: string;
  input?: JsonObject;
  result?: { output: string; isError: boolean };
};

export type Permission = {
  requestId: string;
  title: string;
  options: PermissionOption[];
  // Unset while the agent waits; optionId is empty when the request was cancelled.
  resolved?: { optionId: string; auto: boolean };
};

export type TurnItem =
  | { kind: "text"; id: string; text: string }
  | { kind: "tools"; id: string; calls: ToolCall[] }
  | { kind: "permission"; id: string; permission: Permission }
  | { kind: "notice"; id: string; text: string };

export type TurnEnd = { outcome: Outcome; error: string; durationMs: number; usage?: Usage; costUsd: number };

// streaming is the text of the agent message in progress, until its agentText event replaces it.
export type Turn = {
  id: string;
  messages: UserMessage[];
  items: TurnItem[];
  streaming?: string;
  startedAt?: Date;
  end?: TurnEnd;
};

export type ChatView = {
  turns: Turn[];
  queued: UserMessage[];
  authors: string[];
  lastEventId?: string;
};

export const emptyChat: ChatView = { turns: [], queued: [], authors: [] };

export function foldChat(events: Iterable<Event>, view: ChatView = emptyChat): ChatView {
  let next = view;
  for (const e of events) next = applyEvent(next, e);

  return next;
}

export function applyEvent(view: ChatView, e: Event): ChatView {
  // Transient events have no id and must not move the resume point.
  const next = e.id ? { ...view, lastEventId: e.id } : view;
  const at = e.createdAt && timestampDate(e.createdAt);
  const { payload } = e;

  switch (payload.case) {
    case "userMessage":
      return {
        ...next,
        queued: [...view.queued, { id: e.id, author: e.author, text: payload.value.text, at }],
        authors: view.authors.includes(e.author) ? view.authors : [...view.authors, e.author],
      };
    case "turnStarted": {
      const consumed = new Set(payload.value.messageIds);
      const turn: Turn = {
        id: payload.value.turnId,
        messages: view.queued.filter((m) => consumed.has(m.id)),
        items: [],
        startedAt: at,
      };

      return { ...next, turns: [...view.turns, turn], queued: view.queued.filter((m) => !consumed.has(m.id)) };
    }
    case "agentText": {
      const { turnId, text } = payload.value;
      return updateTurn(next, turnId, (t) => ({
        ...t,
        streaming: undefined,
        items: [...t.items, { kind: "text", id: e.id, text }],
      }));
    }
    case "agentTextDelta": {
      const { turnId, text } = payload.value;
      return updateTurn(next, turnId, (t) => ({ ...t, streaming: (t.streaming ?? "") + text }));
    }
    case "notice": {
      const { turnId, text } = payload.value;
      return updateTurn(next, turnId, (t) => ({ ...t, items: [...t.items, { kind: "notice", id: e.id, text }] }));
    }
    case "permissionRequested": {
      const { turnId, requestId, title, options } = payload.value;
      const item: TurnItem = { kind: "permission", id: e.id, permission: { requestId, title, options } };
      return updateTurn(next, turnId, (t) => ({ ...t, items: [...t.items, item] }));
    }
    case "permissionResolved": {
      const { turnId, requestId, optionId, auto } = payload.value;
      return updateTurn(next, turnId, (t) => resolvePermission(t, requestId, { optionId, auto }));
    }
    case "toolCall": {
      const { turnId, callId, parentCallId, name, input } = payload.value;
      return updateTurn(next, turnId, (t) => addCall(t, e.id, { id: callId, parentId: parentCallId, name, input }));
    }
    case "toolResult": {
      const { turnId, callId, output, isError } = payload.value;
      return updateTurn(next, turnId, (t) => setResult(t, callId, { output, isError }));
    }
    case "turnEnded": {
      const { turnId, outcome, error, durationMs, usage, costUsd } = payload.value;
      const end = { outcome, error, durationMs: Number(durationMs), usage, costUsd };
      return updateTurn(next, turnId, (t) => ({ ...t, streaming: undefined, end }));
    }
    default:
      return next;
  }
}

export function runningTurn(view: ChatView): Turn | undefined {
  const last = view.turns.at(-1);

  return last && !last.end ? last : undefined;
}

export function lastOutcome(view: ChatView): Outcome | undefined {
  return view.turns.at(-1)?.end?.outcome;
}

function updateTurn(view: ChatView, turnId: string, update: (t: Turn) => Turn): ChatView {
  const i = view.turns.findLastIndex((t) => t.id === turnId);
  if (i < 0) return view;

  return { ...view, turns: view.turns.with(i, update(view.turns[i])) };
}

function addCall(turn: Turn, eventId: string, call: ToolCall): Turn {
  const last = turn.items.at(-1);
  if (last?.kind === "tools") {
    return { ...turn, items: turn.items.with(-1, { ...last, calls: [...last.calls, call] }) };
  }

  return { ...turn, items: [...turn.items, { kind: "tools", id: eventId, calls: [call] }] };
}

function setResult(turn: Turn, callId: string, result: ToolCall["result"]): Turn {
  const i = turn.items.findLastIndex((item) => item.kind === "tools" && item.calls.some((c) => c.id === callId));
  const group = turn.items[i];
  if (group?.kind !== "tools") return turn;

  const calls = group.calls.map((c) => (c.id === callId ? { ...c, result } : c));

  return { ...turn, items: turn.items.with(i, { ...group, calls }) };
}

function resolvePermission(turn: Turn, requestId: string, resolved: Permission["resolved"]): Turn {
  const i = turn.items.findLastIndex((item) => item.kind === "permission" && item.permission.requestId === requestId);
  const item = turn.items[i];
  if (item?.kind !== "permission") return turn;

  return { ...turn, items: turn.items.with(i, { ...item, permission: { ...item.permission, resolved } }) };
}
