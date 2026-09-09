// Dependency-free i18n: a typed dictionary, a context, and a toggle.
// Language defaults to the browser locale and persists in localStorage.
import {
  createContext,
  useCallback,
  useContext,
  useState,
  type ReactNode,
} from "react";

export type Lang = "en" | "ko";

const STORAGE_KEY = "dotgan_lang";

const en = {
  // login
  loginSubtitle: "registry console",
  operatorId: "operator id",
  passphrase: "passphrase",
  engage: "engage",
  authenticating: "authenticating…",
  loginFooter: "Dotgan — self-hosted docker registry",

  // forced password change
  forceTitle: "Set a new password",
  forceDesc:
    "You are using the default admin password. Choose a new one to continue.",
  currentPassword: "current password",
  confirmPassword: "confirm new password",
  passwordMismatch: "passwords do not match",
  setPasswordContinue: "change & continue",

  // app chrome
  registryOnline: "registry online",
  tabRepositories: "repositories",
  tabSecrets: "secrets",
  tabPolicies: "policies",
  tabOperations: "operations",
  tabScans: "scans",
  tabOperators: "operators",
  tabSessions: "sessions",
  signOut: "sign out",
  registryUnreachable: "registry unreachable",
  tempPasswordBanner: "you are on a temporary password —",
  changeItNow: "change it now",
  footer: "Dotgan — docker registry with a built-in console",

  // account modal
  accountTitle: "my account",
  accountInfoTab: "profile",
  accountPasswordTab: "password",
  edit: "edit",
  cancel: "cancel",
  saving: "saving…",

  // shared
  copy: "copy",
  copied: "copied ✓",
  confirm: "confirm",
  close: "close",
  loading: "loading",
  delete: "delete",
  sure: "sure?",
  ops: "ops",
  created: "created",
  role: "role",

  // secrets
  secretsTitle: "secrets",
  secretsDesc:
    "docker login accounts for CI and deploy hosts — passwords are generated, shown once",
  issueSecret: "+ issue secret",
  secretsEmpty: "no secrets issued — CI has nothing to log in with yet",
  account: "account",
  access: "access",
  description: "description",
  lastUsed: "last used",
  pullPush: "pull+push",
  pullOnly: "pull",
  disabled: "disabled",
  rotate: "rotate",
  rotateWarn: "old secret dies",
  issueModalTitle: "issue secret",
  accountId: "account id",
  accountIdHint: "what docker login -u will use, e.g. github-action",
  descriptionPlaceholder: "CI push for my repos",
  accessLabel: "access",
  accessHint:
    "pull is always granted — choose where this secret may push (upload/delete)",
  pushScopeLabel: "push access",
  pullScopeLabel: "pull access",
  pushScopeNone: "no repositories",
  pushScopeNoneHint: "pull only; uploads and deletes are blocked",
  pushScopeAll: "all repositories",
  pushScopeAllHint: "may push to every current and future repository",
  pushScopeSelected: "selected repositories",
  pushScopeSelectedHint: "may push only to the repository names listed below",
  allowedRepositories: "allowed repositories",
  repositoryNamePlaceholder: "org/team/image",
  repositoryNameHint:
    "Press Enter or comma to add. Future repository names are allowed.",
  addRepository: "add",
  removeRepository: "remove repository",
  selectedRepositoriesRequired:
    "Add at least one repository for selected access.",
  pushNone: "push none",
  pushAll: "push all",
  pushSelected: "push selected",
  repositoryCount: "repositories",
  editAccess: "edit access",
  editAccessTitle: "edit push access",
  saveAccess: "save access",
  generating: "generating…",
  generateSecret: "generate secret",
  secretIssued: "secret issued",
  shownOnce: "▲ shown once — store it now. the server keeps only a hash.",
  dockerLogin: "docker login",
  githubActions: "github actions",
  storedItClose: "i stored it — close",
  expiresAt: "expires at",
  expiry: "expiry",
  expiryHint: "Leave blank for no expiry. Times use your local timezone.",
  neverExpires: "no expiry",
  expired: "expired",
  expiresSoon: "expires soon",
  active: "active",
  rotateExpiryHint:
    "Choose a future expiry. For a no-expiry secret, leave blank. To remove an existing expiry, use Edit access first.",

  // repositories
  reposTitle: "repositories",
  reposDesc: "images stored in this registry — select one to inspect its tags",
  reposEmpty: "registry is empty — push something first",
  repository: "repository",
  repositories: "repositories",
  tag: "tag",
  digest: "digest",
  size: "size",
  platform: "platform",
  built: "built",
  ref: "ref",
  deleteTagWarn:
    "deletes this image digest — every tag pointing at it disappears. cannot be undone.",
  deleteRepo: "delete repository",
  deleteRepoWarn:
    "removes every tag and manifest reference in this repository. blob data is reclaimed on the next garbage collection. cannot be undone.",
  noTagsIn: "no tags in",

  // operators
  operatorsTitle: "operators",
  operatorsDesc:
    "console login accounts — fully separate from registry secrets",
  addOperator: "+ add operator",
  operatorsEmpty: "no operators",
  operator: "operator",
  displayName: "display name",
  passwordChanged: "password changed",
  you: "you",
  tempPassword: "temp password",
  deleteOperatorWarn: "revokes their sessions too",
  addOperatorTitle: "add operator",
  passphraseHint:
    "12+ characters with upper, lower, number, and symbol — unlike registry secrets, not generated",
  creating: "creating…",
  createOperator: "create operator",
  myAccount: "my account",
  save: "save",
  accountUpdatedOk: "✓ updated",
  myPassphrase: "my passphrase",
  passwordChangedOk: "✓ changed — other sessions were signed out",
  current: "current",
  newPassword: "new",
  minChars: "12+ chars with upper, lower, number, and symbol",
  changePassphrase: "change passphrase",

  // logs
  tabLogs: "logs",
  logsTitle: "logs",
  logsDesc: "registry pull / push activity",
  logsEmpty: "no log entries yet",
  refresh: "refresh",
  filterLogs: "filter…",
  allOutcomes: "all outcomes",
  colTime: "time",
  colSource: "source",
  colActor: "actor",
  colAction: "action",
  colImage: "image",

  // settings
  tabSettings: "settings",
  settingsTitle: "settings",
  settingsDesc: "console behavior",
  subUsers: "users",
  subRobots: "robots",
  subSession: "session",
  subMaintenance: "maintenance",
  sessionSection: "session",
  sessionTtl: "session timeout (minutes)",
  sessionTtlHint:
    "sign out after this much inactivity — activity keeps extending it",
  maintenanceSection: "maintenance",
  logRetention: "log retention (days)",
  logRetentionHint:
    "audit log entries older than this are deleted automatically",
  repoMaxImages: "max images per repository (0 = unlimited)",
  repoMaxImagesHint:
    "when a repository exceeds the limit, the oldest images are deleted automatically — the image `latest` points at is kept. per-repository overrides win",
  imageLimit: "image limit",
  useDefault: "use default",
  defaultWord: "default",
  unlimited: "unlimited",
  cleanupNow: "run cleanup now",
  cleanupDone: "cleanup finished — deleted",

  // robots
  robotsTitle: "robot accounts",
  robotsDesc: "registry-only credentials for CI with scoped pull and push access",
  robotsEmpty: "no robot accounts",
  createRobot: "create robot",
  robotTokenTitle: "robot token",
  robotTokenOnce: "Shown exactly once. Store it now; Dotgan keeps only its hash.",
  revokeRobotWarn: "revokes this robot immediately",

  // policies and operations
  policiesTitle: "tag immutability",
  policiesDesc: "protect matching repository tags from overwrite and deletion",
  addRule: "+ add rule",
  createRule: "create immutability rule",
  editRule: "edit immutability rule",
  repositoryGlob: "repository glob",
  repositoryGlobHint: "Path glob matched against the complete repository name.",
  tagGlob: "tag glob",
  tagGlobHint:
    "Both repository and tag patterns must match for protection to apply.",
  updated: "updated",
  globSemanticsTitle: "Glob semantics:",
  globSemantics:
    "*, ?, and character classes match within one path segment. ** must be a complete segment and recursively matches zero or more segments; production/** includes production and all nested repositories.",
  immutabilityProtection:
    "Matching existing tags cannot be overwritten or deleted. Digests referenced by them, repository deletion, and retention cleanup are also protected.",
  rulesEmpty:
    "no immutability rules — existing tags can be overwritten or deleted",
  deleteRuleWarn:
    "removes this protection rule; matching tags become mutable immediately",
  retentionTitle: "tag retention",
  retentionDesc:
    "automatically untag old pushes and later remove manifests that remain untagged",
  addRetentionRule: "+ add retention rule",
  createRetentionRule: "create retention rule",
  editRetentionRule: "edit retention rule",
  retentionRepositoryHint: "Exact repository name. One retention rule per repository.",
  retentionKeepCount: "keep recent tags",
  retentionKeepCountHint: "Keep this many tags by observed push time. 0 disables tag-count cleanup.",
  retentionPreserveRegex: "permanent tag regex",
  retentionPreserveRegexHint: "Matching tags are never removed by retention. Leave blank for none.",
  retentionUntaggedDays: "delete untagged after days",
  retentionUntaggedDaysHint: "0 disables untagged-manifest deletion.",
  retentionEditDisables: "Saving policy changes disables the rule and requires a new preview.",
  retentionSafety:
    "Rules start disabled. Run a dry-run preview before enabling. Immutability always wins, and tags whose push time predates tracking are protected.",
  retentionEmpty: "no retention rules — nothing is deleted automatically",
  retentionPreview: "dry run",
  retentionEnable: "enable",
  retentionDisable: "disable",
  retentionRun: "run now",
  retentionRunWarn: "Deletes every unprotected candidate shown by the latest policy preview.",
  retentionPreviewResult: "dry-run decisions",
  retentionRunResult: "retention result",
  retentionCandidates: "deletion candidates",
  operationsTitle: "operations",
  operationsDesc:
    "storage, background jobs, outbound delivery, scanning, and recovery guidance",
  subStorageGc: "storage & GC",
  subWebhooks: "webhooks",
  subScanning: "Trivy scanning",
  subBackup: "backup",
  storageUsage: "storage usage",
  physicalStored: "physical bytes stored",
  physicalStoredHint:
    "Actual regular-file bytes under the filesystem registry storage root.",
  logicalReferenced: "logical referenced bytes",
  logicalReferencedHint:
    "Unique content digests currently referenced across the registry.",
  repositoryLogical: "logical referenced bytes (repository)",
  noUsage: "no repository usage",
  usageDedupNote:
    "Registry-wide logical bytes deduplicate globally. Each repository subtotal deduplicates internally, but content shared across repositories appears in each subtotal. Physical bytes are authoritative on disk.",
  repositoryQuotas: "repository quotas",
  repositoryQuotasHint:
    "Repositories are unlimited by default. Setting a limit inventories current referenced content and rejects later blob commits that would exceed it.",
  quotaRepositoryHint:
    "Exact repository name. Reusing a name updates its limit and baseline.",
  quotaLimitMiB: "limit (MiB)",
  setQuota: "set quota",
  quotaUsage: "used + committing",
  quotaLimit: "limit",
  quotaAvailable: "available",
  removeQuota: "unlimit",
  removeQuotaWarn:
    "removes enforcement; this repository becomes unlimited immediately",
  noRepositoryQuotas: "no repository quotas — all repositories are unlimited",
  runGc: "run garbage collection",
  runGcHint:
    "Dry run reports candidates. Destructive mode permanently deletes unreferenced blobs and applies an upload safety window.",
  runDryGc: "run dry-run GC",
  runDestructiveGc: "run destructive GC",
  destructiveGc: "destructive garbage collection",
  destructiveGcWarn:
    "This permanently deletes unreferenced blobs. Stop registry writes for the strongest safety guarantee. This action is never confirmed automatically.",
  typeToConfirm: "type the exact confirmation",
  starting: "starting…",
  gcSchedule: "garbage collection schedule",
  gcScheduleHint:
    "The scheduler checks once per minute. Only one GC run is accepted at a time.",
  enabled: "enabled",
  disable: "disable",
  enable: "enable",
  dryRun: "dry run",
  destructive: "destructive",
  intervalMinutes: "interval (minutes)",
  uploadSafetyWindow: "upload safety window",
  destructiveScheduleWarn:
    "An enabled destructive schedule permanently deletes unreferenced blobs. Explicit confirmation is required each time you save this mode.",
  gcHistory: "GC run history",
  status: "status",
  statusQueued: "queued",
  statusRunning: "running",
  statusSucceeded: "succeeded",
  statusFailed: "failed",
  statusRejected: "rejected",
  statusRetrying: "retrying",
  statusDelivered: "delivered",
  mode: "mode",
  started: "started",
  finished: "finished",
  details: "details",
  viewDetails: "view details",
  hideDetails: "hide details",
  noGcRuns: "no garbage collection runs",
  loadMore: "load more",
  webhooksTitle: "webhooks",
  webhooksDesc:
    "signed outbound notifications for registry and operations events",
  addWebhook: "+ add webhook",
  webhooksEmpty: "no webhook endpoints configured",
  createWebhook: "create webhook",
  editWebhook: "edit webhook",
  name: "name",
  timeoutSeconds: "timeout (seconds)",
  webhookUrl: "endpoint URL",
  events: "events",
  event: "event",
  event_push: "push",
  event_delete: "delete",
  event_retention: "retention",
  event_gc: "GC",
  event_scan: "scan",
  privateAllowed: "private network allowed",
  publicOnly: "public targets only",
  ssrfWarningTitle: "SSRF warning:",
  ssrfWarning:
    "Private-network access lets this server connect to loopback, link-local, private, and otherwise non-public addresses. Enable only for a specific trusted internal receiver.",
  signingSecret: "webhook signing secret",
  webhookSecretOnce:
    "Shown once only. Store it now; the saved secret can never be retrieved from the console.",
  deliveries: "deliveries",
  deliveryHistory: "delivery history",
  attempts: "attempts",
  responseCode: "HTTP code",
  lastError: "last error",
  nextAttempt: "next attempt",
  delivered: "delivered",
  noDeliveries: "no deliveries for this endpoint",
  rotateWebhookWarn:
    "replaces the signing secret immediately; the old secret can no longer verify deliveries",
  deleteWebhookWarn: "deletes this endpoint and its delivery history",
  scanningTitle: "Trivy scanning",
  scanningDesc:
    "non-blocking vulnerability scans and CycloneDX software bills of materials",
  trivyReady: "Trivy is available",
  trivyUnavailable: "Trivy is unavailable",
  configured: "configured",
  notConfigured: "not configured",
  tlsInsecure: "TLS verification disabled",
  tlsVerified: "TLS verification enabled",
  trivyReadyHint:
    "The operator-configured Trivy path and registry target are ready.",
  trivyUnavailableHint:
    "Configure both DOTGAN_TRIVY_PATH and DOTGAN_SCAN_REGISTRY on the server. Dotgan never downloads a scanner at runtime.",
  scanSettings: "scan settings",
  scanOnPushOn: "scan on push enabled",
  scanOnPushOff: "scan on push disabled",
  scanTimeout: "scan timeout (seconds)",
  scanNonBlocking:
    "Scanning never blocks image pulls or pushes. Maximum concurrency is 2.",
  manualScan: "manual scan",
  reference: "reference",
  startScan: "start scan",
  manualScanUnavailable:
    "Manual scanning is disabled until Trivy and the scan registry are configured.",
  scanHistory: "scan history",
  filterRepository: "filter by exact repository",
  filter: "filter",
  severityCounts: "severity counts (C/H/M/L/U)",
  noScans: "no scans found",
  scanDetails: "scan details",
  rawReport: "raw Trivy JSON report",
  cycloneSbom: "CycloneDX SBOM",
  download: "download",
  notAvailable: "not available",
  backupTitle: "offline backup & restore",
  backupDesc:
    "Operator-run CLI workflow for a verified, recoverable copy of registry storage and metadata.",
  offlineOnly: "Offline workflow only.",
  offlineOnlyHint:
    "There is intentionally no online backup button. Run these commands on the registry host while writes are stopped.",
  stopWrites: "Stop registry writes",
  stopWritesHint:
    "Keep the registry stopped until both database and blob operations are complete.",
  createBackup: "Create a staged backup",
  verifyBackup: "Verify checksums and sizes",
  restoreBackup: "Restore only after verification",
  restoreWarn:
    "Restore is destructive and requires the literal RESTORE confirmation. Timestamped pre-restore paths are retained for rollback.",
  operationsDocs: "Full operations documentation",

  // sessions
  sessionsTitle: "sessions",
  sessionsDesc:
    "your active console logins — revoke anything you don't recognize",
  sessionsEmpty: "no active sessions",
  session: "session",
  agent: "agent",
  opened: "opened",
  lastSeen: "last seen",
  expires: "expires",
  thisOne: "this one",
  revoke: "revoke",
};

