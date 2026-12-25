import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare const lowest: () => PositiveOrZeroNumber;
declare const shop: { least(): PositiveOrZeroNumber };

export function ofFunction(): number {
  const price: PositiveOrZeroNumber = lowest();
  return price;
}

export function ofMethod(): number {
  const price: PositiveOrZeroNumber = shop.least();
  return price;
}
