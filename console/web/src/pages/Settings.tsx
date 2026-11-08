import { useEffect, useState } from "react";
import { api, ApiError, type Settings as SettingsData, type User } from "../api";
import { useLang, type MsgKey } from "../i18n";
import { linkClick } from "../route";
import { ErrorLine, Field, Loading, Notice, PageHeader } from "../ui";
import { Robots } from "./Robots";
import { Sessions } from "./Sessions";
import { Users } from "./Users";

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

  const parsed = parseInt(raw, 10);
  const valid = !Number.isNaN(parsed) && parsed >= min && parsed <= max;
  const dirty = parsed !== value;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setDone(false);
    try {
      await onSave(parsed);
      setDone(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="panel max-w-md p-5">
      <ErrorLine error={error} />
      {done && !dirty && <Notice>{t("accountUpdatedOk")}</Notice>}
      <Field label={label} hint={`${hint} (${min}–${max})`}>
        <input
          className="field max-w-40"
          type="number"
          inputMode="numeric"
          min={min}
          max={max}
          value={raw}
          onChange={(e) => setRaw(e.target.value)}
          aria-invalid={!valid}
        />
      </Field>
      <button className="btn btn-primary mt-1" disabled={busy || !valid || !dirty}>
        {busy ? t("saving") : t("save")}
      </button>
    </form>
  );
}

function CleanupNow() {
  const { t } = useLang();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);

  return (
    <div className="panel max-w-md p-5">
      <ErrorLine error={error} />
      {result !== null && (
        <Notice>
          {t("cleanupDone")} <strong className="tabular">{result}</strong>
        </Notice>
      )}
      <button
        className="btn"
        disabled={busy}
        onClick={async () => {
          setBusy(true);
          setError(null);
          setResult(null);
          try {
            const r = await api.cleanupNow();
            setResult(r.deleted);
          } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
          } finally {
            setBusy(false);
          }
        }}
      >
        {busy ? t("starting") : t("cleanupNow")}
      </button>
    </div>
  );
}

const SUBTABS: { id: string; labelKey: MsgKey }[] = [
  { id: "users", labelKey: "subUsers" },
  { id: "robots", labelKey: "subRobots" },
  { id: "session", labelKey: "subSession" },
  { id: "maintenance", labelKey: "subMaintenance" },
];

export function Settings({ me, sub: requested }: { me: User; sub?: string }) {
  const { t } = useLang();
  const sub = SUBTABS.some((s) => s.id === requested) ? requested! : SUBTABS[0].id;
  const [settings, setSettings] = useState<SettingsData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .getSettings()
      .then(setSettings)
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);

  return (
    <div>
      <PageHeader title={t("settingsTitle")} desc={t("settingsDesc")} />

      <nav className="subnav mb-7" aria-label={t("settingsTitle")}>
        {SUBTABS.map(({ id, labelKey }) => (
          <a
            key={id}
            href={`/settings/${id}`}
            onClick={linkClick(`/settings/${id}`)}
            className="subtab"
            aria-current={sub === id ? "page" : undefined}
          >
            {t(labelKey)}
          </a>
        ))}
      </nav>

      <ErrorLine error={error} />

      {sub === "users" && <Users me={me} />}

      {sub === "robots" && <Robots />}

      {sub === "session" && (
        <div className="space-y-6">
          {settings === null ? (
            <Loading />
          ) : (
            <NumberSetting
              label={t("sessionTtl")}
              hint={t("sessionTtlHint")}
              value={settings.sessionIdleMinutes}
              min={settings.minIdleMinutes}
              max={settings.maxIdleMinutes}
              onSave={async (v) => setSettings(await api.updateSettings({ sessionIdleMinutes: v }))}
            />
          )}
          <Sessions />
        </div>
      )}

      {sub === "maintenance" &&
        (settings === null ? (
          <Loading />
        ) : (
          <div className="space-y-6">
            <NumberSetting
              label={t("repoMaxImages")}
              hint={t("repoMaxImagesHint")}
              value={settings.repoMaxImages}
              min={0}
              max={settings.maxRepoImages}
              onSave={async (v) => setSettings(await api.updateSettings({ repoMaxImages: v }))}
            />
            <NumberSetting
              label={t("logRetention")}
              hint={t("logRetentionHint")}
              value={settings.logRetentionDays}
              min={settings.minRetentionDays}
              max={settings.maxRetentionDays}
              onSave={async (v) => setSettings(await api.updateSettings({ logRetentionDays: v }))}
            />
            <CleanupNow />
          </div>
        ))}
    </div>
  );
}
