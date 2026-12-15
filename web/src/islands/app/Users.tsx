import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  deleteAuthInvitationsById,
  deleteAuthUsersById,
  getAuthUsers,
  patchAuthUsersById,
  postAuthInvitations,
  postAuthUsersByIdReset,
} from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { Invitation, MadeLink, UserRow } from "@app/api/types";
import { Button } from "@app/components/Button";
import { useConfirm } from "@app/components/Confirm";
import { CopyBox } from "@app/components/CopyButton";
import { Dialog } from "@app/components/Dialog";
import { DummyRows } from "@app/components/Dummy";
import { Field, Fields } from "@app/components/Field";
import { useGuardedClose } from "@app/components/guard";
import { Panel } from "@app/components/Panel";
import { TextField } from "@app/components/TextField";
import { ago, counted, dateTime, until } from "@app/format";
import { leaveFor } from "@app/leave";
import { useMe } from "@app/islands/app/me";

/**
 * Who may sign in, an admin's page: each user with a name and a password of their own, and
 * projects nobody else sees. Somebody is let in with an invitation, a link good for a day that
 * they choose their password from, and their name too unless it was chosen for them. Another
 * user's password is reset the same way; one's own is changed under Settings, with the current
 * one.
 */
export function Users() {
  const me = useMe();
  const admin = me.data?.user.admin ?? false;
  const users = useQuery({
    queryKey: qk.users,
    queryFn: getAuthUsers,
    enabled: admin,
  });
  const [inviting, setInviting] = useState(false);
  const [made, setMade] = useState<MadeLink | null>(null);

  if (me.data && !admin) {
    return (
      <main className="mx-auto w-full max-w-6xl px-(--h-padding) py-6">
        <p className="text-sm text-muted">Only an admin sees the users.</p>
      </main>
    );
  }

  const list = users.data?.users ?? [];
  const invitations = users.data?.invitations ?? [];
  const self = me.data?.user.id ?? "";

  return (
    <main className="mx-auto flex w-full max-w-6xl flex-col gap-8 px-(--h-padding) py-6">
      <Panel
        title="Users"
        description="People who can sign in. Each has their own projects. An invitation is a link, valid for a day."
        actions={<Button onClick={() => setInviting(true)}>Invite</Button>}
        state={users}
        dummy={<DummyRows count={3} />}
      >
        <div className="flex flex-col gap-3">
          <ul
            aria-label="Users"
            className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg"
          >
            {list.map((u) => (
              <UserItem
                key={u.id}
                user={u}
                you={u.id === self}
                reset={invitations.find(
                  (i) => i.kind === "reset" && i.name === u.name,
                )}
                onMade={setMade}
              />
            ))}
          </ul>
          {invitations.length ? (
            <ul
              aria-label="Invitations"
              className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg"
            >
              {invitations.map((i) => (
                <InvitationItem key={i.id} invitation={i} />
              ))}
            </ul>
          ) : null}
        </div>
      </Panel>
      <InviteDialog
        open={inviting}
        onClose={() => setInviting(false)}
        onMade={(m) => {
          setInviting(false);
          setMade(m);
        }}
      />
      <LinkDialog made={made} onClose={() => setMade(null)} />
    </main>
  );
}

