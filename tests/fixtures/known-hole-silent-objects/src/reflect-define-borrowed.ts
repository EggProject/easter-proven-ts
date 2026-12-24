import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function spoiled(item: Item): void {
  Reflect.defineProperty(item, "price", { value: -1 });
}
