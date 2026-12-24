import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const Item = class {
  price(): PositiveOrZeroNumber {
    return 1;
  }
};
export const ItemWrong = class {
  price(): PositiveOrZeroNumber {
    return -1;
  }
};
export function price(): PositiveOrZeroNumber {
  return new Item().price();
}
