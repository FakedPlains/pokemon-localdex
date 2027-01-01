import { useEffect, useState } from "react";
import { getBox, getTeams } from "../utils/teamStorage.js";
import { BOX_CHANGED_EVENT, TEAMS_CHANGED_EVENT } from "../utils/boxFly.ts";
import {
  useHydratedConfigs,
  type HydratedPokemonConfig,
  type StoredLikeConfig,
  type UseHydratedConfigsOptions,
} from "../utils/entityHydration.ts";

export type BoxConfigItem = HydratedPokemonConfig;

export interface StoredTeam {
  teamId: string;
  name: string;
  format: "singles" | "doubles" | string;
  seasonId?: number | null;
  members: StoredLikeConfig[];
  createdAt?: number;
  updatedAt?: number;
}

export function useRawBoxStore(): { box: StoredLikeConfig[]; count: number } {
  const [box, setBox] = useState<StoredLikeConfig[]>(() => getBox());

  useEffect(() => {
    const refresh = () => setBox(getBox());
    window.addEventListener(BOX_CHANGED_EVENT, refresh);
    window.addEventListener("localdex-migration-done", refresh);
    window.addEventListener("storage", refresh);
    return () => {
      window.removeEventListener(BOX_CHANGED_EVENT, refresh);
      window.removeEventListener("localdex-migration-done", refresh);
      window.removeEventListener("storage", refresh);
    };
  }, []);

  return { box, count: box.length };
}

export function useBoxStore(options?: UseHydratedConfigsOptions): { box: BoxConfigItem[]; count: number; loading: boolean } {
  const { box: rawBox, count } = useRawBoxStore();
  const { items, loading } = useHydratedConfigs(rawBox, options);
  return { box: items, count, loading };
}

export function useTeamsStore(): { teams: StoredTeam[]; count: number } {
  const [teams, setTeams] = useState<StoredTeam[]>(() => getTeams());

  useEffect(() => {
    const refresh = () => setTeams(getTeams());
    window.addEventListener(TEAMS_CHANGED_EVENT, refresh);
    window.addEventListener("localdex-migration-done", refresh);
    window.addEventListener("storage", refresh);
    return () => {
      window.removeEventListener(TEAMS_CHANGED_EVENT, refresh);
      window.removeEventListener("localdex-migration-done", refresh);
      window.removeEventListener("storage", refresh);
    };
  }, []);

  return { teams, count: teams.length };
}
