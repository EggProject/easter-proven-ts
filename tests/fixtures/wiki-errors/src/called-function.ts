import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };

function lower(target: { price: number }): void {
  target.price = target.price - 1;
}

export function loweredPrice(item: Item): NonNegative {
  lower(item);
  return item.price;
}
