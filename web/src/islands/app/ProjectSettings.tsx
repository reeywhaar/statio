import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseQueryResult,
} from "@tanstack/react-query";

import {
  deleteProjectsById,
  deleteProjectsByIdKeysById,
  deleteProjectsByIdTypesById,
  getProjectsByIdKeys,
  getProjectsByIdOlder,
  patchProjectsById,
  patchProjectsByIdTypesById,
  postProjectsByIdKeys,
  postProjectsByIdTypes,
  putProjectsByIdTypesOrder,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type {
  EventType,
  Key,
  MadeKey,
  Project,
  ProjectPatch,
  Retention,
} from "@app/api/types";
import { colorOf, firstFree, paletteSize } from "@app/charts/series";
import { Key as Swatch } from "@app/charts/LineChart";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { CopyBox } from "@app/components/CopyButton";
import { Dialog } from "@app/components/Dialog";
import { DummyRows } from "@app/components/Dummy";
import { GripIcon } from "@app/components/icons/Icon";
import { Field, Fields, Group } from "@app/components/Field";
import { useGuardedClose } from "@app/components/guard";
import { Panel } from "@app/components/Panel";
import { Select } from "@app/components/Select";
import { TextField } from "@app/components/TextField";
import { ago, counted, dateTime, full } from "@app/format";
import { BadgesPanel } from "@app/islands/app/BadgesPanel";
import { useCarry } from "@app/islands/app/carry";
import { retentionLabel, retentions } from "@app/islands/app/Projects";
import { ProjectNav, useProject, useTypes } from "@app/islands/app/ProjectNav";
import { go, paths } from "@app/islands/app/route";

/**
 * A project's own: its name and retention, its event types, its keys, the badges its visitors
 * show, and deleting it.
 */
export function ProjectSettings({ project: id }: { project: string }) {
  const project = useProject(id);
  const types = useTypes(id);
  const keys = useQuery({
    queryKey: qk.keys(id),
    queryFn: () => getProjectsByIdKeys(id),
  });

  return (
    <main className="mx-auto flex w-full max-w-6xl flex-col gap-8 px-(--h-padding) py-6">
      <ProjectNav id={id} at="project" />
      <ProjectPanel state={project} />
      <TypesPanel id={id} state={types} />
      <KeysPanel id={id} state={keys} types={types.data?.types ?? []} />
      <BadgesPanel state={project} />
      <DeletePanel
        state={project}
        types={types.data?.types.length ?? 0}
        keys={keys.data?.keys.length ?? 0}
      />
    </main>
  );
}

/** The project's query, as each section of the page is given it. */
type ProjectQuery = UseQueryResult<{ project: Project }>;

function ProjectPanel({ state }: { state: ProjectQuery }) {
  const project = state.data?.project;
  const [editing, setEditing] = useState(false);
  return (
    <Panel
      title="Project"
      state={state}
      actions={
        project ? <Button onClick={() => setEditing(true)}>Edit</Button> : null
      }
    >
      {project ? (
        <>
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
            <dt className="text-muted">Name</dt>
            <dd className="break-all">{project.name}</dd>
            <dt className="text-muted">Retention</dt>
            <dd>{retentionLabel(project.retention)}</dd>
            <dt className="text-muted">Id</dt>
            <dd className="font-mono text-xs leading-5">{project.id}</dd>
          </dl>
          <EditProjectDialog
            project={project}
            open={editing}
            onClose={() => setEditing(false)}
          />
        </>
      ) : null}
    </Panel>
  );
}

/** Longer first: a retention later in this list keeps less. */
const keeps: Retention[] = ["forever", "1y", "3mo"];

const shorter = (from: Retention, to: Retention) =>
  keeps.indexOf(to) > keeps.indexOf(from);

/**
 * Its name and retention, saved together. A shorter retention deletes what is older within the
 * hour, so Save asks first, saying how many events that is.
 */
function EditProjectDialog({
  project,
  open,
  onClose,
}: {
  project: Project;
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [name, setName] = useState(project.name);
  const [retention, setRetention] = useState(project.retention);
  const [error, setError] = useState("");
  const [asking, setAsking] = useState(false);
  useEffect(() => {
    if (!open) return;
    setName(project.name);
    setRetention(project.retention);
    setError("");
    // The project as it is when the dialog opens, not as it changes under it.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  const shut = () => {
    setName(project.name);
    setRetention(project.retention);
    setError("");
    onClose();
  };
  const dirty = name !== project.name || retention !== project.retention;
  const close = useGuardedClose(dirty, shut);
  const save = useMutation({
    mutationFn: () => {
      const body: ProjectPatch = {};
      if (name.trim() !== project.name) body.name = name.trim();
      if (retention !== project.retention) body.retention = retention;
      return patchProjectsById(project.id, body);
    },
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: qk.projects });
      onClose();
    },
    onError: (err) => setError(messageOf(err)),
  });
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    if (shorter(project.retention, retention)) {
      setAsking(true);
      try {
        const { events } = await getProjectsByIdOlder(project.id, retention);
        const sure = await confirm({
          title: "Shorten retention?",
          message: events
            ? `${counted(events, "event", "events")} older than ${retentionLabel(retention).toLowerCase()} will be deleted. This can't be undone.`
            : `No events are older than ${retentionLabel(retention).toLowerCase()} yet. Events will be deleted as they age past it.`,
          confirm: events ? "Delete them" : "Save",
          danger: events > 0,
        });
        if (!sure) return;
      } catch (err) {
        setError(messageOf(err));
        return;
      } finally {
        setAsking(false);
      }
    }
    save.mutate();
  };

  return (
    <Dialog
      open={open}
      onClose={close}
      title="Edit project"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="edit-project"
            disabled={save.isPending || asking || !dirty || !name.trim()}
          >
            Save
          </Button>
        </>
      }
    >
      <form id="edit-project" onSubmit={submit}>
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
              autoComplete="off"
              maxLength={100}
            />
          </Field>
          <Field
            label="Retention"
            hint="How long events are kept. Shortening it deletes older events."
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

