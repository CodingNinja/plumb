/** Options for the trimmer. */
export interface TrimOptions {
  readonly depth: number;
  apply(input: string): string;
}

export type Mode = 'fast' | 'slow';

export enum Level { Low, High }

/** Trims input. */
export async function trim(input: string, opts: { depth: number }): Promise<string> {
  const re = /["'{]/g;
  const text = `template ${input} {`;
  return input.trim();
}

export const double = (x: number): number => x * 2;
export const handler = async (req: Request) => {
  return new Response("ok");
};
export const MAX_DEPTH = 8;

export abstract class Engine implements TrimOptions {
  static readonly VERSION = 3;
  private cache: Map<string, string> = new Map();
  readonly depth = 1;

  constructor(private readonly name: string) {}

  /** Applies the rules. */
  public apply(input: string): string {
    if (input) { return input; }
    return "";
  }

  protected abstract run(): void;
  get size(): number { return this.cache.size; }
}

namespace Util {
  export function helper() {}
}
