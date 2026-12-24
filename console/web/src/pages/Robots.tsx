import { Selector } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { api, type PushScope, type Robot } from "../api";
import { useLang } from "../i18n";
import {
  Actions,
  Button,
  DataTable,
  DateTimeField,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  IdentInput,
  Loading,
  Page,
  PageHeader,
  RevealDialog,
  Snippet,
  Status,
  When,
} from "../ui";

function splitRepositories(raw: string): string[] {
  return raw.split(",").map((v) => v.trim()).filter(Boolean);
}

interface Issued {
  username: string;
  token: string;
}

function ScopeField({
  label,
  scope,
  onScope,
  repositories,
  onRepositories,
}: {
  label: string;
  scope: PushScope;
  onScope: (scope: PushScope) => void;
  repositories: string;
  onRepositories: (value: string) => void;
}) {
  const { t } = useLang();
  return (
    <>
      <Selector
        label={label}
        value={scope}
        onChange={(value) => onScope(value as PushScope)}
        options={[
          { value: "none", label: t("pushScopeNone") },
          { value: "all", label: t("pushScopeAll") },
          { value: "selected", label: t("pushScopeSelected") },
        ]}
      />
      {scope === "selected" && (
        <IdentInput
          label={t("allowedRepositories")}
          description={t("repositoryListHint")}
          placeholder="org/app, team/image"
          value={repositories}
          onChange={onRepositories}
        />
      )}
    </>
  );
}

function CreateDialog({
  onClose,
  onIssued,
}: {
  onClose: () => void;
  onIssued: (issued: Issued) => void;
}) {
  const { t } = useLang();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [expiry, setExpiry] = useState("");
  const [pullScope, setPullScope] = useState<PushScope>("all");
  const [pushScope, setPushScope] = useState<PushScope>("none");
  const [pullRepos, setPullRepos] = useState("");
  const [pushRepos, setPushRepos] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const result = await api.createRobot({
        name,
        description,
        enabled: true,
        expiresAt: expiry ? new Date(expiry).toISOString() : undefined,
        pullScope,
        pullRepositories: pullScope === "selected" ? splitRepositories(pullRepos) : [],
        pushScope,
        pushRepositories: pushScope === "selected" ? splitRepositories(pushRepos) : [],
      });
      onIssued({ username: result.robot.username, token: result.token });
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      title={t("createRobot")}
      submitLabel={busy ? t("creating") : t("createRobot")}
      isBusy={busy}
      isDisabled={!name}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <IdentInput
        label={t("name")}
        placeholder="ci-builder"
        value={name}
        onChange={(value) => setName(value.toLowerCase())}
        hasAutoFocus
      />
      <TextInput label={t("description")} value={description} onChange={setDescription} />
      <ScopeField
        label={t("pullScopeLabel")}
        scope={pullScope}
        onScope={setPullScope}
        repositories={pullRepos}
        onRepositories={setPullRepos}
      />
      <ScopeField
        label={t("pushScopeLabel")}
        scope={pushScope}
        onScope={setPushScope}
        repositories={pushRepos}
        onRepositories={setPushRepos}
      />
      <DateTimeField
        label={t("expiresAt")}
        description={t("expiryHint")}
        value={expiry}
        onChange={setExpiry}
      />
    </FormDialog>
  );
}

export function Robots() {
  const { t } = useLang();
  const [items, setItems] = useState<Robot[] | null>(null);
  const [creating, setCreating] = useState(false);
  const [issued, setIssued] = useState<Issued | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    api
      .listRobots()
      .then((r) => {
        setItems(r.robots);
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

  const scope = (kind: string, value: PushScope, repositories: string[]) =>
    `${kind} ${value === "selected" ? repositories.join(", ") : value}`;

  return (
    <Page>
      <PageHeader
        title={t("robotsTitle")}
        desc={t("robotsDesc")}
        actions={
          <Button
            variant="primary"
            label={t("createRobot")}
            icon={<Plus {...ICON} />}
            onClick={() => setCreating(true)}
          />
        }
      />
      <ErrorLine error={error} />
      {items === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("robotsTitle")}
          rows={items}
          rowKey={(robot) => robot.id}
          empty={t("robotsEmpty")}
          columns={[
            {
              key: "name",
              header: t("name"),
              cell: (robot) => (
                <span className="flex max-w-64 flex-col">
                  <span className="ident">{robot.username}</span>
                  <Text type="supporting">{robot.description || robot.name}</Text>
                </span>
              ),
            },
            {
              key: "access",
              header: t("access"),
              cell: (robot) => (
                <span className="flex max-w-80 flex-col">
                  <span>{scope("pull", robot.pullScope, robot.pullRepositories ?? [])}</span>
                  <span>{scope("push", robot.pushScope, robot.pushRepositories ?? [])}</span>
                </span>
              ),
            },
            {
              key: "status",
              header: t("status"),
              cell: (robot) => (
                <Status tone={robot.enabled ? "success" : "neutral"}>
                  {robot.enabled ? t("active") : t("disabled")}
                </Status>
              ),
            },
            { key: "expiry", header: t("expiry"), cell: (robot) => <When at={robot.expiresAt} /> },
            { key: "used", header: t("lastUsed"), cell: (robot) => <When at={robot.lastUsedAt} /> },
          ]}
          actions={(robot) => (
            <Actions
              target={robot.username}
              primary={[
                {
                  label: robot.enabled ? t("disable") : t("enable"),
                  run: () =>
                    attempt(async () => {
                      await api.updateRobot(robot.id, { enabled: !robot.enabled });
                      load();
                    }),
                },
                {
                  label: t("rotate"),
                  confirm: t("rotateWarn"),
                  run: () =>
                    attempt(async () => {
                      const r = await api.rotateRobot(robot.id);
                      setIssued({ username: r.robot.username, token: r.token });
                    }),
                },
              ]}
              more={[
                {
                  label: t("revoke"),
                  confirm: t("revokeRobotWarn"),
                  danger: true,
                  run: () =>
                    attempt(async () => {
                      await api.deleteRobot(robot.id);
                      load();
                    }),
                },
              ]}
            />
          )}
        />
      )}
      {creating && (
        <CreateDialog
          onClose={() => setCreating(false)}
          onIssued={(next) => {
            setCreating(false);
            setIssued(next);
          }}
        />
      )}
      {issued && (
        <RevealDialog
          title={t("robotTokenTitle")}
          subtitle={issued.username}
          warning={t("robotTokenOnce")}
          onDone={() => {
            setIssued(null);
            load();
          }}
        >
          <Snippet label={t("robotTokenTitle")} code={issued.token} />
        </RevealDialog>
      )}
    </Page>
  );
}