/**
 * The project's event types, in the dashboard's order, which each one's grip drags it through: a
 * line shows where it will land. The arrow keys move one on its grip too.
 */
function TypesPanel({
  id,
  state,
}: {
  id: string;
  state: UseQueryResult<{ types: EventType[] }>;
}) {
  const client = useQueryClient();
  const types = state.data?.types ?? [];
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");
  // Shown in the new order at once, and back as it was if the server refuses it. The dashboard's
  // tiles, chart and lists read the same query, so they follow with it.
  const arrange = useMutation({
    mutationFn: (ids: string[]) => putProjectsByIdTypesOrder(id, ids),
    onMutate: async (ids) => {
      setError("");
      await client.cancelQueries({ queryKey: qk.types(id) });
      const before = client.getQueryData<{ types: EventType[] }>(qk.types(id));
      if (before) {
        client.setQueryData(qk.types(id), {
          types: ids.flatMap((i) => before.types.filter((t) => t.id === i)),
        });
      }
      return before;
    },
    onError: (err, _ids, before) => {
      if (before) client.setQueryData(qk.types(id), before);
      setError(messageOf(err));
    },
    onSuccess: (now) => client.setQueryData(qk.types(id), now),
  });
  // The type being carried, and the one it would go before or after.
  const [carrying, setCarrying] = useState<string | null>(null);
  const [onto, setOnto] = useState<string | null>(null);
  const ids = types.map((t) => t.id);
  const down =
    carrying && onto ? ids.indexOf(carrying) < ids.indexOf(onto) : false;
  const drop = () => {
    setCarrying(null);
    setOnto(null);
    if (!carrying || !onto) return;
    const next = ids.filter((i) => i !== carrying);
    next.splice(ids.indexOf(onto), 0, carrying);
    arrange.mutate(next);
  };
  // A type moved one place by the arrow keys.
  const step = (typeId: string, by: number) => {
    const from = ids.indexOf(typeId);
    const to = from + by;
    if (from < 0 || to < 0 || to >= ids.length) return false;
    const next = [...ids];
    next.splice(from, 1);
    next.splice(to, 0, typeId);
    arrange.mutate(next);
    return true;
  };
  return (
    <Panel
      title="Event types"
      description={
        <>
          Kinds of events the project counts, such as{" "}
          <code className="font-mono text-xs">pageview</code> or{" "}
          <code className="font-mono text-xs">like</code>. Events with an
          unknown <code className="font-mono text-xs">type</code> are dropped.
        </>
      }
      actions={<Button onClick={() => setAdding(true)}>Add type</Button>}
      state={state}
      dummy={<DummyRows count={2} />}
    >
      <div className="flex flex-col gap-3">
        {types.length ? (
          <ul
            aria-label="Event types"
            className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg"
          >
            {types.map((t) => (
              <TypeItem
                key={t.id}
                id={id}
                type={t}
                types={types}
                carried={t.id === carrying}
                landing={onto === t.id ? (down ? "after" : "before") : null}
                onStart={() => setCarrying(t.id)}
                onOver={(over) => setOnto(over === t.id ? null : over)}
                onDrop={drop}
                onStep={(by) => step(t.id, by)}
              />
            ))}
          </ul>
        ) : null}
        {error ? <p className="text-sm text-accent">{error}</p> : null}
        {types.length ? null : (
          <p className="text-sm text-muted">
            No event types yet. Events are dropped until you add one.
          </p>
        )}
        <TypeDialog
          id={id}
          types={types}
          open={adding}
          onClose={() => setAdding(false)}
        />
      </div>
    </Panel>
  );
}

