import { useEffect, useState } from "react";

import { copy } from "@app/clipboard";
import { CheckIcon, CopyIcon } from "@app/components/icons/Icon";

/** Copies text, and says so for a moment. */
export function CopyButton({
  text,
  label,
  className = "",
}: {
  text: string;
  /** What is copied, as a screen reader says it: "Copy {label}". */
  label: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), 1500);
    return () => clearTimeout(t);
  }, [copied]);

  return (
    <button
      type="button"
      aria-label={copied ? `Copied ${label}` : `Copy ${label}`}
      title={copied ? "Copied" : "Copy"}
      onClick={async () => setCopied(await copy(text))}
      className={`flex shrink-0 rounded p-1 text-faint hover:bg-control-hover hover:text-fg ${className}`}
    >
      {copied ? <CheckIcon className="text-brand" /> : <CopyIcon />}
    </button>
  );
}

/**
 * Something to copy somewhere else, whole, in a box with its button: a secret shown this once,
 * a link, an example to run.
 */
export function CopyBox({
  text,
  label,
  small = false,
}: {
  text: string;
  label: string;
  /** An example rather than the thing itself, in smaller type. */
  small?: boolean;
}) {
  return (
    <div className="flex items-start gap-2 rounded-md bg-code-bg p-2">
      <code
        className={`min-w-0 flex-1 font-mono break-all whitespace-pre-wrap select-all ${small ? "text-[11px] text-muted" : "text-xs"}`}
      >
        {text}
      </code>
      <CopyButton text={text} label={label} />
    </div>
  );
}
