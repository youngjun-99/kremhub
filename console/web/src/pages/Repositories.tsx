import { useCallback, useEffect, useMemo, useState } from "react";
import { useMediaQuery } from "@astryxdesign/core/hooks";
import { Heading } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { ArrowLeft, Search } from "lucide-react";
import {
  api,
  formatBytes,
  formatDate,
  formatWhen,
  type ManifestInfo,
  type RepoPolicy,
  type RepositoryImage,
  type RepositoryList,
  type Role,
} from "../api";
import { useLang } from "../i18n";
import { imageRef, useRegistryHost } from "../registry";
import { linkClick, navigate, repoPath, useSearch } from "../route";
import {
  Actions,
  Button,
  CopyButton,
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
  Snippet,
} from "../ui";

type Manifest = ManifestInfo | "failed" | undefined;

/** Last pushed first; repositories without a known push follow by name. */
export function byLastPush(list: RepositoryList): string[] {
  const at = (repo: string) => list.latest[repo]?.pushedAt ?? "";
  return [...list.repositories].sort(
    (a, b) => at(b).localeCompare(at(a)) || a.localeCompare(b),
  );
}

/** Manifest details for every image, filled in as each request returns. */
function useManifests(repository: string, images: RepositoryImage[] | null) {
  const [manifests, setManifests] = useState<Record<string, Manifest>>({});
  useEffect(() => {
    let alive = true;
    setManifests({});
    for (const { digest, tags } of images ?? []) {
      const set = (value: Manifest) => {
        if (alive) setManifests((old) => ({ ...old, [digest]: value }));
      };
      api.getManifest(repository, tags[0]).then(set, () => set("failed"));
    }
    return () => {
      alive = false;
    };
  }, [repository, images]);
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

function Version({
  repository,
  image,
  manifest,
  onDelete,
}: {
  repository: string;
  image: RepositoryImage;
  manifest: Manifest;
  onDelete?: () => unknown;
}) {
  const { t } = useLang();
  const host = useRegistryHost();
  const isLatest = image.tags.includes("latest");
  const [name, ...rest] = image.tags;
  const others = rest.filter((tag) => tag !== "latest");
  const ref = imageRef(host, repository, name);
  const info = manifest === "failed" ? undefined : manifest;
  const platforms = info?.platforms?.filter((platform) => !platform.startsWith("unknown"));
  return (
    <li className="version" data-latest={isLatest || undefined}>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Heading level={3} className="version-name">
          {name}
        </Heading>
        {isLatest && name !== "latest" && <span className="chip">latest</span>}
        {others.map((tag) => (
          <span key={tag} className="chip chip-plain">
            {tag}
          </span>
        ))}
        <span className="ms-auto inline-flex items-center gap-1.5">
          <CopyButton text={ref} describe={ref} />
          {onDelete && (
            <Actions
              target={`${repository}:${name}`}
              more={[
                { label: t("delete"), confirm: t("deleteTagWarn"), danger: true, run: onDelete },
              ]}
            />
          )}
        </span>
      </div>
      <p className="version-meta">
        {image.since && (
          <time dateTime={image.since} title={formatDate(image.since)}>
            {t(image.pushed ? "pushedWhen" : "builtWhen").replace("{when}", formatWhen(image.since))}
          </time>
        )}
        <span className="tabular">
          {manifest === undefined ? "…" : info ? formatBytes(info.totalSize) : "—"}
        </span>
        <span>{(platforms?.length ? platforms.join(", ") : info?.architecture) ?? ""}</span>
        <span className="ident" title={image.digest}>
          {image.digest.replace("sha256:", "").slice(0, 12)}
        </span>
      </p>
    </li>
  );
}

function RepositoryDetail({
  repository,
  isAdmin,
  hasBack,
  onChanged,
  onDeleted,
}: {
  repository: string;
  isAdmin: boolean;
  /** the list is not on screen, so there is a link back to it */
  hasBack: boolean;
  /** an image was deleted */
  onChanged: () => void;
  onDeleted: () => void;
}) {
  const { t } = useLang();
  const host = useRegistryHost();
  const [images, setImages] = useState<RepositoryImage[] | null>(null);
  // counts tags as well: a broken tag has no image but is still content
  const [content, setContent] = useState(0);
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const manifests = useManifests(repository, images);

  const load = useCallback(() => {
    api
      .listTags(repository)
      .then((r) => {
        setImages(r.images);
        setContent(r.images.length || r.tags.length);
      })
      .catch((e) => setError(errorText(e)));
  }, [repository]);
  useEffect(load, [load]);

  const attempt = async (work: () => Promise<unknown>, done: () => void) => {
    try {
      await work();
      setError(null);
      done();
    } catch (e) {
      setError(errorText(e));
    }
  };

  const deleteRepository = async () => {
    setDeleting(true);
    try {
      await api.deleteRepository(repository, content > 0);
      onDeleted();
    } catch (e) {
      setError(errorText(e));
      setDeleting(false);
      load(); // an image may have been pushed since: the next try asks first
    }
  };

  return (
    <section aria-label={repository} className="split-detail">
      {hasBack && (
        <a className="back-link" href="/repositories" onClick={linkClick("/repositories")}>
          <ArrowLeft {...ICON} />
          {t("allRepositories")}
        </a>
      )}
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
        <div className="min-w-0">
          <Heading level={1} className="repo-name">
            {repository}
          </Heading>
          <p className="mt-1 text-secondary">
            {images === null ? t("loading") : t("versionCount").replace("{n}", String(images.length))}
          </p>
        </div>
        {isAdmin && (
          <div className="flex items-center gap-1">
            <ImageLimit key={repository} repository={repository} />
            <Actions
              target={repository}
              primary={[
                {
                  label: t("deleteRepo"),
                  // nothing to lose in an empty repository, so nothing to ask
                  confirm:
                    content > 0 ? t("deleteRepoWarn").replace("{n}", String(content)) : undefined,
                  danger: true,
                  isDisabled: images === null || deleting,
                  run: deleteRepository,
                },
              ]}
            />
          </div>
        )}
      </div>
      <ErrorLine error={error} />
      {images === null ? (
        !error && <Loading />
      ) : images.length === 0 ? (
        <EmptyState title={t("noTags")} />
      ) : (
        <>
          <PullCommand reference={imageRef(host, repository, images[0].tags[0])} />
          <div className="flex flex-col gap-5">
            <Heading level={2}>{t("versionHistory")}</Heading>
            <ol className="versions">
              {images.map((image) => (
                <Version
                  key={image.digest}
                  repository={repository}
                  image={image}
                  manifest={manifests[image.digest]}
                  onDelete={
                    isAdmin
                      ? () =>
                          attempt(
                            () => api.deleteManifest(repository, image.tags[0]),
                            () => {
                              load();
                              onChanged();
                            },
                          )
                      : undefined
                  }
                />
              ))}
            </ol>
          </div>
        </>
      )}
    </section>
  );
}

function PullCommand({ reference }: { reference: string }) {
  const command = `docker pull ${reference}`;
  return (
    <div className="pull">
      <code className="ident">{command}</code>
      <CopyButton text={command} describe={command} />
    </div>
  );
}

function RepositoryListPane({
  data,
  open,
}: {
  data: RepositoryList;
  /** the repository shown next to the list */
  open: string | null;
}) {
  const { t } = useLang();
  const search = useSearch();
  const query = new URLSearchParams(search).get("q") ?? "";
  const repos = useMemo(() => byLastPush(data), [data]);
  const shown = repos.filter((repo) => repo.toLowerCase().includes(query.trim().toLowerCase()));
  const setQuery = (value: string) =>
    navigate(window.location.pathname + (value ? `?q=${encodeURIComponent(value)}` : ""), {
      replace: true,
    });

  return (
    <aside className="split-list" aria-label={t("pickRepository")}>
      <div className="split-list-head">
        <Heading level={open === null ? 1 : 2} className="split-list-title">
          {t("reposTitle")}
        </Heading>
        <TextInput
          type="search"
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
      <div role="status" className={shown.length ? "sr-only" : "px-3 text-secondary"}>
        {shown.length === 0 ? t("noRepositoryMatch") : ""}
      </div>
      <ul className="flex flex-col gap-0.5">
        {shown.map((repo) => {
          const latest = data.latest[repo];
          const path = `/repositories/${repoPath(repo)}${search}`;
          return (
            <li key={repo}>
              <a
                className="repo-item"
                href={path}
                onClick={linkClick(path)}
                aria-current={repo === open ? "page" : undefined}
              >
                <span className="repo-item-name">{repo}</span>
                <span className="repo-item-end">
                  {latest?.pushedAt ? formatWhen(latest.pushedAt) : ""}
                </span>
                <span className="ident truncate">{latest?.tag ?? "—"}</span>
                <span className="repo-item-end tabular">
                  {latest?.size ? formatBytes(latest.size) : ""}
                </span>
              </a>
            </li>
          );
        })}
      </ul>
    </aside>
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
  const wide = useMediaQuery("(min-width: 768px)");
  const [data, setData] = useState<RepositoryList | null>(null);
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

  // a repository that no longer exists goes back to the list
  const missing = data !== null && selected !== null && !data.repositories.includes(selected);
  useEffect(() => {
    if (missing) navigate("/repositories", { replace: true });
  }, [missing]);

  if (data === null || data.repositories.length === 0) {
    return (
      <Page>
        <PageHeader title={t("reposTitle")} />
        <ErrorLine error={error} />
        {data === null ? (
          !error && <Loading />
        ) : (
          <>
            <EmptyState title={t("reposEmpty")} />
            <Snippet
              label={t("pushFirstImage")}
              code={`docker push ${host ?? "<registry-host>"}/<repository>:<tag>`}
            />
          </>
        )}
      </Page>
    );
  }

  const named = missing ? null : selected;
  // side by side there is always one open: the last one pushed to
  const open = named ?? (wide ? byLastPush(data)[0] : null);
  return (
    <div className="split">
      {(wide || open === null) && <RepositoryListPane data={data} open={open} />}
      {open !== null && (
        <RepositoryDetail
          key={open}
          repository={open}
          isAdmin={role === "admin"}
          hasBack={!wide}
          onChanged={load}
          onDeleted={() => {
            navigate("/repositories", { replace: true });
            load();
          }}
        />
      )}
    </div>
  );
}
