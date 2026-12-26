import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function spoil(item: Item): void {
  Reflect.set(item, "price", -1);
}
