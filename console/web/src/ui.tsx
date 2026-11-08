// Shared UI primitives for the Dotgan registry control plane.
import {
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { useLang } from "./i18n";
import { Icon } from "./icons";

/* ── dialog layer ─────────────────────────────────────────────────────── */

// Open dialogs, innermost last. Only the top one answers Escape, and the app
// root stays inert (unfocusable, unclickable) while any dialog is open.
const layers: symbol[] = [];

function useDialogLayer(onEscape: (() => void) | undefined) {
  const escapeRef = useRef(onEscape);
  useEffect(() => {
    escapeRef.current = onEscape;
  });
  // Read during the first render: by the time effects run, an autoFocus
  // field inside the dialog already holds focus.
  const [returnTo] = useState(() => document.activeElement as HTMLElement | null);

  useEffect(() => {
    const id = Symbol("dialog");
    layers.push(id);
    const root = document.getElementById("root");
    const previouslyFocused = returnTo;
    if (root) root.inert = true;
    document.body.style.overflow = "hidden";

    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || layers[layers.length - 1] !== id) return;
      event.stopPropagation();
      escapeRef.current?.();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      layers.splice(layers.indexOf(id), 1);
      if (layers.length === 0) {
        if (root) root.inert = false;
        document.body.style.overflow = "";
      }
      previouslyFocused?.focus?.();
    };
  }, [returnTo]);
}

/** Keep Tab and Shift+Tab inside the dialog panel. */
function trapTab(event: React.KeyboardEvent<HTMLElement>) {
  if (event.key !== "Tab") return;
  const focusable = Array.from(
    event.currentTarget.querySelectorAll<HTMLElement>(
      'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
    ),
  ).filter((el) => el.offsetParent !== null);
  if (focusable.length === 0) return;
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}

export function Modal({
  title,
  subtitle,
  onClose,
  children,
  wide,
}: {
  title: string;
  /** the object the dialog acts on (an account, an endpoint), set in mono */
  subtitle?: string;
  onClose?: () => void;
  children: ReactNode;
  wide?: boolean;
}) {
  const { t } = useLang();
  const titleId = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  useDialogLayer(onClose);

  useEffect(() => {
    const panel = panelRef.current;
    (
      panel?.querySelector<HTMLElement>("[autofocus]") ??
      panel?.querySelector<HTMLElement>(
        "input:not([disabled]), select, textarea, button:not([data-dialog-close])",
      ) ??
      panel
    )?.focus();
  }, []);

  return createPortal(
    <div
      className="dialog-scrim fixed inset-0 z-[60] flex items-start justify-center overflow-y-auto p-4 pt-[8vh]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose?.();
      }}
    >
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        onKeyDown={trapTab}
        className={`dialog-panel mb-4 w-full ${wide ? "max-w-2xl" : "max-w-md"}`}
      >
        <div className="flex items-start justify-between gap-3 border-b border-line px-5 py-3.5">
          <div className="min-w-0">
            <h2 id={titleId} className="section-title">
              {title}
            </h2>
            {subtitle && (
              <p className="ident mt-0.5 truncate text-[12.5px] text-muted">
                {subtitle}
              </p>
            )}
          </div>
          {onClose && (
            <button
              type="button"
              data-dialog-close
              className="btn btn-ghost btn-icon btn-sm -mr-2"
              onClick={onClose}
              aria-label={t("close")}
            >
              <Icon name="close" />
            </button>
          )}
        </div>
        <div className="p-5">{children}</div>
      </div>
    </div>,
    document.body,
  );
}

// copyText works in non-secure contexts too: navigator.clipboard only exists
// on HTTPS/localhost, but the console is typically served over plain HTTP on a
// LAN, so fall back to a hidden textarea + execCommand there.
async function copyText(text: string): Promise<boolean> {
  if (window.isSecureContext && navigator.clipboard) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // fall through to the legacy path
    }
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.setAttribute("readonly", "");
  ta.style.position = "fixed";
  ta.style.top = "0";
  ta.style.opacity = "0";
  document.body.appendChild(ta);
  ta.focus();
  ta.select();
  ta.setSelectionRange(0, text.length);
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    ta.remove();
  }
}

export function CopyButton({
  text,
  label,
  small,
  describe,
}: {
  text: string;
  label?: string;
  small?: boolean;
  /** what is copied, for screen readers (e.g. "alpha/api:v1.2") */
  describe?: string;
}) {
  const { t } = useLang();
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  const shown =
    state === "copied"
      ? t("copied")
      : state === "failed"
        ? t("copyFailed")
        : (label ?? t("copy"));

  return (
    <button
      type="button"
      className={`btn shrink-0 ${small ? "btn-sm" : ""} ${
        state === "copied" ? "border-ok! text-ok!" : ""
      } ${state === "failed" ? "border-danger! text-danger!" : ""}`}
      aria-label={describe ? `${shown}: ${describe}` : undefined}
      onClick={async () => {
        const ok = await copyText(text);
        setState(ok ? "copied" : "failed");
        window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => setState("idle"), 1600);
      }}
    >
      <Icon name={state === "copied" ? "check" : "copy"} />
      <span aria-live="polite">{shown}</span>
    </button>
  );
}

export function Field({
  label,
  children,
  hint,
}: {
  label: string;
  children: ReactNode;
  hint?: string;
}) {
  return (
    <label className="mb-4 block">
      <span className="microlabel mb-1.5 block">{label}</span>
      {children}
      {hint && (
        <span className="mt-1.5 block text-xs leading-relaxed text-muted">
          {hint}
        </span>
      )}
    </label>
  );
}

