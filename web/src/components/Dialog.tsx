import {
  createContext,
  useContext,
  useEffect,
  useId,
  useRef,
  type ReactNode,
  type RefObject,
} from "react";

import { Boundary } from "@app/components/Boundary";
import { CrossIcon } from "@app/components/icons/Icon";
import { lockScroll } from "@app/components/scrollLock";

/**
 * The dialog a piece of the tree is inside, if it is inside one.
 *
 * A ref rather than the element, because the provider is the dialog itself and its element does
 * not exist until after the first render; by the time a child's effect reads .current, it does.
 */
const DialogContext = createContext<RefObject<HTMLDialogElement | null> | null>(
  null,
);

/**
 * A modal, on the native dialog element, at every size.
 *
 * Native rather than a div with role="dialog": showModal() brings focus trapping, Escape,
 * inertness of the rest of the page, and top-layer stacking that no z-index can lose an
 * argument with. Every one of those is tedious to reimplement and easy to reimplement slightly
 * wrong.
 *
 * Controlled, because the element's own open state is DOM state and two sources of truth for
 * one boolean is how a dialog ends up shut in React and open on screen.
 */
export function Dialog({
  open,
  onClose,
  title,
  aside,
  actions,
  children,
  footer,
  wide = false,
  hideTitle = false,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  /** What the title is about, on the title's own line rather than on a row of its own under it:
   *  an id, the project it lives in, a state. After the title rather than before: "Main ⌄ New
   *  task" read as the project's name with the title for a label. */
  aside?: ReactNode;
  /** Buttons at the right of the title bar, beside the close: a switch between two faces of
   *  the same dialog, rather than one more thing to do to what is in it. */
  actions?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  /** A description is markdown with images in it, and needs room to be worth writing in. */
  wide?: boolean;
  /** For a screen reader only, where the bar around it already says what this is: "Task" beside
   *  a task's project, id and age told somebody looking nothing. */
  hideTitle?: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  // Whether the parent still holds this open, read by the close event: the browser fires one for
  // the dialog.close() that follows open turning false too, and that close is the parent's own.
  const openRef = useRef(open);
  openRef.current = open;
  const parent = useContext(DialogContext);
  const titleId = useId();

  // Where the press started. A click on the backdrop targets the dialog itself — but so does one
  // that began on text inside and finished outside, which is what selecting a description and
  // dragging past the edge looks like.
  const startedOnBackdrop = useRef(false);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    // Guarded both ways: showModal on an open dialog throws, and close on a shut one fires a
    // second close event that would call onClose again.
    if (open && !dialog.open) {
      dialog.showModal();

      // showModal focuses the first control it finds whether or not that control wanted it,
      // and a ring on Delete reads as armed. A field says so with data-autofocus; where none
      // does, the dialog holds focus, and escape and the tab order still work from there with
      // nothing lit.
      //
      // data-autofocus rather than React's autoFocus, which is a call and not an attribute:
      // it runs while this is still display:none, where focusing anything is a no-op.
      const wants = dialog.querySelector("[data-autofocus]");
      if (wants instanceof HTMLElement) wants.focus();
      else dialog.focus();
    } else if (!open && dialog.open) dialog.close();
  }, [open]);

  // A field asking for focus that comes after the opening still gets it: a body swapped as the
  // dialog opens — a form back in place of what it showed when last closed — or a form shown
  // once what it edits has loaded. Only while nothing else has been focused, the dialog holding
  // focus or nobody: a field somebody has gone to keeps it, and so does a dialog opened over this
  // one.
  useEffect(() => {
    const dialog = ref.current;
    if (!open || !dialog) return;
    const watch = new MutationObserver(() => {
      const active = document.activeElement;
      if (active && active !== dialog && active !== document.body) return;
      const wants = dialog.querySelector("[data-autofocus]");
      if (wants instanceof HTMLElement) wants.focus();
    });
    watch.observe(dialog, { childList: true, subtree: true });
    return () => watch.disconnect();
  }, [open]);

  useEffect(() => {
    if (!open) return;
    // Both are needed and neither covers the other: holding the page still leaves a parent
    // dialog free to scroll away underneath, and the reverse.
    const releasePage = lockScroll(document.body);
    const above = parent?.current;
    const releaseParent = above ? lockScroll(above) : undefined;
    return () => {
      releaseParent?.();
      releasePage();
    };
  }, [open, parent]);

  return (
    <dialog
      ref={ref}
      tabIndex={-1}
      aria-labelledby={titleId}
      // Mine, not one of my children's: React delivers close and cancel as though they bubbled,
      // so a dialog closing inside this one would close it too.
      onClose={(e) => e.target === ref.current && openRef.current && onClose()}
      // Escape fires cancel before close. Routing through one path means there is one way out.
      onCancel={(e) => {
        if (e.target !== ref.current) return;
        e.preventDefault();
        onClose();
      }}
      onPointerDown={(e) => {
        startedOnBackdrop.current = e.target === e.currentTarget;
      }}
      onClick={(e) => {
        if (startedOnBackdrop.current && e.target === e.currentTarget) {
          onClose();
        }
        startedOnBackdrop.current = false;
      }}
      // hidden until open: flex would beat the browser's dialog:not([open]) and draw a shut one
      // as a sliver. The whole screen on a phone; above it, m-auto and h-fit center a card its
      // contents' height, which preflight's margin reset and the modal's insets otherwise undo.
      className={`hidden h-dvh max-h-dvh w-dvw max-w-none flex-col overflow-hidden border-0 bg-bg p-0 text-fg backdrop:bg-black/50 focus:outline-none open:flex sm:raised sm:m-auto sm:h-fit sm:max-h-[85dvh] sm:rounded-xl ${
        wide
          ? "sm:w-[min(42rem,calc(100vw-2rem))]"
          : "sm:w-[min(28rem,calc(100vw-2rem))]"
      }`}
    >
      {/* Unmounted while closed, so a form inside starts empty rather than holding whatever was
          typed and abandoned last time. */}
      {open ? (
        <DialogContext.Provider value={ref}>
          {/* The title bar stays out of the part that scrolls, so a long body keeps its name, and
              its close is always drawn: a phone has no backdrop to press and no Escape. */}
          <div className="flex shrink-0 items-center justify-between gap-3 border-b border-line px-4 py-2.5 sm:px-5">
            {/* On the baseline: a title and a mono aside are two sizes, which centering sets at two
                heights. */}
            <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-1">
              <h2
                id={titleId}
                className={
                  hideTitle
                    ? "sr-only"
                    : "min-w-0 truncate text-base font-semibold"
                }
              >
                {title}
              </h2>
              {aside}
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              {actions}
              <button
                type="button"
                aria-label="Close"
                title="Close"
                onClick={onClose}
                className="-mr-1 shrink-0 rounded-md p-1 text-faint hover:bg-fill hover:text-fg"
              >
                <CrossIcon className="text-xl" />
              </button>
            </div>
          </div>

          {/* flex-auto, not flex-1: Safari fits a flex-1 child of a fitted card at its basis of 0.
              overscroll-contain keeps a touch scroll at the end from scrolling the page behind. */}
          <div className="flex min-h-0 flex-auto flex-col gap-4 overflow-y-auto overscroll-contain px-4 pt-4 sm:px-5">
            {/* Inside the title bar, so a body that throws still leaves its close. */}
            <Boundary what="This">{children}</Boundary>
            {/* A box rather than padding: a flex scroll container drops its padding-bottom at the
                end of a scroll. */}
            <div aria-hidden="true" className="h-2 shrink-0" />
          </div>
          {footer ? (
            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-line px-4 pt-4 pb-5 sm:px-5">
              {footer}
            </div>
          ) : null}
        </DialogContext.Provider>
      ) : null}
    </dialog>
  );
}
