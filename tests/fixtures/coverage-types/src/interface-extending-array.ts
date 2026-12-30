import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Prices extends Array<PositiveOrZeroNumber> {}
export function prices(): Prices {
  return [-1];
}