function UserItem({
  user: u,
  you,
  reset,
  onMade,
}: {
  user: UserRow;
  you: boolean;
  /** Their reset's link, while it works. */
  reset?: Invitation;
  onMade: (m: MadeLink) => void;
}) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const done = () => client.invalidateQueries({ queryKey: qk.users });
  const resetting = useMutation({
    mutationFn: () => postAuthUsersByIdReset(u.id),
    onSuccess: (m) => {
      void done();
      onMade(m);
    },
    onError: (err) => setError(messageOf(err)),
  });
  const promoting = useMutation({
    mutationFn: () => patchAuthUsersById(u.id, { admin: !u.admin }),
    onSuccess: () => {
      void done();
      // One's own admin taken away takes Users away with it.
      if (you) void client.invalidateQueries({ queryKey: qk.me });
    },
    onError: (err) => setError(messageOf(err)),
  });
  const deleting = useMutation({
    mutationFn: () => deleteAuthUsersById(u.id),
    onSuccess: () => (you ? leaveFor("/login") : done()),
    onError: (err) => setError(messageOf(err)),
  });

  const askReset = async () => {
    setError("");
    if (
      await confirm({
        title: u.hasPassword
          ? `Reset ${u.name}'s password`
          : `A new link for ${u.name}`,
        message: u.hasPassword
          ? `${u.name} is signed out everywhere and gets a link to set a new password, valid for a day.`
          : `A link for ${u.name} to set a password, valid for a day.`,
        confirm: u.hasPassword ? "Reset" : "Make link",
        danger: u.hasPassword,
      })
    ) {
      resetting.mutate();
    }
  };
  const askAdmin = async () => {
    setError("");
    if (
      await confirm({
        title: u.admin
          ? `Remove ${u.name} as admin`
          : `Make ${u.name} an admin`,
        message: u.admin
          ? `${you ? "You" : u.name} will no longer be able to manage users.`
          : `${u.name} will be able to invite, reset and remove users. Admins don't see other users' projects.`,
        confirm: u.admin ? "Remove admin" : "Make admin",
        danger: u.admin,
      })
    ) {
      promoting.mutate();
    }
  };
  const askDelete = async () => {
    setError("");
    const projects = u.projects
      ? `Their ${counted(u.projects, "project", "projects")} and all their data will be deleted.`
      : "They have no projects.";
    if (
      await confirm({
        title: `Delete ${u.name}`,
        message: you
          ? `This is you. You'll be signed out and can't sign in again. ${u.projects ? `Your ${counted(u.projects, "project", "projects")} and all their data will be deleted.` : ""}`
          : `${u.name} will be signed out and can't sign in again. ${projects} Their tokens and invitations stop working.`,
        confirm: "Delete",
        danger: true,
      })
    ) {
      deleting.mutate();
    }
  };

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-(--h-padding) py-2.5">
      <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="text-sm font-medium break-all">{u.name}</span>
          {u.admin ? (
            <span className="rounded bg-fill px-1.5 py-0.5 text-xs">admin</span>
          ) : null}
          {you ? (
            <span className="rounded bg-fill px-1.5 py-0.5 text-xs">you</span>
          ) : null}
          {u.hasPassword ? null : reset ? (
            <span className="text-xs text-warn">
              reset, until {dateTime(reset.expires)}
            </span>
          ) : (
            <span className="text-xs text-warn">locked out</span>
          )}
        </div>
        <p className="text-xs text-muted tabular-nums">
          {counted(u.projects, "project", "projects")}
          {" · "}
          <span title={dateTime(u.created)}>added {ago(u.created)}</span>
          {" · "}
          {u.lastSeen ? (
            <span title={dateTime(u.lastSeen)}>seen {ago(u.lastSeen)}</span>
          ) : (
            "not signed in"
          )}
        </p>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
      <div className="ml-auto flex flex-wrap gap-2">
        {you ? null : (
          <Button onClick={askReset} disabled={resetting.isPending}>
            {u.hasPassword ? "Reset password…" : "New link…"}
          </Button>
        )}
        <Button onClick={askAdmin} disabled={promoting.isPending}>
          {u.admin ? "Remove admin…" : "Make admin…"}
        </Button>
        <Button
          variant="danger"
          onClick={askDelete}
          disabled={deleting.isPending}
        >
          Delete…
        </Button>
      </div>
    </li>
  );
}

/** What a link lets in, in a few words. */
function about(i: Invitation): string {
  if (i.kind === "reset") return `New password for ${i.name}`;
  const who = i.admin ? "an admin" : "a user";
  return i.name
    ? `Invitation for ${i.name}, ${who}`
    : `Invitation, any name, ${who}`;
}

