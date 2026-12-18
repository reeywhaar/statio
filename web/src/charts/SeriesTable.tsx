import type { Step } from "@app/api/types";
import { Key } from "@app/charts/LineChart";
import type { Series } from "@app/charts/series";
import { bucketName, full } from "@app/format";
import { zoneName, type Zone } from "@app/zone";

/**
 * The chart's numbers as a table, for whoever would rather read them than read them off lines:
 * a row a bucket, the latest first, a column a line.
 */
export function SeriesTable({
  label,
  times,
  step,
  zone,
  series,
}: {
  label: string;
  times: number[];
  step: Step;
  /** The zone the buckets are labelled in. */
  zone: Zone;
  series: Series[];
}) {
  const rows = times.map((t, i) => ({ t, i })).toReversed();
  return (
    <div className="max-h-80 overflow-auto">
      <table className="w-full text-sm tabular-nums">
        <caption className="sr-only">{label}</caption>
        <thead className="sticky top-0 bg-bg">
          <tr className="border-b border-line text-xs text-muted">
            <th className="py-1 pr-3 text-left font-normal">
              {step === "hour" ? "Hour" : step === "day" ? "Day" : "Month"},{" "}
              {zoneName(zone)}
            </th>
            {series.map((s) => (
              <th
                key={s.id}
                className="py-1 pl-3 text-right font-normal whitespace-nowrap"
              >
                <span className="inline-flex items-center gap-1.5">
                  <Key color={s.color} />
                  {s.name}
                </span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map(({ t, i }) => (
            <tr key={t} className="border-b border-line last:border-0">
              <td className="py-1 pr-3 whitespace-nowrap text-muted">
                {bucketName(t, step, zone)}
              </td>
              {series.map((s) => (
                <td key={s.id} className="py-1 pl-3 text-right">
                  {full(s.values[i] ?? 0)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
