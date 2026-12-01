import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { EventSchema, Outcome } from "@openhangar/protocol/v1/model";
import { describe, expect, it } from "vitest";
import { applyEvent, emptyChat, foldChat, lastOutcome, runningTurn } from "./chatView";

type Payload = MessageInitShape<typeof EventSchema>["payload"];

const ev = (id: string, payload: Payload, author = "agent") =>
  create(EventSchema, { id, chatId: "c1", author, payload });
const user = (id: string, text: string, author = "dan") => ev(id, { case: "userMessage", value: { text } }, author);
const started = (id: string, turnId: string, messageIds: string[]) =>
  ev(id, { case: "turnStarted", value: { turnId, messageIds } });
const text = (id: string, turnId: string, value: string) =>
  ev(id, { case: "agentText", value: { turnId, text: value } });
const call = (id: string, turnId: string, callId: string, name = "Bash", parentCallId = "") =>
  ev(id, { case: "toolCall", value: { turnId, callId, name, parentCallId, input: { command: "ls" } } });
const result = (id: string, turnId: string, callId: string, output: string, isError = false) =>
  ev(id, { case: "toolResult", value: { turnId, callId, output, isError } });
const ended = (id: string, turnId: string, outcome = Outcome.COMPLETED, error = "") =>
  ev(id, { case: "turnEnded", value: { turnId, outcome, error, durationMs: 4200n, costUsd: 0.06 } });

const log = [
  user("u1", "fix the race"),
  started("s1", "t1", ["u1"]),
  text("a1", "t1", "Looking."),
  call("a2", "t1", "k1", "Read"),
  call("a3", "t1", "k2", "Bash"),
  result("a4", "t1", "k1", "file body"),
  result("a5", "t1", "k2", "exit 1", true),
  text("a6", "t1", "Fixed."),
  ended("e1", "t1"),
];

