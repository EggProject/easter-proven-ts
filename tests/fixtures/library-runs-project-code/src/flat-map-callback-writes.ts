import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
export function use(list: number[]): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  const copy: number[] = list.flatMap((item: number): number[] => { shared.price = 0; return [item]; });
  return shared.price - 5;
}
