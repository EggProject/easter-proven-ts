import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };

function lower(target: Item): void {
  target.price = target.price > 1 ? target.price - 1 : 0;
}

export function loweredPrice(item: Item): NonNegative {
  lower(item);
  return item.price;
}
