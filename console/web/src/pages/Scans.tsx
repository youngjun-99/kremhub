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
import { useLang } from "../i18n";
import { ErrorLine, Field, Loading, Modal, Toggle } from "../ui";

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
    <Modal title={t("scanDetails")} onClose={onClose} wide>
      <ErrorLine error={error} />
      {!scan ? (
        <Loading />
      ) : (
        <div className="space-y-5">
          <dl className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
            <div>
              <dt className="microlabel">{t("status")}</dt>
              <dd className="mt-1">{scan.status}</dd>
            </div>
            <div>
              <dt className="microlabel">{t("started")}</dt>
              <dd className="mt-1">{formatDate(scan.startedAt)}</dd>
            </div>
            <div>
              <dt className="microlabel">{t("finished")}</dt>
              <dd className="mt-1">{formatDate(scan.finishedAt)}</dd>
            </div>
            <div>
              <dt className="microlabel">{t("digest")}</dt>
              <dd className="mt-1 truncate font-mono" title={scan.digest}>
                {scan.digest || "—"}
              </dd>
            </div>
          </dl>
          {scan.error && (
            <p className="rounded-lg border border-danger/30 bg-danger/5 p-3 text-xs text-danger">
              {scan.error}
            </p>
          )}
          <section>
            <h4 className="microlabel mb-2">{t("rawReport")}</h4>
            {scan.report ? (
              <pre className="max-h-80 overflow-auto whitespace-pre-wrap rounded-lg bg-raised p-3 text-xs">
                {prettyJSON(scan.report)}
              </pre>
            ) : (
              <p className="text-xs text-faint">{t("notAvailable")}</p>
            )}
          </section>
          <section>
            <div className="mb-2 flex items-center justify-between">
              <h4 className="microlabel">{t("cycloneSbom")}</h4>
              {scan.sbom && (
                <button
                  className="btn"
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
              <pre className="max-h-80 overflow-auto whitespace-pre-wrap rounded-lg bg-raised p-3 text-xs">
                {prettyJSON(scan.sbom)}
              </pre>
            ) : (
              <p className="text-xs text-faint">{t("notAvailable")}</p>
            )}
          </section>
        </div>
      )}
    </Modal>
  );
}

function Severity({
  label,
  value,
  danger,
}: {
  label: string;
  value: number;
  danger?: boolean;
}) {
  return (
    <span className={`badge ${danger && value > 0 ? "badge-danger" : ""}`}>
      {label} {value}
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
      <div>
        <h3 className="text-base font-semibold">{t("scanningTitle")}</h3>
        <p className="mt-0.5 text-[13px] text-muted">{t("scanningDesc")}</p>
      </div>
      <ErrorLine error={error} />
      {settings && (
        <div
          className={`rounded-xl border p-4 ${settings.trivyConfigured ? "border-ok/30 bg-ok/5" : "border-danger/40 bg-danger/5"}`}
          role="status"
        >
          <div className="flex flex-wrap items-center gap-2">
            <strong>
              {settings.trivyConfigured
                ? t("trivyReady")
                : t("trivyUnavailable")}
            </strong>
            <span
              className={`badge ${settings.trivyConfigured ? "badge-ok" : "badge-danger"}`}
            >
              {settings.trivyConfigured ? t("configured") : t("notConfigured")}
            </span>
            <span
              className={`badge ${settings.trivyInsecure ? "badge-danger" : "badge-ok"}`}
            >
              {settings.trivyInsecure ? t("tlsInsecure") : t("tlsVerified")}
            </span>
          </div>
          <p className="mt-2 text-xs text-muted">
            {settings.trivyConfigured
              ? t("trivyReadyHint")
              : t("trivyUnavailableHint")}
          </p>
        </div>
      )}
      {settings && role === "admin" && (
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
          <h4 className="mb-4 font-semibold">{t("scanSettings")}</h4>
          <div className="mb-4">
            <Toggle
              checked={scanOnPush}
              onChange={setScanOnPush}
              labelOn={t("scanOnPushOn")}
              labelOff={t("scanOnPushOff")}
            />
          </div>
          <Field label={t("scanTimeout")} hint="30–3600">
            <input
              className="field max-w-xs"
              type="number"
              min={30}
              max={3600}
              value={timeout}
              onChange={(e) => setTimeoutValue(e.target.value)}
            />
          </Field>
          <p className="mb-4 text-xs text-faint">{t("scanNonBlocking")}</p>
          <button
            className="btn btn-primary"
            disabled={busy || Number(timeout) < 30 || Number(timeout) > 3600}
          >
            {busy ? t("saving") : t("save")}
          </button>
        </form>
      )}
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
        <h4 className="mb-4 font-semibold">{t("manualScan")}</h4>
        <div className="grid gap-x-4 sm:grid-cols-2">
          <Field label={t("repository")}>
            <input
              className="field"
              value={repository}
              onChange={(e) => setRepository(e.target.value)}
              placeholder="org/image"
            />
          </Field>
          <Field label={t("reference")}>
            <input
              className="field"
              value={reference}
              onChange={(e) => setReference(e.target.value)}
              placeholder="v1.0.0"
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
      <section>
        <div className="mb-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <h4 className="font-semibold">{t("scanHistory")}</h4>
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
              className="field"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder={t("filterRepository")}
            />
            <button className="btn">{t("filter")}</button>
          </form>
        </div>
        <div className="panel overflow-x-auto">
          <table className="data-table min-w-[920px]">
            <thead>
              <tr>
                <th>{t("ref")}</th>
                <th>{t("status")}</th>
                <th>{t("severityCounts")}</th>
                <th>{t("started")}</th>
                <th>{t("finished")}</th>
                <th>{t("details")}</th>
              </tr>
            </thead>
            <tbody>
              {scans.map((scan) => (
                <tr key={scan.id}>
                  <td>
                    <span className="text-amber-hi">{scan.repository}</span>
                    <span className="text-faint">:</span>
                    {scan.reference}
                  </td>
                  <td>
                    <span
                      className={`badge ${scan.status === "succeeded" ? "badge-ok" : scan.status === "failed" ? "badge-danger" : "badge-amber"}`}
                    >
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
                      <Severity label="C" value={scan.criticalCount} danger />
                      <Severity label="H" value={scan.highCount} danger />
                      <Severity label="M" value={scan.mediumCount} />
                      <Severity label="L" value={scan.lowCount} />
                      <Severity label="U" value={scan.unknownCount} />
                    </div>
                  </td>
                  <td title={formatDate(scan.startedAt)}>
                    {formatWhen(scan.startedAt ?? scan.createdAt)}
                  </td>
                  <td title={formatDate(scan.finishedAt)}>
                    {formatWhen(scan.finishedAt)}
                  </td>
                  <td>
                    <button className="btn" onClick={() => setDetail(scan.id)}>
                      {t("viewDetails")}
                    </button>
                  </td>
                </tr>
              ))}
              {!loading && scans.length === 0 && (
                <tr>
                  <td colSpan={6} className="text-center text-muted">
                    {t("noScans")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        {loading && <Loading />}
        {cursor && !loading && (
          <button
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
