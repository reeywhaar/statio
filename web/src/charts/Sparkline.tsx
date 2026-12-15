/**
 * A small chart of a few numbers, the oldest first: their shape and nothing else, no axis and no
 * labels, beside the figures it is the shape of. Drawn to width and height and stretched to
 * whatever the page gives it, the line staying its own weight.
 */
export function Sparkline({
  values,
  label,
  width = 112,
  height = 28,
  className = "",
}: {
  values: number[];
  /** What it shows, for a screen reader: the figures themselves are beside it. */
  label: string;
  width?: number;
  height?: number;
  /** Its size on the page; width and height by default. */
  className?: string;
}) {
  const n = values.length;
  const hi = Math.max(1, ...values);
  const pad = 2;
  const x = (i: number) =>
    n < 2 ? width / 2 : pad + ((width - 2 * pad) * i) / (n - 1);
  const y = (v: number) => height - pad - ((height - 2 * pad) * v) / hi;
  const line = values
    .map(
      (v, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)},${y(v).toFixed(1)}`,
    )
    .join("");
  const area = n
    ? `${line}L${x(n - 1).toFixed(1)},${height - pad}L${x(0).toFixed(1)},${height - pad}Z`
    : "";
  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={label}
      className={`block shrink-0 ${className}`}
      style={className ? undefined : { width, height }}
    >
      <path d={area} className="fill-brand/10" />
      <path
        d={line}
        fill="none"
        vectorEffect="non-scaling-stroke"
        strokeWidth={1.5}
        strokeLinejoin="round"
        strokeLinecap="round"
        className="stroke-brand"
      />
    </svg>
  );
}
