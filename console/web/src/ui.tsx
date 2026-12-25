// Shared pieces of the Kremistry console, composed from Astryx components.
import { AlertDialog } from "@astryxdesign/core/AlertDialog";
import { Badge } from "@astryxdesign/core/Badge";
import { Banner } from "@astryxdesign/core/Banner";
import { Button } from "@astryxdesign/core/Button";
import { CodeBlock } from "@astryxdesign/core/CodeBlock";
import {
  DateTimeInput,
  type ISODateTimeString,
} from "@astryxdesign/core/DateTimeInput";
import { Dialog, DialogHeader } from "@astryxdesign/core/Dialog";
import { EmptyState as AstryxEmptyState } from "@astryxdesign/core/EmptyState";
import { useMediaQuery } from "@astryxdesign/core/hooks";
import { Layout, LayoutContent, LayoutFooter } from "@astryxdesign/core/Layout";
import { MoreMenu } from "@astryxdesign/core/MoreMenu";
import { Skeleton } from "@astryxdesign/core/Skeleton";
import { HStack, VStack } from "@astryxdesign/core/Stack";
import { StatusDot, type StatusDotVariant } from "@astryxdesign/core/StatusDot";
import {
  Table,
  TableBody,
  TableCell,
  TableHeader,
  TableHeaderCell,
  TableRow,
} from "@astryxdesign/core/Table";
import { Heading, Text } from "@astryxdesign/core/Text";
import { TextInput, type TextInputProps } from "@astryxdesign/core/TextInput";
import { Check, Copy } from "lucide-react";
import {
  Fragment,
  type FormEvent,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { ApiError, formatDate, formatWhen } from "./api";
import { copyText } from "./clipboard";
import { useLang, type MsgKey } from "./i18n";

/** One icon size and stroke for the whole console. */
export const ICON = { size: 16, strokeWidth: 1.75, "aria-hidden": true } as const;

export function errorText(e: unknown): string {
  return e instanceof ApiError ? e.message : String(e);
}

/* ── page structure ───────────────────────────────────────────────────── */

export function PageHeader({
  title,
  desc,
  actions,
}: {
  title: string;
  desc?: string;
  actions?: ReactNode;
}) {
  return (
    <header className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <VStack gap={1}>
        <Heading level={1}>{title}</Heading>
        {desc && (
          <Text type="body" color="secondary" as="p" className="max-w-[68ch]">
            {desc}
          </Text>
        )}
      </VStack>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </header>
  );
}

/** A titled part of a page. */
export function Block({
  title,
  desc,
  actions,
  children,
}: {
  title: string;
  desc?: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
        <VStack gap={1}>
          <Heading level={2} id={id}>
            {title}
          </Heading>
          {desc && (
            <Text type="body" color="secondary" as="p" className="max-w-[68ch]">
              {desc}
            </Text>
          )}
        </VStack>
        {actions}
      </div>
      {children}
    </section>
  );
}

/** The frame every page uses: one column of blocks with one rhythm. */
export function Page({ children }: { children: ReactNode }) {
  return <div className="page-frame">{children}</div>;
}

/* ── messages ─────────────────────────────────────────────────────────── */

export function ErrorLine({ error }: { error: string | null }) {
  return error ? (
    <div role="alert">
      <Banner status="error" title={error} />
    </div>
  ) : null;
}

/** Confirmation that an action finished, announced politely. */
export function Notice({ children }: { children: ReactNode }) {
  return (
    <div role="status">
      <Banner status="success" title={children} />
    </div>
  );
}

export function EmptyState({ title, action }: { title: string; action?: ReactNode }) {
  return (
    <div className="panel">
      <AstryxEmptyState title={title} actions={action} headingLevel={3} isCompact />
    </div>
  );
}

export function Loading({ rows = 3 }: { rows?: number }) {
  const { t } = useLang();
  return (
    <div role="status" className="flex flex-col gap-3 py-2">
      <span className="sr-only">{t("loading")}</span>
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} index={i} height={36} width={`${100 - i * 9}%`} />
      ))}
    </div>
  );
}

/* ── values ───────────────────────────────────────────────────────────── */

/** A dot and a word: the state of a run, a rule, an account. */
export function Status({ tone, children }: { tone: StatusDotVariant; children: string }) {
  return (
    <span className="inline-flex items-center gap-2 whitespace-nowrap">
      <StatusDot variant={tone} label={children} aria-hidden="true" />
      {children}
    </span>
  );
}

