import { Link } from "@app/islands/app/Link";

/**
 * Segmented's look for a choice that is where the page is, a period or whose events: each a link
 * to the page with it chosen, so it opens in another tab as any link does, the chosen one marked
 * as the page's. A choice keeps the page where it is scrolled to: it sits in the bar pinned over
 * the page.
 */
export function SegmentedLinks<T extends string>({
  label,
  value,
  options,
}: {
  label: string;
  value: T;
  /** Each with a shorter name, where one is given, for a phone. */
  options: { value: T; label: string; short?: string; href: string }[];
}) {
  return (
    <nav
      className="flex max-w-full rounded-md bg-control p-0.5 select-none"
      aria-label={label}
    >
      {options.map((o) => (
        <Link
          key={o.value}
          stay
          href={o.href}
          aria-current={o.value === value ? "page" : undefined}
          aria-label={o.short ? o.label : undefined}
          className="inline-flex min-h-7 flex-1 items-center justify-center rounded px-2 text-sm whitespace-nowrap text-muted hover:text-fg sm:px-2.5 aria-[current=page]:bg-bg aria-[current=page]:text-fg aria-[current=page]:shadow-sm"
        >
          {o.short ? (
            <>
              <span className="sm:hidden">{o.short}</span>
              <span className="hidden sm:inline">{o.label}</span>
            </>
          ) : (
            o.label
          )}
        </Link>
      ))}
    </nav>
  );
}