/** A type in the list: its grip carries it into its place, or moves it with the arrow keys. */
function TypeItem({
  id,
  type: t,
  types,
  carried,
  landing,
  onStart,
  onOver,
  onDrop,
  onStep,
}: {
  id: string;
  type: EventType;
  types: EventType[];
  /** Being carried: it stays where it is, faded, until it is let go. */
  carried: boolean;
  /** Where a type carried over this one would land, beside it. */
  landing: "before" | "after" | null;
  onStart: () => void;
  /** Carried over the type with this id, or over none. */
  onOver: (id: string | null) => void;
  onDrop: () => void;
  /** Moved one place up or down; false where it cannot go. */
  onStep: (by: number) => boolean;
}) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");
  const arrangeable = types.length > 1;
  const carry = useCarry({
    find: "[data-type]",
    grip: "[data-grip]",
    enabled: arrangeable,
    onStart,
    onOver: (el) => onOver(el?.dataset.type ?? null),
    onDrop,
  });
  const grip = useRef<HTMLButtonElement>(null);
  const remove = useMutation({
    mutationFn: () => deleteProjectsByIdTypesById(id, t.id),
    onSuccess: () => client.invalidateQueries({ queryKey: qk.project(id) }),
    onError: (err) => setError(messageOf(err)),
  });
  const ask = async () => {
    setError("");
    if (
      await confirm({
        title: `Delete ${t.label}`,
        message: t.events
          ? `Its ${counted(t.events, "event", "events")} will be deleted. Events of type ${t.slug} will be dropped from now on.`
          : `Events of type ${t.slug} will be dropped from now on.`,
        confirm: "Delete",
        danger: true,
      })
    ) {
      remove.mutate();
    }
  };

  return (
    <li
      data-type={t.id}
      className={`relative flex flex-wrap items-center gap-x-3 gap-y-1 py-2.5 pr-(--h-padding) ${arrangeable ? "pl-2" : "pl-(--h-padding)"} ${carried ? "opacity-40" : ""}`}
    >
      {arrangeable ? (
        <button
          type="button"
          data-grip
          ref={(el) => {
            grip.current = el;
            return carry.hold(el);
          }}
          aria-label={`Move ${t.label}`}
          title="Drag to move, or use the arrow keys"
          draggable={false}
          onPointerDown={carry.press}
          onPointerMove={carry.move}
          onPointerUp={carry.release}
          onPointerCancel={carry.cancel}
          onContextMenu={carry.menu}
          onKeyDown={(e) => {
            const by = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
            if (!by || !onStep(by)) return;
            e.preventDefault();
            // Moved in the page, the grip loses focus; it is given back.
            requestAnimationFrame(() => grip.current?.focus());
          }}
          className="shrink-0 cursor-grab touch-none self-stretch rounded px-0.5 text-faint select-none hover:bg-fill hover:text-fg active:cursor-grabbing"
        >
          <GripIcon />
        </button>
      ) : null}
      {/* Absolute, so it takes no room and the rows do not shift under the pointer. */}
      {landing ? (
        <span
          aria-hidden="true"
          className={`pointer-events-none absolute inset-x-0 h-0.5 bg-fg ${landing === "after" ? "-bottom-px" : "-top-px"}`}
        />
      ) : null}
      <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <Swatch color={colorOf(t.color)} />
          <span className="text-sm font-medium break-all">{t.label}</span>
          <code className="font-mono text-xs text-muted">{t.slug}</code>
        </div>
        <p className="text-xs text-muted tabular-nums">
          {counted(t.events, "event", "events")}
          {" · "}
          {t.lastEvent ? (
            <span title={dateTime(t.lastEvent)}>last {ago(t.lastEvent)}</span>
          ) : (
            "none yet"
          )}
        </p>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
      <div className="ml-auto flex gap-2">
        <Button onClick={() => setEditing(true)}>Edit</Button>
        <Button variant="danger" onClick={ask} disabled={remove.isPending}>
          Delete…
        </Button>
      </div>
      <TypeDialog
        id={id}
        types={types}
        type={t}
        open={editing}
        onClose={() => setEditing(false)}
      />
    </li>
  );
}

