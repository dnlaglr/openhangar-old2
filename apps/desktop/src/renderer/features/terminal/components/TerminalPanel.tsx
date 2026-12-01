import { useQuery } from "@connectrpc/connect-query";
import type { Workspace } from "@openhangar/protocol/v1/model";
import { type Terminal, TerminalService } from "@openhangar/protocol/v1/terminal";
import { ChevronDown, ChevronUp, Play, Plus, RotateCw, Square, SquareTerminal, X } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Banner } from "../../../shared/components/Banner";
import { errorMessage, invalidate } from "../../../shared/lib/rpc";
import {
  attachTerminal,
  createTerminal,
  disposeTerminal,
  fitTerminal,
  focusTerminal,
  showTerminal,
  terminalClient,
} from "../utils/sessions";

const running = (t?: Terminal) => t !== undefined && t.exitCode === undefined;

function useTerminals(workspaceId: string) {
  const { data } = useQuery(TerminalService.method.listTerminals, { workspaceId });
  return data;
}

export function TerminalBanners({ workspace }: { workspace: Workspace }) {
  const data = useTerminals(workspace.id);
  const setup = data?.terminals.find((t) => t.name === "setup");

  return (
    <>
      {data?.configError && <Banner tone="danger">{data.configError}</Banner>}
      {running(setup) && <Banner>Running setup. Turns start once it finishes.</Banner>}
      {setup?.exitCode !== undefined && setup.exitCode !== 0 && (
        <Banner tone="warning">Setup exited with code {setup.exitCode}. Turns run anyway.</Banner>
      )}
    </>
  );
}

export function TerminalPanel({ workspace }: { workspace: Workspace }) {
  const data = useTerminals(workspace.id);
  const terminals = data?.terminals ?? [];
  const [selected, setSelected] = useState<string>();
  const [open, setOpen] = useState(true);
  const [error, setError] = useState<string>();
  const container = useRef<HTMLDivElement>(null);
  const known = useRef(new Set<string>());
  const active =
    terminals.find((t) => t.id === selected) ?? terminals.find((t) => t.name === "setup") ?? terminals.at(-1);
  const run = terminals.find((t) => t.name === "run");
  const activeId = active?.id;

  useEffect(() => {
    if (!data) return;
    const ids = new Set(data.terminals.map((t) => t.id));
    for (const id of known.current) if (!ids.has(id)) disposeTerminal(id);
    for (const id of ids) attachTerminal(id);
    known.current = ids;
  }, [data]);

  useLayoutEffect(() => {
    if (!open || !activeId || !container.current) return;
    attachTerminal(activeId);
    showTerminal(activeId, container.current);
    focusTerminal(activeId);
    const observer = new ResizeObserver(() => fitTerminal(activeId));
    observer.observe(container.current);
    return () => observer.disconnect();
  }, [open, activeId]);

  const act = async (fn: () => Promise<unknown>) => {
    setError(undefined);
    try {
      await fn();
    } catch (err) {
      setError(errorMessage(err));
    }
    await invalidate(TerminalService.method.listTerminals);
  };
  const start = (preset = "", name = "") =>
    act(async () => {
      flushSync(() => setOpen(true));
      if (!container.current) return;
      const id = await createTerminal(container.current, workspace.id, preset, name);
      await invalidate(TerminalService.method.listTerminals);
      setSelected(id);
    });
  const close = (id: string) =>
    act(async () => {
      await terminalClient.closeTerminal({ terminalId: id });
      disposeTerminal(id);
    });

  return (
    <section aria-label="Terminals" className="flex shrink-0 flex-col border-t border-line">
      <div className="flex h-8 min-w-0 items-center gap-1 bg-chrome px-2">
        <div role="tablist" aria-label="Terminals" className="flex min-w-0 items-stretch self-stretch overflow-x-auto">
          {terminals.map((t) => (
            <TerminalTab
              key={t.id}
              terminal={t}
              selected={open && t.id === activeId}
              onSelect={() => {
                setSelected(t.id);
                setOpen(true);
              }}
              onClose={() => close(t.id)}
            />
          ))}
        </div>
        <button
          type="button"
          className="btn-icon size-6"
          aria-label="New terminal"
          onClick={() => start("", shellName(terminals))}
        >
          <Plus aria-hidden className="size-3.5" />
        </button>
        {(data?.presets.length ?? 0) > 0 && (
          <select
            aria-label="Start a preset"
            className="rounded-md border border-line bg-surface px-1 py-0.5 text-xs"
            value=""
            onChange={(e) => start(e.target.value)}
          >
            <option value="" disabled>
              Preset…
            </option>
            {data?.presets.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
          </select>
        )}
        {error && <span className="min-w-0 truncate text-xs text-danger">{error}</span>}
        <div className="ml-auto flex items-center gap-1">
          {data?.runnable &&
            (running(run) && run ? (
              <>
                <button type="button" className="btn btn-ghost py-0.5 text-xs" onClick={() => close(run.id)}>
                  <Square aria-hidden className="size-3" /> Stop
                </button>
                <button type="button" className="btn btn-ghost py-0.5 text-xs" onClick={() => start("run")}>
                  <RotateCw aria-hidden className="size-3" /> Restart
                </button>
              </>
            ) : (
              <button type="button" className="btn btn-ghost py-0.5 text-xs" onClick={() => start("run")}>
                <Play aria-hidden className="size-3" /> Run
              </button>
            ))}
          {terminals.length > 0 && (
            <button
              type="button"
              className="btn-icon size-6"
              aria-label={open ? "Hide terminals" : "Show terminals"}
              aria-expanded={open}
              onClick={() => setOpen(!open)}
            >
              {open ? <ChevronDown aria-hidden className="size-3.5" /> : <ChevronUp aria-hidden className="size-3.5" />}
            </button>
          )}
        </div>
      </div>
      <div ref={container} hidden={!open || !active} className="h-64 bg-surface px-2 py-1" />
    </section>
  );
}

function TerminalTab(props: { terminal: Terminal; selected: boolean; onSelect: () => void; onClose: () => void }) {
  const { terminal, selected } = props;
  const failed = terminal.exitCode !== undefined && terminal.exitCode !== 0;

  return (
    <div
      className={`group flex max-w-40 shrink-0 items-center gap-1 ps-2 pe-0.5 text-xs ${selected ? "text-ink shadow-[inset_0_-2px_0] shadow-ink" : "text-muted hover:text-ink"}`}
      onAuxClick={(e) => e.button === 1 && props.onClose()}
    >
      <button
        type="button"
        role="tab"
        aria-selected={selected}
        className="flex min-w-0 cursor-pointer items-center gap-1"
        onClick={props.onSelect}
      >
        <SquareTerminal aria-hidden className={`size-3 shrink-0 ${failed ? "text-danger" : ""}`} />
        <span className={`truncate ${terminal.exitCode !== undefined ? "line-through decoration-muted" : ""}`}>
          {terminal.name}
        </span>
      </button>
      <button
        type="button"
        className={`btn-icon size-5 ${selected ? "" : "opacity-0 group-hover:opacity-100 focus-visible:opacity-100"}`}
        aria-label={`Close ${terminal.name}`}
        onClick={props.onClose}
      >
        <X aria-hidden className="size-3" />
      </button>
    </div>
  );
}

function shellName(terminals: Terminal[]) {
  const names = new Set(terminals.map((t) => t.name));
  let n = 1;
  while (names.has(n === 1 ? "shell" : `shell ${n}`)) n++;
  return n === 1 ? "shell" : `shell ${n}`;
}
