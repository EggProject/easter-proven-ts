import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  price: PositiveOrZeroNumber = 1;
}
export class ItemWrong {
  price: PositiveOrZeroNumber = -1;
}
