import { CircleX, LoaderCircle, type LucideIcon } from "lucide-react";
import type { Activity } from "../hooks/useChatFeed";

export function ActivityIcon({ activity, fallback: Fallback }: { activity?: Activity; fallback: LucideIcon }) {
  switch (activity) {
    case "running":
      return <LoaderCircle aria-label="Working" className="size-3.5 shrink-0 animate-spin text-accent" />;
    case "failed":
      return <CircleX aria-label="Last turn failed" className="size-3.5 shrink-0 text-danger" />;
    default:
      return <Fallback aria-hidden className="size-3.5 shrink-0" />;
  }
}

export function QueuedDot({ activity }: { activity?: Activity }) {
  if (activity !== "queued") return null;

  return <span role="img" aria-label="Queued messages" className="size-1.5 shrink-0 rounded-full bg-accent" />;
}
