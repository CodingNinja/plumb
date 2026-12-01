// Utilities for paths.

/**
 * Joins two path parts.
 */
export function join(a, b) {
  return a + "/" + b;
}

function local() {}

export const VERSION = "1.0";

/** A cache. */
class Cache {
  constructor() {
    this.items = new Map();
  }

  /** Reads one item. */
  read(key) {
    return this.items.get(key);
  }

  static create() {
    return new Cache();
  }
}

const square = (x) => x * x;

module.exports = { Cache, square };
