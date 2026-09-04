// Shared UI primitives for the Dotgan registry control plane.
import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { useLang } from "./i18n";

export function Modal({
  title,
  onClose,
  children,
  wide,
}: {
  title: string;
  onClose?: () => void;
  children: ReactNode;
  wide?: boolean;
}) {
  const { t } = useLang();
  const titleId = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const previouslyFocused = document.activeElement as HTMLElement | null;
    const timer = window.setTimeout(() => {
      (
        panelRef.current?.querySelector<HTMLElement>("[autofocus]") ??
        panelRef.current?.querySelector<HTMLElement>(
          "input, select, textarea, button, a[href]",
        )
      )?.focus();
    }, 0);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose?.();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("keydown", onKey);
      previouslyFocused?.focus();
    };
  }, [onClose]);

  return (
    <div
      className="fixed inset-0 z-[60] flex items-start justify-center overflow-y-auto bg-slate-900/40 p-4 pt-[8vh] backdrop-blur-[2px]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose?.();
      }}
    >
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={`panel reveal mb-4 w-full ${wide ? "max-w-2xl" : "max-w-md"} border-line-hi shadow-xl`}
      >
        <div className="flex items-center justify-between border-b border-line px-5 py-3">
          <span id={titleId} className="microlabel text-amber">
            {title}
          </span>
          {onClose && (
            <button
              type="button"
              className="btn-ghost btn"
              onClick={onClose}
              aria-label={t("close")}
            >
              ✕
            </button>
          )}
        </div>
        <div className="p-5">{children}</div>
      </div>
    </div>
  );
}

// copyText works in non-secure contexts too: navigator.clipboard only exists
// on HTTPS/localhost, but the console is typically served over plain HTTP on a
// LAN — fall back to a hidden textarea + execCommand there.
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

export function CopyButton({ text, label }: { text: string; label?: string }) {
  const { t } = useLang();
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  return (
    <button
      type="button"
      className={`btn shrink-0 ${state === "copied" ? "border-ok! text-ok!" : ""} ${
        state === "failed" ? "border-danger! text-danger!" : ""
      }`}
      onClick={async () => {
        const ok = await copyText(text);
        setState(ok ? "copied" : "failed");
        setTimeout(() => setState("idle"), 1400);
      }}
    >
      {state === "copied"
        ? t("copied")
        : state === "failed"
          ? "✗"
          : (label ?? t("copy"))}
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
        <span className="mt-1 block font-sans text-xs text-faint">{hint}</span>
      )}
    </label>
  );
}

export function Toggle({
  checked,
  onChange,
  labelOn,
  labelOff,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  labelOn: string;
  labelOff: string;
}) {
  return (
    <button
      type="button"
      onClick={() => onChange(!checked)}
      className={`btn ${checked ? "border-amber! text-amber!" : ""}`}
      aria-pressed={checked}
    >
      <span
        className="mr-2 inline-block h-2 w-2 rounded-full align-middle"
        style={{
          background: checked ? "var(--color-amber)" : "var(--color-faint)",
          boxShadow: checked ? "0 0 6px var(--color-amber)" : "none",
        }}
      />
      {checked ? labelOn : labelOff}
    </button>
  );
}

export function ErrorLine({ error }: { error: string | null }) {
  if (!error) return null;
  return (
    <p className="mb-3 rounded-lg border border-danger/30 bg-danger/5 px-3 py-2 text-xs font-medium text-danger">
      ▲ {error}
    </p>
  );
}

export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-xl border border-dashed border-line-hi px-6 py-14 text-center">
      <p className="text-sm text-faint">{children}</p>
    </div>
  );
}

export function Loading() {
  const { t } = useLang();
  return (
    <div className="px-6 py-14 text-center text-sm text-faint">
      <span className="cursor-block">{t("loading")} </span>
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
}: {
  message: string;
  action: string;
  /** what is being acted on (repo:tag, account id, …) — shown prominently */
  target?: string;
  onConfirm: () => void | Promise<void>;
  danger?: boolean;
}) {
  const { t } = useLang();
  const [open, setOpen] = useState(false);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <>
      <button
        type="button"
        className={`btn ${danger ? "btn-danger" : ""}`}
        onClick={() => setOpen(true)}
      >
        {action}
      </button>
      {open && (
        <div
          className="fixed inset-0 z-[70] flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-[2px]"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setOpen(false);
          }}
        >
          <div
            className="panel reveal w-full max-w-sm p-6"
            role="alertdialog"
            aria-modal="true"
          >
            <div className="flex gap-3.5">
              <span
                className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-full ${
                  danger ? "bg-danger/10 text-danger" : "bg-amber/10 text-amber"
                }`}
              >
                <svg
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth={1.7}
                  className="h-5 w-5"
                  aria-hidden
                >
                  <path
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    d="M12 9v3.75m-9.303 3.376c-.866 1.5.217 3.374 1.948 3.374h14.71c1.73 0 2.813-1.874 1.948-3.374L13.949 3.378c-.866-1.5-3.032-1.5-3.898 0L2.697 16.126zM12 15.75h.007v.008H12v-.008z"
                  />
                </svg>
              </span>
              <div className="min-w-0">
                <h3 className="text-[15px] font-semibold text-ink">{action}</h3>
                {target && (
                  <p className="mt-1 truncate rounded-md bg-raised/70 px-2 py-1 font-mono text-[12.5px] text-ink">
                    {target}
                  </p>
                )}
                <p className="mt-1.5 text-[13px] leading-relaxed text-muted">
                  {message}
                </p>
              </div>
            </div>
            <div className="mt-5 flex justify-end gap-2">
              <button className="btn" onClick={() => setOpen(false)}>
                {t("cancel")}
              </button>
              <button
                className={`btn ${danger ? "btn-danger-solid" : "btn-primary"}`}
                onClick={() => {
                  setOpen(false);
                  void onConfirm();
                }}
              >
                {action}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
