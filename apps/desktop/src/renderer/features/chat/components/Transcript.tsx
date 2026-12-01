import type { ChatView } from "@openhangar/client";
import { ArrowDown } from "lucide-react";
import { useStickToBottom } from "../hooks/useStickToBottom";
import { TurnView } from "./TurnView";
import { UserMessage } from "./UserMessage";

export function Transcript({ chatId, view }: { chatId: string; view: ChatView }) {
  const { scrollRef, contentRef, atBottom, scrollToBottom } = useStickToBottom();
  const showAuthors = view.authors.length > 1;
  const empty = view.turns.length === 0 && view.queued.length === 0;

  return (
    <div className="relative min-h-0 flex-1">
      <div ref={scrollRef} className="h-full overflow-y-auto">
        <div ref={contentRef} className="mx-auto flex max-w-3xl flex-col gap-5 px-6 py-6">
          {empty && <p className="py-16 text-center text-muted">Send a message to start this chat.</p>}
          {view.turns.map((turn) => (
            <TurnView key={turn.id} chatId={chatId} turn={turn} showAuthors={showAuthors} />
          ))}
          {view.queued.map((m) => (
            <UserMessage key={m.id} message={m} queued showAuthor={showAuthors} />
          ))}
        </div>
      </div>
      {!atBottom && (
        <button
          type="button"
          onClick={scrollToBottom}
          aria-label="Jump to latest"
          className="btn absolute bottom-3 left-1/2 size-8 -translate-x-1/2 rounded-full border border-line bg-surface px-0 py-0 text-muted shadow-sm hover:text-ink"
        >
          <ArrowDown aria-hidden className="size-4" />
        </button>
      )}
    </div>
  );
}
