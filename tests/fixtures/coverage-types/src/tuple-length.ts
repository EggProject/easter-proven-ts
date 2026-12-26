import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sorted(pair: [number, number]): number {
  pair.sort();
  return pair.length;
}

export function longer(pair: [number, number]): number {
  pair.push(-1);
  return pair.length;
}
