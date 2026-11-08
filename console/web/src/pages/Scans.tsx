import { useCallback, useEffect, useState } from "react";
import {
  api,
  ApiError,
  formatDate,
  formatWhen,
  type ArtifactScan,
  type Role,
  type ScanSettings,
} from "../api";
import { useLang, type MsgKey } from "../i18n";
import { Callout, EmptyState, ErrorLine, Field, Loading, Modal, PageHeader, Toggle } from "../ui";

function prettyJSON(value: string | undefined): string {
  if (!value) return "";
  try {
    return JSON.stringify(JSON.parse(value), null, 2);
  } catch {
    return value;
  }
}

function downloadJSON(value: string, name: string) {
  const url = URL.createObjectURL(
    new Blob([value], { type: "application/json" }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

function ScanDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useLang();
  const [scan, setScan] = useState<ArtifactScan | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    api
      .getScan(id)
      .then((r) => setScan(r.scan))
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, [id]);
  return (
    <Modal
      title={t("scanDetails")}
      subtitle={scan ? `${scan.repository}:${scan.reference}` : undefined}
      onClose={onClose}
      wide
    >
      <ErrorLine error={error} />
      {!scan ? (
        <Loading />
      ) : (
        <div className="space-y-5">
          <dl className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
            <div>
              <dt className="microlabel">{t("status")}</dt>
              <dd className="mt-1">
                <span className={`badge ${statusBadge(scan.status)}`}>{scan.status}</span>
              </dd>
            </div>
            <div>
              <dt className="microlabel">{t("started")}</dt>
              <dd className="tabular mt-1">{formatDate(scan.startedAt)}</dd>
            </div>
            <div>
              <dt className="microlabel">{t("finished")}</dt>
              <dd className="tabular mt-1">{formatDate(scan.finishedAt)}</dd>
            </div>
            <div>
              <dt className="microlabel">{t("digest")}</dt>
              <dd className="mt-1 truncate font-mono" title={scan.digest}>
                {scan.digest || "—"}
              </dd>
            </div>
          </dl>
          {scan.error && (
            <Callout tone="danger">{scan.error}</Callout>
          )}
          <section>
            <h4 className="microlabel mb-2">{t("rawReport")}</h4>
            {scan.report ? (
              <pre className="block max-h-80 whitespace-pre-wrap">{prettyJSON(scan.report)}</pre>
            ) : (
              <p className="text-xs text-muted">{t("notAvailable")}</p>
            )}
          </section>
          <section>
            <div className="mb-2 flex items-center justify-between">
              <h4 className="microlabel">{t("cycloneSbom")}</h4>
              {scan.sbom && (
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() =>
                    downloadJSON(
                      scan.sbom!,
                      `${scan.repository.replaceAll("/", "-")}-${scan.reference}-sbom.cdx.json`,
                    )
                  }
                >
                  {t("download")}
                </button>
              )}
            </div>
            {scan.sbom ? (
              <pre className="block max-h-80 whitespace-pre-wrap">{prettyJSON(scan.sbom)}</pre>
            ) : (
              <p className="text-xs text-muted">{t("notAvailable")}</p>
            )}
          </section>
        </div>
      )}
    </Modal>
  );
}

function statusBadge(status: string): string {
  if (status === "succeeded") return "badge-ok";
  if (status === "failed") return "badge-danger";
  return "badge-accent";
}

/** One severity count. The letter is shown; the full name is in the title and for screen readers. */
function Severity({
  letter,
  name,
  value,
  tone,
}: {
  letter: string;
  name: MsgKey;
  value: number;
  tone?: "danger" | "warn";
}) {
  const { t } = useLang();
  const cls = value > 0 && tone ? `badge-${tone}` : value > 0 ? "" : "opacity-60";
  return (
    <span className={`badge tabular ${cls}`} title={`${t(name)} ${value}`}>
      <span aria-hidden="true">{letter}</span>
      <span className="sr-only">{t(name)}</span> {value}
    </span>
  );
}

