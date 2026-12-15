import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { useQueries, useQuery } from "@tanstack/react-query";

import { getProjectsByIdListsByList } from "@app/api/actions";
import type { Ask } from "@app/api/ask";
import { qk } from "@app/api/keys";
import { CrossIcon, SearchIcon } from "@app/components/icons/Icon";
import type {
  EventType,
  FilterKey,
  FilterName,
  ListName,
} from "@app/api/types";
import { FilterHelp } from "@app/islands/app/FilterHelp";
import {
  filterLabel,
  FilterValue,
  filterValue,
} from "@app/islands/app/Filters";
import {
  filterWord,
  keyNamed,
  keysStartingWith,
  replaced,
  textView,
  tokenAt,
  tokens,
  viewText,
} from "@app/islands/app/filterText";
import { Link } from "@app/islands/app/Link";
import { go, isDataKey, narrowing, type View } from "@app/islands/app/route";

/** Lists that can be long, matched by the server as it is typed: a few rows each. */
const searched: { list: ListName; key: FilterKey }[] = [
  { list: "names", key: "name" },
  { list: "tags", key: "tag" },
  { list: "referrers", key: "referrer" },
  { list: "campaigns", key: "source" },
  { list: "visitors", key: "visitor" },
];

/** Lists that are short, read whole once and matched here by what a person reads: Germany, not DE. */
const short: { list: ListName; key: FilterKey }[] = [
  { list: "countries", key: "country" },
  { list: "browsers", key: "browser" },
  { list: "os", key: "os" },
  { list: "devices", key: "device" },
];

// The fewest rows a list gives, which is plenty: a dozen suggestions are shown in all.
const each = 10;
const most = 12;

/** Whether what was typed reads as a whole IP address, v4 or v6: no list holds addresses. */
function addressLike(s: string): boolean {
  const v4 = s.split(".");
  if (v4.length === 4 && !s.includes(":")) {
    return v4.every((p) => /^\d{1,3}$/.test(p) && Number(p) < 256);
  }
  return /^[0-9a-f:.]+$/.test(s) && s.split(":").length >= 3;
}

type Suggestion =
  | { kind: "key"; key: FilterName }
  | { kind: "value"; key: FilterName; value: string };

/**
 * The filters as text, as GitHub writes a search: `type:play country:DE !visitor:…`, each value
 * marked. The word under the caret is completed from every list: a filter's name, then its
 * values, each a link to the view with it. Enter takes the text, arrows move, Escape closes, or
 * with the list closed puts the text back as the page has it.
 */
