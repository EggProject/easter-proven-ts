import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function prices(): PositiveOrZeroNumber[] {
  return [1, 2];
}
export function pricesWrong(): PositiveOrZeroNumber[] {
  return [1, -2];
}
