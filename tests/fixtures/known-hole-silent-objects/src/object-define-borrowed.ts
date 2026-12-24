import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function spoiled(item: Item): void {
  Object.defineProperty(item, "price", { value: -1 });
}
export function spoiledAll(item: Item): void {
  Object.defineProperties(item, { price: { value: -1 } });
}
