import { useMutation } from "@connectrpc/connect-query";
import { WorkspaceService } from "@openhangar/protocol/v1/client";
import type { Workspace } from "@openhangar/protocol/v1/model";
import { Banner } from "../../../shared/components/Banner";
import { errorMessage, invalidate } from "../../../shared/lib/rpc";

export function IdleBanner({ workspace }: { workspace: Workspace }) {
  const activate = useMutation(WorkspaceService.method.activateWorkspace, {
    onSuccess: () => invalidate(WorkspaceService.method.listWorkspaces),
  });

  return (
    <Banner
      tone="warning"
      action={
        <button
          type="button"
          className="btn btn-ghost py-1"
          disabled={activate.isPending}
          onClick={() => activate.mutate({ workspaceId: workspace.id })}
        >
          Activate
        </button>
      }
    >
      {activate.error
        ? `Couldn't activate: ${errorMessage(activate.error)}`
        : "This workspace is idle. Messages wait until you activate it."}
    </Banner>
  );
}
