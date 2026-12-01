import { useQuery } from "@connectrpc/connect-query";
import { ChatService } from "@openhangar/protocol/v1/client";
import type { Workspace } from "@openhangar/protocol/v1/model";
import { useEffect } from "react";
import { ChatPane } from "../../chat/components/ChatPane";
import { useNavigation } from "../../layout/hooks/useNavigation";

export function WorkspaceView({ workspace }: { workspace: Workspace }) {
  const { nav, openChat } = useNavigation();
  const { data } = useQuery(ChatService.method.listChats, { workspaceId: workspace.id });
  const chats = data?.chats ?? [];
  const activeId = nav.tabs[workspace.id]?.active;
  const active = chats.find((c) => c.id === activeId);
  const fallback = chats.at(-1);

  useEffect(() => {
    if (!active && fallback) openChat(workspace.projectId, workspace.id, fallback.id);
  }, [active, fallback, openChat, workspace]);

  return active && <ChatPane key={active.id} chat={active} />;
}
