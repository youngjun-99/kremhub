// Repositories as elements: a group for each first path segment, and a short
// symbol for each repository, unique within its group.

export interface RepoGroup {
  /** first path segment, or null for repositories without one */
  folder: string | null;
  repos: string[];
}

export function groupRepos(repos: string[]): RepoGroup[] {
  const folders = new Map<string, string[]>();
  const root: string[] = [];
  for (const repo of [...repos].sort()) {
    const slash = repo.indexOf("/");
    if (slash < 0) {
      root.push(repo);
      continue;
    }
    const folder = repo.slice(0, slash);
    folders.set(folder, [...(folders.get(folder) ?? []), repo]);
  }
  const groups: RepoGroup[] = [...folders]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([folder, names]) => ({ folder, repos: names }));
  if (root.length > 0) groups.push({ folder: null, repos: root });
  return groups;
}

/** The name without its group: "live/team/api" → "team/api". */
export function shortName(repo: string): string {
  return repo.slice(repo.indexOf("/") + 1);
}

/** Two letters like a chemical symbol: Kr for kremer, Ng for nginx. */
export function assignSymbols(repos: string[]): Map<string, string> {
  const symbols = new Map<string, string>();
  for (const group of groupRepos(repos)) {
    const taken = new Set<string>();
    for (const repo of group.repos) {
      const symbol = symbolFor(repo, taken);
      taken.add(symbol);
      symbols.set(repo, symbol);
    }
  }
  return symbols;
}

function symbolFor(repo: string, taken: Set<string>): string {
  const base = repo.slice(repo.lastIndexOf("/") + 1);
  const letters = base.replace(/[^a-z]/g, "") || "x";
  const first = letters[0].toUpperCase();
  // the start of a later word tells whatno-web and whatno-api apart
  const words = base.split(/[^a-z]+/).filter(Boolean).slice(1);
  const options = [letters[1] ?? "", ...words.map((word) => word[0]), ...letters.slice(2)];
  for (const second of [...options, ..."abcdefghijklmnopqrstuvwxyz"]) {
    if (!taken.has(first + second)) return first + second;
  }
  return first;
}
