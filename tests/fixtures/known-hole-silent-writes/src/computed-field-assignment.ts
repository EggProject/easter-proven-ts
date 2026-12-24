import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function changed(item: Item, name: "price"): void {
  item[name] = -1;
}

export function changedByAConstant(item: Item): void {
  const name = "price";
  item[name] = -1;
}
