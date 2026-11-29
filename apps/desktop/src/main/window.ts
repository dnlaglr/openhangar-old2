import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { app, BrowserWindow, nativeTheme, shell, type TitleBarOverlay, type WebFrameMain } from "electron";

const devUrl = process.env.ELECTRON_RENDERER_URL;
const indexHtml = join(import.meta.dirname, "../renderer/index.html");

// Matches --color-chrome and --color-ink in the renderer so the native window buttons blend into the title bar.
function titleBarOverlay(): TitleBarOverlay {
  return nativeTheme.shouldUseDarkColors
    ? { color: "#0c0e12", symbolColor: "#f3f5f9", height: 35 }
    : { color: "#f4f5f7", symbolColor: "#0f1522", height: 35 };
}

export function isAppFrame(frame: WebFrameMain | null): boolean {
  if (!frame || frame.parent !== null) return false;
  const url = new URL(frame.url);

  return devUrl ? url.origin === new URL(devUrl).origin : url.protocol === "file:" && fileURLToPath(url) === indexHtml;
}

export function createWindow(): BrowserWindow {
  const window = new BrowserWindow({
    width: 1280,
    height: 800,
    show: false,
    titleBarStyle: "hidden",
    titleBarOverlay: titleBarOverlay(),
    icon: join(app.getAppPath(), "resources/icon.ico"),
    webPreferences: {
      preload: join(import.meta.dirname, "../preload/index.cjs"),
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
      webviewTag: false,
    },
  });

  window.once("ready-to-show", () => window.show());
  const syncTitleBar = () => window.setTitleBarOverlay(titleBarOverlay());
  nativeTheme.on("updated", syncTitleBar);
  window.once("closed", () => nativeTheme.off("updated", syncTitleBar));
  window.webContents.setWindowOpenHandler(({ url }) => {
    if (new URL(url).protocol === "https:") void shell.openExternal(url);
    return { action: "deny" };
  });
  window.webContents.on("will-navigate", (event) => event.preventDefault());

  if (devUrl) {
    void window.loadURL(devUrl);
  } else {
    void window.loadFile(indexHtml);
  }

  return window;
}
