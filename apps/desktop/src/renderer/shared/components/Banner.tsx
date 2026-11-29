import type { ReactNode } from "react";

const tones = {
  info: "bg-hover text-muted",
  warning: "bg-warning/10 text-warning",
  danger: "bg-danger/10 text-danger",
};

type Props = { tone?: keyof typeof tones; action?: ReactNode; children: ReactNode };

export function Banner({ tone = "info", action, children }: Props) {
  return (
    <div role="status" className={`flex items-center gap-3 border-b border-line px-4 py-2 ${tones[tone]}`}>
      <p className="min-w-0 flex-1 wrap-anywhere">{children}</p>
      {action}
    </div>
  );
}
