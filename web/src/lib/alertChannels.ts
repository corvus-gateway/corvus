// The alert channel form and its request body, kept out of the component so it can be unit tested.
import type { AlertChannel, AlertKind, AlertSeverity } from "../api";

export interface ChForm {
  name: string; kind: AlertKind; enabled: boolean; min_severity: AlertSeverity; events: string[];
  url: string; username: string; channel: string; bot_token: string; chat_id: string; secret: string; has_secret: boolean; clear_secret: boolean;
}

export const chBlank: ChForm = { name: "", kind: "slack", enabled: true, min_severity: "warning", events: [], url: "", username: "", channel: "", bot_token: "", chat_id: "", secret: "", has_secret: false, clear_secret: false };

/** The form for a new or saved channel. Secret values never come back from the API, so only `has_secret` is copied. */
export function channelForm(c?: AlertChannel): ChForm {
  if (!c) return { ...chBlank };
  return {
    ...chBlank,
    name: c.name,
    kind: c.kind,
    enabled: c.enabled,
    min_severity: c.min_severity,
    events: c.events ?? [],
    username: c.username ?? "",
    channel: c.channel ?? "",
    has_secret: !!c.has_secret,
  };
}

/** The request body for POST /api/alerts/channels or PUT /api/alerts/channels/{id}. On an edit, an
 *  empty url, bot_token, chat_id or secret field is left out, so the stored value is kept. On a new
 *  channel, empty values are sent. */
export function channelBody(f: ChForm, editingId: number | null) {
  const b: Pick<ChForm, "name" | "kind" | "enabled" | "min_severity" | "events"> & Partial<Pick<ChForm, "bot_token" | "chat_id" | "url" | "secret" | "username" | "channel" | "clear_secret">> =
    { name: f.name, kind: f.kind, enabled: f.enabled, min_severity: f.min_severity, events: f.events };
  const put = (k: "bot_token" | "chat_id" | "url" | "secret", v: string) => { if (v !== "" || !editingId) b[k] = v; };
  if (f.kind === "telegram") { put("bot_token", f.bot_token); put("chat_id", f.chat_id); }
  else { put("url", f.url); if (f.kind === "mattermost") { b.username = f.username; b.channel = f.channel; } if (f.kind === "webhook") { if (f.clear_secret) b.clear_secret = true; else put("secret", f.secret); } }
  return b;
}
