import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): number {
  let price: PositiveOrZeroNumber = 1;
  ({ price } = { price: -1 });
  return price;
}
