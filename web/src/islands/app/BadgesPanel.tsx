import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseQueryResult,
} from "@tanstack/react-query";

import {
  getProjectsByIdListsByList,
  patchProjectsById,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Project } from "@app/api/types";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { useGuardedClose } from "@app/components/guard";
import { GripIcon } from "@app/components/icons/Icon";
import { Panel } from "@app/components/Panel";
import { TextField } from "@app/components/TextField";
import { defaultView } from "@app/islands/app/route";
import { VisitorId } from "@app/islands/app/VisitorId";

// As many as fit under an id in a row of the log.
const most = 5;
const keyShape = /^[A-Za-z0-9_-]{1,64}$/;
const sampleId = "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70";

/** Every key of the project's visitor data, all time, with a few of its values, the commonest first. */
function useDataKeys(id: string, enabled: boolean) {
  const ask = { ...defaultView, period: "all" as const };
  const data = useQuery({
    queryKey: qk.list(id, "data", ask, 1000),
    queryFn: ({ signal }) =>
      getProjectsByIdListsByList(id, "data", ask, 1000, signal),
    enabled,
  });
  const samples = new Map<string, string[]>();
  for (const r of data.data?.rows ?? []) {
    const k = r.dataKey ?? "";
    const values = samples.get(k) ?? [];
    if (values.length < 3) values.push(r.key);
    samples.set(k, values);
  }
  return { samples, pending: data.isPending && enabled };
}

/**
 * A made-up visitor with the badges and a value each of them has had: the caption on a line of
 * its own, the visitor in a box as a row of a list has them, the same in the panel and the dialog.
 * The badges follow the id on its line while there is room, and wrap when there is not.
 */
function Preview({
  caption,
  keys,
  samples,
}: {
  caption: string;
  keys: string[];
  samples: Map<string, string[]>;
}) {
  return (
    <div className="flex flex-col gap-1.5 text-sm">
      <span className="text-muted">{caption}</span>
      <div className="rounded-lg border border-line bg-bg px-(--h-padding) py-2.5">
        <VisitorId
          inline
          wrap
          id={sampleId}
          badges={keys.map((k) => ({
            key: k,
            value: samples.get(k)?.[0] ?? "",
          }))}
        />
      </div>
    </div>
  );
}

/**
 * Which values of visitor data show as badges under each visitor's id, in the lists, the log
 * and Live: their name, their type.
 */
export function BadgesPanel({
  state,
}: {
  state: UseQueryResult<{ project: Project }>;
}) {
  const project = state.data?.project;
  const [editing, setEditing] = useState(false);
  const { samples } = useDataKeys(project?.id ?? "", project !== undefined);
  const shown = project?.visitorBadges ?? [];
  return (
    <Panel
      title="Visitor badges"
      description="Values of visitor data shown as badges under each visitor's id, such as their name. Your site sends the data with its events."
      actions={
        project ? <Button onClick={() => setEditing(true)}>Edit</Button> : null
      }
      state={state}
    >
      {project ? (
        <div className="flex flex-col gap-3">
          {shown.length ? (
            <Preview
              caption="A visitor shows as"
              keys={shown}
              samples={samples}
            />
          ) : (
            <p className="text-sm text-muted">
              No badges: visitors show as their id.
            </p>
          )}
          <BadgesDialog
            project={project}
            samples={samples}
            open={editing}
            onClose={() => setEditing(false)}
          />
        </div>
      ) : null}
    </Panel>
  );
}

