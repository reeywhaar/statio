import type { ReactNode } from "react";

import { Boundary } from "@app/components/Boundary";
import { Button } from "@app/components/Button";
import { DummyLines } from "@app/components/Dummy";
import { Heading } from "@app/components/Heading";

/**
 * A section of a settings page: its name with its buttons at the right, what it is under them
 * the whole width, then what is set, or a shape where it will be while it is read, or a sentence
 * and a retry when it could not be. One layout for every section, on a phone as on a desk: the
 * buttons stay beside the name rather than squeezing what is said into a column beside them.
 *
 * ```
 * [title] [spacer] [buttons]
 * [      description       ]
 * ```
 *
 * Changing what is set is never done in place: a section offers a button that opens a dialog,
 * and nothing applies until that dialog's Save.
 */
export function Panel({
  title,
  description,
  actions,
  state,
  dummy,
  children,
}: {
  title: string;
  /** What the section is, under its name. */
  description?: ReactNode;
  /** Its buttons, at the right of its name. */
  actions?: ReactNode;
  /** The query this section is waiting on, if it waits on one. */
  state?: { isPending: boolean; isError: boolean; refetch: () => void };
  dummy?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <section aria-label={title} className="flex flex-col gap-3">
      <div className="flex flex-col gap-1">
        <div className="flex min-h-8 items-center gap-3">
          <Heading className="">{title}</Heading>
          {actions ? (
            <div className="ml-auto flex flex-wrap justify-end gap-2">
              {actions}
            </div>
          ) : null}
        </div>
        {description ? (
          <div className="max-w-3xl text-sm text-muted">{description}</div>
        ) : null}
      </div>
      {children !== undefined ? (
        <Boundary what={title} onReset={() => state?.refetch()}>
          {state?.isError ? (
            <div className="flex flex-wrap items-center gap-3">
              <p className="text-sm text-accent">{title} could not be read.</p>
              <Button onClick={() => state.refetch()}>Try again</Button>
            </div>
          ) : state?.isPending ? (
            (dummy ?? <DummyLines />)
          ) : (
            children
          )}
        </Boundary>
      ) : null}
    </section>
  );
}
