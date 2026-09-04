import { useCallback, useEffect, useState } from "react";
import {
  api,
  ApiError,
  formatDate,
  formatWhen,
  type WebhookDelivery,
  type WebhookEndpoint,
  type WebhookEvent,
  type WebhookInput,
} from "../api";
import { useLang } from "../i18n";
import {
  Confirm,
  CopyButton,
  EmptyState,
  ErrorLine,
  Field,
  Loading,
  Modal,
  Toggle,
} from "../ui";

const EVENTS: WebhookEvent[] = ["push", "delete", "retention", "gc", "scan"];

function SecretReveal({
  name,
  secret,
  onClose,
}: {
  name: string;
  secret: string;
  onClose: () => void;
}) {
  const { t } = useLang();
  return (
    <Modal title={`${t("signingSecret")} // ${name}`}>
      <p className="mb-4 rounded-lg border border-amber/30 bg-amber/5 p-3 text-xs font-medium text-amber">
        {t("webhookSecretOnce")}
      </p>
      <div className="flex gap-2">
        <code className="snippet grow select-all break-all">{secret}</code>
        <CopyButton text={secret} />
      </div>
      <button className="btn btn-primary mt-5 w-full" onClick={onClose}>
        {t("storedItClose")}
      </button>
    </Modal>
  );
}

function WebhookModal({
  endpoint,
  onClose,
  onSaved,
  onSecret,
}: {
  endpoint?: WebhookEndpoint;
  onClose: () => void;
  onSaved: () => void;
  onSecret: (name: string, secret: string) => void;
}) {
  const { t } = useLang();
  const [name, setName] = useState(endpoint?.name ?? "");
  const [url, setURL] = useState(endpoint?.url ?? "");
  const [events, setEvents] = useState<WebhookEvent[]>(
    endpoint?.events ?? ["push"],
  );
  const [enabled, setEnabled] = useState(endpoint?.enabled ?? true);
  const [allowPrivate, setAllowPrivate] = useState(
    endpoint?.allowPrivate ?? false,
  );
  const [timeout, setTimeoutValue] = useState(
    String(endpoint?.timeoutSeconds ?? 10),
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const toggleEvent = (event: WebhookEvent) =>
    setEvents((old) =>
      old.includes(event) ? old.filter((e) => e !== event) : [...old, event],
    );
  return (
    <Modal
      title={endpoint ? t("editWebhook") : t("createWebhook")}
      onClose={onClose}
      wide
    >
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError(null);
          const input: WebhookInput = {
            name,
            url,
            events,
            enabled,
            allowPrivate,
            timeoutSeconds: Number(timeout),
          };
          try {
            if (endpoint) await api.updateWebhook(endpoint.id, input);
            else {
              const r = await api.createWebhook(input);
              onSecret(r.endpoint.name, r.signingSecret);
            }
            onSaved();
            onClose();
          } catch (err) {
            setError(err instanceof ApiError ? err.message : String(err));
            setBusy(false);
          }
        }}
      >
        <ErrorLine error={error} />
        <div className="grid gap-x-4 sm:grid-cols-2">
          <Field label={t("name")}>
            <input
              className="field"
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoFocus
            />
          </Field>
          <Field label={t("timeoutSeconds")} hint="1–30">
            <input
              className="field"
              type="number"
              min={1}
              max={30}
              value={timeout}
              onChange={(e) => setTimeoutValue(e.target.value)}
            />
          </Field>
        </div>
        <Field label={t("webhookUrl")}>
          <input
            className="field"
            type="url"
            value={url}
            onChange={(e) => setURL(e.target.value)}
            placeholder="https://hooks.example.com/dotgan"
          />
        </Field>
        <fieldset className="mb-4">
          <legend className="microlabel mb-2">{t("events")}</legend>
          <div className="flex flex-wrap gap-2">
            {EVENTS.map((event) => (
              <label key={event} className="badge cursor-pointer py-2">
                <input
                  type="checkbox"
                  className="mr-2 accent-amber"
                  checked={events.includes(event)}
                  onChange={() => toggleEvent(event)}
                />
                {t(`event_${event}` as "event_push")}
              </label>
            ))}
          </div>
        </fieldset>
        <div className="mb-4 flex flex-wrap gap-2">
          <Toggle
            checked={enabled}
            onChange={setEnabled}
            labelOn={t("enabled")}
            labelOff={t("disabled")}
          />
          <Toggle
            checked={allowPrivate}
            onChange={setAllowPrivate}
            labelOn={t("privateAllowed")}
            labelOff={t("publicOnly")}
          />
        </div>
        {allowPrivate && (
          <div
            className="mb-4 rounded-lg border border-danger/40 bg-danger/5 p-3 text-xs leading-relaxed text-danger"
            role="alert"
          >
            <strong>{t("ssrfWarningTitle")}</strong> {t("ssrfWarning")}
          </div>
        )}
        <button
          className="btn btn-primary w-full"
          disabled={
            busy ||
            !name ||
            !url ||
            events.length === 0 ||
            Number(timeout) < 1 ||
            Number(timeout) > 30
          }
        >
          {busy ? t("saving") : t("save")}
        </button>
      </form>
    </Modal>
  );
}

