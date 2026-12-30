import type { PositiveNumber } from "@easter-proven-ts/types";

interface Asks {
  get price(): number;
  set price(next: PositiveNumber);
}

export function stored(item: Asks | { price: number }): void {
  item.price = 1;
}

export function storedWrong(item: Asks | { price: number }): void {
  item.price = -1;
}
