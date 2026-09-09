import { useEffect, useState } from "react";
import { api, ApiError, type Settings as SettingsData, type User } from "../api";
import { useLang, type MsgKey } from "../i18n";
import { ErrorLine, Field, Loading } from "../ui";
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
      {done && (
        <p className="mb-3 rounded-lg border border-ok/30 bg-ok/5 px-3 py-2 text-xs font-medium text-ok">
          {t("accountUpdatedOk")}
        </p>
      )}
      <Field label={label} hint={`${hint} (${min}–${max})`}>
        <input
          className="field"
          type="number"
          min={min}
          max={max}
          value={raw}
          onChange={(e) => setRaw(e.target.value)}
        />
      </Field>
      <button className="btn btn-primary mt-1" disabled={busy || !valid || !dirty}>
        {busy ? "…" : t("save")}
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
        <p className="mb-3 rounded-lg border border-ok/30 bg-ok/5 px-3 py-2 text-xs font-medium text-ok">
          {t("cleanupDone")} {result}
        </p>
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
        {busy ? "…" : t("cleanupNow")}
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

export function Settings({ me }: { me: User }) {
  const { t } = useLang();
  const [sub, setSub] = useState("users");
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
      <div className="mb-4">
        <h2 className="text-lg font-semibold text-ink">{t("settingsTitle")}</h2>
        <p className="mt-0.5 text-[13px] text-muted">{t("settingsDesc")}</p>
      </div>

      <div className="mb-6 flex gap-1">
        {SUBTABS.map(({ id, labelKey }) => (
          <button
            key={id}
            onClick={() => setSub(id)}
            className={`subtab ${sub === id ? "active" : ""}`}
          >
            {t(labelKey)}
          </button>
        ))}
      </div>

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
