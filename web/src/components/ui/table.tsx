import { useEffect, useRef, useState, type HTMLAttributes, type ReactNode, type TdHTMLAttributes, type ThHTMLAttributes } from "react";
import { cn } from "../../lib/utils";

/** A wide table scrolls sideways inside its wrapper. While it does, the wrapper can be
 *  focused so that the arrow keys scroll it (WCAG 2.1.1); otherwise it is not a tab stop. */
export function Table({ children, className }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [scrolls, setScrolls] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const check = () => setScrolls(el.scrollWidth > el.clientWidth + 1);
    check();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(check);
    ro.observe(el);
    if (el.firstElementChild) ro.observe(el.firstElementChild);
    return () => ro.disconnect();
  }, []);
  return <div ref={ref} tabIndex={scrolls ? 0 : undefined} className={cn("overflow-x-auto focus-visible:ring-inset", className)}><table className="w-full border-collapse text-sm">{children}</table></div>;
}
export const THead = ({ children }: { children: ReactNode }) => <thead className="border-b-2 border-line bg-surface">{children}</thead>;
export const Th = ({ className, ...p }: ThHTMLAttributes<HTMLTableCellElement>) =>
  <th scope="col" className={cn("whitespace-nowrap px-4 py-2.5 text-left text-sm font-semibold text-fg", className)} {...p} />;
export const Tr = ({ className, ...p }: HTMLAttributes<HTMLTableRowElement>) =>
  <tr className={cn("border-b border-line last:border-b-0 hover:bg-surface-2", className)} {...p} />;
/** Props for a table row that opens or selects something when clicked anywhere. This is a
 *  convenience for the pointer only: a table row cannot be a control for assistive technology
 *  (no role, `aria-expanded` is not allowed on it), so the same action is offered by a
 *  `RowButton` in one of the row's cells, which is what the keyboard reaches. */
export const clickableRow = (fn: () => void) => ({ onClick: fn, className: "cursor-pointer" });

/** The control of a clickable row. `expanded`: the row shows / hides a details row below it. */
export function RowButton({ onClick, expanded, className, children }: { onClick: () => void; expanded?: boolean; className?: string; children: ReactNode }) {
  return (
    <button type="button" aria-expanded={expanded} onClick={(e) => { e.stopPropagation(); onClick(); }}
      className={cn("rounded-[2px] text-left", className)}>{children}</button>
  );
}
export const Td = ({ className, ...p }: TdHTMLAttributes<HTMLTableCellElement>) =>
  <td className={cn("px-4 py-2.5 align-middle", className)} {...p} />;
