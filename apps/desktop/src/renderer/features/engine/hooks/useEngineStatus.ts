import { useEffect, useState } from "react";
import type { EngineStatus } from "../../../../shared/ipc";

export function useEngineStatus(): EngineStatus | undefined {
  const [status, setStatus] = useState<EngineStatus>();

  useEffect(() => {
    let live = false;
    const off = window.hangar.engine.onStatus((next) => {
      live = true;
      setStatus(next);
    });
    void window.hangar.engine.status().then((initial) => {
      if (!live) setStatus(initial);
    });

    return off;
  }, []);

  return status;
}
