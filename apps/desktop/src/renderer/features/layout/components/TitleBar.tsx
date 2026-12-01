import { useMutation, useQuery } from "@connectrpc/connect-query";
import { ChatService } from "@openhangar/protocol/v1/client";
import type { Chat, Workspace } from "@openhangar/protocol/v1/model";
import { MessageSquare, Plus, X } from "lucide-react";
import { useEffect, useEffectEvent } from "react";
import { invalidate } from "../../../shared/lib/rpc";
import { useDefaultAgent } from "../../agents/hooks/useAgents";
import { ActivityIcon } from "../../chat/components/ActivityIcon";
import { useActivity } from "../../chat/hooks/useChatFeed";
import { useNavigation } from "../hooks/useNavigation";

// Keeps tabs clear of the native window buttons that titleBarOverlay draws at the right edge.
const overlayInset = { paddingRight: "calc(100vw - env(titlebar-area-x, 0px) - env(titlebar-area-width, 100vw))" };

export function TitleBar({ workspace }: { workspace?: Workspace }) {
  return (
    <header style={overlayInset} className="drag flex min-w-0 items-stretch border-b border-line bg-chrome">
      {workspace ? (
        <ChatTabs workspace={workspace} />
      ) : (
        <span className="self-center px-4 font-medium">New workspace</span>
      )}
    </header>
  );
}

function ChatTabs({ workspace }: { workspace: Workspace }) {
  const { nav, openChat, cycleChat } = useNavigation();
  const { data } = useQuery(ChatService.method.listChats, { workspaceId: workspace.id });
  const chats = data?.chats ?? [];
  const tabs = nav.tabs[workspace.id];
  const open = (tabs?.open ?? []).flatMap((id) => chats.find((c) => c.id === id) ?? []);
  const active = chats.find((c) => c.id === tabs?.active);
  const defaultAgent = useDefaultAgent();

  const create = useMutation(ChatService.method.createChat, {
    onSuccess: async ({ chat }) => {
      await invalidate(ChatService.method.listChats);
      if (chat) openChat(workspace.projectId, workspace.id, chat.id);
    },
  });
  const newChat = () =>
    create.mutate({
      workspaceId: workspace.id,
      title: `Chat ${chats.length + 1}`,
      agent: active?.agent ?? defaultAgent,
    });
  const onKeyDown = useEffectEvent((e: KeyboardEvent) => {
    if (!e.ctrlKey) return;
    if (e.key === "Tab") {
      e.preventDefault();
      cycleChat(e.shiftKey ? -1 : 1);
    } else if (e.key.toLowerCase() === "t" && !e.shiftKey && !e.altKey) {
      e.preventDefault();
      newChat();
    }
  });

  useEffect(() => {
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  return (
    <>
      <h1 className="flex max-w-60 shrink-0 items-center truncate px-4 font-medium">{workspace.name}</h1>
      <div role="tablist" aria-label="Chats" className="flex min-w-0 items-stretch overflow-x-auto">
        {open.map((chat) => (
          <ChatTab key={chat.id} workspace={workspace} chat={chat} selected={chat.id === active?.id} />
        ))}
      </div>
      <button
        type="button"
        className="btn-icon no-drag mx-1 self-center"
        aria-label="New chat (Ctrl+T)"
        disabled={create.isPending}
        onClick={newChat}
      >
        <Plus aria-hidden className="size-4" />
      </button>
    </>
  );
}

function ChatTab({ workspace, chat, selected }: { workspace: Workspace; chat: Chat; selected: boolean }) {
  const { openChat, closeChat } = useNavigation();
  const activity = useActivity([chat.id]);
  const close = () => closeChat(workspace.id, chat.id);

  return (
    <div
      className={`no-drag group flex max-w-48 shrink-0 items-center gap-1 ps-3 pe-1 ${selected ? "text-ink shadow-[inset_0_-2px_0] shadow-ink" : "text-muted hover:text-ink"}`}
      onAuxClick={(e) => e.button === 1 && close()}
    >
      <button
        type="button"
        role="tab"
        aria-selected={selected}
        className="flex min-w-0 cursor-pointer items-center gap-1.5"
        onClick={() => openChat(workspace.projectId, workspace.id, chat.id)}
      >
        <ActivityIcon activity={activity} fallback={MessageSquare} />
        <span className="truncate">{chat.title}</span>
      </button>
      <button
        type="button"
        className={`btn-icon size-5 ${selected ? "" : "opacity-0 group-hover:opacity-100 focus-visible:opacity-100"}`}
        aria-label={`Close ${chat.title}`}
        onClick={close}
      >
        <X aria-hidden className="size-3" />
      </button>
    </div>
  );
}
