import { useMutation } from "@connectrpc/connect-query";
import { workspaceNameFromPrompt } from "@openhangar/client";
import { WorkspaceService } from "@openhangar/protocol/v1/client";
import type { Project } from "@openhangar/protocol/v1/model";
import { FolderGit2, GitBranch } from "lucide-react";
import { useState } from "react";
import { Composer, seedDraft } from "../../../shared/components/Composer";
import { chatClient, errorMessage, invalidate } from "../../../shared/lib/rpc";
import { type AgentPick, AgentPicker } from "../../agents/components/AgentPicker";
import { useDefaultAgent } from "../../agents/hooks/useAgents";
import { useEngineReady } from "../../engine/hooks/useEngineStatus";
import { useNavigation } from "../../layout/hooks/useNavigation";

type Props = { projects: Project[]; onAddProject: () => void };

export function NewWorkspace({ projects, onAddProject }: Props) {
  const { nav, openChat } = useNavigation();
  const ready = useEngineReady();
  const [projectId, setProjectId] = useState(nav.composing?.projectId ?? nav.projectId ?? projects[0]?.id);
  const [name, setName] = useState("");
  const [error, setError] = useState<string>();
  const defaultAgent = useDefaultAgent();
  const [picked, setPicked] = useState<AgentPick>();
  const agent = picked ?? defaultAgent;
  const create = useMutation(WorkspaceService.method.createWorkspace);
  const project = projects.find((p) => p.id === projectId) ?? projects[0];

  if (!project) {
    return (
      <div className="m-auto flex max-w-sm flex-col items-center gap-3 text-center">
        <h1 className="text-base font-semibold">Add your first project</h1>
        <p className="text-muted">Hangar clones the repository, then each workspace gets its own branch and sandbox.</p>
        <button type="button" className="btn btn-primary" onClick={onAddProject}>
          Add project
        </button>
      </div>
    );
  }

  const start = async (prompt: string) => {
    setError(undefined);
    try {
      const created = await create.mutateAsync({
        projectId: project.id,
        name: name.trim() || workspaceNameFromPrompt(prompt),
        agent,
      });
      const { workspace, chat } = created;
      if (!workspace || !chat) throw new Error("the engine returned no workspace");
      await invalidate(WorkspaceService.method.listWorkspaces);
      await chatClient.postMessage({ chatId: chat.id, text: prompt }).catch(() => seedDraft(chat.id, prompt));
      openChat(workspace.projectId, workspace.id, chat.id);
    } catch (err) {
      setError(errorMessage(err));
      throw err;
    }
  };

  return (
    <div className="m-auto w-[min(40rem,calc(100%-3rem))]">
      <Composer
        draftKey="new-workspace"
        placeholder="What should the agent work on?"
        autoFocus
        disabledReason={!ready ? "Waiting for the engine" : agent ? undefined : "Install an agent to start"}
        error={error}
        onSend={start}
      />
      <div className="mt-2 flex flex-wrap gap-2 text-xs text-muted">
        <AgentPicker value={agent} onChange={setPicked} />
        <label className="flex items-center gap-1.5 rounded-md border border-line px-2 py-1 focus-within:border-accent">
          <FolderGit2 aria-hidden className="size-3.5" />
          <span className="sr-only">Project</span>
          <select
            value={project.id}
            onChange={(e) => setProjectId(e.target.value)}
            className="bg-transparent text-ink outline-none"
          >
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="flex min-w-48 flex-1 items-center gap-1.5 rounded-md border border-line px-2 py-1 focus-within:border-accent">
          <GitBranch aria-hidden className="size-3.5" />
          <span className="sr-only">Workspace name</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Workspace name, from your message by default"
            className="w-full bg-transparent text-ink outline-none placeholder:text-muted"
          />
        </label>
      </div>
    </div>
  );
}
