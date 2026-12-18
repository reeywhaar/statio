import { useState } from "react";
import {
  keepPreviousData,
  useQuery,
  useQueryClient,
  useIsFetching,
} from "@tanstack/react-query";

import { getProjectsByIdEvents, getProjectsByIdStats } from "@app/api/actions";
import { qk } from "@app/api/keys";
import type { EventType, FilterKey, Filters, Period } from "@app/api/types";
import { LineChart } from "@app/charts/LineChart";
import { SeriesTable } from "@app/charts/SeriesTable";
import { buildSeries, chartZone, visitorsId } from "@app/charts/series";
import { StatTile } from "@app/charts/StatTile";
import { Button } from "@app/components/Button";
import { DummyRows } from "@app/components/Dummy";
import { ExternalIcon } from "@app/components/icons/Icon";
import { Segmented } from "@app/components/Segmented";
import { Time } from "@app/components/Time";
import { counted, full, openable, wholeVisitor } from "@app/format";
import { FilterSearch } from "@app/islands/app/FilterSearch";
import { RefreshButton } from "@app/islands/app/RefreshButton";
import { Lists } from "@app/islands/app/Lists";
import { EventList } from "@app/islands/app/EventList";
import { useMe } from "@app/islands/app/me";
import { SegmentedLinks } from "@app/islands/app/SegmentedLinks";
import { StickyBar, StuckTitle } from "@app/islands/app/StickyBar";
import { WhoChecks } from "@app/islands/app/WhoChecks";
import { ProjectNav, useProject, useTypes } from "@app/islands/app/ProjectNav";
import {
  narrowed,
  paths,
  typesIn,
  viewQuery,
  withFilters,
  type View,
} from "@app/islands/app/route";
import { VisitorCard } from "@app/islands/app/VisitorCard";
import { useZone, zoneName } from "@app/zone";

// On a phone the periods go by their short names, so all six fit across it.
export const periodOptions: { value: Period; label: string; short: string }[] =
  [
    { value: "24h", label: "24 hours", short: "24h" },
    { value: "7d", label: "7 days", short: "7d" },
    { value: "30d", label: "30 days", short: "30d" },
    { value: "90d", label: "90 days", short: "90d" },
    { value: "12mo", label: "12 months", short: "12mo" },
    { value: "all", label: "All", short: "All" },
  ];

/**
 * A project's page: what its events say over a period, under the filters, both in the address.
 * Tiles and lines for visitors and each type, the lists, a visitor's card or a name's link when
 * one is the filter, and the log. The chart's days and months are UTC's, the same for everybody;
 * its hours and every other time are in the zone the user reads the times in.
 */
export function Dashboard({
  project: id,
  view,
}: {
  project: string;
  view: View;
}) {
  const types = useTypes(id);
  const list = types.data?.types ?? [];
  const to = (set: Filters) => paths.dashboard(id, withFilters(view, set));
  // The lines turned off, by a tile: off in the chart, and out of the log under it.
  const [hidden, setHidden] = useState<ReadonlySet<string>>(new Set());
  const toggle = (sid: string) =>
    setHidden((h) => {
      const next = new Set(h);
      if (next.has(sid)) next.delete(sid);
      else next.add(sid);
      return next;
    });
  const only = list.some((t) => hidden.has(t.slug))
    ? list.filter((t) => !hidden.has(t.slug)).map((t) => t.slug)
    : undefined;
  const name = useProject(id).data?.project.name ?? "";
  // What arrived since the page was read: every count on it read again, and the log from its
  // newest event, which a new key starts it at.
  const client = useQueryClient();
  const [epoch, setEpoch] = useState(0);
  const refreshing = useIsFetching({ queryKey: qk.counts(id) }) > 0;
  const refresh = () => {
    setEpoch((n) => n + 1);
    void client.invalidateQueries({ queryKey: qk.counts(id) });
  };

  return (
    <main className="mx-auto flex w-full max-w-6xl flex-col gap-5 px-(--h-padding) py-6">
      <ProjectNav id={id} at="dashboard" view={view} />
      <StickyBar>
        {(stuck) => (
          <>
            <div className="flex items-baseline gap-2">
              <div className="flex min-w-min grow basis-0 flex-wrap items-center gap-2">
                <SegmentedLinks
                  label="Period"
                  value={view.period}
                  options={periodOptions.map((o) => ({
                    ...o,
                    href: paths.dashboard(id, { ...view, period: o.value }),
                  }))}
                />
                <WhoChecks
                  who={view.who}
                  href={(who) => paths.dashboard(id, { ...view, who })}
                />
              </div>
              <StuckTitle stuck={stuck} title={name} />
            </div>
            <div className="flex items-start gap-2">
              <div className="min-w-0 flex-1">
                <FilterSearch
                  id={id}
                  view={view}
                  types={list}
                  address={(v) => paths.dashboard(id, v)}
                />
              </div>
              <RefreshButton onRefresh={refresh} refreshing={refreshing} />
            </div>
          </>
        )}
      </StickyBar>
      {view.filters.visitor?.length === 1 &&
      wholeVisitor(view.filters.visitor[0]!) ? (
        <VisitorCard
          id={id}
          visitor={view.filters.visitor[0]!}
          to={(k, v) => paths.dashboard(id, narrowed(view, k, v))}
        />
      ) : null}
      {view.filters.name?.length === 1 ? (
        <NameLink id={id} view={view} name={view.filters.name[0]!} />
      ) : null}
      {types.isError ? (
        <p className="text-sm text-accent">The project could not be read.</p>
      ) : types.data ? (
        <>
          <Overview
            id={id}
            view={view}
            types={list}
            hidden={hidden}
            onToggle={toggle}
          />
          <Lists id={id} view={view} types={list} to={to} />
          {/* A page of the log is the view's; another view starts at its newest. */}
          <Log
            key={`${viewQuery(view)}|${only?.join(",") ?? ""}|${epoch}`}
            id={id}
            view={view}
            types={list}
            only={only}
            to={(k, v) => paths.dashboard(id, narrowed(view, k, v))}
          />
        </>
      ) : (
        <DummyRows count={6} />
      )}
      <Credit />
    </main>
  );
}

