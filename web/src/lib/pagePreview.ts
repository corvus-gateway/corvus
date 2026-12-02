export type PageName = "block" | "error";

export function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
}

/** Substitutes sample values the way the gateway does (HTML-escaped; unknown placeholders render empty). */
export function previewPage(html: string, page: PageName, now = new Date()): string {
  const v: Record<string, string> = {
    STATUS: page === "block" ? "403" : "502",
    RID: "4f6c1e0b9a2d4c7e8b3a5f1d2c6e9a0b",
    HOST: "www.example.com",
    IP: "203.0.113.7",
    TIME: now.toUTCString(),
  };
  return html.replace(/\{\{([A-Z]+)\}\}/g, (_, k: string) => escapeHtml(v[k] ?? ""));
}
