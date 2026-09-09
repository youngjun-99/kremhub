import { useCallback, useEffect, useState } from "react";
import {
  api,
  ApiError,
  formatBytes,
  formatDate,
  formatWhen,
  type GCRun,
  type GCSettings,
  type RepositoryQuota,
  type StorageUsage,
} from "../api";
import { useLang } from "../i18n";
import { Confirm, ErrorLine, Field, Loading, Modal, Toggle } from "../ui";

const GC_CONFIRM = "DELETE_UNREFERENCED_BLOBS";

function QuotaPanel() {
  const { t } = useLang();
  const [quotas, setQuotas] = useState<RepositoryQuota[]>([]);
  const [repository, setRepository] = useState("");
  const [limitMiB, setLimitMiB] = useState("1024");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(async () => {
    setLoading(true);
    try {
      const result = await api.listRepositoryQuotas();
      setQuotas(result.quotas);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);
  const parsedMiB = Number(limitMiB);
  const valid =
    repository.trim() !== "" &&
    Number.isFinite(parsedMiB) &&
    parsedMiB > 0;
  return (
    <section>
      <h3 className="mb-1 text-base font-semibold">{t("repositoryQuotas")}</h3>
      <p className="mb-3 text-xs text-faint">{t("repositoryQuotasHint")}</p>
      <ErrorLine error={error} />
      <form
        className="panel mb-3 grid gap-3 p-4 sm:grid-cols-[minmax(0,1fr)_10rem_auto] sm:items-end"
        onSubmit={async (event) => {
          event.preventDefault();
          if (!valid) return;
          setBusy(true);
          setError(null);
          try {
            await api.setRepositoryQuota(
              repository.trim(),
              Math.round(parsedMiB * 1024 * 1024),
            );
            setRepository("");
            await load();
          } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
          } finally {
            setBusy(false);
          }
        }}
      >
        <Field label={t("repository")} hint={t("quotaRepositoryHint")}>
          <input
            className="field"
            value={repository}
            onChange={(event) => setRepository(event.target.value)}
            placeholder="org/team/image"
          />
        </Field>
        <Field label={t("quotaLimitMiB")}>
          <input
            className="field"
            type="number"
            min="1"
            step="1"
            value={limitMiB}
            onChange={(event) => setLimitMiB(event.target.value)}
          />
        </Field>
        <button className="btn btn-primary mb-4" disabled={busy || !valid}>
          {busy ? t("saving") : t("setQuota")}
        </button>
      </form>
      {loading ? (
        <Loading />
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table min-w-[680px]">
            <thead>
              <tr>
                <th>{t("repository")}</th>
                <th>{t("quotaUsage")}</th>
                <th>{t("quotaLimit")}</th>
                <th>{t("quotaAvailable")}</th>
                <th>{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {quotas.map((quota) => {
                const current = quota.usedBytes + quota.reservedBytes;
                return (
                  <tr key={quota.repository}>
                    <td className="text-amber-hi">{quota.repository}</td>
                    <td>{formatBytes(current)}</td>
                    <td>{formatBytes(quota.limitBytes)}</td>
                    <td>
                      {formatBytes(Math.max(0, quota.limitBytes - current))}
                    </td>
                    <td>
                      <Confirm
                        action={t("removeQuota")}
                        message={t("removeQuotaWarn")}
                        target={quota.repository}
                        danger
                        onConfirm={async () => {
                          await api.deleteRepositoryQuota(quota.repository);
                          await load();
                        }}
                      />
                    </td>
                  </tr>
                );
              })}
              {quotas.length === 0 && (
                <tr>
                  <td colSpan={5} className="text-center text-muted">
                    {t("noRepositoryQuotas")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function DestructiveGC({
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
    <Modal title={t("destructiveGc")} onClose={onClose}>
      <p className="mb-3 rounded-lg border border-danger/30 bg-danger/5 p-3 text-xs leading-relaxed text-danger">
        {t("destructiveGcWarn")}
      </p>
      <Field label={t("typeToConfirm")} hint={GC_CONFIRM}>
        <input
          className="field font-mono"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          autoComplete="off"
          autoFocus
        />
      </Field>
      <ErrorLine error={error} />
      <button
        className="btn btn-danger-solid w-full"
        disabled={busy || value !== GC_CONFIRM}
        onClick={async () => {
          setBusy(true);
          setError(null);
          try {
            await api.triggerGC(false, value);
            onStarted();
            onClose();
          } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
            setBusy(false);
          }
        }}
      >
        {busy ? t("starting") : t("runDestructiveGc")}
      </button>
    </Modal>
  );
}

function UsagePanel() {
  const { t } = useLang();
  const [usage, setUsage] = useState<StorageUsage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(
    () =>
      api
        .getStorageUsage()
        .then((v) => {
          setUsage(v);
          setError(null);
        })
        .catch((e) => setError(e instanceof ApiError ? e.message : String(e))),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);
  return (
    <section>
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-base font-semibold">{t("storageUsage")}</h3>
        <button className="btn" onClick={load}>
          {t("refresh")}
        </button>
      </div>
      <ErrorLine error={error} />
      {!usage ? (
        !error && <Loading />
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="panel p-5">
              <p className="microlabel">{t("physicalStored")}</p>
              <p className="mt-2 font-mono text-2xl font-medium">
                {formatBytes(usage.physicalStoredBytes)}
              </p>
              <p className="mt-2 text-xs text-faint">
                {t("physicalStoredHint")}
              </p>
            </div>
            <div className="panel p-5">
              <p className="microlabel">{t("logicalReferenced")}</p>
              <p className="mt-2 font-mono text-2xl font-medium">
                {formatBytes(usage.logicalReferencedBytes)}
              </p>
              <p className="mt-2 text-xs text-faint">
                {t("logicalReferencedHint")}
              </p>
            </div>
          </div>
          <div className="panel mt-3 overflow-x-auto">
            <table className="data-table">
              <thead>
                <tr>
                  <th>{t("repository")}</th>
                  <th>{t("repositoryLogical")}</th>
                </tr>
              </thead>
              <tbody>
                {Object.entries(usage.repositoryLogicalBytes)
                  .sort(([a], [b]) => a.localeCompare(b))
                  .map(([repo, bytes]) => (
                    <tr key={repo}>
                      <td className="text-amber-hi">{repo}</td>
                      <td>{formatBytes(bytes)}</td>
                    </tr>
                  ))}
                {Object.keys(usage.repositoryLogicalBytes).length === 0 && (
                  <tr>
                    <td colSpan={2} className="text-center text-muted">
                      {t("noUsage")}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
          <p className="mt-2 text-xs leading-relaxed text-faint">
            {t("usageDedupNote")}
          </p>
        </>
      )}
    </section>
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
  const [interval, setIntervalValue] = useState(
    String(settings.intervalMinutes),
  );
  const [confirmation, setConfirmation] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const destructive = enabled && !dryRun;
  const validInterval = Number(interval) >= 15 && Number(interval) <= 525600;
  return (
    <form
      className="panel p-5"
      onSubmit={async (e) => {
        e.preventDefault();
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
          setError(err instanceof ApiError ? err.message : String(err));
        } finally {
          setBusy(false);
        }
      }}
    >
      <h3 className="mb-1 text-base font-semibold">{t("gcSchedule")}</h3>
      <p className="mb-4 text-xs text-faint">{t("gcScheduleHint")}</p>
      <ErrorLine error={error} />
      <div className="mb-4 flex flex-wrap gap-2">
        <Toggle
          checked={enabled}
          onChange={setEnabled}
          labelOn={t("enabled")}
          labelOff={t("disabled")}
        />
        <Toggle
          checked={dryRun}
          onChange={(v) => {
            setDryRun(v);
            setConfirmation("");
          }}
          labelOn={t("dryRun")}
          labelOff={t("destructive")}
        />
      </div>
      <Field
        label={t("intervalMinutes")}
        hint={`15–525600 · ${t("uploadSafetyWindow")}: ${settings.uploadSafetyWindowMinutes} min`}
      >
        <input
          className="field"
          type="number"
          min={15}
          max={525600}
          value={interval}
          onChange={(e) => setIntervalValue(e.target.value)}
        />
      </Field>
      {destructive && (
        <div className="mb-4 rounded-lg border border-danger/30 bg-danger/5 p-3">
          <p className="mb-2 text-xs text-danger">
            {t("destructiveScheduleWarn")}
          </p>
          <label className="microlabel" htmlFor="gc-schedule-confirm">
            {t("typeToConfirm")}: <code>{GC_CONFIRM}</code>
          </label>
          <input
            id="gc-schedule-confirm"
            className="field mt-2 font-mono"
            value={confirmation}
            onChange={(e) => setConfirmation(e.target.value)}
            autoComplete="off"
          />
        </div>
      )}
      <button
        className="btn btn-primary"
        disabled={
          busy || !validInterval || (destructive && confirmation !== GC_CONFIRM)
        }
      >
        {busy ? t("saving") : t("save")}
      </button>
    </form>
  );
}

function RunHistory({ refreshKey }: { refreshKey: number }) {
  const { t } = useLang();
  const statusLabels: Record<string, string> = {
    queued: t("statusQueued"),
    running: t("statusRunning"),
    succeeded: t("statusSucceeded"),
    failed: t("statusFailed"),
    rejected: t("statusRejected"),
  };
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
      setError(e instanceof ApiError ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load, refreshKey]);
  return (
    <section>
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-base font-semibold">{t("gcHistory")}</h3>
        <button className="btn" onClick={() => load()}>
          {t("refresh")}
        </button>
      </div>
      <ErrorLine error={error} />
      <div className="panel overflow-x-auto">
        <table className="data-table min-w-[720px]">
          <thead>
            <tr>
              <th>{t("status")}</th>
              <th>{t("mode")}</th>
              <th>{t("started")}</th>
              <th>{t("finished")}</th>
              <th>{t("details")}</th>
            </tr>
          </thead>
          <tbody>
            {runs.map((run) => (
              <tr key={run.id}>
                <td>
                  <span
                    className={`badge ${run.status === "succeeded" ? "badge-ok" : run.status === "failed" || run.status === "rejected" ? "badge-danger" : "badge-amber"}`}
                  >
                    {statusLabels[run.status] ?? run.status}
                  </span>
                </td>
                <td>{run.dryRun ? t("dryRun") : t("destructive")}</td>
                <td title={formatDate(run.startedAt)}>
                  {formatWhen(run.startedAt ?? run.createdAt)}
                </td>
                <td title={formatDate(run.finishedAt)}>
                  {formatWhen(run.finishedAt)}
                </td>
                <td className="max-w-sm">
                  <button
                    className="text-left text-amber-hi underline-offset-2 hover:underline"
                    onClick={() =>
                      setExpanded(expanded === run.id ? null : run.id)
                    }
                  >
                    {run.details
                      ? expanded === run.id
                        ? t("hideDetails")
                        : t("viewDetails")
                      : "—"}
                  </button>
                  {expanded === run.id && (
                    <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap rounded-lg bg-raised p-3 text-xs">
                      {run.details}
                    </pre>
                  )}
                </td>
              </tr>
            ))}
            {!loading && runs.length === 0 && (
              <tr>
                <td colSpan={5} className="text-center text-muted">
                  {t("noGcRuns")}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      {loading && <Loading />}
      {cursor && !loading && (
        <button className="btn mt-3" onClick={() => load(cursor, true)}>
          {t("loadMore")}
        </button>
      )}
    </section>
  );
}

export function StorageOperations() {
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
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);
  const started = () => setRefreshKey((v) => v + 1);
  return (
    <div className="space-y-8">
      <QuotaPanel />
      <UsagePanel />
      <section>
        <h3 className="mb-1 text-base font-semibold">{t("runGc")}</h3>
        <p className="mb-3 text-xs text-faint">{t("runGcHint")}</p>
        <ErrorLine error={error} />
        <div className="flex flex-wrap gap-2">
          <button
            className="btn"
            disabled={starting}
            onClick={async () => {
              setStarting(true);
              setError(null);
              try {
                await api.triggerGC(true);
                started();
              } catch (e) {
                setError(e instanceof ApiError ? e.message : String(e));
              } finally {
                setStarting(false);
              }
            }}
          >
            {starting ? t("starting") : t("runDryGc")}
          </button>
          <button
            className="btn btn-danger"
            onClick={() => setConfirming(true)}
          >
            {t("runDestructiveGc")}
          </button>
        </div>
      </section>
      {settings ? (
        <Schedule settings={settings} onSaved={setSettings} />
      ) : (
        !error && <Loading />
      )}
      <RunHistory refreshKey={refreshKey} />
      {confirming && (
        <DestructiveGC
          onClose={() => setConfirming(false)}
          onStarted={started}
        />
      )}
    </div>
  );
}