function BadgesDialog({
  project,
  samples,
  open,
  onClose,
}: {
  project: Project;
  samples: Map<string, string[]>;
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [chosen, setChosen] = useState<string[]>(project.visitorBadges);
  const [other, setOther] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    if (!open) return;
    setChosen(project.visitorBadges);
    setOther("");
    setError("");
    // The project as it is when the dialog opens, not as it changes under it.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  const dirty = chosen.join(",") !== project.visitorBadges.join(",");
  const shut = () => {
    setChosen(project.visitorBadges);
    setError("");
    onClose();
  };
  const close = useGuardedClose(dirty, shut);
  const save = useMutation({
    mutationFn: () => patchProjectsById(project.id, { visitorBadges: chosen }),
    onSuccess: () => {
      // The badges are in every list and log of the project, besides the project itself.
      void client.invalidateQueries();
      onClose();
    },
    onError: (err) => setError(messageOf(err)),
  });

  // The ones chosen, in their order, then every other key the visitors have.
  const keys = [
    ...chosen,
    ...[...samples.keys()].filter((k) => !chosen.includes(k)).toSorted(),
  ];
  const toggle = (k: string) =>
    setChosen((c) => (c.includes(k) ? c.filter((x) => x !== k) : [...c, k]));
  // A chosen key moved from one place to another among the chosen.
  const move = (from: number, to: number) =>
    setChosen((c) => {
      if (from < 0 || to < 0 || from >= c.length || to >= c.length) return c;
      const next = [...c];
      const [k] = next.splice(from, 1);
      next.splice(to, 0, k!);
      return next;
    });

  // The key held by its handle. It stays where it is, faded, while a line shows the gap it would
  // be dropped into, and moves there when it is let go: nothing moves under the pointer.
  const [held, setHeld] = useState<string | null>(null);
  // The gap it would go into: before the chosen key at that place, or after the last.
  const [gap, setGap] = useState<number | null>(null);
  const rows = useRef(new Map<string, HTMLLIElement>());
  const handles = useRef(new Map<string, HTMLButtonElement>());
  // What the window's listeners read, rather than what they closed over when the drag began.
  const latest = useRef({ chosen, gap });
  latest.current = { chosen, gap };
  useEffect(() => {
    if (!held) return;
    const from = () => latest.current.chosen.indexOf(held);
    // The gap is after every chosen row whose middle the pointer is below. One either side of
    // the held row is where it is already, and no gap at all.
    const follow = (e: PointerEvent) => {
      const at = from();
      if (at < 0) return;
      let g = 0;
      for (const k of latest.current.chosen) {
        const r = rows.current.get(k)?.getBoundingClientRect();
        if (r && e.clientY > r.top + r.height / 2) g++;
      }
      setGap(g === at || g === at + 1 ? null : g);
    };
    const drop = () => {
      const at = from();
      const g = latest.current.gap;
      if (at >= 0 && g !== null) move(at, g > at ? g - 1 : g);
      setHeld(null);
      setGap(null);
    };
    window.addEventListener("pointermove", follow);
    window.addEventListener("pointerup", drop);
    window.addEventListener("pointercancel", drop);
    return () => {
      window.removeEventListener("pointermove", follow);
      window.removeEventListener("pointerup", drop);
      window.removeEventListener("pointercancel", drop);
    };
  }, [held]);
  const add = (e: FormEvent) => {
    e.preventDefault();
    const k = other.trim();
    if (!keyShape.test(k)) {
      setError("A key is 1 to 64 letters, digits, underscores and dashes.");
      return;
    }
    setError("");
    setOther("");
    if (!chosen.includes(k) && chosen.length < most) setChosen([...chosen, k]);
  };

  return (
    <Dialog
      open={open}
      onClose={close}
      title="Visitor badges"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button
            variant="solid"
            onClick={() => save.mutate()}
            disabled={save.isPending || !dirty}
          >
            Save
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4 text-sm">
        <p className="text-muted">
          Pick the keys whose values show under each visitor&apos;s id, up to{" "}
          {most}, in this order. Visitors without a key show no badge for it.
        </p>
        {keys.length ? (
          <ul
            aria-label="Keys of visitor data"
            className={`flex flex-col divide-y divide-line rounded-lg border border-line ${held ? "select-none" : ""}`}
          >
            {keys.map((k) => {
              const on = chosen.includes(k);
              const at = chosen.indexOf(k);
              return (
                <li
                  key={k}
                  ref={(el) => {
                    if (el) rows.current.set(k, el);
                    else rows.current.delete(k);
                  }}
                  className={`relative flex items-center gap-2 py-2 pr-3 pl-1 ${held === k ? "opacity-40" : ""}`}
                >
                  {/* The gap it would be dropped into: a line drawn over the border between
                      rows rather than in the flow, so no row moves while the pointer does. */}
                  {on && gap === at ? (
                    <span className="pointer-events-none absolute inset-x-0 -top-px h-0.5 bg-brand" />
                  ) : null}
                  {on && gap === chosen.length && at === chosen.length - 1 ? (
                    <span className="pointer-events-none absolute inset-x-0 -bottom-px h-0.5 bg-brand" />
                  ) : null}
                  {on ? (
                    <button
                      type="button"
                      ref={(el) => {
                        if (el) handles.current.set(k, el);
                        else handles.current.delete(k);
                      }}
                      aria-label={`Move ${k}`}
                      title="Drag to move, or use the arrow keys"
                      disabled={chosen.length < 2}
                      onPointerDown={(e) => {
                        if (e.button !== 0) return;
                        e.preventDefault();
                        setHeld(k);
                      }}
                      onKeyDown={(e) => {
                        const to =
                          e.key === "ArrowUp"
                            ? at - 1
                            : e.key === "ArrowDown"
                              ? at + 1
                              : -1;
                        if (to < 0 || to >= chosen.length) return;
                        e.preventDefault();
                        move(at, to);
                        // Moved in the page, the handle loses focus; it is given back.
                        requestAnimationFrame(() =>
                          handles.current.get(k)?.focus(),
                        );
                      }}
                      className="shrink-0 cursor-grab touch-none self-stretch rounded px-0.5 text-faint hover:bg-fill hover:text-fg active:cursor-grabbing disabled:cursor-default disabled:opacity-30 disabled:hover:bg-transparent"
                    >
                      <GripIcon />
                    </button>
                  ) : (
                    // Where a handle would be, so the boxes line up down the list.
                    <span className="w-5 shrink-0" />
                  )}
                  <label className="flex min-w-0 flex-1 items-center gap-2">
                    <input
                      type="checkbox"
                      checked={on}
                      disabled={!on && chosen.length >= most}
                      onChange={() => toggle(k)}
                    />
                    <span className="font-mono text-xs">{k}</span>
                    <span className="min-w-0 truncate text-muted">
                      {samples.get(k)?.join(", ") ?? "Not sent yet"}
                    </span>
                  </label>
                </li>
              );
            })}
          </ul>
        ) : (
          <p className="text-muted">
            No visitor data yet. Your site sends it with events as{" "}
            <code className="font-mono text-xs">
              {'"visitor": {"id": …, "data": {"name": …}}'}
            </code>
            .
          </p>
        )}
        <form onSubmit={add} className="flex items-center gap-2">
          <TextField
            className="min-w-0 flex-1"
            value={other}
            onChange={(e) => setOther(e.target.value)}
            placeholder="Another key, not sent yet"
            aria-label="Another key"
            autoComplete="off"
            spellCheck={false}
          />
          <Button
            type="submit"
            disabled={!other.trim() || chosen.length >= most}
          >
            Add
          </Button>
        </form>
        <Preview
          caption="A visitor will show as"
          keys={chosen}
          samples={samples}
        />
        {error ? <p className="text-accent">{error}</p> : null}
      </div>
    </Dialog>
  );
}
