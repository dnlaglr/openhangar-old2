import type { Workspace } from "@openhangar/protocol/v1/model";
import { Plus, Search, SquarePen } from "lucide-react";
import { type ReactNode, useState } from "react";
import { useEngineStatus } from "../../engine/hooks/useEngineStatus";
import { WorkspaceRow } from "../../workspaces/components/WorkspaceRow";
import type { ProjectGroup } from "../../workspaces/hooks/useWorkspaces";
import { useNavigation } from "../hooks/useNavigation";

type Props = { groups: ProjectGroup[]; onAddProject: () => void };

export function Sidebar({ groups, onAddProject }: Props) {
  const { nav, newWorkspace } = useNavigation();
  const [query, setQuery] = useState("");
  const needle = query.trim().toLowerCase();
  const matches = (w: Workspace) => w.name.toLowerCase().includes(needle);
  const isPinned = (w: Workspace) => nav.pinned.includes(w.id);
  const pinned = groups.flatMap((g) => g.workspaces.filter(isPinned)).filter(matches);

  return (
    <nav aria-label="Workspaces" className="flex min-h-0 flex-col border-e border-line bg-chrome">
      <div className="flex gap-1 px-2 pt-1 pb-2">
        <label className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md border border-line px-2 text-muted focus-within:border-accent">
          <Search aria-hidden className="size-3.5 shrink-0" />
          <span className="sr-only">Search workspaces</span>
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search"
            className="min-w-0 flex-1 bg-transparent py-1 text-ink outline-none placeholder:text-muted"
          />
        </label>
        <button type="button" className="btn-icon" aria-label="New workspace" onClick={() => newWorkspace()}>
          <SquarePen aria-hidden className="size-4" />
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        {pinned.length > 0 && <Section title="Pinned" workspaces={pinned} />}
        {groups.map(({ project, workspaces }) => {
          const shown = workspaces.filter((w) => !isPinned(w) && matches(w));
          if (needle && shown.length === 0) return null;
          return (
            <Section
              key={project.id}
              title={project.name}
              workspaces={shown}
              action={
                <button
                  type="button"
                  className="btn-icon size-5 opacity-0 group-hover/section:opacity-100 focus-visible:opacity-100"
                  aria-label={`New workspace in ${project.name}`}
                  onClick={() => newWorkspace(project.id)}
                >
                  <Plus aria-hidden className="size-3.5" />
                </button>
              }
            />
          );
        })}
      </div>
      <footer className="flex items-center justify-between border-t border-line px-3 py-2 text-xs text-muted">
        <button type="button" className="btn btn-ghost -ms-2 px-2 py-1 text-xs" onClick={onAddProject}>
          <Plus aria-hidden className="size-3.5" />
          Add project
        </button>
        <EngineDot />
      </footer>
    </nav>
  );
}

function Section({ title, workspaces, action }: { title: string; workspaces: Workspace[]; action?: ReactNode }) {
  return (
    <section className="group/section mt-3 first:mt-1">
      <h2 className="flex items-center justify-between px-2 pb-1 text-xs text-muted">
        <span className="truncate">{title}</span>
        {action}
      </h2>
      <ul className="flex flex-col gap-px">
        {workspaces.map((w) => (
          <WorkspaceRow key={w.id} workspace={w} />
        ))}
      </ul>
    </section>
  );
}

const engineDots = { starting: "bg-warning", ready: "bg-success", crashed: "bg-danger", failed: "bg-danger" };

function EngineDot() {
  const state = useEngineStatus()?.state ?? "starting";

  return (
    <span className="flex items-center gap-1.5" title={`Engine ${state}`}>
      <span aria-hidden className={`size-1.5 rounded-full ${engineDots[state]}`} />
      Engine
    </span>
  );
}
