import type { ReactNode } from "react";

import type { EventType, FilterKey, LogEvent } from "@app/api/types";
import { Key } from "@app/charts/LineChart";
import { colorOf } from "@app/charts/series";
import { ExternalIcon } from "@app/components/icons/Icon";
import { Time } from "@app/components/Time";
import { country, dayIn, openable } from "@app/format";
import { deviceName, orUnknown } from "@app/islands/app/Filters";
import { Link } from "@app/islands/app/Link";
import { VisitorId } from "@app/islands/app/VisitorId";
import { useZone } from "@app/zone";

/** A link opened in another tab, from wherever a name has one. */
export function OpenLink({ link, name }: { link: string; name: string }) {
  return (
    <a
      href={link}
      target="_blank"
      rel="noreferrer noopener"
      aria-label={`Open ${name}`}
      title={link}
      className="inline-flex shrink-0 rounded p-0.5 text-faint hover:bg-fill hover:text-fg"
    >
      <ExternalIcon />
    </a>
  );
}

/** A bot, said in words and marked, never by color alone. */
export function BotMark() {
  return (
    <span className="rounded bg-fill px-1 py-px text-[11px] text-bot">bot</span>
  );
}

/**
 * Events, newest first, as the log and Live show them: a row each, under a heading for its day.
 * A row's first line is what happened, the type and the name with its link, with when at its
 * right, in the zone read in. Under it, in one block that scrolls sideways as a whole, the tag and
 * who it was: the visitor with their badges, their address with its country and who holds it, the
 * browser, and the user agent as it came. A type, a name, a tag, a visitor or an address pressed
 * narrows the page to it.
 */
export function EventList({
  label,
  events,
  types,
  to,
}: {
  label: string;
  events: LogEvent[];
  types: readonly EventType[];
  /** The address of the view narrowed to a value: each is a link to it. */
  to: (key: FilterKey, value: string) => string;
}) {
  const typeOf = new Map(types.map((t) => [t.slug, t]));
  // Runs of the same day in the zone the times are read in, in the order given.
  const zone = useZone();
  const days: { day: string; at: number; events: LogEvent[] }[] = [];
  for (const e of events) {
    const day = dayIn(e.at, zone);
    if (days.at(-1)?.day !== day) days.push({ day, at: e.at, events: [] });
    days.at(-1)!.events.push(e);
  }
  return (
    <div
      role="group"
      aria-label={label}
      className="overflow-hidden rounded-lg border border-line bg-bg"
    >
      {days.map(({ day, at, events: those }) => (
        <section key={day} aria-label={day}>
          <h3 className="border-b border-line bg-page px-1.5 py-1 text-xs text-muted tabular-nums sm:px-3">
            <Time at={at} format="day" withZone />
          </h3>
          <ul className="divide-y divide-line">
            {those.map((e) => (
              <EventRow
                key={e.id}
                event={e}
                type={typeOf.get(e.type)}
                to={to}
              />
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

/** A part of a row named by a word before it, as a filter is written: ip: 203.0.113.9. */
function Labelled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <span className="inline-flex shrink-0 items-center gap-1.5">
      <span className="text-faint">{label}:</span>
      {children}
    </span>
  );
}

/** Whether a user agent said this of itself. */
const known = (x: string) => x !== "" && x !== "unknown";

function EventRow({
  event: e,
  type: t,
  to,
}: {
  event: LogEvent;
  type: EventType | undefined;
  to: (key: FilterKey, value: string) => string;
}) {
  const where = [
    e.country ? country(e.country) : e.ip ? "Unknown" : "",
    e.network
      ? `${e.network.owner}${e.network.country ? `, ${e.network.country}` : ""}`
      : "",
  ].filter(Boolean);
  return (
    <li className="flex flex-col gap-1 py-1 sm:py-2">
      {/* What happened, and when at its right. The name is what a row is read for: it flows,
          breaking where it must rather than being cut short, its link held to its last word. */}
      <div className="flex items-baseline gap-3 px-1.5 sm:px-3">
        <p className="min-w-0 flex-1 text-[13px] leading-[18px] sm:text-sm sm:leading-6">
          <Link
            href={to("type", e.type)}
            className="mr-2 inline-flex items-center gap-1.5 rounded-sm align-top hover:underline"
            title={`Only ${t?.label ?? e.type}`}
          >
            <Key color={t ? colorOf(t.color) : "var(--color-faint)"} />
            {t?.label ?? e.type}
          </Link>
          <Link
            href={to("name", e.name)}
            className="font-medium [overflow-wrap:anywhere] hover:underline"
            title={e.name}
          >
            {e.name}
          </Link>
          {openable(e.link) ? (
            // A word joiner: no line breaks between the name and its link. Raised 0.11em, the
            // icon's box sits on the text's baseline, measured at 13px and 14px alike.
            <span className="whitespace-nowrap">
              {"\u2060"}
              <span className="relative top-[-0.11em] ml-1 inline-flex align-middle">
                <OpenLink link={e.link} name={e.name} />
              </span>
            </span>
          ) : null}
        </p>
        <Time
          at={e.at}
          format="time"
          className="shrink-0 text-xs text-muted tabular-nums"
        />
      </div>
      {/* Who it was and the user agent, in one block the row's width that scrolls sideways as
          a whole where it is wider than the row: on a phone, a swipe. */}
      <div className="scroll-thin overflow-x-auto">
        <div className="flex w-max flex-col gap-1 px-1.5 text-xs whitespace-nowrap text-muted sm:px-3">
          <div className="flex items-center gap-x-4">
            {e.tag ? (
              <Labelled label="tag">
                <Link
                  href={to("tag", e.tag)}
                  title={`Only tagged ${e.tag}`}
                  className="text-fg hover:underline"
                >
                  {e.tag}
                </Link>
              </Labelled>
            ) : null}
            <Labelled label="visitor">
              <Link
                href={to("visitor", e.visitor.id)}
                className="rounded hover:underline"
              >
                <VisitorId id={e.visitor.id} badges={e.visitor.badges} inline />
              </Link>
              {e.visitor.bot ? <BotMark /> : null}
            </Labelled>
            {e.ip ? (
              <Labelled label="ip">
                <Link
                  href={to("ip", e.ip)}
                  className="font-mono text-fg hover:underline"
                >
                  {e.ip}
                </Link>
                {where.length ? <span>{where.join(" · ")}</span> : null}
              </Labelled>
            ) : null}
            <Labelled label="device">
              <span>
                <span className="text-fg">{orUnknown(e.browser)}</span>
                {/* What is not known of a system or a device goes unsaid: a crawler has neither. */}
                {known(e.os) ? ` · ${e.os}` : ""}
                {known(e.device) ? ` · ${deviceName(e.device)}` : ""}
              </span>
            </Labelled>
          </div>
          {e.userAgent ? (
            <Labelled label="ua">
              <span className="font-mono text-[11px]">{e.userAgent}</span>
            </Labelled>
          ) : null}
        </div>
      </div>
    </li>
  );
}
