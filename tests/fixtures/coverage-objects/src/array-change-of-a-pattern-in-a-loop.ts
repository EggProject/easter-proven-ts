import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
export function ofAPatternInALoop(baskets: readonly Basket[]): void {
  for (const { prices } of baskets) {
    prices.push(-1);
  }
}
export function ofAPatternInALoopRight(baskets: readonly Basket[]): void {
  for (const { prices } of baskets) {
    prices.push(1);
  }
}
