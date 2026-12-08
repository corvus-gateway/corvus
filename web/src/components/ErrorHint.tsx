import { useCallback } from "react";
import { Lightbulb } from "lucide-react";
import { toast } from "sonner";
import { ApiError, NetworkError } from "../api";
import { useI18n, type Key, type TFn } from "../i18n";
import { HINTS, hintLink } from "../lib/hints";
import { cn } from "../lib/utils";

export { hintLink } from "../lib/hints";

/** The hint code of an API failure, if any. */
export const hintOf = (e: unknown) => (e instanceof ApiError ? e.hint : undefined);

/** The hint sentence, duration and "How to fix" action for a toast of a hint code; empty when the code is unknown. */
export function useHintToast() {
  const { t, lang } = useI18n();
  return useCallback((code?: string) => {
    const hint = code && HINTS[code] ? t(HINTS[code].key) : "";
    const link = hintLink(code, lang);
    return {
      hint,
      duration: hint ? 10_000 : undefined,
      action: link ? { label: t("hintHowToFix"), onClick: () => window.open(link, "_blank", "noopener,noreferrer") } : undefined,
    };
  }, [t, lang]);
}

// Server messages the console knows (conflicts that refuse a change): shown translated.
const IN_USE = /^(?:certificate|access queue|rate limit policy|access list|list|DNS credential) is used by (\d+) (proxy host|redirection host|stream|security rule|certificate)\(s\)$/;
const IN_USE_BY: Record<string, Key> = {
  "proxy host": "navHosts", "redirection host": "navRedirects", stream: "navStreams", "security rule": "navSecurityRules", certificate: "navCerts",
};
const FIXED: Record<string, Key> = {
  "at least one active administrator is required": "errLastAdmin",
  "you cannot delete your own account": "errDeleteSelf",
  "you cannot change your own role or disable your own account": "errSelfRole",
  "change your own password on the account page": "errOwnPassword",
  "invalid email or password": "errBadCredentials",
  "too many failed logins, try again later": "errRateLimited",
  "this account is temporarily locked after repeated failures": "errAccountLocked",
  "current password is incorrect": "errCurrentPassword",
  "too many failed attempts, try again later": "errTooManyAttempts",
  "invalid verification code": "errBadCode",
  "the sign-in attempt expired, sign in again": "errSignInExpired",
  "the code does not match; check the device time and try again": "errCodeMismatch",
  "password or verification code is incorrect": "errBadPasswordOrCode",
  "too many attempts, try again later": "errTooManyAttempts",
  "invalid setup token (see the corvus container logs)": "errInvalidSetupToken",
  "an administrator already exists": "errAdminExists",
};

/** The message of a failure in the console language when the server's text is a known one. */
export function errorText(t: TFn, e: unknown): string {
  if (e instanceof NetworkError) return t("serverUnreachableDesc");
  if (!(e instanceof ApiError)) return e instanceof Error ? e.message : t("requestFailed");
  const m = e.message;
  const u = IN_USE.exec(m);
  if (u) return t("errInUse", { n: u[1], what: t(IN_USE_BY[u[2]]) });
  const max = /^at most (\d+) security rules$/.exec(m);
  if (max) return t("errMaxRules", { n: max[1] });
  return FIXED[m] ? t(FIXED[m]) : m;
}

/** A trusted PROXY protocol sources error (network settings, or a stream that accepts the
 *  PROXY protocol) in the console language when it is a known one. */
export function ppTrustedError(t: TFn, error: unknown, field = "proxy_protocol.trusted"): string | undefined {
  if (!(error instanceof ApiError)) return undefined;
  const f = error.fields.find((x) => x.field === field);
  if (!f) return undefined;
  if (f.code === "trusted_required") return t("streamPPNoTrusted");
  if (f.code === "required") return f.message.startsWith("stream #") ? t("ppTrustedUsedByStream") : t("ppTrustedRequired");
  return f.message;
}

/** Shows a failure as a toast: translated message, the hint sentence and a "How to fix" link. */
export function useErrorToast() {
  const { t } = useI18n();
  const hintToast = useHintToast();
  return useCallback((e: unknown, o: { title?: string; description?: string } = {}) => {
    const { hint, action } = hintToast(hintOf(e));
    const detail = o.description ?? (o.title ? errorText(t, e) : "");
    toast.error(o.title ?? errorText(t, e), {
      description: [detail, hint].filter(Boolean).join("\n") || undefined,
      duration: hint || detail ? 10_000 : undefined,
      action,
    });
  }, [t, hintToast]);
}

/** One actionable line for an error hint code plus a "How to fix" link; nothing for unknown codes. */
export function ErrorHint({ code, className }: { code?: string; className?: string }) {
  const { t, lang } = useI18n();
  const h = code ? HINTS[code] : undefined;
  if (!h) return null;
  return (
    <div className={cn("flex items-start gap-1.5 text-xs text-fg-muted", className)}>
      <Lightbulb className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warn" aria-hidden />
      <span>
        {t(h.key)}{" "}
        <a href={hintLink(code, lang)!} target="_blank" rel="noopener noreferrer" className="whitespace-nowrap text-brand underline underline-offset-2">{t("hintHowToFix")} →</a>
      </span>
    </div>
  );
}
