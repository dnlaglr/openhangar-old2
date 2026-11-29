import type { Turn } from "@openhangar/client";
import { memo } from "react";
import { Markdown } from "../../../shared/components/Markdown";
import { ToolGroup } from "./ToolGroup";
import { TurnFooter, Working } from "./TurnFooter";
import { UserMessage } from "./UserMessage";

type Props = { turn: Turn; showAuthors: boolean };

export const TurnView = memo(function TurnView({ turn, showAuthors }: Props) {
  const running = !turn.end;

  return (
    <section className="flex flex-col gap-3">
      {turn.messages.map((m) => (
        <UserMessage key={m.id} message={m} showAuthor={showAuthors} />
      ))}
      {turn.items.map((item) =>
        item.kind === "text" ? (
          <Markdown key={item.id} text={item.text} />
        ) : (
          <ToolGroup key={item.id} calls={item.calls} running={running} />
        ),
      )}
      {turn.end ? <TurnFooter end={turn.end} /> : <Working startedAt={turn.startedAt} />}
    </section>
  );
});
