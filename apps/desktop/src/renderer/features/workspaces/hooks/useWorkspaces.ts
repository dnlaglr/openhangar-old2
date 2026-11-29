import { createQueryOptions, useQuery, useTransport } from "@connectrpc/connect-query";
import { ProjectService, WorkspaceService } from "@openhangar/protocol/v1/client";
import { type Project, type Workspace, WorkspaceStatus } from "@openhangar/protocol/v1/model";
import { useQueries } from "@tanstack/react-query";

export type ProjectGroup = { project: Project; workspaces: Workspace[] };

const visible = (w: Workspace) => w.status !== WorkspaceStatus.ARCHIVED;

export function useWorkspaceTree(): { groups: ProjectGroup[]; isPending: boolean } {
  const transport = useTransport();
  const projects = useQuery(ProjectService.method.listProjects, {});
  const list = projects.data?.projects ?? [];
  const workspaces = useQueries({
    queries: list.map((p) =>
      createQueryOptions(WorkspaceService.method.listWorkspaces, { projectId: p.id }, { transport }),
    ),
  });

  return {
    groups: list.map((project, i) => ({
      project,
      workspaces: (workspaces[i]?.data?.workspaces ?? []).filter(visible),
    })),
    isPending: projects.isPending || workspaces.some((q) => q.isPending),
  };
}
