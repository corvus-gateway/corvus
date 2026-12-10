/** Return `"auto"` when the browser asks for reduced motion, `"smooth"` otherwise. */
export function scrollBehavior(): ScrollBehavior {
  if (typeof window !== "undefined" && typeof window.matchMedia === "function") {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return "auto";
  }
  return "smooth";
}
