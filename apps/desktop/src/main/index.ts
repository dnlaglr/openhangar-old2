import { join } from "node:path";
import { app, BrowserWindow, ipcMain, session } from "electron";
import { channels, type EngineStatus } from "../shared/ipc";
import { spawnDevEngine } from "./engine/command";
import { createLauncher } from "./engine/launcher";
import log, { engineLog, initLog } from "./log";
import { serveCall } from "./rpc/bridge";
import { createEngineTransport, type EngineTransport } from "./rpc/engineTransport";
import { createWindow, isAppFrame } from "./window";

initLog();

if (!app.requestSingleInstanceLock()) app.exit();

let engine: EngineTransport | undefined;

function broadcast(status: EngineStatus) {
  log.info("engine status", status);
  for (const window of BrowserWindow.getAllWindows()) {
    window.webContents.send(channels.engineStatus, status);
  }
}

const launcher = createLauncher({
  spawn: () => spawnDevEngine(join(app.getAppPath(), "../../backend")),
  log: (line) => engineLog.info(line),
  onStatus(status, handshake) {
    engine?.close();
    engine = handshake && createEngineTransport(handshake);
    broadcast(status);
  },
});

ipcMain.on(channels.rpc, (event, call) => {
  const [port] = event.ports;
  if (!port || !isAppFrame(event.senderFrame)) return;
  void serveCall(port, call, engine?.transport);
});
ipcMain.handle(channels.engineStatus, (event) => {
  if (!isAppFrame(event.senderFrame)) throw new Error("forbidden");
  return launcher.status();
});
ipcMain.handle(channels.engineRestart, (event) => {
  if (!isAppFrame(event.senderFrame)) throw new Error("forbidden");
  launcher.restart();
});

app.whenReady().then(() => {
  session.defaultSession.setPermissionRequestHandler((_wc, _permission, callback) => callback(false));
  launcher.start();
  createWindow();
});

app.on("window-all-closed", () => app.quit());

let stopping = false;
app.on("will-quit", (event) => {
  if (stopping) return;
  stopping = true;
  event.preventDefault();
  void launcher.stop().finally(() => app.quit());
});