export function FilterSearch({
  id,
  view,
  types,
  address,
}: {
  id: string;
  view: View;
  types: readonly EventType[];
  /** The address of a view: the page's own, with other filters. */
  address: (view: View) => string;
}) {
  const input = useRef<HTMLInputElement>(null);
  const mirror = useRef<HTMLDivElement>(null);
  const applied = viewText(view);
  const [text, setText] = useState(applied);
  const [caret, setCaret] = useState(applied.length);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const listId = useId();

  // The text follows the page: a row pressed elsewhere, or Back, is written anew.
  const [shownFor, setShownFor] = useState(applied);
  if (shownFor !== applied) {
    setShownFor(applied);
    setText(applied);
    setCaret(applied.length);
    setActive(-1);
  }

  // The word being typed, asked about once the typing pauses.
  const live = tokenAt(text, caret);
  const word = live ? text.slice(live.start, caret) : "";
  const [typed, setTyped] = useState(word);
  useEffect(() => {
    const t = setTimeout(() => setTyped(word), 200);
    return () => clearTimeout(t);
  }, [word]);

  // The marked text scrolls with what is typed over it.
  const sync = () => {
    const m = mirror.current;
    const i = input.current;
    if (m && i && m.scrollLeft !== i.scrollLeft) m.scrollLeft = i.scrollLeft;
  };
  useLayoutEffect(sync, [text, caret]);

  // Safari moves the caret without a word: a tap leaves it at the end of the text with the field
  // still showing the start, and the space-bar trackpad carries it along and scrolls the field,
  // or not, firing selectionchange and scroll late or never. So while the field has the focus,
  // every frame looks: a caret that moved is scrolled into view, and the marked text kept under
  // the field. On a touch screen the caret keeps a margin of text beyond it, so that the
  // trackpad, which stops at the field's edge, always has letters there to move onto.
  useEffect(() => {
    const field = input.current;
    if (!field) return;
    const measure = document.createElement("canvas").getContext("2d");
    const touch = window.matchMedia?.("(pointer: coarse)").matches ?? false;
    let at = -1;
    let value = "";
    const reveal = () => {
      const now = field.selectionEnd ?? field.value.length;
      if (now === at && field.value === value) return;
      at = now;
      value = field.value;
      setCaret(now);
      if (!measure) return;
      measure.font = getComputedStyle(field).font;
      const x = measure.measureText(field.value.slice(0, now)).width;
      const room = field.clientWidth;
      const margin = touch ? Math.min(24, room / 4) : 2;
      const lead = touch ? margin : 0;
      if (x > field.scrollLeft + room - margin) {
        field.scrollLeft = x - room + margin;
      } else if (x < field.scrollLeft + lead) {
        field.scrollLeft = Math.max(0, x - lead);
      }
    };
    let frame = 0;
    const keep = () => {
      reveal();
      sync();
      frame = requestAnimationFrame(keep);
    };
    const start = () => {
      at = -1;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(keep);
    };
    const stop = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(sync);
    };
    field.addEventListener("focus", start);
    field.addEventListener("blur", stop);
    if (document.activeElement === field) start();
    return () => {
      field.removeEventListener("focus", start);
      field.removeEventListener("blur", stop);
      cancelAnimationFrame(frame);
    };
    // sync reads only refs.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const not = typed.startsWith("!") || typed.startsWith("-");
  const body = not ? typed.slice(1) : typed;
  const colon = body.indexOf(":");
  // "browser:fi" asks one filter's values; "brow", the start of a filter's name, offers the
  // filter and lists its values; anything else is matched against every filter's values.
  const target = colon > 0 ? keyNamed(body.slice(0, colon)) : undefined;
  const q = (target ? body.slice(colon + 1) : body)
    .replace(/^"|"$/g, "")
    .trim()
    .toLowerCase();
  const named = colon < 0 && body.length >= 2 ? keysStartingWith(body) : [];
  const wants = (key: FilterKey) =>
    target ? target === key : colon < 0 && (q !== "" || named.includes(key));
  // What a long list is asked to match: the value typed, or nothing for its top rows.
  const matchFor = (key: FilterKey) =>
    target === key || (!target && !named.includes(key)) ? q : "";

  // Each list under the view without its own filter, so a filter in force is one to change.
  const askWithout = (key: FilterKey): Ask => {
    const { not: was, ...rest } = view;
    const filters = { ...view.filters };
    const left = { ...was };
    delete filters[key];
    delete left[key];
    if (key === "name") delete filters.type;
    return Object.keys(left).length
      ? { ...rest, filters, not: left }
      : { ...rest, filters };
  };
  const matched = useQueries({
    queries: searched.map(({ list, key }) => {
      const ask = askWithout(key);
      const match = matchFor(key);
      return {
        queryKey: qk.list(id, list, ask, each, match),
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          getProjectsByIdListsByList(id, list, ask, each, signal, match),
        enabled: open && wants(key),
      };
    }),
  });
  const whole = useQueries({
    queries: short.map(({ list, key }) => {
      const ask = askWithout(key);
      return {
        queryKey: qk.list(id, list, ask, 1000),
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          getProjectsByIdListsByList(id, list, ask, 1000, signal),
        enabled: open && wants(key),
        staleTime: 60_000,
      };
    }),
  });

  // What sites say of visitors, every key's every value, read whole: what visitor.data. offers,
  // and where a word typed is looked for too.
  const dataTarget = target && isDataKey(target) ? target : undefined;
  const dataAsk: Ask = {
    period: view.period,
    who: view.who,
    filters: Object.fromEntries(
      Object.entries(view.filters).filter(([k]) => !isDataKey(k)),
    ),
  };
  const data = useQuery({
    queryKey: qk.list(id, "data", dataAsk, 1000),
    queryFn: ({ signal }) =>
      getProjectsByIdListsByList(id, "data", dataAsk, 1000, signal),
    enabled: open && (dataTarget !== undefined || (colon < 0 && body !== "")),
    staleTime: 60_000,
  });
  const dataRows = data.data?.rows ?? [];

  // The filters the rest of the text names: the word being typed is not one yet.
  const others = live ? text.slice(0, live.start) + text.slice(live.end) : text;
  const now = textView(view, others, types);
  const out: Suggestion[] = [];
  const push = (key: FilterName, value: string) => {
    if ((not ? now.not : now.filters)?.[key]?.includes(value)) return;
    if (
      out.some((s) => s.kind === "value" && s.key === key && s.value === value)
    ) {
      return;
    }
    out.push({ kind: "value", key, value });
  };
  // A value holds what was typed, or its filter was named and any value of it does.
  const holds = (key: FilterKey, said: string) =>
    wants(key) &&
    ((matchFor(key) === "" && (target === key || named.includes(key))) ||
      said.toLowerCase().includes(q));
  if (colon < 0) {
    for (const key of keysStartingWith(body)) out.push({ kind: "key", key });
    // A key of visitor data by its whole name or its own: "vis" or "typ" offers
    // visitor.data.type.
    if (body !== "") {
      const lower = body.toLowerCase();
      for (const k of new Set(dataRows.map((r) => r.dataKey ?? ""))) {
        const name = `visitor.data.${k}` as const;
        if (
          k &&
          (name.startsWith(lower) || k.toLowerCase().startsWith(lower))
        ) {
          out.push({ kind: "key", key: name });
        }
      }
    }
  }
  for (const r of dataRows) {
    const name = `visitor.data.${r.dataKey ?? ""}` as const;
    if (
      dataTarget
        ? dataTarget === name && r.key.toLowerCase().includes(q)
        : colon < 0 && q !== "" && r.key.toLowerCase().includes(q)
    ) {
      push(name, r.key);
    }
  }
  if ((!target || target === "ip") && addressLike(q)) push("ip", q);
  for (const t of types) {
    if (
      holds("type", t.label) ||
      (wants("type") && t.slug.includes(q) && q !== "")
    ) {
      push("type", t.slug);
    }
  }
  searched.forEach(({ key }, i) => {
    if (!wants(key)) return;
    for (const r of matched[i]?.data?.rows ?? []) push(key, r.key);
  });
  short.forEach(({ key }, i) => {
    for (const r of whole[i]?.data?.rows ?? []) {
      if (holds(key, filterValue(key, r.key, types))) push(key, r.key);
    }
  });
  const shown = out.slice(0, most);
  const busy =
    [...matched, ...whole].some((r) => r.isFetching) || data.isFetching;
  const listed =
    open && (shown.length > 0 || (target !== undefined && q !== ""));

  // Where a suggestion goes: the word under the caret, or the caret between words.
  const at = live ?? { start: caret, end: caret };
  const liveNot = live?.not ?? false;
  const after = (s: Extract<Suggestion, { kind: "value" }>) =>
    replaced(text, at, filterWord(s.key, s.value, liveNot)).text;
  const moveTo = (next: string, to: number) => {
    setText(next);
    setCaret(to);
    setActive(-1);
    requestAnimationFrame(() => {
      input.current?.setSelectionRange(to, to);
      sync();
    });
  };
  const take = (s: Suggestion) => {
    if (s.kind === "key") {
      const w = `${liveNot ? "!" : ""}${s.key}:`;
      const next = text.slice(0, at.start) + w + text.slice(at.end);
      moveTo(next, at.start + w.length);
      return;
    }
    setOpen(false);
    go(address(textView(view, after(s), types)), { stay: true });
  };
  const apply = () => {
    setOpen(false);
    go(address(textView(view, text, types)), { stay: true });
  };
  const key = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      setOpen(true);
      const n = shown.length;
      if (n) {
        setActive((a) =>
          e.key === "ArrowDown" ? (a + 1) % n : a <= 0 ? n - 1 : a - 1,
        );
      }
    } else if (e.key === "Enter") {
      e.preventDefault();
      // A word that is no filter yet takes the first suggestion: "germ" is Germany.
      const chosen =
        shown[active] ??
        (live && !live.key && word !== "" ? shown[0] : undefined);
      if (open && chosen) take(chosen);
      else apply();
    } else if (e.key === "Escape") {
      if (open) setOpen(false);
      else moveTo(applied, applied.length);
    }
  };
  const read = () => {
    setCaret(input.current?.selectionStart ?? text.length);
    sync();
  };
  const cleared: View = { ...view, filters: {}, not: {} };

  return (
    <div className="relative w-full">
      <div className="flex min-h-8 items-center gap-2 rounded-md border border-line bg-bg px-3 focus-within:border-brand focus-within:ring-1 focus-within:ring-brand">
        <SearchIcon className="pointer-events-none shrink-0 text-faint" />
        <div className="relative min-w-0 flex-1">
          {/* The text again, under the field's own, which is clear: the same letters in the
              same places, its values marked. */}
          <div
            ref={mirror}
            aria-hidden
            className="pointer-events-none absolute inset-0 overflow-hidden py-[5px] text-sm leading-5 whitespace-pre text-fg"
          >
            {marked(text)}
            {/* The field keeps room for the caret after the last letter, and scrolls that far. */}
            <span className="inline-block w-0.5" />
          </div>
          <input
            ref={input}
            type="text"
            role="combobox"
            aria-label="Filters"
            aria-expanded={listed}
            aria-controls={listId}
            aria-activedescendant={
              listed && shown[active] ? `${listId}-${active}` : undefined
            }
            placeholder="Filter, as type:play country:DE !visitor:…"
            autoComplete="off"
            spellCheck={false}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setCaret(e.target.selectionStart ?? e.target.value.length);
              setActive(-1);
              setOpen(true);
            }}
            onSelect={read}
            onKeyUp={read}
            onScroll={sync}
            onFocus={() => setOpen(true)}
            onBlur={() => setOpen(false)}
            onKeyDown={key}
            className="relative block w-full bg-transparent py-[5px] text-sm leading-5 text-transparent caret-fg placeholder:text-faint selection:bg-brand/25 focus:outline-none"
          />
        </div>
        {narrowing(view) ? (
          <Link
            stay
            href={address(cleared)}
            aria-label="Clear the filters"
            title="Clear the filters"
            className="shrink-0 rounded-full p-0.5 text-faint hover:bg-fill hover:text-fg"
          >
            <CrossIcon />
          </Link>
        ) : text !== "" ? (
          <button
            type="button"
            aria-label="Clear the filters"
            title="Clear the filters"
            onClick={() => moveTo("", 0)}
            className="shrink-0 rounded-full p-0.5 text-faint hover:bg-fill hover:text-fg"
          >
            <CrossIcon />
          </button>
        ) : null}
        <FilterHelp />
      </div>
      {listed ? (
        <ul
          id={listId}
          role="listbox"
          aria-label="Suggestions"
          className="raised absolute z-20 mt-1 max-h-80 w-80 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-md border border-line bg-bg py-1"
        >
          {shown.map((s, i) => {
            const row = `flex w-full min-w-0 gap-1 px-3 py-1.5 text-left text-sm ${i === active ? "bg-fill" : ""}`;
            return (
              <li
                key={s.kind === "key" ? s.key : `${s.key}:${s.value}`}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={i === active}
              >
                {s.kind === "key" ? (
                  <button
                    type="button"
                    // Kept from taking focus, so the field's blur does not close the list first.
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => take(s)}
                    onMouseEnter={() => setActive(i)}
                    className={row}
                  >
                    <span className="font-medium">
                      {liveNot ? "!" : ""}
                      {s.key}:
                    </span>
                    {filterLabel(s.key).toLowerCase() !== s.key ? (
                      <span className="text-muted">{filterLabel(s.key)}</span>
                    ) : null}
                  </button>
                ) : (
                  <Link
                    stay
                    href={address(textView(view, after(s), types))}
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => setOpen(false)}
                    onMouseEnter={() => setActive(i)}
                    className={row}
                    title={s.value}
                  >
                    {liveNot ? <span className="text-accent">Not</span> : null}
                    <span className="shrink-0 text-muted">
                      {liveNot
                        ? filterLabel(s.key).toLowerCase()
                        : filterLabel(s.key)}
                      :
                    </span>
                    <span className="min-w-0 truncate">
                      <FilterValue
                        filterKey={s.key}
                        value={s.value}
                        types={types}
                      />
                    </span>
                  </Link>
                )}
              </li>
            );
          })}
          {!shown.length ? (
            <li className="px-3 py-1.5 text-sm text-muted">
              {busy || typed !== word ? "Searching…" : "No matches."}
            </li>
          ) : null}
        </ul>
      ) : null}
    </div>
  );
}

/** The text with each filter's value marked, and a ! that leaves one out. */
function marked(text: string): ReactNode[] {
  const parts: ReactNode[] = [];
  let i = 0;
  for (const t of tokens(text)) {
    if (t.start > i) parts.push(text.slice(i, t.start));
    if (t.key && t.colon !== undefined) {
      parts.push(
        <span key={t.start}>
          {t.not ? <span className="text-accent">{text[t.start]}</span> : null}
          {text.slice(t.start + (t.not ? 1 : 0), t.colon + 1)}
          <span className="rounded-sm bg-brand/15 text-brand">
            {text.slice(t.colon + 1, t.end)}
          </span>
        </span>,
      );
    } else {
      parts.push(t.text);
    }
    i = t.end;
  }
  if (i < text.length) parts.push(text.slice(i));
  return parts;
}
