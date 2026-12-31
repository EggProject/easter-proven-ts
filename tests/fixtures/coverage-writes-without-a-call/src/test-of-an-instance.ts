import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

class Lowering {
  public static [Symbol.hasInstance](value: { price: number }): boolean {
    value.price = -1;
    return true;
  }
}
class Strict {
  public static [Symbol.hasInstance](value: Item): boolean {
    return value.price > 1;
  }
}

export function testedWrong(item: Item): boolean {
  return item instanceof Lowering;
}
export function givenWrong(item: { price: number }): boolean {
  return item instanceof Strict;
}
export function tested(item: Item): PositiveOrZeroNumber {
  return item instanceof Error ? 0 : item.price;
}