/**
 * The slug a label makes, for a slug left empty: lowercase, accents dropped, and every run of
 * anything else a dash, within what a slug may be.
 */
export function slugOf(label: string): string {
  return label
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9_.]+/g, "-")
    .replace(/^[^a-z0-9]+/, "")
    .slice(0, 64)
    .replace(/-+$/, "");
}

/** A type's slug, label and color: a new one, or one to change. */
export function TypeDialog({
  id,
  types,
  type,
  open,
  onClose,
}: {
  id: string;
  types: EventType[];
  /** The type changed; none for a new one. */
  type?: EventType;
  open: boolean;
  onClose: () => void;
}) {
  const client = useQueryClient();
  const start = () => ({
    slug: type?.slug ?? "",
    label: type?.label ?? "",
    color: type?.color ?? firstFree(types),
  });
  const [form, setForm] = useState(start);
  const [error, setError] = useState("");
  // Each opening starts from the type as it is now, and a new one from the first free color.
  useEffect(() => {
    if (!open) return;
    setForm(start());
    setError("");
    // start reads the props this opening is of.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  const initial = start();
  const dirty =
    form.slug !== initial.slug ||
    form.label !== initial.label ||
    (type !== undefined && form.color !== initial.color);
  const shut = () => {
    setForm(start());
    setError("");
    onClose();
  };
  const close = useGuardedClose(dirty, shut);
  const slug = form.slug.trim() || slugOf(form.label);
  const save = useMutation({
    mutationFn: () => {
      const body = {
        slug,
        label: form.label.trim(),
        color: form.color,
      };
      return type
        ? patchProjectsByIdTypesById(id, type.id, body)
        : postProjectsByIdTypes(id, body);
    },
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: qk.project(id) });
      onClose();
    },
    onError: (err) => setError(messageOf(err)),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError("");
    save.mutate();
  };
  const renamed = type !== undefined && slug !== type.slug;

  return (
    <Dialog
      open={open}
      onClose={close}
      title={type ? `Edit ${type.label}` : "Add event type"}
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="event-type"
            disabled={save.isPending || !slug || !form.label.trim()}
          >
            Save
          </Button>
        </>
      }
    >
      <form id="event-type" onSubmit={submit} className="flex flex-col gap-3">
        <Fields>
          <Field
            label="Label"
            hint="Shown on the dashboard. Up to 50 characters."
          >
            <TextField
              data-autofocus
              className="w-full"
              value={form.label}
              onChange={(e) => setForm({ ...form, label: e.target.value })}
              placeholder="Page views"
              autoComplete="off"
              maxLength={50}
            />
          </Field>
          <Field
            label="Slug"
            hint="Sent as type. Made from the label if empty."
          >
            <TextField
              className="w-full font-mono"
              value={form.slug}
              onChange={(e) => setForm({ ...form, slug: e.target.value })}
              placeholder={slugOf(form.label) || "page-views"}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              maxLength={64}
            />
          </Field>
          <Group label="Color" wide hint="Used for its tile and chart line.">
            <Palette
              value={form.color}
              onChange={(color) => setForm({ ...form, color })}
              taken={types.filter((t) => t.id !== type?.id).map((t) => t.color)}
            />
          </Group>
        </Fields>
      </form>
      {renamed ? (
        <p className="text-sm text-warn">
          Existing events keep this type. Events still sent as{" "}
          <code className="font-mono text-xs">{type.slug}</code> will be
          dropped.
        </p>
      ) : null}
      {error ? <p className="text-sm text-accent">{error}</p> : null}
    </Dialog>
  );
}