/** DB-IP's free file asks to be credited wherever a country from it is shown. */
export function Credit() {
  const me = useMe();
  if (me.data?.geoip !== "dbip") return null;
  return (
    <footer className="pt-2 text-xs text-faint">
      <a href="https://db-ip.com" className="hover:text-muted hover:underline">
        IP geolocation by DB-IP
      </a>
    </footer>
  );
}

/** The tiles, and the chart they turn lines off and on in, as a graph or a table. */
function Overview({
  id,
  view,
  types,
  hidden,
  onToggle: toggle,
}: {
  id: string;
  view: View;
  types: EventType[];
  /** The lines turned off: visitors' and types' slugs. */
  hidden: ReadonlySet<string>;
  onToggle: (id: string) => void;
}) {
  const stats = useQuery({
    queryKey: qk.stats(id, view),
    queryFn: ({ signal }) => getProjectsByIdStats(id, view, signal),
    placeholderData: keepPreviousData,
  });
  const [mode, setMode] = useState<"lines" | "bars" | "table">("lines");
  const reader = useZone();

  if (stats.isError) {
    return (
      <div className="flex items-center gap-3">
        <p className="text-sm text-accent">The counts could not be read.</p>
        <Button onClick={() => stats.refetch()}>Try again</Button>
      </div>
    );
  }
  if (!stats.data) return <DummyRows count={3} />;
  const data = stats.data;
  // A type the filters leave out has no tile and no line: its 0 would say none happened.
  const tiled = typesIn(view, types);
  const { times, series } = buildSeries(data, tiled);
  const drawn = series.filter((s) => !hidden.has(s.id));
  const zone = chartZone(data.step, reader);

  return (
    <section
      aria-label="Counts"
      className={`flex flex-col gap-3 ${stats.isPlaceholderData ? "opacity-60" : ""}`}
    >
      {/* One row, scrolled sideways when the types are more than fit: a project of fifty types
          is a row to scroll, not a wall of tiles. */}
      <div className="scroll-thin flex snap-x gap-2 overflow-x-auto pb-1 *:w-52 *:shrink-0 *:snap-start">
        <StatTile
          label="Visitors"
          value={full(data.totals.visitors)}
          note={
            view.who === "bots"
              ? undefined
              : view.who === "all"
                ? counted(data.totals.bots, "bot", "bots")
                : `and ${counted(data.totals.bots, "bot", "bots")}`
          }
          color={series[0]!.color}
          shown={!hidden.has(visitorsId)}
          onToggle={() => toggle(visitorsId)}
        />
        {tiled.map((t, i) => {
          const total = data.totals.types[t.slug] ?? { events: 0, bots: 0 };
          return (
            <StatTile
              key={t.id}
              label={t.label}
              value={full(total.events)}
              note={
                view.who === "bots"
                  ? undefined
                  : view.who === "all"
                    ? counted(total.bots, "bot", "bots")
                    : `and ${counted(total.bots, "bot", "bots")}`
              }
              color={series[i + 1]!.color}
              shown={!hidden.has(t.slug)}
              onToggle={() => toggle(t.slug)}
            />
          );
        })}
      </div>
      <div className="flex flex-col gap-2 rounded-lg border border-line bg-bg px-(--h-padding) py-3">
        <div className="flex items-center justify-between gap-2">
          <p className="text-xs text-muted">
            By {data.step}, {zoneName(zone)}
            {drawn.length ? "" : ". Press a tile to show its line."}
          </p>
          <Segmented
            label="Show as"
            value={mode}
            options={[
              { value: "lines", label: "Lines" },
              { value: "bars", label: "Bars" },
              { value: "table", label: "Table" },
            ]}
            onChange={setMode}
          />
        </div>
        {mode !== "table" ? (
          <LineChart
            label="Visitors and events"
            times={times}
            step={data.step}
            zone={zone}
            series={drawn}
            bars={mode === "bars"}
          />
        ) : (
          <SeriesTable
            label="Visitors and events"
            times={times}
            step={data.step}
            zone={zone}
            series={drawn}
          />
        )}
      </div>
    </section>
  );
}

