import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Parcel {
  weight: number;
}
const kept: Parcel[] = [];
export function empty(): void {
  for (const parcel of kept) {
    parcel.weight = 0;
  }
}
type Copy = typeof structuredClone;
export function copiedBy(copy: Copy): number {
  const own: Parcel = { weight: 5 };
  kept.push(copy(own));
  return own.weight;
}
