import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";
import { createDraftMember } from "../utils/helpers.js";
import type { HydratedPokemonConfig, StoredLikeConfig } from "../utils/entityHydration.ts";

export interface ActiveTeamBridge {
  teamId: string;
  teamName: string;
  format: "singles" | "doubles" | string;
  members: HydratedPokemonConfig[];
  onAddFromBox: (boxConfig: HydratedPokemonConfig, targetSlot?: number | null, sourceEl?: Element | null) => boolean;
  onHighlightSlot?: (slot: number) => void;
}

export type EditorTarget =
  | {
      kind: "box";
      config: StoredLikeConfig;
      isNew: boolean;
    }
  | {
      kind: "teamMember";
      teamId: string;
      teamName: string;
      slot: number;
      config: StoredLikeConfig;
      isNew: boolean;
      onSaveMember: (updated: StoredLikeConfig) => void;
    };

interface OpenDrawerOptions {
  pickSlot?: number | null;
  resistType?: string;
}

interface BoxWorkspaceContextValue {
  route: string;
  drawerOpen: boolean;
  pickSlot: number | null;
  resistTypeFilter: string;
  managerOpen: boolean;
  editorTarget: EditorTarget | null;
  teamBridge: ActiveTeamBridge | null;
  openBoxDrawer: (opts?: OpenDrawerOptions) => void;
  closeBoxDrawer: () => void;
  toggleBoxDrawer: () => void;
  setPickSlot: (slot: number | null) => void;
  setResistTypeFilter: (type: string) => void;
  openBoxManager: () => void;
  closeBoxManager: () => void;
  openBoxEditor: (config?: StoredLikeConfig | null, isNew?: boolean) => void;
  openTeamMemberEditor: (target: Omit<Extract<EditorTarget, { kind: "teamMember" }>, "kind">) => void;
  closeEditor: () => void;
  registerTeamBridge: (bridge: ActiveTeamBridge | null) => void;
}

const BoxWorkspaceContext = createContext<BoxWorkspaceContextValue | null>(null);

export function BoxWorkspaceProvider({
  route,
  children,
}: {
  route: string;
  children: ReactNode;
}) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [pickSlot, setPickSlot] = useState<number | null>(null);
  const [resistTypeFilter, setResistTypeFilter] = useState("");
  const [managerOpen, setManagerOpen] = useState(false);
  const [editorTarget, setEditorTarget] = useState<EditorTarget | null>(null);
  const [teamBridge, setTeamBridge] = useState<ActiveTeamBridge | null>(null);

  const openBoxDrawer = useCallback((opts?: OpenDrawerOptions) => {
    if (opts && "pickSlot" in opts) {
      setPickSlot(opts.pickSlot ?? null);
    }
    if (opts && "resistType" in opts) {
      setResistTypeFilter(opts.resistType || "");
    }
    setDrawerOpen(true);
  }, []);

  const closeBoxDrawer = useCallback(() => {
    setDrawerOpen(false);
    setPickSlot(null);
  }, []);

  const toggleBoxDrawer = useCallback(() => {
    setDrawerOpen((prev) => {
      if (prev) setPickSlot(null);
      return !prev;
    });
  }, []);

  const openBoxManager = useCallback(() => {
    setManagerOpen(true);
  }, []);

  const closeBoxManager = useCallback(() => {
    setManagerOpen(false);
  }, []);

  const openBoxEditor = useCallback((config?: StoredLikeConfig | null, isNew = false) => {
    const initial: StoredLikeConfig = config ? { ...config } : { ...createDraftMember() };
    setEditorTarget({
      kind: "box",
      config: initial,
      isNew: isNew || !config?.configId,
    });
  }, []);

  const openTeamMemberEditor = useCallback(
    (target: Omit<Extract<EditorTarget, { kind: "teamMember" }>, "kind">) => {
      setEditorTarget({
        kind: "teamMember",
        ...target,
        config: { ...target.config },
      });
    },
    [],
  );

  const closeEditor = useCallback(() => {
    setEditorTarget(null);
  }, []);

  const registerTeamBridge = useCallback((bridge: ActiveTeamBridge | null) => {
    setTeamBridge(bridge);
    if (!bridge) {
      setPickSlot(null);
    }
  }, []);

  const value = useMemo<BoxWorkspaceContextValue>(
    () => ({
      route,
      drawerOpen,
      pickSlot,
      resistTypeFilter,
      managerOpen,
      editorTarget,
      teamBridge,
      openBoxDrawer,
      closeBoxDrawer,
      toggleBoxDrawer,
      setPickSlot,
      setResistTypeFilter,
      openBoxManager,
      closeBoxManager,
      openBoxEditor,
      openTeamMemberEditor,
      closeEditor,
      registerTeamBridge,
    }),
    [
      route,
      drawerOpen,
      pickSlot,
      resistTypeFilter,
      managerOpen,
      editorTarget,
      teamBridge,
      openBoxDrawer,
      closeBoxDrawer,
      toggleBoxDrawer,
      openBoxManager,
      closeBoxManager,
      openBoxEditor,
      openTeamMemberEditor,
      closeEditor,
      registerTeamBridge,
    ],
  );

  return (
    <BoxWorkspaceContext.Provider value={value}>
      {children}
    </BoxWorkspaceContext.Provider>
  );
}

export function useBoxWorkspace(): BoxWorkspaceContextValue {
  const ctx = useContext(BoxWorkspaceContext);
  if (!ctx) {
    throw new Error("useBoxWorkspace must be used within BoxWorkspaceProvider");
  }
  return ctx;
}
