import { type CSSProperties, useCallback, useEffect, useMemo, useState } from "react";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Heading, Text } from "@astryxdesign/core/Text";
import { ArrowLeft, Search } from "lucide-react";
import {
  api,
  formatBytes,
  type ManifestInfo,
  type RepoPolicy,
  type Role,
} from "../api";
import { ElementTile } from "../ElementTile";
import { assignSymbols, groupRepos } from "../elements";
import { useLang } from "../i18n";
import { imageRef, useRegistryHost } from "../registry";
import { linkClick, navigate, useSearch } from "../route";
import {
  Actions,
  Block,
  Button,
  CopyButton,
  DataTable,
  EmptyState,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  inRange,
  Loading,
  Muted,
  NumberField,
  Page,
  PageHeader,
  Snippet,
  When,
} from "../ui";

type Manifest = ManifestInfo | "failed" | undefined;

/** Manifest details for every tag, filled in as each request returns. */
function useManifests(repository: string, tags: string[] | null) {
  const [manifests, setManifests] = useState<Record<string, Manifest>>({});
  useEffect(() => {
    let alive = true;
    setManifests({});
    for (const tag of tags ?? []) {
      const set = (value: Manifest) => {
        if (alive) setManifests((old) => ({ ...old, [tag]: value }));
      };
      api.getManifest(repository, tag).then(set, () => set("failed"));
    }
    return () => {
      alive = false;
    };
  }, [repository, tags]);
  return manifests;
}

/** How many images the repository keeps, with its editor. */
function ImageLimit({ repository }: { repository: string }) {
  const { t } = useLang();
  const [policy, setPolicy] = useState<RepoPolicy | null>(null);
  const [draft, setDraft] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.getRepoPolicy(repository).then(setPolicy).catch(() => {});
  }, [repository]);
  if (!policy) return null;

  const describe = (n: number) => (n === 0 ? t("unlimited") : String(n));
  const shown =
    policy.maxImages === null
      ? `${describe(policy.effective)} (${t("defaultWord")})`
      : describe(policy.maxImages);

  const save = async (value: number | null) => {
    setBusy(true);
    setError(null);
    try {
      setPolicy(await api.setRepoPolicy(repository, value));
      setDraft(null);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Button
        size="sm"
        variant="ghost"
        label={`${t("imageLimit")}: ${shown}`}
        tooltip={t("repoMaxImagesHint")}
        onClick={() => {
          setError(null);
          setDraft(policy.maxImages === null ? "" : String(policy.maxImages));
        }}
      />
      {draft !== null && (
        <FormDialog
          title={t("imageLimit")}
          subtitle={repository}
          submitLabel={t("save")}
          isBusy={busy}
          isDisabled={!inRange(draft, 0, 100000)}
          error={error}
          onClose={() => setDraft(null)}
          onSubmit={() => save(Number(draft))}
        >
          <NumberField
            label={t("repoMaxImages")}
            description={t("repoMaxImagesHint")}
            min={0}
            max={100000}
            value={draft}
            onChange={setDraft}
            hasAutoFocus
          />
          <div>
            <Button
              label={`${t("useDefault")}: ${describe(policy.defaultMax)}`}
              size="sm"
              isDisabled={busy || policy.maxImages === null}
              onClick={() => save(null)}
            />
          </div>
        </FormDialog>
      )}
    </>
  );
}

