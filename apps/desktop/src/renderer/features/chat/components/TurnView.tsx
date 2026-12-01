import type { Turn } from "@openhangar/client";
import { memo } from "react";
import { Markdown } from "../../../shared/components/Markdown";
import { ApprovalCard } from "./ApprovalCard";
import { ToolGroup } from "./ToolGroup";
import { TurnFooter, Working } from "./TurnFooter";
import { UserMessage } from "./UserMessage";

type Props = { chatId: string; turn: Turn; showAuthors: boolean };

export const TurnView = memo(function TurnView({ chatId, turn, showAuthors }: Props) {
  const running = !turn.end;

  return (
    <section className="flex flex-col gap-3">
      {turn.messages.map((m) => (
        <UserMessage key={m.id} message={m} showAuthor={showAuthors} />
      ))}
      {turn.items.map((item) => {
        switch (item.kind) {
          case "text":
            return <Markdown key={item.id} text={item.text} />;
          case "tools":
            return <ToolGroup key={item.id} calls={item.calls} running={running} />;
          case "permission":
            return <ApprovalCard key={item.id} chatId={chatId} permission={item.permission} />;
          default:
            return (
              <p key={item.id} className="text-muted text-xs">
                {item.text}
              </p>
            );
        }
      })}
      {turn.streaming && <Markdown text={turn.streaming} />}
      {turn.end ? <TurnFooter end={turn.end} /> : <Working startedAt={turn.startedAt} />}
    </section>
  );
});
