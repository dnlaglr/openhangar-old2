import log from "electron-log/main";

export function initLog() {
  log.initialize({ preload: false, spyRendererConsole: true });
  log.errorHandler.startCatching();
}

export const engineLog = log.scope("engine");

export default log;
