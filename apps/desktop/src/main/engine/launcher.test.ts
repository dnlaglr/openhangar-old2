import { EventEmitter } from "node:events";
import { PassThrough } from "node:stream";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { EngineStatus } from "../../shared/ipc";
import { createLauncher, type EngineProcess, type Handshake } from "./launcher";

class FakeEngine extends EventEmitter {
  stdin = new PassThrough();
  stdout = new PassThrough();
  stderr = new PassThrough();
  exitCode: number | null = null;
  signalCode: NodeJS.Signals | null = null;
  kill = vi.fn(() => this.exit(null, "SIGTERM"));

  constructor() {
    super();
    this.stdin.on("finish", () => this.exit(0, null));
  }

  exit(code: number | null, signal: NodeJS.Signals | null) {
    if (this.exitCode !== null || this.signalCode !== null) return;
    this.exitCode = code;
    this.signalCode = signal;
    this.emit("exit", code, signal);
  }
}

const flush = () => new Promise((resolve) => setImmediate(resolve));

function setup(waitForPort = async () => {}) {
  const engines: FakeEngine[] = [];
  const statuses: [EngineStatus, Handshake?][] = [];
  const launcher = createLauncher({
    spawn: () => {
      const engine = new FakeEngine();
      engines.push(engine);
      return engine as unknown as EngineProcess;
    },
    onStatus: (status, handshake) => statuses.push(handshake ? [status, handshake] : [status]),
    log: () => {},
    waitForPort,
    startTimeoutMs: 5_000,
    backoffMs: [100, 200],
    stableMs: 1_000,
    stopTimeoutMs: 1_000,
  });

  return { launcher, engines, statuses, last: () => statuses.at(-1)?.[0] };
}

beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => vi.useRealTimers());

describe("launcher", () => {
  it("reports ready with the handshake from the first stdout line", async () => {
    const { launcher, engines, statuses } = setup();
    launcher.start();
    engines[0].stdout.write('{"port":4123,"token":"secret"}\n');
    await flush();

    expect(statuses).toEqual([[{ state: "starting" }], [{ state: "ready" }, { port: 4123, token: "secret" }]]);
  });

  it("waits until the forwarded port is reachable before reporting ready", async () => {
    const reachable = Promise.withResolvers<void>();
    const { launcher, engines, last } = setup(() => reachable.promise);
    launcher.start();
    engines[0].stdout.write('{"port":4123,"token":"secret"}\n');
    await flush();
    expect(last()).toEqual({ state: "starting" });

    reachable.resolve();
    await flush();
    expect(last()).toEqual({ state: "ready" });
  });

  it("strips the NUL bytes wsl.exe writes and surfaces non-handshake output", async () => {
    const { launcher, engines, last } = setup();
    launcher.start();
    engines[0].stdout.write("n\0o\0 \0d\0i\0s\0t\0r\0o\0\n");
    await flush();

    expect(last()).toEqual({ state: "crashed", error: "unexpected engine output: no distro", retryInMs: 100 });
    expect(engines[0].kill).toHaveBeenCalled();
  });

  it("rejects a handshake without a valid port and token", async () => {
    const { launcher, engines, last } = setup();
    launcher.start();
    engines[0].stdout.write('{"port":0,"token":"x"}\n');
    await flush();

    expect(last()).toMatchObject({ state: "crashed", error: "invalid engine handshake" });
  });

  it("times out a start that never completes the handshake", () => {
    const { launcher, engines, last } = setup();
    launcher.start();
    vi.advanceTimersByTime(5_000);

    expect(engines[0].kill).toHaveBeenCalled();
    expect(last()).toMatchObject({ state: "crashed", error: "engine did not start within 5s" });
  });

  it("restarts a crashed engine with backoff, then fails and waits for a manual retry", async () => {
    const { launcher, engines, last } = setup();
    launcher.start();
    engines[0].stderr.write("panic: boom\n");
    await flush();
    engines[0].exit(2, null);
    expect(last()).toEqual({ state: "crashed", error: "engine exited with code 2: panic: boom", retryInMs: 100 });

    vi.advanceTimersByTime(100);
    expect(engines).toHaveLength(2);
    engines[1].exit(1, null);
    expect(last()).toMatchObject({ state: "crashed", retryInMs: 200 });

    vi.advanceTimersByTime(200);
    engines[2].exit(1, null);
    expect(last()).toEqual({ state: "failed", error: "engine exited with code 1" });
    vi.advanceTimersByTime(60_000);
    expect(engines).toHaveLength(3);

    launcher.restart();
    expect(engines).toHaveLength(4);
    expect(last()).toEqual({ state: "starting" });
  });

  it("resets the backoff once the engine has stayed up", async () => {
    const { launcher, engines, last } = setup();
    launcher.start();
    engines[0].exit(1, null);
    vi.advanceTimersByTime(100);
    engines[1].stdout.write('{"port":1,"token":"t"}\n');
    await flush();
    vi.advanceTimersByTime(1_000);
    engines[1].exit(1, null);

    expect(last()).toMatchObject({ state: "crashed", retryInMs: 100 });
  });

  it("keeps stdin open while running and closes it to stop the engine", async () => {
    const { launcher, engines, statuses } = setup();
    launcher.start();
    engines[0].stdout.write('{"port":1,"token":"t"}\n');
    await flush();
    expect(engines[0].stdin.writableEnded).toBe(false);

    await launcher.stop();

    expect(engines[0].stdin.writableEnded).toBe(true);
    expect(engines[0].kill).not.toHaveBeenCalled();
    expect(statuses.at(-1)?.[0]).toEqual({ state: "ready" });
  });

  it("kills an engine that ignores stdin closing", async () => {
    const { launcher, engines } = setup();
    launcher.start();
    engines[0].stdin.removeAllListeners("finish");

    const stopped = launcher.stop();
    vi.advanceTimersByTime(1_000);
    await stopped;

    expect(engines[0].kill).toHaveBeenCalled();
  });
});
