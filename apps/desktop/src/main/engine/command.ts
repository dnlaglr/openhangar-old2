import { spawn } from "node:child_process";
import type { EngineProcess } from "./launcher";

// TODO: run the packaged engine binary in a dedicated Hangar distro once packaging lands (phase 6).
export function spawnDevEngine(backendDir: string): EngineProcess {
  if (process.platform !== "win32") {
    return spawn("go", ["run", "./cmd/engine"], { cwd: backendDir });
  }

  const distro = process.env.HANGAR_WSL_DISTRO ?? "Ubuntu";

  return spawn("wsl.exe", ["-d", distro, "--cd", backendDir, "-e", "bash", "-lc", "exec go run ./cmd/engine"], {
    windowsHide: true,
  });
}