/** The palette's colors to choose from, those another type has marked as taken. */
function Palette({
  value,
  onChange,
  taken,
}: {
  value: number;
  onChange: (n: number) => void;
  taken: number[];
}) {
  return (
    <div
      className="flex flex-wrap gap-1.5"
      role="radiogroup"
      aria-label="Color"
    >
      {Array.from({ length: paletteSize }, (_, i) => i + 1).map((n) => (
        <button
          key={n}
          type="button"
          role="radio"
          aria-checked={value === n}
          aria-label={`Color ${n}${taken.includes(n) ? ", another type's" : ""}`}
          title={taken.includes(n) ? "Another type has it" : `Color ${n}`}
          onClick={() => onChange(n)}
          className="relative size-7 rounded-md border-2 border-transparent aria-checked:border-fg"
        >
          <span
            className="absolute inset-0.5 rounded"
            style={{ backgroundColor: colorOf(n) }}
          />
          {taken.includes(n) ? (
            <span className="absolute inset-x-1 top-1/2 h-0.5 -translate-y-1/2 rotate-45 rounded bg-bg" />
          ) : null}
        </button>
      ))}
    </div>
  );
}

function KeysPanel({
  id,
  state,
  types,
}: {
  id: string;
  state: UseQueryResult<{ keys: Key[] }>;
  types: EventType[];
}) {
  const keys = state.data?.keys ?? [];
  const [adding, setAdding] = useState(false);
  const [made, setMade] = useState<MadeKey | null>(null);
  return (
    <Panel
      title="Keys"
      description="Keys for sending events."
      actions={<Button onClick={() => setAdding(true)}>Add key</Button>}
      state={state}
      dummy={<DummyRows count={1} />}
    >
      <div className="flex flex-col gap-3">
        {keys.length ? (
          <ul
            aria-label="Keys"
            className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg"
          >
            {keys.map((k) => (
              <KeyItem key={k.id} id={id} k={k} />
            ))}
          </ul>
        ) : (
          <p className="text-sm text-muted">No keys yet.</p>
        )}
        <AddKeyDialog
          id={id}
          open={adding}
          onClose={() => setAdding(false)}
          onMade={(m) => {
            setAdding(false);
            setMade(m);
          }}
        />
        <KeyDialog
          made={made}
          type={types[0]?.slug ?? "pageview"}
          onClose={() => setMade(null)}
        />
      </div>
    </Panel>
  );
}

function KeyItem({ id, k }: { id: string; k: Key }) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const remove = useMutation({
    mutationFn: () => deleteProjectsByIdKeysById(id, k.id),
    onSuccess: () => client.invalidateQueries({ queryKey: qk.keys(id) }),
    onError: (err) => setError(messageOf(err)),
  });
  const ask = async () => {
    setError("");
    if (
      await confirm({
        title: `Delete ${k.name}`,
        message:
          "It stops working immediately. Events sent with it are refused and logged, and fail2ban may ban the sending server. Remove it from your site first.",
        confirm: "Delete",
        danger: true,
      })
    ) {
      remove.mutate();
    }
  };
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-(--h-padding) py-2.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium break-all">{k.name}</span>
        <p className="text-xs text-muted tabular-nums">
          <span title={dateTime(k.created)}>made {ago(k.created)}</span>
          {" · "}
          {k.lastUsed ? (
            <span title={dateTime(k.lastUsed)}>used {ago(k.lastUsed)}</span>
          ) : (
            "never used"
          )}
        </p>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
      <Button variant="danger" onClick={ask} disabled={remove.isPending}>
        Delete…
      </Button>
    </li>
  );
}

