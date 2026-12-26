import { shortName } from "./elements";
import { useLang } from "./i18n";
import { linkClick, repoPath } from "./route";

/** One repository: its symbol, its name, and how many tags it has. */
export function ElementTile({
  repository,
  symbol,
  tags,
}: {
  repository: string;
  symbol: string;
  /** undefined when the count could not be read */
  tags: number | undefined;
}) {
  const { t } = useLang();
  const href = `/repositories/${repoPath(repository)}`;
  const count = tags === undefined ? "" : `, ${t("tagCount")} ${tags}`;
  return (
    <a
      className={`element ${tags === 0 ? "element-empty" : ""}`}
      href={href}
      onClick={linkClick(href)}
      aria-label={`${repository}${count}`}
      title={repository}
      translate="no"
    >
      <span className="tabular text-[13px] leading-5">{tags ?? "–"}</span>
      <span className="element-symbol">{symbol}</span>
      <span className="ident block truncate text-[12px] leading-5">{shortName(repository)}</span>
    </a>
  );
}