function Deliveries({ endpoint }: { endpoint: WebhookEndpoint }) {
  const { t } = useLang();
  const [items, setItems] = useState<WebhookDelivery[]>([]);
  const [cursor, setCursor] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [expanded, setExpanded] = useState<string | null>(null);
  const load = useCallback(
    async (next = "", append = false) => {
      setLoading(true);
      setError(null);
      try {
        const r = await api.listWebhookDeliveries(endpoint.id, next);
        setItems((old) => (append ? [...old, ...r.deliveries] : r.deliveries));
        setCursor(r.nextCursor);
      } catch (e) {
        setError(e instanceof ApiError ? e.message : String(e));
      } finally {
        setLoading(false);
      }
    },
    [endpoint.id],
  );
  useEffect(() => {
    void load();
  }, [load]);
  return (
    <div className="mt-4 border-t border-line pt-4">
      <div className="mb-3 flex items-center justify-between">
        <h4 className="font-semibold">{t("deliveryHistory")}</h4>
        <button className="btn" onClick={() => load()}>
          {t("refresh")}
        </button>
      </div>
      <ErrorLine error={error} />
      <div className="overflow-x-auto">
        <table className="data-table min-w-[760px]">
          <thead>
            <tr>
              <th>{t("event")}</th>
              <th>{t("status")}</th>
              <th>{t("attempts")}</th>
              <th>{t("responseCode")}</th>
              <th>{t("created")}</th>
              <th>{t("details")}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id}>
                <td>{item.eventType}</td>
                <td>
                  <span
                    className={`badge ${item.status === "delivered" ? "badge-ok" : item.status === "failed" ? "badge-danger" : "badge-amber"}`}
                  >
                    {item.status}
                  </span>
                </td>
                <td>{item.attempts}</td>
                <td>{item.responseCode ?? "—"}</td>
                <td title={formatDate(item.createdAt)}>
                  {formatWhen(item.createdAt)}
                </td>
                <td>
                  <button
                    className="text-amber-hi hover:underline"
                    onClick={() =>
                      setExpanded(expanded === item.id ? null : item.id)
                    }
                  >
                    {expanded === item.id ? t("hideDetails") : t("viewDetails")}
                  </button>
                  {expanded === item.id && (
                    <div className="mt-2 max-w-xl space-y-2">
                      <dl className="text-xs text-muted">
                        <dt>{t("lastError")}</dt>
                        <dd className="text-danger">{item.error || "—"}</dd>
                        <dt className="mt-1">{t("nextAttempt")}</dt>
                        <dd>{formatDate(item.nextAttemptAt)}</dd>
                        <dt className="mt-1">{t("delivered")}</dt>
                        <dd>{formatDate(item.deliveredAt)}</dd>
                      </dl>
                      <pre className="max-h-64 overflow-auto whitespace-pre-wrap rounded-lg bg-raised p-3 text-xs">
                        {item.payload}
                      </pre>
                    </div>
                  )}
                </td>
              </tr>
            ))}
            {!loading && items.length === 0 && (
              <tr>
                <td colSpan={6} className="text-center text-muted">
                  {t("noDeliveries")}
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
    </div>
  );
}

