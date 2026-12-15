import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { getProjects, postProjects } from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Retention } from "@app/api/types";
import { Sparkline } from "@app/charts/Sparkline";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { DummyRows } from "@app/components/Dummy";
import { Field, Fields } from "@app/components/Field";
import { useGuardedClose } from "@app/components/guard";
import { Panel } from "@app/components/Panel";
import { Select } from "@app/components/Select";
import { TextField } from "@app/components/TextField";
import { full } from "@app/format";
import { Link } from "@app/islands/app/Link";
import { go, paths } from "@app/islands/app/route";

export const retentions: { value: Retention; label: string }[] = [
  { value: "forever", label: "Forever" },
  { value: "1y", label: "A year" },
  { value: "3mo", label: "Three months" },
];

export const retentionLabel = (r: Retention) =>
  retentions.find((x) => x.value === r)?.label ?? r;

/** The signed-in user's projects, each with its last 30 days, and a way to add another. */
export function Projects() {
  const projects = useQuery({ queryKey: qk.projects, queryFn: getProjects });
  const [adding, setAdding] = useState(false);
  const list = projects.data?.projects ?? [];

  return (
    <main className="mx-auto flex w-full max-w-6xl flex-col gap-6 px-(--h-padding) py-6">
      <Panel
        title="Projects"
        description="Sites and apps you collect events for. Numbers are for the last 30 days, bots excluded."
        actions={<Button onClick={() => setAdding(true)}>Add project</Button>}
        state={projects}
        dummy={<DummyRows count={3} />}
      >
        <div className="flex flex-col gap-3">
          {list.length ? (
            <ul
              aria-label="Projects"
              className="flex flex-col divide-y divide-line overflow-hidden rounded-lg border border-line bg-bg"
            >
              {list.map((p) => (
                <li key={p.id}>
                  {/* The whole row goes to the project: a row is one thing to press. */}
                  <Link
                    href={paths.dashboard(p.id)}
                    className="group flex items-center gap-4 px-(--h-padding) py-3 hover:bg-fill"
                  >
                    <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <span className="font-medium break-all underline-offset-2 group-hover:underline">
                        {p.name}
                      </span>
                      <span className="text-xs text-muted">
                        keeps {retentionLabel(p.retention).toLowerCase()} ·{" "}
                        <span className="font-mono">{p.id}</span>
                      </span>
                    </div>
                    {p.daily ? (
                      <Sparkline
                        values={p.daily}
                        label={`Visitors each day of the last 30 days: ${full(p.visitors)} in all`}
                        className="h-7 w-14 sm:w-28"
                      />
                    ) : null}
                    <div className="flex shrink-0 flex-col items-end text-sm tabular-nums">
                      <span>
                        {full(p.visitors)}{" "}
                        <span className="text-xs text-muted">visitors</span>
                      </span>
                      <span>
                        {full(p.events)}{" "}
                        <span className="text-xs text-muted">events</span>
                      </span>
                    </div>
                  </Link>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted">
              No projects yet. Add one, give it event types and a key, then send
              events from your site&apos;s server.
            </p>
          )}
        </div>
      </Panel>
      <AddProjectDialog open={adding} onClose={() => setAdding(false)} />
    </main>
  );
}

/**
 * A name and how long its events are kept. Saved, it opens the project's settings, where its
 * event types and keys are added: a project with neither counts nothing yet.
 */
export function AddProjectDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const [name, setName] = useState("");
  const [retention, setRetention] = useState<Retention>("forever");
  const [error, setError] = useState("");
  const shut = () => {
    setName("");
    setRetention("forever");
    setError("");
    onClose();
  };
  const close = useGuardedClose(
    name.trim() !== "" || retention !== "forever",
    shut,
  );
  const add = useMutation({
    mutationFn: () => postProjects({ name: name.trim(), retention }),
    onSuccess: ({ project }) => {
      void client.invalidateQueries({ queryKey: qk.projects });
      shut();
      go(paths.project(project.id));
    },
    onError: (err) => setError(messageOf(err)),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError("");
    add.mutate();
  };

  return (
    <Dialog
      open={open}
      onClose={close}
      title="Add project"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="add-project"
            disabled={add.isPending || !name.trim()}
          >
            Save
          </Button>
        </>
      }
    >
      <form id="add-project" onSubmit={submit}>
        <Fields>
          <Field
            label="Name"
            hint="Up to 100 characters. Must be unique among your projects."
          >
            <TextField
              data-autofocus
              className="w-full"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="example.com"
              autoComplete="off"
              maxLength={100}
            />
          </Field>
          <Field
            label="Retention"
            hint="How long events are kept. Older events are deleted hourly."
          >
            <Select
              className="w-full"
              value={retention}
              onChange={(e) => setRetention(e.target.value as Retention)}
            >
              {retentions.map((r) => (
                <option key={r.value} value={r.value}>
                  {r.label}
                </option>
              ))}
            </Select>
          </Field>
        </Fields>
      </form>
      {error ? <p className="text-sm text-accent">{error}</p> : null}
    </Dialog>
  );
}
