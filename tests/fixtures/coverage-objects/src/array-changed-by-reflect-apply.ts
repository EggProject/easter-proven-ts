import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byReflect(prices: PositiveOrZeroNumber[]): void {
  Reflect.apply(prices.push, prices, [-1]);
}