export function Webhooks() {
  const { t } = useLang();
  const [endpoints, setEndpoints] = useState<WebhookEndpoint[] | null>(null);
  const [editing, setEditing] = useState<WebhookEndpoint | "new" | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [reveal, setReveal] = useState<{ name: string; secret: string } | null>(
    null,
  );
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(
    () =>
      api
        .listWebhooks()
        .then((r) => {
          setEndpoints(r.endpoints);
          setError(null);
        })
        .catch((e) => setError(e instanceof ApiError ? e.message : String(e))),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);
  const updateEnabled = async (endpoint: WebhookEndpoint) => {
    try {
      await api.updateWebhook(endpoint.id, {
        name: endpoint.name,
        url: endpoint.url,
        events: endpoint.events,
        enabled: !endpoint.enabled,
        allowPrivate: endpoint.allowPrivate,
        timeoutSeconds: endpoint.timeoutSeconds,
      });
      load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    }
  };
  return (
    <div>
      <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h3 className="text-base font-semibold">{t("webhooksTitle")}</h3>
          <p className="mt-0.5 text-[13px] text-muted">{t("webhooksDesc")}</p>
        </div>
        <button className="btn btn-primary" onClick={() => setEditing("new")}>
          {t("addWebhook")}
        </button>
      </div>
      <ErrorLine error={error} />
      {endpoints === null ? (
        <Loading />
      ) : endpoints.length === 0 ? (
        <EmptyState>{t("webhooksEmpty")}</EmptyState>
      ) : (
        <div className="space-y-3">
          {endpoints.map((endpoint) => (
            <article className="panel p-4" key={endpoint.id}>
              <div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <h4 className="font-semibold">{endpoint.name}</h4>
                    <span
                      className={`badge ${endpoint.enabled ? "badge-ok" : ""}`}
                    >
                      {endpoint.enabled ? t("enabled") : t("disabled")}
                    </span>
                    {endpoint.allowPrivate && (
                      <span className="badge badge-danger">
                        {t("privateAllowed")}
                      </span>
                    )}
                  </div>
                  <p
                    className="mt-1 truncate font-mono text-xs text-muted"
                    title={endpoint.url}
                  >
                    {endpoint.url}
                  </p>
                  <div className="mt-2 flex flex-wrap gap-1">
                    {endpoint.events.map((event) => (
                      <span className="badge" key={event}>
                        {event}
                      </span>
                    ))}
                    <span className="badge">{endpoint.timeoutSeconds}s</span>
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  <button
                    className="btn"
                    onClick={() =>
                      setSelected(selected === endpoint.id ? null : endpoint.id)
                    }
                  >
                    {t("deliveries")}
                  </button>
                  <button className="btn" onClick={() => setEditing(endpoint)}>
                    {t("edit")}
                  </button>
                  <button
                    className="btn"
                    onClick={() => updateEnabled(endpoint)}
                  >
                    {endpoint.enabled ? t("disable") : t("enable")}
                  </button>
                  <Confirm
                    action={t("rotate")}
                    message={t("rotateWebhookWarn")}
                    onConfirm={async () => {
                      try {
                        const r = await api.rotateWebhook(endpoint.id);
                        setReveal({
                          name: endpoint.name,
                          secret: r.signingSecret,
                        });
                      } catch (e) {
                        setError(e instanceof ApiError ? e.message : String(e));
                      }
                    }}
                  />
                  <Confirm
                    action={t("delete")}
                    message={t("deleteWebhookWarn")}
                    danger
                    onConfirm={async () => {
                      try {
                        await api.deleteWebhook(endpoint.id);
                        if (selected === endpoint.id) setSelected(null);
                        load();
                      } catch (e) {
                        setError(e instanceof ApiError ? e.message : String(e));
                      }
                    }}
                  />
                </div>
              </div>
              {selected === endpoint.id && <Deliveries endpoint={endpoint} />}
            </article>
          ))}
        </div>
      )}
      {editing && (
        <WebhookModal
          endpoint={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onSaved={load}
          onSecret={(name, secret) => setReveal({ name, secret })}
        />
      )}
      {reveal && <SecretReveal {...reveal} onClose={() => setReveal(null)} />}
    </div>
  );
}
