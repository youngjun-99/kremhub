import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatBytes, formatWhen, registryHost, type ManifestInfo } from "../api";
import { useLang } from "../i18n";
import { Confirm, CopyButton, EmptyState, ErrorLine, Loading } from "../ui";

function TagRow({
  repository,
  tag,
  onDeleted,
}: {
  repository: string;
  tag: string;
  onDeleted: () => void;
}) {
  const { t } = useLang();
  const [info, setInfo] = useState<ManifestInfo | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let alive = true;
    api
      .getManifest(repository, tag)
      .then((i) => alive && setInfo(i))
      .catch(() => alive && setFailed(true));
    return () => {
      alive = false;
    };
  }, [repository, tag]);

  const pullRef = `${registryHost()}/${repository}:${tag}`;

  return (
    <tr>
      <td className="text-amber-hi">{tag}</td>
      <td className="font-mono text-xs text-muted">
        {info ? (info.digest ?? "").replace("sha256:", "").slice(0, 12) : failed ? "?" : "…"}
      </td>
      <td className="text-muted">{info ? formatBytes(info.totalSize) : "…"}</td>
      <td className="text-muted">
        {info?.platforms?.length ? info.platforms.join(", ") : (info?.architecture ?? "…")}
      </td>
      <td className="text-muted">{info?.created ? formatWhen(info.created) : "—"}</td>
      <td className="text-right whitespace-nowrap">
        <span className="mr-2 inline-block">
          <CopyButton text={pullRef} label={t("ref")} />
        </span>
        <Confirm
          message={t("deleteTagWarn")}
          action={t("delete")}
          danger
          onConfirm={async () => {
            await api.deleteManifest(repository, tag);
            onDeleted();
          }}
        />
      </td>
    </tr>
  );
}

export function Repositories() {
  const { t } = useLang();
  const [repos, setRepos] = useState<string[] | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [tags, setTags] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listRepositories()
      .then((r) => {
        setRepos(r.repositories);
        if (r.repositories.length > 0) setSelected(r.repositories[0]);
      })
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);

  const loadTags = useCallback(() => {
    if (!selected) return;
    setTags(null);
    api
      .listTags(selected)
      .then((r) => setTags(r.tags))
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, [selected]);
  useEffect(loadTags, [loadTags]);

  return (
    <div>
      <div className="mb-5">
        <h2 className="font-mono text-lg text-ink">{t("reposTitle")}</h2>
        <p className="mt-0.5 font-sans text-xs text-muted">{t("reposDesc")}</p>
      </div>

      <ErrorLine error={error} />

      {repos === null ? (
        <Loading />
      ) : repos.length === 0 ? (
        <EmptyState>{t("reposEmpty")}</EmptyState>
      ) : (
        <div className="grid grid-cols-[240px_1fr] gap-4">
          <nav className="panel self-start">
            <p className="microlabel border-b border-line px-4 py-2.5">
              {repos.length} {t("repositories")}
            </p>
            <ul>
              {repos.map((r) => (
                <li key={r}>
                  <button
                    onClick={() => setSelected(r)}
                    className={`block w-full px-4 py-2.5 text-left font-mono text-[13px] transition-colors ${
                      selected === r
                        ? "bg-amber/10 text-amber shadow-[inset_2px_0_0_var(--color-amber)]"
                        : "text-muted hover:text-ink"
                    }`}
                  >
                    {r}
                  </button>
                </li>
              ))}
            </ul>
          </nav>

          <div className="panel overflow-x-auto">
            {tags === null ? (
              <Loading />
            ) : tags.length === 0 ? (
              <EmptyState>
                {t("noTagsIn")} {selected}
              </EmptyState>
            ) : (
              <table className="data-table">
                <thead>
                  <tr>
                    <th>{t("tag")}</th>
                    <th>{t("digest")}</th>
                    <th>{t("size")}</th>
                    <th>{t("platform")}</th>
                    <th>{t("built")}</th>
                    <th className="text-right">{t("ops")}</th>
                  </tr>
                </thead>
                <tbody>
                  {tags.map((tg) => (
                    <TagRow
                      key={`${selected}:${tg}`}
                      repository={selected!}
                      tag={tg}
                      onDeleted={loadTags}
                    />
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
