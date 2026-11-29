import { Banner } from "../../../shared/components/Banner";
import { useEngineStatus } from "../hooks/useEngineStatus";

export function EngineBanner() {
  const status = useEngineStatus();

  switch (status?.state) {
    case "starting":
      return <Banner>Engine restarting…</Banner>;
    case "crashed":
      return (
        <Banner tone="danger">
          Engine stopped: {status.error}. Retrying in {Math.round(status.retryInMs / 1000)}s.
        </Banner>
      );
    case "failed":
      return (
        <Banner
          tone="danger"
          action={
            <button type="button" className="btn btn-ghost py-1" onClick={() => void window.hangar.engine.restart()}>
              Retry
            </button>
          }
        >
          Engine couldn't start: {status.error}
        </Banner>
      );
    default:
      return null;
  }
}