const ko: typeof en = {
  // login
  loginSubtitle: "레지스트리 콘솔",
  operatorId: "운영자 id",
  passphrase: "비밀번호",
  engage: "접속",
  authenticating: "인증 중…",
  loginFooter: "Dotgan — 셀프호스팅 도커 레지스트리",

  // forced password change
  forceTitle: "새 비밀번호 설정",
  forceDesc:
    "기본 관리자 비밀번호(admin)를 사용 중입니다. 계속하려면 새 비밀번호를 설정하세요.",
  currentPassword: "현재 비밀번호",
  confirmPassword: "새 비밀번호 확인",
  passwordMismatch: "새 비밀번호가 서로 다릅니다",
  setPasswordContinue: "변경하고 계속",

  // app chrome
  registryOnline: "레지스트리 정상",
  tabRepositories: "저장소",
  tabSecrets: "시크릿",
  tabPolicies: "정책",
  tabOperations: "운영",
  tabScans: "스캔",
  tabOperators: "운영자",
  tabSessions: "세션",
  signOut: "로그아웃",
  registryUnreachable: "레지스트리 응답 없음",
  tempPasswordBanner: "임시 비밀번호를 쓰고 있습니다 —",
  changeItNow: "지금 변경하기",
  footer: "Dotgan — 콘솔이 내장된 도커 레지스트리",

  // account modal
  accountTitle: "내 계정",
  accountInfoTab: "정보",
  accountPasswordTab: "비밀번호",
  edit: "수정",
  cancel: "취소",
  saving: "저장 중…",

  // shared
  copy: "복사",
  copied: "복사됨 ✓",
  confirm: "확인",
  close: "닫기",
  loading: "불러오는 중",
  delete: "삭제",
  sure: "정말요?",
  ops: "작업",
  created: "생성",
  role: "역할",

  // secrets
  secretsTitle: "시크릿",
  secretsDesc:
    "CI·배포 호스트가 docker login에 쓰는 계정 — 비밀번호는 생성되어 한 번만 표시됩니다",
  issueSecret: "+ 시크릿 발급",
  secretsEmpty: "발급된 시크릿이 없습니다 — CI가 로그인할 방법이 아직 없어요",
  account: "계정",
  access: "권한",
  description: "설명",
  lastUsed: "마지막 사용",
  pullPush: "pull+push",
  pullOnly: "pull",
  disabled: "비활성",
  rotate: "재발급",
  rotateWarn: "기존 시크릿 즉시 만료",
  issueModalTitle: "시크릿 발급",
  accountId: "계정 id",
  accountIdHint: "docker login -u에 쓸 이름, 예: github-action",
  descriptionPlaceholder: "레포 CI push용",
  accessLabel: "권한",
  accessHint:
    "pull은 항상 포함됩니다 — push(업로드/삭제)할 저장소 범위를 선택하세요",
  pushScopeLabel: "push 권한",
  pullScopeLabel: "pull 권한",
  pushScopeNone: "허용 안 함",
  pushScopeNoneHint: "pull 전용이며 업로드와 삭제는 차단됩니다",
  pushScopeAll: "전체 저장소",
  pushScopeAllHint: "현재와 앞으로 생길 모든 저장소에 push할 수 있습니다",
  pushScopeSelected: "선택 저장소",
  pushScopeSelectedHint: "아래에 등록한 저장소 이름에만 push할 수 있습니다",
  allowedRepositories: "허용 저장소",
  repositoryNamePlaceholder: "org/team/image",
  repositoryNameHint:
    "Enter 또는 쉼표로 추가합니다. 아직 없는 저장소 이름도 등록할 수 있습니다.",
  addRepository: "추가",
  removeRepository: "저장소 제거",
  selectedRepositoriesRequired:
    "선택 권한에는 저장소를 하나 이상 추가해야 합니다.",
  pushNone: "push 없음",
  pushAll: "push 전체",
  pushSelected: "push 선택",
  repositoryCount: "개 저장소",
  editAccess: "권한 수정",
  editAccessTitle: "push 권한 수정",
  saveAccess: "권한 저장",
  generating: "생성 중…",
  generateSecret: "시크릿 생성",
  secretIssued: "시크릿 발급됨",
  shownOnce:
    "▲ 지금 한 번만 표시됩니다 — 즉시 보관하세요. 서버에는 해시만 남습니다.",
  dockerLogin: "docker login",
  githubActions: "github actions",
  storedItClose: "보관했습니다 — 닫기",
  expiresAt: "만료 시각",
  expiry: "만료",
  expiryHint:
    "비워 두면 만료되지 않습니다. 시각은 현재 지역 시간대 기준입니다.",
  neverExpires: "만료 없음",
  expired: "만료됨",
  expiresSoon: "곧 만료",
  active: "활성",
  rotateExpiryHint:
    "미래 만료 시각을 선택하세요. 기존 만료가 없는 경우에는 비워 두세요. 기존 만료를 없애려면 먼저 권한 수정에서 지우세요.",

  // repositories
  reposTitle: "저장소",
  reposDesc: "이 레지스트리에 저장된 이미지 — 선택하면 태그를 볼 수 있습니다",
  reposEmpty: "레지스트리가 비어 있습니다 — 먼저 push 하세요",
  repository: "저장소",
  repositories: "저장소",
  tag: "태그",
  digest: "다이제스트",
  size: "크기",
  platform: "플랫폼",
  built: "빌드",
  ref: "참조",
  deleteTagWarn:
    "이 이미지 다이제스트를 삭제합니다 — 같은 이미지를 가리키는 모든 태그가 사라집니다. 되돌릴 수 없습니다.",
  deleteRepo: "저장소 삭제",
  deleteRepoWarn:
    "이 저장소의 모든 태그와 매니페스트 참조를 삭제합니다. blob 데이터는 다음 가비지 컬렉션 때 정리됩니다. 되돌릴 수 없습니다.",
  noTagsIn: "태그 없음:",

  // operators
  operatorsTitle: "운영자",
  operatorsDesc: "콘솔 로그인 계정 — 레지스트리 시크릿과 완전히 분리됩니다",
  addOperator: "+ 운영자 추가",
  operatorsEmpty: "운영자가 없습니다",
  operator: "운영자",
  displayName: "표시 이름",
  passwordChanged: "비밀번호 변경",
  you: "나",
  tempPassword: "임시 비밀번호",
  deleteOperatorWarn: "세션도 함께 폐기됩니다",
  addOperatorTitle: "운영자 추가",
  passphraseHint:
    "대문자·소문자·숫자·기호를 포함해 12자 이상 — 레지스트리 시크릿과 달리 자동 생성되지 않습니다",
  creating: "생성 중…",
  createOperator: "운영자 생성",
  myAccount: "내 계정",
  save: "저장",
  accountUpdatedOk: "✓ 변경됨",
  myPassphrase: "내 비밀번호",
  passwordChangedOk: "✓ 변경됨 — 다른 세션은 로그아웃되었습니다",
  current: "현재",
  newPassword: "새 비밀번호",
  minChars: "대문자·소문자·숫자·기호를 포함해 12자 이상",
  changePassphrase: "비밀번호 변경",

  // logs
  tabLogs: "로그",
  logsTitle: "로그",
  logsDesc: "레지스트리 pull / push 활동",
  logsEmpty: "아직 로그가 없습니다",
  refresh: "새로고침",
  filterLogs: "필터…",
  allOutcomes: "모든 결과",
  colTime: "시각",
  colSource: "출처",
  colActor: "계정",
  colAction: "동작",
  colImage: "이미지",

  // settings
  tabSettings: "설정",
  settingsTitle: "설정",
  settingsDesc: "콘솔 동작 설정",
  subUsers: "사용자",
  subRobots: "로봇",
  subSession: "세션",
  subMaintenance: "유지보수",
  sessionSection: "세션",
  sessionTtl: "세션 만료 (분)",
  sessionTtlHint:
    "이 시간 동안 활동이 없으면 로그아웃됩니다 — 활동 중에는 계속 연장",
  maintenanceSection: "유지보수",
  logRetention: "로그 보관기간 (일)",
  logRetentionHint: "이 기간이 지난 감사 로그는 자동으로 삭제됩니다",
  repoMaxImages: "레포지토리당 최대 이미지 수 (0 = 무제한)",
  repoMaxImagesHint:
    "한도를 넘으면 오래된 이미지부터 자동 삭제됩니다 — latest가 가리키는 이미지는 유지. 레포별 설정이 우선",
  imageLimit: "이미지 한도",
  useDefault: "기본값 사용",
  defaultWord: "기본값",
  unlimited: "무제한",
  cleanupNow: "지금 정리 실행",
  cleanupDone: "정리 완료 — 삭제됨",

  // robots
  robotsTitle: "로봇 계정",
  robotsDesc: "저장소별 pull·push 범위를 가진 CI 전용 레지스트리 계정",
  robotsEmpty: "로봇 계정이 없습니다",
  createRobot: "로봇 생성",
  robotTokenTitle: "로봇 토큰",
  robotTokenOnce: "정확히 한 번만 표시됩니다. 지금 보관하세요. 서버에는 해시만 남습니다.",
  revokeRobotWarn: "이 로봇을 즉시 폐기합니다",

  // policies and operations
  policiesTitle: "태그 불변성",
  policiesDesc:
    "저장소와 태그 패턴에 맞는 이미지를 덮어쓰기와 삭제로부터 보호합니다",
  addRule: "+ 규칙 추가",
  createRule: "불변성 규칙 생성",
  editRule: "불변성 규칙 수정",
  repositoryGlob: "저장소 glob",
  repositoryGlobHint: "전체 저장소 이름에 적용되는 경로 glob입니다.",
  tagGlob: "태그 glob",
  tagGlobHint: "저장소와 태그 패턴이 모두 일치해야 보호가 적용됩니다.",
  updated: "수정",
  globSemanticsTitle: "Glob 규칙:",
  globSemantics:
    "*, ?, 문자 클래스는 한 경로 구간 안에서 일치합니다. **는 반드시 독립된 구간이어야 하며 0개 이상의 구간과 재귀적으로 일치합니다. production/**는 production과 모든 하위 저장소를 포함합니다.",
  immutabilityProtection:
    "일치하는 기존 태그는 덮어쓰거나 삭제할 수 없습니다. 해당 태그가 참조하는 다이제스트, 저장소 삭제, 보존 기간 정리도 보호됩니다.",
  rulesEmpty:
    "불변성 규칙이 없습니다 — 기존 태그를 덮어쓰거나 삭제할 수 있습니다",
  deleteRuleWarn:
    "이 보호 규칙을 제거하면 일치하는 태그가 즉시 변경 가능해집니다",
  retentionTitle: "태그 리텐션",
  retentionDesc:
    "오래된 push 태그를 자동으로 해제하고 태그 없는 상태가 지속된 manifest를 삭제합니다",
  addRetentionRule: "+ 리텐션 규칙 추가",
  createRetentionRule: "리텐션 규칙 생성",
  editRetentionRule: "리텐션 규칙 수정",
  retentionRepositoryHint: "정확한 저장소 이름입니다. 저장소마다 규칙 하나를 둘 수 있습니다.",
  retentionKeepCount: "최근 태그 유지 수",
  retentionKeepCountHint: "관측된 push 시각 기준으로 유지합니다. 0이면 태그 수 정리를 끕니다.",
  retentionPreserveRegex: "영구 보존 태그 정규식",
  retentionPreserveRegexHint: "일치하는 태그는 리텐션이 제거하지 않습니다. 없으면 비워두세요.",
  retentionUntaggedDays: "태그 없이 보관할 일수",
  retentionUntaggedDaysHint: "0이면 태그 없는 manifest 삭제를 끕니다.",
  retentionEditDisables: "정책을 저장하면 규칙이 꺼지고 새 드라이런이 필요합니다.",
  retentionSafety:
    "규칙은 꺼진 상태로 생성됩니다. 활성화 전에 드라이런을 실행하세요. 불변 규칙이 항상 우선하며, 추적 시작 전 태그처럼 push 시각을 모르는 태그는 보호됩니다.",
  retentionEmpty: "리텐션 규칙이 없습니다 — 자동으로 삭제되는 항목이 없습니다",
  retentionPreview: "드라이런",
  retentionEnable: "활성화",
  retentionDisable: "비활성화",
  retentionRun: "지금 실행",
  retentionRunWarn: "최신 정책 드라이런에서 보호되지 않은 모든 후보를 삭제합니다.",
  retentionPreviewResult: "드라이런 판정",
  retentionRunResult: "리텐션 결과",
  retentionCandidates: "삭제 후보",
  operationsTitle: "운영",
  operationsDesc: "스토리지, 백그라운드 작업, 외부 전송, 스캔과 복구 안내",
  subStorageGc: "스토리지 & GC",
  subWebhooks: "웹훅",
  subScanning: "Trivy 스캔",
  subBackup: "백업",
  storageUsage: "스토리지 사용량",
  physicalStored: "물리 저장 바이트",
  physicalStoredHint:
    "파일시스템 레지스트리 저장 루트에 실제로 저장된 일반 파일의 크기입니다.",
  logicalReferenced: "논리 참조 바이트",
  logicalReferencedHint:
    "레지스트리 전체에서 현재 참조 중인 고유 콘텐츠 다이제스트 크기입니다.",
  repositoryLogical: "논리 참조 바이트 (저장소)",
  noUsage: "저장소 사용량 없음",
  usageDedupNote:
    "레지스트리 전체 논리 크기는 전역 중복을 제거합니다. 저장소별 합계는 각 저장소 안에서만 중복을 제거하므로 공유 콘텐츠가 여러 합계에 포함될 수 있습니다. 디스크 기준 값은 물리 바이트입니다.",
  repositoryQuotas: "저장소 쿼터",
  repositoryQuotasHint:
    "기본값은 무제한입니다. 한도를 설정하면 현재 참조 콘텐츠를 조사하고, 이후 한도를 넘기는 blob 커밋을 거절합니다.",
  quotaRepositoryHint:
    "정확한 저장소 이름입니다. 기존 이름을 다시 저장하면 한도와 기준 사용량을 갱신합니다.",
  quotaLimitMiB: "한도 (MiB)",
  setQuota: "쿼터 설정",
  quotaUsage: "사용 중 + 커밋 중",
  quotaLimit: "한도",
  quotaAvailable: "남은 용량",
  removeQuota: "무제한 전환",
  removeQuotaWarn:
    "강제를 제거하여 이 저장소를 즉시 무제한으로 전환합니다",
  noRepositoryQuotas:
    "설정된 저장소 쿼터 없음 — 모든 저장소가 무제한입니다",
  runGc: "가비지 컬렉션 실행",
  runGcHint:
    "드라이런은 삭제 후보만 보고합니다. 삭제 모드는 참조되지 않은 blob을 영구 삭제하며 업로드 안전 시간을 적용합니다.",
  runDryGc: "GC 드라이런 실행",
  runDestructiveGc: "삭제 GC 실행",
  destructiveGc: "삭제 가비지 컬렉션",
  destructiveGcWarn:
    "참조되지 않은 blob을 영구 삭제합니다. 가장 강한 안전 보장을 위해 레지스트리 쓰기를 중지하세요. 이 작업은 자동 확인되지 않습니다.",
  typeToConfirm: "정확한 확인 문구 입력",
  starting: "시작 중…",
  gcSchedule: "가비지 컬렉션 일정",
  gcScheduleHint:
    "스케줄러는 매분 확인합니다. 한 번에 하나의 GC 실행만 허용됩니다.",
  enabled: "활성",
  disable: "비활성화",
  enable: "활성화",
  dryRun: "드라이런",
  destructive: "삭제",
  intervalMinutes: "간격 (분)",
  uploadSafetyWindow: "업로드 안전 시간",
  destructiveScheduleWarn:
    "활성화된 삭제 일정은 참조되지 않은 blob을 영구 삭제합니다. 이 모드를 저장할 때마다 명시적 확인이 필요합니다.",
  gcHistory: "GC 실행 기록",
  status: "상태",
  statusQueued: "대기 중",
  statusRunning: "실행 중",
  statusSucceeded: "성공",
  statusFailed: "실패",
  statusRejected: "거부됨",
  statusRetrying: "재시도 중",
  statusDelivered: "전송 완료",
  mode: "모드",
  started: "시작",
  finished: "완료",
  details: "상세",
  viewDetails: "상세 보기",
  hideDetails: "상세 닫기",
  noGcRuns: "가비지 컬렉션 실행 기록 없음",
  loadMore: "더 보기",
  webhooksTitle: "웹훅",
  webhooksDesc: "레지스트리와 운영 이벤트를 서명하여 외부로 알립니다",
  addWebhook: "+ 웹훅 추가",
  webhooksEmpty: "설정된 웹훅 엔드포인트가 없습니다",
  createWebhook: "웹훅 생성",
  editWebhook: "웹훅 수정",
  name: "이름",
  timeoutSeconds: "제한 시간 (초)",
  webhookUrl: "엔드포인트 URL",
  events: "이벤트",
  event: "이벤트",
  event_push: "push",
  event_delete: "삭제",
  event_retention: "보존 정리",
  event_gc: "GC",
  event_scan: "스캔",
  privateAllowed: "사설 네트워크 허용",
  publicOnly: "공개 대상만",
  ssrfWarningTitle: "SSRF 경고:",
  ssrfWarning:
    "사설 네트워크 접근을 켜면 서버가 루프백, 링크 로컬, 사설 및 비공개 주소에 연결할 수 있습니다. 신뢰하는 특정 내부 수신자에만 사용하세요.",
  signingSecret: "웹훅 서명 시크릿",
  webhookSecretOnce:
    "한 번만 표시됩니다. 지금 보관하세요. 저장된 시크릿은 콘솔에서 다시 조회할 수 없습니다.",
  deliveries: "전송 기록",
  deliveryHistory: "전송 기록",
  attempts: "시도",
  responseCode: "HTTP 코드",
  lastError: "마지막 오류",
  nextAttempt: "다음 시도",
  delivered: "전송 완료",
  noDeliveries: "이 엔드포인트의 전송 기록이 없습니다",
  rotateWebhookWarn:
    "서명 시크릿을 즉시 교체합니다. 기존 시크릿으로는 이후 전송을 검증할 수 없습니다",
  deleteWebhookWarn: "이 엔드포인트와 전송 기록을 삭제합니다",
  scanningTitle: "Trivy 스캔",
  scanningDesc:
    "push를 차단하지 않는 취약점 스캔과 CycloneDX 소프트웨어 자재 명세서",
  trivyReady: "Trivy 사용 가능",
  trivyUnavailable: "Trivy 사용 불가",
  configured: "설정됨",
  notConfigured: "미설정",
  tlsInsecure: "TLS 검증 꺼짐",
  tlsVerified: "TLS 검증 켜짐",
  trivyReadyHint:
    "운영자가 지정한 Trivy 경로와 레지스트리 대상이 준비되었습니다.",
  trivyUnavailableHint:
    "서버에 DOTGAN_TRIVY_PATH와 DOTGAN_SCAN_REGISTRY를 모두 설정하세요. Dotgan은 실행 중 스캐너를 내려받지 않습니다.",
  scanSettings: "스캔 설정",
  scanOnPushOn: "push 시 스캔 활성",
  scanOnPushOff: "push 시 스캔 비활성",
  scanTimeout: "스캔 제한 시간 (초)",
  scanNonBlocking:
    "스캔은 이미지 pull이나 push를 차단하지 않습니다. 최대 동시 실행 수는 2입니다.",
  manualScan: "수동 스캔",
  reference: "참조",
  startScan: "스캔 시작",
  manualScanUnavailable:
    "Trivy와 스캔 레지스트리를 설정할 때까지 수동 스캔을 실행할 수 없습니다.",
  scanHistory: "스캔 기록",
  filterRepository: "정확한 저장소 이름으로 필터",
  filter: "필터",
  severityCounts: "심각도 수 (C/H/M/L/U)",
  noScans: "스캔 기록 없음",
  scanDetails: "스캔 상세",
  rawReport: "Trivy 원본 JSON 보고서",
  cycloneSbom: "CycloneDX SBOM",
  download: "다운로드",
  notAvailable: "사용할 수 없음",
  backupTitle: "오프라인 백업 & 복원",
  backupDesc:
    "레지스트리 스토리지와 메타데이터를 검증 가능한 형태로 보관하고 복구하는 운영자 CLI 절차입니다.",
  offlineOnly: "오프라인 절차 전용입니다.",
  offlineOnlyHint:
    "온라인 백업 버튼은 의도적으로 제공하지 않습니다. 레지스트리 쓰기를 중지한 상태로 호스트에서 명령을 실행하세요.",
  stopWrites: "레지스트리 쓰기 중지",
  stopWritesHint:
    "데이터베이스와 blob 작업이 모두 끝날 때까지 레지스트리를 중지 상태로 유지하세요.",
  createBackup: "단계적 백업 생성",
  verifyBackup: "체크섬과 크기 검증",
  restoreBackup: "검증 후에만 복원",
  restoreWarn:
    "복원은 파괴적이며 RESTORE 확인 문구가 필요합니다. 롤백을 위한 타임스탬프 pre-restore 경로가 보존됩니다.",
  operationsDocs: "전체 운영 문서",

  // sessions
  sessionsTitle: "세션",
  sessionsDesc: "활성 콘솔 로그인 목록 — 모르는 세션은 폐기하세요",
  sessionsEmpty: "활성 세션이 없습니다",
  session: "세션",
  agent: "브라우저",
  opened: "시작",
  lastSeen: "마지막 활동",
  expires: "만료",
  thisOne: "현재 세션",
  revoke: "폐기",
};

