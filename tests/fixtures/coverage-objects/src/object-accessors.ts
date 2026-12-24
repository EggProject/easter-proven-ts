import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function item(): Item {
  return {
    get price(): PositiveOrZeroNumber {
      return 1;
    },
    set price(_value: PositiveOrZeroNumber) {},
  };
}
export function itemWrong(): Item {
  return {
    get price(): PositiveOrZeroNumber {
      return -1;
    },
    set price(_value: PositiveOrZeroNumber) {},
  };
}
