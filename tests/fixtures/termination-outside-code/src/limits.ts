// The limit of a loop over an index may fall and never rise: the emitted code compares
// it with the one of the round before.
import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

interface Counts {
  count: number;
}

export function countByIndex(from: readonly number[], counter: Counts): void {
  for (let index = 0; index < from.length; index++) {
    counter.count = index;
  }
}

export function readByIndex(from: readonly number[], counter: Counts): number {
  let sum = 0;
  for (let index = 0; index < from.length; index++) {
    sum = counter.count;
  }
  return sum;
}

export function countAtLeastOnce(
  from: readonly number[],
  counter: Counts,
): void {
  let index = 0;
  do {
    counter.count = index;
    index += 1;
  } while (index < from.length);
}

export function countToMaximum(
  limits: { readonly maximum: PositiveOrZeroInteger },
  counter: Counts,
): void {
  for (let index = 0; index < limits.maximum; index++) {
    counter.count = index;
  }
}

// A length that is read once is no limit that moves.
export function countToEnd(from: readonly number[], counter: Counts): void {
  const end = from.length;
  for (let index = 0; index < end; index++) {
    counter.count = index;
  }
}
