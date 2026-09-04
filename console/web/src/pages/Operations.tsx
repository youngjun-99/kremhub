import { useState } from "react";
import { useLang, type MsgKey } from "../i18n";
import { CopyButton } from "../ui";
import { Scans } from "./Scans";
import { StorageOperations } from "./StorageOperations";
import { Webhooks } from "./Webhooks";

const SUBTABS: Array<{
  id: "storage" | "webhooks" | "scans" | "backup";
  label: MsgKey;
}> = [
  { id: "storage", label: "subStorageGc" },
  { id: "webhooks", label: "subWebhooks" },
  { id: "scans", label: "subScanning" },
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
      <h3 className="text-base font-semibold">{t("backupTitle")}</h3>
      <p className="mt-1 text-[13px] text-muted">{t("backupDesc")}</p>
      <div className="mt-5 rounded-xl border border-amber/30 bg-amber/5 p-4 text-sm leading-relaxed">
        <strong>{t("offlineOnly")}</strong>
        <p className="mt-1 text-muted">{t("offlineOnlyHint")}</p>
      </div>
      <ol className="mt-5 space-y-4">
        <li className="panel p-4">
          <strong>1. {t("stopWrites")}</strong>
          <p className="mt-1 text-xs text-muted">{t("stopWritesHint")}</p>
        </li>
        <li className="panel p-4">
          <strong>2. {t("createBackup")}</strong>
          <div className="mt-3 flex items-start gap-2">
            <pre className="min-w-0 grow overflow-auto rounded-lg bg-raised p-3 text-xs">
              {BACKUP_COMMAND}
            </pre>
            <CopyButton text={BACKUP_COMMAND} />
          </div>
        </li>
        <li className="panel p-4">
          <strong>3. {t("verifyBackup")}</strong>
          <div className="mt-3 flex items-start gap-2">
            <pre className="min-w-0 grow overflow-auto rounded-lg bg-raised p-3 text-xs">
              {VERIFY_COMMAND}
            </pre>
            <CopyButton text={VERIFY_COMMAND} />
          </div>
        </li>
        <li className="panel p-4">
          <strong>4. {t("restoreBackup")}</strong>
          <p className="mt-1 text-xs text-danger">{t("restoreWarn")}</p>
          <div className="mt-3 flex items-start gap-2">
            <pre className="min-w-0 grow overflow-auto rounded-lg bg-raised p-3 text-xs">
              {RESTORE_COMMAND}
            </pre>
            <CopyButton text={RESTORE_COMMAND} />
          </div>
        </li>
      </ol>
      <a
        className="btn mt-5"
        href="https://github.com/youngjun-99/dotgan/blob/main/docs/dotgan-operations.md"
        target="_blank"
        rel="noreferrer"
      >
        {t("operationsDocs")} ↗
      </a>
    </div>
  );
}

export function Operations() {
  const { t } = useLang();
  const [sub, setSub] = useState<(typeof SUBTABS)[number]["id"]>("storage");
  return (
    <div>
      <div className="mb-4">
        <h2 className="text-lg font-semibold">{t("operationsTitle")}</h2>
        <p className="mt-0.5 text-[13px] text-muted">{t("operationsDesc")}</p>
      </div>
      <div
        className="scrollbar-none mb-7 flex gap-1 overflow-x-auto"
        role="tablist"
        aria-label={t("operationsTitle")}
      >
        {SUBTABS.map((item) => (
          <button
            key={item.id}
            role="tab"
            aria-selected={sub === item.id}
            className={`subtab ${sub === item.id ? "active" : ""}`}
            onClick={() => setSub(item.id)}
          >
            {t(item.label)}
          </button>
        ))}
      </div>
      {sub === "storage" && <StorageOperations />}
      {sub === "webhooks" && <Webhooks />}
      {sub === "scans" && <Scans />}
      {sub === "backup" && <BackupHelp />}
    </div>
  );
}
