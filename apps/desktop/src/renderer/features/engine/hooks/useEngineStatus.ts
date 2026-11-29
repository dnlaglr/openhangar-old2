import { useSyncExternalStore } from "react";
import type { EngineStatus } from "../../../../shared/ipc";

let current: EngineStatus | undefined;
let started = false;
const listeners = new Set<() => void>();

function set(status: EngineStatus) {
  current = status;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  if (!started) {
    started = true;
    window.hangar.engine.onStatus(set);
    void window.hangar.engine.status().then((initial) => current ?? set(initial));
  }
  listeners.add(listener);

  return () => listeners.delete(listener);
}

export function useEngineStatus(): EngineStatus | undefined {
  return useSyncExternalStore(subscribe, () => current);
}

export function useEngineReady(): boolean {
  return useEngineStatus()?.state === "ready";
}
