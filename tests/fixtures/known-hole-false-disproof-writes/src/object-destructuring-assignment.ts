import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let price: number = -1;
  ({ price } = { price: 1 });
  return price;
}
export function changedWrong(): PositiveOrZeroNumber {
  let price: number = 1;
  ({ price } = { price: -1 });
  return price;
}