/** The log of events under the view, a hundred a page, Older and Newer by an event's id. */
function Log({
  id,
  view,
  types,
  only,
  to,
}: {
  id: string;
  view: View;
  types: EventType[];
  /** The types whose lines are on, when some are off; every type when none is given. */
  only?: readonly string[];
  to: (key: FilterKey, value: string) => string;
}) {
  const [page, setPage] = useState<{ before?: string; after?: string }>({});
  const log = useQuery({
    queryKey: qk.log(
      id,
      view,
      only?.join(",") ?? "",
      page.before ?? "",
      page.after ?? "",
    ),
    queryFn: ({ signal }) =>
      getProjectsByIdEvents(id, view, page, signal, only),
    placeholderData: keepPreviousData,
    // Every line off is no events at all, and nothing to ask.
    enabled: only === undefined || only.length > 0,
  });
  const data = log.data;
  const pager =
    data && (data.older || data.newer) ? (
      <div className="flex items-center gap-2">
        <Button
          disabled={!data.older || log.isPlaceholderData}
          onClick={() => setPage({ before: data.older! })}
        >
          Older
        </Button>
        <Button
          disabled={!data.newer || log.isPlaceholderData}
          onClick={() => setPage({ after: data.newer! })}
        >
          Newer
        </Button>
      </div>
    ) : null;

  return (
    <section aria-label="Log" className="flex flex-col gap-2">
      {/* One row: the title, the span, the buttons at the right. On a phone the span goes under
          them, so the buttons stay beside the title rather than on a line of their own. */}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h2 className="text-sm font-semibold tracking-wide uppercase">Log</h2>
        {data && data.events.length ? (
          <span className="order-last w-full text-xs text-muted tabular-nums sm:order-none sm:w-auto">
            <Time at={data.events[data.events.length - 1]!.at} /> –{" "}
            <Time at={data.events[0]!.at} withZone />
          </span>
        ) : null}
        <div className="ml-auto flex items-center gap-2">{pager}</div>
      </div>
      {only?.length === 0 ? (
        <p className="text-sm text-muted">Every type is turned off.</p>
      ) : log.isError ? (
        <div className="flex items-center gap-3">
          <p className="text-sm text-accent">The log could not be read.</p>
          <Button onClick={() => log.refetch()}>Try again</Button>
        </div>
      ) : !data ? (
        <DummyRows count={5} />
      ) : data.events.length ? (
        <div className={log.isPlaceholderData ? "opacity-60" : ""}>
          <EventList label="Log" events={data.events} types={types} to={to} />
        </div>
      ) : (
        <p className="text-sm text-muted">No events under these filters.</p>
      )}
      {data && data.events.length > 20 && pager ? (
        <div className="flex justify-end">{pager}</div>
      ) : null}
    </section>
  );
}

/** A name's page has a button opening its link, which the log's events carry. */
function NameLink({
  id,
  view,
  name,
}: {
  id: string;
  view: View;
  name: string;
}) {
  const log = useQuery({
    queryKey: qk.log(id, view, "", "", ""),
    queryFn: ({ signal }) => getProjectsByIdEvents(id, view, {}, signal),
  });
  const link = log.data?.events.find((e) => openable(e.link))?.link;
  if (!link) return null;
  return (
    <div className="flex min-w-0 items-center gap-2 text-sm">
      <span className="truncate text-muted">{name}</span>
      <a
        href={link}
        target="_blank"
        rel="noreferrer noopener"
        className="inline-flex shrink-0 items-center gap-1.5 rounded-md bg-control px-2.5 py-1 hover:bg-control-hover"
      >
        Open the link
        <ExternalIcon className="text-faint" />
      </a>
    </div>
  );
}
