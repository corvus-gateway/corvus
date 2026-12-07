import { Activity, ArrowLeftRight, Cable, Signpost, FileInput, Gauge, Globe, KeyRound, ListChecks, LogIn, Network, ShieldBan, ShieldCheck, UserCog, Users, type LucideIcon } from "lucide-react";
import { localeOf, type Lang } from "../i18n";
import type { Tone } from "../components/ui/display";
import { areaLabels, verbLabels } from "./auditLabels";

/** Audit labels for languages other than ko/en come from the locale files. */
export interface AuditLabels { area: Record<string, string>; verb: Record<string, string> }

/** Splits "area.verb" at the first dot; an action without a dot is all area. */
function splitAction(action: string): [area: string, verb: string] {
  const i = action.indexOf(".");
  return i < 0 ? [action, ""] : [action.slice(0, i), action.slice(i + 1)];
}

export function actionLabel(action: string, lang: Lang): string {
  if (!action.includes(".")) return action;
  const [area, verb] = splitAction(action);
  const localeLabels = localeOf(lang)?.audit;
  const areas = localeLabels?.area ?? areaLabels[lang] ?? areaLabels.en!;
  const verbs = localeLabels?.verb ?? verbLabels[lang] ?? verbLabels.en!;
  return `${areas[area] ?? areaLabels.en![area] ?? area} ${verbs[verb] ?? verbLabels.en![verb] ?? verb.replace(/_/g, " ")}`;
}

/** The readable name of an audit area (the part before the dot), in the console language. */
export function areaLabel(area: string, lang: Lang): string {
  const localeLabels = localeOf(lang)?.audit;
  const areas = localeLabels?.area ?? areaLabels[lang] ?? areaLabels.en!;
  return areas[area] ?? areaLabels.en![area] ?? area;
}

export function actionMeta(action: string): { icon: LucideIcon; tone: Tone } {
  const [area, verb] = splitAction(action);
  const tone: Tone = /delete|failed|disable/.test(verb) ? "danger" : /rollback/.test(verb) ? "warn" : /create|upload|issue|acme/.test(verb) ? "ok" : /apply/.test(verb) ? "brand" : "neutral";
  const icon: Record<string, LucideIcon> = {
    proxy_host: Globe, redirection_host: Signpost, stream: Cable, waitroom: Users, certificate: ShieldCheck, dns_credential: KeyRound, deploy: ArrowLeftRight, auth: LogIn, setup: UserCog,
    rate_limit: Gauge, access_list: KeyRound, security_rule: ShieldBan, ip_list: ListChecks, geoip: Globe, network: Network, settings: Network, import: FileInput, mfa: KeyRound, token: KeyRound,
    signin_user: LogIn, signin_group: Users,
  };
  return { icon: icon[area] ?? Activity, tone };
}
