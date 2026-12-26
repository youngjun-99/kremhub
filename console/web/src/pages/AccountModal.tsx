import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Tab, TabList } from "@astryxdesign/core/TabList";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Text } from "@astryxdesign/core/Text";
import { type FormEvent, useEffect, useState } from "react";
import { api, formatDate, type User } from "../api";
import { useLang } from "../i18n";
import { validConsolePassword } from "../password";
import { Button, ErrorLine, errorText, IdentInput, Modal, Notice } from "../ui";
import { PasswordFields, usePasswordDraft } from "./PasswordFields";

/** The signed-in person's own account: profile and password. */
export function AccountModal({
  me,
  onClose,
  onChanged,
}: {
  me: User;
  onClose: () => void;
  onChanged: () => void;
}) {
  const { t } = useLang();
  const [tab, setTab] = useState("info");
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [username, setUsername] = useState(me.username);
  const [displayName, setDisplayName] = useState(me.displayName);
  const draft = usePasswordDraft();
  const [sso, setSso] = useState("");
  useEffect(() => {
    api.authMethods().then((r) => setSso(r.sso)).catch(() => {});
  }, []);
  const changed = username !== me.username || displayName !== me.displayName;

  // wraps a mutation: clears banners, reports success or the error, refreshes /me
  const run = (work: () => Promise<unknown>, okMessage: string) => async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    try {
      await work();
      setSuccess(okMessage);
      onChanged();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title={t("accountTitle")} subtitle={me.username} onClose={onClose}>
      <TabList
        value={tab}
        onChange={(value) => {
          setTab(value);
          setError(null);
          setSuccess(null);
        }}
      >
        <Tab value="info" label={t("accountInfoTab")} />
        {me.hasPassword && <Tab value="password" label={t("accountPasswordTab")} />}
        {sso && <Tab value="sso" label={t("ssoTab")} />}
      </TabList>
      <ErrorLine error={error} />
      {success && <Notice>{success}</Notice>}
      {tab === "sso" ? (
        <form
          className="flex flex-col gap-5"
          onSubmit={run(async () => {
            if (me.sso) {
              await api.unlinkSso();
              return;
            }
            window.location.assign((await api.linkSso()).url);
          }, me.sso ? t("accountUpdatedOk") : "")}
        >
          <div className="flex flex-col gap-1">
            <Text type="label">{sso}</Text>
            <Text type="body" color="secondary" as="p">
              {!me.hasPassword
                ? t("ssoOnlyDesc")
                : me.sso
                  ? t("ssoConnectedDesc")
                  : t("ssoNotConnectedDesc")}
            </Text>
          </div>
          {me.hasPassword && (
            <div className="flex justify-end">
              <Button
                type="submit"
                variant={me.sso ? "secondary" : "primary"}
                label={me.sso ? t("ssoDisconnect") : t("ssoConnect")}
                isLoading={busy}
              />
            </div>
          )}
        </form>
      ) : tab === "info" ? (
        <form
          className="flex flex-col gap-5"
          onSubmit={run(
            () =>
              api.updateMe({
                ...(username !== me.username ? { username } : {}),
                ...(displayName !== me.displayName ? { displayName } : {}),
              }),
            t("accountUpdatedOk"),
          )}
        >
          <IdentInput
            label={t("operatorId")}
            value={username}
            onChange={(value) => setUsername(value.toLowerCase())}
          />
          <TextInput label={t("displayName")} value={displayName} onChange={setDisplayName} />
          <MetadataList>
            <MetadataListItem label={t("role")}>{me.role}</MetadataListItem>
            <MetadataListItem label={t("created")}>{formatDate(me.createdAt)}</MetadataListItem>
            {me.hasPassword && (
              <MetadataListItem label={t("passwordChanged")}>
                {formatDate(me.passwordChangedAt)}
              </MetadataListItem>
            )}
          </MetadataList>
          <div className="flex justify-end">
            <Button
              type="submit"
              variant="primary"
              label={busy ? t("saving") : t("save")}
              isLoading={busy}
              isDisabled={!changed || !username}
            />
          </div>
        </form>
      ) : (
        <form
          className="flex flex-col gap-5"
          onSubmit={run(async () => {
            await api.changeMyPassword(draft.current, draft.next);
            draft.reset();
          }, t("passwordChangedOk"))}
        >
          <PasswordFields draft={draft} username={me.username} />
          <div className="flex justify-end">
            <Button
              type="submit"
              variant="primary"
              label={busy ? t("saving") : t("changePassphrase")}
              isLoading={busy}
              isDisabled={
                !draft.current || !validConsolePassword(draft.next) || draft.confirm !== draft.next
              }
            />
          </div>
        </form>
      )}
    </Modal>
  );
}
