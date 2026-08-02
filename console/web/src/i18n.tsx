// Dependency-free i18n: a typed dictionary, a context, and a toggle.
// Language defaults to the browser locale and persists in localStorage.
import { createContext, useCallback, useContext, useState, type ReactNode } from "react";

export type Lang = "en" | "ko";

const STORAGE_KEY = "dotgan_lang";

const en = {
  // login
  loginSubtitle: "registry console",
  operatorId: "operator id",
  passphrase: "passphrase",
  engage: "engage",
  authenticating: "authenticating…",
  loginFooter: "돗간 — self-hosted docker registry",

  // app chrome
  tabRepositories: "repositories",
  tabSecrets: "secrets",
  tabOperators: "operators",
  tabSessions: "sessions",
  signOut: "sign out",
  registryUnreachable: "registry unreachable",
  tempPasswordBanner: "you are on a temporary password —",
  changeItNow: "change it now",
  footer: "dotgan (돗간) — docker registry with a built-in console",

  // shared
  copy: "copy",
  copied: "copied ✓",
  confirm: "confirm",
  loading: "loading",
  delete: "delete",
  sure: "sure?",
  ops: "ops",
  created: "created",

  // secrets
  secretsTitle: "secrets",
  secretsDesc: "docker login accounts for CI and deploy hosts — passwords are generated, shown once",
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
  accessHint: "pull-only accounts cannot push or delete",
  togglePullPush: "pull + push",
  togglePullOnly: "pull only",
  generating: "generating…",
  generateSecret: "generate secret",
  secretIssued: "secret issued",
  shownOnce: "▲ shown once — store it now. the server keeps only a hash.",
  dockerLogin: "docker login",
  githubActions: "github actions",
  storedItClose: "i stored it — close",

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
  deleteTagWarn: "removes digest (all matching tags)",
  noTagsIn: "no tags in",

  // operators
  operatorsTitle: "operators",
  operatorsDesc: "console login accounts — fully separate from registry secrets",
  addOperator: "+ add operator",
  operatorsEmpty: "no operators",
  operator: "operator",
  displayName: "display name",
  passwordChanged: "password changed",
  you: "you",
  tempPassword: "temp password",
  deleteOperatorWarn: "revokes their sessions too",
  addOperatorTitle: "add operator",
  passphraseHint: "chosen by you, min 8 chars — unlike registry secrets, not generated",
  creating: "creating…",
  createOperator: "create operator",
  myAccount: "my account",
  save: "save",
  accountUpdatedOk: "✓ updated",
  myPassphrase: "my passphrase",
  passwordChangedOk: "✓ changed — other sessions were signed out",
  current: "current",
  newPassword: "new",
  minChars: "min 8 chars",
  changePassphrase: "change passphrase",

  // sessions
  sessionsTitle: "sessions",
  sessionsDesc: "your active console logins — revoke anything you don't recognize",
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
  loginFooter: "돗간 — 셀프호스팅 도커 레지스트리",

  // app chrome
  tabRepositories: "저장소",
  tabSecrets: "시크릿",
  tabOperators: "운영자",
  tabSessions: "세션",
  signOut: "로그아웃",
  registryUnreachable: "레지스트리 응답 없음",
  tempPasswordBanner: "임시 비밀번호를 쓰고 있습니다 —",
  changeItNow: "지금 변경하기",
  footer: "dotgan (돗간) — 콘솔이 내장된 도커 레지스트리",

  // shared
  copy: "복사",
  copied: "복사됨 ✓",
  confirm: "확인",
  loading: "불러오는 중",
  delete: "삭제",
  sure: "정말요?",
  ops: "작업",
  created: "생성",

  // secrets
  secretsTitle: "시크릿",
  secretsDesc: "CI·배포 호스트가 docker login에 쓰는 계정 — 비밀번호는 생성되어 한 번만 표시됩니다",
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
  accessHint: "pull 전용 계정은 push/삭제가 불가능합니다",
  togglePullPush: "pull + push",
  togglePullOnly: "pull 전용",
  generating: "생성 중…",
  generateSecret: "시크릿 생성",
  secretIssued: "시크릿 발급됨",
  shownOnce: "▲ 지금 한 번만 표시됩니다 — 즉시 보관하세요. 서버에는 해시만 남습니다.",
  dockerLogin: "docker login",
  githubActions: "github actions",
  storedItClose: "보관했습니다 — 닫기",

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
  deleteTagWarn: "다이제스트 삭제 (같은 이미지의 모든 태그 제거)",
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
  passphraseHint: "직접 정하는 비밀번호, 8자 이상 — 레지스트리 시크릿과 달리 생성되지 않습니다",
  creating: "생성 중…",
  createOperator: "운영자 생성",
  myAccount: "내 계정",
  save: "저장",
  accountUpdatedOk: "✓ 변경됨",
  myPassphrase: "내 비밀번호",
  passwordChangedOk: "✓ 변경됨 — 다른 세션은 로그아웃되었습니다",
  current: "현재",
  newPassword: "새 비밀번호",
  minChars: "8자 이상",
  changePassphrase: "비밀번호 변경",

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
  return <LangContext.Provider value={{ lang, setLang, t }}>{children}</LangContext.Provider>;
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
