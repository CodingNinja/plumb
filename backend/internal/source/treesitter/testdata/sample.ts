import { Thing } from "./thing";

/** The default timeout in milliseconds. */
export const DEFAULT_TIMEOUT = 500;

const internalLimit = 3;

/**
 * Loads a document.
 * @param path where it lives
 */
export function load(path: string): Promise<string> {
  return fetch(path).then((r) => r.text());
}

function helper(x: number): number {
  return x * 2;
}

/** A store of documents. */
export class DocStore extends Base implements Store {
  private readonly docs: Map<string, string> = new Map();
  count = 0;

  constructor(private root: string) {
    super();
  }

  /** Gets one document. */
  get(id: string): string | undefined {
    return this.docs.get(id);
  }

  private evict(): void {}
}

export interface Store {
  get(id: string): string | undefined;
}

export type DocId = string;

export enum Level {
  Low,
  High,
}

// Arrow functions bound to names count as functions.
export const render = (doc: string): string => doc.trim();
