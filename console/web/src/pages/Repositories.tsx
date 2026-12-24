import { useCallback, useEffect, useMemo, useState } from "react";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Heading, Text } from "@astryxdesign/core/Text";
import { ChevronRight, Search } from "lucide-react";
import {
  api,
  formatBytes,
  type ManifestInfo,
  type RepoPolicy,
  type Role,
} from "../api";
import { useLang } from "../i18n";
import { imageRef, useRegistryHost } from "../registry";
import { linkClick, navigate, repoPath } from "../route";
import {
  Actions,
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
  isAdmin,
  onDeleted,
  onError,
}: {
  repository: string;
  isAdmin: boolean;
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
    <section aria-label={repository} className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <Heading level={2} className="ident min-w-0 break-all">
          {repository}
        </Heading>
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

// Repository names may contain path segments (alpha/app, live/app), so
// the list groups them by the first segment.
interface RepoGroup {
  folder: string | null; // null = repos without a path prefix
  repos: string[];
}

function groupRepos(repos: string[]): RepoGroup[] {
  const folders = new Map<string, string[]>();
  const root: string[] = [];
  for (const r of repos) {
    const i = r.indexOf("/");
    if (i < 0) {
      root.push(r);
      continue;
    }
    const folder = r.slice(0, i);
    const list = folders.get(folder) ?? [];
    list.push(r);
    folders.set(folder, list);
  }
  const out: RepoGroup[] = [...folders.keys()]
    .sort()
    .map((f) => ({ folder: f, repos: folders.get(f)! }));
  if (root.length > 0) out.push({ folder: null, repos: root });
  return out;
}

function RepositoryList({ repos, current }: { repos: string[]; current: string | null }) {
  const { t } = useLang();
  const [query, setQuery] = useState("");
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const groups = useMemo(
    () => groupRepos(repos.filter((r) => r.toLowerCase().includes(query.trim().toLowerCase()))),
    [repos, query],
  );
  const toggle = (folder: string) =>
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (!next.delete(folder)) next.add(folder);
      return next;
    });

  return (
    <nav
      aria-label={t("allRepositories")}
      className="panel flex max-h-[44dvh] flex-col self-start lg:sticky lg:top-0 lg:max-h-[calc(100dvh-13rem)]"
    >
      <div className="border-b border-border p-3">
        <TextInput
          type="search"
          size="sm"
          width="100%"
          label={t("findRepository")}
          isLabelHidden
          placeholder={t("findRepository")}
          startIcon={<Search {...ICON} />}
          value={query}
          onChange={setQuery}
          hasClear
          hasSpellCheck={false}
          autoCapitalize="none"
        />
      </div>
      <ul className="flex min-h-0 flex-col gap-1 overflow-y-auto p-2">
        {groups.length === 0 && (
          <li className="px-3 py-2">
            <Text type="supporting">{t("noRepositoryMatch")}</Text>
          </li>
        )}
        {groups.map((group) => {
          // a search opens every folder that has a match
          const open = group.folder === null || query !== "" || !collapsed.has(group.folder);
          return (
            // "\u0000" cannot appear in a repository name, so the
            // ungrouped list never collides with a folder key.
            <li key={group.folder ?? "\u0000root"}>
              {group.folder !== null && (
                <button
                  type="button"
                  className="folder-toggle"
                  onClick={() => toggle(group.folder!)}
                  aria-expanded={open}
                >
                  <ChevronRight
                    {...ICON}
                    className={`shrink-0 transition-transform duration-120 motion-reduce:transition-none ${open ? "rotate-90" : ""}`}
                  />
                  <span className="ident min-w-0 truncate">{group.folder}/</span>
                  <span className="tabular ms-auto font-normal">{group.repos.length}</span>
                </button>
              )}
              {open && (
                <ul className="flex flex-col gap-0.5">
                  {group.repos.map((repo) => {
                    const href = `/repositories/${repoPath(repo)}`;
                    return (
                      <li key={repo}>
                        <a
                          href={href}
                          onClick={linkClick(href)}
                          aria-current={current === repo ? "page" : undefined}
                          className={`repo-link ${group.folder === null ? "" : "ps-8!"}`}
                          title={repo}
                        >
                          <span className="truncate">
                            {group.folder === null ? repo : repo.slice(group.folder.length + 1)}
                          </span>
                        </a>
                      </li>
                    );
                  })}
                </ul>
              )}
            </li>
          );
        })}
      </ul>
    </nav>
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
  const [repos, setRepos] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    setRepos(null);
    api
      .listRepositories()
      .then((r) => setRepos(r.repositories))
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);

  // No repository in the URL (or one that no longer exists): open the first.
  const current = repos && selected && repos.includes(selected) ? selected : null;
  useEffect(() => {
    if (repos && repos.length > 0 && !current) {
      navigate(`/repositories/${repoPath(repos[0])}`, { replace: true });
    }
  }, [repos, current]);

  return (
    <Page>
      <PageHeader title={t("reposTitle")} desc={t("reposDesc")} />
      <ErrorLine error={error} />
      {repos === null ? (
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
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-[264px_minmax(0,1fr)]">
          <RepositoryList repos={repos} current={current} />
          {current && (
            <RepositoryDetail
              key={current}
              repository={current}
              isAdmin={role === "admin"}
              onError={setError}
              onDeleted={() => {
                navigate("/repositories", { replace: true });
                load();
              }}
            />
          )}
        </div>
      )}
    </Page>
  );
}