describe("foldChat", () => {
  it("groups a turn's messages, text and tool calls between its start and end", () => {
    const view = foldChat(log);

    expect(view.queued).toEqual([]);
    expect(view.turns).toHaveLength(1);
    const [turn] = view.turns;
    expect(turn.messages.map((m) => m.text)).toEqual(["fix the race"]);
    expect(turn.items.map((i) => i.kind)).toEqual(["text", "tools", "text"]);
    expect(turn.end).toMatchObject({ outcome: Outcome.COMPLETED, durationMs: 4200, costUsd: 0.06 });
    expect(runningTurn(view)).toBeUndefined();
    expect(view.lastEventId).toBe("e1");
  });

  it("pairs each tool result with its call even when results arrive after later calls", () => {
    const [turn] = foldChat(log).turns;
    const tools = turn.items[1];

    expect(tools.kind === "tools" && tools.calls).toEqual([
      expect.objectContaining({ id: "k1", name: "Read", result: { output: "file body", isError: false } }),
      expect.objectContaining({ id: "k2", name: "Bash", result: { output: "exit 1", isError: true } }),
    ]);
  });

  it("keeps a subagent's calls in the group with their parent id", () => {
    const view = foldChat([
      user("u1", "go"),
      started("s1", "t1", ["u1"]),
      call("a1", "t1", "k1", "Task"),
      call("a2", "t1", "k2", "Read", "k1"),
    ]);
    const tools = view.turns[0].items[0];

    expect(tools.kind === "tools" && tools.calls.map((c) => [c.id, c.parentId])).toEqual([
      ["k1", ""],
      ["k2", "k1"],
    ]);
  });

  it("marks messages posted mid-turn as queued until a turn consumes them", () => {
    const midTurn = foldChat([
      user("u1", "go"),
      started("s1", "t1", ["u1"]),
      text("a1", "t1", "On it."),
      user("u2", "also this", "maya"),
    ]);

    expect(runningTurn(midTurn)?.id).toBe("t1");
    expect(midTurn.queued.map((m) => [m.id, m.author])).toEqual([["u2", "maya"]]);
    expect(midTurn.turns[0].messages.map((m) => m.id)).toEqual(["u1"]);

    const next = foldChat([ended("e1", "t1"), started("s2", "t2", ["u2"])], midTurn);

    expect(next.queued).toEqual([]);
    expect(next.turns.map((t) => t.messages.map((m) => m.id))).toEqual([["u1"], ["u2"]]);
    expect(runningTurn(next)?.id).toBe("t2");
  });

  it("folds several queued messages into one turn and leaves later ones queued", () => {
    const view = foldChat([user("u1", "a"), user("u2", "b"), started("s1", "t1", ["u1", "u2"]), user("u3", "c")]);

    expect(view.turns[0].messages.map((m) => m.id)).toEqual(["u1", "u2"]);
    expect(view.queued.map((m) => m.id)).toEqual(["u3"]);
  });

  it("ends an interrupted turn and keeps the output it produced", () => {
    const view = foldChat([
      user("u1", "go"),
      started("s1", "t1", ["u1"]),
      call("a1", "t1", "k1"),
      ended("e1", "t1", Outcome.INTERRUPTED),
    ]);

    expect(runningTurn(view)).toBeUndefined();
    expect(lastOutcome(view)).toBe(Outcome.INTERRUPTED);
    const tools = view.turns[0].items[0];
    expect(tools.kind === "tools" && tools.calls[0].result).toBeUndefined();
  });

  it("records a failed turn's error", () => {
    const view = foldChat([
      user("u1", "go"),
      started("s1", "t1", ["u1"]),
      ended("e1", "t1", Outcome.FAILED, "engine stopped during turn"),
    ]);

    expect(view.turns[0].end).toMatchObject({ outcome: Outcome.FAILED, error: "engine stopped during turn" });
  });

  it("collects distinct human authors in order of first message", () => {
    const view = foldChat([user("u1", "a", "dan"), user("u2", "b", "maya"), user("u3", "c", "dan")]);

    expect(view.authors).toEqual(["dan", "maya"]);
  });

  it("skips payloads newer than this client but still advances the resume point", () => {
    const view = foldChat([...log, ev("x1", { case: undefined })]);

    expect(view.turns).toEqual(foldChat(log).turns);
    expect(view.lastEventId).toBe("x1");
  });

  it("ignores events for a turn it never saw start", () => {
    const view = foldChat([text("a1", "missing", "orphan"), ended("e1", "missing")]);

    expect(view.turns).toEqual([]);
  });

  it("reaches the same view when the log is replayed in pieces after a reconnect", () => {
    const whole = foldChat(log);

    for (let cut = 0; cut <= log.length; cut++) {
      const before = foldChat(log.slice(0, cut));
      const resumed = foldChat(log.slice(log.findIndex((e) => e.id === before.lastEventId) + 1), before);
      expect(resumed).toEqual(whole);
    }
  });

  it("returns new objects and leaves the previous view untouched", () => {
    const before = foldChat(log.slice(0, 4));
    const snapshot = structuredClone(before);

    applyEvent(before, log[4]);

    expect(before).toEqual(snapshot);
    expect(applyEvent(emptyChat, log[0])).not.toBe(emptyChat);
  });

  it("streams deltas into the running message without moving the resume point, then stores the message", () => {
    const delta = (value: string) => ev("", { case: "agentTextDelta", value: { turnId: "t1", text: value } });
    const streaming = foldChat([user("u1", "hi"), started("s1", "t1", ["u1"]), delta("Hel"), delta("lo")]);

    expect(streaming.turns[0].streaming).toBe("Hello");
    expect(streaming.lastEventId).toBe("s1");

    const stored = applyEvent(streaming, text("a1", "t1", "Hello"));
    expect(stored.turns[0].streaming).toBeUndefined();
    expect(stored.turns[0].items).toEqual([{ kind: "text", id: "a1", text: "Hello" }]);
  });

  it("shows a permission request with the agent's options until it is resolved", () => {
    const options = [
      { id: "allow", name: "Allow", kind: "allow_once" },
      { id: "reject", name: "Reject", kind: "reject_once" },
    ];
    const asked = foldChat([
      user("u1", "go"),
      started("s1", "t1", ["u1"]),
      ev("p1", { case: "permissionRequested", value: { turnId: "t1", requestId: "r1", title: "Run ls", options } }),
    ]);
    const item = asked.turns[0].items[0];
    expect(item.kind === "permission" && item.permission).toMatchObject({ requestId: "r1", title: "Run ls" });
    expect(item.kind === "permission" && item.permission.resolved).toBeUndefined();

    const resolved = applyEvent(
      asked,
      ev("p2", { case: "permissionResolved", value: { turnId: "t1", requestId: "r1", optionId: "allow" } }),
    );
    const done = resolved.turns[0].items[0];
    expect(done.kind === "permission" && done.permission.resolved).toEqual({ optionId: "allow", auto: false });
  });

  it("adds notices to the turn", () => {
    const view = foldChat([
      user("u1", "go"),
      started("s1", "t1", ["u1"]),
      ev("n1", { case: "notice", value: { turnId: "t1", text: "New session" } }),
    ]);

    expect(view.turns[0].items).toEqual([{ kind: "notice", id: "n1", text: "New session" }]);
  });
});
