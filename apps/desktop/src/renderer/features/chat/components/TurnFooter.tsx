import { formatCost, formatDuration, formatUsage, type TurnEnd } from "@openhangar/client";
import { Outcome } from "@openhangar/protocol/v1/model";
import { CircleX, LoaderCircle, Square } from "lucide-react";
import { useNow } from "../../../shared/hooks/useNow";

export function TurnFooter({ end }: { end: TurnEnd }) {
  return (
    <div className="flex flex-col gap-1 border-t border-line pt-1.5 text-xs text-muted">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        {end.outcome === Outcome.INTERRUPTED && (
          <span className="flex items-center gap-1">
            <Square aria-hidden className="size-3" />
            Interrupted
          </span>
        )}
        {end.outcome === Outcome.FAILED && (
          <span className="flex items-center gap-1 text-danger">
            <CircleX aria-hidden className="size-3" />
            Failed
          </span>
        )}
        <span>{formatDuration(end.durationMs)}</span>
        {end.usage && <span>{formatUsage(end.usage)}</span>}
        {end.costUsd > 0 && <span>{formatCost(end.costUsd)}</span>}
      </div>
      {end.error && <p className="wrap-anywhere text-danger">{end.error}</p>}
    </div>
  );
}

export function Working({ startedAt }: { startedAt?: Date }) {
  const now = useNow(1000);

  return (
    <div role="status" className="flex items-center gap-1.5 text-xs text-muted">
      <LoaderCircle aria-hidden className="size-3.5 animate-spin text-accent" />
      Working{startedAt && ` · ${formatDuration(now.getTime() - startedAt.getTime())}`}
    </div>
  );
}
