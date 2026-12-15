import { Button } from "@app/components/Button";
import { RefreshIcon } from "@app/components/icons/Icon";

/**
 * Reads the page again, beside the filter field: the field says what is shown, this when it
 * was read.
 */
export function RefreshButton({
  onRefresh,
  refreshing,
}: {
  onRefresh: () => void;
  /** Whether it is being read, which turns the icon. */
  refreshing: boolean;
}) {
  return (
    <Button
      aria-label="Refresh"
      title="Read the counts and the newest events again"
      onClick={onRefresh}
      disabled={refreshing}
      className="size-8 shrink-0 px-0!"
    >
      <RefreshIcon className={`size-4 ${refreshing ? "animate-spin" : ""}`} />
    </Button>
  );
}
