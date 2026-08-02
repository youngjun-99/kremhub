// Typed client for the dotgan console REST API.

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    credentials: "same-origin",
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? res.statusText);
  }
  return data as T;
}

export interface User {
  id: string;
  username: string;
  displayName: string;
  mustChangePassword: boolean;
  createdAt: string;
  passwordChangedAt: string;
}

export interface Secret {
  id: string;
  username: string;
  description: string;
  canPush: boolean;
  disabled: boolean;
  lastUsedAt: string | null;
  createdAt: string;
}

export interface Session {
  id: string;
  current: boolean;
  createdAt: string;
  lastSeenAt: string;
  expiresAt: string;
  userAgent: string;
  ip: string;
}

export interface ManifestInfo {
  digest: string;
  mediaType: string;
  totalSize: number;
  layerCount: number;
  platforms?: string[];
  architecture?: string;
  created?: string;
}

export const api = {
  login: (username: string, password: string) =>
    req<{ user: User }>("POST", "/api/auth/login", { username, password }),
  logout: () => req<{ ok: boolean }>("POST", "/api/auth/logout"),
  me: () => req<{ user: User }>("GET", "/api/auth/me"),
  config: () => req<{ registryHost: string; registryPort: string }>("GET", "/api/config"),

  listSecrets: () => req<{ secrets: Secret[] }>("GET", "/api/secrets"),
  createSecret: (input: { username: string; description: string; canPush: boolean }) =>
    req<{ secret: Secret; plaintext: string }>("POST", "/api/secrets", input),
  rotateSecret: (id: string) =>
    req<{ secret: Secret; plaintext: string }>("POST", `/api/secrets/${id}/rotate`),
  deleteSecret: (id: string) => req<{ ok: boolean }>("DELETE", `/api/secrets/${id}`),

  listUsers: () => req<{ users: User[] }>("GET", "/api/users"),
  createUser: (input: { username: string; displayName: string; password: string }) =>
    req<{ user: User }>("POST", "/api/users", input),
  deleteUser: (id: string) => req<{ ok: boolean }>("DELETE", `/api/users/${id}`),
  updateMe: (input: { username?: string; displayName?: string }) =>
    req<{ user: User }>("PATCH", "/api/users/me", input),
  changeMyPassword: (current: string, next: string) =>
    req<{ ok: boolean }>("POST", "/api/users/me/password", { current, new: next }),

  listSessions: () => req<{ sessions: Session[] }>("GET", "/api/sessions"),
  revokeSession: (id: string) => req<{ ok: boolean }>("DELETE", `/api/sessions/${id}`),

  listRepositories: () => req<{ repositories: string[] }>("GET", "/api/repositories"),
  listTags: (repository: string) =>
    req<{ repository: string; tags: string[] }>(
      "GET",
      `/api/tags?repository=${encodeURIComponent(repository)}`,
    ),
  getManifest: (repository: string, tag: string) =>
    req<ManifestInfo>(
      "GET",
      `/api/manifest?repository=${encodeURIComponent(repository)}&tag=${encodeURIComponent(tag)}`,
    ),
  deleteManifest: (repository: string, tag: string) =>
    req<{ ok: boolean }>(
      "DELETE",
      `/api/manifest?repository=${encodeURIComponent(repository)}&tag=${encodeURIComponent(tag)}`,
    ),
};

// registryHost is the externally reachable registry address used in docker
// login snippets and pull refs. DOTGAN_REGISTRY_HOST wins when set; otherwise
// "<console hostname>:<registry listen port>" — automatically correct when
// the registry's container port is published unchanged.
let registryHostValue = window.location.hostname;

export function setRegistryHost(host: string, port: string) {
  if (host) registryHostValue = host;
  else if (port) registryHostValue = `${window.location.hostname}:${port}`;
}

export function registryHost(): string {
  return registryHostValue;
}

export function formatBytes(n: number): string {
  if (!n) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "—";
  const ko = localStorage.getItem("dotgan_lang") === "ko";
  const t = new Date(iso).getTime();
  const diff = Date.now() - t;
  const abs = Math.abs(diff);
  const min = 60_000;
  const hour = 60 * min;
  const day = 24 * hour;
  if (abs < min) return ko ? "방금" : "just now";
  let rel: string;
  if (abs < hour) rel = `${Math.floor(abs / min)}m`;
  else if (abs < day) rel = `${Math.floor(abs / hour)}h`;
  else rel = `${Math.floor(abs / day)}d`;
  if (ko) return diff > 0 ? `${rel} 전` : `${rel} 후`;
  return diff > 0 ? `${rel} ago` : `in ${rel}`;
}

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  return new Date(iso).toISOString().slice(0, 16).replace("T", " ");
}
