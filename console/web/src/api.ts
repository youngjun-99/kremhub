// Typed client for the kremhub console REST API.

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
  email: string;
  displayName: string;
  role: Role;
  mustChangePassword: boolean;
  createdAt: string;
  passwordChangedAt: string;
  /** a single sign-on identity is connected */
  sso: boolean;
  /** false for accounts created by single sign-on */
  hasPassword: boolean;
}

export type Role = "admin" | "developer";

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

export interface TrustedIp {
  id: string;
  cidr: string;
  description: string;
  createdAt: string;
  updatedAt: string;
}

export interface TrustedIpList {
  trustedIps: TrustedIp[];
  /** The caller's address as access decisions see it; "" when unknown. */
  currentIp: string;
  currentIpError: string;
}

export interface TagRetentionRule {
  id: string;
  repository: string;
  keepCount: number;
  preserveRegex: string;
  untaggedDays: number;
  enabled: boolean;
  previewedAt: string | null;
  lastRunAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface RetentionDecision {
  repository: string;
  action: "untag" | "delete_manifest";
  tag?: string;
  digest: string;
  pushedAt?: string;
  unreferencedAt?: string;
  reason: string;
  protected: boolean;
  protectionReason?: string;
}

export interface RetentionResult {
  ruleId: string;
  dryRun: boolean;
  deleted: number;
  decisions: RetentionDecision[];
}

export interface StorageUsage {
  physicalStoredBytes: number;
  logicalReferencedBytes: number;
  repositoryLogicalBytes: Record<string, number>;
  note: string;
}

export interface RepositoryQuota {
  repository: string;
  limitBytes: number;
  usedBytes: number;
  reservedBytes: number;
  initializedAt: string;
  createdAt: string;
  updatedAt: string;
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
  targetRepository: string;
  outcome: string;
  createdAt: string;
}

export interface Robot {
  id: string;
  name: string;
  username: string;
  description: string;
  enabled: boolean;
  pullScope: PushScope;
  pullRepositories: string[];
  pushScope: PushScope;
  pushRepositories: string[];
  expiresAt: string | null;
  lastUsedAt: string | null;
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

export interface RepositoryList {
  repositories: string[];
  tagCounts: Record<string, number>;
  /** the image pushed last to each repository */
  latest: Record<string, { tag: string; pushedAt?: string; size?: number }>;
}

/** One image with every tag that points at it, the name to show first. */
export interface RepositoryImage {
  digest: string;
  tags: string[];
  since?: string;
  /** false when since is the build time, because the push was not recorded */
  pushed: boolean;
}

export const api = {
  login: (username: string, password: string) =>
    req<{ user: User }>("POST", "/api/auth/login", { username, password }),
  /** sso is the provider's name, or "" when single sign-on is off */
  authMethods: () => req<{ sso: string }>("GET", "/api/auth/methods"),
  linkSso: () => req<{ url: string }>("POST", "/api/auth/oidc/link"),
  unlinkSso: () => req<{ ok: boolean }>("DELETE", "/api/auth/oidc/link"),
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
    email?: string;
    displayName: string;
    password: string;
    role: Role;
  }) => req<{ user: User }>("POST", "/api/users", input),
  updateUser: (id: string, input: { displayName?: string; role?: Role }) =>
    req<{ user: User }>("PATCH", `/api/users/${id}`, input),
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
  listLogs: (
    filters: {
      actor?: string;
      action?: string;
      targetRepository?: string;
      outcome?: string;
      from?: string;
      to?: string;
      cursor?: string;
      limit?: number;
    } = {},
  ) => {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(filters)) {
      if (value) params.set(key, String(value));
    }
    params.set("limit", String(filters.limit ?? 100));
    return req<{ logs: LogEntry[]; nextCursor: string }>(
      "GET",
      `/api/logs?${params}`,
    );
  },

  listRobots: () => req<{ robots: Robot[] }>("GET", "/api/robots"),
  createRobot: (input: {
    name: string;
    description: string;
    enabled: boolean;
    expiresAt?: string;
    pullScope: PushScope;
    pullRepositories: string[];
    pushScope: PushScope;
    pushRepositories: string[];
  }) => req<{ robot: Robot; token: string }>("POST", "/api/robots", input),
  updateRobot: (
    id: string,
    input: Partial<{
      description: string;
      enabled: boolean;
      expiresAt: string;
      clearExpiresAt: boolean;
      pullScope: PushScope;
      pullRepositories: string[];
      pushScope: PushScope;
      pushRepositories: string[];
    }>,
  ) => req<{ robot: Robot }>("PATCH", `/api/robots/${id}`, input),
  rotateRobot: (id: string) =>
    req<{ robot: Robot; token: string }>("POST", `/api/robots/${id}/rotate`),
  deleteRobot: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/robots/${id}`),

  getRegistry: () => req<{ host: string }>("GET", "/api/registry"),
  listRepositories: () =>
    req<RepositoryList>("GET", "/api/repositories"),
  /** Without `withImages` the server refuses a repository that has images. */
  deleteRepository: (repository: string, withImages: boolean) =>
    req<{ ok: boolean }>(
      "DELETE",
      `/api/repository?repository=${encodeURIComponent(repository)}${withImages ? "&withImages=true" : ""}`,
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
    req<{ repository: string; tags: string[]; images: RepositoryImage[] }>(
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

  listTrustedIps: () => req<TrustedIpList>("GET", "/api/trusted-ips"),
  createTrustedIp: (input: { cidr: string; description: string }) =>
    req<{ trustedIp: TrustedIp }>("POST", "/api/trusted-ips", input),
  deleteTrustedIp: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/trusted-ips/${id}`),

  listTagRetentionRules: () =>
    req<{ rules: TagRetentionRule[] }>("GET", "/api/tag-retention-rules"),
  createTagRetentionRule: (input: {
    repository: string;
    keepCount: number;
    preserveRegex: string;
    untaggedDays: number;
    enabled: boolean;
  }) =>
    req<{ rule: TagRetentionRule }>("POST", "/api/tag-retention-rules", input),
  updateTagRetentionRule: (
    id: string,
    input: {
      repository: string;
      keepCount: number;
      preserveRegex: string;
      untaggedDays: number;
      enabled: boolean;
    },
  ) =>
    req<{ rule: TagRetentionRule }>(
      "PUT",
      `/api/tag-retention-rules/${id}`,
      input,
    ),
  deleteTagRetentionRule: (id: string) =>
    req<{ ok: boolean }>("DELETE", `/api/tag-retention-rules/${id}`),
  previewTagRetentionRule: (id: string) =>
    req<RetentionResult>("POST", `/api/tag-retention-rules/${id}/dry-run`),
  runTagRetentionRule: (id: string) =>
    req<RetentionResult>("POST", `/api/tag-retention-rules/${id}/run`, {
      confirm: "DELETE_RETENTION_CANDIDATES",
    }),

  getStorageUsage: () => req<StorageUsage>("GET", "/api/storage/usage"),
  listRepositoryQuotas: () =>
    req<{ quotas: RepositoryQuota[] }>("GET", "/api/repository-quotas"),
  setRepositoryQuota: (repository: string, limitBytes: number) =>
    req<{ quota: RepositoryQuota }>(
      "PUT",
      `/api/repository-quota?repository=${encodeURIComponent(repository)}`,
      { limitBytes },
    ),
  deleteRepositoryQuota: (repository: string) =>
    req<{ ok: boolean }>(
      "DELETE",
      `/api/repository-quota?repository=${encodeURIComponent(repository)}`,
    ),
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

// The UI language lives on <html lang> (set by LangProvider).
function uiLocale(): string {
  return document.documentElement.lang === "ko" ? "ko" : "en";
}

/** Relative time in the UI language: "3분 전", "in 2 hr", "yesterday". */
export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "—";
  const locale = uiLocale();
  const seconds = Math.round((new Date(iso).getTime() - Date.now()) / 1000);
  const abs = Math.abs(seconds);
  if (abs < 60) return locale === "ko" ? "방금" : "just now";
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto", style: "short" });
  const units: Array<[Intl.RelativeTimeFormatUnit, number]> = [
    ["year", 365 * 86400],
    ["month", 30 * 86400],
    ["day", 86400],
    ["hour", 3600],
    ["minute", 60],
  ];
  const [unit, size] = units.find(([, s]) => abs >= s) ?? units[units.length - 1];
  return rtf.format(Math.trunc(seconds / size), unit);
}

/** Absolute local date and time, for tooltips and detail views. */
export function formatDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  return new Intl.DateTimeFormat(uiLocale(), {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(iso));
}
