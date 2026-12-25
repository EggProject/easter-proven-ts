import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function intoAField(item: Item, prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  for (item.price of prices) {
  }
  return item.price;
}
export function intoAFieldWithBreak(item: Item, prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  for (item.price of prices) {
    if (item.price > 5) {
      break;
    }
  }
  return item.price;
}
export function intoAVariable(): PositiveOrZeroNumber {
  let last = 1;
  for (last of [2, 3]) {
  }
  return last;
}
export function intoAVariableWrong(): PositiveOrZeroNumber {
  let last = 1;
  for (last of [-1]) {
  }
  return last;
}
export function readInTheLoopWrong(): PositiveOrZeroNumber {
  let last = 1;
  let seen = 1;
  for (last of [-1]) {
    seen = last;
  }
  return seen;
}
export function intoAFieldWrong(item: Item): PositiveOrZeroNumber {
  for (item.price of [-1]) {
  }
  return 1;
}
export function intoAFieldWithBreakWrong(item: Item): PositiveOrZeroNumber {
  for (item.price of [-1]) {
    break;
  }
  return 1;
}
