import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatWhen, type TrustedIp, type TrustedIpList } from "../api";
import { useLang } from "../i18n";
import { Icon } from "../icons";
import { Callout, Confirm, EmptyState, ErrorLine, Field, Loading, Modal } from "../ui";

function AddModal({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const { t } = useLang();
  const [cidr, setCidr] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.createTrustedIp({ cidr: cidr.trim(), description });
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal title={t("trustedIpAdd")} onClose={onClose}>
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("trustedIpAddress")} hint={t("trustedIpAddressHint")}>
          <input
            className="field font-mono"
            value={cidr}
            onChange={(e) => setCidr(e.target.value)}
            placeholder="203.0.113.10"
            autoFocus
            autoCapitalize="none"
            autoComplete="off"
            spellCheck={false}
          />
        </Field>
        <Field label={t("description")}>
          <input
            className="field"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder={t("trustedIpDescriptionPlaceholder")}
          />
        </Field>
        <button className="btn btn-primary w-full" disabled={busy || !cidr.trim()}>
          {busy ? t("saving") : t("save")}
        </button>
      </form>
    </Modal>
  );
}

export function TrustedIps() {
  const { t } = useLang();
  const [data, setData] = useState<TrustedIpList | null>(null);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listTrustedIps()
      .then((result) => {
        setData(result);
        setError(null);
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : String(err)));
  }, []);
  useEffect(load, [load]);

  const remove = async (entry: TrustedIp) => {
    try {
      await api.deleteTrustedIp(entry.id);
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    }
  };

  return (
    <section className="mt-10 border-t border-line pt-8" aria-labelledby="trusted-ip-title">
      <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="min-w-0">
          <h2 id="trusted-ip-title" className="section-title">
            {t("trustedIpTitle")}
          </h2>
          <p className="page-desc max-w-[72ch]">{t("trustedIpDesc")}</p>
        </div>
        <button type="button" className="btn shrink-0" onClick={() => setAdding(true)}>
          <Icon name="plus" />
          {t("trustedIpAdd")}
        </button>
      </div>
      <Callout tone="warn" className="mb-5">
        <p>{t("trustedIpWarn")}</p>
        {data && (
          <p className="mt-1.5">
            {data.currentIp ? (
              <>
                {t("trustedIpCurrent")} <code className="font-mono">{data.currentIp}</code>
              </>
            ) : (
              t("trustedIpUnknown")
            )}
          </p>
        )}
      </Callout>
      <ErrorLine error={error} />
      {data === null ? (
        !error && <Loading />
      ) : data.trustedIps.length === 0 ? (
        <EmptyState>{t("trustedIpEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table min-w-[560px]">
            <thead>
              <tr>
                <th>{t("trustedIpAddress")}</th>
                <th>{t("description")}</th>
                <th>{t("updated")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {data.trustedIps.map((entry) => (
                <tr key={entry.id}>
                  <td>
                    <code className="ident">{entry.cidr}</code>
                  </td>
                  <td>{entry.description || "—"}</td>
                  <td className="cell-nowrap text-muted">{formatWhen(entry.updatedAt)}</td>
                  <td className="cell-actions">
                    <Confirm
                      action={t("delete")}
                      message={t("trustedIpDeleteWarn")}
                      target={entry.cidr}
                      danger
                      small
                      onConfirm={() => remove(entry)}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && <AddModal onClose={() => setAdding(false)} onSaved={load} />}
    </section>
  );
}
