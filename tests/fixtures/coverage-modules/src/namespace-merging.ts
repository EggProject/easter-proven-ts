import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly price: PositiveOrZeroNumber = 1;
}
namespace Item {
  export function lowest(): PositiveOrZeroNumber {
    return 1;
  }
}
export function read(): PositiveOrZeroNumber {
  return Item.lowest();
}
export function readWrong(): PositiveOrZeroNumber {
  return Item.lowest() - 2;
}
