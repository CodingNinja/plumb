'use strict';

/** Trims input. */
export function trim(input, depth = 1) {
  const re = /["'{]/g;
  const text = `template ${input} {`;
  return input.trim();
}

export const double = (x) => x * 2;
const handler = async function (req) { return 1; };
const MAX_DEPTH = 8;
let counter = 0;

/** The engine. */
export class Engine extends Base {
  static VERSION = 3;
  #cache = new Map();

  constructor(name) { super(); this.name = name; }

  /** Applies the rules. */
  apply(input) {
    if (input) { return input; }
    return '';
  }

  static create() { return new Engine('x'); }
  get size() { return this.#cache.size; }
  onClick = () => { this.apply(''); };
}

function legacy() {
  function nested() {}
}

module.exports = { trim };
