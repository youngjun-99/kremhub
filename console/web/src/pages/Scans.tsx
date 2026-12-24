import { Banner } from "@astryxdesign/core/Banner";
import { CodeBlock } from "@astryxdesign/core/CodeBlock";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Switch } from "@astryxdesign/core/Switch";
import { Heading, Text } from "@astryxdesign/core/Text";
import { Download } from "lucide-react";
import { type FormEvent, type ReactNode, useCallback, useEffect, useState } from "react";
import { api, formatDate, type ArtifactScan, type Role, type ScanSettings } from "../api";
import { useLang, type MsgKey } from "../i18n";
import {
  Actions,
  Block,
  Button,
  DataTable,
  ErrorLine,
  errorText,
  ICON,
  IdentInput,
  inRange,
  Loading,
  Modal,
  NumberField,
  Page,
  PageHeader,
  RunStatus,
  When,
} from "../ui";

function prettyJSON(value: string): string {
  try {
    return JSON.stringify(JSON.parse(value), null, 2);
  } catch {
    return value;
  }
}

function downloadJSON(value: string, name: string) {
  const url = URL.createObjectURL(new Blob([value], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

function Report({
  title,
  value,
  action,
}: {
  title: string;
  value: string | undefined;
  action?: ReactNode;
}) {
  const { t } = useLang();
  return (
    <section className="flex flex-col gap-2">
      <div className="flex min-h-8 items-center justify-between gap-3">
        <Heading level={3}>{title}</Heading>
        {value && action}
      </div>
      {value ? (
        <CodeBlock
          code={prettyJSON(value)}
          language="json"
          hasCopyButton={false}
          hasLanguageLabel={false}
          isWrapped
          maxHeight={320}
          width="100%"
        />
      ) : (
        <Text type="supporting">{t("notAvailable")}</Text>
      )}
    </section>
  );
}

function ScanDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useLang();
  const [scan, setScan] = useState<ArtifactScan | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    api
      .getScan(id)
      .then((r) => setScan(r.scan))
      .catch((e) => setError(errorText(e)));
  }, [id]);
  return (
    <Modal
      wide
      title={t("scanDetails")}
      subtitle={scan ? `${scan.repository}:${scan.reference}` : undefined}
      onClose={onClose}
    >
      <ErrorLine error={error} />
      {!scan ? (
        !error && <Loading />
      ) : (
        <>
          <MetadataList>
            <MetadataListItem label={t("status")}>
              <RunStatus value={scan.status} />
            </MetadataListItem>
            <MetadataListItem label={t("started")}>{formatDate(scan.startedAt)}</MetadataListItem>
            <MetadataListItem label={t("finished")}>{formatDate(scan.finishedAt)}</MetadataListItem>
            <MetadataListItem label={t("digest")}>
              <span className="ident break-all">{scan.digest || "—"}</span>
            </MetadataListItem>
          </MetadataList>
          <ErrorLine error={scan.error || null} />
          <Report title={t("rawReport")} value={scan.report} />
          <Report
            title={t("cycloneSbom")}
            value={scan.sbom}
            action={
              <Button
                size="sm"
                label={t("download")}
                icon={<Download {...ICON} />}
                onClick={() =>
                  downloadJSON(
                    scan.sbom!,
                    `${scan.repository.replaceAll("/", "-")}-${scan.reference}-sbom.cdx.json`,
                  )
                }
              />
            }
          />
        </>
      )}
    </Modal>
  );
}

const SEVERITIES: Array<{ letter: string; name: MsgKey; count: keyof ArtifactScan; tone: string }> = [
  { letter: "C", name: "sevCritical", count: "criticalCount", tone: "text-(--color-text-red) font-semibold" },
  { letter: "H", name: "sevHigh", count: "highCount", tone: "text-(--color-text-red) font-semibold" },
  { letter: "M", name: "sevMedium", count: "mediumCount", tone: "text-(--color-text-yellow) font-semibold" },
  { letter: "L", name: "sevLow", count: "lowCount", tone: "text-primary" },
  { letter: "U", name: "sevUnknown", count: "unknownCount", tone: "text-primary" },
];

/** Findings per severity. The letter is shown; the full name is for hover and screen readers. */
function Findings({ scan }: { scan: ArtifactScan }) {
  const { t } = useLang();
  return (
    <span className="tabular inline-flex gap-3">
      {SEVERITIES.map(({ letter, name, count, tone }) => {
        const value = scan[count] as number;
        return (
          <span
            key={letter}
            className={`min-w-8 whitespace-nowrap ${value > 0 ? tone : "text-secondary"}`}
            title={`${t(name)} ${value}`}
          >
            <span aria-hidden="true">{letter}</span>
            <span className="sr-only">{t(name)}</span> {value}
          </span>
        );
      })}
    </span>
  );
}

