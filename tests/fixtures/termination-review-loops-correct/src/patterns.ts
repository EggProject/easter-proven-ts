// A pattern inside a loop says nothing about the limit of the loop.
import type { PositiveInteger } from "@easter-proven-ts/types";

export function swapped(limit: PositiveInteger): number {
  let first: number = 0;
  let second: number = 1;
  let round: number = 0;
  while (round < limit) {
    [first, second] = [second, first];
    round += 1;
  }
  return first + second;
}
