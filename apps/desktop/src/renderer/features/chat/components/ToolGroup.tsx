import { type ToolCall, toolSummary } from "@openhangar/client";
import {
  Bot,
  ChevronRight,
  CircleX,
  FileText,
  Globe,
  LoaderCircle,
  type LucideIcon,
  Pencil,
  Search,
  Terminal,
  Wrench,
} from "lucide-react";

const icons: Record<string, LucideIcon> = {
  Read: FileText,
  Write: Pencil,
  Edit: Pencil,
  MultiEdit: Pencil,
  Bash: Terminal,
  Grep: Search,
  Glob: Search,
  WebFetch: Globe,
  WebSearch: Globe,
  Task: Bot,
};

type Props = { calls: ToolCall[]; running: boolean };

export function ToolGroup({ calls, running }: Props) {
  const names = [...new Set(calls.map((c) => c.name))].join(" · ");
  const pending = running && calls.some((c) => !c.result);
  const failed = calls.some((c) => c.result?.isError);

  return (
    <details open={pending} className="group/tools text-muted">
      <summary className="flex cursor-pointer list-none items-center gap-1.5 rounded py-0.5 hover:text-ink">
        <ChevronRight aria-hidden className="size-3.5 transition-transform group-open/tools:rotate-90" />
        <span>
          {calls.length} tool {calls.length === 1 ? "call" : "calls"}
        </span>
        <span className="truncate font-mono text-xs">{names}</span>
        {pending && <LoaderCircle aria-label="Running" className="size-3.5 animate-spin text-accent" />}
        {failed && <CircleX aria-label="A tool call failed" className="size-3.5 text-danger" />}
      </summary>
      <ul className="mt-1 ml-1.5 flex flex-col gap-0.5 border-s border-line ps-3">
        {calls.map((call) => (
          <ToolCallRow key={call.id} call={call} running={running} />
        ))}
      </ul>
    </details>
  );
}

function ToolCallRow({ call, running }: { call: ToolCall; running: boolean }) {
  const Icon = icons[call.name] ?? Wrench;

  return (
    <li className={call.parentId ? "ps-5" : undefined}>
      <details className="group/call">
        <summary className="flex cursor-pointer list-none items-center gap-1.5 rounded py-0.5 hover:text-ink">
          <Icon aria-hidden className="size-3.5 shrink-0" />
          <span className="shrink-0">{call.name}</span>
          <span className="truncate font-mono text-xs">{toolSummary(call)}</span>
          {!call.result && running && (
            <LoaderCircle aria-label="Running" className="size-3.5 shrink-0 animate-spin text-accent" />
          )}
          {call.result?.isError && <CircleX aria-label="Failed" className="size-3.5 shrink-0 text-danger" />}
        </summary>
        <div className="my-1 flex flex-col gap-1">
          <Block text={JSON.stringify(call.input ?? {}, null, 2)} />
          {call.result && <Block text={call.result.output} error={call.result.isError} />}
        </div>
      </details>
    </li>
  );
}

function Block({ text, error }: { text: string; error?: boolean }) {
  return (
    <pre
      className={`max-h-64 overflow-auto rounded-md border border-line bg-chrome p-2 font-mono text-xs whitespace-pre-wrap wrap-anywhere ${error ? "text-danger" : "text-ink"}`}
    >
      {text || "(no output)"}
    </pre>
  );
}
