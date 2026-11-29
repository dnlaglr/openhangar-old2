import markLight from "@brand/mark.svg";
import markDark from "@brand/mark-dark.svg";
import { useEngineStatus } from "../hooks/useEngineStatus";

const labels = {
  starting: "Starting engine…",
  ready: "Engine ready",
  crashed: "Engine stopped",
  failed: "Engine could not start",
} as const;

export function EngineStatus() {
  const status = useEngineStatus();

  return (
    <main className="relative grid min-h-screen place-content-center justify-items-center gap-2 text-center">
      <div className="drag absolute inset-x-0 top-0 h-9" />
      <picture>
        <source srcSet={markDark} media="(prefers-color-scheme: dark)" />
        <img src={markLight} alt="" width={64} height={64} />
      </picture>
      <h1 className="mt-2 text-2xl font-semibold">Hangar</h1>
      <p role="status" className={status?.state === "ready" ? "text-accent" : "text-muted"}>
        {status ? labels[status.state] : labels.starting}
      </p>
      {status?.state === "crashed" && (
        <p className="max-w-xl wrap-anywhere text-danger">
          {status.error}. Retrying in {Math.round(status.retryInMs / 1000)}s.
        </p>
      )}
      {status?.state === "failed" && (
        <>
          <p className="max-w-xl wrap-anywhere text-danger">{status.error}</p>
          <button
            type="button"
            className="mt-2 cursor-pointer rounded-md bg-accent px-4 py-1.5 text-surface"
            onClick={() => void window.hangar.engine.restart()}
          >
            Retry
          </button>
        </>
      )}
    </main>
  );
}
