import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function spoil(item: Item): void {
  Reflect.set(item, "price", -1);
}

export function lowered(item: Item): void {
  Reflect.set(item, "price", 1);
}
