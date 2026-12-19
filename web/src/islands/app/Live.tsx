import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { getProjectsByIdLive } from "@app/api/actions";
import type { Ask } from "@app/api/ask";
import { qk } from "@app/api/keys";
import type { Live } from "@app/api/types";
import { MinuteBars } from "@app/charts/MinuteBars";
import { Button } from "@app/components/Button";
import { DummyRows } from "@app/components/Dummy";
import { full } from "@app/format";
import { Credit } from "@app/islands/app/Dashboard";
import { EventList } from "@app/islands/app/EventList";
import { FilterSearch } from "@app/islands/app/FilterSearch";
import { RefreshButton } from "@app/islands/app/RefreshButton";
import { StickyBar, StuckTitle } from "@app/islands/app/StickyBar";
import { WhoChecks } from "@app/islands/app/WhoChecks";
import { ProjectNav, useProject, useTypes } from "@app/islands/app/ProjectNav";
import { narrowed, paths, type View } from "@app/islands/app/route";

/** How often Live asks for what is new, while the page is in view. */
export const every = 5000;

/** How many of the newest events Live keeps. */
const kept = 50;

/**
 * What was asked for before with what is new: the new events on top, those already there kept
 * under them, the newest fifty in all; the visitors now and the minutes are the newest answer's.
 */
export function mergeLive(prev: Live | undefined, next: Live): Live {
  if (!prev) return { ...next, events: next.events.slice(0, kept) };
  const fresh = new Set(next.events.map((e) => e.id));
  return {
    now: next.now,
    minutes: next.minutes,
    events: [
      ...next.events,
      ...prev.events.filter((e) => !fresh.has(e.id)),
    ].slice(0, kept),
  };
}

function subscribe(changed: () => void) {
  document.addEventListener("visibilitychange", changed);
  return () => document.removeEventListener("visibilitychange", changed);
}

/** Whether the page is in view: not a tab behind another, nor a window minimized. */
export function useVisible(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => document.visibilityState !== "hidden",
  );
}

/**
 * The last 30 minutes, kept up to date every five seconds while the page is in view and never
 * while it is not: a tab left open behind others would otherwise ask all day. Each ask is for
 * the events since the newest one held, and back in view it asks at once.
 */
export function useLive(id: string, ask: Omit<Ask, "period">) {
  const client = useQueryClient();
  const visible = useVisible();
  const key = qk.live(id, ask);
  const live = useQuery({
    queryKey: key,
    queryFn: async () => {
      const prev = client.getQueryData<Live>(key);
      return mergeLive(
        prev,
        await getProjectsByIdLive(id, ask, prev?.events[0]?.id),
      );
    },
    refetchInterval: visible ? every : false,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: false,
  });
  const was = useRef(visible);
  const { refetch } = live;
  useEffect(() => {
    if (visible && !was.current) void refetch();
    was.current = visible;
  }, [visible, refetch]);
  return live;
}

/** Live: under the filters and whose events, never the period, which it keeps for going back. */
export function LivePage({
  project: id,
  view,
}: {
  project: string;
  view: View;
}) {
  const types = useTypes(id);
  const list = types.data?.types ?? [];
  // The values left out too: !visitor.data.type:admin is a filter as much as country:DE.
  const live = useLive(id, {
    who: view.who,
    filters: view.filters,
    not: view.not,
  });
  const data = live.data;
  const recent = data?.minutes.reduce((t, m) => t + m.events, 0) ?? 0;
  const name = useProject(id).data?.project.name ?? "";
  // Read again now rather than at the next tick. The icon turns only for this: the page reads
  // itself every few seconds, and a turn at each would say nothing.
  const client = useQueryClient();
  const [refreshing, setRefreshing] = useState(false);
  const refresh = () => {
    setRefreshing(true);
    void client
      .refetchQueries({ queryKey: qk.counts(id) })
      .finally(() => setRefreshing(false));
  };

  return (
    <main className="mx-auto flex w-full max-w-6xl flex-col gap-5 px-(--h-padding) py-6">
      <ProjectNav id={id} at="live" view={view} />
      <StickyBar>
        {(stuck) => (
          <>
            <div className="flex items-baseline gap-2">
              <div className="flex min-w-min grow basis-0 flex-wrap items-center gap-2">
                <WhoChecks
                  who={view.who}
                  href={(who) => paths.live(id, { ...view, who })}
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
                  address={(v) => paths.live(id, v)}
                />
              </div>
              <RefreshButton onRefresh={refresh} refreshing={refreshing} />
            </div>
          </>
        )}
      </StickyBar>
      {live.isError && !data ? (
        <div className="flex items-center gap-3">
          <p className="text-sm text-accent">Live could not be read.</p>
          <Button onClick={() => live.refetch()}>Try again</Button>
        </div>
      ) : !data ? (
        <DummyRows count={4} />
      ) : (
        <>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <div className="flex flex-col gap-1 rounded-lg border border-line bg-bg px-3 py-2 sm:px-4 sm:py-3">
              <span className="text-sm text-muted">Visitors now</span>
              <span className="text-2xl font-semibold tabular-nums">
                {full(data.now)}
              </span>
              <span className="text-xs text-faint">in the last 5 minutes</span>
            </div>
            <div className="flex flex-col gap-1 rounded-lg border border-line bg-bg px-3 py-2 sm:px-4 sm:py-3">
              <span className="text-sm text-muted">Events</span>
              <span className="text-2xl font-semibold tabular-nums">
                {full(recent)}
              </span>
              <span className="text-xs text-faint">in the last 30 minutes</span>
            </div>
          </div>
          <div className="rounded-lg border border-line bg-bg px-(--h-padding) py-3">
            <p className="mb-2 text-xs text-muted">
              Events each minute. Last 30. Auto update
            </p>
            <MinuteBars minutes={data.minutes} />
          </div>
          <section aria-label="Newest events" className="flex flex-col gap-2">
            <h2 className="text-sm font-semibold tracking-wide uppercase">
              Newest events
            </h2>
            {data.events.length ? (
              <EventList
                label="Newest events"
                events={data.events}
                types={list}
                to={(k, v) => paths.live(id, narrowed(view, k, v))}
              />
            ) : (
              <p className="text-sm text-muted">
                No events in the last 30 minutes.
              </p>
            )}
          </section>
        </>
      )}
      <Credit />
    </main>
  );
}
