// Small shared UI primitives for the machine-room aesthetic.
import { type ReactNode, useEffect, useState } from "react";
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
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose?.();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div
      className="fixed inset-0 z-[60] flex items-start justify-center bg-black/60 pt-[12vh]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose?.();
      }}
    >
      <div
        className={`panel reveal w-full ${wide ? "max-w-2xl" : "max-w-md"} border-line-hi shadow-[0_0_60px_rgba(0,0,0,0.6)]`}
      >
        <div className="flex items-center justify-between border-b border-line px-5 py-3">
          <span className="microlabel text-amber">{title}</span>
          {onClose && (
            <button className="btn-ghost btn font-mono" onClick={onClose} aria-label="close">
              ✕
            </button>
          )}
        </div>
        <div className="p-5">{children}</div>
      </div>
    </div>
  );
}

export function CopyButton({ text, label }: { text: string; label?: string }) {
  const { t } = useLang();
  const [copied, setCopied] = useState(false);
  return (
    <button
      className={`btn ${copied ? "border-ok! text-ok!" : ""}`}
      onClick={async () => {
        await navigator.clipboard.writeText(text);
        setCopied(true);
        setTimeout(() => setCopied(false), 1400);
      }}
    >
      {copied ? t("copied") : (label ?? t("copy"))}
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
      {hint && <span className="mt-1 block font-sans text-xs text-faint">{hint}</span>}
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
      <span className="mr-2 inline-block h-2 w-2 align-middle"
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
    <p className="mb-3 border border-danger/50 bg-danger/5 px-3 py-2 font-mono text-xs text-danger">
      ▲ {error}
    </p>
  );
}

export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <div className="border border-dashed border-line px-6 py-14 text-center">
      <p className="font-mono text-sm text-faint">{children}</p>
    </div>
  );
}

export function Loading() {
  const { t } = useLang();
  return (
    <div className="px-6 py-14 text-center font-mono text-sm text-faint">
      <span className="cursor-block">{t("loading")} </span>
    </div>
  );
}

/** Confirmation gate: renders children behind an "are you sure" two-step. */
export function Confirm({
  message,
  action,
  onConfirm,
  danger,
}: {
  message: string;
  action: string;
  onConfirm: () => void | Promise<void>;
  danger?: boolean;
}) {
  const { t } = useLang();
  const [arm, setArm] = useState(false);
  useEffect(() => {
    if (!arm) return;
    const timer = setTimeout(() => setArm(false), 3200);
    return () => clearTimeout(timer);
  }, [arm]);

  if (!arm) {
    return (
      <button className={`btn ${danger ? "btn-danger" : ""}`} onClick={() => setArm(true)}>
        {action}
      </button>
    );
  }
  return (
    <span className="inline-flex items-center gap-2">
      <span className="font-mono text-xs text-danger">{message}</span>
      <button
        className="btn btn-danger border-danger! text-danger!"
        onClick={() => {
          setArm(false);
          void onConfirm();
        }}
      >
        {t("confirm")}
      </button>
    </span>
  );
}
