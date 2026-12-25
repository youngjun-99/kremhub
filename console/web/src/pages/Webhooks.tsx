import { Banner } from "@astryxdesign/core/Banner";
import { CheckboxInput } from "@astryxdesign/core/CheckboxInput";
import { CodeBlock } from "@astryxdesign/core/CodeBlock";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Switch } from "@astryxdesign/core/Switch";
import { Heading, Text } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Plus, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import {
  api,
  formatDate,
  type WebhookDelivery,
  type WebhookEndpoint,
  type WebhookEvent,
  type WebhookInput,
} from "../api";
import { useLang } from "../i18n";
import {
  Actions,
  Button,
  DataTable,
  EmptyState,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  inRange,
  Loading,
  NumberField,
  Page,
  PageHeader,
  RevealDialog,
  RunStatus,
  Snippet,
  Status,
  When,
} from "../ui";

const EVENTS: WebhookEvent[] = ["push", "delete", "retention", "gc", "scan"];

function WebhookDialog({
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
  const [events, setEvents] = useState<WebhookEvent[]>(endpoint?.events ?? ["push"]);
  const [enabled, setEnabled] = useState(endpoint?.enabled ?? true);
  const [allowPrivate, setAllowPrivate] = useState(endpoint?.allowPrivate ?? false);
  const [timeout, setTimeoutValue] = useState(String(endpoint?.timeoutSeconds ?? 10));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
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
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      wide
      title={endpoint ? t("editWebhook") : t("createWebhook")}
      submitLabel={busy ? t("saving") : t("save")}
      isBusy={busy}
      isDisabled={!name || !url || events.length === 0 || !inRange(timeout, 1, 30)}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <TextInput label={t("name")} value={name} onChange={setName} hasAutoFocus />
      <TextInput
        type="url"
        label={t("webhookUrl")}
        placeholder="https://hooks.example.com/kremistry"
        value={url}
        onChange={setURL}
        autoCapitalize="none"
        autoComplete="off"
        hasSpellCheck={false}
      />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-2">
          <Text type="label">{t("events")}</Text>
        </legend>
        <div className="flex flex-wrap gap-x-6 gap-y-2">
          {EVENTS.map((event) => (
            <CheckboxInput
              key={event}
              label={t(`event_${event}` as "event_push")}
              value={events.includes(event)}
              onChange={(checked) =>
                setEvents((old) => (checked ? [...old, event] : old.filter((e) => e !== event)))
              }
            />
          ))}
        </div>
      </fieldset>
      <NumberField
        label={t("timeoutSeconds")}
        description="1–30"
        min={1}
        max={30}
        value={timeout}
        onChange={setTimeoutValue}
      />
      <Switch label={t("enabled")} value={enabled} onChange={setEnabled} />
      <Switch label={t("allowPrivate")} value={allowPrivate} onChange={setAllowPrivate} />
      {allowPrivate && (
        <Banner status="error" title={t("ssrfWarningTitle")} description={t("ssrfWarning")} />
      )}
    </FormDialog>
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
        setError(errorText(e));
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
    <div className="flex flex-col gap-3 pt-2">
      <div className="flex items-center justify-between gap-3">
        <Heading level={3}>{t("deliveryHistory")}</Heading>
        <Button
          size="sm"
          label={t("refresh")}
          icon={<RefreshCw {...ICON} />}
          isLoading={loading && items.length > 0}
          onClick={() => load()}
        />
      </div>
      <ErrorLine error={error} />
      {loading && items.length === 0 ? (
        <Loading />
      ) : (
        <DataTable
          label={t("deliveryHistory")}
          rows={items}
          rowKey={(item) => item.id}
          empty={t("noDeliveries")}
          columns={[
            {
              key: "event",
              header: t("event"),
              cell: (item) => <span className="ident">{item.eventType}</span>,
            },
            { key: "status", header: t("status"), cell: (item) => <RunStatus value={item.status} /> },
            { key: "attempts", header: t("attempts"), align: "end", cell: (item) => item.attempts },
            {
              key: "code",
              header: t("responseCode"),
              align: "end",
              cell: (item) => item.responseCode ?? "—",
            },
            { key: "created", header: t("created"), cell: (item) => <When at={item.createdAt} /> },
          ]}
          actions={(item) => (
            <Actions
              target={item.eventType}
              primary={[
                {
                  label: expanded === item.id ? t("hideDetails") : t("viewDetails"),
                  isExpanded: expanded === item.id,
                  run: () => setExpanded(expanded === item.id ? null : item.id),
                },
              ]}
            />
          )}
          detail={(item) =>
            expanded === item.id && (
              <div className="flex flex-col gap-3">
                <MetadataList>
                  <MetadataListItem label={t("lastError")}>{item.error || "—"}</MetadataListItem>
                  <MetadataListItem label={t("nextAttempt")}>
                    {formatDate(item.nextAttemptAt)}
                  </MetadataListItem>
                  <MetadataListItem label={t("delivered")}>
                    {formatDate(item.deliveredAt)}
                  </MetadataListItem>
                </MetadataList>
                <CodeBlock
                  code={item.payload}
                  language="json"
                  hasCopyButton={false}
                  hasLanguageLabel={false}
                  isWrapped
                  maxHeight={256}
                  width="100%"
                />
              </div>
            )
          }
        />
      )}
      {cursor && (
        <div className="flex justify-center">
          <Button label={t("loadMore")} isLoading={loading} onClick={() => load(cursor, true)} />
        </div>
      )}
    </div>
  );
}

