export type ChatTabs = { open: string[]; active?: string };

export type Navigation = {
  projectId?: string;
  workspaceId?: string;
  composing?: { projectId?: string };
  tabs: Record<string, ChatTabs>;
  pinned: string[];
};

export type NavigationAction =
  | { type: "selectWorkspace"; projectId: string; workspaceId: string }
  | { type: "openChat"; projectId: string; workspaceId: string; chatId: string }
  | { type: "closeChat"; workspaceId: string; chatId: string }
  | { type: "cycleChat"; step: 1 | -1 }
  | { type: "togglePin"; workspaceId: string }
  | { type: "newWorkspace"; projectId?: string };

export const initialNavigation: Navigation = { tabs: {}, pinned: [] };

export function navigate(nav: Navigation, action: NavigationAction): Navigation {
  switch (action.type) {
    case "selectWorkspace":
      return { ...nav, projectId: action.projectId, workspaceId: action.workspaceId, composing: undefined };
    case "openChat": {
      const tabs = nav.tabs[action.workspaceId] ?? { open: [] };
      const open = tabs.open.includes(action.chatId) ? tabs.open : [...tabs.open, action.chatId];
      return {
        ...navigate(nav, { ...action, type: "selectWorkspace" }),
        tabs: { ...nav.tabs, [action.workspaceId]: { open, active: action.chatId } },
      };
    }
    case "closeChat": {
      const tabs = nav.tabs[action.workspaceId];
      if (!tabs) return nav;
      const i = tabs.open.indexOf(action.chatId);
      const open = tabs.open.filter((id) => id !== action.chatId);
      const active = tabs.active === action.chatId ? open[Math.min(i, open.length - 1)] : tabs.active;
      return { ...nav, tabs: { ...nav.tabs, [action.workspaceId]: { open, active } } };
    }
    case "cycleChat": {
      const tabs = nav.workspaceId ? nav.tabs[nav.workspaceId] : undefined;
      if (!nav.workspaceId || !tabs?.open.length) return nav;
      const i = tabs.active ? tabs.open.indexOf(tabs.active) : -1;
      const active = tabs.open.at((i + action.step) % tabs.open.length);
      return { ...nav, tabs: { ...nav.tabs, [nav.workspaceId]: { ...tabs, active } } };
    }
    case "togglePin": {
      const pinned = nav.pinned.includes(action.workspaceId)
        ? nav.pinned.filter((id) => id !== action.workspaceId)
        : [...nav.pinned, action.workspaceId];
      return { ...nav, pinned };
    }
    case "newWorkspace":
      return { ...nav, composing: { projectId: action.projectId } };
  }
}
