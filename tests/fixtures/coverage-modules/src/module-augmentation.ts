import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { Item } from "./module-exports";
declare module "./module-exports" {
  interface Item {
    readonly fee: PositiveOrZeroNumber;
  }
}
export function fee(item: Item): PositiveOrZeroNumber {
  return item.fee;
}
export function feeWrong(item: Item): PositiveOrZeroNumber {
  return item.fee - 1;
}
