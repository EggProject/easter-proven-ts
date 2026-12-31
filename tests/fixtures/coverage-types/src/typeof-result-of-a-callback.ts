import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const prices = [1].map((): PositiveOrZeroNumber => 1);
const counts = [1].map((): number => 1);

export function read(): typeof counts {
  return [-1];
}
export function pricesWrong(): typeof prices {
  return [-1];
}
