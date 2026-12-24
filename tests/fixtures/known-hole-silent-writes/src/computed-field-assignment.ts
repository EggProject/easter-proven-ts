import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function changed(item: Item, name: "price"): void {
  item[name] = -1;
}
