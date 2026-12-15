import { useConfirm } from "@app/components/Confirm";

/**
 * A dialog's way out that asks first when something was typed into it and not saved: closing
 * it would throw that away without a word, and Escape or a press on the backdrop is easily made
 * by mistake.
 */
export function useGuardedClose(dirty: boolean, close: () => void) {
  const confirm = useConfirm();
  return async () => {
    if (
      !dirty ||
      (await confirm({
        title: "Discard changes?",
        message: "What you typed here hasn't been saved.",
        confirm: "Discard",
        danger: true,
      }))
    ) {
      close();
    }
  };
}
