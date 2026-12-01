import { useQuery } from "@connectrpc/connect-query";
import type { AgentInfo } from "@openhangar/protocol/v1/agent";
import { AgentService } from "@openhangar/protocol/v1/agent";
import type { AgentPick } from "../components/AgentPicker";

// Listing probes each installed agent once per engine run, so results stay fresh for the session.
export function useAgents(): { agents: AgentInfo[]; isPending: boolean } {
  const { data, isPending } = useQuery(AgentService.method.listAgents, {}, { staleTime: Number.POSITIVE_INFINITY });

  return { agents: data?.agents ?? [], isPending };
}

export function useDefaultAgent(): AgentPick | undefined {
  const { agents } = useAgents();
  const first = agents.find((a) => a.installed);

  return first && { provider: first.provider, model: "", mode: "", effort: "" };
}
