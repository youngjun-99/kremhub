import { Banner } from "@astryxdesign/core/Banner";
import { CodeBlock } from "@astryxdesign/core/CodeBlock";
import { useMediaQuery } from "@astryxdesign/core/hooks";
import { ProgressBar } from "@astryxdesign/core/ProgressBar";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { Switch } from "@astryxdesign/core/Switch";
import { Text } from "@astryxdesign/core/Text";
import { RefreshCw } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  api,
  formatBytes,
  type GCRun,
  type GCSettings,
  type RepositoryQuota,
  type StorageUsage,
} from "../api";
import { layoutBays } from "../bays";
import { assignSymbols } from "../elements";
import { useLang } from "../i18n";
import { linkClick, repoPath } from "../route";
import {
  Actions,
  Block,
  Button,
  DataTable,
  EmptyState,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  IdentInput,
  inRange,
  Loading,
  NumberField,
  Page,
  PageHeader,
  RunStatus,
  When,
} from "../ui";

const GC_CONFIRM = "DELETE_UNREFERENCED_BLOBS";
const MAX_BAYS = 14;

/** Storage as a floor plan: each repository a bay sized by its bytes, the largest one taped. */
function FloorPlan({ usage }: { usage: Array<{ name: string; size: number }> }) {
  const { t } = useLang();
  const wide = useMediaQuery("(min-width: 768px)");
  const floor = wide ? { w: 1000, h: 320 } : { w: 340, h: 380 };
  const symbols = useMemo(() => assignSymbols(usage.map((row) => row.name)), [usage]);
  const bays = useMemo(() => {
    const rows = usage.filter((row) => row.size > 0);
    const shown = rows.slice(0, MAX_BAYS);
    const other = rows.slice(MAX_BAYS).reduce((sum, row) => sum + row.size, 0);
    return layoutBays(
      [
        ...shown.map((row) => ({ ...row, link: true })),
        ...(other > 0 ? [{ name: t("floorOther"), size: other, link: false }] : []),
      ],
      floor.w,
      floor.h,
    );
  }, [usage, floor.w, floor.h, t]);

  return (
    <ul className="floor" style={{ aspectRatio: `${floor.w} / ${floor.h}` }}>
      {bays.map(({ item, x, y, w, h }) => {
        const label = `${item.name}, ${formatBytes(item.size)}`;
        // names that would not fit are left to the title and the table below
        const fits = w > (wide ? 84 : 72) && h > 44;
        const content = fits && (
          <>
            {item.link && w > (wide ? 110 : 96) && h > 96 && (
              <span className="element-symbol block" aria-hidden="true">
                {symbols.get(item.name)}
              </span>
            )}
            <span className="ident block truncate">{item.name}</span>
            <span className="tabular block truncate text-[13px]">{formatBytes(item.size)}</span>
          </>
        );
        const href = `/repositories/${repoPath(item.name)}`;
        return (
          <li
            key={item.name}
            style={{
              left: `${(x / floor.w) * 100}%`,
              top: `${(y / floor.h) * 100}%`,
              width: `${(w / floor.w) * 100}%`,
              height: `${(h / floor.h) * 100}%`,
            }}
          >
            {item.link ? (
              <a
                className={`bay-cell ${fits ? "px-2.5 py-2" : ""}`}
                href={href}
                onClick={linkClick(href)}
                title={label}
                aria-label={label}
              >
                {content}
              </a>
            ) : (
              <span className={`bay-cell ${fits ? "px-2.5 py-2" : ""}`} title={label}>
                {content}
              </span>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function Figure({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="flex max-w-80 flex-col gap-1">
      <dt className="text-[13px] text-secondary">{label}</dt>
      <dd className="tabular text-[26px] leading-8 font-semibold">{value}</dd>
      <dd className="text-[13px] leading-5 text-secondary">{hint}</dd>
    </div>
  );
}

function Usage() {
  const { t } = useLang();
  const [usage, setUsage] = useState<StorageUsage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    setLoading(true);
    api
      .getStorageUsage()
      .then((v) => {
        setUsage(v);
        setError(null);
      })
      .catch((e) => setError(errorText(e)))
      .finally(() => setLoading(false));
  }, []);
  useEffect(load, [load]);

  const rows = useMemo(
    () =>
      Object.entries(usage?.repositoryLogicalBytes ?? {})
        .map(([name, size]) => ({ name, size }))
        .sort((a, b) => b.size - a.size || a.name.localeCompare(b.name)),
    [usage],
  );

  return (
    <Block
      title={t("storageUsage")}
      actions={
        <Button
          size="sm"
          label={t("refresh")}
          icon={<RefreshCw {...ICON} />}
          isLoading={loading && usage !== null}
          onClick={load}
        />
      }
    >
      <ErrorLine error={error} />
      {!usage ? (
        !error && <Loading />
      ) : (
        <>
          <dl className="flex flex-col gap-6 sm:flex-row sm:gap-12">
            <Figure
              label={t("physicalStored")}
              value={formatBytes(usage.physicalStoredBytes)}
              hint={t("physicalStoredHint")}
            />
            <Figure
              label={t("logicalReferenced")}
              value={formatBytes(usage.logicalReferencedBytes)}
              hint={t("logicalReferencedHint")}
            />
          </dl>
          {rows.some((row) => row.size > 0) && <FloorPlan usage={rows} />}
          <DataTable
            label={t("floorTitle")}
            rows={rows}
            rowKey={(row) => row.name}
            empty={t("noUsage")}
            columns={[
              {
                key: "repo",
                header: t("repository"),
                cell: (row) => <span className="ident">{row.name}</span>,
              },
              {
                key: "bytes",
                header: t("repositoryLogical"),
                align: "end",
                cell: (row) => <span className="tabular">{formatBytes(row.size)}</span>,
              },
            ]}
          />
          <Text type="supporting" as="p" className="max-w-[72ch]">
            {t("usageDedupNote")}
          </Text>
        </>
      )}
    </Block>
  );
}

function QuotaDialog({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const { t } = useLang();
  const [repository, setRepository] = useState("");
  const [limitMiB, setLimitMiB] = useState("1024");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const maxMiB = 1024 * 1024 * 1024;
  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.setRepositoryQuota(repository.trim(), Number(limitMiB) * 1024 * 1024);
      onSaved();
      onClose();
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  return (
    <FormDialog
      title={t("setQuota")}
      submitLabel={busy ? t("saving") : t("setQuota")}
      isBusy={busy}
      isDisabled={!repository.trim() || !inRange(limitMiB, 1, maxMiB)}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <IdentInput
        label={t("repository")}
        description={t("quotaRepositoryHint")}
        placeholder="org/team/image"
        value={repository}
        onChange={setRepository}
        hasAutoFocus
      />
      <NumberField
        label={t("quotaLimitMiB")}
        min={1}
        max={maxMiB}
        value={limitMiB}
        onChange={setLimitMiB}
      />
    </FormDialog>
  );
}

function Quotas() {
  const { t } = useLang();
  const [quotas, setQuotas] = useState<RepositoryQuota[] | null>(null);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listRepositoryQuotas()
      .then((result) => {
        setQuotas(result.quotas);
        setError(null);
      })
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);
  const used = (quota: RepositoryQuota) => quota.usedBytes + quota.reservedBytes;

  return (
    <Block
      title={t("repositoryQuotas")}
      desc={t("repositoryQuotasHint")}
      actions={<Button size="sm" label={t("setQuota")} onClick={() => setAdding(true)} />}
    >
      <ErrorLine error={error} />
      {quotas === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("repositoryQuotas")}
          rows={quotas}
          rowKey={(quota) => quota.repository}
          empty={t("noRepositoryQuotas")}
          columns={[
            {
              key: "repo",
              header: t("repository"),
              cell: (quota) => <span className="ident">{quota.repository}</span>,
            },
            {
              key: "used",
              header: t("quotaUsage"),
              cell: (quota) => {
                const share = quota.limitBytes > 0 ? used(quota) / quota.limitBytes : 0;
                return (
                  <span className="flex min-w-44 flex-col gap-1">
                    <span className="tabular">{formatBytes(used(quota))}</span>
                    <ProgressBar
                      label={`${t("quotaUsage")}: ${quota.repository}`}
                      isLabelHidden
                      value={Math.min(100, share * 100)}
                      variant={share >= 0.95 ? "error" : "neutral"}
                    />
                  </span>
                );
              },
            },
            {
              key: "limit",
              header: t("quotaLimit"),
              align: "end",
              cell: (quota) => <span className="tabular">{formatBytes(quota.limitBytes)}</span>,
            },
            {
              key: "free",
              header: t("quotaAvailable"),
              align: "end",
              cell: (quota) => (
                <span className="tabular">
                  {formatBytes(Math.max(0, quota.limitBytes - used(quota)))}
                </span>
              ),
            },
          ]}
          actions={(quota) => (
            <Actions
              target={quota.repository}
              more={[
                {
                  label: t("removeQuota"),
                  confirm: t("removeQuotaWarn"),
                  danger: true,
                  run: async () => {
                    try {
                      await api.deleteRepositoryQuota(quota.repository);
                      load();
                    } catch (e) {
                      setError(errorText(e));
                    }
                  },
                },
              ]}
            />
          )}
        />
      )}
      {adding && <QuotaDialog onClose={() => setAdding(false)} onSaved={load} />}
    </Block>
  );
}

function DestructiveDialog({
  onClose,
  onStarted,
}: {
  onClose: () => void;
  onStarted: () => void;
}) {
  const { t } = useLang();
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  return (
    <FormDialog
      danger
      title={t("destructiveGc")}
      submitLabel={busy ? t("starting") : t("runDestructiveGc")}
      isBusy={busy}
      isDisabled={value !== GC_CONFIRM}
      error={error}
      onClose={onClose}
      onSubmit={async () => {
        setBusy(true);
        setError(null);
        try {
          await api.triggerGC(false, value);
          onStarted();
          onClose();
        } catch (e) {
          setError(errorText(e));
          setBusy(false);
        }
      }}
    >
      <Banner status="error" title={t("destructiveGcWarn")} />
      <IdentInput
        label={t("typeToConfirm")}
        description={GC_CONFIRM}
        value={value}
        onChange={setValue}
        hasAutoFocus
      />
    </FormDialog>
  );
}

function Schedule({
  settings,
  onSaved,
}: {
  settings: GCSettings;
  onSaved: (s: GCSettings) => void;
}) {
  const { t } = useLang();
  const [enabled, setEnabled] = useState(settings.enabled);
  const [dryRun, setDryRun] = useState(settings.dryRun);
  const [interval, setIntervalValue] = useState(String(settings.intervalMinutes));
  const [confirmation, setConfirmation] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const destructive = enabled && !dryRun;

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      onSaved(
        await api.updateGCSettings({
          enabled,
          dryRun,
          intervalMinutes: Number(interval),
          confirm: destructive ? confirmation : undefined,
        }),
      );
      setConfirmation("");
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Block title={t("gcSchedule")} desc={t("gcScheduleHint")}>
      <form
        className="panel flex flex-col items-start gap-5 p-5"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <ErrorLine error={error} />
        <Switch label={t("gcScheduleEnabled")} value={enabled} onChange={setEnabled} />
        <div className="flex flex-col gap-2">
          <Text type="label">{t("mode")}</Text>
          <SegmentedControl
            label={t("mode")}
            value={dryRun ? "dry" : "destructive"}
            onChange={(value) => {
              setDryRun(value === "dry");
              setConfirmation("");
            }}
          >
            <SegmentedControlItem value="dry" label={t("dryRun")} />
            <SegmentedControlItem value="destructive" label={t("destructive")} />
          </SegmentedControl>
        </div>
        <NumberField
          label={t("intervalMinutes")}
          description={`15–525600. ${t("uploadSafetyWindow")}: ${settings.uploadSafetyWindowMinutes} min`}
          min={15}
          max={525600}
          value={interval}
          onChange={setIntervalValue}
        />
        {destructive && (
          <>
            <Banner status="error" title={t("destructiveScheduleWarn")} />
            <IdentInput
              label={t("typeToConfirm")}
              description={GC_CONFIRM}
              value={confirmation}
              onChange={setConfirmation}
              width={320}
            />
          </>
        )}
        <Button
          type="submit"
          label={busy ? t("saving") : t("save")}
          isLoading={busy}
          isDisabled={
            !inRange(interval, 15, 525600) || (destructive && confirmation !== GC_CONFIRM)
          }
        />
      </form>
    </Block>
  );
}

function RunHistory({ refreshKey }: { refreshKey: number }) {
  const { t } = useLang();
  const [runs, setRuns] = useState<GCRun[]>([]);
  const [cursor, setCursor] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [expanded, setExpanded] = useState<string | null>(null);
  const load = useCallback(async (next = "", append = false) => {
    setLoading(true);
    setError(null);
    try {
      const r = await api.listGCRuns(next);
      setRuns((old) => (append ? [...old, ...r.runs] : r.runs));
      setCursor(r.nextCursor);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  return (
    <Block
      title={t("gcHistory")}
      actions={
        <Button
          size="sm"
          label={t("refresh")}
          icon={<RefreshCw {...ICON} />}
          isLoading={loading && runs.length > 0}
          onClick={() => load()}
        />
      }
    >
      <ErrorLine error={error} />
      {loading && runs.length === 0 ? (
        <Loading />
      ) : runs.length === 0 ? (
        !error && <EmptyState title={t("noGcRuns")} />
      ) : (
        <DataTable
          label={t("gcHistory")}
          rows={runs}
          rowKey={(run) => run.id}
          columns={[
            { key: "status", header: t("status"), cell: (run) => <RunStatus value={run.status} /> },
            {
              key: "mode",
              header: t("mode"),
              cell: (run) => (run.dryRun ? t("dryRun") : t("destructive")),
            },
            {
              key: "started",
              header: t("started"),
              cell: (run) => <When at={run.startedAt ?? run.createdAt} />,
            },
            { key: "finished", header: t("finished"), cell: (run) => <When at={run.finishedAt} /> },
          ]}
          actions={(run) =>
            run.details && (
              <Actions
                target={run.id.slice(0, 8)}
                primary={[
                  {
                    label: expanded === run.id ? t("hideDetails") : t("viewDetails"),
                    isExpanded: expanded === run.id,
                    run: () => setExpanded(expanded === run.id ? null : run.id),
                  },
                ]}
              />
            )
          }
          detail={(run) =>
            expanded === run.id && (
              <CodeBlock
                code={run.details}
                language="plaintext"
                hasCopyButton={false}
                hasLanguageLabel={false}
                isWrapped
                maxHeight={256}
                width="100%"
              />
            )
          }
        />
      )}
      {cursor && (
        <div className="flex justify-center">
          <Button label={t("loadMore")} isLoading={loading} onClick={() => load(cursor, true)} />
        </div>
      )}
    </Block>
  );
}

export function Storage() {
  const { t } = useLang();
  const [settings, setSettings] = useState<GCSettings | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const [starting, setStarting] = useState(false);
  useEffect(() => {
    api
      .getGCSettings()
      .then(setSettings)
      .catch((e) => setError(errorText(e)));
  }, []);
  const started = () => setRefreshKey((v) => v + 1);

  return (
    <Page>
      <PageHeader title={t("subStorageGc")} desc={t("storageDesc")} />
      <Usage />
      <Quotas />
      <Block
        title={t("runGc")}
        desc={t("runGcHint")}
        actions={
          <div className="flex flex-wrap gap-2">
            <Button
              label={starting ? t("starting") : t("runDryGc")}
              isLoading={starting}
              onClick={async () => {
                setStarting(true);
                setError(null);
                try {
                  await api.triggerGC(true);
                  started();
                } catch (e) {
                  setError(errorText(e));
                } finally {
                  setStarting(false);
                }
              }}
            />
            <Button
              label={t("runDestructiveGc")}
              onClick={() => setConfirming(true)}
            />
          </div>
        }
      >
        <ErrorLine error={error} />
      </Block>
      <RunHistory refreshKey={refreshKey} />
      {settings && <Schedule settings={settings} onSaved={setSettings} />}
      {confirming && (
        <DestructiveDialog onClose={() => setConfirming(false)} onStarted={started} />
      )}
    </Page>
  );
}
