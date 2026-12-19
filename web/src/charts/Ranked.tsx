import type { ReactNode } from "react";

import { full } from "@app/format";
import { Link } from "@app/islands/app/Link";

/** A row of a list: what it is, its counts, and what pressing it does. */
export type RankedRow = {
  /** Unique among the rows. */
  id: string;
  name: ReactNode;
  /** The whole of what the name says, for a name cut short. */
  title?: string;
  events: number;
  visitors: number;
  /** The dashboard narrowed to the row; a row without it is only read. */
  href?: string;
  /** What following it does, as a screen reader says it. */
  pickLabel?: string;
  /** Beside the name: a button opening its link. */
  extra?: ReactNode;
  /** Under the name, small: what else the row says. */
  sub?: ReactNode;
};

/**
 * Ranked rows as the server ranks them, most events first: a name, a thin bar for its events'
 * share of the top row's, and the counts. Bars on one baseline compare more exactly than slices
 * of a whole. The name is a link stretched over its cell, so the row is pressed anywhere along its
 * bar, opens in another tab as a link does, and is reached by keyboard too.
 */
export function Ranked({
  label,
  named,
  rows,
  visitorsColumn = true,
  onNavigate,
}: {
  label: string;
  /** What a row is: Country, Browser. */
  named: string;
  rows: RankedRow[];
  /** Off where every row is one visitor. */
  visitorsColumn?: boolean;
  /** Called as a row is followed within the page: a dialog shuts itself. */
  onNavigate?: () => void;
}) {
  const max = Math.max(0, ...rows.map((r) => r.events));
  const lastNumber = visitorsColumn ? "" : "rounded-r-md pr-2";
  return (
    // Wider than its column by the rows' padding, so a hovered row's ground reaches past its text
    // while the text lines up with the panel's heading.
    <div className="-mx-2">
      <table className="w-full border-separate border-spacing-0 text-sm">
        <caption className="sr-only">{label}</caption>
        <thead>
          <tr className="text-xs text-faint">
            <th className="px-2 pb-1 text-left font-normal">{named}</th>
            <th
              className={`pb-1 pl-3 text-right font-normal ${visitorsColumn ? "" : "pr-2"}`}
            >
              Events
            </th>
            {visitorsColumn ? (
              <th className="pr-2 pb-1 pl-3 text-right font-normal">
                Visitors
              </th>
            ) : null}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const share = max > 0 ? r.events / max : 0;
            const ground = r.href ? "group-hover:bg-fill" : "";
            return (
              <tr key={r.id} className={`align-top ${r.href ? "group" : ""}`}>
                <td
                  className={`relative w-full max-w-0 rounded-l-md py-1.5 pl-2 ${ground}`}
                >
                  <div className="flex min-w-0 items-center gap-1">
                    {r.href ? (
                      <Link
                        href={r.href}
                        onClick={onNavigate}
                        title={r.title}
                        aria-label={r.pickLabel}
                        className="min-w-0 truncate rounded-sm text-left group-hover:underline after:absolute after:inset-0"
                      >
                        {r.name}
                      </Link>
                    ) : (
                      <span className="min-w-0 truncate" title={r.title}>
                        {r.name}
                      </span>
                    )}
                    {/* 2px down: centred on the line box, the icon sat above the letters. */}
                    {r.extra ? (
                      <span className="relative top-0.5 z-10">{r.extra}</span>
                    ) : null}
                  </div>
                  {r.sub ? (
                    <div className="truncate text-xs text-faint">{r.sub}</div>
                  ) : null}
                  {/* The track lighter than the hovered ground, so the bar keeps its scale. */}
                  <div className="mt-1 h-1 rounded-full bg-fill group-hover:bg-bg">
                    {share > 0 ? (
                      <div
                        className="h-1 rounded-full bg-brand"
                        style={{ width: `${Math.max(1, share * 100)}%` }}
                      />
                    ) : null}
                  </div>
                </td>
                <td
                  className={`py-1.5 pl-3 text-right whitespace-nowrap tabular-nums ${lastNumber} ${ground}`}
                >
                  {full(r.events)}
                </td>
                {visitorsColumn ? (
                  <td
                    className={`rounded-r-md py-1.5 pr-2 pl-3 text-right whitespace-nowrap tabular-nums ${ground}`}
                  >
                    {full(r.visitors)}
                  </td>
                ) : null}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
