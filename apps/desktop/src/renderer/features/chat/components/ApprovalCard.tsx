import { useMutation } from "@connectrpc/connect-query";
import type { Permission } from "@openhangar/client";
import { ChatService } from "@openhangar/protocol/v1/client";
import { ShieldQuestion } from "lucide-react";
import { errorMessage } from "../../../shared/lib/rpc";

type Props = { chatId: string; permission: Permission };

// Offers exactly the options the agent sent; Hangar adds none of its own.
export function ApprovalCard({ chatId, permission }: Props) {
  const respond = useMutation(ChatService.method.respondToPermission);
  const { resolved } = permission;
  const chosen = resolved && permission.options.find((o) => o.id === resolved.optionId);

  return (
    <div className="flex flex-col gap-2 rounded-md border border-line bg-chrome p-3">
      <div className="flex items-center gap-2">
        <ShieldQuestion aria-hidden className={`size-4 shrink-0 ${resolved ? "text-muted" : "text-warning"}`} />
        <span className="min-w-0 truncate font-medium">{permission.title || "The agent asks for permission"}</span>
      </div>
      {resolved ? (
        <p className="text-muted">
          {chosen ? `${chosen.name}${resolved.auto ? " (auto-approved)" : ""}` : "Cancelled"}
        </p>
      ) : (
        <div className="flex flex-wrap gap-2">
          {permission.options.map((o) => (
            <button
              key={o.id}
              type="button"
              className={`btn py-1 ${o.kind.startsWith("allow") ? "btn-primary" : "btn-ghost border border-line"}`}
              disabled={respond.isPending}
              onClick={() => respond.mutate({ chatId, requestId: permission.requestId, optionId: o.id })}
            >
              {o.name}
            </button>
          ))}
        </div>
      )}
      {respond.error && <p className="text-danger">{errorMessage(respond.error)}</p>}
    </div>
  );
}
