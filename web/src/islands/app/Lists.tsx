import { Fragment, useState, type ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { getProjectsByIdListsByList } from "@app/api/actions";
import type { Ask } from "@app/api/ask";
import { qk } from "@app/api/keys";
import type {
  EventType,
  FilterName,
  Filters,
  ListName,
  ListRow,
} from "@app/api/types";
import { Ranked, type RankedRow } from "@app/charts/Ranked";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { Time } from "@app/components/Time";
import { DummyRows } from "@app/components/Dummy";
import { country, full, openable, visitorShort } from "@app/format";
import { deviceName, orUnknown } from "@app/islands/app/Filters";
import { typesIn } from "@app/islands/app/route";
import { BotMark, OpenLink } from "@app/islands/app/EventList";
import { VisitorId } from "@app/islands/app/VisitorId";
import { useWide } from "@app/media";

/** How many rows a list shows, and how many its dialog asks for at most. */
const shown = 10;
const most = 1000;

/** A tab of a group: a list, asked under the dashboard's view, maybe with the type it is of. */
type Tab = {
  id: string;
  label: string;
  list: ListName;
  ask: Ask;
  /** What a row is, at the head of its column. */
  named: string;
};

/** The address of the view with filters added, together: a campaign's row is its source and its
 *  campaign. A row is a link to it, so it opens in another tab as any link does. */
type To = (set: Filters) => string;

/**
 * The lists, ten rows each, in four groups of tabs: what was counted, where from, on what, and
 * who. Pressing a row adds its filter. Side by side where there is room; on a phone, one group at
 * a time under a row of the four, so the log below is a short scroll away rather than four panels'.
 */
export function Lists({
  id,
  view,
  types,
  to,
}: {
  id: string;
  view: Ask;
  types: readonly EventType[];
  to: To;
}) {
  // With a type filter the other types' names are none of the page's.
  const whatTypes = typesIn(view, types);
  const what: Tab[] = [
    ...whatTypes.map((t) => ({
      id: `names:${t.slug}`,
      label: t.label,
      list: "names" as const,
      ask: { ...view, filters: { ...view.filters, type: [t.slug] } },
      named: "Name",
    })),
    { id: "tags", label: "Tags", list: "tags", ask: view, named: "Tag" },
  ];
  const from: Tab[] = [
    {
      id: "referrers",
      label: "Referrers",
      list: "referrers",
      ask: view,
      named: oneHost(view) ? "Page" : "Host",
    },
    {
      id: "campaigns",
      label: "Campaigns",
      list: "campaigns",
      ask: view,
      named: "Source",
    },
    {
      id: "countries",
      label: "Countries",
      list: "countries",
      ask: view,
      named: "Country",
    },
  ];
  const on: Tab[] = [
    {
      id: "browsers",
      label: "Browsers",
      list: "browsers",
      ask: view,
      named: "Browser",
    },
    { id: "os", label: "Systems", list: "os", ask: view, named: "System" },
    {
      id: "devices",
      label: "Devices",
      list: "devices",
      ask: view,
      named: "Device",
    },
  ];
  const who: Tab[] = [
    {
      id: "visitors",
      label: "Visitors",
      list: "visitors",
      ask: view,
      named: "Visitor",
    },
    // What sites say of their visitors, each value of each key: type: admin.
    { id: "data", label: "Data", list: "data", ask: view, named: "Data" },
  ];
  const props = { id, view, to };
  const wide = useWide();
  const [group, setGroup] = useState("What");
  if (!wide) {
    const groups = [
      { title: "What", tabs: what },
      { title: "From", tabs: from },
      { title: "On", tabs: on },
      { title: "Who", tabs: who },
    ];
    const titles = groups.map((g) => g.title);
    // Every group kept, the others hidden: each keeps its tab and its rows for coming back to.
    return (
      <div>
        {groups.map((g) => (
          <Group
            key={g.title}
            title={g.title}
            tabs={g.tabs}
            hidden={g.title !== group}
            heading={
              <GroupSwitch titles={titles} chosen={group} onChoose={setGroup} />
            }
            {...props}
          />
        ))}
      </div>
    );
  }
  return (
    // Two columns, each as tall as its own lists: a row of the grid would stretch On, a few
    // browsers, to the height of Who beside it.
    <div className="grid items-start gap-4 md:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-4">
        <Group title="What" tabs={what} {...props} />
        <Group title="From" tabs={from} {...props} />
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        <Group title="On" tabs={on} {...props} />
        <Group title="Who" tabs={who} {...props} />
      </div>
    </div>
  );
}

/** The four groups' titles, on a phone, as tabs between them in the place of one's title. */
function GroupSwitch({
  titles,
  chosen,
  onChoose,
}: {
  titles: string[];
  chosen: string;
  onChoose: (title: string) => void;
}) {
  return (
    <div role="tablist" aria-label="Lists" className="flex gap-3">
      {titles.map((t) => (
        <button
          key={t}
          type="button"
          role="tab"
          aria-selected={t === chosen}
          onClick={() => onChoose(t)}
          className="text-sm font-semibold tracking-wide text-faint uppercase hover:text-fg aria-selected:text-fg"
        >
          {t}
        </button>
      ))}
    </div>
  );
}

function Group({
  title,
  tabs,
  id,
  view,
  to,
  heading,
  hidden = false,
}: {
  title: string;
  tabs: Tab[];
  id: string;
  view: Ask;
  to: To;
  /** In the place of the title: the switch between the groups, on a phone. */
  heading?: ReactNode;
  hidden?: boolean;
}) {
  const [chosen, setChosen] = useState(tabs[0]?.id ?? "");
  const tab = tabs.find((t) => t.id === chosen) ?? tabs[0];
  return (
    <section
      aria-label={title}
      hidden={hidden}
      className="flex min-w-0 flex-col gap-2 rounded-lg border border-line bg-bg px-(--h-padding) py-3"
    >
      <div
        className={
          heading
            ? "flex flex-col items-start gap-2"
            : "flex flex-wrap items-center gap-x-3 gap-y-1"
        }
      >
        {heading ?? (
          <h2 className="text-sm font-semibold tracking-wide uppercase">
            {title}
          </h2>
        )}
        {tabs.length > 1 ? (
          <div
            role="tablist"
            aria-label={title}
            className="scroll-thin flex min-w-0 gap-0.5 overflow-x-auto"
          >
            {tabs.map((t) => (
              <button
                key={t.id}
                type="button"
                role="tab"
                aria-selected={t.id === tab?.id}
                onClick={() => setChosen(t.id)}
                className="rounded-md px-2 py-0.5 text-sm whitespace-nowrap text-muted hover:text-fg aria-selected:bg-fill aria-selected:text-fg"
              >
                {t.label}
              </button>
            ))}
          </div>
        ) : null}
      </div>
      {tab ? (
        <ListTab key={tab.id} tab={tab} id={id} view={view} to={to} />
      ) : null}
    </section>
  );
}

function ListTab({
  tab,
  id,
  view,
  to,
}: {
  tab: Tab;
  id: string;
  view: Ask;
  to: To;
}) {
  const [all, setAll] = useState(false);
  const list = useQuery({
    queryKey: qk.list(id, tab.list, tab.ask, shown),
    queryFn: ({ signal }) =>
      getProjectsByIdListsByList(id, tab.list, tab.ask, shown, signal),
    placeholderData: keepPreviousData,
  });
  if (list.isError) {
    return (
      <p className="text-sm text-accent">{tab.label} could not be read.</p>
    );
  }
  if (!list.data) return <DummyRows count={4} />;
  const { rows, total } = list.data;
  return (
    <div
      className={`flex flex-col gap-2 ${list.isPlaceholderData ? "opacity-60" : ""}`}
    >
      {rows.length ? (
        <Ranked
          label={tab.label}
          named={tab.named}
          rows={rows.slice(0, shown).map((r) => rankedRow(tab, r, view, to))}
          visitorsColumn={tab.list !== "visitors"}
        />
      ) : (
        <p className="py-2 text-sm text-muted">None in this period.</p>
      )}
      {total > shown ? (
        <Button
          variant="link"
          className="self-start"
          onClick={() => setAll(true)}
        >
          All {full(total)}…
        </Button>
      ) : null}
      <Dialog
        open={all}
        onClose={() => setAll(false)}
        title={tab.label}
        aside={
          <span className="text-sm text-muted tabular-nums">
            {total > most
              ? `the first ${full(most)} of ${full(total)}`
              : full(total)}
          </span>
        }
        wide
      >
        <AllRows
          tab={tab}
          id={id}
          view={view}
          to={to}
          onNavigate={() => setAll(false)}
        />
      </Dialog>
    </div>
  );
}

/** Every row there is, up to a thousand, for the dialog. */
function AllRows({
  tab,
  id,
  view,
  to,
  onNavigate,
}: {
  tab: Tab;
  id: string;
  view: Ask;
  to: To;
  /** Shuts the dialog as a row takes the page elsewhere. */
  onNavigate: () => void;
}) {
  const list = useQuery({
    queryKey: qk.list(id, tab.list, tab.ask, most),
    queryFn: ({ signal }) =>
      getProjectsByIdListsByList(id, tab.list, tab.ask, most, signal),
  });
  if (list.isError) {
    return (
      <p className="text-sm text-accent">{tab.label} could not be read.</p>
    );
  }
  if (!list.data) return <DummyRows count={8} />;
  return (
    <Ranked
      label={tab.label}
      named={tab.named}
      rows={list.data.rows.map((r) => rankedRow(tab, r, view, to))}
      visitorsColumn={tab.list !== "visitors"}
      onNavigate={onNavigate}
    />
  );
}

/** One host chosen, other than none: the referrers are then its pages, which no filter names. */
function oneHost(view: Ask): boolean {
  const r = view.filters.referrer;
  return r?.length === 1 && r[0] !== "direct";
}

/** A row as its list shows it, and the filter pressing it adds. */
/** The parts there are, with a dot between each: seen 2026-11-15 22:05:09 UTC · Germany · Safari. */
function dotted(parts: ReactNode[]): ReactNode {
  const there = parts.filter(Boolean);
  if (!there.length) return undefined;
  return there.map((part, i) => (
    <Fragment key={i}>
      {i ? " · " : null}
      {part}
    </Fragment>
  ));
}

export function rankedRow(tab: Tab, r: ListRow, view: Ask, to: To): RankedRow {
  const base = { events: r.events, visitors: r.visitors };
  const by = (key: FilterName, said: string) => ({
    href: to({ [key]: [r.key] }),
    pickLabel: `Only ${said}`,
  });
  switch (tab.list) {
    case "names":
      return {
        ...base,
        id: r.key,
        name: r.key,
        title: r.key,
        ...by("name", r.key),
        extra: openable(r.link) ? (
          <OpenLink link={r.link} name={r.key} />
        ) : null,
        // What kind of name it is, an author or a page, where the site says.
        sub: r.tags?.length ? r.tags.join(" · ") : undefined,
      };
    case "tags":
      return {
        ...base,
        id: r.key,
        name: r.key,
        title: r.key,
        ...by("tag", r.key),
      };
    case "referrers": {
      // Once a host is chosen its rows are its pages, which no filter names.
      if (oneHost(view)) {
        return {
          ...base,
          id: r.key,
          name: r.key,
          title: r.key,
          extra: openable(r.key) ? (
            <OpenLink link={r.key} name={r.key} />
          ) : null,
        };
      }
      const said = r.key === "direct" ? "Direct" : r.key;
      return {
        ...base,
        id: r.key,
        name: said,
        title: said,
        ...by("referrer", said),
      };
    }
    case "campaigns": {
      const sub = [r.medium, r.campaign].filter(Boolean).join(" · ");
      return {
        ...base,
        id: `${r.key}\u0000${r.medium ?? ""}\u0000${r.campaign ?? ""}`,
        name: r.key,
        title: r.key,
        sub: sub || undefined,
        href: to(
          r.campaign
            ? { source: [r.key], campaign: [r.campaign] }
            : { source: [r.key] },
        ),
        pickLabel: `Only ${r.key}${r.campaign ? `, ${r.campaign}` : ""}`,
      };
    }
    case "countries": {
      const said = country(r.key);
      return {
        ...base,
        id: r.key,
        name: said,
        title: said,
        ...by("country", said),
      };
    }
    case "browsers":
    case "os": {
      const said = orUnknown(r.key);
      return {
        ...base,
        id: r.key,
        name: said,
        title: said,
        ...by(tab.list === "os" ? "os" : "browser", said),
      };
    }
    case "devices": {
      const said = deviceName(r.key);
      return { ...base, id: r.key, name: said, ...by("device", said) };
    }
    case "visitors":
      return {
        ...base,
        id: r.key,
        name: (
          <span className="inline-flex items-center gap-1.5">
            <VisitorId id={r.key} badges={r.badges} />
            {r.bot ? <BotMark /> : null}
          </span>
        ),
        title: [
          ...(r.badges ?? []).map((b) => `${b.key}: ${b.value}`),
          r.key,
        ].join(" · "),
        sub: dotted([
          r.lastSeen ? (
            <>
              seen <Time at={r.lastSeen} withZone />
            </>
          ) : null,
          r.country ? country(r.country) : null,
          r.browser ? orUnknown(r.browser) : null,
        ]),
        ...by("visitor", r.badges?.[0]?.value ?? visitorShort(r.key)),
      };
    case "data":
      return {
        ...base,
        id: `${r.dataKey}:${r.key}`,
        name: (
          <span>
            <span className="text-muted">{r.dataKey}:</span> {r.key}
          </span>
        ),
        title: `${r.dataKey}: ${r.key}`,
        ...by(`visitor.data.${r.dataKey ?? ""}`, `${r.dataKey}: ${r.key}`),
      };
  }
}
