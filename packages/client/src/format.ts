import type { Agent, Usage } from "@openhangar/protocol/v1/model";
import type { ToolCall } from "./chatView";

const providerLabels: Record<string, string> = { "claude-code": "Claude Code" };

export function agentLabel(agent: Pick<Agent, "provider" | "model"> | undefined): string {
  if (!agent) return "";
  const provider = providerLabels[agent.provider] ?? agent.provider;

  return agent.model ? `${provider} · ${agent.model}` : provider;
}

export function formatDuration(ms: number): string {
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${s % 60}s`;

  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

export function formatTokens(n: number): string {
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${trimZero((n / 1000).toFixed(1))}k`;

  return `${trimZero((n / 1_000_000).toFixed(1))}M`;
}

export function formatUsage(usage: Usage): string {
  const input = usage.inputTokens + usage.cacheReadTokens + usage.cacheWriteTokens;

  return `${formatTokens(Number(input))} in · ${formatTokens(Number(usage.outputTokens))} out`;
}

export function formatCost(usd: number): string {
  return usd > 0 && usd < 0.01 ? "<$0.01" : `$${usd.toFixed(2)}`;
}

export function formatRelative(date: Date, now = new Date()): string {
  const s = Math.max(0, Math.floor((now.getTime() - date.getTime()) / 1000));
  if (s < 60) return "now";
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 86400) return `${Math.floor(s / 3600)}h`;

  return `${Math.floor(s / 86400)}d`;
}

const summaryKeys = ["file_path", "path", "command", "pattern", "url", "query", "description", "prompt"];

export function toolSummary(call: Pick<ToolCall, "input">): string {
  const key = summaryKeys.find((k) => typeof call.input?.[k] === "string");

  return key ? String(call.input?.[key]).split("\n")[0] : "";
}

export function projectNameFromUrl(url: string): string {
  const parts = url
    .trim()
    .replace(/\/+$/, "")
    .replace(/\.git$/, "")
    .split(/[/:]/)
    .filter(Boolean);

  return parts.slice(-2).join("/");
}

const maxWorkspaceName = 48;

export function workspaceNameFromPrompt(prompt: string): string {
  const line = prompt.trim().split("\n")[0].replace(/\s+/g, " ");
  if (line.length <= maxWorkspaceName) return line;
  const cut = line.slice(0, maxWorkspaceName);

  return cut.slice(0, cut.lastIndexOf(" ") > 0 ? cut.lastIndexOf(" ") : maxWorkspaceName);
}

function trimZero(n: string): string {
  return n.replace(/\.0$/, "");
}
