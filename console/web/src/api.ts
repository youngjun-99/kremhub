// Typed client for the dotgan console REST API.

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

async function req<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const res = await fetch(path, {
    method,
    headers:
      body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    credentials: "same-origin",
  });
  const text = await res.text();
  let data: Record<string, unknown> = {};
  if (text) {
    try {
      data = JSON.parse(text) as Record<string, unknown>;
    } catch {
      if (!res.ok) throw new ApiError(res.status, text || res.statusText);
      throw new ApiError(
        res.status,
        "server returned an invalid JSON response",
      );
    }
  }
  if (!res.ok) {
    throw new ApiError(
      res.status,
      typeof data.error === "string" ? data.error : res.statusText,
    );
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
  canPull: boolean;
  canPush: boolean;
  pushScope: PushScope;
  pushRepositories: string[];
  disabled: boolean;
  expiresAt: string | null;
  lastUsedAt: string | null;
  createdAt: string;
}

export type PushScope = "none" | "all" | "selected";

export interface SecretPushAccessInput {
  pushScope: PushScope;
  pushRepositories: string[];
}

export interface TagImmutabilityRule {
  id: string;
  repositoryGlob: string;
  tagGlob: string;
  createdAt: string;
  updatedAt: string;
}

export interface StorageUsage {
  physicalStoredBytes: number;
  logicalReferencedBytes: number;
  repositoryLogicalBytes: Record<string, number>;
  note: string;
}

