import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  price: PositiveOrZeroNumber;
}

interface Unpriced {
  price: null;
}

interface Offer {
  price?: PositiveOrZeroNumber;
}

export function raised(item: Priced | Offer): void {
  item.price = 1;
}

export function loweredWrong(item: Priced | Unpriced): void {
  item.price = -1;
}