const RUN_STATES: Record<string, { tone: StatusDotVariant; label: MsgKey }> = {
  queued: { tone: "neutral", label: "statusQueued" },
  pending: { tone: "neutral", label: "statusQueued" },
  running: { tone: "accent", label: "statusRunning" },
  retrying: { tone: "warning", label: "statusRetrying" },
  succeeded: { tone: "success", label: "statusSucceeded" },
  delivered: { tone: "success", label: "statusDelivered" },
  failed: { tone: "error", label: "statusFailed" },
  rejected: { tone: "error", label: "statusRejected" },
};

/** State of a background run: garbage collection, a scan, a webhook delivery. */
export function RunStatus({ value }: { value: string }) {
  const { t } = useLang();
  const state = RUN_STATES[value];
  return <Status tone={state?.tone ?? "neutral"}>{state ? t(state.label) : value}</Status>;
}

/** Relative time, with the exact time on hover. */
export function When({ at, title }: { at: string | null | undefined; title?: string | null }) {
  const exact = title === undefined ? at : title;
  return (
    <time
      className="whitespace-nowrap text-secondary"
      dateTime={at ?? undefined}
      title={exact ? formatDate(exact) : undefined}
    >
      {formatWhen(at)}
    </time>
  );
}

export function Muted({ children }: { children: ReactNode }) {
  return <span className="text-secondary">{children}</span>;
}

/* ── tables ───────────────────────────────────────────────────────────── */

export interface Column<T> {
  key: string;
  header: string;
  cell: (row: T) => ReactNode;
  align?: "end";
}

/**
 * Rows of one kind of thing. Wide screens get a table; phones get one block
 * per row with the first column as its heading, so nothing scrolls sideways.
 */
