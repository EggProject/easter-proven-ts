import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  price: PositiveOrZeroNumber = 0;
}
export function item(): InstanceType<typeof Item> {
  return { price: 1 };
}

export function itemWrong(): InstanceType<typeof Item> {
  return { price: -1 };
}
