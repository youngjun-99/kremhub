import { useEffect, useState } from "react";
import { api, type Settings as SettingsData } from "../api";
import { useLang } from "../i18n";
import {
  Block,
  Button,
  ErrorLine,
  errorText,
  inRange,
  Loading,
  Notice,
  NumberField,
  Page,
  PageHeader,
} from "../ui";
import { Sessions } from "./Sessions";

/** One numeric setting backed by PUT /api/settings. */
function NumberSetting({
  label,
  hint,
  value,
  min,
  max,
  onSave,
}: {
  label: string;
  hint: string;
  value: number;
  min: number;
  max: number;
  onSave: (v: number) => Promise<void>;
}) {
  const { t } = useLang();
  const [raw, setRaw] = useState(String(value));
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => setRaw(String(value)), [value]);
  const valid = inRange(raw, min, max);
  const dirty = Number(raw) !== value;

  const submit = async () => {
    setBusy(true);
    setError(null);
    setDone(false);
    try {
      await onSave(Number(raw));
      setDone(true);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      className="flex flex-col gap-4 p-5"
      onSubmit={(event) => {
        event.preventDefault();
        if (valid && dirty && !busy) void submit();
      }}
    >
      <ErrorLine error={error} />
      {done && !dirty && <Notice>{t("accountUpdatedOk")}</Notice>}
      <div className="flex max-w-[640px] flex-col gap-4">
        <NumberField
          label={label}
          description={`${hint} (${min}–${max})`}
          min={min}
          max={max}
          value={raw}
          onChange={setRaw}
        />
        <div>
          <Button
            type="submit"
            label={busy ? t("saving") : t("save")}
            isLoading={busy}
            isDisabled={!valid || !dirty}
          />
        </div>
      </div>
    </form>
  );
}

function CleanupNow() {
  const { t } = useLang();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  return (
    <Block
      title={t("cleanupNow")}
      desc={t("cleanupHint")}
      actions={
        <Button
          label={busy ? t("starting") : t("cleanupNow")}
          isLoading={busy}
          onClick={async () => {
            setBusy(true);
            setError(null);
            setResult(null);
            try {
              setResult((await api.cleanupNow()).deleted);
            } catch (e) {
              setError(errorText(e));
            } finally {
              setBusy(false);
            }
          }}
        />
      }
    >
      <ErrorLine error={error} />
      {result !== null && <Notice>{`${t("cleanupDone")} ${result}`}</Notice>}
    </Block>
  );
}

function useSettings() {
  const [settings, setSettings] = useState<SettingsData | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    api
      .getSettings()
      .then(setSettings)
      .catch((e) => setError(errorText(e)));
  }, []);
  const save = async (change: Parameters<typeof api.updateSettings>[0]) =>
    setSettings(await api.updateSettings(change));
  return { settings, error, save };
}

export function SessionSettings() {
  const { t } = useLang();
  const { settings, error, save } = useSettings();
  return (
    <Page>
      <PageHeader title={t("sessionsTitle")} desc={t("sessionsDesc")} />
      <ErrorLine error={error} />
      <Sessions />
      {settings === null ? (
        !error && <Loading />
      ) : (
        <div className="panel">
          <NumberSetting
            label={t("sessionTtl")}
            hint={t("sessionTtlHint")}
            value={settings.sessionIdleMinutes}
            min={settings.minIdleMinutes}
            max={settings.maxIdleMinutes}
            onSave={(v) => save({ sessionIdleMinutes: v })}
          />
        </div>
      )}
    </Page>
  );
}

export function Maintenance() {
  const { t } = useLang();
  const { settings, error, save } = useSettings();
  return (
    <Page>
      <PageHeader title={t("subMaintenance")} desc={t("maintenanceDesc")} />
      <ErrorLine error={error} />
      {settings === null ? (
        !error && <Loading />
      ) : (
        <div className="panel divide-y divide-border">
          <NumberSetting
            label={t("repoMaxImages")}
            hint={t("repoMaxImagesHint")}
            value={settings.repoMaxImages}
            min={0}
            max={settings.maxRepoImages}
            onSave={(v) => save({ repoMaxImages: v })}
          />
          <NumberSetting
            label={t("logRetention")}
            hint={t("logRetentionHint")}
            value={settings.logRetentionDays}
            min={settings.minRetentionDays}
            max={settings.maxRetentionDays}
            onSave={(v) => save({ logRetentionDays: v })}
          />
        </div>
      )}
      <CleanupNow />
    </Page>
  );
}
