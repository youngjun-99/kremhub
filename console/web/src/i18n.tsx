// i18n: a typed dictionary, a context, and a toggle. Astryx's own strings follow along.
// Language defaults to the browser locale and persists in localStorage.
import { InternationalizationProvider } from "@astryxdesign/core/i18n";
import koKR from "@astryxdesign/core/locales/ko-KR.generated.js";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";

export type Lang = "en" | "ko";

const STORAGE_KEY = "kremhub_lang";

const en = {
  // login
  loginSubtitle: "Registry console",
  operatorId: "Username",
  passphrase: "Password",
  engage: "Sign in",
  authenticating: "Signing in…",
  loginFooter: "Self-hosted Docker registry",

  // forced password change
  forceTitle: "Set a new password",
  forceDesc:
    "You are using the default admin password. Choose a new one to continue.",
  currentPassword: "Current password",
  confirmPassword: "Confirm new password",
  passwordMismatch: "The new passwords don't match",
  setPasswordContinue: "Change password and continue",

  // app chrome
  registryOnline: "Registry online",
  tabRepositories: "Repositories",
  tabSecrets: "Secrets",
  tabPolicies: "Policies",
  tabOperations: "Operations",
  tabScans: "Scans",
  tabOperators: "Operators",
  tabSessions: "Sessions",
  signOut: "Sign out",
  registryUnreachable: "Registry unreachable",
  tempPasswordBanner: "You are on a temporary password.",
  changeItNow: "Change it now",
  footer: "Docker registry with a built-in console",

  // account modal
  accountTitle: "My account",
  accountInfoTab: "Profile",
  accountPasswordTab: "Password",
  edit: "Edit",
  cancel: "Cancel",
  saving: "Saving…",

  // shared
  copy: "Copy",
  copied: "Copied",
  confirm: "Confirm",
  close: "Close",
  loading: "Loading…",
  delete: "Delete",
  ops: "Actions",
  created: "Created",
  role: "Role",

  // secrets
  secretsTitle: "Secrets",
  secretsDesc:
    "docker login accounts for CI and deploy hosts. Kremhub generates each password and shows it once.",
  issueSecret: "Issue secret",
  secretsEmpty: "No secrets yet. Issue one so CI can run docker login.",
  account: "Account",
  access: "Access",
  description: "Description",
  lastUsed: "Last used",
  pullPush: "pull+push",
  pullOnly: "pull",
  disabled: "Disabled",
  rotate: "Rotate",
  rotateWarn: "The current secret stops working as soon as you rotate it.",
  issueModalTitle: "Issue secret",
  accountId: "Account id",
  accountIdHint: "The name docker login -u uses, for example github-action",
  descriptionPlaceholder: "CI push for my repositories",
  accessLabel: "Access",
  accessHint:
    "Pull is always allowed. Choose where this secret may push (upload and delete).",
  pushScopeLabel: "Push access",
  pullScopeLabel: "Pull access",
  pushScopeNone: "No repositories",
  pushScopeNoneHint: "Pull only. Uploads and deletes are blocked.",
  pushScopeAll: "All repositories",
  pushScopeAllHint: "Can push to every repository, including ones created later",
  pushScopeSelected: "Selected repositories",
  pushScopeSelectedHint: "Can push only to the repositories listed below",
  allowedRepositories: "Allowed repositories",
  repositoryNamePlaceholder: "Org/team/image",
  repositoryNameHint:
    "Press Enter or a comma to add. Names of repositories that don't exist yet are allowed.",
  addRepository: "Add",
  removeRepository: "Remove repository",
  selectedRepositoriesRequired:
    "Add at least one repository for selected access.",
  pushNone: "push none",
  pushAll: "push all",
  pushSelected: "push selected",
  editAccess: "Edit access",
  editAccessTitle: "Edit push access",
  saveAccess: "Save access",
  generating: "Generating…",
  generateSecret: "Generate secret",
  secretIssued: "Secret issued",
  shownOnce: "Shown once. Save it now; the server keeps only a hash.",
  dockerLogin: "docker login",
  githubActions: "GitHub Actions",
  storedItClose: "I've saved it",
  expiresAt: "Expires at",
  expiry: "Expiry",
  expiryHint: "Leave blank for no expiry. Times use your local timezone.",
  neverExpires: "No expiry",
  expired: "Expired",
  expiresSoon: "Expires soon",
  active: "Active",
  rotateExpiryHint:
    "Choose a future expiry, or leave it blank to keep no expiry. To remove an existing expiry, use Edit access first.",

  // repositories
  reposTitle: "Repositories",
  reposDesc: "Every image in this registry, grouped by the first part of its name",
  reposEmpty: "The registry is empty. Push an image and it shows up here.",
  repository: "Repository",
  repositories: "Repositories",
  tag: "Tag",
  digest: "Digest",
  size: "Size",
  platform: "Platform",
  built: "Built",
  ref: "Ref",
  deleteTagWarn:
    "Deletes this image digest, and with it every tag that points at it. This cannot be undone.",
  deleteRepo: "Delete repository",
  deleteRepoWarn:
    "Removes every tag and manifest reference in this repository. Blob data is reclaimed at the next garbage collection. This cannot be undone.",

  // operators
  operatorsTitle: "Operators",
  operatorsDesc:
    "Accounts that sign in to this console. They are separate from registry secrets.",
  addOperator: "Add operator",
  operatorsEmpty: "No operators",
  operator: "Operator",
  displayName: "Display name",
  passwordChanged: "Password changed",
  you: "You",
  tempPassword: "Temp password",
  deleteOperatorWarn: "Deletes the account and signs out every session it has.",
  addOperatorTitle: "Add operator",
  passphraseHint:
    "12 or more characters with upper and lower case, a number and a symbol. You choose it; it is not generated.",
  creating: "Creating…",
  createOperator: "Create operator",
  myAccount: "My account",
  save: "Save",
  accountUpdatedOk: "Saved",
  myPassphrase: "My password",
  passwordChangedOk: "Password changed. Your other sessions were signed out.",
  current: "Current",
  newPassword: "New password",
  minChars: "12 or more characters with upper and lower case, a number and a symbol",
  changePassphrase: "Change password",

  // logs
  tabLogs: "Logs",
  logsTitle: "Logs",
  logsDesc: "Registry pulls and pushes, and every change made in the console",
  logsEmpty: "No log entries match.",
  refresh: "Refresh",
  filterLogs: "Filter…",
  allOutcomes: "All outcomes",
  colTime: "Time",
  colSource: "Source",
  colActor: "Actor",
  colAction: "Action",
  colImage: "Target",

  // settings
  tabSettings: "Settings",
  settingsTitle: "Settings",
  settingsDesc: "Console accounts, sessions and housekeeping",
  subUsers: "Operators",
  subRobots: "Robots",
  subSession: "Session",
  subMaintenance: "Maintenance",
  sessionSection: "Session",
  sessionTtl: "Session timeout (minutes)",
  sessionTtlHint:
    "Signs you out after this much inactivity. Activity keeps extending it.",
  maintenanceSection: "Maintenance",
  logRetention: "Log retention (days)",
  logRetentionHint:
    "Audit log entries older than this are deleted automatically.",
  repoMaxImages: "Max images per repository (0 = unlimited)",
  repoMaxImagesHint:
    "When a repository goes over the limit, Kremhub deletes its oldest images. The image latest points at is kept, and per-repository limits win.",
  imageLimit: "Image limit",
  useDefault: "Use default",
  defaultWord: "Default",
  unlimited: "Unlimited",
  cleanupNow: "Run cleanup now",
  cleanupDone: "Cleanup finished. Images deleted:",

  // robots
  robotsTitle: "Robot accounts",
  robotsDesc: "Registry-only credentials for CI, with pull and push limited per repository",
  robotsEmpty: "No robot accounts",
  createRobot: "Create robot",
  robotTokenTitle: "Robot token",
  robotTokenOnce: "Shown once. Save it now; Kremhub keeps only a hash.",
  revokeRobotWarn: "Revokes this robot account right away. Anything using its token stops working.",

  // policies and operations
  policiesTitle: "Tag immutability",
  policiesDesc: "Protect matching tags from being overwritten or deleted",
  addRule: "Add rule",
  createRule: "Create immutability rule",
  editRule: "Edit immutability rule",
  repositoryGlob: "Repository glob",
  repositoryGlobHint: "Path glob matched against the complete repository name.",
  tagGlob: "Tag glob",
  tagGlobHint:
    "Both repository and tag patterns must match for protection to apply.",
  updated: "Updated",
  globSemanticsTitle: "How globs match",
  globSemantics:
    "*, ?, and character classes match within one path segment. ** must be a complete segment and recursively matches zero or more segments; production/** includes production and all nested repositories.",
  immutabilityProtection:
    "Matching existing tags cannot be overwritten or deleted. Digests referenced by them, repository deletion, and retention cleanup are also protected.",
  rulesEmpty:
    "No immutability rules. Any existing tag can be overwritten or deleted.",
  deleteRuleWarn:
    "Removes this protection. Matching tags can be changed right away.",
  trustedIpTitle: "Push without a password",
  trustedIpDesc:
    "Clients at these addresses can docker push and pull without docker login",
  trustedIpWarn:
    "Anyone at a listed address can push to and pull from every repository. Deleting images still requires an account.",
  trustedIpAdd: "Add IP",
  trustedIpAddress: "IP address or CIDR",
  trustedIpAddressHint: "One address (203.0.113.10) or a network (10.0.0.0/24).",
  trustedIpDescriptionPlaceholder: "Office build server",
  trustedIpEmpty: "No addresses. Every push requires docker login.",
  trustedIpDeleteWarn: "Clients at this address need docker login again right away.",
  trustedIpCurrent: "Your current IP, as the console sees it:",
  trustedIpUnknown:
    "Your IP can't be verified. If a reverse proxy is in front, set KREMHUB_TRUSTED_PROXIES to its address.",
  retentionTitle: "Tag retention",
  retentionDesc:
    "Untag old pushes automatically, then remove manifests that stay untagged",
  addRetentionRule: "Add retention rule",
  createRetentionRule: "Create retention rule",
  editRetentionRule: "Edit retention rule",
  retentionRepositoryHint: "Exact repository name. One retention rule per repository.",
  retentionKeepCount: "Keep recent tags",
  retentionKeepCountHint: "Keep this many tags by observed push time. 0 disables tag-count cleanup.",
  retentionPreserveRegex: "Permanent tag regex",
  retentionPreserveRegexHint: "Matching tags are never removed by retention. Leave blank for none.",
  retentionUntaggedDays: "Delete untagged after days",
  retentionUntaggedDaysHint: "0 disables untagged-manifest deletion.",
  retentionEditDisables: "Saving policy changes disables the rule and requires a new preview.",
  retentionSafety:
    "Rules start disabled. Run a dry-run preview before enabling. Immutability always wins, and tags whose push time predates tracking are protected.",
  retentionEmpty: "No retention rules. Nothing is deleted automatically.",
  retentionPreview: "Dry run",
  retentionEnable: "Enable",
  retentionDisable: "Disable",
  retentionRun: "Run now",
  retentionRunWarn: "Deletes every unprotected candidate shown by the latest policy preview.",
  retentionPreviewResult: "Dry-run decisions",
  retentionRunResult: "Retention result",
  retentionCandidates: "Deletion candidates",
  operationsTitle: "Operations",
  operationsDesc:
    "Storage, garbage collection, webhooks, scanning and backups",
  subStorageGc: "Storage & GC",
  subWebhooks: "Webhooks",
  subBackup: "Backup",
  storageUsage: "Storage usage",
  physicalStored: "Physical bytes stored",
  physicalStoredHint:
    "Actual regular-file bytes under the filesystem registry storage root.",
  logicalReferenced: "Logical referenced bytes",
  logicalReferencedHint:
    "Unique content digests currently referenced across the registry.",
  repositoryLogical: "Logical referenced bytes (repository)",
  noUsage: "No repository usage",
  usageDedupNote:
    "Registry-wide logical bytes deduplicate globally. Each repository subtotal deduplicates internally, but content shared across repositories appears in each subtotal. Physical bytes are authoritative on disk.",
  repositoryQuotas: "Repository quotas",
  repositoryQuotasHint:
    "Repositories are unlimited by default. Setting a limit inventories current referenced content and rejects later blob commits that would exceed it.",
  quotaRepositoryHint:
    "Exact repository name. Reusing a name updates its limit and baseline.",
  quotaLimitMiB: "Limit (MiB)",
  setQuota: "Set quota",
  quotaUsage: "Used + committing",
  quotaLimit: "Limit",
  quotaAvailable: "Available",
  removeQuota: "Remove limit",
  removeQuotaWarn:
    "Stops enforcing the quota. This repository becomes unlimited right away.",
  noRepositoryQuotas: "No quotas. Every repository is unlimited.",
  runGc: "Run garbage collection",
  runGcHint:
    "Dry run reports candidates. Destructive mode permanently deletes unreferenced blobs and applies an upload safety window.",
  runDryGc: "Run dry-run GC",
  runDestructiveGc: "Run destructive GC",
  destructiveGc: "Destructive garbage collection",
  destructiveGcWarn:
    "This permanently deletes unreferenced blobs. Stop registry writes for the strongest safety guarantee. This action is never confirmed automatically.",
  typeToConfirm: "Type the exact confirmation",
  starting: "Starting…",
  gcSchedule: "Garbage collection schedule",
  gcScheduleHint:
    "Frees the data of deleted tags. A scheduled run waits until nothing was pushed for an hour.",
  enabled: "Enabled",
  disable: "Disable",
  enable: "Enable",
  dryRun: "Dry run",
  destructive: "Destructive",
  intervalMinutes: "Interval (minutes)",
  uploadSafetyWindow: "Upload safety window",
  destructiveScheduleWarn:
    "An enabled destructive schedule permanently deletes unreferenced blobs. Explicit confirmation is required each time you save this mode.",
  gcHistory: "GC run history",
  status: "Status",
  statusQueued: "Queued",
  statusRunning: "Running",
  statusSucceeded: "Succeeded",
  statusFailed: "Failed",
  statusRejected: "Rejected",
  statusRetrying: "Retrying",
  statusDelivered: "Delivered",
  mode: "Mode",
  started: "Started",
  finished: "Finished",
  details: "Details",
  viewDetails: "View details",
  hideDetails: "Hide details",
  noGcRuns: "No garbage collection runs yet.",
  loadMore: "Load more",
  webhooksTitle: "Webhooks",
  webhooksDesc:
    "Signed outbound notifications for registry and operations events",
  addWebhook: "Add webhook",
  webhooksEmpty: "No webhook endpoints yet.",
  createWebhook: "Create webhook",
  editWebhook: "Edit webhook",
  name: "Name",
  timeoutSeconds: "Timeout (seconds)",
  webhookUrl: "Endpoint URL",
  events: "Events",
  event: "Event",
  event_push: "push",
  event_delete: "delete",
  event_retention: "Retention",
  event_gc: "GC",
  event_scan: "scan",
  privateAllowed: "Private network allowed",
  ssrfWarningTitle: "Private network access",
  ssrfWarning:
    "Private-network access lets this server connect to loopback, link-local, private, and otherwise non-public addresses. Enable only for a specific trusted internal receiver.",
  signingSecret: "Webhook signing secret",
  webhookSecretOnce:
    "Shown once. Save it now; the console cannot show it again.",
  deliveries: "Deliveries",
  deliveryHistory: "Delivery history",
  attempts: "Attempts",
  responseCode: "HTTP code",
  lastError: "Last error",
  nextAttempt: "Next attempt",
  delivered: "Delivered",
  noDeliveries: "No deliveries for this endpoint yet.",
  rotateWebhookWarn:
    "Replaces the signing secret now. The old secret can no longer verify deliveries.",
  deleteWebhookWarn: "Deletes this endpoint and its delivery history.",
  scanningTitle: "Trivy scanning",
  scanningDesc:
    "Vulnerability scans and CycloneDX SBOMs. Scans never block pulls or pushes.",
  trivyReady: "Trivy is available",
  trivyUnavailable: "Trivy is unavailable",
  configured: "Configured",
  notConfigured: "Not configured",
  tlsInsecure: "TLS verification disabled",
  tlsVerified: "TLS verification enabled",
  trivyReadyHint:
    "The operator-configured Trivy path and registry target are ready.",
  trivyUnavailableHint:
    "Configure both KREMHUB_TRIVY_PATH and KREMHUB_SCAN_REGISTRY on the server. Kremhub never downloads a scanner at runtime.",
  scanSettings: "Scan settings",
  scanOnPush: "Scan on push",
  gcScheduleEnabled: "Run on schedule",
  allowPrivate: "Allow private network targets",
  scanTimeout: "Scan timeout (seconds)",
  scanNonBlocking:
    "Scanning never blocks image pulls or pushes. Maximum concurrency is 2.",
  manualScan: "Manual scan",
  reference: "Reference",
  startScan: "Start scan",
  manualScanUnavailable:
    "Manual scanning is disabled until Trivy and the scan registry are configured.",
  scanHistory: "Scan history",
  filterRepository: "Filter by exact repository",
  filter: "Filter",
  severityCounts: "Findings",
  noScans: "No scans yet.",
  scanDetails: "Scan details",
  rawReport: "Raw Trivy JSON report",
  cycloneSbom: "CycloneDX SBOM",
  download: "Download",
  notAvailable: "Not available",
  backupTitle: "Offline backup and restore",
  backupDesc:
    "A command-line procedure, run by an operator, for a verified copy of registry storage and metadata that you can restore.",
  offlineOnly: "Offline only",
  offlineOnlyHint:
    "The console has no backup button on purpose. Run these commands on the registry host while writes are stopped.",
  stopWrites: "Stop registry writes",
  stopWritesHint:
    "Keep the registry stopped until both database and blob operations are complete.",
  createBackup: "Create a staged backup",
  verifyBackup: "Verify checksums and sizes",
  restoreBackup: "Restore only after verification",
  restoreWarn:
    "Restore is destructive and requires the literal RESTORE confirmation. Timestamped pre-restore paths are retained for rollback.",
  operationsDocs: "Operations guide",

  // sessions
  sessionsTitle: "Sessions",
  sessionsDesc:
    "Where you are signed in. Revoke any session you don't recognize.",
  sessionsEmpty: "No active sessions",
  session: "Session",
  agent: "Agent",
  opened: "Opened",
  lastSeen: "Last seen",
  expires: "Expires",
  thisOne: "This session",
  revoke: "Revoke",
  loginTitle: "Sign in to the console",
  copyFailed: "Copy failed",
  skipToContent: "Skip to content",
  themeToDark: "Switch to dark theme",
  themeToLight: "Switch to light theme",
  language: "Language",
  deleteSecretWarn: "Deletes this secret. Anything that logs in with it will fail.",
  revokeSessionWarn: "Signs this session out right away.",
  noTags: "This repository has no tags.",
  pushFirstImage: "Push an image with",
  copyRefLabel: "Copy repository:tag",
  colOutcome: "Result",
  colIp: "IP",
  from: "From",
  to: "To",
  resetFilters: "Reset",
  applyFilters: "Apply filters",
  outcomeSuccess: "Success",
  outcomeFailure: "Failure",
  outcomeDenied: "Denied",
  sevCritical: "Critical",
  sevHigh: "High",
  sevMedium: "Medium",
  sevLow: "Low",
  sevUnknown: "Unknown",
  folderToggle: "Show or hide",

  // navigation and shell
  repositoryListHint: "Separate names with commas. Repositories that don't exist yet are allowed.",
  storageDesc: "What the registry holds, per-repository limits and garbage collection",
  maintenanceDesc: "Limits that keep the registry and its log tidy",
  cleanupHint: "Applies the image limits and log retention now instead of waiting for the next automatic run.",
  retentionNoDecisions: "Nothing matched. No tag or manifest would be removed.",
  deleteRetentionWarn: "Deletes this rule. Its repository is no longer cleaned up automatically.",
  navRegistry: "Registry",
  navAccess: "Access",
  navProtection: "Protection",
  navOperations: "Operations",
  navConsole: "Console",
  navImmutability: "Tag immutability",
  navRetention: "Tag retention",
  navTrustedIps: "Push without a password",
  findRepository: "Find a repository",
  noRepositoryMatch: "No repository matches.",
  allRepositories: "All repositories",
  pullImage: "Pull",
  moreActions: "More actions",
  floorTitle: "Where the space goes",
  floorOther: "Other repositories",
  loginLead: "Every container image, on one table",
  loginLeadDesc: "A Docker registry you run yourself. Repositories, access and storage are managed from this console.",
  notNumber: "Enter a whole number in range",

  // elements
  tagCount: "Tags",
  tileLegend: "The number in the corner is how many tags a repository has.",
  ungrouped: "No group",
  neighbours: "repositories",
  clearSearch: "Clear search",

  // single sign-on
  ssoSignIn: "Continue with {name}",
  ssoOr: "or use a console password",
  ssoUnavailable: "The sign-in service did not answer. Try again shortly, or use a password.",
  ssoExpired: "The sign-in took too long or was started in another window. Try again.",
  ssoFailed: "The sign-in could not be verified. Try again, and check the server log if it keeps failing.",
  ssoDenied: "This account has no access to the console. Ask an administrator to add you to a group.",
  ssoUsernameTaken:
    "A console account already uses this username. Sign in with its password, then connect single sign-on under My account.",
  ssoIdentityTaken: "That sign-in account is already connected to another console account.",
  ssoLinked: "Single sign-on is connected. You can use it from the next sign-in.",
  ssoTab: "Single sign-on",
  ssoConnectedDesc: "Connected. You can sign in without a console password.",
  ssoNotConnectedDesc: "Connect your account to sign in without a console password. Your role stays the same.",
  ssoOnlyDesc: "This account was created by single sign-on. Its role follows your groups there.",
  ssoConnect: "Connect",
  ssoDisconnect: "Disconnect",
  ssoRoleHint: "Set by single sign-on groups",
};