function InvitationItem({ invitation: i }: { invitation: Invitation }) {
  const client = useQueryClient();
  const confirm = useConfirm();
  const [error, setError] = useState("");
  const revoke = useMutation({
    mutationFn: () => deleteAuthInvitationsById(i.id),
    onSuccess: () => client.invalidateQueries({ queryKey: qk.users }),
    onError: (err) => setError(messageOf(err)),
  });
  const ask = async () => {
    setError("");
    if (
      await confirm({
        title: "Revoke the link",
        message:
          i.kind === "reset"
            ? `${i.name} can't sign in until you make a new link.`
            : "The link stops working.",
        confirm: "Revoke",
        danger: true,
      })
    ) {
      revoke.mutate();
    }
  };

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-(--h-padding) py-2.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium break-all">{about(i)}</span>
        <p className="text-xs text-muted tabular-nums">
          <span title={dateTime(i.created)}>
            made {ago(i.created)}
            {i.by ? ` by ${i.by}` : " from the command line"}
          </span>
          {" · "}
          <span title={dateTime(i.expires)}>ends {until(i.expires)}</span>
        </p>
        {error ? <p className="text-sm text-accent">{error}</p> : null}
      </div>
      <Button variant="danger" onClick={ask} disabled={revoke.isPending}>
        Revoke…
      </Button>
    </li>
  );
}

/** A name, or none for one they choose, and whether they are an admin; then the link. */
function InviteDialog({
  open,
  onClose,
  onMade,
}: {
  open: boolean;
  onClose: () => void;
  onMade: (m: MadeLink) => void;
}) {
  const client = useQueryClient();
  const [name, setName] = useState("");
  const [admin, setAdmin] = useState(false);
  const [error, setError] = useState("");
  const shut = () => {
    setName("");
    setAdmin(false);
    setError("");
    onClose();
  };
  const close = useGuardedClose(name.trim() !== "" || admin, shut);
  const make = useMutation({
    mutationFn: () => postAuthInvitations({ name: name.trim(), admin }),
    onSuccess: (m) => {
      void client.invalidateQueries({ queryKey: qk.users });
      setName("");
      setAdmin(false);
      onMade(m);
    },
    onError: (err) => setError(messageOf(err)),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError("");
    make.mutate();
  };

  return (
    <Dialog
      open={open}
      onClose={close}
      title="Invite user"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button
            variant="solid"
            type="submit"
            form="invite"
            disabled={make.isPending}
          >
            Make link
          </Button>
        </>
      }
    >
      <form id="invite" onSubmit={submit} className="flex flex-col gap-3">
        <Fields>
          <Field label="Name" wide hint="Leave empty to let them choose.">
            <TextField
              data-autofocus
              className="w-full"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Their choice"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              maxLength={64}
            />
          </Field>
        </Fields>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={admin}
            onChange={(e) => setAdmin(e.target.checked)}
          />
          Admin (can manage users)
        </label>
      </form>
      <p className="text-sm text-muted">
        You'll get a link to send them, valid for a day.
      </p>
      {error ? <p className="text-sm text-accent">{error}</p> : null}
    </Dialog>
  );
}

/** A link just made, this once: statio keeps a digest of its token and cannot show it again. */
function LinkDialog({
  made,
  onClose,
}: {
  made: MadeLink | null;
  onClose: () => void;
}) {
  const i = made?.invitation;
  return (
    <Dialog
      open={made !== null}
      onClose={onClose}
      title={i ? about(i) : ""}
      footer={
        <Button variant="solid" onClick={onClose}>
          Done
        </Button>
      }
    >
      {made && i ? (
        <div className="flex flex-col gap-3 text-sm">
          <p>
            Hand it to {i.name || "whoever you are letting in"}. Whoever opens
            it{" "}
            {i.kind === "reset"
              ? `sets ${i.name}'s password`
              : i.name
                ? `signs in as ${i.name}, with a password they choose`
                : `chooses a name and a password, and signs in as ${i.admin ? "an admin" : "a user"}`}
            .
          </p>
          <CopyBox text={made.link} label="the link" />
          <p className="text-xs text-muted">
            It works once, until {dateTime(i.expires)}. This is the only time it
            is shown; it can be revoked under Users until it is used.
          </p>
        </div>
      ) : null}
    </Dialog>
  );
}
