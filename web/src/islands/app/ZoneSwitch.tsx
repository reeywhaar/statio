import { useMutation, useQueryClient } from "@tanstack/react-query";

import { putAuthZone } from "@app/api/actions";
import { qk } from "@app/api/keys";
import type { Me } from "@app/api/types";
import { browserZone, readZone, setZone, useZone, type Zone } from "@app/zone";

const options: { value: Zone; label: string; title: () => string }[] = [
  {
    value: "utc",
    label: "UTC",
    title: () => "Times in UTC",
  },
  {
    value: "local",
    label: "Local",
    title: () =>
      `Times in this browser's zone, ${browserZone()}. Days stay UTC's`,
  },
];

/**
 * The zone the dashboard's times are shown in, UTC or this browser's own, beside the color scheme:
 * two words side by side, or on a phone the one now, which moves to the other when pressed. It
 * changes at once and is kept with the user, so that it follows them to another browser; one the
 * server refuses is taken back. The charts' days and months stay UTC's either way.
 */
export function ZoneSwitch() {
  const zone = useZone();
  const client = useQueryClient();
  const save = useMutation({
    mutationFn: (z: Zone) => putAuthZone({ zone: z }),
    onMutate: (z) => {
      const was = readZone();
      setZone(z);
      return { was };
    },
    onSuccess: ({ user }) =>
      client.setQueryData<Me>(qk.me, (me) => (me ? { ...me, user } : me)),
    onError: (_error, _z, context) => {
      if (context) setZone(context.was);
    },
  });
  const choose = (z: Zone) => {
    if (z !== zone) save.mutate(z);
  };
  const now = options.find((o) => o.value === zone)!;
  const next = options.find((o) => o.value !== zone)!;
  return (
    <>
      <div
        role="group"
        aria-label="Time zone"
        className="hidden items-center rounded-md bg-fill p-0.5 sm:flex"
      >
        {options.map(({ value, label, title }) => (
          <button
            key={value}
            type="button"
            aria-pressed={zone === value}
            title={title()}
            onClick={() => choose(value)}
            className="rounded px-2 py-[3px] text-sm text-muted hover:text-fg aria-pressed:bg-bg aria-pressed:text-fg aria-pressed:shadow-sm"
          >
            {label}
          </button>
        ))}
      </div>
      <button
        type="button"
        aria-label={`Time zone: ${now.label}. Switch to ${next.label}`}
        title={`${now.title()}. Switch to ${next.label}`}
        onClick={() => choose(next.value)}
        className="inline-flex min-h-8 items-center rounded-md px-2 text-sm text-muted hover:bg-fill hover:text-fg sm:hidden"
      >
        {now.label}
      </button>
    </>
  );
}
