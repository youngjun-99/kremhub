import { Banner } from "@astryxdesign/core/Banner";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { api, type TrustedIp, type TrustedIpList } from "../api";
import { useLang } from "../i18n";
import {
  Actions,
  Button,
  DataTable,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  IdentInput,
  Loading,
  Page,
  PageHeader,
  When,
} from "../ui";

function AddDialog({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const { t } = useLang();
  const [cidr, setCidr] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.createTrustedIp({ cidr: cidr.trim(), description });
      onSaved();
      onClose();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      title={t("trustedIpAdd")}
      submitLabel={busy ? t("saving") : t("save")}
      isBusy={busy}
      isDisabled={!cidr.trim()}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <IdentInput
        label={t("trustedIpAddress")}
        description={t("trustedIpAddressHint")}
        placeholder="203.0.113.10"
        value={cidr}
        onChange={setCidr}
        hasAutoFocus
      />
      <TextInput
        label={t("description")}
        placeholder={t("trustedIpDescriptionPlaceholder")}
        value={description}
        onChange={setDescription}
      />
    </FormDialog>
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
      .catch((err) => setError(errorText(err)));
  }, []);
  useEffect(load, [load]);

  const remove = async (entry: TrustedIp) => {
    try {
      await api.deleteTrustedIp(entry.id);
      load();
    } catch (err) {
      setError(errorText(err));
    }
  };

  return (
    <Page>
      <PageHeader
        title={t("trustedIpTitle")}
        desc={t("trustedIpDesc")}
        actions={
          <Button
            variant="primary"
            label={t("trustedIpAdd")}
            icon={<Plus {...ICON} />}
            onClick={() => setAdding(true)}
          />
        }
      />
      <Banner
        status="warning"
        title={t("trustedIpWarn")}
        description={
          data &&
          (data.currentIp ? (
            <>
              {t("trustedIpCurrent")} <span className="ident">{data.currentIp}</span>
            </>
          ) : (
            t("trustedIpUnknown")
          ))
        }
      />
      <ErrorLine error={error} />
      {data === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("trustedIpTitle")}
          rows={data.trustedIps}
          rowKey={(entry) => entry.id}
          empty={t("trustedIpEmpty")}
          columns={[
            {
              key: "cidr",
              header: t("trustedIpAddress"),
              cell: (entry) => <span className="ident">{entry.cidr}</span>,
            },
            { key: "desc", header: t("description"), cell: (entry) => entry.description || "—" },
            { key: "updated", header: t("updated"), cell: (entry) => <When at={entry.updatedAt} /> },
          ]}
          actions={(entry) => (
            <Actions
              target={entry.cidr}
              more={[
                {
                  label: t("delete"),
                  confirm: t("trustedIpDeleteWarn"),
                  danger: true,
                  run: () => remove(entry),
                },
              ]}
            />
          )}
        />
      )}
      {adding && <AddDialog onClose={() => setAdding(false)} onSaved={load} />}
    </Page>
  );
}
