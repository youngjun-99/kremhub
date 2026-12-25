import { Banner } from "@astryxdesign/core/Banner";
import { Heading, Text } from "@astryxdesign/core/Text";
import { ArrowUpRight } from "lucide-react";
import type { ReactNode } from "react";
import { useLang } from "../i18n";
import { Button, ICON, Page, PageHeader, Snippet } from "../ui";

const BACKUP_COMMAND = [
  "kremistry-backup backup --offline --output /backup/kremistry-YYYY-MM-DD",
  "  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db",
].join(" \\\n");

const VERIFY_COMMAND = "kremistry-backup verify --backup /backup/kremistry-YYYY-MM-DD";

const RESTORE_COMMAND = [
  "kremistry-backup restore --offline --confirm RESTORE",
  "  --backup /backup/kremistry-YYYY-MM-DD",
  "  --storage-root /var/lib/registry --sqlite /var/lib/registry/console.db",
].join(" \\\n");

function Step({ n, title, children }: { n: number; title: string; children: ReactNode }) {
  return (
    <li className="grid grid-cols-[28px_minmax(0,1fr)] gap-x-3 p-5">
      <span className="tabular text-[15px] font-semibold text-secondary" aria-hidden="true">
        {n}
      </span>
      <div className="flex min-w-0 flex-col gap-3">
        <Heading level={2} type="display-3" className="text-[15px]! leading-6!">
          {title}
        </Heading>
        {children}
      </div>
    </li>
  );
}

export function Backup() {
  const { t } = useLang();
  return (
    <Page>
      <PageHeader
        title={t("backupTitle")}
        desc={t("backupDesc")}
        actions={
          <Button
            label={t("operationsDocs")}
            endContent={<ArrowUpRight {...ICON} />}
            href="https://github.com/youngjun-99/kremistry/blob/main/docs/kremistry-operations.md"
            target="_blank"
            rel="noopener noreferrer"
          />
        }
      />
      <Banner status="warning" title={t("offlineOnly")} description={t("offlineOnlyHint")} />
      <ol className="panel divide-y divide-border">
        <Step n={1} title={t("stopWrites")}>
          <Text type="body" color="secondary" as="p">
            {t("stopWritesHint")}
          </Text>
        </Step>
        <Step n={2} title={t("createBackup")}>
          <Snippet code={BACKUP_COMMAND} />
        </Step>
        <Step n={3} title={t("verifyBackup")}>
          <Snippet code={VERIFY_COMMAND} />
        </Step>
        <Step n={4} title={t("restoreBackup")}>
          <Banner status="error" title={t("restoreWarn")} />
          <Snippet code={RESTORE_COMMAND} />
        </Step>
      </ol>
    </Page>
  );
}
