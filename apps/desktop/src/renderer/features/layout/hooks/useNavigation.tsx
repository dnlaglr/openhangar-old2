import { createContext, type ReactNode, use, useEffect, useMemo, useReducer } from "react";
import { initialNavigation, type Navigation, type NavigationAction, navigate } from "../utils/navigation";

// TODO: move pins and open tabs to the engine if member preferences need to follow you across machines.
const storageKey = "hangar.navigation.v1";

type NavigationContext = {
  nav: Navigation;
  selectWorkspace: (projectId: string, workspaceId: string) => void;
  openChat: (projectId: string, workspaceId: string, chatId: string) => void;
  closeChat: (workspaceId: string, chatId: string) => void;
  cycleChat: (step: 1 | -1) => void;
  togglePin: (workspaceId: string) => void;
  newWorkspace: (projectId?: string) => void;
};

const Context = createContext<NavigationContext | undefined>(undefined);

function load(): Navigation {
  try {
    return { ...initialNavigation, ...JSON.parse(localStorage.getItem(storageKey) ?? "{}") };
  } catch {
    return initialNavigation;
  }
}

export function NavigationProvider({ children }: { children: ReactNode }) {
  const [nav, dispatch] = useReducer(navigate, undefined, load);

  useEffect(() => {
    try {
      localStorage.setItem(storageKey, JSON.stringify({ ...nav, composing: undefined }));
    } catch {}
  }, [nav]);

  const actions = useMemo(() => {
    const act = (action: NavigationAction) => dispatch(action);
    return {
      selectWorkspace: (projectId: string, workspaceId: string) =>
        act({ type: "selectWorkspace", projectId, workspaceId }),
      openChat: (projectId: string, workspaceId: string, chatId: string) =>
        act({ type: "openChat", projectId, workspaceId, chatId }),
      closeChat: (workspaceId: string, chatId: string) => act({ type: "closeChat", workspaceId, chatId }),
      cycleChat: (step: 1 | -1) => act({ type: "cycleChat", step }),
      togglePin: (workspaceId: string) => act({ type: "togglePin", workspaceId }),
      newWorkspace: (projectId?: string) => act({ type: "newWorkspace", projectId }),
    };
  }, []);
  const value = useMemo(() => ({ nav, ...actions }), [nav, actions]);

  return <Context value={value}>{children}</Context>;
}

export function useNavigation(): NavigationContext {
  const value = use(Context);
  if (!value) throw new Error("useNavigation needs a NavigationProvider");

  return value;
}