export interface GCRun {
  id: string;
  status: "queued" | "running" | "succeeded" | "failed" | "rejected";
  dryRun: boolean;
  details: string;
  startedAt: string | null;
  finishedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface GCSettings {
  enabled: boolean;
  dryRun: boolean;
  intervalMinutes: number;
  uploadSafetyWindowMinutes: number;
}

export type WebhookEvent = "push" | "delete" | "retention" | "gc" | "scan";
export interface WebhookEndpoint {
  id: string;
  name: string;
  url: string;
  events: WebhookEvent[];
  enabled: boolean;
  allowPrivate: boolean;
  timeoutSeconds: number;
  createdAt: string;
  updatedAt: string;
}

export interface WebhookInput {
  name: string;
  url: string;
  events: WebhookEvent[];
  enabled: boolean;
  allowPrivate: boolean;
  timeoutSeconds: number;
}

export interface WebhookDelivery {
  id: string;
  endpointId: string;
  eventType: WebhookEvent;
  payload: string;
  status: string;
  attempts: number;
  responseCode: number | null;
  error: string;
  nextAttemptAt: string | null;
  deliveredAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface ArtifactScan {
  id: string;
  repository: string;
  reference: string;
  digest: string;
  status: string;
  criticalCount: number;
  highCount: number;
  mediumCount: number;
  lowCount: number;
  unknownCount: number;
  report?: string;
  sbom?: string;
  error: string;
  startedAt: string | null;
  finishedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface ScanSettings {
  scanOnPush: boolean;
  timeoutSeconds: number;
  maxConcurrency: number;
  trivyConfigured: boolean;
  trivyInsecure: boolean;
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

export interface Settings {
  version: string;
  sessionIdleMinutes: number;
  minIdleMinutes: number;
  maxIdleMinutes: number;
  logRetentionDays: number;
  minRetentionDays: number;
  maxRetentionDays: number;
  repoMaxImages: number;
  maxRepoImages: number;
}

export interface RepoPolicy {
  repository: string;
  maxImages: number | null; // null = follows the global default
  defaultMax: number;
  effective: number;
}

export interface LogEntry {
  id: string;
  source: "console" | "registry";
  actor: string;
  action: string;
  detail: string;
  ip: string;
  createdAt: string;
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

  listSecrets: () => req<{ secrets: Secret[] }>("GET", "/api/secrets"),
  createSecret: (
    input: {
      username: string;
      description: string;
      expiresAt?: string | null;
    } & SecretPushAccessInput,
  ) =>
    req<{ secret: Secret; plaintext: string }>("POST", "/api/secrets", input),
  updateSecret: (
    id: string,
    input: Partial<SecretPushAccessInput> & {
      expiresAt?: string;
      clearExpiresAt?: boolean;
    },
  ) => req<{ secret: Secret }>("PATCH", `/api/secrets/${id}`, input),
  rotateSecret: (id: string, expiresAt?: string) =>
    req<{ secret: Secret; plaintext: string }>(
      "POST",
      `/api/secrets/${id}/rotate`,
      expiresAt ? { expiresAt } : {},
    ),
  deleteSecret: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/secrets/${id}`),

  listUsers: () => req<{ users: User[] }>("GET", "/api/users"),
  createUser: (input: {
    username: string;
    displayName: string;
    password: string;
  }) => req<{ user: User }>("POST", "/api/users", input),
  deleteUser: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/users/${id}`),
  updateMe: (input: { username?: string; displayName?: string }) =>
    req<{ user: User }>("PATCH", "/api/users/me", input),
  changeMyPassword: (current: string, next: string) =>
    req<{ ok: boolean }>("POST", "/api/users/me/password", {
      current,
      new: next,
    }),

  listSessions: () => req<{ sessions: Session[] }>("GET", "/api/sessions"),
  revokeSession: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/sessions/${id}`),

  getSettings: () => req<Settings>("GET", "/api/settings"),
  updateSettings: (input: {
    sessionIdleMinutes?: number;
    logRetentionDays?: number;
    repoMaxImages?: number;
  }) => req<Settings>("PUT", "/api/settings", input),
  listLogs: (limit = 200) =>
    req<{ logs: LogEntry[] }>("GET", `/api/logs?limit=${limit}`),

  listRepositories: () =>
    req<{ repositories: string[] }>("GET", "/api/repositories"),
  deleteRepository: (repository: string) =>
    req<{ ok: boolean }>(
      "DELETE",
      `/api/repository?repository=${encodeURIComponent(repository)}`,
    ),
  getRepoPolicy: (repository: string) =>
    req<RepoPolicy>(
      "GET",
      `/api/repo-policy?repository=${encodeURIComponent(repository)}`,
    ),
  setRepoPolicy: (repository: string, maxImages: number | null) =>
    req<RepoPolicy>(
      "PUT",
      `/api/repo-policy?repository=${encodeURIComponent(repository)}`,
      {
        maxImages,
      },
    ),
  cleanupNow: () =>
    req<{ deleted: number }>("POST", "/api/maintenance/cleanup"),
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

  listTagRules: () =>
    req<{ rules: TagImmutabilityRule[] }>("GET", "/api/tag-immutability-rules"),
  createTagRule: (input: { repositoryGlob: string; tagGlob: string }) =>
    req<{ rule: TagImmutabilityRule }>(
      "POST",
      "/api/tag-immutability-rules",
      input,
    ),
  updateTagRule: (
    id: string,
    input: { repositoryGlob: string; tagGlob: string },
  ) =>
    req<{ rule: TagImmutabilityRule }>(
      "PUT",
      `/api/tag-immutability-rules/${id}`,
      input,
    ),
  deleteTagRule: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/tag-immutability-rules/${id}`),

  getStorageUsage: () => req<StorageUsage>("GET", "/api/storage/usage"),
  triggerGC: (dryRun: boolean, confirm?: string) =>
    req<{ run: GCRun }>("POST", "/api/maintenance/gc", { dryRun, confirm }),
  listGCRuns: (cursor = "", limit = 25) =>
    req<{ runs: GCRun[]; nextCursor: string }>(
      "GET",
      `/api/maintenance/gc/runs?limit=${limit}&cursor=${encodeURIComponent(cursor)}`,
    ),
  getGCSettings: () => req<GCSettings>("GET", "/api/maintenance/gc/settings"),
  updateGCSettings: (input: {
    enabled: boolean;
    dryRun: boolean;
    intervalMinutes: number;
    confirm?: string;
  }) => req<GCSettings>("PUT", "/api/maintenance/gc/settings", input),

  listWebhooks: () =>
    req<{ endpoints: WebhookEndpoint[] }>("GET", "/api/webhooks"),
  createWebhook: (input: WebhookInput) =>
    req<{ endpoint: WebhookEndpoint; signingSecret: string }>(
      "POST",
      "/api/webhooks",
      input,
    ),
  updateWebhook: (id: string, input: WebhookInput) =>
    req<{ endpoint: WebhookEndpoint }>("PUT", `/api/webhooks/${id}`, input),
  deleteWebhook: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/webhooks/${id}`),
  rotateWebhook: (id: string) =>
    req<{ signingSecret: string }>("POST", `/api/webhooks/${id}/rotate`),
  listWebhookDeliveries: (id: string, cursor = "", limit = 25) =>
    req<{ deliveries: WebhookDelivery[]; nextCursor: string }>(
      "GET",
      `/api/webhooks/${id}/deliveries?limit=${limit}&cursor=${encodeURIComponent(cursor)}`,
    ),

  getScanSettings: () => req<ScanSettings>("GET", "/api/scan-settings"),
  updateScanSettings: (input: {
    scanOnPush: boolean;
    timeoutSeconds: number;
  }) => req<ScanSettings>("PUT", "/api/scan-settings", input),
  triggerScan: (repository: string, reference: string) =>
    req<{ scan: ArtifactScan }>("POST", "/api/scans", {
      repository,
      reference,
    }),
  listScans: (cursor = "", repository = "", limit = 25) =>
    req<{ scans: ArtifactScan[]; nextCursor: string }>(
      "GET",
      `/api/scans?limit=${limit}&cursor=${encodeURIComponent(cursor)}&repository=${encodeURIComponent(repository)}`,
    ),
  getScan: (id: string) =>
    req<{ scan: ArtifactScan }>("GET", `/api/scans/${id}`),
};

export function formatBytes(n: number): string {
  if (!Number.isFinite(n)) return "—";
  if (n === 0) return "0 B";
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