export function Webhooks() {
  const { t } = useLang();
  const [endpoints, setEndpoints] = useState<WebhookEndpoint[] | null>(null);
  const [editing, setEditing] = useState<WebhookEndpoint | "new" | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [reveal, setReveal] = useState<{ name: string; secret: string } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listWebhooks()
      .then((r) => {
        setEndpoints(r.endpoints);
        setError(null);
      })
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);

  const attempt = async (work: () => Promise<unknown>) => {
    try {
      await work();
    } catch (e) {
      setError(errorText(e));
    }
  };

  return (
    <Page>
      <PageHeader
        title={t("webhooksTitle")}
        desc={t("webhooksDesc")}
        actions={
          <Button
            variant="primary"
            label={t("addWebhook")}
            icon={<Plus {...ICON} />}
            onClick={() => setEditing("new")}
          />
        }
      />
      <ErrorLine error={error} />
      {endpoints === null ? (
        !error && <Loading />
      ) : endpoints.length === 0 ? (
        <EmptyState title={t("webhooksEmpty")} />
      ) : (
        <ul className="panel divide-y divide-border">
          {endpoints.map((endpoint) => (
            <li key={endpoint.id} className="flex flex-col gap-4 p-5">
              <div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                <div className="flex min-w-0 flex-col gap-1">
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                    <Heading level={2} className="text-[15px]! leading-6!">
                      {endpoint.name}
                    </Heading>
                    <Status tone={endpoint.enabled ? "success" : "neutral"}>
                      {endpoint.enabled ? t("enabled") : t("disabled")}
                    </Status>
                    {endpoint.allowPrivate && (
                      <Status tone="warning">{t("privateAllowed")}</Status>
                    )}
                  </div>
                  <span className="ident break-all text-secondary">{endpoint.url}</span>
                  <Text type="supporting">
                    {endpoint.events.map((event) => t(`event_${event}` as "event_push")).join(", ")}
                    {`; ${t("timeoutSeconds")} ${endpoint.timeoutSeconds}`}
                  </Text>
                </div>
                <div className="shrink-0">
                  <Actions
                    target={endpoint.name}
                    primary={[
                      {
                        label: t("deliveries"),
                        isExpanded: selected === endpoint.id,
                        run: () => setSelected(selected === endpoint.id ? null : endpoint.id),
                      },
                      { label: t("edit"), run: () => setEditing(endpoint) },
                    ]}
                    more={[
                      {
                        label: endpoint.enabled ? t("disable") : t("enable"),
                        run: () =>
                          attempt(async () => {
                            await api.updateWebhook(endpoint.id, {
                              name: endpoint.name,
                              url: endpoint.url,
                              events: endpoint.events,
                              enabled: !endpoint.enabled,
                              allowPrivate: endpoint.allowPrivate,
                              timeoutSeconds: endpoint.timeoutSeconds,
                            });
                            load();
                          }),
                      },
                      {
                        label: t("rotate"),
                        confirm: t("rotateWebhookWarn"),
                        run: () =>
                          attempt(async () => {
                            const r = await api.rotateWebhook(endpoint.id);
                            setReveal({ name: endpoint.name, secret: r.signingSecret });
                          }),
                      },
                      {
                        label: t("delete"),
                        confirm: t("deleteWebhookWarn"),
                        danger: true,
                        run: () =>
                          attempt(async () => {
                            await api.deleteWebhook(endpoint.id);
                            if (selected === endpoint.id) setSelected(null);
                            load();
                          }),
                      },
                    ]}
                  />
                </div>
              </div>
              {selected === endpoint.id && <Deliveries endpoint={endpoint} />}
            </li>
          ))}
        </ul>
      )}
      {editing && (
        <WebhookDialog
          endpoint={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onSaved={load}
          onSecret={(name, secret) => setReveal({ name, secret })}
        />
      )}
      {reveal && (
        <RevealDialog
          title={t("signingSecret")}
          subtitle={reveal.name}
          warning={t("webhookSecretOnce")}
          onDone={() => setReveal(null)}
        >
          <Snippet label={t("signingSecret")} code={reveal.secret} />
        </RevealDialog>
      )}
    </Page>
  );
}