const dicts: Record<Lang, typeof en> = { en, ko };

export type MsgKey = keyof typeof en;

function initialLang(): Lang {
  const stored = localStorage.getItem(STORAGE_KEY);
  if (stored === "en" || stored === "ko") return stored;
  return navigator.language.toLowerCase().startsWith("ko") ? "ko" : "en";
}

const LangContext = createContext<{
  lang: Lang;
  setLang: (l: Lang) => void;
  t: (k: MsgKey) => string;
}>(null!);

export function LangProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(initialLang);
  const setLang = useCallback((l: Lang) => {
    localStorage.setItem(STORAGE_KEY, l);
    setLangState(l);
  }, []);
  const t = useCallback((k: MsgKey) => dicts[lang][k], [lang]);
  return (
    <LangContext.Provider value={{ lang, setLang, t }}>
      {children}
    </LangContext.Provider>
  );
}

export function useLang() {
  return useContext(LangContext);
}

/** EN/KO toggle rendered in the header and on the login screen. */
export function LangToggle() {
  const { lang, setLang } = useLang();
  return (
    <span className="inline-flex border border-line">
      {(["en", "ko"] as const).map((l) => (
        <button
          key={l}
          onClick={() => setLang(l)}
          className={`microlabel cursor-pointer px-2 py-1 transition-colors ${
            lang === l ? "bg-amber/10 text-amber!" : "hover:text-ink"
          }`}
          aria-pressed={lang === l}
        >
          {l}
        </button>
      ))}
    </span>
  );
}