function onSubmit(work: () => unknown) {
  return (event: FormEvent) => {
    event.preventDefault();
    void work();
  };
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
  const [busy, setBusy] = useState<"settings" | "scan" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [detail, setDetail] = useState<string | null>(null);

  useEffect(() => {
    api
      .getScanSettings()
      .then((s) => {
        setSettings(s);
        setTimeoutValue(String(s.timeoutSeconds));
        setScanOnPush(s.scanOnPush);
      })
      .catch((e) => setError(errorText(e)));
  }, []);

  const loadScans = useCallback(async (next = "", append = false, repo = "") => {
    setLoading(true);
    setError(null);
    try {
      const r = await api.listScans(next, repo);
      setScans((old) => (append ? [...old, ...r.scans] : r.scans));
      setCursor(r.nextCursor);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    void loadScans();
  }, [loadScans]);

  const attempt = async (kind: "settings" | "scan", work: () => Promise<unknown>) => {
    setBusy(kind);
    setError(null);
    try {
      await work();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(null);
    }
  };

  return (
    <Page>
      <PageHeader title={t("scanningTitle")} desc={t("scanningDesc")} />
      <ErrorLine error={error} />
      {settings && (!settings.trivyConfigured || settings.trivyInsecure) && (
        <Banner
          status="warning"
          title={settings.trivyConfigured ? t("tlsInsecure") : t("trivyUnavailable")}
          description={settings.trivyConfigured ? undefined : t("trivyUnavailableHint")}
        />
      )}

      <Block title={t("manualScan")}>
        <form
          className="panel flex flex-col gap-4 p-5 md:flex-row md:items-end"
          onSubmit={onSubmit(() =>
            attempt("scan", async () => {
              await api.triggerScan(repository, reference);
              setRepository("");
              setReference("");
              await loadScans("", false, filter);
            }),
          )}
        >
          <div className="grow">
            <IdentInput
              label={t("repository")}
              placeholder="org/image"
              value={repository}
              onChange={setRepository}
              width="100%"
            />
          </div>
          <div className="md:w-56">
            <IdentInput
              label={t("reference")}
              placeholder="v1.0.0"
              value={reference}
              onChange={setReference}
              width="100%"
            />
          </div>
          <Button
            type="submit"
            variant="primary"
            label={busy === "scan" ? t("starting") : t("startScan")}
            isLoading={busy === "scan"}
            isDisabled={!settings?.trivyConfigured || !repository || !reference}
          />
        </form>
      </Block>

      <Block
        title={t("scanHistory")}
        actions={
          <form
            className="flex w-full gap-2 sm:w-auto"
            onSubmit={onSubmit(() => loadScans("", false, filter))}
          >
            <div className="grow sm:w-72">
              <IdentInput
                label={t("filterRepository")}
                isLabelHidden
                placeholder={t("filterRepository")}
                value={filter}
                onChange={setFilter}
                width="100%"
              />
            </div>
            <Button type="submit" label={t("filter")} />
          </form>
        }
      >
        {loading && scans.length === 0 ? (
          <Loading />
        ) : (
          <DataTable
            label={t("scanHistory")}
            rows={scans}
            rowKey={(scan) => scan.id}
            empty={t("noScans")}
            columns={[
              {
                key: "ref",
                header: t("ref"),
                cell: (scan) => (
                  <span className="ident">
                    {scan.repository}:{scan.reference}
                  </span>
                ),
              },
              {
                key: "status",
                header: t("status"),
                cell: (scan) => (
                  <span className="flex max-w-56 flex-col">
                    <RunStatus value={scan.status} />
                    {scan.error && (
                      <span className="truncate text-xs text-(--color-text-red)" title={scan.error}>
                        {scan.error}
                      </span>
                    )}
                  </span>
                ),
              },
              { key: "findings", header: t("severityCounts"), cell: (scan) => <Findings scan={scan} /> },
              {
                key: "started",
                header: t("started"),
                cell: (scan) => <When at={scan.startedAt ?? scan.createdAt} />,
              },
              { key: "finished", header: t("finished"), cell: (scan) => <When at={scan.finishedAt} /> },
            ]}
            actions={(scan) => (
              <Actions
                target={`${scan.repository}:${scan.reference}`}
                primary={[{ label: t("viewDetails"), run: () => setDetail(scan.id) }]}
              />
            )}
          />
        )}
        {cursor && (
          <div className="flex justify-center">
            <Button
              label={t("loadMore")}
              isLoading={loading}
              onClick={() => loadScans(cursor, true, filter)}
            />
          </div>
        )}
      </Block>

      {settings && role === "admin" && (
        <Block title={t("scanSettings")} desc={t("scanNonBlocking")}>
          <form
            className="panel flex flex-col items-start gap-5 p-5"
            onSubmit={onSubmit(() =>
              attempt("settings", async () =>
                setSettings(
                  await api.updateScanSettings({ scanOnPush, timeoutSeconds: Number(timeout) }),
                ),
              ),
            )}
          >
            <Switch label={t("scanOnPush")} value={scanOnPush} onChange={setScanOnPush} />
            <NumberField
              label={t("scanTimeout")}
              description="30–3600"
              min={30}
              max={3600}
              value={timeout}
              onChange={setTimeoutValue}
            />
            <Button
              type="submit"
              label={busy === "settings" ? t("saving") : t("save")}
              isLoading={busy === "settings"}
              isDisabled={
                !inRange(timeout, 30, 3600) ||
                (scanOnPush === settings.scanOnPush && Number(timeout) === settings.timeoutSeconds)
              }
            />
          </form>
        </Block>
      )}
      {detail && <ScanDetail id={detail} onClose={() => setDetail(null)} />}
    </Page>
  );
}
