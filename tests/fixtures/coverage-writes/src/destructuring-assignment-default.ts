import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(source: readonly number[]): PositiveOrZeroNumber {
  let total: number = 1;
  [total = 0] = source;
  return total;
}

export function ofAFieldWrong(offer: {
  readonly price?: PositiveOrZeroNumber;
}): PositiveOrZeroNumber {
  let price: number = 1;
  ({ price = -1 } = offer);
  return price;
}
