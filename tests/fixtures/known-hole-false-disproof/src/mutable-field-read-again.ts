import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: number };
type Priced = { readonly price: NonNegative };

export function afterAWrite(item: Item): NonNegative {
  item.price = 5;
  return item.price;
}

export function afterAThrowingGuard(item: Item): NonNegative {
  if (!Number.isFinite(item.price) || item.price < 0) {
    throw new RangeError("invalid price");
  }
  return item.price;
}

function doubled(priced: Priced): number {
  return priced.price * 2;
}

export function afterACall(item: { price: NonNegative }, other: Priced): NonNegative {
  const before = item.price;
  doubled(other);
  return before - item.price;
}
