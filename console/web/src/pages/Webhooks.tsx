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
import { Icon } from "../icons";
import {
  Callout,
  Confirm,
  CopyButton,
  EmptyState,
  ErrorLine,
  Field,
  Loading,
  Modal,
  PageHeader,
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
    <Modal title={t("signingSecret")} subtitle={name}>
      <Callout tone="warn" className="mb-4">
        {t("webhookSecretOnce")}
      </Callout>
      <div className="flex items-center gap-2">
        <code className="snippet min-w-0 grow select-all break-all">{secret}</code>
        <CopyButton text={secret} />
      </div>
      <button type="button" className="btn btn-primary mt-5 w-full" onClick={onClose}>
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
              inputMode="numeric"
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
            autoCapitalize="none"
            autoComplete="off"
            spellCheck={false}
          />
        </Field>
        <fieldset className="mb-4">
          <legend className="microlabel mb-2">{t("events")}</legend>
          <div className="flex flex-wrap gap-2">
            {EVENTS.map((event) => (
              <label
                key={event}
                className="inline-flex min-h-9 cursor-pointer items-center gap-2 rounded-lg border border-line px-3 text-[13px] font-medium has-[:checked]:border-accent has-[:checked]:bg-accent/5"
              >
                <input
                  type="checkbox"
                  className="accent-primary-600"
                  checked={events.includes(event)}
                  onChange={() => toggleEvent(event)}
                />
                {t(`event_${event}` as "event_push")}
              </label>
            ))}
          </div>
        </fieldset>
        <div className="mb-4 flex flex-wrap gap-x-6 gap-y-2">
          <Toggle checked={enabled} onChange={setEnabled} label={t("enabled")} />
          <Toggle checked={allowPrivate} onChange={setAllowPrivate} label={t("allowPrivate")} />
        </div>
        {allowPrivate && (
          <div role="alert" className="mb-4">
            <Callout tone="danger" title={t("ssrfWarningTitle")}>
              {t("ssrfWarning")}
            </Callout>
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
      <div className="mb-3 flex items-center justify-between gap-3">
        <h4 className="text-[14px] font-semibold">{t("deliveryHistory")}</h4>
        <button type="button" className="btn btn-sm" onClick={() => load()}>
          <Icon name="refresh" />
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
                <td className="font-mono text-[12.5px]">{item.eventType}</td>
                <td>
                  <span
                    className={`badge ${item.status === "delivered" ? "badge-ok" : item.status === "failed" ? "badge-danger" : "badge-warn"}`}
                  >
                    {item.status}
                  </span>
                </td>
                <td>{item.attempts}</td>
                <td>{item.responseCode ?? "—"}</td>
                <td className="cell-nowrap text-muted" title={formatDate(item.createdAt)}>
                  {formatWhen(item.createdAt)}
                </td>
                <td>
                  <button
                    type="button"
                    aria-expanded={expanded === item.id}
                    className="font-medium text-accent underline-offset-2 hover:underline"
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
                      <pre className="block max-h-64 whitespace-pre-wrap">{item.payload}</pre>
                    </div>
                  )}
                </td>
              </tr>
            ))}
            {!loading && items.length === 0 && (
              <tr>
                <td colSpan={6} className="py-8 text-center text-muted">
                  {t("noDeliveries")}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      {loading && <Loading />}
      {cursor && !loading && (
        <button type="button" className="btn mt-3" onClick={() => load(cursor, true)}>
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
      <PageHeader
        level={2}
        title={t("webhooksTitle")}
        desc={t("webhooksDesc")}
        actions={
          <button type="button" className="btn btn-primary" onClick={() => setEditing("new")}>
            <Icon name="plus" />
            {t("addWebhook")}
          </button>
        }
      />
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
                    <h3 className="text-[14px] font-semibold">{endpoint.name}</h3>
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
                        {t(`event_${event}` as "event_push")}
                      </span>
                    ))}
                    <span className="badge tabular" title={t("timeoutSeconds")}>
                      {endpoint.timeoutSeconds}s
                    </span>
                  </div>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <button
                    type="button"
                    className="btn btn-sm"
                    aria-expanded={selected === endpoint.id}
                    onClick={() =>
                      setSelected(selected === endpoint.id ? null : endpoint.id)
                    }
                  >
                    {t("deliveries")}
                  </button>
                  <button type="button" className="btn btn-sm" onClick={() => setEditing(endpoint)}>
                    {t("edit")}
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => updateEnabled(endpoint)}
                  >
                    {endpoint.enabled ? t("disable") : t("enable")}
                  </button>
                  <Confirm
                    action={t("rotate")}
                    message={t("rotateWebhookWarn")}
                    target={endpoint.name}
                    small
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
                    target={endpoint.name}
                    danger
                    small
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
