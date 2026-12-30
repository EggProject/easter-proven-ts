import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tea {
  offer: { kind: "tea"; price: PositiveOrZeroNumber };
}

interface Coffee {
  offer: { kind: "coffee"; price: PositiveOrZeroNumber };
}

export function changed(product: Tea | Coffee): void {
  product.offer.price = 1;
}

export function changedWrong(product: Tea | Coffee): void {
  product.offer.price = -1;
}

export function throughAConstantWrong(product: Tea | Coffee): void {
  const offer = product.offer;
  offer.price = -1;
}
