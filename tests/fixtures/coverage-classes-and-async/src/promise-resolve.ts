import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): Promise<PositiveOrZeroNumber> {
  return Promise.resolve(1);
}
export function priceWrong(): Promise<PositiveOrZeroNumber> {
  return Promise.resolve(-1);
}
