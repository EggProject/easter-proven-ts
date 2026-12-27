// Callers that prove that a value has no cycle: no function here is exported with a value that it walks, so the emitted code checks nothing.

import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

interface Part {
  readonly parts: readonly Part[];
}

function count(part: Part): number {
  let total = 1;
  for (const inner of part.parts) {
    total = total + count(inner);
  }
  return total;
}

// A list that gets its elements before an object holds it.
function build(width: PositiveOrZeroInteger): Part {
  const parts: Part[] = [];
  for (let index = 0; index < width; index++) {
    parts.push({ parts: [] });
  }
  return { parts };
}

export function countLiteral(): number {
  return count({ parts: [{ parts: [] }, { parts: [{ parts: [] }] }] });
}

export function countBuilt(): number {
  return count(build(3));
}

export function countParsed(): number {
  const parsed: Part = JSON.parse('{"parts":[{"parts":[]}]}');
  return count(parsed);
}

// One value under several parents is no cycle.
export function countShared(): number {
  const shared: Part = { parts: [] };
  return count({ parts: [shared, shared, { parts: [shared] }] });
}

class Item {
  public readonly parts: readonly Item[];

  public constructor(parts: readonly Item[]) {
    this.parts = parts;
  }
}

export function countItems(): number {
  return count(new Item([new Item([]), new Item([])]));
}

type Chain = { readonly head: number; readonly tail: Chain } | undefined;

function lengthOf(chain: Chain): number {
  return chain === undefined ? 0 : 1 + lengthOf(chain.tail);
}

// Every object points to one that was there before it.
export function countChain(): number {
  let chain: Chain = undefined;
  for (const head of [1, 2, 3]) {
    chain = { head, tail: chain };
  }
  return lengthOf(chain);
}
