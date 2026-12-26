export const BOX_CHANGED_EVENT = "localdex-box-changed";
export const TEAMS_CHANGED_EVENT = "localdex-teams-changed";
export const BOX_FLY_EVENT = "localdex-box-fly";

export interface BoxFlyDetail {
  imageUrl?: string;
  fromRect?: DOMRect | null;
  toSelector?: string;
  toRect?: DOMRect | null;
}

export function notifyBoxChanged(): void {
  window.dispatchEvent(new CustomEvent(BOX_CHANGED_EVENT));
}

export function notifyTeamsChanged(): void {
  window.dispatchEvent(new CustomEvent(TEAMS_CHANGED_EVENT));
}

export function flyPokemonToBox(options: { imageUrl?: string; fromEl?: Element | null }): void {
  const fromRect = options.fromEl?.getBoundingClientRect() ?? null;
  window.dispatchEvent(
    new CustomEvent<BoxFlyDetail>(BOX_FLY_EVENT, {
      detail: { imageUrl: options.imageUrl, fromRect, toSelector: ".box-fab" },
    }),
  );
}

export function flyPokemonToTarget(options: {
  imageUrl?: string;
  fromEl?: Element | null;
  toSelector: string;
}): void {
  const fromRect = options.fromEl?.getBoundingClientRect() ?? null;
  window.dispatchEvent(
    new CustomEvent<BoxFlyDetail>(BOX_FLY_EVENT, {
      detail: {
        imageUrl: options.imageUrl,
        fromRect,
        toSelector: options.toSelector,
      },
    }),
  );
}

export function prefersReducedMotion(): boolean {
  return typeof window !== "undefined"
    && typeof window.matchMedia === "function"
    && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}
