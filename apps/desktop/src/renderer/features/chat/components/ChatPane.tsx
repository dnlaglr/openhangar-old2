import { useMutation } from "@connectrpc/connect-query";
import { agentLabel, emptyChat, runningTurn } from "@openhangar/client";
import { ChatService } from "@openhangar/protocol/v1/client";
import type { Chat } from "@openhangar/protocol/v1/model";
import { Banner } from "../../../shared/components/Banner";
import { Composer } from "../../../shared/components/Composer";
import { errorMessage } from "../../../shared/lib/rpc";
import { useEngineReady } from "../../engine/hooks/useEngineStatus";
import { reopenChatFeed, useChatFeed } from "../hooks/useChatFeed";
import { Transcript } from "./Transcript";

export function ChatPane({ chat }: { chat: Chat }) {
  const feed = useChatFeed(chat.id);
  const ready = useEngineReady();
  const post = useMutation(ChatService.method.postMessage);
  const interrupt = useMutation(ChatService.method.interruptTurn);
  const view = feed?.view ?? emptyChat;
  const actionError = post.error ?? interrupt.error;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {feed?.state === "failed" && (
        <Banner
          tone="danger"
          action={
            <button type="button" className="btn btn-ghost py-1" onClick={() => reopenChatFeed(chat.id)}>
              Retry
            </button>
          }
        >
          Couldn't load this chat: {feed.error?.rawMessage}
        </Banner>
      )}
      {feed?.state === "reconnecting" && ready && <Banner>Reconnecting…</Banner>}
      <Transcript chatId={chat.id} view={view} />
      <div className="mx-auto w-full max-w-3xl px-6 pb-4">
        <Composer
          draftKey={chat.id}
          placeholder={runningTurn(view) ? "Message the agent, it joins the next turn" : "Message the agent"}
          autoFocus
          running={Boolean(runningTurn(view))}
          disabledReason={ready ? undefined : "Waiting for the engine"}
          error={actionError ? errorMessage(actionError) : undefined}
          onSend={(text) => post.mutateAsync({ chatId: chat.id, text })}
          onStop={() => interrupt.mutate({ chatId: chat.id })}
          chips={<span className="rounded-md border border-line px-2 py-0.5">{agentLabel(chat.agent)}</span>}
        />
      </div>
    </div>
  );
}
