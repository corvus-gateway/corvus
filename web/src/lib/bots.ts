// Verified bots (ADR-011 M1): per-host settings and the log field helpers.
import type { BotsStatus, FakeBots, UnderAttackMode } from "../api";

export const FAKE_BOTS: readonly FakeBots[] = ["off", "log", "challenge", "block"];

/** Hosts stored before the setting existed handle no fake bots (the server default). */
export function fakeBotsOf(v: unknown): FakeBots {
  return (FAKE_BOTS as readonly unknown[]).includes(v) ? (v as FakeBots) : "off";
}

/** Verified bots pass the under-attack challenge unless turned off (unset = on). */
export function verifiedBotsOn(v: boolean | null | undefined): boolean {
  return v !== false;
}

/**
 * Whether the host form shows the challenge settings of under attack mode: they also
 * apply to the fake-bot challenge, with under attack mode off too.
 */
export function challengeSettingsShown(mode: UnderAttackMode, fake: FakeBots | undefined): boolean {
  return mode !== "off" || fake === "challenge";
}

/**
 * The hint under the fake-bot select: "block" without reverse DNS treats a bot from a
 * network newer than the snapshot as fake; a stale snapshot treats no claim as fake.
 */
export function fakeBotsHint(mode: FakeBots, st?: BotsStatus | null): "fbHintStale" | "fbHintBlockNoRdns" | null {
  if (mode === "off" || !st) return null;
  if (st.stale) return "fbHintStale";
  if (mode === "block" && !(st.settings.reverse_dns && st.resolver_usable)) return "fbHintBlockNoRdns";
  return null;
}

export type BotVerdict = "v" | "f" | "u" | "p";

/** Parses the log field "<v|f|u|p>:<id>" (anything after "|" is reserved). */
export function botVerdict(field?: string | null): { verdict: BotVerdict; id: string } | null {
  if (!field) return null;
  const m = /^([vfup]):([a-z0-9_-]{1,32})(?:\||$)/.exec(field);
  return m ? { verdict: m[1] as BotVerdict, id: m[2] } : null;
}

/** Whole days since the snapshot was generated (0 for an unknown date). */
export function snapshotAgeDays(generated: string | undefined, now: number = Date.now()): number {
  const t = generated ? Date.parse(generated) : NaN;
  return Number.isFinite(t) && t > 0 ? Math.max(0, Math.floor((now - t) / 86400000)) : 0;
}
