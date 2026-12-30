import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(...[price]: PositiveOrZeroNumber[]): number {
  return price === undefined ? 0 : price;
}
