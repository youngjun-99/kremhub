import { useLang, type MsgKey } from "../i18n";
import { Icon } from "../icons";
import { useEffect } from "react";
import { linkClick, navigate } from "../route";
import { Callout, CopyButton, PageHeader } from "../ui";
import { StorageOperations } from "./StorageOperations";
import { Webhooks } from "./Webhooks";

const SUBTABS: Array<{
  id: "storage" | "webhooks" | "backup";
  label: MsgKey;
}> = [
  { id: "storage", label: "subStorageGc" },
  { id: "webhooks", label: "subWebhooks" },
  { id: "backup", label: "subBackup" },
];

const BACKUP_COMMAND = [
  "dotgan-backup backup --offline --output /backup/dotgan-YYYY-MM-DD",
  "  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db",
].join(" \\\n");

const VERIFY_COMMAND = "dotgan-backup verify --backup /backup/dotgan-YYYY-MM-DD";

const RESTORE_COMMAND = [
  "dotgan-backup restore --offline --confirm RESTORE",
  "  --backup /backup/dotgan-YYYY-MM-DD",
  "  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db",
].join(" \\\n");

function BackupHelp() {
  const { t } = useLang();
  return (
    <div>
      <PageHeader level={2} title={t("backupTitle")} desc={t("backupDesc")} />
      <Callout tone="warn" title={t("offlineOnly")}>
        {t("offlineOnlyHint")}
      </Callout>
      <ol className="mt-5 space-y-3">
        <li className="panel p-4">
          <h3 className="text-[14px] font-semibold">
            <span className="tabular mr-1.5 text-muted">1</span>
            {t("stopWrites")}
          </h3>
          <p className="mt-1 text-[13px] text-muted">{t("stopWritesHint")}</p>
        </li>
        <li className="panel p-4">
          <h3 className="text-[14px] font-semibold">
            <span className="tabular mr-1.5 text-muted">2</span>
            {t("createBackup")}
          </h3>
          <div className="mt-3 flex items-start gap-2">
            <pre className="block min-w-0 grow">{BACKUP_COMMAND}</pre>
            <CopyButton text={BACKUP_COMMAND} small />
          </div>
        </li>
        <li className="panel p-4">
          <h3 className="text-[14px] font-semibold">
            <span className="tabular mr-1.5 text-muted">3</span>
            {t("verifyBackup")}
          </h3>
          <div className="mt-3 flex items-start gap-2">
            <pre className="block min-w-0 grow">{VERIFY_COMMAND}</pre>
            <CopyButton text={VERIFY_COMMAND} small />
          </div>
        </li>
        <li className="panel p-4">
          <h3 className="text-[14px] font-semibold">
            <span className="tabular mr-1.5 text-muted">4</span>
            {t("restoreBackup")}
          </h3>
          <p className="mt-1 text-[13px] text-danger">{t("restoreWarn")}</p>
          <div className="mt-3 flex items-start gap-2">
            <pre className="block min-w-0 grow">{RESTORE_COMMAND}</pre>
            <CopyButton text={RESTORE_COMMAND} small />
          </div>
        </li>
      </ol>
      <a
        className="btn mt-5"
        href="https://github.com/youngjun-99/dotgan/blob/main/docs/dotgan-operations.md"
        target="_blank"
        rel="noopener noreferrer"
      >
        {t("operationsDocs")}
        <Icon name="external" />
      </a>
    </div>
  );
}

export function Operations({ sub: requested }: { sub?: string }) {
  const { t } = useLang();
  const sub = SUBTABS.find((item) => item.id === requested)?.id ?? SUBTABS[0].id;
  // Scanning moved to its own tab; keep old /operations/scans links working.
  useEffect(() => {
    if (requested === "scans") navigate("/scans", { replace: true });
  }, [requested]);
  return (
    <div>
      <PageHeader title={t("operationsTitle")} desc={t("operationsDesc")} />
      <nav className="subnav mb-7" aria-label={t("operationsTitle")}>
        {SUBTABS.map((item) => (
          <a
            key={item.id}
            href={`/operations/${item.id}`}
            onClick={linkClick(`/operations/${item.id}`)}
            className="subtab"
            aria-current={sub === item.id ? "page" : undefined}
          >
            {t(item.label)}
          </a>
        ))}
      </nav>
      {sub === "storage" && <StorageOperations />}
      {sub === "webhooks" && <Webhooks />}
      {sub === "backup" && <BackupHelp />}
    </div>
  );
}
