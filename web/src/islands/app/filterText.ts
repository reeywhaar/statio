import {
  filterKeys,
  type EventType,
  type FilterKey,
  type FilterName,
  type Filters,
} from "@app/api/types";
import { filterNames } from "@app/islands/app/Filters";
import { filtersIn, isDataKey, type View } from "@app/islands/app/route";

/**
 * The filters as text, as GitHub writes its searches: `type:play country:DE !visitor:…`. A value
 * with a space or a quote in it is in quotes; a `!` (or `-`) before a filter leaves its value out.
 */

/** One word of the text, where it lies, and what it says when it is a filter. */
export type Token = {
  start: number;
  end: number;
  text: string;
  /** Where the text starts after a `!` or `-`, and whether there was one. */
  not: boolean;
  /** The filter named before the colon, when it is one. */
  key?: FilterName;
  /** Where the colon is, when there is one. */
  colon?: number;
  /** The value after the colon, unquoted. */
  value?: string;
};

/** Every filter by the names it is typed as: its key, and its label where that differs. */
const byName: [string, FilterKey][] = filterKeys.flatMap((k) => {
  const label = filterNames[k].toLowerCase();
  return label === k
    ? [[k, k] as [string, FilterKey]]
    : [[k, k] as [string, FilterKey], [label, k] as [string, FilterKey]];
});

/** The filter a name before a colon is: browser, os, system, or visitor.data.type. */
export function keyNamed(raw: string): FilterName | undefined {
  const trimmed = raw.trim();
  if (isDataKey(trimmed)) return trimmed;
  const name = trimmed.toLowerCase();
  return byName.find(([n]) => n === name)?.[1];
}

/** The filters whose name starts with what was typed: "brow" is Browser, "" is every one. */
export function keysStartingWith(raw: string): FilterKey[] {
  const name = raw.trim().toLowerCase();
  return [
    ...new Set(byName.filter(([n]) => n.startsWith(name)).map(([, k]) => k)),
  ];
}

/** A value as the text writes it: in quotes when a space or a quote would cut it short. */
export function quoted(value: string): string {
  return value === "" || /[\s"]/.test(value)
    ? `"${value.replace(/["\\]/g, (c) => `\\${c}`)}"`
    : value;
}

function unquoted(raw: string): string {
  if (!raw.startsWith('"')) return raw;
  const body =
    raw.endsWith('"') && raw.length > 1 ? raw.slice(1, -1) : raw.slice(1);
  return body.replace(/\\(.)/g, "$1");
}

/** One filter as the text writes it: `country:DE`, `!visitor:…`. */
export function filterWord(
  key: FilterName,
  value: string,
  not = false,
): string {
  return `${not ? "!" : ""}${key}:${quoted(value)}`;
}

/** The text's words: apart at spaces, a quoted part kept whole. */
export function tokens(text: string): Token[] {
  const out: Token[] = [];
  let i = 0;
  while (i < text.length) {
    if (/\s/.test(text[i]!)) {
      i++;
      continue;
    }
    const start = i;
    let quote = false;
    while (i < text.length && (quote || !/\s/.test(text[i]!))) {
      if (text[i] === "\\" && quote) i++;
      else if (text[i] === '"') quote = !quote;
      i++;
    }
    out.push(word(text.slice(start, i), start));
  }
  return out;
}

function word(text: string, start: number): Token {
  const not = text.startsWith("!") || text.startsWith("-");
  const body = not ? text.slice(1) : text;
  const t: Token = { start, end: start + text.length, text, not };
  const colon = body.indexOf(":");
  if (colon > 0) {
    t.colon = start + (not ? 1 : 0) + colon;
    t.key = keyNamed(body.slice(0, colon));
    t.value = unquoted(body.slice(colon + 1));
  }
  return t;
}

/** The word the caret is in or just after, or none where it stands between words. */
export function tokenAt(text: string, caret: number): Token | undefined {
  return tokens(text).find((t) => t.start <= caret && caret <= t.end);
}

/** A view's filters as text: those kept, then those left out, in the filters' order. */
export function viewText(view: View): string {
  const words: string[] = [];
  for (const k of filtersIn(view.filters)) {
    for (const v of view.filters[k] ?? []) words.push(filterWord(k, v));
  }
  for (const k of filtersIn(view.not)) {
    for (const v of view.not?.[k] ?? []) words.push(filterWord(k, v, true));
  }
  return words.join(" ");
}

/**
 * The view the text names: its filters, each once. A type may be written by its label as well,
 * type:Plays. Words that name no filter, or no value, are passed over.
 */
export function textView(
  view: View,
  text: string,
  types: readonly EventType[],
): View {
  const filters: Filters = {};
  const not: Filters = {};
  for (const t of tokens(text)) {
    if (!t.key || !t.value) continue;
    let value = t.value;
    if (t.key === "type") {
      const lower = value.toLowerCase();
      value =
        types.find(
          (ty) => ty.slug === value || ty.label.toLowerCase() === lower,
        )?.slug ?? value;
    }
    const into = t.not ? not : filters;
    const now = into[t.key] ?? [];
    if (!now.includes(value)) into[t.key] = [...now, value];
  }
  return { ...view, filters, not };
}

/** The text with one word put in place of another, or added at the caret, and a space after. */
export function replaced(
  text: string,
  at: { start: number; end: number },
  put: string,
): { text: string; caret: number } {
  const before = text.slice(0, at.start);
  const after = text.slice(at.end).replace(/^\s*/, "");
  const lead = before === "" || /\s$/.test(before) ? before : `${before} `;
  const next = `${lead}${put} ${after}`;
  return { text: next, caret: lead.length + put.length + 1 };
}
