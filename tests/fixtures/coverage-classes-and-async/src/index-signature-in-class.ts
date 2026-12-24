import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Prices {
  [name: string]: PositiveOrZeroNumber;
}
export function changed(prices: Prices): void {
  prices["tea"] = 1;
}
