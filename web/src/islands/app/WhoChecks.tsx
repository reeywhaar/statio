import type { Who } from "@app/api/types";
import { go } from "@app/islands/app/route";

/**
 * Whose events, as two checkboxes: people, bots, or both. The only one checked cannot be
 * unchecked, as a view of nobody's events is no view.
 */
export function WhoChecks({
  who,
  href,
}: {
  who: Who;
  /** The address of the page with another choice. */
  href: (who: Who) => string;
}) {
  const people = who !== "bots";
  const bots = who !== "people";
  const set = (p: boolean, b: boolean) =>
    go(href(p && b ? "all" : b ? "bots" : "people"), { stay: true });
  return (
    <fieldset className="flex items-center gap-3 text-sm">
      <legend className="sr-only">Whose events</legend>
      <label className="flex items-center gap-1.5">
        <input
          type="checkbox"
          checked={people}
          disabled={people && !bots}
          onChange={(e) => set(e.target.checked, bots)}
        />
        People
      </label>
      <label className="flex items-center gap-1.5">
        <input
          type="checkbox"
          checked={bots}
          disabled={bots && !people}
          onChange={(e) => set(people, e.target.checked)}
        />
        Bots
      </label>
    </fieldset>
  );
}
