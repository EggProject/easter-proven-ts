import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function byItsName(item: Item, offer: { discount?: number }): void {
  delete offer.discount;
  if (offer.discount === undefined) {
    item.price = -1;
  }
}
export function byAQuotedName(item: Item, offer: { discount?: number }): void {
  delete offer["discount"];
  if (offer.discount === undefined) {
    item.price = -1;
  }
}
export function ofALocalObject(item: Item): void {
  const offer: { discount?: PositiveOrZeroNumber } = { discount: 1 };
  delete offer.discount;
  if (offer.discount === undefined) {
    item.price = -1;
  }
}
export function counterpart(item: Item): void {
  const offer: { discount?: PositiveOrZeroNumber } = { discount: 1 };
  delete offer.discount;
  item.price = offer.discount === undefined ? 1 : -1;
}
