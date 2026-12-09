/** Minimal event shapes used by Radix Dialog and React keyboard handlers. */
interface Preventable {
  preventDefault(): void;
}

/** The fields a keyboard event needs to say whether an input method is composing.
 *  React keeps `isComposing` on `nativeEvent`, while Radix passes the native `KeyboardEvent`,
 *  which carries it itself; Safari also reports a composition as `keyCode` 229. */
interface Compositing {
  isComposing?: boolean;
  keyCode?: number;
  nativeEvent?: { isComposing?: boolean };
}

interface EscapeKeyEvent extends Preventable, Compositing {
  key: string;
  defaultPrevented: boolean;
}

interface TargetEvent extends Preventable, Compositing {
  target: EventTarget | null;
}

/** True while a keyboard event belongs to an IME composition (Korean, Japanese, Chinese, …).
 *  Escape then finishes or cancels the character being composed instead of closing a dialog. */
function isComposing(e: Compositing) {
  return e.isComposing === true || e.nativeEvent?.isComposing === true || e.keyCode === 229;
}

/** Escape pressed in an open combobox closes its list, not the dialog around it. */
export function keepOpenForPopup(e: TargetEvent) {
  if (isComposing(e)) {
    // Radix does not check composition itself: the event must be prevented or the dialog closes.
    e.preventDefault();
    return;
  }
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
    // A composing Escape belongs to the input method; leave it alone and keep the dialog open.
    if (isComposing(e)) return;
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
