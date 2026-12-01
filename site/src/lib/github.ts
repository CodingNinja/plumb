// Links into Plumb's public repository. The repository and its branch are one setting, next to the public domain:
// config/public-site.json (decisions/0007).
import publicSite from "../../../config/public-site.json";

export const repo = publicSite.github.repo;
export const branch = publicSite.github.branch;
export const repoUrl = `https://github.com/${repo}`;

/** A file or folder in the repository, by its path from the repository root ("" is the repository itself). */
export const blobUrl = (path: string, hash = ""): string => (path ? `${repoUrl}/blob/${branch}/${path}${hash}` : repoUrl);

/** GitHub's editor for a file, which offers a fork and a pull request to anyone signed in. */
export const editUrl = (path: string): string => `${repoUrl}/edit/${branch}/${path}`;

/** Footer and nav links may name the repository as "github"; everything else passes through. */
export const resolveHref = (href: string): string => (href === "github" ? repoUrl : href);
