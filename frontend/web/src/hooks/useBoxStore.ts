import { useEffect, useState } from "react";
import { getBox } from "../utils/teamStorage.js";
import { BOX_CHANGED_EVENT } from "../utils/boxFly.ts";

export interface BoxConfigItem {
  configId?: string;
  pokemonId?: string;
  nameZh?: string;
  configName?: string;
  formName?: string;
  formId?: string | number;
  imageUrl?: string;
  itemName?: string;
  abilityName?: string;
  primaryType?: string;
  secondaryType?: string;
  [key: string]: unknown;
}

export function useBoxStore(): { box: BoxConfigItem[]; count: number } {
  const [box, setBox] = useState<BoxConfigItem[]>(() => getBox());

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
