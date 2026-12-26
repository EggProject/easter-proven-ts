import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
declare function replace(given: unknown): void;
class Shown {
  shown(item: Item): number {
    return item.price;
  }
}
function shows(reader: Shown, show: (reader: Shown) => void): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  show(reader);
  const price = reader.shown(item);
  return item.price - 5;
}
export function outsideAsCallback(): PositiveOrZeroNumber {
  return shows(new Shown(), replace);
}