function AddKeyDialog({
  id,
  open,
  onClose,
  onMade,
}: {
  id: string;
  open: boolean;
  onClose: () => void;
  onMade: (m: MadeKey) => void;
}) {
  const client = useQueryClient();
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const shut = () => {
    setName("");
    setError("");
    onClose();
  };
  const close = useGuardedClose(name.trim() !== "", shut);
  const make = useMutation({
    mutationFn: () => postProjectsByIdKeys(id, { name: name.trim() }),
    onSuccess: (m) => {
      void client.invalidateQueries({ queryKey: qk.keys(id) });
      setName("");
      onMade(m);
    },
    onError: (err) => setError(messageOf(err)),
  });
  return (
    <Dialog
      open={open}
      onClose={close}
      title="Add key"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="add-key"
            disabled={make.isPending || !name.trim()}
          >
            Save
          </Button>
        </>
      }
    >
      <form
        id="add-key"
        onSubmit={(e) => {
          e.preventDefault();
          setError("");
          make.mutate();
        }}
      >
        <Field label="Name" hint="Where it's used. Up to 100 characters.">
          <TextField
            data-autofocus
            className="w-full"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="example.com, production"
            autoComplete="off"
            maxLength={100}
          />
        </Field>
      </form>
      <p className="text-sm text-muted">
        The key is shown once, after you create it.
      </p>
      {error ? <p className="text-sm text-accent">{error}</p> : null}
    </Dialog>
  );
}

/** A pageview, as docs/events.md sends one, with the key just made and this instance's address. */
export function curlExample(origin: string, secret: string, type: string) {
  return `curl ${origin}/api/v1/events \\
  -H 'Authorization: Bearer ${secret}' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "type": "${type}",
    "name": "/posts/hello",
    "link": "/posts/hello",
    "tag": "post",
    "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70",
    "request": {
      "ip": "203.0.113.9",
      "url": "https://example.com/posts/hello?utm_source=mastodon",
      "headers": {"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15", "Accept-Language": "en-US,en;q=0.9", "Referer": "https://mastodon.social/"}
    }
  }'`;
}

/** The key, this once, with an event to send with it. */
function KeyDialog({
  made,
  type,
  onClose,
}: {
  made: MadeKey | null;
  type: string;
  onClose: () => void;
}) {
  return (
    <Dialog
      open={made !== null}
      onClose={onClose}
      title={made ? `Key for ${made.key.name}` : ""}
      wide
      footer={
        <Button variant="solid" onClick={onClose}>
          Done
        </Button>
      }
    >
      {made ? (
        <div className="flex flex-col gap-3 text-sm">
          <p>Copy it now. It won&apos;t be shown again.</p>
          <CopyBox text={made.secret} label="the key" />
          <p className="text-muted">Send a test event from your server:</p>
          <CopyBox
            text={curlExample(window.location.origin, made.secret, type)}
            label="the example"
            small
          />
          <p className="text-xs text-muted">
            Expect <code className="font-mono">{`{"accepted": true}`}</code>, or
            the reason it was dropped.
          </p>
        </div>
      ) : null}
    </Dialog>
  );
}

function DeletePanel({
  state,
  types,
  keys,
}: {
  state: ProjectQuery;
  types: number;
  keys: number;
}) {
  const project = state.data?.project;
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const remove = useMutation({
    mutationFn: () => deleteProjectsById(project!.id),
    onSuccess: () => {
      client.removeQueries({ queryKey: qk.project(project!.id) });
      void client.invalidateQueries({ queryKey: qk.projects });
      go(paths.projects);
    },
    onError: (err) => setError(messageOf(err)),
  });
  const ask = async () => {
    setError("");
    if (!project) return;
    if (
      await confirm({
        title: `Delete ${project.name}`,
        message: `This deletes its ${counted(types, "event type", "event types")}, ${counted(keys, "key", "keys")} and all events (${full(project.events)} in the last 30 days). Its keys stop working. This can't be undone.`,
        confirm: "Delete project",
        danger: true,
      })
    ) {
      remove.mutate();
    }
  };
  return (
    <Panel
      title="Delete project"
      description="Delete the project. This can't be undone."
      actions={
        project ? (
          <Button variant="danger" onClick={ask} disabled={remove.isPending}>
            Delete project…
          </Button>
        ) : null
      }
    >
      {error ? <p className="text-sm text-accent">{error}</p> : undefined}
    </Panel>
  );
}
