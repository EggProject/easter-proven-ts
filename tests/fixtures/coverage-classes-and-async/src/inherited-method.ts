import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  price(): PositiveOrZeroNumber {
    return 1;
  }
}
class Tea extends Item {}
export function price(): PositiveOrZeroNumber {
  return new Tea().price();
}
export function priceWrong(): PositiveOrZeroNumber {
  return new Tea().price() - 2;
}