/** On/off switch. The label names the setting and never changes; the thumb shows its state. */
export function Toggle({
  checked,
  onChange,
  label,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      onClick={() => onChange(!checked)}
      className="inline-flex min-h-9 cursor-pointer items-center gap-2.5 rounded-lg text-[13.5px] font-medium text-ink"
    >
      <span className="switch" aria-hidden="true" />
      {label}
    </button>
  );
}

export function ErrorLine({ error }: { error: string | null }) {
  if (!error) return null;
  return (
    <p role="alert" className="callout callout-danger mb-3 flex gap-2 text-[13px]">
      <Icon name="warning" className="mt-0.5 h-4 w-4 shrink-0 text-danger" />
      <span className="min-w-0 break-words">{error}</span>
    </p>
  );
}

/** Confirmation that an action finished, announced politely. */
export function Notice({ children }: { children: ReactNode }) {
  return (
    <p role="status" className="callout callout-ok mb-3 flex gap-2 text-[13px]">
      <Icon name="check" className="mt-0.5 h-4 w-4 shrink-0 text-ok" />
      <span className="min-w-0">{children}</span>
    </p>
  );
}

export function Callout({
  tone = "info",
  title,
  children,
  className = "",
}: {
  tone?: "info" | "warn" | "danger" | "ok";
  title?: string;
  children?: ReactNode;
  className?: string;
}) {
  return (
    <div className={`callout callout-${tone} ${className}`}>
      {title && <strong className="callout-title">{title}</strong>}
      {children && <div className={title ? "mt-0.5" : ""}>{children}</div>}
    </div>
  );
}

export function PageHeader({
  title,
  desc,
  actions,
  level = 1,
}: {
  title: string;
  desc?: string;
  actions?: ReactNode;
  /** 1 for a page, 2 for a section inside a page */
  level?: 1 | 2;
}) {
  const Heading = level === 1 ? "h1" : "h2";
  return (
    <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        <Heading className={level === 1 ? "page-title" : "section-title"}>
          {title}
        </Heading>
        {desc && <p className="page-desc max-w-[72ch]">{desc}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </div>
  );
}

export function EmptyState({
  children,
  action,
}: {
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="rounded-xl border border-dashed border-line-hi px-6 py-12 text-center">
      <div className="mx-auto max-w-[52ch] text-sm text-muted">{children}</div>
      {action && <div className="mt-4 flex justify-center">{action}</div>}
    </div>
  );
}

export function Loading({ rows = 3 }: { rows?: number }) {
  const { t } = useLang();
  return (
    <div role="status" className="space-y-3 px-1 py-5">
      <span className="sr-only">{t("loading")}</span>
      {Array.from({ length: rows }, (_, i) => (
        <span
          key={i}
          aria-hidden="true"
          className="skeleton h-9"
          style={{ width: `${100 - i * 9}%` }}
        />
      ))}
    </div>
  );
}

/** Confirmation gate: destructive actions open a centered confirm dialog. */
export function Confirm({
  message,
  action,
  target,
  onConfirm,
  danger,
  small,
}: {
  message: string;
  action: string;
  /** what is being acted on (repo:tag, account id, …), shown prominently */
  target?: string;
  onConfirm: () => void | Promise<void>;
  danger?: boolean;
  small?: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        className={`btn ${small ? "btn-sm" : ""} ${danger ? "btn-danger" : ""}`}
        aria-label={target ? `${action}: ${target}` : undefined}
        onClick={() => setOpen(true)}
      >
        {action}
      </button>
      {open && (
        <ConfirmDialog
          message={message}
          action={action}
          target={target}
          danger={danger}
          onCancel={() => setOpen(false)}
          onConfirm={() => {
            setOpen(false);
            void onConfirm();
          }}
        />
      )}
    </>
  );
}

function ConfirmDialog({
  message,
  action,
  target,
  danger,
  onCancel,
  onConfirm,
}: {
  message: string;
  action: string;
  target?: string;
  danger?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useLang();
  const titleId = useId();
  const descId = useId();
  const cancelRef = useRef<HTMLButtonElement>(null);
  useDialogLayer(onCancel);
  // Cancel takes focus: Enter on a destructive dialog should not destroy.
  useEffect(() => cancelRef.current?.focus(), []);

  return createPortal(
    <div
      className="dialog-scrim fixed inset-0 z-[70] flex items-center justify-center p-4"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onCancel();
      }}
    >
      <div
        className="dialog-panel w-full max-w-sm p-6"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={descId}
        onKeyDown={trapTab}
      >
        <div className="flex gap-3.5">
          <span
            className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-full ${
              danger ? "bg-danger/10 text-danger" : "bg-accent/10 text-accent"
            }`}
          >
            <Icon name="warning" className="h-5 w-5" />
          </span>
          <div className="min-w-0">
            <h2 id={titleId} className="section-title">
              {action}
            </h2>
            {target && (
              <p className="ident mt-1.5 truncate rounded-md bg-raised px-2 py-1 text-[12.5px]">
                {target}
              </p>
            )}
            <p id={descId} className="mt-2 text-[13px] leading-relaxed text-muted">
              {message}
            </p>
          </div>
        </div>
        <div className="mt-5 flex justify-end gap-2">
          <button ref={cancelRef} type="button" className="btn" onClick={onCancel}>
            {t("cancel")}
          </button>
          <button
            type="button"
            className={`btn ${danger ? "btn-danger-solid" : "btn-primary"}`}
            onClick={onConfirm}
          >
            {action}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
