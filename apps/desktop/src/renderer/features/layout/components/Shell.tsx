import markLight from "@brand/mark.svg";
import markDark from "@brand/mark-dark.svg";
import { useState } from "react";
import { useRetainedChatFeeds } from "../../chat/hooks/useChatFeed";
import { EngineBanner } from "../../engine/components/EngineBanner";
import { AddProjectDialog } from "../../projects/components/AddProjectDialog";
import { NewWorkspace } from "../../workspaces/components/NewWorkspace";
import { WorkspaceView } from "../../workspaces/components/WorkspaceView";
import { useWorkspaceTree } from "../../workspaces/hooks/useWorkspaces";
import { useNavigation } from "../hooks/useNavigation";
import { Sidebar } from "./Sidebar";
import { TitleBar } from "./TitleBar";

export function Shell() {
  const { nav, newWorkspace } = useNavigation();
  const { groups, isPending } = useWorkspaceTree();
  const [addingProject, setAddingProject] = useState(false);
  const workspace = nav.composing
    ? undefined
    : groups.flatMap((g) => g.workspaces).find((w) => w.id === nav.workspaceId);

  useRetainedChatFeeds(Object.values(nav.tabs).flatMap((t) => t.open));

  return (
    <div className="grid h-full grid-cols-[15.5rem_minmax(0,1fr)] grid-rows-[36px_minmax(0,1fr)]">
      <div className="drag flex items-center gap-2 border-e border-line bg-chrome px-4">
        <picture>
          <source srcSet={markDark} media="(prefers-color-scheme: dark)" />
          <img src={markLight} alt="" width={16} height={16} />
        </picture>
        <span className="font-semibold">Hangar</span>
      </div>
      <TitleBar workspace={workspace} />
      <Sidebar groups={groups} onAddProject={() => setAddingProject(true)} />
      <main className="flex min-h-0 flex-col">
        <EngineBanner />
        {workspace ? (
          <WorkspaceView key={workspace.id} workspace={workspace} />
        ) : isPending ? null : (
          <NewWorkspace
            key={nav.composing?.projectId}
            projects={groups.map((g) => g.project)}
            onAddProject={() => setAddingProject(true)}
          />
        )}
      </main>
      <AddProjectDialog
        open={addingProject}
        onClose={() => setAddingProject(false)}
        onAdded={(project) => {
          setAddingProject(false);
          newWorkspace(project.id);
        }}
      />
    </div>
  );
}
