// The result of a single sign-on round trip, passed back as ?sso=<code>.
import type { MsgKey } from "./i18n";

const MESSAGES: Record<string, MsgKey> = {
  unavailable: "ssoUnavailable",
  expired: "ssoExpired",
  failed: "ssoFailed",
  denied: "ssoDenied",
  "username-taken": "ssoUsernameTaken",
  "identity-taken": "ssoIdentityTaken",
  linked: "ssoLinked",
};

export interface SsoResult {
  ok: boolean;
  message: MsgKey;
}

/** Reads the result from a URL query, or null when there is none. */
export function ssoResult(search: string): SsoResult | null {
  const code = new URLSearchParams(search).get("sso");
  if (!code) return null;
  return { ok: code === "linked", message: MESSAGES[code] ?? "ssoFailed" };
}
