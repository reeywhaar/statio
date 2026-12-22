import { useQuery } from "@tanstack/react-query";

import { getProjectsByIdVisitorsById } from "@app/api/actions";
import { qk } from "@app/api/keys";
import type { Campaign, FilterName } from "@app/api/types";
import { CopyButton } from "@app/components/CopyButton";
import { DummyLines } from "@app/components/Dummy";
import { Time } from "@app/components/Time";
import { country } from "@app/format";
import { deviceName, orUnknown } from "@app/islands/app/Filters";
import { Link } from "@app/islands/app/Link";
import { BotMark } from "@app/islands/app/EventList";

/** A campaign in a line: source, medium and campaign, with term and content where there are. */
function campaignLine(c: Campaign): string {
  return [c.source, c.medium, c.campaign, c.term, c.content]
    .filter(Boolean)
    .join(" · ");
}

/**
 * The visitor a visitor filter names: their id, and their other ids where visitors were merged
 * into them, first and last seen, where they first came from and with which campaign, their
 * language, their user agents and what each was taken for, and their addresses, each with its
 * country, who holds it, its range and when last used.
 */
export function VisitorCard({
  id,
  visitor,
  to,
}: {
  id: string;
  visitor: string;
  /** The address of the page narrowed to everybody's events with a value: an IP, type: admin. */
  to: (key: FilterName, value: string) => string;
}) {
  const card = useQuery({
    queryKey: qk.visitor(id, visitor),
    queryFn: () => getProjectsByIdVisitorsById(id, visitor),
  });
  const v = card.data;
  // The filter may name them by an id merged into them: the card says their own.
  const own = v?.id ?? visitor;

  return (
    <section
      aria-label="Visitor"
      className="flex flex-col gap-3 rounded-lg border border-line bg-bg px-(--h-padding) py-3"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="text-sm font-semibold">Visitor</h2>
        <code className="font-mono text-xs break-all">{own}</code>
        <CopyButton text={own} label="the visitor's id" />
        {v?.bot ? <BotMark /> : null}
      </div>
      {card.isError ? (
        <p className="text-sm text-accent">This visitor could not be read.</p>
      ) : !v ? (
        <DummyLines count={3} />
      ) : (
        <>
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm sm:grid-cols-[auto_1fr_auto_1fr]">
            <dt className="text-muted">First seen</dt>
            <dd className="tabular-nums">
              <Time at={v.firstSeen} withZone />
            </dd>
            <dt className="text-muted">Last seen</dt>
            <dd className="tabular-nums">
              <Time at={v.lastSeen} withZone />
            </dd>
            <dt className="text-muted">Came from</dt>
            <dd className="break-all">{v.referrer || "Direct"}</dd>
            <dt className="text-muted">Campaign</dt>
            <dd className="break-all">
              {v.campaign ? campaignLine(v.campaign) : "None"}
            </dd>
            <dt className="text-muted">Language</dt>
            <dd>{v.language || "Not known"}</dd>
            {v.ids.length ? (
              <>
                <dt className="text-muted">Other ids</dt>
                <dd className="flex flex-col font-mono text-xs leading-5 break-all">
                  {v.ids.map((other) => (
                    <span key={other}>{other}</span>
                  ))}
                </dd>
              </>
            ) : null}
          </dl>
          {Object.keys(v.data).length ? (
            <div>
              <h3 className="pb-1 text-xs text-muted">Data</h3>
              <ul className="flex flex-wrap gap-1.5 text-sm">
                {Object.entries(v.data)
                  .toSorted(([a], [b]) => a.localeCompare(b))
                  .map(([key, value]) => (
                    <li key={key}>
                      <Link
                        href={to(`visitor.data.${key}`, value)}
                        title={`Everybody whose ${key} is ${value}`}
                        className="inline-flex rounded bg-fill px-1.5 py-0.5 hover:underline"
                      >
                        <span className="text-muted">{key}:</span>&nbsp;
                        {value}
                      </Link>
                    </li>
                  ))}
              </ul>
            </div>
          ) : null}
          {v.userAgents.length ? (
            <div>
              <h3 className="pb-1 text-xs text-muted">User agents</h3>
              <ul className="divide-y divide-line border-t border-line text-sm">
                {v.userAgents.map((u) => (
                  <li
                    key={u.userAgent}
                    className="flex flex-col gap-0.5 py-1.5"
                  >
                    <div className="flex items-baseline gap-3">
                      <span className="min-w-0 flex-1">
                        {orUnknown(u.browser)} · {orUnknown(u.os)} ·{" "}
                        {deviceName(u.device || "unknown")}
                      </span>
                      <span className="shrink-0 text-xs text-muted tabular-nums">
                        <Time at={u.lastSeen} />
                      </span>
                    </div>
                    {/* The whole of it, the row's width, wrapping where it must. */}
                    <p className="font-mono text-[11px] break-all text-muted">
                      {u.userAgent}
                    </p>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          {v.addresses.length ? (
            <div>
              <h3 className="pb-1 text-xs text-muted">Addresses</h3>
              <ul className="divide-y divide-line border-t border-line text-sm">
                {v.addresses.map((a) => (
                  <li key={a.ip} className="flex flex-col gap-0.5 py-1.5">
                    <div className="flex items-baseline gap-3">
                      <span className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2">
                        <Link
                          href={to("ip", a.ip)}
                          className="font-mono text-xs break-all hover:underline"
                        >
                          {a.ip}
                        </Link>
                        <span>{country(a.country)}</span>
                      </span>
                      <span className="shrink-0 text-xs text-muted tabular-nums">
                        <Time at={a.lastSeen} />
                      </span>
                    </div>
                    <p className="text-xs text-muted">
                      {a.network ? (
                        <>
                          {a.network.owner}
                          {a.network.country ? `, ${a.network.country}` : ""}
                          {a.network.name ? ` · ${a.network.name}` : ""}
                          {a.network.range ? (
                            <span className="font-mono break-all">
                              {" "}
                              · {a.network.range}
                            </span>
                          ) : null}
                        </>
                      ) : (
                        "Network unknown"
                      )}
                    </p>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
        </>
      )}
    </section>
  );
}