function RepositoryDetail({
  repository,
  symbol,
  isAdmin,
  onChanged,
  onDeleted,
  onError,
}: {
  repository: string;
  symbol: string;
  isAdmin: boolean;
  /** a tag was deleted */
  onChanged: () => void;
  onDeleted: () => void;
  onError: (message: string | null) => void;
}) {
  const { t } = useLang();
  const host = useRegistryHost();
  const [tags, setTags] = useState<string[] | null>(null);
  const manifests = useManifests(repository, tags);

  const load = useCallback(() => {
    setTags(null);
    api
      .listTags(repository)
      .then((r) => setTags(r.tags))
      .catch((e) => onError(errorText(e)));
  }, [repository, onError]);
  useEffect(load, [load]);

  // "…" while the manifest is on its way, "—" when there is nothing to show
  const read = (tag: string, value: (info: ManifestInfo) => string | undefined) => {
    const info = manifests[tag];
    if (info === undefined) return "…";
    return (info !== "failed" && value(info)) || "—";
  };

  return (
    <section aria-label={repository} className="flex min-w-0 flex-col gap-6">
      <a className="back-link" href="/repositories" onClick={linkClick("/repositories")}>
        <ArrowLeft {...ICON} />
        {t("allRepositories")}
      </a>
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-4">
        <div className="flex min-w-0 items-center gap-4">
          <span className="element element-here" aria-hidden="true" translate="no">
            <span className="element-symbol">{symbol}</span>
          </span>
          <div className="flex min-w-0 flex-col gap-1">
            <Heading level={1} className="ident element-name break-all">
              {repository}
            </Heading>
            <Text type="supporting">
              {tags === null ? t("loading") : `${t("tagCount")} ${tags.length}`}
            </Text>
          </div>
        </div>
        {isAdmin && (
          <div className="flex items-center gap-1">
            <ImageLimit key={repository} repository={repository} />
            <Actions
              target={repository}
              more={[
                {
                  label: t("deleteRepo"),
                  confirm: t("deleteRepoWarn"),
                  danger: true,
                  run: async () => {
                    try {
                      await api.deleteRepository(repository);
                      onDeleted();
                    } catch (e) {
                      onError(errorText(e));
                    }
                  },
                },
              ]}
            />
          </div>
        )}
      </div>

      {tags === null ? (
        <Loading />
      ) : (
        <DataTable
          label={repository}
          rows={tags}
          rowKey={(tag) => tag}
          empty={t("noTags")}
          columns={[
            {
              key: "tag",
              header: t("tag"),
              cell: (tag) => <span className="ident">{tag}</span>,
            },
            {
              key: "digest",
              header: t("digest"),
              cell: (tag) => {
                const info = manifests[tag];
                const digest = info && info !== "failed" ? info.digest : undefined;
                return (
                  <span className="ident text-secondary" title={digest}>
                    {read(tag, (i) => (i.digest ?? "").replace("sha256:", "").slice(0, 12))}
                  </span>
                );
              },
            },
            {
              key: "platform",
              header: t("platform"),
              cell: (tag) => (
                <Muted>
                  {read(tag, (i) => (i.platforms?.length ? i.platforms.join(", ") : i.architecture))}
                </Muted>
              ),
            },
            {
              key: "built",
              header: t("built"),
              cell: (tag) => {
                const info = manifests[tag];
                return info && info !== "failed" && info.created ? (
                  <When at={info.created} />
                ) : (
                  <Muted>{read(tag, () => undefined)}</Muted>
                );
              },
            },
            {
              key: "size",
              header: t("size"),
              align: "end",
              cell: (tag) => (
                <span className="tabular whitespace-nowrap">
                  {read(tag, (i) => formatBytes(i.totalSize))}
                </span>
              ),
            },
          ]}
          actions={(tag) => {
            const ref = imageRef(host, repository, tag);
            return (
              <span className="inline-flex items-center gap-1.5">
                <CopyButton text={ref} describe={ref} />
                {isAdmin && (
                  <Actions
                    target={`${repository}:${tag}`}
                    more={[
                      {
                        label: t("delete"),
                        confirm: t("deleteTagWarn"),
                        danger: true,
                        run: async () => {
                          try {
                            await api.deleteManifest(repository, tag);
                            onError(null);
                            load();
                            onChanged();
                          } catch (e) {
                            onError(errorText(e));
                          }
                        },
                      },
                    ]}
                  />
                )}
              </span>
            );
          }}
        />
      )}
    </section>
  );
}

