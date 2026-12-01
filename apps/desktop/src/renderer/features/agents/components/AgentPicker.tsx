import type { AgentChoice } from "@openhangar/protocol/v1/agent";
import type { Agent } from "@openhangar/protocol/v1/model";
import { Bot } from "lucide-react";
import { useAgents } from "../hooks/useAgents";

export type AgentPick = Pick<Agent, "provider" | "model" | "mode" | "effort">;

type Props = { value?: AgentPick; onChange: (agent: AgentPick) => void };

export function AgentPicker({ value, onChange }: Props) {
  const { agents, isPending } = useAgents();
  const selected = agents.find((a) => a.provider === value?.provider);

  return (
    <>
      <label className="flex items-center gap-1.5 rounded-md border border-line px-2 py-1 focus-within:border-accent">
        <Bot aria-hidden className="size-3.5" />
        <span className="sr-only">Agent</span>
        <select
          value={value?.provider ?? ""}
          onChange={(e) => onChange({ provider: e.target.value, model: "", mode: "", effort: "" })}
          className="bg-transparent text-ink outline-none"
          disabled={isPending}
        >
          {isPending && <option value="">Finding agents…</option>}
          {agents.map((a) => (
            <option
              key={a.provider}
              value={a.provider}
              disabled={!a.installed}
              title={a.installed ? a.error : `Install with: ${a.installHint}`}
            >
              {a.installed ? a.displayName : `${a.displayName} (not installed)`}
            </option>
          ))}
        </select>
      </label>
      {selected && value && (
        <>
          <ChoiceSelect
            label="Model"
            choices={selected.models}
            value={value.model}
            onChange={(model) => onChange({ ...value, model })}
          />
          <ChoiceSelect
            label="Mode"
            choices={selected.modes}
            value={value.mode}
            onChange={(mode) => onChange({ ...value, mode })}
          />
          <ChoiceSelect
            label="Effort"
            choices={selected.efforts}
            value={value.effort}
            onChange={(effort) => onChange({ ...value, effort })}
          />
        </>
      )}
    </>
  );
}

type ChoiceProps = { label: string; choices: AgentChoice[]; value: string; onChange: (id: string) => void };

function ChoiceSelect({ label, choices, value, onChange }: ChoiceProps) {
  if (choices.length === 0) return null;

  return (
    <label className="flex items-center gap-1.5 rounded-md border border-line px-2 py-1 focus-within:border-accent">
      <span className="sr-only">{label}</span>
      <select value={value} onChange={(e) => onChange(e.target.value)} className="bg-transparent text-ink outline-none">
        <option value="">{label}: default</option>
        {choices.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </select>
    </label>
  );
}
