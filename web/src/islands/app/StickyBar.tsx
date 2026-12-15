import { useEffect, useRef, useState, type ReactNode } from "react";

/**
 * A page's controls, the period and the filters, kept at the top of the window as the page
 * scrolls under them, with a line beneath once they are stuck there. Given a function, it is
 * told whether they are: a page shows its name in the bar then, the heading having scrolled away.
 */
export function StickyBar({
  children,
}: {
  children: ReactNode | ((stuck: boolean) => ReactNode);
}) {
  const mark = useRef<HTMLDivElement>(null);
  const [stuck, setStuck] = useState(false);
  useEffect(() => {
    const el = mark.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    // A mark just above the bar: out of sight, the bar is stuck.
    const watch = new IntersectionObserver(([entry]) =>
      setStuck(entry ? !entry.isIntersecting : false),
    );
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  return (
    <>
      {/* No room of its own: the margin takes back the gap the page puts after it. */}
      <div ref={mark} aria-hidden className="-mb-5 h-0" />
      <div className="sticky top-0 z-30 -mx-(--h-padding) -my-2 flex flex-col gap-3 bg-page px-(--h-padding) py-2">
        {/* The page's color out to the window's edges either side, and once stuck a line under it
            as wide: shadows, which take no room and scroll nothing, cut to the bar's height. A
            layer behind the controls, so the cut leaves alone what opens below them. */}
        <div
          aria-hidden
          className="pointer-events-none absolute inset-0 -z-10"
          style={{
            boxShadow: stuck
              ? "0 0 0 100vmax var(--color-page), 0 1px 0 100vmax var(--color-line)"
              : "0 0 0 100vmax var(--color-page)",
            clipPath: stuck ? "inset(0 -100vmax -1px)" : "inset(0 -100vmax)",
          }}
        />
        {typeof children === "function" ? children(stuck) : children}
      </div>
    </>
  );
}

/**
 * The page's name in the bar once it is stuck: beside the first row of the controls, which wrap
 * in a group of their own, so that it stays on the bar's top row on a phone too. Its room is kept
 * before then, so the bar does not change as it sticks; a long name is cut short.
 */
export function StuckTitle({
  stuck,
  title,
}: {
  stuck: boolean;
  title: string;
}) {
  return (
    <span
      aria-hidden={!stuck}
      className={`min-w-0 truncate text-right text-sm font-semibold ${stuck ? "" : "invisible"}`}
    >
      {title}
    </span>
  );
}