export function Scans({ role = "admin" }: { role?: Role }) {
  const { t } = useLang();
  const [settings, setSettings] = useState<ScanSettings | null>(null);
  const [scans, setScans] = useState<ArtifactScan[]>([]);
  const [cursor, setCursor] = useState("");
  const [repository, setRepository] = useState("");
  const [reference, setReference] = useState("");
  const [filter, setFilter] = useState("");
  const [timeout, setTimeoutValue] = useState("300");
  const [scanOnPush, setScanOnPush] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [detail, setDetail] = useState<string | null>(null);
  const loadSettings = useCallback(
    () =>
      api
        .getScanSettings()
        .then((s) => {
          setSettings(s);
          setTimeoutValue(String(s.timeoutSeconds));
          setScanOnPush(s.scanOnPush);
        })
        .catch((e) => setError(e instanceof ApiError ? e.message : String(e))),
    [],
  );
  const loadScans = useCallback(
    async (next = "", append = false, repo = "") => {
      setLoading(true);
      setError(null);
      try {
        const r = await api.listScans(next, repo);
        setScans((old) => (append ? [...old, ...r.scans] : r.scans));
        setCursor(r.nextCursor);
      } catch (e) {
        setError(e instanceof ApiError ? e.message : String(e));
      } finally {
        setLoading(false);
      }
    },
    [],
  );
  useEffect(() => {
    void loadSettings();
  }, [loadSettings]);
  useEffect(() => {
    void loadScans();
  }, [loadScans]);
  return (
    <div className="space-y-7">
      <div className="-mb-2">
        <PageHeader
          title={t("scanningTitle")}
          desc={t("scanningDesc")}
        />
      </div>
      <ErrorLine error={error} />
      {settings && (
        <div
          className={`callout ${settings.trivyConfigured ? "callout-ok" : "callout-warn"}`}
          role="status"
        >
          <div className="flex flex-wrap items-center gap-2">
            <strong className="callout-title">
              {settings.trivyConfigured
                ? t("trivyReady")
                : t("trivyUnavailable")}
            </strong>
            {settings.trivyConfigured && (
              <span
                className={`badge ${settings.trivyInsecure ? "badge-danger" : "badge-ok"}`}
              >
                {settings.trivyInsecure ? t("tlsInsecure") : t("tlsVerified")}
              </span>
            )}
          </div>
          <p className="mt-1 text-[13px] text-muted">
            {settings.trivyConfigured
              ? t("trivyReadyHint")
              : t("trivyUnavailableHint")}
          </p>
        </div>
      )}
      {settings && role === "admin" && (
        <section>
        <h2 className="section-title mb-3">{t("scanSettings")}</h2>
        <form
          className="panel p-5"
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            setError(null);
            try {
              const s = await api.updateScanSettings({
                scanOnPush,
                timeoutSeconds: Number(timeout),
              });
              setSettings(s);
            } catch (err) {
              setError(err instanceof ApiError ? err.message : String(err));
            } finally {
              setBusy(false);
            }
          }}
        >
          <div className="mb-4">
            <Toggle checked={scanOnPush} onChange={setScanOnPush} label={t("scanOnPush")} />
          </div>
          <Field label={t("scanTimeout")} hint="30–3600">
            <input
              className="field max-w-40"
              type="number"
              inputMode="numeric"
              min={30}
              max={3600}
              value={timeout}
              onChange={(e) => setTimeoutValue(e.target.value)}
            />
          </Field>
          <p className="-mt-1 mb-4 text-xs text-muted">{t("scanNonBlocking")}</p>
          <button
            className="btn btn-primary"
            disabled={busy || Number(timeout) < 30 || Number(timeout) > 3600}
          >
            {busy ? t("saving") : t("save")}
          </button>
        </form>
        </section>
      )}
      <section>
      <h2 className="section-title mb-3">{t("manualScan")}</h2>
      <form
        className="panel p-5"
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError(null);
          try {
            await api.triggerScan(repository, reference);
            setRepository("");
            setReference("");
            await loadScans("", false, filter);
          } catch (err) {
            setError(err instanceof ApiError ? err.message : String(err));
          } finally {
            setBusy(false);
          }
        }}
      >
        <div className="grid gap-x-4 sm:grid-cols-2">
          <Field label={t("repository")}>
            <input
              className="field"
              value={repository}
              onChange={(e) => setRepository(e.target.value)}
              placeholder="org/image"
              autoCapitalize="none"
              autoComplete="off"
              spellCheck={false}
            />
          </Field>
          <Field label={t("reference")}>
            <input
              className="field"
              value={reference}
              onChange={(e) => setReference(e.target.value)}
              placeholder="v1.0.0"
              autoCapitalize="none"
              autoComplete="off"
              spellCheck={false}
            />
          </Field>
        </div>
        <button
          className="btn btn-primary"
          disabled={
            busy || !settings?.trivyConfigured || !repository || !reference
          }
        >
          {busy ? t("starting") : t("startScan")}
        </button>
        {settings && !settings.trivyConfigured && (
          <p className="mt-2 text-xs text-danger">
            {t("manualScanUnavailable")}
          </p>
        )}
      </form>
      </section>
      <section>
        <div className="mb-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <h2 className="section-title">{t("scanHistory")}</h2>
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void loadScans("", false, filter);
            }}
          >
            <label className="sr-only" htmlFor="scan-filter">
              {t("filterRepository")}
            </label>
            <input
              id="scan-filter"
              className="field min-w-0 sm:w-72"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder={t("filterRepository")}
              autoCapitalize="none"
              autoComplete="off"
              spellCheck={false}
            />
            <button className="btn">{t("filter")}</button>
          </form>
        </div>
        {!loading && scans.length === 0 ? (
          <EmptyState>{t("noScans")}</EmptyState>
        ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table min-w-[920px]">
            <thead>
              <tr>
                <th>{t("ref")}</th>
                <th>{t("status")}</th>
                <th>{t("severityCounts")}</th>
                <th>{t("started")}</th>
                <th>{t("finished")}</th>
                <th className="text-right">{t("details")}</th>
              </tr>
            </thead>
            <tbody>
              {scans.map((scan) => (
                <tr key={scan.id}>
                  <td>
                    <span className="ident">
                      {scan.repository}
                      <span className="text-muted">:</span>
                      {scan.reference}
                    </span>
                  </td>
                  <td>
                    <span className={`badge ${statusBadge(scan.status)}`}>
                      {scan.status}
                    </span>
                    {scan.error && (
                      <p
                        className="mt-1 max-w-48 truncate text-xs text-danger"
                        title={scan.error}
                      >
                        {scan.error}
                      </p>
                    )}
                  </td>
                  <td>
                    <div className="flex gap-1">
                      <Severity letter="C" name="sevCritical" value={scan.criticalCount} tone="danger" />
                      <Severity letter="H" name="sevHigh" value={scan.highCount} tone="danger" />
                      <Severity letter="M" name="sevMedium" value={scan.mediumCount} tone="warn" />
                      <Severity letter="L" name="sevLow" value={scan.lowCount} />
                      <Severity letter="U" name="sevUnknown" value={scan.unknownCount} />
                    </div>
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(scan.startedAt)}>
                    {formatWhen(scan.startedAt ?? scan.createdAt)}
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(scan.finishedAt)}>
                    {formatWhen(scan.finishedAt)}
                  </td>
                  <td className="cell-actions">
                    <button type="button" className="btn btn-sm" onClick={() => setDetail(scan.id)}>
                      {t("viewDetails")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        )}
        {loading && <Loading />}
        {cursor && !loading && (
          <button
            type="button"
            className="btn mt-3"
            onClick={() => loadScans(cursor, true, filter)}
          >
            {t("loadMore")}
          </button>
        )}
      </section>
      {detail && <ScanDetail id={detail} onClose={() => setDetail(null)} />}
    </div>
  );
}