export function DataTable<T>({
  label,
  columns,
  rows,
  rowKey,
  actions,
  detail,
  empty,
}: {
  label: string;
  columns: Array<Column<T>>;
  rows: T[];
  rowKey: (row: T) => string;
  actions?: (row: T) => ReactNode;
  /** extra content under a row, or null when it is folded */
  detail?: (row: T) => ReactNode;
  empty?: string;
}) {
  const { t } = useLang();
  const wide = useMediaQuery("(min-width: 768px)");
  if (rows.length === 0 && empty) return <EmptyState title={empty} />;

  if (!wide) {
    const [head, ...rest] = columns;
    if (rest.length === 1 && !actions) {
      return (
        <ul className="panel divide-y divide-border" aria-label={label}>
          {rows.map((row) => (
            <li key={rowKey(row)} className="flex min-h-11 items-center justify-between gap-4 px-4 py-2">
              <span className="min-w-0">{head.cell(row)}</span>
              <span className="shrink-0">{rest[0].cell(row)}</span>
            </li>
          ))}
        </ul>
      );
    }
    return (
      <ul className="panel divide-y divide-border" aria-label={label}>
        {rows.map((row) => (
          <li key={rowKey(row)} className="flex flex-col gap-3 p-4">
            <div className="flex min-h-9 items-center justify-between gap-3">
              <div className="min-w-0">{head.cell(row)}</div>
            </div>
            <dl className="grid grid-cols-[minmax(84px,auto)_minmax(0,1fr)] gap-x-4 gap-y-2 text-[13px]">
              {rest.map((column) => (
                <Fragment key={column.key}>
                  <dt className="text-secondary">{column.header}</dt>
                  <dd className="min-w-0">{column.cell(row)}</dd>
                </Fragment>
              ))}
            </dl>
            {actions && <div className="flex justify-end">{actions(row)}</div>}
            {detail?.(row)}
          </li>
        ))}
      </ul>
    );
  }

  return (
    <div className="panel">
      <Table aria-label={label} hasHover verticalAlign="middle">
        <TableHeader>
          <TableRow isHeaderRow>
            {columns.map((column) => (
              <TableHeaderCell
                key={column.key}
                scope="col"
                className={column.align === "end" ? "text-end" : undefined}
              >
                {column.header}
              </TableHeaderCell>
            ))}
            {actions && (
              <TableHeaderCell scope="col">
                <span className="sr-only">{t("ops")}</span>
              </TableHeaderCell>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => {
            const extra = detail?.(row);
            return (
              <Fragment key={rowKey(row)}>
                <TableRow>
                  {columns.map((column) => (
                    <TableCell
                      key={column.key}
                      className={column.align === "end" ? "tabular text-end" : undefined}
                    >
                      {column.cell(row)}
                    </TableCell>
                  ))}
                  {actions && (
                    <TableCell className="w-px whitespace-nowrap">{actions(row)}</TableCell>
                  )}
                </TableRow>
                {extra && (
                  <TableRow>
                    <TableCell colSpan={columns.length + (actions ? 1 : 0)}>{extra}</TableCell>
                  </TableRow>
                )}
              </Fragment>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}

/* ── actions ──────────────────────────────────────────────────────────── */

export interface Action {
  label: string;
  run: () => unknown;
  isDisabled?: boolean;
  /** open/closed state for actions that unfold something */
  isExpanded?: boolean;
  /** ask first; the message says what will happen */
  confirm?: string;
  danger?: boolean;
}

/** What you can do to one thing: the common actions as buttons, the rest in a menu. */
export function Actions({
  target,
  primary = [],
  more = [],
}: {
  /** the thing acted on (repo:tag, account id), named in confirmations */
  target: string;
  primary?: Action[];
  more?: Action[];
}) {
  const { t } = useLang();
  const [asking, setAsking] = useState<Action | null>(null);
  const [open, setOpen] = useState(false);
  const start = (action: Action) => {
    if (!action.confirm) return void action.run();
    setAsking(action);
    setOpen(true);
  };
  return (
    <span className="inline-flex shrink-0 items-center justify-end gap-1.5">
      {primary.map((action) => (
        <Button
          key={action.label}
          size="sm"
          variant="secondary"
          label={action.label}
          aria-label={`${action.label}: ${target}`}
          aria-expanded={action.isExpanded}
          isDisabled={action.isDisabled}
          onClick={() => start(action)}
        />
      ))}
      {more.length > 0 && (
        <MoreMenu
          size="sm"
          label={`${t("moreActions")}: ${target}`}
          alignment="end"
          items={more.map((action) => ({
            label: action.label,
            isDisabled: action.isDisabled,
            variant: action.danger ? ("destructive" as const) : ("default" as const),
            onClick: () => start(action),
          }))}
        />
      )}
      {asking && (
        <AlertDialog
          isOpen={open}
          onOpenChange={setOpen}
          title={`${asking.label}: ${target}`}
          description={asking.confirm!}
          cancelLabel={t("cancel")}
          actionLabel={asking.label}
          actionVariant={asking.danger ? "destructive" : "primary"}
          onAction={() => {
            setOpen(false);
            void asking.run();
          }}
        />
      )}
    </span>
  );
}

export function CopyButton({
  text,
  label,
  size = "sm",
  describe,
}: {
  text: string;
  label?: string;
  size?: "sm" | "md";
  /** what is copied, for screen readers (e.g. "alpha/api:v1.2") */
  describe?: string;
}) {
  const { t } = useLang();
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  const shown =
    state === "copied" ? t("copied") : state === "failed" ? t("copyFailed") : (label ?? t("copy"));

  return (
    <>
      <Button
        size={size}
        variant="secondary"
        label={shown}
        aria-label={describe ? `${shown}: ${describe}` : undefined}
        icon={state === "copied" ? <Check {...ICON} /> : <Copy {...ICON} />}
        onClick={async () => {
          const ok = await copyText(text);
          setState(ok ? "copied" : "failed");
          window.clearTimeout(timer.current);
          timer.current = window.setTimeout(() => setState("idle"), 1600);
        }}
      />
      <span className="sr-only" role="status">
        {state === "idle" ? "" : shown}
      </span>
    </>
  );
}

/** Text to paste into a terminal, with its copy button. */
export function Snippet({ code, label }: { code: string; label?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        {label ? <Text type="label">{label}</Text> : <span />}
        <CopyButton text={code} describe={label} />
      </div>
      <CodeBlock code={code} language="plaintext" hasCopyButton={false} hasLanguageLabel={false} isWrapped width="100%" />
    </div>
  );
}

/* ── dialogs ──────────────────────────────────────────────────────────── */

export function Modal({
  title,
  subtitle,
  onClose,
  footer,
  children,
  wide,
}: {
  title: string;
  /** the object the dialog acts on (an account, an endpoint) */
  subtitle?: string;
  /** leave out when the person has to answer with a button */
  onClose?: () => void;
  footer?: ReactNode;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <Dialog
      isOpen
      onOpenChange={(open) => {
        if (!open) onClose?.();
      }}
      purpose={onClose ? "form" : "required"}
      width={wide ? 680 : 480}
    >
      <Layout
        header={
          <DialogHeader
            title={title}
            subtitle={subtitle ? <span className="ident">{subtitle}</span> : undefined}
            onOpenChange={onClose ? () => onClose() : undefined}
          />
        }
        content={
          <LayoutContent>
            <VStack gap={5}>{children}</VStack>
          </LayoutContent>
        }
        footer={
          footer && (
            <LayoutFooter>
              <HStack gap={2} hAlign="end">
                {footer}
              </HStack>
            </LayoutFooter>
          )
        }
      />
    </Dialog>
  );
}

/** A dialog that asks for something and submits it. */
export function FormDialog({
  title,
  subtitle,
  onClose,
  onSubmit,
  submitLabel,
  isBusy,
  isDisabled,
  danger,
  error,
  children,
  wide,
}: {
  title: string;
  subtitle?: string;
  onClose: () => void;
  onSubmit: () => unknown;
  submitLabel: string;
  isBusy: boolean;
  isDisabled?: boolean;
  danger?: boolean;
  error: string | null;
  children: ReactNode;
  wide?: boolean;
}) {
  const { t } = useLang();
  const formId = useId();
  return (
    <Modal
      title={title}
      subtitle={subtitle}
      onClose={onClose}
      wide={wide}
      footer={
        <>
          <Button label={t("cancel")} variant="secondary" onClick={onClose} />
          <Button
            type="submit"
            form={formId}
            label={submitLabel}
            variant={danger ? "destructive" : "primary"}
            isLoading={isBusy}
            isDisabled={isDisabled}
          />
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        noValidate
        onSubmit={(event: FormEvent) => {
          event.preventDefault();
          if (!isBusy && !isDisabled) void onSubmit();
        }}
      >
        <ErrorLine error={error} />
        {children}
      </form>
    </Modal>
  );
}

/** One-time reveal of generated credentials. Only the button closes it. */
export function RevealDialog({
  title,
  subtitle,
  warning,
  onDone,
  children,
}: {
  title: string;
  subtitle: string;
  warning: string;
  onDone: () => void;
  children: ReactNode;
}) {
  const { t } = useLang();
  return (
    <Modal
      title={title}
      subtitle={subtitle}
      wide
      footer={<Button label={t("storedItClose")} variant="primary" onClick={onDone} />}
    >
      <Banner status="warning" title={warning} />
      {children}
    </Modal>
  );
}

/* ── fields ───────────────────────────────────────────────────────────── */

/** A field for names the registry matches exactly: no autocorrect, set in mono. */
export function IdentInput(props: TextInputProps) {
  return (
    <TextInput
      autoCapitalize="none"
      autoComplete="off"
      hasSpellCheck={false}
      hasAutoCorrect={false}
      {...props}
    />
  );
}

/** True when the text is a whole number between min and max. */
export function inRange(value: string, min: number, max: number): boolean {
  return /^\d+$/.test(value.trim()) && Number(value) >= min && Number(value) <= max;
}

export function NumberField({
  value,
  min,
  max,
  ...props
}: Omit<TextInputProps, "value" | "onChange"> & {
  value: string;
  onChange: (value: string) => void;
  min: number;
  max: number;
}) {
  const { t } = useLang();
  const invalid = value !== "" && !inRange(value, min, max);
  return (
    <TextInput
      inputMode="numeric"
      autoComplete="off"
      controlStyle={{ maxWidth: 200 }}
      {...props}
      value={value}
      status={
        invalid ? { type: "error", message: `${t("notNumber")} (${min}–${max})` } : undefined
      }
    />
  );
}

/** Local date and time, as the "YYYY-MM-DDTHH:MM" text the forms keep. */
export function DateTimeField({
  label,
  description,
  value,
  onChange,
  min,
}: {
  label: string;
  description?: string;
  value: string;
  onChange: (value: string) => void;
  min?: string;
}) {
  return (
    <DateTimeInput
      label={label}
      description={description}
      value={(value || undefined) as ISODateTimeString | undefined}
      onChange={(next) => onChange(next ?? "")}
      min={min as ISODateTimeString | undefined}
      hourFormat="24h"
      hasClear
    />
  );
}

export { Badge, Button };
