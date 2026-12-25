// The registry address operators log in, pull and push against
// (GET /api/registry: KREMISTRY_REGISTRY_HOST, or this host plus the registry port).
import { useEffect, useState } from "react";
import { api } from "./api";

let cached: string | null = null;
let pending: Promise<string> | null = null;

/** host[:port] of the registry, or null while unknown (callers show a placeholder). */
export function useRegistryHost(): string | null {
  const [host, setHost] = useState(cached);
  useEffect(() => {
    if (cached !== null) return;
    pending ??= api
      .getRegistry()
      .then((r) => r.host)
      .catch(() => "");
    let alive = true;
    void pending.then((h) => {
      cached = h;
      if (alive) setHost(h);
    });
    return () => {
      alive = false;
    };
  }, []);
  return host || null;
}

/** Full image reference: registry.lan:5000/alpha/api:v1, or alpha/api:v1 without a host. */
export function imageRef(host: string | null, repository: string, tag?: string): string {
  const name = host ? `${host}/${repository}` : repository;
  return tag ? `${name}:${tag}` : name;
}
