export const BOX_CHANGED_EVENT = "localdex-box-changed";
export const BOX_FLY_EVENT = "localdex-box-fly";

export interface BoxFlyDetail {
  imageUrl?: string;
  fromRect?: DOMRect | null;
}

export function notifyBoxChanged(): void {
  window.dispatchEvent(new CustomEvent(BOX_CHANGED_EVENT));
}

export function flyPokemonToBox(options: { imageUrl?: string; fromEl?: Element | null }): void {
  const fromRect = options.fromEl?.getBoundingClientRect() ?? null;
  window.dispatchEvent(
    new CustomEvent<BoxFlyDetail>(BOX_FLY_EVENT, {
      detail: { imageUrl: options.imageUrl, fromRect },
    }),
  );
}

export function prefersReducedMotion(): boolean {
  return typeof window !== "undefined"
    && typeof window.matchMedia === "function"
    && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}
