import { useSyncExternalStore } from "react";

/**
 * Whether the window is as wide as Tailwind's md, 48rem, where the page lays its panels side by
 * side. Where there is no matchMedia, as in tests, it is.
 */
export function useWide(): boolean {
  return useSyncExternalStore(subscribe, wide, () => true);
}

const query = "(min-width: 48rem)";

function wide(): boolean {
  return typeof window.matchMedia === "function"
    ? window.matchMedia(query).matches
    : true;
}

function subscribe(changed: () => void): () => void {
  if (typeof window.matchMedia !== "function") return () => {};
  const list = window.matchMedia(query);
  list.addEventListener("change", changed);
  return () => list.removeEventListener("change", changed);
}
