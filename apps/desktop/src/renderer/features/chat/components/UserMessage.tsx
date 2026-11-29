import type { UserMessage as Message } from "@openhangar/client";

type Props = { message: Message; queued?: boolean; showAuthor: boolean };

export function UserMessage({ message, queued, showAuthor }: Props) {
  return (
    <div
      className={`max-w-[80%] self-end rounded-lg px-3 py-2 ${queued ? "border border-dashed border-line text-muted" : "bg-hover"}`}
    >
      {(showAuthor || queued) && (
        <div className="mb-0.5 flex gap-3 text-xs text-muted">
          {/* TODO: show member names once Tower accounts exist; the author is a member id for now. */}
          {showAuthor && (
            <span className="max-w-40 truncate" title={message.author}>
              {message.author}
            </span>
          )}
          {queued && <span className="ml-auto text-warning">Queued</span>}
        </div>
      )}
      <p className="whitespace-pre-wrap wrap-anywhere">{message.text}</p>
    </div>
  );
}
