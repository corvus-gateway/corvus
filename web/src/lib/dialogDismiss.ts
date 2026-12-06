/** Minimal event shapes used by Radix Dialog and React keyboard handlers. */
interface Preventable {
  preventDefault(): void;
}

interface EscapeKeyEvent extends Preventable {
  key: string;
  defaultPrevented: boolean;
}

interface TargetEvent extends Preventable {
  target: EventTarget | null;
}

/** Escape pressed in an open combobox closes its list, not the dialog around it. */
export function keepOpenForPopup(e: TargetEvent) {
  if (typeof Element !== "undefined" && e.target instanceof Element && e.target.closest('[role="combobox"][aria-expanded="true"]')) {
    e.preventDefault();
  }
}

/** Escape that no layer took. Radix listens for Escape on the top layer only, and a sheet under
 *  a confirmation that has just closed becomes the top layer one render later: Escape pressed in
 *  that moment would do nothing. Here it closes the dialog that has focus, as it would a moment later. */
export function escapeNotTaken(close: () => void) {
  return (e: EscapeKeyEvent) => {
    if (e.key !== "Escape" || e.defaultPrevented) return;
    e.preventDefault();
    close();
  };
}

/** Event handlers for Radix `Dialog.Content` controlling whether Escape or an outside
 *  click/interaction may dismiss the dialog. */
export function dialogDismissProps(dismissible: boolean, onEscapeFallback: () => void) {
  if (!dismissible) {
    const prevent = (e: Preventable) => { e.preventDefault(); };
    return {
      onEscapeKeyDown: prevent,
      onPointerDownOutside: prevent,
      onInteractOutside: prevent,
      onKeyDown: undefined,
    };
  }
  return {
    onEscapeKeyDown: keepOpenForPopup,
    onPointerDownOutside: undefined,
    onInteractOutside: undefined,
    onKeyDown: escapeNotTaken(onEscapeFallback),
  };
}
