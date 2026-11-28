import type { ChildProcessByStdio } from "node:child_process";
import { connect } from "node:net";
import { createInterface } from "node:readline";
import type { Readable, Writable } from "node:stream";
import type { EngineStatus } from "../../shared/ipc";

export type Handshake = { port: number; token: string };

export type EngineProcess = ChildProcessByStdio<Writable, Readable, Readable>;

export type LauncherOptions = {
  spawn: () => EngineProcess;
  onStatus: (status: EngineStatus, handshake?: Handshake) => void;
  log: (line: string) => void;
  waitForPort?: (port: number, abandoned: () => boolean) => Promise<void>;
  startTimeoutMs?: number;
  backoffMs?: readonly number[];
  stableMs?: number;
  stopTimeoutMs?: number;
};

export type Launcher = {
  start: () => void;
  restart: () => void;
  stop: () => Promise<void>;
  status: () => EngineStatus;
};

export function createLauncher({
  spawn,
  onStatus,
  log,
  waitForPort = waitUntilReachable,
  startTimeoutMs = 60_000,
  backoffMs = [1_000, 2_000, 4_000, 8_000, 16_000],
  stableMs = 60_000,
  stopTimeoutMs = 15_000,
}: LauncherOptions): Launcher {
  let status: EngineStatus = { state: "starting" };
  let child: EngineProcess | undefined;
  let attempt = 0;
  let timer: NodeJS.Timeout | undefined;

  function setStatus(next: EngineStatus, handshake?: Handshake) {
    status = next;
    onStatus(next, handshake);
  }

  function schedule(fn: () => void, ms: number) {
    clearTimeout(timer);
    timer = setTimeout(fn, ms);
  }

  function launch() {
    setStatus({ state: "starting" });
    const proc = spawn();
    child = proc;
    let lastError = "";

    const fail = (error: string) => {
      if (child !== proc) return;
      child = undefined;
      proc.kill();
      retry(lastError ? `${error}: ${lastError}` : error);
    };

    createInterface({ input: proc.stderr }).on("line", (line) => {
      lastError = line;
      log(line);
    });
    createInterface({ input: proc.stdout }).once("line", async (line) => {
      try {
        const handshake = parseHandshake(line);
        await waitForPort(handshake.port, () => child !== proc);
        if (child !== proc) return;
        setStatus({ state: "ready" }, handshake);
        schedule(() => {
          attempt = 0;
        }, stableMs);
      } catch (err) {
        fail((err as Error).message);
      }
    });
    proc.stdin.on("error", () => {});
    proc.once("error", (err) => fail(err.message));
    proc.once("exit", (code, signal) => fail(`engine exited with ${signal ?? `code ${code}`}`));
    schedule(() => fail(`engine did not start within ${startTimeoutMs / 1000}s`), startTimeoutMs);
  }

  function retry(error: string) {
    const delay = backoffMs[attempt];
    if (delay === undefined) {
      clearTimeout(timer);
      setStatus({ state: "failed", error });
      return;
    }
    attempt++;
    setStatus({ state: "crashed", error, retryInMs: delay });
    schedule(launch, delay);
  }

  async function shutdown() {
    clearTimeout(timer);
    const proc = child;
    child = undefined;
    if (!proc || proc.exitCode !== null || proc.signalCode !== null) return;

    const exited = new Promise((resolve) => proc.once("exit", resolve));
    proc.stdin.end();
    const forced = setTimeout(() => proc.kill(), stopTimeoutMs);
    await exited;
    clearTimeout(forced);
  }

  return {
    start: launch,
    restart() {
      void shutdown();
      attempt = 0;
      launch();
    },
    stop: shutdown,
    status: () => status,
  };
}

function parseHandshake(raw: string): Handshake {
  const line = raw.replaceAll("\0", "").trim();
  let value: unknown;
  try {
    value = JSON.parse(line);
  } catch {
    throw new Error(`unexpected engine output: ${line}`);
  }

  const { port, token } = (value ?? {}) as Partial<Handshake>;
  if (
    typeof port !== "number" ||
    !Number.isInteger(port) ||
    port < 1 ||
    port > 65535 ||
    typeof token !== "string" ||
    !token
  ) {
    throw new Error("invalid engine handshake");
  }

  return { port, token };
}

async function waitUntilReachable(port: number, abandoned: () => boolean): Promise<void> {
  while (!abandoned() && !(await canConnect(port))) {
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
}

function canConnect(port: number): Promise<boolean> {
  return new Promise((resolve) => {
    const socket = connect(port, "127.0.0.1");
    socket.once("connect", () => {
      socket.destroy();
      resolve(true);
    });
    socket.once("error", () => resolve(false));
  });
}
