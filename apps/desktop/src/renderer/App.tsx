import { useEffect, useState } from "react";
import { EngineStatus } from "./features/engine/components/EngineStatus";
import { useEngineStatus } from "./features/engine/hooks/useEngineStatus";
import { Shell } from "./features/layout/components/Shell";
import { NavigationProvider } from "./features/layout/hooks/useNavigation";
import { queryClient } from "./shared/lib/rpc";

export function App() {
  const ready = useEngineStatus()?.state === "ready";
  const [started, setStarted] = useState(false);

  useEffect(() => {
    if (!ready) return;
    setStarted(true);
    void queryClient.invalidateQueries();
  }, [ready]);

  if (!started) return <EngineStatus />;

  return (
    <NavigationProvider>
      <Shell />
    </NavigationProvider>
  );
}
