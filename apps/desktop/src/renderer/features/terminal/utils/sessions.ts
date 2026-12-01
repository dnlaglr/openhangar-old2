import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { TerminalService } from "@openhangar/protocol/v1/terminal";
import { FitAddon } from "@xterm/addon-fit";
import { WebglAddon } from "@xterm/addon-webgl";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { invalidate, transport } from "../../../shared/lib/rpc";
import { writer } from "./writer";

export const terminalClient = createClient(TerminalService, transport);

const reattachDelayMs = 1000;

// A session is one xterm and its stream. It lives outside React so streamed bytes go straight to xterm and
// switching tabs or workspaces doesn't replay the output.
type Session = {
  term: Terminal;
  fit: FitAddon;
  element: HTMLDivElement;
  abort: AbortController;
  opened: boolean;
};

const sessions = new Map<string, Session>();

function newSession(): Session {
  const css = getComputedStyle(document.documentElement);
  const term = new Terminal({
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
    fontSize: 12,
    cursorBlink: true,
    theme: {
      background: css.getPropertyValue("--color-surface"),
      foreground: css.getPropertyValue("--color-ink"),
      cursor: css.getPropertyValue("--color-ink"),
    },
  });
  // Ctrl+V pastes and Ctrl+C copies a selection, as in Windows terminals, instead of reaching the shell.
  term.attachCustomKeyEventHandler((e) => {
    if (e.type !== "keydown" || !e.ctrlKey) return true;
    const key = e.key.toLowerCase();
    if (key === "v") return false;
    if (key === "c" && term.hasSelection()) {
      void navigator.clipboard.writeText(term.getSelection());
      term.clearSelection();
      return false;
    }
    return true;
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  const element = document.createElement("div");
  element.className = "h-full w-full";

  return { term, fit, element, abort: new AbortController(), opened: false };
}

// show puts the session into container, opening xterm the first time, and fits it to the container.
function show(s: Session, container: HTMLElement) {
  if (s.element.parentElement !== container) container.replaceChildren(s.element);
  if (!s.opened) {
    s.term.open(s.element);
    try {
      const webgl = new WebglAddon();
      webgl.onContextLoss(() => webgl.dispose());
      s.term.loadAddon(webgl);
    } catch {
      // The DOM renderer takes over when WebGL is unavailable.
    }
    s.opened = true;
  }
  s.fit.fit();
}

export function showTerminal(id: string, container: HTMLElement) {
  const s = sessions.get(id);
  if (s) show(s, container);
}

export function fitTerminal(id: string) {
  const s = sessions.get(id);
  if (s?.opened && s.element.isConnected) s.fit.fit();
}

export function focusTerminal(id: string) {
  sessions.get(id)?.term.focus();
}

// createTerminal opens an xterm in container first, so the engine starts the process at the pane's real size.
export async function createTerminal(container: HTMLElement, workspaceId: string, preset = "", name = "") {
  const s = newSession();
  show(s, container);
  const { cols, rows } = s.fit.proposeDimensions() ?? { cols: 80, rows: 24 };
  try {
    const { terminal } = await terminalClient.createTerminal({ workspaceId, cols, rows, preset, name });
    if (!terminal) throw new ConnectError("engine returned no terminal", Code.Internal);
    start(terminal.id, s);
    return terminal.id;
  } catch (err) {
    s.element.remove();
    s.term.dispose();
    throw err;
  }
}

// attachTerminal starts watching a terminal the engine already runs, such as setup or one from before a reload.
export function attachTerminal(id: string) {
  if (!sessions.has(id)) start(id, newSession());
}

export function disposeTerminal(id: string) {
  const s = sessions.get(id);
  if (!s) return;
  sessions.delete(id);
  s.abort.abort();
  s.element.remove();
  s.term.dispose();
}

export function hasTerminal(id: string) {
  return sessions.has(id);
}

function start(id: string, s: Session) {
  sessions.set(id, s);
  const input = writer((data) => terminalClient.writeTerminal({ terminalId: id, data }));
  s.term.onData((data) => input(data));
  s.term.onBinary((data) => input(data, true));
  s.term.onResize(({ cols, rows }) => {
    terminalClient.resizeTerminal({ terminalId: id, cols, rows }).catch(() => {});
  });
  void stream(id, s);
}

async function stream(id: string, s: Session) {
  const { signal } = s.abort;
  while (!signal.aborted) {
    try {
      let first = true;
      for await (const m of terminalClient.attachTerminal({ terminalId: id }, { signal })) {
        if (first) {
          s.term.reset();
          first = false;
        }
        if (m.data.length > 0) s.term.write(m.data);
        if (m.exitCode !== undefined) {
          s.term.write(`\r\n\x1b[2m[exited with code ${m.exitCode}]\x1b[0m\r\n`);
          await invalidate(TerminalService.method.listTerminals);
          return;
        }
      }
    } catch (err) {
      if (signal.aborted || ConnectError.from(err).code === Code.NotFound) return;
    }
    await new Promise((resolve) => setTimeout(resolve, reattachDelayMs));
  }
}
