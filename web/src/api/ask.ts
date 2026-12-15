import type { Filters, Period, Who } from "@app/api/types";
import { filtersIn } from "@app/islands/app/route";

/**
 * What every dashboard route is asked for: a period, whose events, the filters, and the values
 * left out.
 */
export type Ask = { period: Period; who: Who; filters: Filters; not?: Filters };

/** An ask as a query's parameters, the defaults left to the server. */
export function askParams(
  ask: Ask,
): Record<string, string | readonly string[] | undefined> {
  const out: Record<string, string | readonly string[] | undefined> = {
    period: ask.period === "30d" ? undefined : ask.period,
    who: ask.who === "people" ? undefined : ask.who,
  };
  for (const k of filtersIn(ask.filters)) out[k] = ask.filters[k];
  for (const k of filtersIn(ask.not)) out[`not.${k}`] = ask.not?.[k];
  return out;
}
