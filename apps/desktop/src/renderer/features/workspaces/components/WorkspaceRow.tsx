import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { formatRelative } from "@openhangar/client";
import { ChatService } from "@openhangar/protocol/v1/client";
import { type Chat, type Workspace, WorkspaceStatus } from "@openhangar/protocol/v1/model";
import { GitBranch, MessageSquare, Moon, Pin, PinOff } from "lucide-react";
import { ActivityIcon, QueuedDot } from "../../chat/components/ActivityIcon";
import { useActivity } from "../../chat/hooks/useChatFeed";
import { useNavigation } from "../../layout/hooks/useNavigation";

const rowClass = "flex w-full min-w-0 cursor-pointer items-center gap-2 rounded-md px-2 py-1 text-start";

export function WorkspaceRow({ workspace }: { workspace: Workspace }) {
  const { nav, selectWorkspace, togglePin } = useNavigation();
  const selected = nav.workspaceId === workspace.id && !nav.composing;
  const pinned = nav.pinned.includes(workspace.id);
  const activity = useActivity(nav.tabs[workspace.id]?.open ?? []);
  const idle = workspace.status === WorkspaceStatus.IDLE;
  const PinIcon = pinned ? PinOff : Pin;

  return (
    <li>
      <div
        className={`group flex items-center rounded-md ${selected ? "bg-hover text-ink" : "text-muted hover:bg-hover/60"}`}
      >
        <button
          type="button"
          aria-current={selected ? "page" : undefined}
          className={rowClass}
          onClick={() => selectWorkspace(workspace.projectId, workspace.id)}
        >
          <ActivityIcon activity={activity} fallback={idle ? Moon : GitBranch} />
          <span className="truncate">{workspace.name}</span>
          <QueuedDot activity={activity} />
          {workspace.updatedAt && (
            <time className="ml-auto shrink-0 text-xs text-muted group-hover:hidden">
              {formatRelative(timestampDate(workspace.updatedAt))}
            </time>
          )}
        </button>
        <button
          type="button"
          aria-label={pinned ? `Unpin ${workspace.name}` : `Pin ${workspace.name}`}
          className="btn-icon me-0.5 hidden size-6 shrink-0 group-focus-within:inline-flex group-hover:inline-flex"
          onClick={() => togglePin(workspace.id)}
        >
          <PinIcon aria-hidden className="size-3.5" />
        </button>
      </div>
      {selected && <WorkspaceChats workspace={workspace} />}
    </li>
  );
}

function WorkspaceChats({ workspace }: { workspace: Workspace }) {
  const { data } = useQuery(ChatService.method.listChats, { workspaceId: workspace.id });
  const chats = data?.chats ?? [];
  if (chats.length < 2) return null;

  return (
    <ul className="mt-0.5 mb-1 flex flex-col gap-px">
      {chats.map((chat) => (
        <ChatRow key={chat.id} workspace={workspace} chat={chat} />
      ))}
    </ul>
  );
}

function ChatRow({ workspace, chat }: { workspace: Workspace; chat: Chat }) {
  const { nav, openChat } = useNavigation();
  const active = nav.tabs[workspace.id]?.active === chat.id;
  const activity = useActivity([chat.id]);

  return (
    <li>
      <button
        type="button"
        aria-current={active ? "page" : undefined}
        className={`${rowClass} ps-7 ${active ? "text-ink" : "text-muted hover:text-ink"}`}
        onClick={() => openChat(workspace.projectId, workspace.id, chat.id)}
      >
        <ActivityIcon activity={activity} fallback={MessageSquare} />
        <span className="truncate">{chat.title}</span>
        <QueuedDot activity={activity} />
      </button>
    </li>
  );
}