const ko: typeof en = {
  // login
  loginSubtitle: "레지스트리 콘솔",
  operatorId: "아이디",
  passphrase: "비밀번호",
  engage: "로그인",
  authenticating: "로그인 중…",
  loginFooter: "셀프호스팅 Docker 레지스트리",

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
  tempPasswordBanner: "임시 비밀번호를 쓰고 있습니다.",
  changeItNow: "지금 변경하기",
  footer: "콘솔이 내장된 Docker 레지스트리",

  // account modal
  accountTitle: "내 계정",
  accountInfoTab: "정보",
  accountPasswordTab: "비밀번호",
  edit: "수정",
  cancel: "취소",
  saving: "저장 중…",

  // shared
  copy: "복사",
  copied: "복사됨",
  confirm: "확인",
  close: "닫기",
  loading: "불러오는 중…",
  delete: "삭제",
  ops: "작업",
  created: "생성",
  role: "역할",

  // secrets
  secretsTitle: "시크릿",
  secretsDesc:
    "CI와 배포 호스트가 docker login에 쓰는 계정입니다. 비밀번호는 Kremhub가 만들고 한 번만 보여 줍니다.",
  issueSecret: "시크릿 발급",
  secretsEmpty: "발급한 시크릿이 없습니다. 시크릿을 발급해야 CI가 docker login을 할 수 있습니다.",
  account: "계정",
  access: "권한",
  description: "설명",
  lastUsed: "마지막 사용",
  pullPush: "pull+push",
  pullOnly: "pull",
  disabled: "비활성",
  rotate: "재발급",
  rotateWarn: "재발급하면 지금 쓰는 시크릿은 바로 쓸 수 없게 됩니다.",
  issueModalTitle: "시크릿 발급",
  accountId: "계정 id",
  accountIdHint: "docker login -u에 쓸 이름입니다. 예: github-action",
  descriptionPlaceholder: "저장소 CI push용",
  accessLabel: "권한",
  accessHint:
    "pull은 항상 허용됩니다. push(업로드와 삭제)할 저장소 범위를 고르세요.",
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
  editAccess: "권한 수정",
  editAccessTitle: "push 권한 수정",
  saveAccess: "권한 저장",
  generating: "생성 중…",
  generateSecret: "시크릿 생성",
  secretIssued: "시크릿 발급됨",
  shownOnce:
    "지금 한 번만 보여 줍니다. 바로 보관하세요. 서버에는 해시만 남습니다.",
  dockerLogin: "docker login",
  githubActions: "GitHub Actions",
  storedItClose: "보관했습니다",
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
  reposDesc: "이 레지스트리의 모든 이미지를 이름 앞부분으로 묶어 보여 줍니다",
  reposEmpty: "레지스트리가 비어 있습니다. 이미지를 push하면 여기에 나타납니다.",
  repository: "저장소",
  repositories: "저장소",
  tag: "태그",
  digest: "다이제스트",
  size: "크기",
  platform: "플랫폼",
  built: "빌드",
  ref: "참조",
  deleteTagWarn:
    "이 이미지 다이제스트를 삭제합니다. 같은 이미지를 가리키는 태그도 모두 사라지며 되돌릴 수 없습니다.",
  deleteRepo: "저장소 삭제",
  deleteRepoWarn:
    "이 저장소의 모든 태그와 매니페스트 참조를 삭제합니다. blob 데이터는 다음 가비지 컬렉션 때 정리됩니다. 되돌릴 수 없습니다.",

  // operators
  operatorsTitle: "운영자",
  operatorsDesc: "이 콘솔에 로그인하는 계정입니다. 레지스트리 시크릿과는 별개입니다.",
  addOperator: "운영자 추가",
  operatorsEmpty: "운영자가 없습니다",
  operator: "운영자",
  displayName: "표시 이름",
  passwordChanged: "비밀번호 변경",
  you: "나",
  tempPassword: "임시 비밀번호",
  deleteOperatorWarn: "계정을 삭제하고 이 계정의 세션을 모두 로그아웃합니다.",
  addOperatorTitle: "운영자 추가",
  passphraseHint:
    "대문자, 소문자, 숫자, 기호를 섞어 12자 이상으로 정하세요. 시크릿과 달리 자동으로 만들지 않습니다.",
  creating: "생성 중…",
  createOperator: "운영자 생성",
  myAccount: "내 계정",
  save: "저장",
  accountUpdatedOk: "저장했습니다",
  myPassphrase: "내 비밀번호",
  passwordChangedOk: "비밀번호를 바꿨습니다. 다른 세션은 로그아웃되었습니다.",
  current: "현재",
  newPassword: "새 비밀번호",
  minChars: "대문자, 소문자, 숫자, 기호를 섞어 12자 이상",
  changePassphrase: "비밀번호 변경",

  // logs
  tabLogs: "로그",
  logsTitle: "로그",
  logsDesc: "레지스트리 pull과 push, 콘솔에서 바꾼 모든 기록",
  logsEmpty: "조건에 맞는 로그가 없습니다.",
  refresh: "새로고침",
  filterLogs: "필터…",
  allOutcomes: "모든 결과",
  colTime: "시각",
  colSource: "출처",
  colActor: "계정",
  colAction: "동작",
  colImage: "대상",

  // settings
  tabSettings: "설정",
  settingsTitle: "설정",
  settingsDesc: "콘솔 계정, 세션, 정리 작업",
  subUsers: "운영자",
  subRobots: "로봇",
  subSession: "세션",
  subMaintenance: "유지보수",
  sessionSection: "세션",
  sessionTtl: "세션 만료 (분)",
  sessionTtlHint:
    "이 시간 동안 활동이 없으면 로그아웃됩니다. 활동하면 계속 연장됩니다.",
  maintenanceSection: "유지보수",
  logRetention: "로그 보관기간 (일)",
  logRetentionHint: "이 기간이 지난 감사 로그는 자동으로 삭제됩니다.",
  repoMaxImages: "저장소당 최대 이미지 수 (0 = 무제한)",
  repoMaxImagesHint:
    "저장소가 한도를 넘으면 오래된 이미지부터 자동으로 삭제합니다. latest가 가리키는 이미지는 남기며, 저장소별 설정이 우선합니다.",
  imageLimit: "이미지 한도",
  useDefault: "기본값 사용",
  defaultWord: "기본값",
  unlimited: "무제한",
  cleanupNow: "지금 정리 실행",
  cleanupDone: "정리를 마쳤습니다. 삭제한 이미지:",

  // robots
  robotsTitle: "로봇 계정",
  robotsDesc: "저장소별로 pull과 push 범위를 정하는 CI 전용 레지스트리 계정",
  robotsEmpty: "로봇 계정이 없습니다",
  createRobot: "로봇 생성",
  robotTokenTitle: "로봇 토큰",
  robotTokenOnce: "지금 한 번만 보여 줍니다. 바로 보관하세요. 서버에는 해시만 남습니다.",
  revokeRobotWarn: "이 로봇 계정을 바로 폐기합니다. 이 토큰을 쓰는 곳은 모두 실패합니다.",

  // policies and operations
  policiesTitle: "태그 불변성",
  policiesDesc:
    "저장소와 태그 패턴에 맞는 이미지를 덮어쓰기와 삭제로부터 보호합니다",
  addRule: "규칙 추가",
  createRule: "불변성 규칙 생성",
  editRule: "불변성 규칙 수정",
  repositoryGlob: "저장소 glob",
  repositoryGlobHint: "전체 저장소 이름에 적용되는 경로 glob입니다.",
  tagGlob: "태그 glob",
  tagGlobHint: "저장소와 태그 패턴이 모두 일치해야 보호가 적용됩니다.",
  updated: "수정",
  globSemanticsTitle: "glob 매칭 방식",
  globSemantics:
    "*, ?, 문자 클래스는 한 경로 구간 안에서 일치합니다. **는 반드시 독립된 구간이어야 하며 0개 이상의 구간과 재귀적으로 일치합니다. production/**는 production과 모든 하위 저장소를 포함합니다.",
  immutabilityProtection:
    "일치하는 기존 태그는 덮어쓰거나 삭제할 수 없습니다. 그 태그가 가리키는 다이제스트도 저장소 삭제와 리텐션 정리에서 보호됩니다.",
  rulesEmpty:
    "불변성 규칙이 없습니다. 기존 태그를 덮어쓰거나 삭제할 수 있습니다.",
  deleteRuleWarn:
    "이 보호 규칙을 지우면 일치하는 태그를 바로 바꿀 수 있게 됩니다.",
  trustedIpTitle: "비밀번호 없이 푸시",
  trustedIpDesc: "등록한 IP에서는 docker login 없이 push와 pull을 할 수 있습니다",
  trustedIpWarn:
    "등록한 IP에서는 누구나 모든 저장소에 push와 pull을 할 수 있습니다. 이미지 삭제에는 계속 계정이 필요합니다.",
  trustedIpAdd: "IP 추가",
  trustedIpAddress: "IP 주소 또는 CIDR",
  trustedIpAddressHint: "주소 하나(203.0.113.10) 또는 대역(10.0.0.0/24)을 입력하세요.",
  trustedIpDescriptionPlaceholder: "사무실 빌드 서버",
  trustedIpEmpty: "등록한 IP가 없습니다. 모든 push에 docker login이 필요합니다.",
  trustedIpDeleteWarn: "이 IP에서는 바로 다시 docker login이 필요해집니다.",
  trustedIpCurrent: "콘솔에서 확인한 현재 내 IP:",
  trustedIpUnknown:
    "현재 IP를 확인할 수 없습니다. 리버스 프록시 뒤에 있다면 KREMHUB_TRUSTED_PROXIES에 프록시 주소를 지정하세요.",
  retentionTitle: "태그 리텐션",
  retentionDesc:
    "오래된 push 태그를 자동으로 떼고, 태그 없이 남은 manifest를 삭제합니다",
  addRetentionRule: "리텐션 규칙 추가",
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
  retentionEmpty: "리텐션 규칙이 없습니다. 자동으로 삭제되는 것은 없습니다.",
  retentionPreview: "드라이런",
  retentionEnable: "활성화",
  retentionDisable: "비활성화",
  retentionRun: "지금 실행",
  retentionRunWarn: "최신 정책 드라이런에서 보호되지 않은 모든 후보를 삭제합니다.",
  retentionPreviewResult: "드라이런 판정",
  retentionRunResult: "리텐션 결과",
  retentionCandidates: "삭제 후보",
  operationsTitle: "운영",
  operationsDesc: "스토리지, 가비지 컬렉션, 웹훅, 스캔, 백업",
  subStorageGc: "스토리지 & GC",
  subWebhooks: "웹훅",
  subBackup: "백업",
  storageUsage: "스토리지 사용량",
  physicalStored: "물리 저장 바이트",
  physicalStoredHint:
    "파일시스템 레지스트리 저장 루트에 실제로 저장된 일반 파일의 크기입니다.",
  logicalReferenced: "논리 참조 바이트",
  logicalReferencedHint:
    "레지스트리 전체에서 현재 참조 중인 고유 콘텐츠 다이제스트 크기입니다.",
  repositoryLogical: "논리 참조 바이트 (저장소)",
  noUsage: "저장소 사용량이 없습니다.",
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
  removeQuota: "한도 해제",
  removeQuotaWarn:
    "쿼터 적용을 멈춥니다. 이 저장소는 바로 무제한이 됩니다.",
  noRepositoryQuotas:
    "설정한 쿼터가 없습니다. 모든 저장소가 무제한입니다.",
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
    "삭제된 태그의 데이터를 정리합니다. 예약 실행은 한 시간 동안 push가 없을 때 시작합니다.",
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
  noGcRuns: "가비지 컬렉션 실행 기록이 없습니다.",
  loadMore: "더 보기",
  webhooksTitle: "웹훅",
  webhooksDesc: "레지스트리와 운영 이벤트를 서명하여 외부로 알립니다",
  addWebhook: "웹훅 추가",
  webhooksEmpty: "등록한 웹훅 엔드포인트가 없습니다.",
  createWebhook: "웹훅 생성",
  editWebhook: "웹훅 수정",
  name: "이름",
  timeoutSeconds: "제한 시간 (초)",
  webhookUrl: "엔드포인트 URL",
  events: "이벤트",
  event: "이벤트",
  event_push: "push",
  event_delete: "삭제",
  event_retention: "리텐션 정리",
  event_gc: "GC",
  event_scan: "스캔",
  privateAllowed: "사설 네트워크 허용",
  ssrfWarningTitle: "사설 네트워크 접근",
  ssrfWarning:
    "사설 네트워크 접근을 켜면 서버가 루프백, 링크 로컬, 사설 및 비공개 주소에 연결할 수 있습니다. 신뢰하는 특정 내부 수신자에만 사용하세요.",
  signingSecret: "웹훅 서명 시크릿",
  webhookSecretOnce:
    "지금 한 번만 보여 줍니다. 바로 보관하세요. 콘솔에서 다시 볼 수 없습니다.",
  deliveries: "전송 기록",
  deliveryHistory: "전송 기록",
  attempts: "시도",
  responseCode: "HTTP 코드",
  lastError: "마지막 오류",
  nextAttempt: "다음 시도",
  delivered: "전송 완료",
  noDeliveries: "이 엔드포인트의 전송 기록이 없습니다.",
  rotateWebhookWarn:
    "서명 시크릿을 바로 교체합니다. 기존 시크릿으로는 이후 전송을 검증할 수 없습니다.",
  deleteWebhookWarn: "이 엔드포인트와 전송 기록을 삭제합니다.",
  scanningTitle: "Trivy 스캔",
  scanningDesc:
    "취약점 스캔과 CycloneDX SBOM. 스캔은 pull과 push를 막지 않습니다.",
  trivyReady: "Trivy 사용 가능",
  trivyUnavailable: "Trivy 사용 불가",
  configured: "설정됨",
  notConfigured: "미설정",
  tlsInsecure: "TLS 검증 꺼짐",
  tlsVerified: "TLS 검증 켜짐",
  trivyReadyHint:
    "운영자가 지정한 Trivy 경로와 레지스트리 대상이 준비되었습니다.",
  trivyUnavailableHint:
    "서버에 KREMHUB_TRIVY_PATH와 KREMHUB_SCAN_REGISTRY를 모두 설정하세요. Kremhub는 실행 중 스캐너를 내려받지 않습니다.",
  scanSettings: "스캔 설정",
  scanOnPush: "push할 때 스캔",
  gcScheduleEnabled: "일정대로 실행",
  allowPrivate: "사설 네트워크 대상 허용",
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
  severityCounts: "발견 항목",
  noScans: "스캔 기록이 없습니다.",
  scanDetails: "스캔 상세",
  rawReport: "Trivy 원본 JSON 보고서",
  cycloneSbom: "CycloneDX SBOM",
  download: "다운로드",
  notAvailable: "사용할 수 없음",
  backupTitle: "오프라인 백업과 복원",
  backupDesc:
    "레지스트리 스토리지와 메타데이터를 검증 가능한 형태로 보관하고 복구하는 운영자 CLI 절차입니다.",
  offlineOnly: "오프라인 전용",
  offlineOnlyHint:
    "콘솔에는 일부러 백업 버튼을 두지 않았습니다. 레지스트리 쓰기를 멈춘 뒤 호스트에서 아래 명령을 실행하세요.",
  stopWrites: "레지스트리 쓰기 중지",
  stopWritesHint:
    "데이터베이스와 blob 작업이 모두 끝날 때까지 레지스트리를 중지 상태로 유지하세요.",
  createBackup: "단계적 백업 생성",
  verifyBackup: "체크섬과 크기 검증",
  restoreBackup: "검증 후에만 복원",
  restoreWarn:
    "복원은 파괴적이며 RESTORE 확인 문구가 필요합니다. 롤백을 위한 타임스탬프 pre-restore 경로가 보존됩니다.",
  operationsDocs: "운영 가이드",

  // sessions
  sessionsTitle: "세션",
  sessionsDesc: "지금 로그인된 곳입니다. 모르는 세션은 폐기하세요.",
  sessionsEmpty: "활성 세션이 없습니다",
  session: "세션",
  agent: "브라우저",
  opened: "시작",
  lastSeen: "마지막 활동",
  expires: "만료",
  thisOne: "현재 세션",
  revoke: "폐기",
  loginTitle: "콘솔 로그인",
  copyFailed: "복사 실패",
  skipToContent: "본문으로 건너뛰기",
  themeToDark: "어두운 테마로 전환",
  themeToLight: "밝은 테마로 전환",
  language: "언어",
  deleteSecretWarn: "이 시크릿을 삭제합니다. 이 시크릿으로 로그인하던 곳은 모두 실패합니다.",
  revokeSessionWarn: "이 세션을 바로 로그아웃합니다.",
  noTags: "이 저장소에는 태그가 없습니다.",
  pushFirstImage: "이미지를 push하려면",
  copyRefLabel: "저장소:태그 복사",
  colOutcome: "결과",
  colIp: "IP",
  from: "시작",
  to: "끝",
  resetFilters: "초기화",
  applyFilters: "필터 적용",
  outcomeSuccess: "성공",
  outcomeFailure: "실패",
  outcomeDenied: "거부",
  sevCritical: "치명",
  sevHigh: "높음",
  sevMedium: "중간",
  sevLow: "낮음",
  sevUnknown: "미분류",
  folderToggle: "펼치기/접기",

  // navigation and shell
  repositoryListHint: "이름을 쉼표로 구분하세요. 아직 없는 저장소도 넣을 수 있습니다.",
  storageDesc: "레지스트리가 쓰는 공간과 저장소별 한도, 가비지 컬렉션",
  maintenanceDesc: "레지스트리와 로그가 넘치지 않게 하는 한도",
  cleanupHint: "다음 자동 실행을 기다리지 않고 이미지 한도와 로그 보관 기간을 지금 적용합니다.",
  retentionNoDecisions: "해당하는 항목이 없습니다. 지워질 태그나 매니페스트가 없습니다.",
  deleteRetentionWarn: "이 규칙을 삭제합니다. 저장소를 더 이상 자동으로 정리하지 않습니다.",
  navRegistry: "레지스트리",
  navAccess: "접근",
  navProtection: "보호",
  navOperations: "운영",
  navConsole: "콘솔",
  navImmutability: "태그 불변성",
  navRetention: "태그 리텐션",
  navTrustedIps: "비밀번호 없이 푸시",
  findRepository: "저장소 찾기",
  noRepositoryMatch: "일치하는 저장소가 없습니다.",
  allRepositories: "전체 저장소",
  pullImage: "받기",
  moreActions: "더 보기",
  floorTitle: "공간을 쓰는 저장소",
  floorOther: "그 밖의 저장소",
  loginLead: "컨테이너 이미지를 한눈에 보는 레지스트리",
  loginLeadDesc: "직접 운영하는 Docker 레지스트리입니다. 저장소와 접근 권한, 저장 공간을 이 콘솔에서 관리합니다.",
  notNumber: "범위 안의 정수를 입력하세요",

  // elements
  tagCount: "태그",
  tileLegend: "모서리의 숫자는 저장소에 있는 태그 수입니다.",
  ungrouped: "그룹 없음",
  neighbours: "저장소",
  clearSearch: "검색어 지우기",

  // single sign-on
  ssoSignIn: "{name} 계정으로 로그인",
  ssoOr: "또는 콘솔 비밀번호로 로그인",
  ssoUnavailable: "로그인 서비스가 응답하지 않습니다. 잠시 뒤 다시 시도하거나 비밀번호로 로그인하세요.",
  ssoExpired: "로그인 시간이 지났거나 다른 창에서 시작한 로그인입니다. 다시 시도하세요.",
  ssoFailed: "로그인을 확인하지 못했습니다. 다시 시도하고, 계속 실패하면 서버 로그를 확인하세요.",
  ssoDenied: "이 계정에는 콘솔 접근 권한이 없습니다. 관리자에게 그룹 추가를 요청하세요.",
  ssoUsernameTaken:
    "같은 아이디의 콘솔 계정이 이미 있습니다. 비밀번호로 로그인한 뒤 내 계정에서 통합 로그인을 연결하세요.",
  ssoIdentityTaken: "이미 다른 콘솔 계정에 연결된 로그인 계정입니다.",
  ssoLinked: "통합 로그인을 연결했습니다. 다음 로그인부터 사용할 수 있습니다.",
  ssoTab: "통합 로그인",
  ssoConnectedDesc: "연결되어 있습니다. 콘솔 비밀번호 없이 로그인할 수 있습니다.",
  ssoNotConnectedDesc: "계정을 연결하면 콘솔 비밀번호 없이 로그인할 수 있습니다. 역할은 바뀌지 않습니다.",
  ssoOnlyDesc: "통합 로그인으로 만든 계정입니다. 역할은 로그인 서비스의 그룹을 따릅니다.",
  ssoConnect: "연결",
  ssoDisconnect: "연결 해제",
  ssoRoleHint: "통합 로그인 그룹에 따라 정해집니다",
};

const dicts: Record<Lang, typeof en> = { en, ko };

export type MsgKey = keyof typeof en;

function initialLang(): Lang {
  const stored = localStorage.getItem(STORAGE_KEY) ?? localStorage.getItem("dotgan_lang");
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
  // Screen readers and the browser's hyphenation follow <html lang>.
  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);
  return (
    <LangContext.Provider value={{ lang, setLang, t }}>
      <InternationalizationProvider
        locale={lang === "ko" ? "ko-KR" : "en"}
        messages={{ "ko-KR": koKR }}
      >
        {children}
      </InternationalizationProvider>
    </LangContext.Provider>
  );
}

export function useLang() {
  return useContext(LangContext);
}

/** EN/KO toggle rendered in the rail and on the login screen. */
export function LangToggle() {
  const { lang, setLang, t } = useLang();
  return (
    <SegmentedControl
      size="sm"
      label={t("language")}
      value={lang}
      onChange={(value) => setLang(value as Lang)}
    >
      <SegmentedControlItem value="en" label="EN" />
      <SegmentedControlItem value="ko" label="KO" />
    </SegmentedControl>
  );
}