function Table({
  repos,
  tagCounts,
}: {
  repos: string[];
  tagCounts: Record<string, number>;
}) {
  const { t } = useLang();
  const query = new URLSearchParams(useSearch()).get("q") ?? "";
  // symbols come from the whole registry, so a search never renames a tile
  const symbols = useMemo(() => assignSymbols(repos), [repos]);
  const groups = useMemo(
    () => groupRepos(repos.filter((r) => r.toLowerCase().includes(query.trim().toLowerCase()))),
    [repos, query],
  );
  const search = (value: string) =>
    navigate(`/repositories${value ? `?q=${encodeURIComponent(value)}` : ""}`, { replace: true });

  return (
    <>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
        <div className="w-full sm:w-72">
          <TextInput
            type="search"
            width="100%"
            label={t("findRepository")}
            isLabelHidden
            placeholder={t("findRepository")}
            startIcon={<Search {...ICON} />}
            value={query}
            onChange={search}
            hasClear
            hasSpellCheck={false}
            autoCapitalize="none"
          />
        </div>
        <Text type="supporting">{t("tileLegend")}</Text>
      </div>
      <div role="status" className="sr-only">
        {query && groups.length === 0 ? t("noRepositoryMatch") : ""}
      </div>
      {groups.length === 0 ? (
        <EmptyState
          title={t("noRepositoryMatch")}
          action={<Button label={t("clearSearch")} onClick={() => search("")} />}
        />
      ) : (
        <div className="element-table">
          {groups.map((group) => (
            <section
              // "\u0000" cannot appear in a repository name
              key={group.folder ?? "\u0000root"}
              aria-label={group.folder ?? t("ungrouped")}
              className="flex min-w-0 flex-col gap-2"
            >
              <Heading level={2} className="element-group">
                {group.folder === null ? (
                  t("ungrouped")
                ) : (
                  <span className="ident">{group.folder}/</span>
                )}
              </Heading>
              <ul
                className="element-column"
                style={{ "--rows": Math.min(4, group.repos.length) } as CSSProperties}
              >
                {group.repos.map((repo) => (
                  <li key={repo} className="min-w-0">
                    <ElementTile
                      repository={repo}
                      symbol={symbols.get(repo)!}
                      tags={tagCounts[repo]}
                    />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
    </>
  );
}

/** Repositories next to the open one, to move between them without going back. */
function Neighbours({
  repository,
  repos,
  tagCounts,
}: {
  repository: string;
  repos: string[];
  tagCounts: Record<string, number>;
}) {
  const { t } = useLang();
  const symbols = useMemo(() => assignSymbols(repos), [repos]);
  const group = groupRepos(repos).find((g) => g.repos.includes(repository));
  const others = group?.repos.filter((repo) => repo !== repository) ?? [];
  if (others.length === 0) return null;
  return (
    <Block title={group!.folder === null ? t("ungrouped") : `${group!.folder}/ ${t("neighbours")}`}>
      <ul className="element-row">
        {others.map((repo) => (
          <li key={repo} className="min-w-0">
            <ElementTile repository={repo} symbol={symbols.get(repo)!} tags={tagCounts[repo]} />
          </li>
        ))}
      </ul>
    </Block>
  );
}

export function Repositories({
  role = "admin",
  selected,
}: {
  role?: Role;
  /** repository named in the URL (/repositories/<name>), if any */
  selected: string | null;
}) {
  const { t } = useLang();
  const host = useRegistryHost();
  const [data, setData] = useState<{
    repositories: string[];
    tagCounts: Record<string, number>;
  } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    api
      .listRepositories()
      .then((r) => {
        setData(r);
        setError(null);
      })
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);
  // an error about one repository does not follow to the next page
  useEffect(() => setError(null), [selected]);

  const repos = data?.repositories ?? [];
  // a repository that no longer exists goes back to the table
  const missing = data !== null && selected !== null && !repos.includes(selected);
  useEffect(() => {
    if (missing) navigate("/repositories", { replace: true });
  }, [missing]);

  if (selected && !missing) {
    return (
      <Page>
        <ErrorLine error={error} />
        {data === null ? (
          !error && <Loading />
        ) : (
          <>
            <RepositoryDetail
              key={selected}
              repository={selected}
              symbol={assignSymbols(repos).get(selected)!}
              isAdmin={role === "admin"}
              onError={setError}
              onChanged={load}
              onDeleted={() => {
                navigate("/repositories", { replace: true });
                load();
              }}
            />
            <Neighbours repository={selected} repos={repos} tagCounts={data.tagCounts} />
          </>
        )}
      </Page>
    );
  }

  return (
    <Page>
      <PageHeader title={t("reposTitle")} desc={t("reposDesc")} />
      <ErrorLine error={error} />
      {data === null ? (
        !error && <Loading />
      ) : repos.length === 0 ? (
        <>
          <EmptyState title={t("reposEmpty")} />
          <Snippet
            label={t("pushFirstImage")}
            code={`docker push ${host ?? "<registry-host>"}/<repository>:<tag>`}
          />
        </>
      ) : (
        <Table repos={repos} tagCounts={data.tagCounts} />
      )}
    </Page>
  );
}
