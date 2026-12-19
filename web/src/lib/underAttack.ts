// "Under attack" mode of a proxy host: the default challenge settings.
import type { UnderAttackConfig } from "../api";

export const UA_DEFAULTS: UnderAttackConfig = {
  mode: "js", difficulty: 16, ttl_s: 3600, bind: "ip", rps: 200, blocked_pct: 50, window_s: 30, duration_s: 900,
  verified_bots: true,
};

/** Fills unset values (hosts stored before the mode existed) with the defaults. */
export function uaConfig(c?: Partial<UnderAttackConfig> | null): UnderAttackConfig {
  const x = c ?? {};
  return {
    mode: x.mode === "cookie" ? "cookie" : "js",
    difficulty: x.difficulty || UA_DEFAULTS.difficulty,
    ttl_s: x.ttl_s || UA_DEFAULTS.ttl_s,
    bind: x.bind === "ip_ua" ? "ip_ua" : "ip",
    rps: x.rps || UA_DEFAULTS.rps,
    blocked_pct: x.blocked_pct ?? UA_DEFAULTS.blocked_pct,
    window_s: x.window_s || UA_DEFAULTS.window_s,
    duration_s: x.duration_s || UA_DEFAULTS.duration_s,
    verified_bots: x.verified_bots !== false,
    ...(x.cookie_domain ? { cookie_domain: x.cookie_domain } : {}),
  };
}
