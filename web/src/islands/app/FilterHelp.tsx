import { useState, type ReactNode } from "react";

import { Dialog } from "@app/components/Dialog";
import { QuestionIcon } from "@app/components/icons/Icon";

const examples: [string, ReactNode][] = [
  ["type:play", "Plays."],
  ["type:play type:like", "The same filter twice: plays or likes."],
  ["type:play country:DE", "Different filters: plays from Germany."],
  [
    "!country:DE",
    <>
      Everything except Germany. Events with no country are included.{" "}
      <Code>-country:DE</Code> works too.
    </>,
  ],
  [
    'name:"/a b"',
    <>
      A value with a space goes in quotes. Write a quote inside as{" "}
      <Code>{'\\"'}</Code>.
    </>,
  ],
  [
    "name:/x:y",
    <>
      The first colon ends the filter&apos;s name, so the value is{" "}
      <Code>/x:y</Code>.
    </>,
  ],
  [
    "visitor:4d5e6f73",
    "Part of a visitor id: every visitor whose id contains it.",
  ],
  ["ip:203.0.113.9", "Events from one address, from any visitor."],
  [
    "!visitor.data.type:admin",
    "Everybody but visitors your site said are admins, including their visits from before it said so.",
  ],
  [
    "country:unknown",
    <>
      Events with no country. <Code>referrer:direct</Code> is events with no
      referrer.
    </>,
  ],
];

const filters: [string, string][] = [
  ["type", "An event type's slug or label"],
  ["name, tag", "As the What list shows them"],
  ["referrer", "A host, or direct"],
  ["source, campaign", "A campaign's source or name"],
  ["country", "A two-letter code, or unknown"],
  ["browser, os, device", "As the On list shows them"],
  ["visitor", "A visitor id, or part of one"],
  ["ip", "An IPv4 or IPv6 address"],
  ["visitor.data.<key>", "A value your site sent about the visitor"],
];

/** The ? in the filter field: how to write filters, in a dialog. */
export function FilterHelp() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-label="How to write filters"
        title="How to write filters"
        onClick={() => setOpen(true)}
        className="shrink-0 rounded-full p-0.5 text-faint hover:bg-fill hover:text-fg"
      >
        <QuestionIcon />
      </button>
      <Dialog open={open} onClose={() => setOpen(false)} title="Filters">
        <div className="flex flex-col gap-4 text-sm">
          <p>
            Type filters as <Code>name:value</Code>, separated by spaces. Press
            Enter to apply them. Suggestions follow what you type; pick one with
            the arrow keys and Enter, or click it.
          </p>
          <table className="w-full">
            <tbody>
              {examples.map(([code, said]) => (
                <tr key={code} className="border-t border-line align-top">
                  <td className="py-1.5 pr-3 whitespace-nowrap">
                    <Code>{code}</Code>
                  </td>
                  <td className="py-1.5 text-muted">{said}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <table className="w-full">
            <caption className="pb-1 text-left text-xs text-muted">
              Filters
            </caption>
            <tbody>
              {filters.map(([names, said]) => (
                <tr key={names} className="border-t border-line align-top">
                  <td className="py-1.5 pr-3 whitespace-nowrap">
                    <Code>{names}</Code>
                  </td>
                  <td className="py-1.5 text-muted">{said}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Dialog>
    </>
  );
}

function Code({ children }: { children: string }) {
  return (
    <code className="rounded bg-fill px-1 py-0.5 font-mono text-xs whitespace-nowrap">
      {children}
    </code>
  );
}
